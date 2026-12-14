package handler

import (
	"context"
	"database/sql"
	"errors"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	pkghttputil "github.com/Wei-Shaw/sub2api/internal/pkg/httputil"
	"github.com/Wei-Shaw/sub2api/internal/pkg/ip"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// SeedanceTasks handles Ark's native asynchronous task API. Only POST selects
// a new account. GET and DELETE must use the durable creation binding.
func (h *OpenAIGatewayHandler) SeedanceTasks(c *gin.Context) {
	key, ok := middleware.GetAPIKeyFromContext(c)
	if !ok || key == nil || key.ID <= 0 {
		h.errorResponse(c, http.StatusUnauthorized, "authentication_error", "Invalid API key")
		return
	}
	// Path-only routing may have replaced the key's default group. Use the
	// pre-routing auth snapshot for both model routing and binding checks.
	if pristine, exists := middleware.APIKeyFirstResponsePristine(c); exists {
		if pristine.ID != key.ID || pristine.UserID != key.UserID {
			h.errorResponse(c, http.StatusUnauthorized, "authentication_error", "Invalid API key context")
			return
		}
		key = pristine
	} else if len(key.MultiGroupRoutes) != 0 {
		h.errorResponse(c, http.StatusUnauthorized, "authentication_error", "Missing API key routing context")
		return
	}
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || key.User == nil || subject.UserID != key.UserID || subject.UserID != key.User.ID {
		h.errorResponse(c, http.StatusUnauthorized, "authentication_error", "Invalid user context")
		return
	}
	log := requestLogger(c, "handler.openai_gateway.seedance", zap.Int64("user_id", subject.UserID), zap.Int64("api_key_id", key.ID))
	if !h.ensureResponsesDependencies(c, log) {
		return
	}

	start := requestStartedAt(c)
	var endpoint service.SeedanceEndpoint
	var body []byte
	var info service.SeedanceRequestInfo
	var bound *service.OpenAIVideoTask
	var err error
	isOfficialCreate := false
	switch c.Request.Method {
	case http.MethodPost:
		endpoint = service.SeedanceEndpointCreate
		if body, info, ok = h.readSeedanceRequest(c); !ok {
			return
		}
		if key, ok = h.resolveAPIKeyForModelRequest(c, key, info.Model, false); !ok {
			return
		}
		if service.IsGlobalAIOPCV2OfficialSeedanceModel(info.Model) {
			isOfficialCreate = true
		}
	case http.MethodGet, http.MethodDelete:
		endpoint = service.SeedanceEndpointStatus
		if c.Request.Method == http.MethodDelete {
			endpoint = service.SeedanceEndpointDelete
		}
		id := c.Param("task_id")
		if service.IsGlobalAIOPCV2OfficialSeedancePublicID(id) {
			if c.Request.Method == http.MethodDelete {
				h.errorResponse(c, http.StatusMethodNotAllowed, "invalid_request_error", "Official Seedance tasks cannot be deleted")
				return
			}
			if h.v2Ledger == nil {
				h.errorResponse(c, http.StatusServiceUnavailable, "api_error", "Task accounting unavailable")
				return
			}
			task, lookupErr := h.v2Ledger.GetOfficialSeedanceByPrincipal(c.Request.Context(), key.UserID, key.ID, id)
			if errors.Is(lookupErr, sql.ErrNoRows) {
				h.errorResponse(c, http.StatusNotFound, "not_found_error", "Task not found")
				return
			}
			if lookupErr != nil {
				h.errorResponse(c, http.StatusServiceUnavailable, "api_error", "Task storage unavailable")
				return
			}
			h.serveOfficialSeedanceBound(c, key, task, subject, log)
			return
		}
		if id == "" || id != strings.TrimSpace(id) {
			h.errorResponse(c, http.StatusNotFound, "not_found_error", "Task not found")
			return
		}
		bound, key, err = h.gatewayService.ResolveOwnedSeedanceTask(c.Request.Context(), service.SeedanceTaskKey(id), key, key.User)
		if errors.Is(err, service.ErrSeedanceTaskNotFound) {
			h.errorResponse(c, http.StatusNotFound, "not_found_error", "Task not found")
			return
		}
		if err != nil {
			log.Error("seedance.task_lookup_failed", zap.Error(err))
			h.errorResponse(c, http.StatusServiceUnavailable, "api_error", "Task storage unavailable")
			return
		}
		if !middleware.ApplyResolvedAPIKeyGroup(c, key) {
			return
		}
		info.Model = bound.Model
	default:
		h.errorResponse(c, http.StatusMethodNotAllowed, "invalid_request_error", "Unsupported task operation")
		return
	}
	if key.Group == nil || key.GroupID == nil || key.Group.Platform != service.PlatformOpenAI {
		h.errorResponse(c, http.StatusForbidden, "permission_error", "Seedance requires an OpenAI group")
		return
	}
	ctx := c.Request.Context() // model/binding resolution updates the request's group context
	setOpsRequestContext(c, info.Model, false, body)
	setOpsEndpointContext(c, "", int16(service.RequestTypeSync))
	service.SetActualOpenAIUpstreamEndpoint(c, EndpointSeedanceTasks)
	streamStarted := false
	if endpoint == service.SeedanceEndpointCreate {
		if !h.ensureImageGenerationAllowed(c, key) {
			return
		}
		if moderationBody := info.ModerationBody(); len(moderationBody) > 0 {
			if decision := h.checkSecurityAudit(c, log, key, subject, service.ContentModerationProtocolOpenAIImages, info.Model, moderationBody); decision != nil && !decision.AllowNextStage {
				h.openAISecurityAuditError(c, decision)
				return
			}
		}
		release, acquired := h.acquireImageGenerationSlot(c, false)
		if !acquired {
			return
		}
		if release != nil {
			defer release()
		}
	}
	service.SetOpsLatencyMs(c, service.OpsAuthLatencyMsKey, time.Since(start).Milliseconds())
	userRelease, acquired := h.acquireResponsesUserSlot(c, subject.UserID, subject.Concurrency, false, &streamStarted, log)
	if !acquired {
		return
	}
	if userRelease != nil {
		defer userRelease()
	}
	subscription, _ := middleware.GetSubscriptionFromContext(c)
	if bound == nil && isOfficialCreate && h.handleOfficialSeedanceCreate(c, key, body, info, log) {
		return
	}
	var selection *service.AccountSelectionResult
	var taskKey string
	routingStart := time.Now()
	if bound == nil {
		if err := h.billingCacheService.CheckBillingEligibility(ctx, key.User, key, key.Group, subscription); err != nil {
			status, code, msg, retry := billingErrorDetails(err)
			if retry > 0 {
				c.Header("Retry-After", strconv.Itoa(retry))
			}
			h.errorResponse(c, status, code, msg)
			return
		}
		selection, _, err = h.gatewayService.SelectAccountWithSchedulerForCapabilityForUser(ctx, key.GroupID, "", "", info.Model, nil, service.OpenAIUpstreamTransportHTTPSSE, service.OpenAIEndpointCapabilitySeedance, false, subject.UserID, service.PlatformOpenAI)
	} else {
		taskKey = bound.TaskID
		selection, err = h.gatewayService.SelectSeedanceTaskAccount(ctx, key.GroupID, bound.AccountID, bound.Model, subject.UserID)
	}
	if err != nil {
		markOpsRoutingCapacityLimitedIfNoAvailable(c, err)
		h.errorResponse(c, http.StatusServiceUnavailable, "api_error", "No available Seedance account")
		return
	}
	accountRelease, acquired := h.acquireResponsesAccountSlot(c, key.GroupID, "", selection, false, &streamStarted, log)
	if !acquired {
		return
	}
	if accountRelease != nil {
		defer accountRelease()
	}
	account := selection.Account
	setOpsSelectedAccount(c, account.ID, account.Platform)
	service.SetOpsLatencyMs(c, service.OpsRoutingLatencyMsKey, time.Since(routingStart).Milliseconds())

	// No reservation and no failover. Bind before acknowledging a create; a
	// successful GET must durably settle before its result is exposed.
	var beforeSuccess func(*service.OpenAIForwardResult) error
	var create *service.SeedanceCreate
	if endpoint == service.SeedanceEndpointCreate {
		mapping, _ := h.gatewayService.ResolveChannelMappingAndRestrict(ctx, key.GroupID, info.Model)
		create, err = h.gatewayService.PrepareSeedanceCreate(ctx, account, key, body, info, mapping, start)
		if err != nil {
			if errors.Is(err, service.ErrSeedanceUnsupportedSpec) {
				h.errorResponse(c, http.StatusBadRequest, "invalid_request_error", "Unsupported or unbound Seedance model or resolution")
				return
			}
			log.Warn("seedance.quote_unavailable", zap.Int64("account_id", account.ID), zap.Error(err))
			h.errorResponse(c, http.StatusServiceUnavailable, "api_error", "Seedance pricing unavailable for this specification")
			return
		}
		quote := create.Quote()
		beforeSuccess = func(result *service.OpenAIForwardResult) error {
			persistCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
			defer cancel()
			return h.gatewayService.RecordSeedanceTask(persistCtx, &service.OpenAIVideoTaskRecordInput{Result: result, APIKey: key, User: key.User, Account: account, Quote: &quote, RequestPayloadHash: service.HashUsageRequestPayload(body), ChannelUsageFields: mapping.ToUsageFields(info.Model, result.UpstreamModel)})
		}
	} else if endpoint == service.SeedanceEndpointStatus {
		beforeSuccess = func(result *service.OpenAIForwardResult) error {
			// Settle from the raw Ark observation, not from the reduced client response.
			persistCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
			defer cancel()
			return h.gatewayService.SettleSeedanceTask(persistCtx, &service.OpenAIVideoTaskSettleInput{TaskID: taskKey, StatusBody: result.ResponseBody, APIKey: key, User: key.User, Account: account, Subscription: subscription, APIKeyService: h.apiKeyService, UserAgent: c.GetHeader("User-Agent"), IPAddress: ip.GetClientIP(c), InboundEndpoint: GetInboundEndpoint(c), UpstreamEndpoint: GetUpstreamEndpoint(c, account.Platform)})
		}
	}
	_, err = h.gatewayService.ForwardSeedance(ctx, c, account, endpoint, taskKey, create, beforeSuccess)
	if err != nil {
		log.Warn("seedance.request_failed", zap.Int64("account_id", account.ID), zap.Error(err))
		if !c.Writer.Written() {
			if errors.Is(err, service.ErrSeedanceSettlementPending) {
				c.Header("Retry-After", "2")
				h.errorResponse(c, http.StatusServiceUnavailable, "api_error", "Settlement pending; retry the same task query")
				return
			}
			h.errorResponse(c, http.StatusBadGateway, "api_error", "Failed to process Seedance task")
		}
	}
}

func (h *OpenAIGatewayHandler) readSeedanceRequest(c *gin.Context) ([]byte, service.SeedanceRequestInfo, bool) {
	var info service.SeedanceRequestInfo
	if ct := c.GetHeader("Content-Type"); ct != "" {
		mediaType, _, err := mime.ParseMediaType(ct)
		if err != nil || mediaType != "application/json" {
			h.errorResponse(c, http.StatusUnsupportedMediaType, "invalid_request_error", "Seedance requires application/json")
			return nil, info, false
		}
	}
	body, err := pkghttputil.ReadRequestBodyWithPrealloc(c.Request)
	if err != nil {
		if maxErr, ok := extractMaxBytesError(err); ok {
			h.errorResponse(c, http.StatusRequestEntityTooLarge, "invalid_request_error", buildBodyTooLargeMessage(maxErr.Limit))
		} else {
			h.errorResponse(c, http.StatusBadRequest, "invalid_request_error", "Failed to read request body")
		}
		return nil, info, false
	}
	info, err = service.ParseSeedanceRequest(body)
	if err != nil {
		h.errorResponse(c, http.StatusBadRequest, "invalid_request_error", err.Error())
		return nil, info, false
	}
	return body, info, true
}
