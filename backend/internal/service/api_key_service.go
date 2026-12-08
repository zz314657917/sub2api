package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/domain"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/ip"
	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
	"github.com/dgraph-io/ristretto"
	"golang.org/x/sync/singleflight"
)

var (
	ErrAPIKeyNotFound  = infraerrors.NotFound("API_KEY_NOT_FOUND", "api key not found")
	ErrGroupNotAllowed = infraerrors.Forbidden("GROUP_NOT_ALLOWED", "user is not allowed to bind this group")
	// ErrAPIKeyExists is used by repositories for unique-constraint errors.
	ErrAPIKeyExists = infraerrors.Conflict("API_KEY_EXISTS", "api key already exists")
	// ErrAPIKeyUnavailable is the public rejection for invalid or duplicate custom keys.
	ErrAPIKeyUnavailable  = infraerrors.BadRequest("API_KEY_UNAVAILABLE", "unable to use this key, please choose another")
	ErrAPIKeyTooShort     = infraerrors.BadRequest("API_KEY_TOO_SHORT", "api key must be at least 16 characters")
	ErrAPIKeyInvalidChars = infraerrors.BadRequest("API_KEY_INVALID_CHARS", "api key can only contain letters, numbers, underscores, and hyphens")
	ErrAPIKeyRateLimited  = infraerrors.TooManyRequests("API_KEY_RATE_LIMITED", "too many failed attempts, please try again later")
	ErrInvalidIPPattern   = infraerrors.BadRequest("INVALID_IP_PATTERN", "invalid IP or CIDR pattern")
	// ErrAPIKeyExpired        = infraerrors.Forbidden("API_KEY_EXPIRED", "api key has expired")
	ErrAPIKeyExpired = infraerrors.Forbidden("API_KEY_EXPIRED", "api key 已过期")
	// ErrAPIKeyQuotaExhausted = infraerrors.TooManyRequests("API_KEY_QUOTA_EXHAUSTED", "api key quota exhausted")
	ErrAPIKeyQuotaExhausted = infraerrors.TooManyRequests("API_KEY_QUOTA_EXHAUSTED", "api key 额度已用完")

	// Rate limit errors
	ErrAPIKeyRateLimit5hExceeded         = infraerrors.TooManyRequests("API_KEY_RATE_5H_EXCEEDED", "api key 5小时限额已用完")
	ErrAPIKeyRateLimit1dExceeded         = infraerrors.TooManyRequests("API_KEY_RATE_1D_EXCEEDED", "api key 日限额已用完")
	ErrAPIKeyRateLimit7dExceeded         = infraerrors.TooManyRequests("API_KEY_RATE_7D_EXCEEDED", "api key 7天限额已用完")
	ErrAPIKeyRouteInvalid                = infraerrors.BadRequest("API_KEY_ROUTE_INVALID", "api key multi-group route is invalid")
	ErrAPIKeyModelPatternsManagedByGroup = infraerrors.BadRequest("API_KEY_MODEL_PATTERNS_MANAGED_BY_GROUP", "model patterns are managed by the group administrator")
	ErrAPIKeyPoolStrategyInvalid         = infraerrors.BadRequest("API_KEY_POOL_STRATEGY_INVALID", "api key account pool strategy is invalid")
	ErrAPIKeyDefaultProtected            = infraerrors.Forbidden("API_KEY_DEFAULT_PROTECTED", "默认 API Key 不能删除，可修改它的分组或模型路由")
	ErrCafeManagedKeyProtected           = infraerrors.Forbidden("CAFE_MANAGED_KEY_PROTECTED", "cafe managed API keys only allow name, IP restriction and active/inactive status updates")
	ErrCafeManagedKeyStatusInvalid       = infraerrors.BadRequest("CAFE_MANAGED_KEY_STATUS_INVALID", "cafe managed API key status must be active or inactive")
	ErrCafeManagedKeyStateUnavailable    = infraerrors.Conflict("CAFE_MANAGED_KEY_STATE_UNAVAILABLE", "cafe managed API key state cannot be changed safely")
	ErrCafeManagedKeyEnableUnavailable   = infraerrors.Forbidden("CAFE_MANAGED_KEY_ENABLE_UNAVAILABLE", "cafe managed API key cannot be enabled while its room entitlement is unavailable")
	ErrCafeAccountUnavailable            = infraerrors.Forbidden("CAFE_ACCOUNT_UNAVAILABLE", "the cafe account is temporarily unavailable")
	ErrDefaultKeyFallbackGroupRequired   = infraerrors.BadRequest("DEFAULT_KEY_FALLBACK_GROUP_REQUIRED", "请先在系统设置中选择默认 Key 兜底分组")
	ErrDefaultKeyFallbackGroupInvalid    = infraerrors.BadRequest("DEFAULT_KEY_FALLBACK_GROUP_INVALID", "默认 Key 兜底分组不存在或未启用")
)

const (
	apiKeyMaxErrorsPerHour = 20
	// Match the persistence schema's API key length limit. Custom keys are ASCII.
	apiKeyMaxCustomKeyLength = 128
	apiKeyLastUsedMinTouch   = 30 * time.Second
	// DB 写失败后的短退避，避免请求路径持续同步重试造成写风暴与高延迟。
	apiKeyLastUsedFailBackoff  = 5 * time.Second
	apiKeyRouteDefaultPriority = 100
	apiKeyRouteDefaultWeight   = 1
	apiKeyRouteDefaultCooldown = 30
	DefaultAPIKeyName          = "默认 API Key（勿删）"
	legacyInitialAPIKeyName    = "Default API Key"
)

type apiKeyRouteCooldownKey struct {
	apiKeyID int64
	groupID  int64
}

// APIKeyUpdateFields declares the columns an API-key update may write back.
// Usage counters are updated atomically on the billing hot path and must never
// be overwritten from a stale editor snapshot.
type APIKeyUpdateFields struct {
	Name, Status, Quota, GroupID, ExpiresAt, QuotaUsed bool
	RateLimits, RateLimitUsage, IPRules                bool
	TokenMultiplierCap                                 bool
	MultiGroupRoutes, AccountPoolStrategy              bool
	RiskAlertsMuted                                    bool
	OpenAIFastPolicy                                   bool
}

func (f APIKeyUpdateFields) IsEmpty() bool { return f == APIKeyUpdateFields{} }

type APIKeyRepository interface {
	Create(ctx context.Context, key *APIKey) error
	GetByID(ctx context.Context, id int64) (*APIKey, error)
	// GetKeyAndOwnerID 仅获取 API Key 的 key 与所有者 ID，用于删除等轻量场景
	GetKeyAndOwnerID(ctx context.Context, id int64) (string, int64, error)
	GetByKey(ctx context.Context, key string) (*APIKey, error)
	// GetByKeyForAuth 认证专用查询，返回最小字段集
	GetByKeyForAuth(ctx context.Context, key string) (*APIKey, error)
	Update(ctx context.Context, key *APIKey, fields APIKeyUpdateFields) error
	Delete(ctx context.Context, id int64) error
	DeleteWithAudit(ctx context.Context, id int64) error

	ListByUserID(ctx context.Context, userID int64, params pagination.PaginationParams, filters APIKeyListFilters) ([]APIKey, *pagination.PaginationResult, error)
	VerifyOwnership(ctx context.Context, userID int64, apiKeyIDs []int64) ([]int64, error)
	CountByUserID(ctx context.Context, userID int64) (int64, error)
	ExistsByKey(ctx context.Context, key string) (bool, error)
	ListByGroupID(ctx context.Context, groupID int64, params pagination.PaginationParams) ([]APIKey, *pagination.PaginationResult, error)
	SearchAPIKeys(ctx context.Context, userID int64, keyword string, limit int) ([]APIKey, error)
	ClearGroupIDByGroupID(ctx context.Context, groupID int64) (int64, error)
	// UpdateGroupIDByUserAndGroup 将用户下绑定 oldGroupID 的所有 Key 迁移到 newGroupID
	UpdateGroupIDByUserAndGroup(ctx context.Context, userID, oldGroupID, newGroupID int64) (int64, error)
	CountByGroupID(ctx context.Context, groupID int64) (int64, error)
	ListKeysByUserID(ctx context.Context, userID int64) ([]string, error)
	ListKeysByGroupID(ctx context.Context, groupID int64) ([]string, error)

	// Quota methods
	IncrementQuotaUsed(ctx context.Context, id int64, amount float64) (float64, error)
	UpdateLastUsed(ctx context.Context, id int64, usedAt time.Time) error

	// Rate limit methods
	IncrementRateLimitUsage(ctx context.Context, id int64, cost float64) error
	ResetRateLimitWindows(ctx context.Context, id int64) error
	GetRateLimitData(ctx context.Context, id int64) (*APIKeyRateLimitData, error)
}

// CafeManagedAPIKeyUpdater is implemented by the SQL repository. It keeps a
// managed-key status change and its entitlement validation in one transaction.
// It is intentionally optional so existing lightweight API-key test doubles do
// not need to grow a Cafe-specific dependency.
type CafeManagedAPIKeyUpdater interface {
	UpdateCafeManagedAPIKey(ctx context.Context, key *APIKey, desiredStatus string, now time.Time, muted *bool) error
}

// APIKeyRateLimitData holds rate limit usage and window state for an API key.
type APIKeyRateLimitData struct {
	// QuotaUsed 是总额度已用量（quota_used）。
	QuotaUsed     float64
	Usage5h       float64
	Usage1d       float64
	Usage7d       float64
	Window5hStart *time.Time
	Window1dStart *time.Time
	Window7dStart *time.Time
}

// EffectiveUsage5h returns the 5h window usage, or 0 if the window has expired.
func (d *APIKeyRateLimitData) EffectiveUsage5h() float64 {
	if IsWindowExpired(d.Window5hStart, RateLimitWindow5h) {
		return 0
	}
	return d.Usage5h
}

// EffectiveUsage1d returns the 1d window usage, or 0 if the window has expired.
func (d *APIKeyRateLimitData) EffectiveUsage1d() float64 {
	if IsWindowExpired(d.Window1dStart, RateLimitWindow1d) {
		return 0
	}
	return d.Usage1d
}

// EffectiveUsage7d returns the 7d window usage, or 0 if the window has expired.
func (d *APIKeyRateLimitData) EffectiveUsage7d() float64 {
	if IsWindowExpired(d.Window7dStart, RateLimitWindow7d) {
		return 0
	}
	return d.Usage7d
}

// APIKeyQuotaUsageState captures the latest quota fields after an atomic quota update.
// It is intentionally small so repositories can return it from a single SQL statement.
type APIKeyQuotaUsageState struct {
	QuotaUsed float64
	Quota     float64
	Key       string
	Status    string
}

// APIKeyCache defines cache operations for API key service
type APIKeyCache interface {
	GetCreateAttemptCount(ctx context.Context, userID int64) (int, error)
	IncrementCreateAttemptCount(ctx context.Context, userID int64) error
	DeleteCreateAttemptCount(ctx context.Context, userID int64) error

	IsRouteGroupCooling(ctx context.Context, apiKeyID, groupID int64) (bool, error)
	SetRouteGroupCooldown(ctx context.Context, apiKeyID, groupID int64, ttl time.Duration) error
	DeleteRouteGroupCooldown(ctx context.Context, apiKeyID, groupID int64) error

	IncrementDailyUsage(ctx context.Context, apiKey string) error
	SetDailyUsageExpiry(ctx context.Context, apiKey string, ttl time.Duration) error

	GetAuthCache(ctx context.Context, key string) (*APIKeyAuthCacheEntry, error)
	SetAuthCache(ctx context.Context, key string, entry *APIKeyAuthCacheEntry, ttl time.Duration) error
	DeleteAuthCache(ctx context.Context, key string) error

	// Pub/Sub for L1 cache invalidation across instances
	PublishAuthCacheInvalidation(ctx context.Context, cacheKey string) error
	SubscribeAuthCacheInvalidation(ctx context.Context, handler func(cacheKey string)) error
}

// APIKeyAuthCacheInvalidator 提供认证缓存失效能力
type APIKeyAuthCacheInvalidator interface {
	InvalidateAuthCacheByKey(ctx context.Context, key string)
	InvalidateAuthCacheByUserID(ctx context.Context, userID int64)
	InvalidateAuthCacheByGroupID(ctx context.Context, groupID int64)
}

type StudioBridgeDefaultRouteSettingsReader interface {
	GetStudioBridgeLuoyeAISettings(ctx context.Context) (*StudioBridgeAppSettings, error)
}

// CreateAPIKeyRequest 创建API Key请求
type CreateAPIKeyRequest struct {
	RiskAlertsMuted          *bool                          `json:"risk_alerts_muted"`
	Name                     string                         `json:"name"`
	GroupID                  *int64                         `json:"group_id"`
	MultiGroupRoutes         []domain.APIKeyMultiGroupRoute `json:"multi_group_routes"` // 多分组路由配置
	AccountPoolStrategy      string                         `json:"account_pool_strategy"`
	OpenAIFastPolicy         string                         `json:"openai_fast_policy"`
	SkipGroupPermissionCheck bool                           `json:"-"`            // system-created keys may bind admin defaults directly
	CustomKey                *string                        `json:"custom_key"`   // 可选的自定义key
	IPWhitelist              []string                       `json:"ip_whitelist"` // IP 白名单
	IPBlacklist              []string                       `json:"ip_blacklist"` // IP 黑名单

	// Quota fields
	Quota         float64 `json:"quota"`           // Quota limit in USD (0 = unlimited)
	ExpiresInDays *int    `json:"expires_in_days"` // Days until expiry (nil = never expires)

	// Rate limit fields (0 = unlimited)
	RateLimit5h        float64 `json:"rate_limit_5h"`
	RateLimit1d        float64 `json:"rate_limit_1d"`
	RateLimit7d        float64 `json:"rate_limit_7d"`
	TokenMultiplierCap float64 `json:"token_multiplier_cap"`
}

// UpdateAPIKeyRequest 更新API Key请求
type UpdateAPIKeyRequest struct {
	RiskAlertsMuted     *bool                          `json:"risk_alerts_muted"`
	Name                *string                        `json:"name"`
	GroupID             *int64                         `json:"group_id"`
	MultiGroupRoutes    []domain.APIKeyMultiGroupRoute `json:"multi_group_routes"` // nil=不修改, 空数组=清空
	AccountPoolStrategy *string                        `json:"account_pool_strategy"`
	OpenAIFastPolicy    *string                        `json:"openai_fast_policy"`
	Status              *string                        `json:"status"`
	IPWhitelist         *[]string                      `json:"ip_whitelist"` // IP 白名单（nil 不修改，空数组清空）
	IPBlacklist         *[]string                      `json:"ip_blacklist"` // IP 黑名单（nil 不修改，空数组清空）

	// Quota fields
	Quota           *float64   `json:"quota"`       // Quota limit in USD (nil = no change, 0 = unlimited)
	ExpiresAt       *time.Time `json:"expires_at"`  // Expiration time (nil = no change)
	ClearExpiration bool       `json:"-"`           // Clear expiration (internal use)
	ResetQuota      *bool      `json:"reset_quota"` // Reset quota_used to 0

	// Rate limit fields (nil = no change, 0 = unlimited)
	RateLimit5h         *float64 `json:"rate_limit_5h"`
	RateLimit1d         *float64 `json:"rate_limit_1d"`
	RateLimit7d         *float64 `json:"rate_limit_7d"`
	TokenMultiplierCap  *float64 `json:"token_multiplier_cap"`
	ResetRateLimitUsage *bool    `json:"reset_rate_limit_usage"` // Reset all usage counters to 0
}

func validateAPIKeyLimit(v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return infraerrors.BadRequest("API_KEY_LIMIT_INVALID", "API key limits must be finite and non-negative")
	}
	return nil
}

func validateAPIKeyFirstResponseTimeouts(routes []domain.APIKeyMultiGroupRoute) error {
	for _, route := range routes {
		if route.FirstResponseTimeoutSeconds < 0 || route.FirstResponseTimeoutSeconds > 600 {
			return infraerrors.BadRequest("API_KEY_ROUTE_INVALID", "first_response_timeout_seconds must be between 1 and 600 when enabled")
		}
	}
	return nil
}

func validateCreateAPIKeyRequest(req CreateAPIKeyRequest) error {
	if req.OpenAIFastPolicy != "" && !IsValidAPIKeyOpenAIFastPolicy(req.OpenAIFastPolicy) {
		return ErrAPIKeyOpenAIFastPolicyInvalid
	}
	for _, v := range []float64{req.Quota, req.RateLimit5h, req.RateLimit1d, req.RateLimit7d, req.TokenMultiplierCap} {
		if err := validateAPIKeyLimit(v); err != nil {
			return err
		}
	}
	if req.ExpiresInDays != nil && *req.ExpiresInDays <= 0 {
		return infraerrors.BadRequest("API_KEY_EXPIRY_INVALID", "expires_in_days must be greater than zero")
	}
	return validateAPIKeyFirstResponseTimeouts(req.MultiGroupRoutes)
}

func validateUpdateAPIKeyRequest(req UpdateAPIKeyRequest) error {
	if req.OpenAIFastPolicy != nil && !IsValidAPIKeyOpenAIFastPolicy(*req.OpenAIFastPolicy) {
		return ErrAPIKeyOpenAIFastPolicyInvalid
	}
	for _, v := range []*float64{req.Quota, req.RateLimit5h, req.RateLimit1d, req.RateLimit7d, req.TokenMultiplierCap} {
		if v != nil {
			if err := validateAPIKeyLimit(*v); err != nil {
				return err
			}
		}
	}
	return validateAPIKeyFirstResponseTimeouts(req.MultiGroupRoutes)
}

// APIKeyService API Key服务
// RateLimitCacheInvalidator invalidates rate limit cache entries on manual reset.
type RateLimitCacheInvalidator interface {
	InvalidateAPIKeyRateLimit(ctx context.Context, keyID int64) error
}

type APIKeyService struct {
	compositeAccounts     AccountRepository
	apiKeyRepo            APIKeyRepository
	cafeManagedKeyUpdater CafeManagedAPIKeyUpdater
	userRepo              UserRepository
	groupRepo             GroupRepository
	userSubRepo           UserSubscriptionRepository
	userGroupRateRepo     UserGroupRateRepository
	cache                 APIKeyCache
	rateLimitCacheInvalid RateLimitCacheInvalidator // optional: invalidate Redis rate limit cache
	studioBridgeDefaults  StudioBridgeDefaultRouteSettingsReader
	concurrencyService    *ConcurrencyService
	cfg                   *config.Config
	authCacheL1           *ristretto.Cache
	authCfg               apiKeyAuthCacheConfig
	authGroup             singleflight.Group
	lastUsedTouchL1       sync.Map // keyID -> nextAllowedAt(time.Time)
	lastUsedTouchSF       singleflight.Group
	routeCooldownL1       sync.Map // apiKeyRouteCooldownKey -> until(time.Time)
}

// NewAPIKeyService 创建API Key服务实例
func NewAPIKeyService(
	apiKeyRepo APIKeyRepository,
	userRepo UserRepository,
	groupRepo GroupRepository,
	userSubRepo UserSubscriptionRepository,
	userGroupRateRepo UserGroupRateRepository,
	cache APIKeyCache,
	cfg *config.Config,
) *APIKeyService {
	svc := &APIKeyService{
		apiKeyRepo: apiKeyRepo,
		cafeManagedKeyUpdater: func() CafeManagedAPIKeyUpdater {
			updater, _ := apiKeyRepo.(CafeManagedAPIKeyUpdater)
			return updater
		}(),
		userRepo:          userRepo,
		groupRepo:         groupRepo,
		userSubRepo:       userSubRepo,
		userGroupRateRepo: userGroupRateRepo,
		cache:             cache,
		cfg:               cfg,
	}
	svc.initAuthCache(cfg)
	return svc
}

// SetRateLimitCacheInvalidator sets the optional rate limit cache invalidator.
// Called after construction (e.g. in wire) to avoid circular dependencies.
func (s *APIKeyService) SetRateLimitCacheInvalidator(inv RateLimitCacheInvalidator) {
	s.rateLimitCacheInvalid = inv
}

func (s *APIKeyService) CaptureVIPRequest(ctx context.Context, user *User) (context.Context, int, error) {
	if b, ok := s.rateLimitCacheInvalid.(*BillingCacheService); ok {
		ctx, limit, err := b.CaptureVIPRequest(ctx, user)
		if err != nil {
			return ctx, limit, err
		}
		if p, ok := ctx.Value(vipRequestKey{}).(vipPricingSnapshot); ok && !p.ratesLoaded {
			rates, err := s.GetUserGroupRates(ctx, user.ID)
			if err != nil {
				return ctx, limit, err
			}
			p.userRates, p.ratesLoaded = rates, true
			ctx = context.WithValue(ctx, vipRequestKey{}, p)
		}
		return ctx, limit, nil
	}
	return ctx, user.Concurrency, nil
}

// CurrentKeyBillingRates separates the real customer override from the membership factor.
func (s *APIKeyService) CurrentKeyBillingRates(ctx context.Context, key *APIKey) (base, factor float64, override *float64, err error) {
	base, factor = key.Group.RateMultiplier, 1
	var pricing *vipPricingSnapshot
	if b, ok := s.rateLimitCacheInvalid.(*BillingCacheService); ok && b != nil {
		if m, ok := b.membershipResolver.(*MembershipService); ok && m != nil {
			p, loadErr := m.vipPricing(ctx, key.UserID)
			if loadErr != nil {
				err = loadErr
				return
			}
			pricing = &p
		}
	}
	if pricing != nil && pricing.ratesLoaded {
		if rate, ok := pricing.userRates[key.Group.ID]; ok {
			override, base = &rate, rate
		}
	} else if s.userGroupRateRepo != nil {
		override, err = s.userGroupRateRepo.GetByUserAndGroup(ctx, key.UserID, key.Group.ID)
		if err != nil {
			return
		}
		if override != nil {
			base = *override
		}
	}
	if pricing != nil {
		factor, _ = vipGroupFactor(pricing.settings, pricing.tier, key.Group.ID, vipIsVideoGroup(key.Group), pricing.state.GroupOverrideFinalPrice && override != nil)
	}
	return
}

func (s *APIKeyService) SetStudioBridgeDefaultRouteSettingsReader(reader StudioBridgeDefaultRouteSettingsReader) {
	s.studioBridgeDefaults = reader
}

func (s *APIKeyService) SetConcurrencyService(concurrencyService *ConcurrencyService) {
	s.concurrencyService = concurrencyService
}

func (s *APIKeyService) compileAPIKeyIPRules(apiKey *APIKey) {
	if apiKey == nil {
		return
	}
	apiKey.CompiledIPWhitelist = ip.CompileIPRules(apiKey.IPWhitelist)
	apiKey.CompiledIPBlacklist = ip.CompileIPRules(apiKey.IPBlacklist)
}

// ResolveForRequest selects the effective group for a gateway request and
// refreshes per-user group RPM override when the selected group differs from the
// cached default group.
func (s *APIKeyService) ResolveForRequest(ctx context.Context, apiKey *APIKey, path, forcePlatform string) *APIKey {
	if apiKey == nil {
		return nil
	}
	if apiKey.PinnedAccountID > 0 {
		return s.resolvePinnedAPIKey(apiKey, path, forcePlatform, "", false)
	}
	resolved := apiKey.ResolveForRequestWithGroupSkipper(path, forcePlatform, func(groupID int64) bool {
		if apiKey.IsRouteGroupUnavailable(groupID) {
			return true
		}
		if s == nil {
			return false
		}
		return s.isRouteGroupCooling(ctx, apiKey, groupID)
	})
	return s.refreshResolvedAPIKeyGroupState(ctx, apiKey, resolved)
}

// ResolveForModelRequest applies model-aware multi-group routing after a
// gateway handler has parsed the request body.
func (s *APIKeyService) ResolveForModelRequest(ctx context.Context, apiKey *APIKey, path, forcePlatform, requestedModel string, imageIntent bool) *APIKey {
	if apiKey == nil {
		return nil
	}
	if apiKey.PinnedAccountID > 0 {
		return s.resolvePinnedAPIKey(apiKey, path, forcePlatform, requestedModel, imageIntent)
	}
	type breakerDecision struct {
		skip  bool
		lease *APIKeyRouteBreakerLease
	}
	breakerDecisions := make(map[int64]breakerDecision)
	breakerLeases := make(map[int64]*APIKeyRouteBreakerLease)
	resolved := apiKey.ResolveForModelRequestWithGroupSkipper(path, forcePlatform, requestedModel, imageIntent, func(groupID int64) bool {
		if decision, ok := breakerDecisions[groupID]; ok {
			return decision.skip
		}
		decision := breakerDecision{}
		if apiKey.IsRouteGroupUnavailable(groupID) {
			decision.skip = true
			breakerDecisions[groupID] = decision
			return true
		}
		if s != nil && s.isRouteGroupCooling(ctx, apiKey, groupID) {
			decision.skip = true
			breakerDecisions[groupID] = decision
			return true
		}
		lease, allowed := s.acquireRouteBreaker(ctx, groupID, path, requestedModel, imageIntent)
		if !allowed {
			decision.skip = true
			breakerDecisions[groupID] = decision
			return true
		}
		if lease != nil {
			breakerLeases[groupID] = lease
			decision.lease = lease
		}
		breakerDecisions[groupID] = decision
		return decision.skip
	})
	s.releaseUnselectedRouteBreakerProbes(ctx, breakerLeases, resolved)
	resolved = s.attachRouteBreakerLease(resolved, breakerLeases)
	return s.refreshResolvedAPIKeyGroupState(ctx, apiKey, resolved)
}

// resolvePinnedAPIKey validates the current Group without considering any
// multi-group route, cooldown, or fallback candidate.
func (s *APIKeyService) resolvePinnedAPIKey(apiKey *APIKey, path, forcePlatform, requestedModel string, imageIntent bool) *APIKey {
	if apiKey == nil || apiKey.Group == nil || !apiKey.Group.IsActive() {
		return nil
	}
	platforms := preferredPlatformsForRequest(path, forcePlatform, requestedModel, requestedModel != "" || imageIntent)
	if len(platforms) > 0 && !containsString(platforms, apiKey.Group.Platform) {
		return nil
	}
	if !apiKeyRouteMatchesGroupScope(apiKey.Group, RoutingScopeForRequest(path, requestedModel, imageIntent)) {
		return nil
	}
	if requestedModel != "" && !apiKey.Group.MatchesModel(requestedModel) {
		return nil
	}
	if imageIntent && !apiKey.Group.AllowImageGeneration {
		return nil
	}
	clone := *apiKey
	clone.MultiGroupRoutes = nil
	clone.MultiGroupRouteGroups = nil
	clone.UnavailableRouteGroupIDs = nil
	clone.AccountPoolStrategy = AccountPoolStrategySharedOnly
	return &clone
}

func (s *APIKeyService) refreshResolvedAPIKeyGroupState(ctx context.Context, original *APIKey, resolved *APIKey) *APIKey {
	if resolved == nil || resolved.User == nil || resolved.Group == nil || s == nil || s.userGroupRateRepo == nil {
		return resolved
	}
	if original == nil || original.Group == nil || original.Group.ID != resolved.Group.ID {
		override, err := s.userGroupRateRepo.GetRPMOverrideByUserAndGroup(ctx, resolved.UserID, resolved.Group.ID)
		if err == nil {
			keyCopy := *resolved
			userCopy := *resolved.User
			userCopy.UserGroupRPMOverrideGroupID = resolved.Group.ID
			userCopy.UserGroupRPMOverride = override
			keyCopy.User = &userCopy
			return &keyCopy
		}
	}
	return resolved
}

func (s *APIKeyService) routeCooldownKey(apiKeyID, groupID int64) apiKeyRouteCooldownKey {
	return apiKeyRouteCooldownKey{apiKeyID: apiKeyID, groupID: groupID}
}

func (s *APIKeyService) routeCooldownTTL(routeCooldownSeconds int) time.Duration {
	if routeCooldownSeconds <= 0 {
		routeCooldownSeconds = apiKeyRouteDefaultCooldown
	}
	return time.Duration(routeCooldownSeconds) * time.Second
}

func (s *APIKeyService) isRouteGroupCooling(ctx context.Context, apiKey *APIKey, groupID int64) bool {
	if apiKey == nil || apiKey.ID <= 0 || groupID <= 0 {
		return false
	}
	key := s.routeCooldownKey(apiKey.ID, groupID)
	if until, ok := s.routeCooldownL1.Load(key); ok {
		if ts, ok := until.(time.Time); ok && !ts.IsZero() {
			if time.Now().Before(ts) {
				return true
			}
			s.routeCooldownL1.Delete(key)
		}
	}
	if s.cache == nil {
		return false
	}
	cooling, err := s.cache.IsRouteGroupCooling(ctx, apiKey.ID, groupID)
	if err != nil {
		return false
	}
	if !cooling {
		return false
	}
	// Redis key is still live, but local L1 has not observed the exact expiry.
	// Keep the L1 marker short-lived so repeated cache hits do not spam Redis.
	s.routeCooldownL1.Store(key, time.Now().Add(5*time.Second))
	return true
}

func (s *APIKeyService) MarkRouteGroupCooldown(ctx context.Context, apiKey *APIKey, groupID int64, routeCooldownSeconds int) {
	if s == nil || apiKey == nil || apiKey.ID <= 0 || groupID <= 0 {
		return
	}
	ttl := s.routeCooldownTTL(routeCooldownSeconds)
	until := time.Now().Add(ttl)
	key := s.routeCooldownKey(apiKey.ID, groupID)
	s.routeCooldownL1.Store(key, until)
	if s.cache == nil {
		return
	}
	if err := s.cache.SetRouteGroupCooldown(ctx, apiKey.ID, groupID, ttl); err != nil {
		// Keep the local cooldown even if Redis write fails.
		return
	}
}

func (s *APIKeyService) ClearRouteGroupCooldown(ctx context.Context, apiKey *APIKey, groupID int64) {
	if s == nil || apiKey == nil || apiKey.ID <= 0 || groupID <= 0 {
		return
	}
	key := s.routeCooldownKey(apiKey.ID, groupID)
	s.routeCooldownL1.Delete(key)
	if s.cache == nil {
		return
	}
	_ = s.cache.DeleteRouteGroupCooldown(ctx, apiKey.ID, groupID)
}

// BuildStudioBridgeGatewayAPIKey loads the user's default API key for an
// internal studio bridge gateway call. The optional fallback group comes from
// the app-level studio settings and is only used when the default key itself
// has no effective group or route for the current request.
func (s *APIKeyService) BuildStudioBridgeGatewayAPIKey(ctx context.Context, userID, fallbackGroupID int64, path string) (*APIKey, error) {
	if s == nil || s.apiKeyRepo == nil || s.userRepo == nil || s.groupRepo == nil {
		return nil, fmt.Errorf("studio bridge gateway auth is unavailable")
	}
	if userID <= 0 {
		return nil, fmt.Errorf("studio bridge user id is required")
	}
	user, err := s.userRepo.GetByID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("get studio bridge user: %w", err)
	}
	apiKey, err := s.loadDefaultAPIKey(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	apiKey.User = user
	apiKey.UserID = user.ID
	resolved := s.ResolveForRequest(ctx, apiKey, path, "")
	if resolved == nil {
		resolved = apiKey
	}
	if resolved.User == nil {
		resolved.User = user
	}
	if resolved.UserID <= 0 {
		resolved.UserID = user.ID
	}
	if resolved.GroupID != nil && resolved.Group != nil {
		return resolved, nil
	}
	if fallbackGroupID <= 0 {
		return nil, fmt.Errorf("studio bridge group id is required")
	}
	group, err := s.groupRepo.GetByID(ctx, fallbackGroupID)
	if err != nil {
		return nil, fmt.Errorf("get studio bridge group: %w", err)
	}
	clone := *resolved
	groupID := group.ID
	clone.GroupID = &groupID
	clone.Group = group
	clone.User = user
	return s.refreshResolvedAPIKeyGroupState(ctx, nil, &clone), nil
}

// GenerateKey 生成随机API Key
func (s *APIKeyService) GenerateKey() (string, error) {
	// 生成32字节随机数据
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return "", fmt.Errorf("generate random bytes: %w", err)
	}

	// 转换为十六进制字符串并添加前缀
	prefix := s.cfg.Default.APIKeyPrefix
	if prefix == "" {
		prefix = "sk-"
	}

	key := prefix + hex.EncodeToString(bytes)
	return key, nil
}

// ValidateCustomKey 验证自定义API Key格式
func (s *APIKeyService) ValidateCustomKey(key string) error {
	// 检查长度
	if len(key) < 16 {
		return ErrAPIKeyTooShort
	}

	// 检查字符：只允许字母、数字、下划线、连字符
	for _, c := range key {
		if (c >= 'a' && c <= 'z') ||
			(c >= 'A' && c <= 'Z') ||
			(c >= '0' && c <= '9') ||
			c == '_' || c == '-' {
			continue
		}
		return ErrAPIKeyInvalidChars
	}

	return nil
}

// checkAPIKeyRateLimit 检查用户创建自定义Key的错误次数是否超限
func (s *APIKeyService) checkAPIKeyRateLimit(ctx context.Context, userID int64) error {
	if s.cache == nil {
		return nil
	}

	count, err := s.cache.GetCreateAttemptCount(ctx, userID)
	if err != nil {
		// Redis 出错时不阻止用户操作
		return nil
	}

	if count >= apiKeyMaxErrorsPerHour {
		return ErrAPIKeyRateLimited
	}

	return nil
}

// incrementAPIKeyErrorCount 增加用户创建自定义Key的错误计数
func (s *APIKeyService) incrementAPIKeyErrorCount(ctx context.Context, userID int64) {
	if s.cache == nil {
		return
	}

	_ = s.cache.IncrementCreateAttemptCount(ctx, userID)
}

func validateOrdinaryAPIKeyGroup(group *Group) error {
	if group == nil || group.AccessMode == GroupAccessModeRoomManaged {
		return ErrGroupNotAllowed
	}
	return nil
}

// canUserBindGroup 检查用户是否可以绑定指定分组
// 对于订阅类型分组：检查用户是否有有效订阅
// 对于标准类型分组：使用原有的 AllowedGroups 和 IsExclusive 逻辑
func (s *APIKeyService) canUserBindGroup(ctx context.Context, user *User, group *Group) bool {
	// Fresh ordinary-user bindings must still be active at submission time.
	// Admin bypasses and preserved legacy route bindings do not call this gate.
	if validateOrdinaryAPIKeyGroup(group) != nil || !group.IsActive() {
		return false
	}
	// 订阅类型分组：需要有效订阅
	if group.IsSubscriptionType() {
		_, err := s.userSubRepo.GetActiveByUserIDAndGroupID(ctx, user.ID, group.ID)
		return err == nil // 有有效订阅则允许
	}
	// 标准类型分组：使用原有逻辑
	return user.CanBindGroup(group.ID, group.IsExclusive)
}

func normalizeAPIKeyMultiGroupRoutes(routes []domain.APIKeyMultiGroupRoute) []domain.APIKeyMultiGroupRoute {
	if routes == nil {
		return nil
	}
	out := make([]domain.APIKeyMultiGroupRoute, 0, len(routes))
	seen := make(map[string]struct{}, len(routes))
	for _, route := range routes {
		// Request model matching is administrator-owned on the group. Keep the
		// legacy field readable for migration, but never persist it again.
		route.ModelPatterns = nil
		if route.GroupID <= 0 {
			out = append(out, route)
			continue
		}
		key := apiKeyRouteDedupKey(route)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		if route.Priority <= 0 {
			route.Priority = apiKeyRouteDefaultPriority
		}
		if route.Weight <= 0 {
			route.Weight = apiKeyRouteDefaultWeight
		}
		if route.CooldownSeconds <= 0 {
			route.CooldownSeconds = apiKeyRouteDefaultCooldown
		}
		out = append(out, route)
	}
	return out
}

func apiKeyRouteDedupKey(route domain.APIKeyMultiGroupRoute) string {
	return fmt.Sprintf("%d|%t|%t", route.GroupID, route.ImageOnly, route.TextOnly)
}

func (s *APIKeyService) validateAPIKeyRouteGroups(ctx context.Context, user *User, routes []domain.APIKeyMultiGroupRoute, skipPermissionCheck bool, preservedGroupIDs map[int64]struct{}) error {
	if len(routes) == 0 {
		return nil
	}
	for _, route := range routes {
		if route.GroupID <= 0 {
			return ErrAPIKeyRouteInvalid
		}
		if route.ImageOnly && route.TextOnly {
			return ErrAPIKeyRouteInvalid
		}
		_, preserved := preservedGroupIDs[route.GroupID]
		if s.groupRepo == nil {
			if preserved {
				continue
			}
			return ErrAPIKeyRouteInvalid
		}
		group, err := s.groupRepo.GetByID(ctx, route.GroupID)
		if err != nil {
			// Preserve legacy bindings that are no longer readable, but validate
			// any existing group that can still be resolved.
			if preserved {
				continue
			}
			return fmt.Errorf("get route group: %w", err)
		}
		if err := validateOrdinaryAPIKeyGroup(group); err != nil {
			return err
		}
		if preserved {
			continue
		}
		if !skipPermissionCheck && !s.canUserBindGroup(ctx, user, group) {
			return ErrGroupNotAllowed
		}
	}
	return nil
}

// Create 创建API Key
func (s *APIKeyService) Create(ctx context.Context, userID int64, req CreateAPIKeyRequest) (*APIKey, error) {
	if err := validateCreateAPIKeyRequest(req); err != nil {
		return nil, err
	}
	// 验证用户存在
	user, err := s.userRepo.GetByID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("get user: %w", err)
	}

	// 验证 IP 白名单格式
	if len(req.IPWhitelist) > 0 {
		if invalid := ip.ValidateIPPatterns(req.IPWhitelist); len(invalid) > 0 {
			return nil, fmt.Errorf("%w: %v", ErrInvalidIPPattern, invalid)
		}
	}

	// 验证 IP 黑名单格式
	if len(req.IPBlacklist) > 0 {
		if invalid := ip.ValidateIPPatterns(req.IPBlacklist); len(invalid) > 0 {
			return nil, fmt.Errorf("%w: %v", ErrInvalidIPPattern, invalid)
		}
	}

	// 验证分组权限（如果指定了分组）
	if req.GroupID != nil {
		group, err := s.groupRepo.GetByID(ctx, *req.GroupID)
		if err != nil {
			return nil, fmt.Errorf("get group: %w", err)
		}
		if err := validateOrdinaryAPIKeyGroup(group); err != nil {
			return nil, err
		}

		// 检查用户是否可以绑定该分组
		if !req.SkipGroupPermissionCheck && !s.canUserBindGroup(ctx, user, group) {
			return nil, ErrGroupNotAllowed
		}
	}
	if !req.SkipGroupPermissionCheck && apiKeyRoutesContainModelPatterns(req.MultiGroupRoutes) {
		return nil, ErrAPIKeyModelPatternsManagedByGroup
	}
	multiGroupRoutes := normalizeAPIKeyMultiGroupRoutes(req.MultiGroupRoutes)
	if err := s.validateAPIKeyRouteGroups(ctx, user, multiGroupRoutes, req.SkipGroupPermissionCheck, nil); err != nil {
		return nil, err
	}
	if !IsValidAccountPoolStrategy(req.AccountPoolStrategy) {
		return nil, ErrAPIKeyPoolStrategyInvalid
	}
	accountPoolStrategy := NormalizeAccountPoolStrategy(req.AccountPoolStrategy)

	var key string
	isCustomKey := req.CustomKey != nil && *req.CustomKey != ""

	if isCustomKey {
		// 检查限流（仅对自定义key进行限流）
		if err := s.checkAPIKeyRateLimit(ctx, userID); err != nil {
			return nil, err
		}

		key = *req.CustomKey
		// Reject malformed and occupied custom keys with the same public error.
		if len(key) > apiKeyMaxCustomKeyLength {
			return nil, ErrAPIKeyUnavailable
		}
		if err := s.ValidateCustomKey(key); err != nil {
			return nil, ErrAPIKeyUnavailable
		}

		exists, err := s.apiKeyRepo.ExistsByKey(ctx, key)
		if err != nil {
			return nil, fmt.Errorf("check key exists: %w", err)
		}
		if exists {
			s.incrementAPIKeyErrorCount(ctx, userID)
			return nil, ErrAPIKeyUnavailable
		}
	} else {
		// 生成随机API Key
		var err error
		key, err = s.GenerateKey()
		if err != nil {
			return nil, fmt.Errorf("generate key: %w", err)
		}
	}

	if err := s.checkAPIKeyCreateLimits(ctx, userID); err != nil {
		return nil, err
	}

	// 创建API Key记录
	apiKey := &APIKey{
		UserID:              userID,
		Key:                 key,
		Name:                html.EscapeString(req.Name),
		GroupID:             req.GroupID,
		MultiGroupRoutes:    multiGroupRoutes,
		AccountPoolStrategy: accountPoolStrategy,
		RiskAlertsMuted:     req.RiskAlertsMuted != nil && *req.RiskAlertsMuted,
		OpenAIFastPolicy:    NormalizeAPIKeyOpenAIFastPolicy(req.OpenAIFastPolicy),
		Status:              StatusActive,
		IPWhitelist:         req.IPWhitelist,
		IPBlacklist:         req.IPBlacklist,
		Quota:               req.Quota,
		QuotaUsed:           0,
		RateLimit5h:         req.RateLimit5h,
		RateLimit1d:         req.RateLimit1d,
		RateLimit7d:         req.RateLimit7d,
		TokenMultiplierCap:  req.TokenMultiplierCap,
	}

	// Set expiration time if specified
	if req.ExpiresInDays != nil && *req.ExpiresInDays > 0 {
		expiresAt := time.Now().AddDate(0, 0, *req.ExpiresInDays)
		apiKey.ExpiresAt = &expiresAt
	}

	if err := s.apiKeyRepo.Create(ctx, apiKey); err != nil {
		// A concurrent insert can win after the preflight check.
		if isCustomKey && errors.Is(err, ErrAPIKeyExists) {
			s.incrementAPIKeyErrorCount(ctx, userID)
			return nil, ErrAPIKeyUnavailable
		}
		return nil, fmt.Errorf("create api key: %w", err)
	}

	s.InvalidateAuthCacheByKey(ctx, apiKey.Key)
	s.compileAPIKeyIPRules(apiKey)

	return apiKey, nil
}

// EnsureInitialKey creates a default API key for a new user when they do not
// have any key yet. Its initial routing mirrors the studio bridge defaults so
// users can call the API immediately and only edit routes when they want custom
// model routing.
func (s *APIKeyService) EnsureInitialKey(ctx context.Context, userID int64) (*APIKey, bool, error) {
	if s == nil || s.apiKeyRepo == nil || userID <= 0 {
		return nil, false, nil
	}
	count, err := s.apiKeyRepo.CountByUserID(ctx, userID)
	if err != nil {
		return nil, false, fmt.Errorf("count api keys: %w", err)
	}
	if count > 0 {
		return nil, false, nil
	}
	fallbackGroupID, routes := s.buildInitialDefaultAPIKeyRouting(ctx)
	key, err := s.Create(ctx, userID, CreateAPIKeyRequest{
		Name:                     DefaultAPIKeyName,
		GroupID:                  fallbackGroupID,
		MultiGroupRoutes:         routes,
		AccountPoolStrategy:      AccountPoolStrategySharedOnly,
		SkipGroupPermissionCheck: true,
	})
	if err != nil {
		return nil, false, err
	}
	key.IsDefault = true
	return key, true, nil
}

func (s *APIKeyService) buildInitialDefaultAPIKeyRouting(ctx context.Context) (*int64, []domain.APIKeyMultiGroupRoute) {
	if s == nil || s.studioBridgeDefaults == nil || s.groupRepo == nil {
		return nil, nil
	}
	settings, err := s.studioBridgeDefaults.GetStudioBridgeLuoyeAISettings(ctx)
	if err != nil || settings == nil {
		return nil, nil
	}
	var fallbackGroupID *int64
	if groupID := s.validStudioBridgeFallbackGroupID(ctx, settings.DefaultFallbackGroup); groupID > 0 {
		fallbackGroupID = &groupID
	}
	if routes := s.buildInitialDefaultAPIKeyRoutesFromSettings(ctx, settings.DefaultAPIRoutes); len(routes) > 0 {
		return fallbackGroupID, routes
	}
	routes := make([]domain.APIKeyMultiGroupRoute, 0, 3)
	if groupID := s.validStudioBridgeDefaultGroupID(ctx, settings.DefaultChatGroup); groupID > 0 {
		routes = append(routes, domain.APIKeyMultiGroupRoute{
			GroupID:         groupID,
			Priority:        1,
			Weight:          apiKeyRouteDefaultWeight,
			CooldownSeconds: apiKeyRouteDefaultCooldown,
			Enabled:         true,
			TextOnly:        true,
		})
	}
	if groupID := s.validStudioBridgeDefaultGroupID(ctx, settings.DefaultImageGroup); groupID > 0 {
		routes = append(routes, domain.APIKeyMultiGroupRoute{
			GroupID:         groupID,
			Priority:        1,
			Weight:          apiKeyRouteDefaultWeight,
			CooldownSeconds: apiKeyRouteDefaultCooldown,
			Enabled:         true,
			ImageOnly:       true,
		})
	}
	if groupID := s.validStudioBridgeDefaultGroupID(ctx, settings.DefaultVideoGroup); groupID > 0 {
		routes = append(routes, domain.APIKeyMultiGroupRoute{
			GroupID:         groupID,
			Priority:        1,
			Weight:          apiKeyRouteDefaultWeight,
			CooldownSeconds: apiKeyRouteDefaultCooldown,
			Enabled:         true,
		})
	}
	if len(routes) == 0 {
		return fallbackGroupID, nil
	}
	return fallbackGroupID, routes
}

type defaultAPIKeyFallbackBackfillRepository interface {
	BackfillDefaultKeyFallbackGroup(ctx context.Context, groupID int64) ([]string, error)
}

// BackfillDefaultKeyFallbackGroup fills only each user's current default key
// when it is still ungrouped. Existing routes and explicitly selected groups
// remain untouched.
func (s *APIKeyService) BackfillDefaultKeyFallbackGroup(ctx context.Context) (int64, int, error) {
	if s == nil || s.studioBridgeDefaults == nil || s.groupRepo == nil {
		return 0, 0, ErrDefaultKeyFallbackGroupRequired
	}
	settings, err := s.studioBridgeDefaults.GetStudioBridgeLuoyeAISettings(ctx)
	if err != nil || settings == nil || strings.TrimSpace(settings.DefaultFallbackGroup) == "" {
		return 0, 0, ErrDefaultKeyFallbackGroupRequired
	}
	groupID := parseStudioBridgeDefaultGroupID(settings.DefaultFallbackGroup)
	if groupID <= 0 {
		return 0, 0, ErrDefaultKeyFallbackGroupInvalid
	}
	group, err := s.groupRepo.GetByID(ctx, groupID)
	if err != nil || group == nil || !group.IsActive() {
		return 0, 0, ErrDefaultKeyFallbackGroupInvalid
	}
	backfiller, ok := s.apiKeyRepo.(defaultAPIKeyFallbackBackfillRepository)
	if !ok {
		return 0, 0, fmt.Errorf("default key fallback backfill is unavailable")
	}
	keys, err := backfiller.BackfillDefaultKeyFallbackGroup(ctx, groupID)
	if err != nil {
		return 0, 0, fmt.Errorf("backfill default key fallback group: %w", err)
	}
	for _, key := range keys {
		s.InvalidateAuthCacheByKey(ctx, key)
	}
	return groupID, len(keys), nil
}

func (s *APIKeyService) buildInitialDefaultAPIKeyRoutesFromSettings(ctx context.Context, settingsRoutes []StudioBridgeDefaultAPIRoute) []domain.APIKeyMultiGroupRoute {
	if len(settingsRoutes) == 0 {
		return nil
	}
	routes := make([]domain.APIKeyMultiGroupRoute, 0, len(settingsRoutes))
	for _, settingsRoute := range settingsRoutes {
		groupID := s.validStudioBridgeDefaultGroupID(ctx, settingsRoute.GroupID)
		if groupID <= 0 {
			continue
		}
		route := domain.APIKeyMultiGroupRoute{
			GroupID:         groupID,
			Priority:        settingsRoute.Priority,
			Weight:          settingsRoute.Weight,
			CooldownSeconds: settingsRoute.CooldownSeconds,
			Enabled:         settingsRoute.Enabled,
			ImageOnly:       settingsRoute.ImageOnly,
			TextOnly:        settingsRoute.TextOnly,
		}
		routes = append(routes, route)
	}
	return normalizeAPIKeyMultiGroupRoutes(routes)
}

func (s *APIKeyService) validStudioBridgeDefaultGroupID(ctx context.Context, raw string) int64 {
	groupID := parseStudioBridgeDefaultGroupID(raw)
	if groupID <= 0 || s == nil || s.groupRepo == nil {
		return 0
	}
	group, err := s.groupRepo.GetByID(ctx, groupID)
	if err != nil || group == nil || group.ID <= 0 {
		return 0
	}
	return group.ID
}

func (s *APIKeyService) validStudioBridgeFallbackGroupID(ctx context.Context, raw string) int64 {
	groupID := parseStudioBridgeDefaultGroupID(raw)
	if groupID <= 0 || s == nil || s.groupRepo == nil {
		return 0
	}
	group, err := s.groupRepo.GetByID(ctx, groupID)
	if err != nil || group == nil || !group.IsActive() {
		return 0
	}
	return groupID
}

func parseStudioBridgeDefaultGroupID(raw string) int64 {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0
	}
	return id
}

// List 获取用户的API Key列表
func (s *APIKeyService) List(ctx context.Context, userID int64, params pagination.PaginationParams, filters APIKeyListFilters) ([]APIKey, *pagination.PaginationResult, error) {
	keys, pagination, err := s.apiKeyRepo.ListByUserID(ctx, userID, params, filters)
	if err != nil {
		return nil, nil, fmt.Errorf("list api keys: %w", err)
	}
	s.markAPIKeysDefaultState(ctx, userID, keys)
	s.fillCurrentConcurrency(ctx, keys)
	return keys, pagination, nil
}

func (s *APIKeyService) fillCurrentConcurrency(ctx context.Context, keys []APIKey) {
	if s == nil || s.concurrencyService == nil || len(keys) == 0 {
		return
	}
	ids := make([]int64, 0, len(keys))
	for i := range keys {
		if keys[i].ID > 0 {
			ids = append(ids, keys[i].ID)
		}
	}
	counts, err := s.concurrencyService.GetAPIKeyConcurrencyBatch(ctx, ids)
	if err != nil {
		return
	}
	for i := range keys {
		keys[i].CurrentConcurrency = counts[keys[i].ID]
	}
}

func (s *APIKeyService) currentConcurrencyForAPIKey(ctx context.Context, apiKeyID int64) int {
	if s == nil || s.concurrencyService == nil || apiKeyID <= 0 {
		return 0
	}
	counts, err := s.concurrencyService.GetAPIKeyConcurrencyBatch(ctx, []int64{apiKeyID})
	if err != nil {
		return 0
	}
	return counts[apiKeyID]
}

func (s *APIKeyService) VerifyOwnership(ctx context.Context, userID int64, apiKeyIDs []int64) ([]int64, error) {
	if len(apiKeyIDs) == 0 {
		return []int64{}, nil
	}

	validIDs, err := s.apiKeyRepo.VerifyOwnership(ctx, userID, apiKeyIDs)
	if err != nil {
		return nil, fmt.Errorf("verify api key ownership: %w", err)
	}
	return validIDs, nil
}

// GetByID 根据ID获取API Key
func (s *APIKeyService) GetByID(ctx context.Context, id int64) (*APIKey, error) {
	apiKey, err := s.apiKeyRepo.GetByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("get api key: %w", err)
	}
	s.compileAPIKeyIPRules(apiKey)
	if apiKey != nil {
		apiKey.CurrentConcurrency = s.currentConcurrencyForAPIKey(ctx, apiKey.ID)
	}
	return apiKey, nil
}

// GetByKey 根据Key字符串获取API Key（用于认证）
func (s *APIKeyService) GetByKey(ctx context.Context, key string) (*APIKey, error) {
	// Invalid UTF-8 cannot be a stored credential and must not reach caches or SQL.
	if !utf8.ValidString(key) {
		return nil, ErrAPIKeyNotFound
	}
	cacheKey := s.authCacheKey(key)

	if entry, ok := s.getAuthCacheEntry(ctx, cacheKey); ok {
		if apiKey, used, err := s.applyAuthCacheEntry(key, entry); used {
			if err != nil {
				return nil, fmt.Errorf("get api key: %w", err)
			}
			s.compileAPIKeyIPRules(apiKey)
			return apiKey, nil
		}
	}

	if s.authCfg.singleflight {
		value, err, _ := s.authGroup.Do(cacheKey, func() (any, error) {
			return s.loadAuthCacheEntry(ctx, key, cacheKey)
		})
		if err != nil {
			return nil, err
		}
		entry, _ := value.(*APIKeyAuthCacheEntry)
		if apiKey, used, err := s.applyAuthCacheEntry(key, entry); used {
			if err != nil {
				return nil, fmt.Errorf("get api key: %w", err)
			}
			s.compileAPIKeyIPRules(apiKey)
			return apiKey, nil
		}
	} else {
		entry, err := s.loadAuthCacheEntry(ctx, key, cacheKey)
		if err != nil {
			return nil, err
		}
		if apiKey, used, err := s.applyAuthCacheEntry(key, entry); used {
			if err != nil {
				return nil, fmt.Errorf("get api key: %w", err)
			}
			s.compileAPIKeyIPRules(apiKey)
			return apiKey, nil
		}
	}

	apiKey, err := s.apiKeyRepo.GetByKeyForAuth(ctx, key)
	if err != nil {
		return nil, fmt.Errorf("get api key: %w", err)
	}
	apiKey.Key = key
	s.compileAPIKeyIPRules(apiKey)
	return apiKey, nil
}

// Update 更新API Key
func (s *APIKeyService) Update(ctx context.Context, id int64, userID int64, req UpdateAPIKeyRequest) (*APIKey, error) {
	if err := validateUpdateAPIKeyRequest(req); err != nil {
		return nil, err
	}
	apiKey, err := s.apiKeyRepo.GetByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("get api key: %w", err)
	}

	// 验证所有权
	if apiKey.UserID != userID {
		return nil, ErrInsufficientPerms
	}
	if apiKey.IsCafeRoomManaged() && req.Status != nil && *req.Status != StatusAPIKeyActive && *req.Status != "inactive" {
		return nil, ErrCafeManagedKeyStatusInvalid
	}
	if apiKey.IsCafeRoomManaged() && !isCafeManagedAPIKeySafeUpdate(req) {
		return nil, ErrCafeManagedKeyProtected
	}
	if apiKey.IsCafeRoomManaged() && req.Status != nil {
		return s.updateCafeManagedAPIKey(ctx, apiKey, req)
	}
	if apiKeyRoutesContainModelPatterns(req.MultiGroupRoutes) {
		return nil, ErrAPIKeyModelPatternsManagedByGroup
	}
	originalStatus := apiKey.Status
	var fields APIKeyUpdateFields
	if req.RiskAlertsMuted != nil {
		apiKey.RiskAlertsMuted = *req.RiskAlertsMuted
		fields.RiskAlertsMuted = true
	}
	if req.OpenAIFastPolicy != nil {
		apiKey.OpenAIFastPolicy = *req.OpenAIFastPolicy
		fields.OpenAIFastPolicy = true
	}

	if err := validateAPIKeyIPRestrictions(req); err != nil {
		return nil, err
	}

	// 更新字段
	if req.Name != nil {
		apiKey.Name = html.EscapeString(*req.Name)
		fields.Name = true
	}

	if req.GroupID != nil {
		// 验证分组权限
		preservingExistingGroup := apiKey.GroupID != nil && *apiKey.GroupID == *req.GroupID
		if preservingExistingGroup {
			if apiKey.Group != nil {
				if err := validateOrdinaryAPIKeyGroup(apiKey.Group); err != nil {
					return nil, err
				}
			} else if s.groupRepo != nil {
				if group, lookupErr := s.groupRepo.GetByID(ctx, *req.GroupID); lookupErr == nil {
					if err := validateOrdinaryAPIKeyGroup(group); err != nil {
						return nil, err
					}
				}
			}
		} else {
			group, err := s.groupRepo.GetByID(ctx, *req.GroupID)
			if err != nil {
				return nil, fmt.Errorf("get group: %w", err)
			}
			if err := validateOrdinaryAPIKeyGroup(group); err != nil {
				return nil, err
			}
			user, err := s.userRepo.GetByID(ctx, userID)
			if err != nil {
				return nil, fmt.Errorf("get user: %w", err)
			}

			if !s.canUserBindGroup(ctx, user, group) {
				return nil, ErrGroupNotAllowed
			}
		}

		apiKey.GroupID = req.GroupID
		fields.GroupID = true
	}
	if req.MultiGroupRoutes != nil {
		user, err := s.userRepo.GetByID(ctx, userID)
		if err != nil {
			return nil, fmt.Errorf("get user: %w", err)
		}
		routes := normalizeAPIKeyMultiGroupRoutes(req.MultiGroupRoutes)
		preservedGroupIDs := make(map[int64]struct{}, len(apiKey.MultiGroupRoutes))
		for _, route := range apiKey.MultiGroupRoutes {
			if route.GroupID > 0 {
				preservedGroupIDs[route.GroupID] = struct{}{}
			}
		}
		if err := s.validateAPIKeyRouteGroups(ctx, user, routes, false, preservedGroupIDs); err != nil {
			return nil, err
		}
		apiKey.MultiGroupRoutes = routes
		fields.MultiGroupRoutes = true
	}
	if req.AccountPoolStrategy != nil {
		if !IsValidAccountPoolStrategy(*req.AccountPoolStrategy) {
			return nil, ErrAPIKeyPoolStrategyInvalid
		}
		apiKey.AccountPoolStrategy = NormalizeAccountPoolStrategy(*req.AccountPoolStrategy)
		fields.AccountPoolStrategy = true
	}

	if req.Status != nil {
		apiKey.Status = *req.Status
		fields.Status = true
		// 如果状态改变，清除Redis缓存
		if s.cache != nil {
			_ = s.cache.DeleteCreateAttemptCount(ctx, apiKey.UserID)
		}
	}

	// Update quota fields
	if req.Quota != nil {
		apiKey.Quota = *req.Quota
		fields.Quota = true
		// If quota now has room, or is changed to unlimited, reactivate exhausted keys.
		if apiKey.Status == StatusAPIKeyQuotaExhausted && (*req.Quota <= 0 || *req.Quota > apiKey.QuotaUsed) {
			apiKey.Status = StatusActive
		}
	}
	if req.ResetQuota != nil && *req.ResetQuota {
		apiKey.QuotaUsed = 0
		fields.QuotaUsed = true
		// If resetting quota and status was quota_exhausted, reactivate
		if apiKey.Status == StatusAPIKeyQuotaExhausted {
			apiKey.Status = StatusActive
		}
	}
	if req.ClearExpiration {
		apiKey.ExpiresAt = nil
		fields.ExpiresAt = true
		// If clearing expiry and status was expired, reactivate
		if apiKey.Status == StatusAPIKeyExpired {
			apiKey.Status = StatusActive
		}
	} else if req.ExpiresAt != nil {
		apiKey.ExpiresAt = req.ExpiresAt
		fields.ExpiresAt = true
		// If extending expiry and status was expired, reactivate
		if apiKey.Status == StatusAPIKeyExpired && time.Now().Before(*req.ExpiresAt) {
			apiKey.Status = StatusActive
		}
	}

	// 更新 IP 限制（nil 不修改，空数组清空设置）
	applyAPIKeyIPRestrictions(apiKey, req.IPWhitelist, req.IPBlacklist)
	if req.IPWhitelist != nil || req.IPBlacklist != nil {
		fields.IPRules = true
	}

	// Update rate limit configuration
	if req.RateLimit5h != nil {
		apiKey.RateLimit5h = *req.RateLimit5h
		fields.RateLimits = true
	}
	if req.RateLimit1d != nil {
		apiKey.RateLimit1d = *req.RateLimit1d
		fields.RateLimits = true
	}
	if req.RateLimit7d != nil {
		apiKey.RateLimit7d = *req.RateLimit7d
		fields.RateLimits = true
	}
	if req.TokenMultiplierCap != nil {
		apiKey.TokenMultiplierCap = *req.TokenMultiplierCap
		fields.TokenMultiplierCap = true
	}
	resetRateLimit := req.ResetRateLimitUsage != nil && *req.ResetRateLimitUsage
	if resetRateLimit {
		apiKey.Usage5h = 0
		apiKey.Usage1d = 0
		apiKey.Usage7d = 0
		apiKey.Window5hStart = nil
		apiKey.Window1dStart = nil
		apiKey.Window7dStart = nil
		fields.RateLimitUsage = true
	}
	if apiKey.Status != originalStatus {
		fields.Status = true
	}

	if err := s.apiKeyRepo.Update(ctx, apiKey, fields); err != nil {
		return nil, fmt.Errorf("update api key: %w", err)
	}

	s.InvalidateAuthCacheByKey(ctx, apiKey.Key)
	s.compileAPIKeyIPRules(apiKey)
	s.MarkAPIKeyDefaultState(ctx, apiKey)

	// Invalidate Redis rate limit cache so reset takes effect immediately
	if resetRateLimit && s.rateLimitCacheInvalid != nil {
		_ = s.rateLimitCacheInvalid.InvalidateAPIKeyRateLimit(ctx, apiKey.ID)
	}

	return apiKey, nil
}

func apiKeyRoutesContainModelPatterns(routes []domain.APIKeyMultiGroupRoute) bool {
	for _, route := range routes {
		if route.ModelPatterns != nil {
			return true
		}
	}
	return false
}

// applyAPIKeyIPRestrictions applies only the IP lists explicitly present in a
// partial update. A non-nil empty slice intentionally clears the list.
func applyAPIKeyIPRestrictions(apiKey *APIKey, whitelist, blacklist *[]string) {
	if apiKey == nil {
		return
	}
	if whitelist != nil {
		apiKey.IPWhitelist = *whitelist
	}
	if blacklist != nil {
		apiKey.IPBlacklist = *blacklist
	}
}

func validateAPIKeyIPRestrictions(req UpdateAPIKeyRequest) error {
	if req.IPWhitelist != nil && len(*req.IPWhitelist) > 0 {
		if invalid := ip.ValidateIPPatterns(*req.IPWhitelist); len(invalid) > 0 {
			return fmt.Errorf("%w: %v", ErrInvalidIPPattern, invalid)
		}
	}
	if req.IPBlacklist != nil && len(*req.IPBlacklist) > 0 {
		if invalid := ip.ValidateIPPatterns(*req.IPBlacklist); len(invalid) > 0 {
			return fmt.Errorf("%w: %v", ErrInvalidIPPattern, invalid)
		}
	}
	return nil
}

func (s *APIKeyService) updateCafeManagedAPIKey(ctx context.Context, apiKey *APIKey, req UpdateAPIKeyRequest) (*APIKey, error) {
	if apiKey == nil || req.Status == nil || s.cafeManagedKeyUpdater == nil {
		return nil, ErrCafeManagedKeyStateUnavailable
	}
	if err := validateAPIKeyIPRestrictions(req); err != nil {
		return nil, err
	}
	if req.Name != nil {
		apiKey.Name = html.EscapeString(*req.Name)
	}
	applyAPIKeyIPRestrictions(apiKey, req.IPWhitelist, req.IPBlacklist)
	apiKey.Status = *req.Status
	now := time.Now()
	if req.RiskAlertsMuted != nil {
		apiKey.RiskAlertsMuted = *req.RiskAlertsMuted
	}
	if err := s.cafeManagedKeyUpdater.UpdateCafeManagedAPIKey(ctx, apiKey, apiKey.Status, now, req.RiskAlertsMuted); err != nil {
		return nil, fmt.Errorf("update cafe managed api key: %w", err)
	}
	apiKey.UpdatedAt = now
	s.InvalidateAuthCacheByKey(ctx, apiKey.Key)
	s.compileAPIKeyIPRules(apiKey)
	s.MarkAPIKeyDefaultState(ctx, apiKey)
	return apiKey, nil
}

// Delete 删除API Key
func (s *APIKeyService) Delete(ctx context.Context, id int64, userID int64) error {
	apiKey, err := s.apiKeyRepo.GetByID(ctx, id)
	if err != nil {
		return fmt.Errorf("get api key: %w", err)
	}

	// 验证当前用户是否为该 API Key 的所有者
	if apiKey.UserID != userID {
		return ErrInsufficientPerms
	}
	if apiKey.IsCafeRoomManaged() {
		return ErrCafeManagedKeyProtected
	}
	isDefault, err := s.isDefaultAPIKey(ctx, apiKey)
	if err != nil {
		return fmt.Errorf("check default api key: %w", err)
	}
	if isDefault {
		return ErrAPIKeyDefaultProtected
	}

	// 清除Redis缓存（使用 userID 而非 apiKey.UserID）
	if s.cache != nil {
		_ = s.cache.DeleteCreateAttemptCount(ctx, userID)
	}
	s.InvalidateAuthCacheByKey(ctx, apiKey.Key)

	if err := s.apiKeyRepo.Delete(ctx, id); err != nil {
		return fmt.Errorf("delete api key: %w", err)
	}
	s.lastUsedTouchL1.Delete(id)

	return nil
}

func isCafeManagedAPIKeySafeUpdate(req UpdateAPIKeyRequest) bool {
	return req.GroupID == nil &&
		req.MultiGroupRoutes == nil &&
		req.AccountPoolStrategy == nil &&
		req.OpenAIFastPolicy == nil &&
		req.Quota == nil &&
		req.ExpiresAt == nil &&
		!req.ClearExpiration &&
		req.ResetQuota == nil &&
		req.RateLimit5h == nil &&
		req.RateLimit1d == nil &&
		req.RateLimit7d == nil && req.TokenMultiplierCap == nil &&
		req.ResetRateLimitUsage == nil
}

func (s *APIKeyService) loadDefaultAPIKey(ctx context.Context, userID int64) (*APIKey, error) {
	if s == nil || s.apiKeyRepo == nil {
		return nil, fmt.Errorf("api key service is unavailable")
	}
	key, err := s.findDefaultAPIKey(ctx, userID)
	if err != nil {
		return nil, err
	}
	if key != nil {
		return key, nil
	}
	key, _, err = s.EnsureInitialKey(ctx, userID)
	if err != nil {
		return nil, err
	}
	if key == nil {
		return nil, ErrAPIKeyNotFound
	}
	return key, nil
}

func (s *APIKeyService) findDefaultAPIKey(ctx context.Context, userID int64) (*APIKey, error) {
	if s == nil || s.apiKeyRepo == nil {
		return nil, fmt.Errorf("api key service is unavailable")
	}
	keys, _, err := s.apiKeyRepo.ListByUserID(ctx, userID, defaultAPIKeyPagination(), APIKeyListFilters{})
	if err != nil {
		return nil, fmt.Errorf("list default api key: %w", err)
	}
	if len(keys) > 0 {
		key := keys[0]
		key.IsDefault = true
		if strings.TrimSpace(key.AccountPoolStrategy) == "" {
			key.AccountPoolStrategy = AccountPoolStrategySharedOnly
		}
		return &key, nil
	}
	return nil, nil
}

func (s *APIKeyService) isDefaultAPIKey(ctx context.Context, apiKey *APIKey) (bool, error) {
	if s == nil || s.apiKeyRepo == nil || apiKey == nil || apiKey.UserID <= 0 || apiKey.ID <= 0 {
		return false, nil
	}
	defaultKey, err := s.findDefaultAPIKey(ctx, apiKey.UserID)
	if err != nil {
		return false, err
	}
	return defaultKey != nil && defaultKey.ID == apiKey.ID, nil
}

func (s *APIKeyService) MarkAPIKeyDefaultState(ctx context.Context, apiKey *APIKey) {
	if apiKey == nil {
		return
	}
	isDefault, err := s.isDefaultAPIKey(ctx, apiKey)
	if err == nil {
		apiKey.IsDefault = isDefault
	}
}

func (s *APIKeyService) markAPIKeysDefaultState(ctx context.Context, userID int64, keys []APIKey) {
	if len(keys) == 0 || s == nil || s.apiKeyRepo == nil || userID <= 0 {
		return
	}
	defaultKey, err := s.findDefaultAPIKey(ctx, userID)
	if err != nil || defaultKey == nil {
		return
	}
	for i := range keys {
		keys[i].IsDefault = keys[i].ID == defaultKey.ID
	}
}

func defaultAPIKeyPagination() pagination.PaginationParams {
	return pagination.PaginationParams{
		Page:      1,
		PageSize:  1,
		SortOrder: pagination.SortOrderAsc,
	}
}

// ValidateKey 验证API Key是否有效（用于认证中间件）
func (s *APIKeyService) ValidateKey(ctx context.Context, key string) (*APIKey, *User, error) {
	// 获取API Key
	apiKey, err := s.GetByKey(ctx, key)
	if err != nil {
		return nil, nil, err
	}

	// 检查API Key状态
	if !apiKey.IsActive() {
		return nil, nil, infraerrors.Unauthorized("API_KEY_INACTIVE", "api key is not active")
	}

	// 获取用户信息
	user, err := s.userRepo.GetByID(ctx, apiKey.UserID)
	if err != nil {
		return nil, nil, fmt.Errorf("get user: %w", err)
	}

	// 检查用户状态
	if !user.IsActive() {
		return nil, nil, ErrUserNotActive
	}

	return apiKey, user, nil
}

// TouchLastUsed 通过防抖更新 api_keys.last_used_at，减少高频写放大。
// 该操作为尽力而为，不应阻塞主请求链路。
func (s *APIKeyService) TouchLastUsed(ctx context.Context, keyID int64) error {
	if keyID <= 0 {
		return nil
	}

	now := time.Now()
	if v, ok := s.lastUsedTouchL1.Load(keyID); ok {
		if nextAllowedAt, ok := v.(time.Time); ok && now.Before(nextAllowedAt) {
			return nil
		}
	}

	_, err, _ := s.lastUsedTouchSF.Do(strconv.FormatInt(keyID, 10), func() (any, error) {
		latest := time.Now()
		if v, ok := s.lastUsedTouchL1.Load(keyID); ok {
			if nextAllowedAt, ok := v.(time.Time); ok && latest.Before(nextAllowedAt) {
				return nil, nil
			}
		}

		if err := s.apiKeyRepo.UpdateLastUsed(ctx, keyID, latest); err != nil {
			s.lastUsedTouchL1.Store(keyID, latest.Add(apiKeyLastUsedFailBackoff))
			return nil, fmt.Errorf("touch api key last used: %w", err)
		}
		s.lastUsedTouchL1.Store(keyID, latest.Add(apiKeyLastUsedMinTouch))
		return nil, nil
	})
	return err
}

// IncrementUsage 增加API Key使用次数（可选：用于统计）
func (s *APIKeyService) IncrementUsage(ctx context.Context, keyID int64) error {
	// 使用Redis计数器
	if s.cache != nil {
		cacheKey := fmt.Sprintf("apikey:usage:%d:%s", keyID, timezone.Now().Format("2006-01-02"))
		if err := s.cache.IncrementDailyUsage(ctx, cacheKey); err != nil {
			return fmt.Errorf("increment usage: %w", err)
		}
		// 设置24小时过期
		_ = s.cache.SetDailyUsageExpiry(ctx, cacheKey, 24*time.Hour)
	}
	return nil
}

// GetAvailableGroups 获取用户有权限绑定的分组列表
// 返回用户可以选择的分组：
// - 标准类型分组：公开的（非专属）或用户被明确允许的
// - 订阅类型分组：用户有有效订阅的
func (s *APIKeyService) GetAvailableGroups(ctx context.Context, userID int64) ([]Group, error) {
	// 获取用户信息
	user, err := s.userRepo.GetByID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("get user: %w", err)
	}

	// 获取所有活跃分组
	allGroups, err := s.groupRepo.ListActive(ctx)
	if err != nil {
		return nil, fmt.Errorf("list active groups: %w", err)
	}

	// 获取用户的所有有效订阅
	activeSubscriptions, err := s.userSubRepo.ListActiveByUserID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list active subscriptions: %w", err)
	}

	// 构建订阅分组 ID 集合
	subscribedGroupIDs := make(map[int64]bool)
	for _, sub := range activeSubscriptions {
		subscribedGroupIDs[sub.GroupID] = true
	}

	// 过滤出用户有权限的分组
	availableGroups := make([]Group, 0)
	for _, group := range allGroups {
		if s.canUserBindGroupInternal(user, &group, subscribedGroupIDs) {
			availableGroups = append(availableGroups, group)
		}
	}

	return availableGroups, nil
}

// canUserBindGroupInternal 内部方法，检查用户是否可以绑定分组（使用预加载的订阅数据）
func (s *APIKeyService) canUserBindGroupInternal(user *User, group *Group, subscribedGroupIDs map[int64]bool) bool {
	if validateOrdinaryAPIKeyGroup(group) != nil {
		return false
	}
	// 订阅类型分组：需要有效订阅
	if group.IsSubscriptionType() {
		return subscribedGroupIDs[group.ID]
	}
	// 标准类型分组：使用原有逻辑
	return user.CanBindGroup(group.ID, group.IsExclusive)
}

func (s *APIKeyService) SearchAPIKeys(ctx context.Context, userID int64, keyword string, limit int) ([]APIKey, error) {
	keys, err := s.apiKeyRepo.SearchAPIKeys(ctx, userID, keyword, limit)
	if err != nil {
		return nil, fmt.Errorf("search api keys: %w", err)
	}
	return keys, nil
}

// GetUserAllowedGroupIDSet returns the exclusive groups a user may see in a
// public showcase. It does not check subscriptions because visibility and key
// binding intentionally have different rules.
func (s *APIKeyService) GetUserAllowedGroupIDSet(ctx context.Context, userID int64) (map[int64]struct{}, error) {
	user, err := s.userRepo.GetByID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("get user: %w", err)
	}
	allowed := make(map[int64]struct{}, len(user.AllowedGroups))
	for _, groupID := range user.AllowedGroups {
		allowed[groupID] = struct{}{}
	}
	return allowed, nil
}

// GetUserGroupRates 获取用户的专属分组倍率配置
// 返回 map[groupID]rateMultiplier
func (s *APIKeyService) GetUserGroupRates(ctx context.Context, userID int64) (map[int64]float64, error) {
	if s.userGroupRateRepo == nil {
		return nil, nil
	}
	rates, err := s.userGroupRateRepo.GetByUserID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("get user group rates: %w", err)
	}
	return rates, nil
}

// CheckAPIKeyQuotaAndExpiry checks if the API key is valid for use (not expired, quota not exhausted)
// Returns nil if valid, error if invalid
func (s *APIKeyService) CheckAPIKeyQuotaAndExpiry(apiKey *APIKey) error {
	// Check expiration
	if apiKey.IsExpired() {
		return ErrAPIKeyExpired
	}

	// Check quota
	if apiKey.IsQuotaExhausted() {
		return ErrAPIKeyQuotaExhausted
	}

	return nil
}

// UpdateQuotaUsed updates the quota_used field after a request
// Also checks if quota is exhausted and updates status accordingly
func (s *APIKeyService) UpdateQuotaUsed(ctx context.Context, apiKeyID int64, cost float64) error {
	if cost <= 0 {
		return nil
	}

	type quotaStateReader interface {
		IncrementQuotaUsedAndGetState(ctx context.Context, id int64, amount float64) (*APIKeyQuotaUsageState, error)
	}

	if repo, ok := s.apiKeyRepo.(quotaStateReader); ok {
		state, err := repo.IncrementQuotaUsedAndGetState(ctx, apiKeyID, cost)
		if err != nil {
			return fmt.Errorf("increment quota used: %w", err)
		}
		if state != nil && state.Status == StatusAPIKeyQuotaExhausted && strings.TrimSpace(state.Key) != "" {
			s.InvalidateAuthCacheByKey(ctx, state.Key)
		}
		return nil
	}

	// Use repository to atomically increment quota_used
	newQuotaUsed, err := s.apiKeyRepo.IncrementQuotaUsed(ctx, apiKeyID, cost)
	if err != nil {
		return fmt.Errorf("increment quota used: %w", err)
	}

	// Check if quota is now exhausted and update status if needed
	apiKey, err := s.apiKeyRepo.GetByID(ctx, apiKeyID)
	if err != nil {
		return nil // Don't fail the request, just log
	}

	// If quota is set and now exhausted, update status
	if apiKey.Quota > 0 && newQuotaUsed >= apiKey.Quota {
		apiKey.Status = StatusAPIKeyQuotaExhausted
		if err := s.apiKeyRepo.Update(ctx, apiKey, APIKeyUpdateFields{Status: true}); err != nil {
			return nil // Don't fail the request
		}
		// Invalidate cache so next request sees the new status
		s.InvalidateAuthCacheByKey(ctx, apiKey.Key)
	}

	return nil
}

// GetRateLimitData returns rate limit usage and window state for an API key.
func (s *APIKeyService) GetRateLimitData(ctx context.Context, id int64) (*APIKeyRateLimitData, error) {
	return s.apiKeyRepo.GetRateLimitData(ctx, id)
}

// UpdateRateLimitUsage atomically increments rate limit usage counters in the DB.
func (s *APIKeyService) UpdateRateLimitUsage(ctx context.Context, apiKeyID int64, cost float64) error {
	if cost <= 0 {
		return nil
	}
	return s.apiKeyRepo.IncrementRateLimitUsage(ctx, apiKeyID, cost)
}
