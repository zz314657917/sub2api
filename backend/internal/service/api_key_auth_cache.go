package service

import (
	"time"

	"github.com/Wei-Shaw/sub2api/internal/domain"
)

// APIKeyAuthSnapshot API Key 认证缓存快照（仅包含认证所需字段）
type APIKeyAuthSnapshot struct {
	Version                 int                            `json:"version"`
	APIKeyID                int64                          `json:"api_key_id"`
	UserID                  int64                          `json:"user_id"`
	PinnedAccountID         int64                          `json:"pinned_account_id,omitempty"`
	ManagedBindingID        int64                          `json:"managed_binding_id,omitempty"`
	ManagedBindingExpiresAt *time.Time                     `json:"managed_binding_expires_at,omitempty"`
	ManagedSourceType       string                         `json:"managed_source_type,omitempty"`
	ManagedSourceID         *int64                         `json:"managed_source_id,omitempty"`
	GroupID                 *int64                         `json:"group_id,omitempty"`
	MultiGroupRoutes        []domain.APIKeyMultiGroupRoute `json:"multi_group_routes,omitempty"`
	AccountPoolStrategy     string                         `json:"account_pool_strategy,omitempty"`
	RiskAlertsMuted         bool                           `json:"risk_alerts_muted"`
	OpenAIFastPolicy        string                         `json:"openai_fast_policy"`
	Name                    string                         `json:"name"`
	Status                  string                         `json:"status"`
	IPWhitelist             []string                       `json:"ip_whitelist,omitempty"`
	IPBlacklist             []string                       `json:"ip_blacklist,omitempty"`
	User                    APIKeyAuthUserSnapshot         `json:"user"`
	Group                   *APIKeyAuthGroupSnapshot       `json:"group,omitempty"`
	RouteGroups             []APIKeyAuthGroupSnapshot      `json:"route_groups,omitempty"`

	// Quota fields for API Key independent quota feature
	Quota     float64 `json:"quota"`      // Quota limit in USD (0 = unlimited)
	QuotaUsed float64 `json:"quota_used"` // Used quota amount

	// Expiration field for API Key expiration feature
	ExpiresAt *time.Time `json:"expires_at,omitempty"` // Expiration time (nil = never expires)

	// Rate limit configuration (only limits, not usage - usage read from Redis at check time)
	RateLimit5h        float64 `json:"rate_limit_5h"`
	RateLimit1d        float64 `json:"rate_limit_1d"`
	RateLimit7d        float64 `json:"rate_limit_7d"`
	TokenMultiplierCap float64 `json:"token_multiplier_cap"`
}

// APIKeyAuthUserSnapshot 用户快照
type APIKeyAuthUserSnapshot struct {
	ID            int64   `json:"id"`
	Status        string  `json:"status"`
	Role          string  `json:"role"`
	Balance       float64 `json:"balance"`
	Concurrency   int     `json:"concurrency"`
	AllowedGroups []int64 `json:"allowed_groups,omitempty"`

	// Balance notification fields (required for CheckBalanceAfterDeduction)
	Email                      string             `json:"email"`
	Username                   string             `json:"username"`
	KeyRiskAlertsEnabled       bool               `json:"key_risk_alerts_enabled"`
	BalanceNotifyEnabled       bool               `json:"balance_notify_enabled"`
	BalanceNotifyThresholdType string             `json:"balance_notify_threshold_type"`
	BalanceNotifyThreshold     *float64           `json:"balance_notify_threshold,omitempty"`
	BalanceNotifyExtraEmails   []NotifyEmailEntry `json:"balance_notify_extra_emails,omitempty"`
	TotalRecharged             float64            `json:"total_recharged"`

	// RPMLimit 用户级每分钟请求数上限（0 = 不限制）；用于 billing_cache_service.checkRPM 兜底判断。
	RPMLimit int `json:"rpm_limit"`

	// A positive group ID records a successful lookup, even when the override is nil.
	UserGroupRPMOverrideGroupID int64 `json:"user_group_rpm_override_group_id,omitempty"`
	UserGroupRPMOverride        *int  `json:"user_group_rpm_override,omitempty"`
}

// APIKeyAuthGroupSnapshot 分组快照
type APIKeyAuthGroupSnapshot struct {
	ID                              int64    `json:"id"`
	Name                            string   `json:"name"`
	Platform                        string   `json:"platform"`
	AccessMode                      string   `json:"access_mode"`
	IsExclusive                     bool     `json:"is_exclusive"`
	Status                          string   `json:"status"`
	SubscriptionType                string   `json:"subscription_type"`
	RoutingScope                    string   `json:"routing_scope"`
	RateMultiplier                  float64  `json:"rate_multiplier"`
	DailyLimitUSD                   *float64 `json:"daily_limit_usd,omitempty"`
	WeeklyLimitUSD                  *float64 `json:"weekly_limit_usd,omitempty"`
	MonthlyLimitUSD                 *float64 `json:"monthly_limit_usd,omitempty"`
	AllowImageGeneration            bool     `json:"allow_image_generation"`
	ImageRateIndependent            bool     `json:"image_rate_independent"`
	ImageRateMultiplier             float64  `json:"image_rate_multiplier"`
	ImagePrice1K                    *float64 `json:"image_price_1k,omitempty"`
	ImagePrice2K                    *float64 `json:"image_price_2k,omitempty"`
	ImagePrice4K                    *float64 `json:"image_price_4k,omitempty"`
	ClaudeCodeOnly                  bool     `json:"claude_code_only"`
	FallbackGroupID                 *int64   `json:"fallback_group_id,omitempty"`
	FallbackGroupIDOnInvalidRequest *int64   `json:"fallback_group_id_on_invalid_request,omitempty"`

	// Model routing is used by gateway account selection, so it must be part of auth cache snapshot.
	// Only anthropic groups use these fields; others may leave them empty.
	ModelRouting        map[string][]int64 `json:"model_routing,omitempty"`
	ModelRoutingEnabled bool               `json:"model_routing_enabled"`
	ModelMatchPatterns  []string           `json:"model_match_patterns,omitempty"`
	MCPXMLInject        bool               `json:"mcp_xml_inject"`

	// 支持的模型系列（仅 antigravity 平台使用）
	SupportedModelScopes []string `json:"supported_model_scopes,omitempty"`

	// OpenAI Messages 调度配置（仅 openai 平台使用）
	ForceOpenAIFast             bool                              `json:"force_openai_fast"`
	ForceOpenAIUltrafast        bool                              `json:"force_openai_ultrafast"`
	AllowMessagesDispatch       bool                              `json:"allow_messages_dispatch"`
	AllowLive                   bool                              `json:"allow_live"`
	DefaultMappedModel          string                            `json:"default_mapped_model,omitempty"`
	MessagesDispatchModelConfig OpenAIMessagesDispatchModelConfig `json:"messages_dispatch_model_config,omitempty"`
	ModelsListConfig            GroupModelsListConfig             `json:"models_list_config,omitempty"`

	MaxReasoningEffort          string `json:"max_reasoning_effort"`
	MaxReasoningEffortOverLimit string `json:"max_reasoning_effort_over_limit"`

	// RPMLimit 分组级每分钟请求数上限（0 = 不限制）；用于 billing_cache_service.checkRPM 级联判断。
	RPMLimit int `json:"rpm_limit"`

	// 高峰时段倍率：PeakRateEnabled 为 true 且请求时刻处于 [PeakStart, PeakEnd) 时，
	// token 计费倍率额外乘以 PeakRateMultiplier（详见 Group.PeakMultiplierAt）。
	// 必须随快照缓存，否则扣费路径拿到的 apiKey.Group 缺字段、高峰倍率失效。
	PeakRateEnabled    bool    `json:"peak_rate_enabled"`
	PeakStart          string  `json:"peak_start"`
	PeakEnd            string  `json:"peak_end"`
	PeakRateMultiplier float64 `json:"peak_rate_multiplier"`

	// LongContextPricingEnabled controls the group-level OpenAI long-context
	// billing gate and must survive API-key auth cache round-trips.
	LongContextPricingEnabled bool `json:"long_context_pricing_enabled"`
}

// APIKeyAuthCacheEntry 缓存条目，支持负缓存
type APIKeyAuthCacheEntry struct {
	NotFound bool                `json:"not_found"`
	Snapshot *APIKeyAuthSnapshot `json:"snapshot,omitempty"`
}
