package middleware

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/Wei-Shaw/sub2api/internal/pkg/ip"
	"github.com/Wei-Shaw/sub2api/internal/service"

	"github.com/gin-gonic/gin"
)

// 鉴权和协议处理器共用对客文案，错误码及响应结构仍由各入口决定。
const (
	InsufficientBalanceMessage = "账户余额不足，充值请前往：https://ai.3zapi.com/purchase"
	InvalidAPIKeyMessage       = "API 密钥无效，请检查密钥是否完整或更换密钥"
	APIKeyQuotaMessage         = "API 密钥额度已用完，请调整额度或更换密钥"
	APIKeyExpiredMessage       = "API 密钥已过期，请延长有效期或更换密钥"
	CafeUnavailableMessage     = "网咖账号暂不可用，请稍后重试或联系管理员"
	noSubscriptionMessage      = "当前分组没有有效订阅，请开通订阅或切换分组"
)

func SubscriptionErrorMessage(err error) string {
	switch {
	case errors.Is(err, service.ErrSubscriptionNotFound):
		return noSubscriptionMessage
	case errors.Is(err, service.ErrSubscriptionExpired):
		return "订阅已过期，请续订或切换分组"
	case errors.Is(err, service.ErrSubscriptionSuspended):
		return "订阅已暂停，请联系管理员恢复"
	case errors.Is(err, service.ErrSubscriptionInvalid):
		return "订阅无效或已过期，请检查订阅状态或切换分组"
	case errors.Is(err, service.ErrDailyLimitExceeded):
		return "订阅每日额度已用完，请等额度重置后再试"
	case errors.Is(err, service.ErrWeeklyLimitExceeded):
		return "订阅每周额度已用完，请等额度重置后再试"
	case errors.Is(err, service.ErrMonthlyLimitExceeded):
		return "订阅每月额度已用完，请等额度重置后再试"
	default:
		return "订阅校验失败，请稍后重试或联系管理员"
	}
}

// NewAPIKeyAuthMiddleware 创建 API Key 认证中间件
func NewAPIKeyAuthMiddleware(apiKeyService *service.APIKeyService, subscriptionService *service.SubscriptionService, cfg *config.Config) APIKeyAuthMiddleware {
	return APIKeyAuthMiddleware(apiKeyAuthWithSubscription(apiKeyService, subscriptionService, cfg))
}

// apiKeyAuthWithSubscription API Key认证中间件（支持订阅验证）
//
// 中间件职责分为两层：
//   - 鉴权（Authentication）：验证 Key 有效性、用户状态、IP 限制 —— 始终执行
//   - 计费执行（Billing Enforcement）：过期/配额/订阅/余额检查 —— skipBilling 时整块跳过
//
// /v1/usage 和 /v1/sub2api/billing 端点只需鉴权，不需要计费执行。
// 前者允许过期/配额耗尽的 Key 查询自身用量，后者用于读取当前 Key 的倍率声明。
func apiKeyAuthWithSubscription(apiKeyService *service.APIKeyService, subscriptionService *service.SubscriptionService, cfg *config.Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		videoRead := isVideoRetailRead(c.Request.Method, c.FullPath())
		if videoRead {
			c.Header("Cache-Control", "no-store")
		}
		// ── 1. 提取 API Key ──────────────────────────────────────────

		queryKey := strings.TrimSpace(c.Query("key"))
		queryApiKey := strings.TrimSpace(c.Query("api_key"))
		if queryKey != "" || queryApiKey != "" {
			AbortWithError(c, 400, "api_key_in_query_deprecated", "不再支持通过查询参数传递密钥，请改用 Authorization: Bearer 请求头")
			return
		}

		// 尝试从Authorization header中提取API key (Bearer scheme)
		authHeader := c.GetHeader("Authorization")
		var apiKeyString string

		if authHeader != "" {
			// 验证Bearer scheme
			parts := strings.SplitN(authHeader, " ", 2)
			if len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") {
				apiKeyString = strings.TrimSpace(parts[1])
			}
		}

		if videoRead && apiKeyString == "" {
			AbortWithError(c, http.StatusUnauthorized, "API_KEY_REQUIRED", "缺少 API 密钥，请在 Authorization 请求头中使用 Bearer 格式")
			return
		}

		// 如果Authorization header中没有，尝试从x-api-key header中提取
		if apiKeyString == "" {
			apiKeyString = c.GetHeader("x-api-key")
		}

		// 如果x-api-key header中没有，尝试从x-goog-api-key header中提取（Gemini CLI兼容）
		if apiKeyString == "" {
			apiKeyString = c.GetHeader("x-goog-api-key")
		}

		// 如果所有header都没有API key
		if apiKeyString == "" {
			AbortWithError(c, 401, "API_KEY_REQUIRED", "缺少 API 密钥，请使用 Authorization: Bearer、x-api-key 或 x-goog-api-key 请求头")
			return
		}

		// ── 2. 验证 Key 存在 ─────────────────────────────────────────

		apiKey, err := apiKeyService.GetByKey(c.Request.Context(), apiKeyString)
		if err != nil {
			if errors.Is(err, service.ErrAPIKeyNotFound) {
				AbortWithError(c, 401, "INVALID_API_KEY", InvalidAPIKeyMessage)
				return
			}
			if abortIfAPIKeyLookupClientGone(c) {
				return
			}
			if videoRead {
				AbortWithError(c, http.StatusServiceUnavailable, "VIDEO_RETAIL_UNAVAILABLE", "视频服务数据暂不可用，请稍后重试")
				return
			}
			AbortWithError(c, 500, "INTERNAL_ERROR", "暂时无法验证 API 密钥，请稍后重试")
			return
		}

		// ── 3. 基础鉴权（始终执行） ─────────────────────────────────

		// disabled / 未知状态 → 无条件拦截（expired 和 quota_exhausted 留给计费阶段）
		if !apiKey.IsActive() &&
			apiKey.Status != service.StatusAPIKeyExpired &&
			apiKey.Status != service.StatusAPIKeyQuotaExhausted {
			AbortWithError(c, 401, "API_KEY_DISABLED", "API 密钥已停用，请启用或更换密钥")
			return
		}

		// 检查 IP 限制（白名单/黑名单）
		// 注意：错误信息只暴露当前客户端 IP，避免暴露具体的 IP 限制机制
		if len(apiKey.IPWhitelist) > 0 || len(apiKey.IPBlacklist) > 0 {
			forwardedIPSettings := cfg.ForwardedClientIPSettings()
			clientIP := ip.GetSecurityClientIPWithHeaders(c, forwardedIPSettings.TrustForwardedIP, forwardedIPSettings.Headers)
			allowed, _ := ip.CheckIPRestrictionWithCompiledRules(clientIP, apiKey.CompiledIPWhitelist, apiKey.CompiledIPBlacklist)
			if !allowed {
				if clientIP == "" {
					clientIP = "未知"
				}
				service.MarkOpsClientBusinessLimited(c, service.OpsClientBusinessLimitedReasonIPRestriction)
				AbortWithError(c, 403, "ACCESS_DENIED", fmt.Sprintf("当前 IP（%s）无权访问，请检查密钥的 IP 限制", clientIP))
				return
			}
		}

		// 检查关联的用户
		if apiKey.User == nil {
			AbortWithError(c, 401, "USER_NOT_FOUND", "找不到 API 密钥对应的账户，请更换密钥或联系管理员")
			return
		}

		// 检查用户状态
		if !apiKey.User.IsActive() {
			AbortWithError(c, 401, "USER_INACTIVE", "账户未启用，请联系管理员")
			return
		}
		if videoRead {
			if subscriptionService != nil {
				c.Set(string(ContextKeySubscriptionService), subscriptionService)
			}
			c.Set(string(ContextKeyAPIKey), apiKey)
			c.Set(string(ContextKeyUser), AuthSubject{UserID: apiKey.User.ID, Concurrency: apiKey.User.Concurrency})
			c.Set(string(ContextKeyUserRole), apiKey.User.Role)
			c.Next()
			return
		}
		if apiKey.IsCafeRoomManaged() && apiKey.PinnedAccountID <= 0 {
			AbortWithError(c, http.StatusForbidden, "CAFE_ACCOUNT_UNAVAILABLE", CafeUnavailableMessage)
			return
		}
		billingInfoRequest := c.Request.URL.Path == "/v1/sub2api/billing"
		if cfg.RunMode != config.RunModeSimple && c.Request.URL.Path != "/v1/usage" && !billingInfoRequest {
			apiKey = withUnavailableSubscriptionRouteGroups(c.Request.Context(), apiKey, subscriptionService)
		}
		if !billingInfoRequest {
			if len(apiKey.MultiGroupRoutes) > 0 {
				pristine := *apiKey
				c.Set(string(ContextKeyAPIKeyFirstResponsePristine), &pristine)
			}
			apiKey = resolveAPIKeyForRequest(c, apiKeyService, apiKey)
			if apiKey == nil {
				AbortWithError(c, http.StatusForbidden, "NO_MATCHING_GROUP_ROUTE", "没有匹配的分组线路，请检查接口或切换分组")
				return
			}
		}
		if abortIfAPIKeyGroupUnavailable(c, apiKey) {
			return
		}
		if abortIfAPIKeyGroupNotAllowed(c, apiKey) {
			return
		}
		// ── 4. SimpleMode → early return ─────────────────────────────

		if cfg.RunMode == config.RunModeSimple {
			SetAPIKeyContext(c, apiKey)
			c.Set(string(ContextKeyUser), AuthSubject{
				UserID:      apiKey.User.ID,
				Concurrency: apiKey.User.Concurrency,
			})
			c.Set(string(ContextKeyUserRole), apiKey.User.Role)
			if !billingInfoRequest {
				_ = apiKeyService.TouchLastUsed(c.Request.Context(), apiKey.ID)
			}
			c.Next()
			if !billingInfoRequest && !IsAPIKeyFirstResponseDispatcher(c) {
				applyAPIKeyRouteCooldownAfterRequest(c, apiKeyService, currentAPIKeyFromContext(c, apiKey))
			}
			return
		}

		// ── 5. 加载订阅（订阅模式时始终加载） ───────────────────────

		// 已创建的异步生图任务必须可由原 API Key 查询，即使生成已耗尽余额或额度。
		skipBilling := c.Request.URL.Path == "/v1/usage" || billingInfoRequest || isAsyncImageTaskRead(c.Request.Method, c.Request.URL.Path)

		var subscription *service.UserSubscription
		deferGroupBilling := shouldDeferGroupBilling(c, apiKey)
		isSubscriptionType := apiKey.Group != nil && apiKey.Group.IsSubscriptionType()

		if !deferGroupBilling && isSubscriptionType && subscriptionService != nil && !billingInfoRequest {
			sub, subErr := subscriptionService.GetActiveSubscription(
				c.Request.Context(),
				apiKey.User.ID,
				apiKey.Group.ID,
			)
			if subErr != nil {
				if !skipBilling {
					AbortWithError(c, 403, "SUBSCRIPTION_NOT_FOUND", noSubscriptionMessage)
					return
				}
				// skipBilling: 订阅不存在也放行，handler 会返回可用的数据
			} else {
				subscription = sub
			}
		}

		// ── 6. 计费执行（skipBilling 时整块跳过） ────────────────────

		if !skipBilling {
			// Key 状态检查
			switch apiKey.Status {
			case service.StatusAPIKeyQuotaExhausted:
				abortWithAPIKeyQuotaError(c)
				return
			case service.StatusAPIKeyExpired:
				AbortWithError(c, 403, "API_KEY_EXPIRED", APIKeyExpiredMessage)
				return
			}

			// 运行时过期/配额检查（即使状态是 active，也要检查时间和用量）
			if apiKey.IsExpired() {
				AbortWithError(c, 403, "API_KEY_EXPIRED", APIKeyExpiredMessage)
				return
			}
			if apiKey.IsQuotaExhausted() {
				abortWithAPIKeyQuotaError(c)
				return
			}

			if !deferGroupBilling && !enforceGroupBilling(c, apiKey, subscription, subscriptionService, skipBilling) {
				return
			}
		}

		// ── 7. 设置上下文 → Next ─────────────────────────────────────

		if subscriptionService != nil {
			c.Set(string(ContextKeySubscriptionService), subscriptionService)
		}
		if deferGroupBilling {
			c.Set(string(ContextKeyDeferredGroupBilling), true)
		}
		if subscription != nil {
			c.Set(string(ContextKeySubscription), subscription)
		}
		SetAPIKeyContext(c, apiKey)
		concurrency := apiKey.User.Concurrency
		if !skipBilling {
			ctx, limit, err := apiKeyService.CaptureVIPRequest(c.Request.Context(), apiKey.User)
			if err != nil {
				AbortWithError(c, http.StatusServiceUnavailable, "BILLING_UNAVAILABLE", "Unable to determine request pricing")
				return
			}
			c.Request = c.Request.WithContext(ctx)
			concurrency = limit
		}
		c.Set(string(ContextKeyUser), AuthSubject{
			UserID:      apiKey.User.ID,
			Concurrency: concurrency,
		})
		c.Set(string(ContextKeyUserRole), apiKey.User.Role)
		if !billingInfoRequest {
			_ = apiKeyService.TouchLastUsed(c.Request.Context(), apiKey.ID)
		}

		c.Next()
		if !billingInfoRequest && !IsAPIKeyFirstResponseDispatcher(c) {
			applyAPIKeyRouteCooldownAfterRequest(c, apiKeyService, currentAPIKeyFromContext(c, apiKey))
		}
	}
}

// Only cancellation of the original request identifies a disconnect. Request
// and lookup deadlines remain internal errors.
func abortIfAPIKeyLookupClientGone(c *gin.Context) bool {
	if errors.Is(c.Request.Context().Err(), context.Canceled) {
		c.AbortWithStatus(499)
		return true
	}
	return false
}

func withUnavailableSubscriptionRouteGroups(ctx context.Context, apiKey *service.APIKey, subscriptionService *service.SubscriptionService) *service.APIKey {
	if apiKey == nil || subscriptionService == nil || len(apiKey.MultiGroupRoutes) == 0 {
		return apiKey
	}
	userID := apiKey.UserID
	if userID <= 0 && apiKey.User != nil {
		userID = apiKey.User.ID
	}
	if userID <= 0 {
		return apiKey
	}

	groups := make(map[int64]*service.Group, len(apiKey.MultiGroupRouteGroups)+1)
	if service.IsGroupContextValid(apiKey.Group) {
		groups[apiKey.Group.ID] = apiKey.Group
	}
	for _, group := range apiKey.MultiGroupRouteGroups {
		if service.IsGroupContextValid(group) {
			groups[group.ID] = group
		}
	}

	groupIDs := make(map[int64]struct{}, len(apiKey.MultiGroupRoutes)+1)
	for _, route := range apiKey.MultiGroupRoutes {
		if route.Enabled && route.GroupID > 0 {
			groupIDs[route.GroupID] = struct{}{}
		}
	}
	if apiKey.GroupID != nil && *apiKey.GroupID > 0 {
		groupIDs[*apiKey.GroupID] = struct{}{}
	}

	unavailable := make(map[int64]struct{})
	for groupID := range groupIDs {
		group := groups[groupID]
		if group == nil || !group.IsActive() || !group.IsSubscriptionType() {
			continue
		}
		subscription, err := subscriptionService.GetActiveSubscription(ctx, userID, groupID)
		if err != nil {
			if isSkippableSubscriptionRouteError(err) {
				unavailable[groupID] = struct{}{}
			}
			continue
		}
		_, err = subscriptionService.ValidateAndCheckLimits(subscription, group)
		if isSkippableSubscriptionRouteError(err) {
			unavailable[groupID] = struct{}{}
		}
	}
	return apiKey.WithUnavailableRouteGroups(unavailable)
}

func isSkippableSubscriptionRouteError(err error) bool {
	return errors.Is(err, service.ErrSubscriptionNotFound) ||
		errors.Is(err, service.ErrSubscriptionExpired) ||
		errors.Is(err, service.ErrSubscriptionSuspended)
}

func abortWithAPIKeyQuotaError(c *gin.Context) {
	const message = APIKeyQuotaMessage
	if isOpenAIResponsesAPIKeyRequest(c) {
		abortWithOpenAIQuotaError(c, http.StatusTooManyRequests, message)
		return
	}
	AbortWithError(c, http.StatusTooManyRequests, "API_KEY_QUOTA_EXHAUSTED", message)
}

func isOpenAIResponsesAPIKeyRequest(c *gin.Context) bool {
	if c == nil || c.Request == nil || c.Request.URL == nil {
		return false
	}
	path := strings.TrimRight(strings.ToLower(strings.TrimSpace(c.Request.URL.Path)), "/")
	if !isModelAwareBillingEndpoint(path) {
		return false
	}
	for _, root := range []string{
		"/v1/responses",
		"/responses",
		"/backend-api/codex/responses",
	} {
		if path == root || strings.HasPrefix(path, root+"/") {
			return true
		}
	}
	return false
}

// SetAPIKeyContext stores the effective API key and updates request-scoped
// group/account-pool context used by downstream services.
func SetAPIKeyContext(c *gin.Context, apiKey *service.APIKey) {
	if c == nil || apiKey == nil {
		return
	}
	c.Set(string(ContextKeyAPIKey), apiKey)
	ctx := context.WithValue(c.Request.Context(), ctxkey.APIKeyOpenAIFastPolicy, service.NormalizeAPIKeyOpenAIFastPolicy(apiKey.OpenAIFastPolicy))
	c.Request = c.Request.WithContext(ctx)
	setAPIKeyAccountPoolContext(c, apiKey)
	if apiKey.PinnedAccountID > 0 {
		ctx := context.WithValue(c.Request.Context(), ctxkey.APIKeyPinnedAccountID, apiKey.PinnedAccountID)
		c.Request = c.Request.WithContext(ctx)
	}
	setGroupContext(c, apiKey.Group)
}

const (
	VideoRetailPricesPath  = "/v1/sub2api/video/prices"
	VideoRetailReceiptPath = "/v1/sub2api/video/:provider/tasks/:id/receipt"
)

func isVideoRetailRead(method, route string) bool {
	return method == http.MethodGet && (route == VideoRetailPricesPath || route == VideoRetailReceiptPath)
}

func isAsyncImageTaskRead(method, path string) bool {
	if method != http.MethodGet {
		return false
	}
	return strings.HasPrefix(path, "/v1/images/tasks/") || strings.HasPrefix(path, "/images/tasks/")
}

func isOfficialSeedanceTaskRead(method, path string) bool {
	if method != http.MethodGet || !service.IsSeedanceTasksPath(path) {
		return false
	}
	for _, prefix := range []string{"/api/v3/contents/generations/tasks/", "/v3/contents/generations/tasks/", "/v1/contents/generations/tasks/", "/contents/generations/tasks/"} {
		if id, ok := strings.CutPrefix(path, prefix); ok {
			return service.IsGlobalAIOPCV2OfficialSeedancePublicID(id)
		}
	}
	return false
}

// GetAPIKeyFromContext 从上下文中获取API key
func GetAPIKeyFromContext(c *gin.Context) (*service.APIKey, bool) {
	value, exists := c.Get(string(ContextKeyAPIKey))
	if !exists {
		return nil, false
	}
	apiKey, ok := value.(*service.APIKey)
	return apiKey, ok
}

// GetSubscriptionFromContext 从上下文中获取订阅信息
func GetSubscriptionFromContext(c *gin.Context) (*service.UserSubscription, bool) {
	value, exists := c.Get(string(ContextKeySubscription))
	if !exists {
		return nil, false
	}
	subscription, ok := value.(*service.UserSubscription)
	return subscription, ok
}

func setSubscriptionContext(c *gin.Context, subscription *service.UserSubscription) {
	if c == nil {
		return
	}
	if subscription == nil {
		c.Set(string(ContextKeySubscription), nil)
		return
	}
	c.Set(string(ContextKeySubscription), subscription)
}

// ResolveAPIKeyForModelRequest applies model-aware routing for a parsed request.
// Gateway route wrappers and protocol handlers may both call this helper; the
// first successful decision is memoized in gin.Context so breaker leases and
// the effective platform remain stable for the whole request.
func ResolveAPIKeyForModelRequest(c *gin.Context, apiKeyService *service.APIKeyService, apiKey *service.APIKey, requestedModel string, imageIntent bool) (*service.APIKey, bool) {
	if c == nil || apiKeyService == nil || apiKey == nil {
		return apiKey, true
	}
	if abortAPIKeyRouteRetryIfStopped(c) {
		unused := apiKey
		if cached, ok := cachedAPIKeyModelResolution(c, apiKey, requestedModel); ok {
			unused = cached
		}
		releaseUnusedAPIKeyRouteProbe(c, apiKeyService, unused)
		return nil, false
	}
	if resolved, ok := cachedAPIKeyModelResolution(c, apiKey, requestedModel); ok {
		return resolved, true
	}
	if !service.IsGroupContextValid(apiKey.Group) && len(apiKey.MultiGroupRoutes) == 0 && apiKey.PinnedAccountID <= 0 {
		// Direct handler callers may carry the legacy, partially hydrated single
		// group snapshot. Authentication owns availability validation; do not let
		// this compatibility case bypass multi-group or pinned route resolution.
		cacheAPIKeyModelResolution(c, apiKey, requestedModel)
		return apiKey, true
	}
	forcePlatform, _ := GetForcePlatformFromContext(c)
	resolved, err := apiKeyService.ResolveForModelRequestWithRetry(c.Request.Context(), apiKey, c.Request.URL.Path, forcePlatform, requestedModel, imageIntent)
	accepted := false
	defer func() {
		if !accepted {
			c.Set(contextKeyAPIKeyRouteLocalTerminal, true)
			releaseUnusedAPIKeyRouteProbe(c, apiKeyService, resolved)
		}
	}()
	if abortAPIKeyRouteRetryIfStopped(c) {
		return nil, false
	}
	if err != nil {
		if errors.Is(err, service.ErrAPIKeyRouteTemporarilyUnavailable) {
			c.Header("Retry-After", "5")
			AbortWithError(c, http.StatusServiceUnavailable, "GROUP_ROUTE_TEMPORARILY_UNAVAILABLE", "匹配的分组线路暂不可用，请稍后重试")
		} else {
			AbortWithError(c, http.StatusRequestTimeout, "REQUEST_TIMEOUT", "选择分组线路时请求已取消，请重新发送请求")
		}
		return nil, false
	}
	if resolved == nil {
		AbortWithError(c, http.StatusForbidden, "NO_MATCHING_GROUP_ROUTE", "没有匹配的分组线路，请检查模型和接口或切换分组")
		return nil, false
	}
	// Select the concrete scheduler bucket without changing the stored composite group,
	// its ID, billing policy, model rules or other request snapshots.
	resolved = apiKeyService.ResolveMiniMaxCompositeRequest(c.Request.Context(), resolved, c.Request.URL.Path, forcePlatform, requestedModel, imageIntent)
	if !ApplyResolvedAPIKeyGroup(c, resolved) {
		return nil, false
	}
	if abortAPIKeyRouteRetryIfStopped(c) {
		return nil, false
	}
	cacheAPIKeyModelResolution(c, resolved, requestedModel)
	accepted = true
	return resolved, true
}

// ApplyResolvedAPIKeyGroup checks membership and applies billing/subscription context
// for a group already resolved by model routing or by an owned task binding.
func ApplyResolvedAPIKeyGroup(c *gin.Context, resolved *service.APIKey) bool {
	if abortIfAPIKeyGroupUnavailable(c, resolved) || abortIfAPIKeyGroupNotAllowed(c, resolved) {
		return false
	}
	SetAPIKeyContext(c, resolved)
	if shouldEnforceDeferredGroupBilling(c) {
		subscriptionService, _ := subscriptionServiceFromContext(c)
		return enforceGroupBilling(c, resolved, nil, subscriptionService, false)
	}
	return refreshSubscriptionContextForResolvedAPIKey(c, resolved)
}

const contextKeyAPIKeyRouteLocalTerminal = "api_key_route_local_terminal"
const contextKeyAPIKeyRouteReleasedProbes = "api_key_route_released_probes"

func releaseUnusedAPIKeyRouteProbe(c *gin.Context, apiKeyService *service.APIKeyService, apiKey *service.APIKey) {
	if apiKey == nil || apiKey.RouteBreakerLease == nil || !apiKey.RouteBreakerLease.HalfOpen {
		return
	}
	released, _ := c.Get(contextKeyAPIKeyRouteReleasedProbes)
	leases, _ := released.(map[service.APIKeyRouteBreakerLease]struct{})
	if leases == nil {
		leases = make(map[service.APIKeyRouteBreakerLease]struct{})
		c.Set(contextKeyAPIKeyRouteReleasedProbes, leases)
	}
	lease := *apiKey.RouteBreakerLease
	if _, exists := leases[lease]; exists {
		return
	}
	leases[lease] = struct{}{}
	apiKeyService.ReleaseUnusedAPIKeyRouteBreakerProbe(c.Request.Context(), apiKey)
}

const resolvingUpgradedSocket = "api_key_resolving_upgraded_socket"

// ContextKeyWSRouteDenial 保存握手后分组或计费校验拒绝时的对客提示。
const ContextKeyWSRouteDenial = "api_key_ws_route_denial"

// ResolveAPIKeyForUpgradedWebSocket runs the same checks after a successful
// handshake. The caller reports denials on the socket, not the HTTP writer.
func ResolveAPIKeyForUpgradedWebSocket(c *gin.Context, svc *service.APIKeyService, key *service.APIKey, model string, imageIntent bool) (*service.APIKey, bool) {
	c.Set(resolvingUpgradedSocket, true)
	defer c.Set(resolvingUpgradedSocket, false)
	return ResolveAPIKeyForModelRequest(c, svc, key, model, imageIntent)
}

func abortAPIKeyRouteRetryIfStopped(c *gin.Context) bool {
	if c.IsAborted() || (c.Writer.Written() && !c.GetBool(resolvingUpgradedSocket)) {
		c.Set(contextKeyAPIKeyRouteLocalTerminal, true)
		c.Abort()
		return true
	}
	if c.Request.Context().Err() != nil {
		c.Set(contextKeyAPIKeyRouteLocalTerminal, true)
		AbortWithError(c, http.StatusRequestTimeout, "REQUEST_TIMEOUT", "选择分组线路时请求已取消，请重新发送请求")
		return true
	}
	return false
}

const contextKeyAPIKeyModelResolution = "api_key_model_resolution"

type apiKeyModelResolution struct {
	apiKeyID       int64
	apiKey         string
	requestedModel string
	resolved       *service.APIKey
}

// cachedAPIKeyModelResolution returns the request's first successful
// model-aware route selection. Gateway route wrappers and protocol handlers
// both call ResolveAPIKeyForModelRequest after parsing the same body; reusing
// that decision keeps breaker leases and platform dispatch request-scoped.
func cachedAPIKeyModelResolution(c *gin.Context, apiKey *service.APIKey, requestedModel string) (*service.APIKey, bool) {
	if c == nil || apiKey == nil {
		return nil, false
	}
	value, exists := c.Get(contextKeyAPIKeyModelResolution)
	if !exists {
		return nil, false
	}
	entry, ok := value.(apiKeyModelResolution)
	if !ok || entry.resolved == nil {
		return nil, false
	}
	if entry.apiKeyID != apiKey.ID ||
		entry.apiKey != apiKey.Key ||
		entry.requestedModel != strings.TrimSpace(requestedModel) {
		return nil, false
	}
	return entry.resolved, true
}

func cacheAPIKeyModelResolution(c *gin.Context, apiKey *service.APIKey, requestedModel string) {
	if c == nil || apiKey == nil {
		return
	}
	c.Set(contextKeyAPIKeyModelResolution, apiKeyModelResolution{
		apiKeyID:       apiKey.ID,
		apiKey:         apiKey.Key,
		requestedModel: strings.TrimSpace(requestedModel),
		resolved:       apiKey,
	})
}

func refreshSubscriptionContextForResolvedAPIKey(c *gin.Context, apiKey *service.APIKey) bool {
	if c == nil || apiKey == nil || apiKey.Group == nil || !apiKey.Group.IsSubscriptionType() {
		setSubscriptionContext(c, nil)
		return true
	}
	subscriptionService, ok := subscriptionServiceFromContext(c)
	if !ok {
		return true
	}
	userID := apiKey.UserID
	if userID <= 0 && apiKey.User != nil {
		userID = apiKey.User.ID
	}
	subscription, err := subscriptionService.GetActiveSubscription(c.Request.Context(), userID, apiKey.Group.ID)
	if err != nil {
		if c.Request != nil && c.Request.URL != nil && c.Request.URL.Path == "/v1/usage" {
			setSubscriptionContext(c, nil)
			return true
		}
		AbortWithError(c, 403, "SUBSCRIPTION_NOT_FOUND", noSubscriptionMessage)
		return false
	}
	if needsMaintenance, validateErr := subscriptionService.ValidateAndCheckLimits(subscription, apiKey.Group); validateErr != nil {
		code := "SUBSCRIPTION_INVALID"
		status := 403
		if errors.Is(validateErr, service.ErrDailyLimitExceeded) ||
			errors.Is(validateErr, service.ErrWeeklyLimitExceeded) ||
			errors.Is(validateErr, service.ErrMonthlyLimitExceeded) {
			code = "USAGE_LIMIT_EXCEEDED"
			status = 429
		}
		AbortWithError(c, status, code, SubscriptionErrorMessage(validateErr))
		return false
	} else if needsMaintenance {
		maintenanceCopy := *subscription
		subscriptionService.DoWindowMaintenance(&maintenanceCopy)
	}
	setSubscriptionContext(c, subscription)
	return true
}

func shouldDeferGroupBilling(c *gin.Context, apiKey *service.APIKey) bool {
	if c == nil || c.Request == nil || c.Request.URL == nil || apiKey == nil || len(apiKey.MultiGroupRoutes) == 0 {
		return false
	}
	if c.Request.URL.Path == "/v1/usage" {
		return false
	}
	return isModelAwareBillingEndpoint(c.Request.URL.Path)
}

func shouldEnforceDeferredGroupBilling(c *gin.Context) bool {
	if c == nil {
		return false
	}
	value, exists := c.Get(string(ContextKeyDeferredGroupBilling))
	if !exists {
		return false
	}
	enabled, _ := value.(bool)
	return enabled
}

func isModelAwareBillingEndpoint(path string) bool {
	path = strings.TrimRight(strings.ToLower(strings.TrimSpace(path)), "/")
	switch {
	case service.IsSeedanceTasksPath(path), service.IsGlobalAIOPCV2TasksPath(path):
		return true
	case path == "/v1/messages":
		return true
	case path == "/v1/messages/count_tokens":
		return true
	case strings.HasPrefix(path, "/v1/responses"), strings.HasPrefix(path, "/responses"), strings.HasPrefix(path, "/backend-api/codex/responses"):
		return true
	case path == "/v1/chat/completions" || path == "/chat/completions":
		return true
	case path == "/v1/embeddings" || path == "/embeddings":
		return true
	case path == "/v1/images/generations/async" || strings.HasPrefix(path, "/v1/images/tasks/imgtask_grok_"):
		return true
	case path == "/v1/images/generations" || path == "/images/generations":
		return true
	case path == "/v1/images/edits" || path == "/images/edits":
		return true
	case path == "/v1/midjourney/generations" || path == "/midjourney/generations" || service.IsMidjourneyActionPath(path) || strings.HasPrefix(path, "/v1/midjourney/tasks/"):
		return true
	case strings.HasPrefix(path, "/v1beta/models/") || strings.HasPrefix(path, "/antigravity/v1beta/models/"):
		return true
	default:
		return false
	}
}

func subscriptionServiceFromContext(c *gin.Context) (*service.SubscriptionService, bool) {
	if c == nil {
		return nil, false
	}
	value, exists := c.Get(string(ContextKeySubscriptionService))
	if !exists {
		return nil, false
	}
	subscriptionService, ok := value.(*service.SubscriptionService)
	return subscriptionService, ok && subscriptionService != nil
}

func enforceGroupBilling(c *gin.Context, apiKey *service.APIKey, subscription *service.UserSubscription, subscriptionService *service.SubscriptionService, skipBilling bool) bool {
	if skipBilling {
		return true
	}
	if apiKey == nil || apiKey.User == nil {
		return true
	}
	if apiKey.Group != nil && apiKey.Group.IsSubscriptionType() && subscriptionService != nil {
		if subscription == nil {
			userID := apiKey.UserID
			if userID <= 0 {
				userID = apiKey.User.ID
			}
			sub, err := subscriptionService.GetActiveSubscription(c.Request.Context(), userID, apiKey.Group.ID)
			if err != nil {
				AbortWithError(c, 403, "SUBSCRIPTION_NOT_FOUND", noSubscriptionMessage)
				return false
			}
			subscription = sub
		}
		needsMaintenance, validateErr := subscriptionService.ValidateAndCheckLimits(subscription, apiKey.Group)
		if validateErr != nil {
			code := "SUBSCRIPTION_INVALID"
			status := 403
			if errors.Is(validateErr, service.ErrDailyLimitExceeded) ||
				errors.Is(validateErr, service.ErrWeeklyLimitExceeded) ||
				errors.Is(validateErr, service.ErrMonthlyLimitExceeded) {
				code = "USAGE_LIMIT_EXCEEDED"
				status = 429
			}
			AbortWithError(c, status, code, SubscriptionErrorMessage(validateErr))
			return false
		}
		if needsMaintenance {
			maintenanceCopy := *subscription
			subscriptionService.DoWindowMaintenance(&maintenanceCopy)
		}
		setSubscriptionContext(c, subscription)
		return true
	}
	setSubscriptionContext(c, nil)
	// A V2 hold can consume the remaining balance. Only exempt the balance
	// check for official Seedance reads; expiry, quota and group checks still apply.
	if c.Request != nil && (service.IsGlobalAIOPCV2TasksPath(c.Request.URL.Path) || isOfficialSeedanceTaskRead(c.Request.Method, c.Request.URL.Path)) {
		return true
	}
	if apiKey.User.Balance <= 0 {
		AbortWithError(c, 403, "INSUFFICIENT_BALANCE", InsufficientBalanceMessage)
		return false
	}
	return true
}

func setGroupContext(c *gin.Context, group *service.Group) {
	if !service.IsGroupContextValid(group) {
		return
	}
	if existing, ok := c.Request.Context().Value(ctxkey.Group).(*service.Group); ok && existing != nil && existing.ID == group.ID && existing.Platform == group.Platform && service.IsGroupContextValid(existing) {
		return
	}
	ctx := context.WithValue(c.Request.Context(), ctxkey.Group, group)
	c.Request = c.Request.WithContext(ctx)
}

func setAPIKeyAccountPoolContext(c *gin.Context, apiKey *service.APIKey) {
	if c == nil || apiKey == nil || c.Request == nil {
		return
	}
	userID := apiKey.UserID
	if userID <= 0 && apiKey.User != nil {
		userID = apiKey.User.ID
	}
	ctx := context.WithValue(c.Request.Context(), ctxkey.APIKeyAccountPoolStrategy, service.NormalizeAccountPoolStrategy(apiKey.AccountPoolStrategy))
	ctx = context.WithValue(ctx, ctxkey.APIKeyUserID, userID)
	c.Request = c.Request.WithContext(ctx)
}

func abortIfAPIKeyGroupUnavailable(c *gin.Context, apiKey *service.APIKey) bool {
	code, message, ok := validateAPIKeyGroupAvailable(apiKey)
	if ok {
		return false
	}
	service.MarkOpsClientBusinessLimited(c, service.OpsClientBusinessLimitedReasonAPIKeyGroupUnavailable)
	AbortWithError(c, 403, code, message)
	return true
}

func abortIfAPIKeyGroupNotAllowed(c *gin.Context, apiKey *service.APIKey) bool {
	if validateAPIKeyGroupAllowed(apiKey) {
		return false
	}
	service.MarkOpsClientBusinessLimited(c, service.OpsClientBusinessLimitedReasonAPIKeyGroupUnavailable)
	AbortWithError(c, 403, "GROUP_NOT_ALLOWED", "当前账户无权使用此专属分组，请切换分组或联系管理员")
	return true
}

func validateAPIKeyGroupAllowed(apiKey *service.APIKey) bool {
	if apiKey == nil || apiKey.GroupID == nil || apiKey.User == nil || apiKey.Group == nil {
		return true
	}
	group := apiKey.Group
	if group.IsSubscriptionType() {
		return true
	}
	return apiKey.User.CanBindGroup(group.ID, group.IsExclusive)
}

func validateAPIKeyGroupAvailable(apiKey *service.APIKey) (string, string, bool) {
	if apiKey == nil || apiKey.GroupID == nil {
		return "", "", true
	}
	group := apiKey.Group
	if group == nil || strings.EqualFold(group.Status, "deleted") {
		return "GROUP_DELETED", "API 密钥所属分组已删除，请切换分组", false
	}
	if !group.IsActive() {
		return "GROUP_DISABLED", "API 密钥所属分组已停用，请切换分组", false
	}
	return "", "", true
}

func resolveAPIKeyForRequest(c *gin.Context, apiKeyService *service.APIKeyService, apiKey *service.APIKey) *service.APIKey {
	if apiKeyService == nil || apiKey == nil {
		return apiKey
	}
	forcePlatform, _ := GetForcePlatformFromContext(c)
	return apiKeyService.ResolveForRequest(c.Request.Context(), apiKey, c.Request.URL.Path, forcePlatform)
}

func applyAPIKeyRouteCooldownAfterRequest(c *gin.Context, apiKeyService *service.APIKeyService, apiKey *service.APIKey) {
	if c == nil || apiKeyService == nil || apiKey == nil || apiKey.GroupID == nil || len(apiKey.MultiGroupRoutes) == 0 {
		return
	}
	if terminal, _ := c.Get(contextKeyAPIKeyRouteLocalTerminal); terminal == true {
		return
	}
	groupID := *apiKey.GroupID
	cooldownSeconds, ok := apiKey.RouteCooldownSeconds(groupID)
	if !ok {
		return
	}
	if IsAPIKeyRouteCooldownMarked(c) || shouldCooldownAPIKeyRoute(c.Writer.Status()) {
		apiKeyService.MarkRouteGroupCooldown(c.Request.Context(), apiKey, groupID, cooldownSeconds)
	}
	if routeBreakerFailureStatus(c) {
		apiKeyService.RecordAPIKeyRouteBreakerFailure(c.Request.Context(), apiKey)
		return
	}
	if c.Writer.Status() < http.StatusBadRequest {
		apiKeyService.ClearRouteGroupCooldown(c.Request.Context(), apiKey, groupID)
		apiKeyService.RecordAPIKeyRouteBreakerSuccess(c.Request.Context(), apiKey)
		return
	}
	// Business and unclassified client failures must not strand a half-open probe.
	apiKeyService.ReleaseAPIKeyRouteBreakerProbe(c.Request.Context(), apiKey)
}

func currentAPIKeyFromContext(c *gin.Context, fallback *service.APIKey) *service.APIKey {
	if current, ok := GetAPIKeyFromContext(c); ok && current != nil {
		return current
	}
	return fallback
}

func shouldCooldownAPIKeyRoute(status int) bool {
	return status == http.StatusTooManyRequests || status == 529 || status >= http.StatusInternalServerError
}

func routeBreakerFailureStatus(c *gin.Context) bool {
	if c == nil {
		return false
	}
	// A successful final response always clears the selected route, even when
	// an intermediate failover left an upstream status in the Ops context.
	finalStatus := c.Writer.Status()
	markedStatus, marked := APIKeyRouteBreakerMarkedStatus(c)
	if !marked && finalStatus < http.StatusBadRequest {
		return false
	}
	if upstreamValue, exists := c.Get(service.OpsUpstreamStatusCodeKey); exists {
		if upstreamStatus, ok := upstreamValue.(int); ok && upstreamStatus > 0 {
			return shouldCooldownAPIKeyRoute(upstreamStatus)
		}
	}
	if marked {
		return shouldCooldownAPIKeyRoute(markedStatus)
	}
	switch finalStatus {
	case http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout, 529:
		return true
	default:
		return false
	}
}
