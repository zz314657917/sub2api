package handler

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

func officialSeedanceIdempotencyKey(userID, keyID int64, body []byte, explicit string) string {
	h := sha256.New()
	fmt.Fprintf(h, "seedance-official-v1\x00%d\x00%d\x00", userID, keyID)
	if explicit != "" {
		h.Write([]byte("explicit\x00" + explicit))
	} else {
		h.Write([]byte("implicit\x00"))
		h.Write(body)
	}
	// A direct V2 HTTP client cannot supply this internal namespace.
	return "\x00official-seedance:" + hex.EncodeToString(h.Sum(nil))
}

// The caller has already resolved the group, moderated the request and acquired
// the user and media slots. Only a model without a managed binding may use Ark.
func (h *OpenAIGatewayHandler) handleOfficialSeedanceCreate(c *gin.Context, key *service.APIKey, body []byte, info service.SeedanceRequestInfo, log *zap.Logger) bool {
	ctx := c.Request.Context()
	explicit, valid := v2IdempotencyKey(c.Request.Header)
	valid = valid || len(c.Request.Header.Values("Idempotency-Key")) == 0
	idem := officialSeedanceIdempotencyKey(key.UserID, key.ID, body, explicit)
	hash := service.HashUsageRequestPayload(body)
	if h.v2Ledger != nil && valid {
		bound, err := h.v2Ledger.LookupReplay(ctx, key.UserID, key.ID, 0, idem, hash)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			h.v2LedgerError(c, err)
			return true
		}
		if bound != nil {
			h.officialSeedanceReplay(c, key, bound, info.Model)
			return true
		}
	}
	translated, spec, translationErr := service.TranslateNativeSeedanceToOfficialV2(body, info)
	if translationErr == nil {
		info = spec
	} else {
		// Resolve managed ownership before rejecting fields supported by legacy Ark.
		info.DurationSeconds = 4
	}
	multiplier := h.gatewayService.GlobalAIOPCV2OfficialMultiplier(ctx)
	selection, managed, err := h.gatewayService.SelectOfficialSeedanceCreateAccount(ctx, key.GroupID, info, key.UserID, multiplier)
	if !managed && err == nil {
		return false
	}
	if err != nil || selection == nil || selection.Account == nil {
		h.officialSeedanceQuoteError(c, err)
		return true
	}
	stream := false
	release, acquired := h.acquireResponsesAccountSlot(c, key.GroupID, "", selection, false, &stream, log)
	if !acquired {
		return true
	}
	if release != nil {
		defer release()
	}
	if !valid {
		h.errorResponse(c, 400, "invalid_request_error", "请仅提供一个有效的 Idempotency-Key，长度不超过 256 字节。")
		return true
	}
	if h.v2Ledger == nil {
		h.errorResponse(c, 503, "api_error", "暂时无法核对任务账单，请稍后重试。")
		return true
	}
	if (h.cfg != nil && h.cfg.RunMode == config.RunModeSimple) || key.Group.EffectiveRoutingScope() != service.GroupRoutingScopeVideo || key.Group.IsSubscriptionType() {
		h.errorResponse(c, 403, "permission_error", "官方版实扣线路需要使用余额计费的视频分组。")
		return true
	}
	if translationErr != nil {
		if errors.Is(translationErr, service.ErrGlobalAIOPCV2OfficialNoMatchingSKU) {
			h.errorResponse(c, 422, "video_spec_not_available", "当前模型不支持此规格，请检查分辨率和参考素材。")
		} else {
			h.errorResponse(c, 400, "invalid_request_error", "当前线路不支持此请求参数，请按官方版文档检查 content、时长和可选字段。")
		}
		return true
	}
	account, err := h.gatewayService.LoadGlobalAIOPCV2BoundAccount(ctx, selection.Account.ID, *key.GroupID)
	if err != nil || account == nil {
		h.errorResponse(c, 503, "video_route_unavailable", "当前官方版线路暂不可用，请联系管理员。")
		return true
	}
	snapshot, err := service.QuoteGlobalAIOPCV2OfficialSeedance(account, spec, multiplier)
	if err != nil {
		h.officialSeedanceQuoteError(c, err)
		return true
	}
	if err := h.billingCacheService.CheckBillingEligibility(ctx, key.User, key, key.Group, nil); err != nil {
		status, code, msg, _ := billingErrorDetails(err)
		h.errorResponse(c, status, code, msg)
		return true
	}
	setOpsSelectedAccount(c, account.ID, account.Platform)
	input := service.GlobalAIOPCV2Reservation{UserID: key.UserID, APIKeyID: key.ID, GroupID: *key.GroupID, AccountID: account.ID, Snapshot: snapshot, IdempotencyKey: idem, RequestHash: hash}
	response, replay, err := submitGlobalAIOPCV2(ctx, h.v2Ledger, input, func(ctx context.Context) (*service.GlobalAIOPCV2Response, error) {
		return h.gatewayService.CreateGlobalAIOPCV2Task(ctx, account, translated)
	})
	if err != nil && !errors.Is(err, errV2SubmissionUnknown) {
		h.v2LedgerError(c, err)
		return true
	}
	if replay != nil {
		h.officialSeedanceReplay(c, key, replay, info.Model)
		return true
	}
	// The ledger stores the digest, not the raw key. The public ID can be
	// returned even if the upstream timed out after receiving the paid POST.
	id := input.OfficialSeedancePublicID()
	c.Header("Content-Location", service.SeedanceTasksPath+"/"+id)
	if err != nil || response == nil {
		officialSubmissionPending(c, id)
	} else {
		c.JSON(response.StatusCode, gin.H{"id": id})
	}
	return true
}

func (h *OpenAIGatewayHandler) officialSeedanceQuoteError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, service.ErrGlobalAIOPCV2OfficialNoMatchingSKU):
		h.errorResponse(c, 422, "video_spec_not_available", "未匹配到唯一规格，请用当前密钥查询 /v1/sub2api/video/prices。")
	case errors.Is(err, service.ErrGlobalAIOPCV2OfficialPricingUnconfirmed), errors.Is(err, service.ErrGlobalAIOPCV2PricingUnavailable):
		h.errorResponse(c, 503, "video_pricing_unavailable", "此规格暂未配置有效计费规则，请联系管理员核价。")
	default:
		h.errorResponse(c, 503, "video_route_unavailable", "当前密钥的官方版线路未开通或已暂停，请联系管理员检查账号和模型权限。")
	}
}

func officialSubmissionPending(c *gin.Context, id string) {
	c.JSON(http.StatusConflict, gin.H{"id": id, "status": "submission_unconfirmed", "error": gin.H{"type": "submission_unconfirmed", "message": "任务提交结果待核实，请保留任务 ID 联系管理员，不要重新提交。"}})
}

func (h *OpenAIGatewayHandler) officialSeedanceReplay(c *gin.Context, key *service.APIKey, task *service.GlobalAIOPCV2Task, model string) {
	id := service.GlobalAIOPCV2OfficialSeedancePublicID(task)
	if _, ok := service.ResolveGlobalAIOPCV2BoundKey(key, task); !ok || id == "" || task.Snapshot.PublicModel != model {
		h.errorResponse(c, 409, "conflict", "幂等键已被其他任务使用或原分组不可用。")
		return
	}
	c.Header("Idempotency-Replayed", "true")
	c.Header("Content-Location", service.SeedanceTasksPath+"/"+id)
	if task.TaskID == "" {
		officialSubmissionPending(c, id)
		return
	}
	c.JSON(http.StatusOK, gin.H{"id": id})
}

func (h *OpenAIGatewayHandler) serveOfficialSeedanceBound(c *gin.Context, key *service.APIKey, task *service.GlobalAIOPCV2Task, subject middleware.AuthSubject, log *zap.Logger) {
	id := service.GlobalAIOPCV2OfficialSeedancePublicID(task)
	resolved, ok := service.ResolveGlobalAIOPCV2BoundKey(key, task)
	if !ok || id == "" || id != c.Param("task_id") {
		h.errorResponse(c, 404, "not_found_error", "Task not found")
		return
	}
	if !middleware.ApplyResolvedAPIKeyGroup(c, resolved) {
		return
	}
	if task.TaskID == "" {
		officialSubmissionPending(c, id)
		return
	}
	stream := false
	userRelease, acquired := h.acquireResponsesUserSlot(c, subject.UserID, subject.Concurrency, false, &stream, log)
	if !acquired {
		return
	}
	if userRelease != nil {
		defer userRelease()
	}
	ctx := c.Request.Context()
	selection, err := h.gatewayService.SelectGlobalAIOPCV2TaskAccount(ctx, resolved.GroupID, task.AccountID, task.Snapshot.PublicModel, key.UserID)
	if err != nil || selection == nil || selection.Account == nil {
		h.errorResponse(c, 503, "video_route_unavailable", "原任务线路暂不可用，请稍后使用相同任务 ID 查询。")
		return
	}
	release, acquired := h.acquireResponsesAccountSlot(c, resolved.GroupID, "", selection, false, &stream, log)
	if !acquired {
		return
	}
	if release != nil {
		defer release()
	}
	account, err := h.gatewayService.LoadGlobalAIOPCV2BoundAccount(ctx, task.AccountID, task.GroupID)
	if err != nil || !task.Snapshot.MatchesAccount(account) {
		h.errorResponse(c, 503, "video_route_unavailable", "原任务账号暂不可用，请联系管理员。")
		return
	}
	setOpsSelectedAccount(c, account.ID, account.Platform)
	resp, err := h.gatewayService.QueryGlobalAIOPCV2Task(ctx, h.v2Ledger, account, task)
	if err != nil || resp == nil || resp.StatusCode < 200 || resp.StatusCode >= 300 {
		h.errorResponse(c, 502, "api_error", "暂时无法核实任务状态，请使用相同任务 ID 查询。")
		return
	}
	// QueryGlobalAIOPCV2Task has validated the upstream ID and recorded the observation.
	var result struct {
		Status    string `json:"status"`
		Video     string `json:"video_url"`
		Result    string `json:"result_url"`
		LastFrame string `json:"last_frame_url"`
	}
	if json.Unmarshal(resp.Body, &result) != nil {
		h.errorResponse(c, 502, "api_error", "任务状态格式异常，请稍后查询。")
		return
	}
	out := gin.H{"id": id, "model": task.Snapshot.PublicModel}
	switch result.Status {
	case "queued":
		out["status"] = "queued"
	case "processing":
		out["status"] = "running"
	case "failed":
		out["status"] = "failed"
		out["error"] = gin.H{"code": "task_failed", "message": "视频生成失败。"}
	case "completed":
		content := gin.H{}
		for _, field := range []struct{ name, value string }{{"video_url", result.Video}, {"video_url", result.Result}, {"last_frame_url", result.LastFrame}} {
			u, err := url.Parse(field.value)
			if content[field.name] == nil && err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Hostname() != "" && u.User == nil {
				content[field.name] = field.value
			}
		}
		if content["video_url"] == nil {
			h.errorResponse(c, 502, "api_error", "暂时无法读取视频地址，请使用相同任务 ID 查询。")
			return
		}
		out["status"], out["content"] = "succeeded", content
	default:
		h.errorResponse(c, 502, "api_error", "任务状态异常，请稍后查询。")
		return
	}
	c.JSON(http.StatusOK, out)
}
