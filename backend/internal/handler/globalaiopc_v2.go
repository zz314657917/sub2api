package handler

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	pkghttputil "github.com/Wei-Shaw/sub2api/internal/pkg/httputil"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

func (h *OpenAIGatewayHandler) GlobalAIOPCV2Tasks(c *gin.Context) {
	key, ok := middleware.GetAPIKeyFromContext(c)
	subject, auth := middleware.GetAuthSubjectFromContext(c)
	if !ok || !auth || key == nil || key.ID <= 0 || key.User == nil || key.UserID != subject.UserID || key.User.ID != subject.UserID {
		h.errorResponse(c, 401, "authentication_error", "Invalid API key")
		return
	}
	log := requestLogger(c, "handler.globalaiopc_v2", zap.Int64("api_key_id", key.ID))
	if !h.ensureResponsesDependencies(c, log) {
		return
	}
	if h.v2Ledger == nil {
		h.errorResponse(c, 503, "api_error", "Task accounting unavailable")
		return
	}
	ctx := c.Request.Context()
	var bound *service.GlobalAIOPCV2Task
	var body []byte
	var info service.SeedanceRequestInfo
	var err error
	idem, hash := "", ""
	switch c.Request.Method {
	case http.MethodPost:
		if ct := c.GetHeader("Content-Type"); ct != "" {
			media, _, err := mime.ParseMediaType(ct)
			if err != nil || media != "application/json" {
				h.errorResponse(c, 415, "invalid_request_error", "Expected application/json")
				return
			}
		}
		body, err = pkghttputil.ReadRequestBodyWithPrealloc(c.Request)
		if err != nil {
			if maxErr, ok := extractMaxBytesError(err); ok {
				h.errorResponse(c, 413, "invalid_request_error", buildBodyTooLargeMessage(maxErr.Limit))
			} else {
				h.errorResponse(c, 400, "invalid_request_error", "Cannot read request body")
			}
			return
		}
		info, err = service.ParseGlobalAIOPCV2Request(body)
		if err != nil {
			h.errorResponse(c, 400, "invalid_request_error", err.Error())
			return
		}
		hash = service.HashUsageRequestPayload(body)
		if idem, ok = v2IdempotencyKey(c.Request.Header); !ok {
			h.errorResponse(c, 400, "invalid_request_error", "A single non-empty Idempotency-Key is required; reuse it with the same body on retries")
			return
		}
		bound, err = h.v2Ledger.LookupReplay(ctx, key.UserID, key.ID, 0, idem, hash)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			h.v2LedgerError(c, err)
			return
		}
		if bound != nil && bound.Snapshot.OfficialSeedance {
			h.errorResponse(c, http.StatusNotFound, "not_found_error", "Task not found")
			return
		}
		if bound == nil {
			if h.cfg != nil && h.cfg.RunMode == config.RunModeSimple {
				h.errorResponse(c, http.StatusForbidden, "permission_error", "Simple mode does not support creating paid V2 video tasks")
				return
			}
			if key, ok = h.resolveAPIKeyForModelRequest(c, key, info.Model, false); !ok {
				return
			}
		}
	case http.MethodGet:
		id := c.Param("task_id")
		if !service.IsGlobalAIOPCV2TaskID(id) {
			h.errorResponse(c, 404, "not_found_error", "Task not found")
			return
		}
		bound, err = h.v2Ledger.GetByPrincipal(ctx, key.UserID, key.ID, id)
		if err != nil {
			h.v2LedgerError(c, err)
			return
		}
		if bound.Snapshot.OfficialSeedance {
			h.errorResponse(c, http.StatusNotFound, "not_found_error", "Task not found")
			return
		}
	default:
		h.errorResponse(c, 405, "invalid_request_error", "Unsupported task operation")
		return
	}
	if bound != nil {
		key, ok = service.ResolveGlobalAIOPCV2BoundKey(key, bound)
		if !ok {
			h.v2LedgerError(c, sql.ErrNoRows)
			return
		}
		if !middleware.ApplyResolvedAPIKeyGroup(c, key) {
			return
		}
		info.Model = bound.Snapshot.ModelKey
	}
	if key.Group == nil || key.GroupID == nil || *key.GroupID != key.Group.ID || key.Group.Platform != service.PlatformOpenAI || key.Group.EffectiveRoutingScope() != service.GroupRoutingScopeVideo || key.Group.IsSubscriptionType() {
		h.errorResponse(c, 403, "permission_error", "V2 video requires a balance-funded OpenAI video group")
		return
	}
	// Even when concurrency, account availability or the upstream prevents a
	// fresh read, an authorized replay can recover its previously bound ID/URL.
	if bound != nil && c.Request.Method == http.MethodPost && service.IsGlobalAIOPCV2TaskID(bound.TaskID) {
		c.Header("Idempotency-Replayed", "true")
		c.Header("Content-Location", service.GlobalAIOPCV2TasksPath+"/"+bound.TaskID)
	}
	ctx = c.Request.Context()
	setOpsRequestContext(c, info.Model, false, nil)
	service.SetActualOpenAIUpstreamEndpoint(c, service.GlobalAIOPCV2TasksPath)
	if bound == nil {
		if !h.ensureImageGenerationAllowed(c, key) {
			return
		}
		if audit := h.checkSecurityAudit(c, log, key, subject, service.ContentModerationProtocolOpenAIImages, info.Model, info.ModerationBody()); audit != nil && !audit.AllowNextStage {
			h.openAISecurityAuditError(c, audit)
			return
		}
		release, ok := h.acquireImageGenerationSlot(c, false)
		if !ok {
			return
		}
		if release != nil {
			defer release()
		}
	}
	stream := false
	release, ok := h.acquireResponsesUserSlot(c, subject.UserID, subject.Concurrency, false, &stream, log)
	if !ok {
		return
	}
	if release != nil {
		defer release()
	}
	var selection *service.AccountSelectionResult
	var account *service.Account
	var snapshot service.GlobalAIOPCV2PriceSnapshot
	if bound != nil {
		selection, err = h.gatewayService.SelectGlobalAIOPCV2TaskAccount(ctx, key.GroupID, bound.AccountID, info.Model, subject.UserID)
	} else {
		if err = h.billingCacheService.CheckBillingEligibility(ctx, key.User, key, key.Group, nil); err != nil {
			status, code, msg, _ := billingErrorDetails(err)
			h.errorResponse(c, status, code, msg)
			return
		}
		multiplier := h.gatewayService.GlobalAIOPCV2Multiplier(ctx)
		selection, account, snapshot, err = selectQuotedV2Account(ctx, key.PinnedAccountID, func(excluded map[int64]struct{}) (*service.AccountSelectionResult, error) {
			s, _, e := h.gatewayService.SelectAccountWithSchedulerForCapabilityForUser(ctx, key.GroupID, "", "", info.Model, excluded, service.OpenAIUpstreamTransportHTTPSSE, service.OpenAIEndpointCapabilityGlobalAIOPCV2, false, subject.UserID, service.PlatformOpenAI)
			return s, e
		}, func(id int64) (*service.Account, service.GlobalAIOPCV2PriceSnapshot, error) {
			a, e := h.gatewayService.LoadGlobalAIOPCV2BoundAccount(ctx, id, *key.GroupID)
			if e != nil {
				return nil, service.GlobalAIOPCV2PriceSnapshot{}, e
			}
			price, e := service.QuoteGlobalAIOPCV2(a, body, multiplier)
			if errors.Is(e, service.ErrGlobalAIOPCV2PricingUnavailable) {
				return nil, price, e
			}
			if e != nil {
				return nil, price, errNoV2Quote
			}
			return a, price, nil
		})
		if errors.Is(err, errNoV2Quote) {
			h.errorResponse(c, 422, "invalid_request_error", "No eligible account has a unique verified price for this video SKU")
			return
		}
	}
	if err != nil || selection == nil || selection.Account == nil {
		h.errorResponse(c, 503, "api_error", "No eligible V2 account")
		return
	}
	release, ok = h.acquireResponsesAccountSlot(c, key.GroupID, "", selection, false, &stream, log)
	if !ok {
		return
	}
	if release != nil {
		defer release()
	}
	// Scheduler snapshots intentionally exclude credentials and account price catalogs.
	if account == nil {
		account, err = h.gatewayService.LoadGlobalAIOPCV2BoundAccount(ctx, selection.Account.ID, *key.GroupID)
	}
	if err != nil {
		h.errorResponse(c, 503, "api_error", "Bound V2 account unavailable")
		return
	}
	setOpsSelectedAccount(c, account.ID, account.Platform)
	if bound != nil && !bound.Snapshot.MatchesAccount(account) {
		h.errorResponse(c, 503, "api_error", "Original V2 account credentials unavailable")
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	if bound != nil {
		h.serveV2Bound(c, bound, func() (*service.GlobalAIOPCV2Response, error) {
			return h.gatewayService.QueryGlobalAIOPCV2Task(ctx, h.v2Ledger, account, bound)
		})
		return
	}
	r := service.GlobalAIOPCV2Reservation{UserID: key.UserID, APIKeyID: key.ID, GroupID: *key.GroupID, AccountID: account.ID, Snapshot: snapshot, IdempotencyKey: idem, RequestHash: hash}
	response, replay, err := submitGlobalAIOPCV2(ctx, h.v2Ledger, r, func(ctx context.Context) (*service.GlobalAIOPCV2Response, error) {
		return h.gatewayService.CreateGlobalAIOPCV2Task(ctx, account, body)
	})
	if err != nil {
		h.v2LedgerError(c, err)
		return
	}
	if replay != nil {
		// Another request won Reserve while this one was acquiring a slot. Do not
		// expose its binding under a different account or acquire nested slots;
		// the next replay will use LookupReplay to authorize the original one.
		if replay.AccountID != account.ID || !replay.Snapshot.MatchesAccount(account) {
			h.errorResponse(c, 409, "conflict", "Concurrent submission; retry with the same Idempotency-Key")
			return
		}
		h.serveV2Bound(c, replay, func() (*service.GlobalAIOPCV2Response, error) {
			return h.gatewayService.QueryGlobalAIOPCV2Task(ctx, h.v2Ledger, account, replay)
		})
		return
	}
	h.writePublicV2Task(c, response)
}

// Called only after creation bound a validated ID, or GET verified that ID
// and observed the raw response for accounting. The vendor's task_id is not
// the public query ID; arbitrary result objects and billing fields are private.
func (h *OpenAIGatewayHandler) writePublicV2Task(c *gin.Context, resp *service.GlobalAIOPCV2Response) {
	var fields map[string]json.RawMessage
	var id, status string
	if json.Unmarshal(resp.Body, &fields) != nil || json.Unmarshal(fields["id"], &id) != nil || !service.IsGlobalAIOPCV2TaskID(id) {
		h.errorResponse(c, http.StatusBadGateway, "api_error", "Unable to verify upstream task response")
		return
	}
	out := gin.H{"id": id}
	_ = json.Unmarshal(fields["status"], &status)
	switch status {
	case "queued", "processing", "completed", "failed":
		out["status"] = status
	}
	switch status {
	case "completed":
		var result string
		if json.Unmarshal(fields["result_url"], &result) == nil {
			if u, err := url.Parse(result); err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Hostname() != "" && u.User == nil {
				out["result_url"] = result
			}
		}
	case "failed":
		out["error"] = gin.H{"type": "task_failed", "message": "Video generation failed."}
	}
	c.JSON(resp.StatusCode, out)
}

var errV2SubmissionUnknown = errors.New("V2 submission unconfirmed")

// The durable reservation is the exclusive right to send exactly one paid POST.
// No context, network, JSON, or persistence failure after it permits resubmission.
func submitGlobalAIOPCV2(ctx context.Context, ledger service.GlobalAIOPCV2Ledger, in service.GlobalAIOPCV2Reservation, send func(context.Context) (*service.GlobalAIOPCV2Response, error)) (*service.GlobalAIOPCV2Response, *service.GlobalAIOPCV2Task, error) {
	task, fresh, err := ledger.Reserve(ctx, in)
	if err != nil || !fresh {
		return nil, task, err
	}
	response, sendErr := send(ctx)
	persist, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if sendErr == nil && response != nil && response.StatusCode >= 200 && response.StatusCode < 300 {
		if id, err := service.GlobalAIOPCV2CreatedID(response.Body); err == nil && ledger.Bind(persist, task.ID, in.AccountID, id) == nil {
			return response, nil, nil
		}
	}
	_ = ledger.MarkUnknown(persist, task.ID)
	return nil, nil, errV2SubmissionUnknown
}
func v2IdempotencyKey(headers http.Header) (string, bool) {
	values := headers.Values("Idempotency-Key")
	if len(values) != 1 {
		return "", false
	}
	id := values[0]
	return id, id != "" && strings.TrimSpace(id) == id && len(id) <= 256
}

var errNoV2Quote = errors.New("no unique verified video price")

// Pre-reservation only. Exclusions advance the shared scheduler without sending
// to any upstream, and its unchosen concurrency slots must always be released.
func selectQuotedV2Account(ctx context.Context, pinned int64, pick func(map[int64]struct{}) (*service.AccountSelectionResult, error), quote func(int64) (*service.Account, service.GlobalAIOPCV2PriceSnapshot, error)) (*service.AccountSelectionResult, *service.Account, service.GlobalAIOPCV2PriceSnapshot, error) {
	var zero service.GlobalAIOPCV2PriceSnapshot
	excluded := map[int64]struct{}{}
	for ctx.Err() == nil {
		s, e := pick(excluded)
		if e != nil || s == nil || s.Account == nil {
			if e == nil {
				e = service.ErrNoAvailableAccounts
			}
			if len(excluded) > 0 && errors.Is(e, service.ErrNoAvailableAccounts) {
				e = errNoV2Quote
			}
			return nil, nil, zero, e
		}
		id := s.Account.ID
		_, seen := excluded[id]
		if !seen && (pinned <= 0 || pinned == id) {
			a, price, e := quote(id)
			if e == nil {
				return s, a, price, nil
			}
			if s.ReleaseFunc != nil {
				s.ReleaseFunc()
			}
			if !errors.Is(e, errNoV2Quote) || pinned > 0 {
				return nil, nil, zero, e
			}
			excluded[id] = struct{}{}
			continue
		}
		if s.ReleaseFunc != nil {
			s.ReleaseFunc()
		}
		return nil, nil, zero, service.ErrNoAvailableAccounts
	}
	return nil, nil, zero, ctx.Err()
}

// Replay fetches current state via GET; neither replay nor a status query
// exposes the native billing response or sends another paid POST.
func (h *OpenAIGatewayHandler) serveV2Bound(c *gin.Context, t *service.GlobalAIOPCV2Task, query func() (*service.GlobalAIOPCV2Response, error)) {
	if t.TaskID == "" {
		h.v2LedgerError(c, errV2SubmissionUnknown)
		return
	}
	replay := c.Request.Method == http.MethodPost
	location := service.GlobalAIOPCV2TasksPath + "/" + t.TaskID
	if replay {
		c.Header("Idempotency-Replayed", "true")
		c.Header("Content-Location", location)
	}
	resp, err := query()
	if replay && (err != nil || resp == nil || resp.StatusCode < 200 || resp.StatusCode >= 300) {
		c.JSON(http.StatusServiceUnavailable, gin.H{"id": t.TaskID, "location": location, "error": gin.H{"type": "task_query_unavailable", "message": "Task already submitted. Query the existing task; do not create a new one."}})
		return
	}
	if err != nil || resp == nil || resp.StatusCode < 200 || resp.StatusCode >= 300 {
		h.errorResponse(c, 502, "api_error", "Unable to verify upstream task response")
		return
	}
	h.writePublicV2Task(c, resp)
}
func (h *OpenAIGatewayHandler) v2LedgerError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, sql.ErrNoRows):
		h.errorResponse(c, 404, "not_found_error", "Task not found")
	case errors.Is(err, service.ErrGlobalAIOPCV2Conflict):
		h.errorResponse(c, 409, "conflict", "幂等键或任务绑定冲突。重试请使用原密钥、原幂等键和原始请求正文。")
	case errors.Is(err, service.ErrInsufficientBalance):
		_, _, msg, _ := billingErrorDetails(err)
		h.errorResponse(c, 402, "insufficient_balance", msg)
	case errors.Is(err, service.ErrGlobalAIOPCV2BillingUnsupported):
		h.errorResponse(c, 403, "permission_error", "无法预留任务余额，请联系管理员检查视频分组、密钥额度限制及规格开售状态。")
	case errors.Is(err, errV2SubmissionUnknown):
		h.errorResponse(c, 409, "submission_unconfirmed", "Submission is pending verification. Do not submit another task.")
	default:
		h.errorResponse(c, 503, "api_error", "Task accounting unavailable")
	}
}
