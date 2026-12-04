// Package usagestats provides types for usage statistics and reporting.
package usagestats

import "time"

const (
	ModelSourceRequested = "requested"
	ModelSourceUpstream  = "upstream"
	ModelSourceMapping   = "mapping"

	LeaderboardBadgeWeeklyTokenKing  = "weekly_token_king"
	LeaderboardBadgeMonthlyTokenKing = "monthly_token_king"
	LeaderboardBadgeTotalTokenKing   = "total_token_king"
	LeaderboardBadgeNightOwl         = "night_owl"
	LeaderboardBadgeBurstTokenKing   = "burst_token_king"
	LeaderboardBadgeCheckinKing      = "checkin_king"
	LeaderboardBadgeCostSaver        = "cost_saver"
	LeaderboardBadgeCostBurner       = "cost_burner"
)

func IsValidModelSource(source string) bool {
	switch source {
	case ModelSourceRequested, ModelSourceUpstream, ModelSourceMapping:
		return true
	default:
		return false
	}
}

func NormalizeModelSource(source string) string {
	if IsValidModelSource(source) {
		return source
	}
	return ModelSourceRequested
}

// DashboardStats 仪表盘统计
type DashboardStats struct {
	// 用户统计
	TotalUsers    int64 `json:"total_users"`
	TodayNewUsers int64 `json:"today_new_users"` // 今日新增用户数
	ActiveUsers   int64 `json:"active_users"`    // 今日有请求的用户数
	// 小时活跃用户数（UTC 当前小时）
	HourlyActiveUsers int64 `json:"hourly_active_users"`

	// 预聚合新鲜度
	StatsUpdatedAt string `json:"stats_updated_at"`
	StatsStale     bool   `json:"stats_stale"`

	// API Key 统计
	TotalAPIKeys  int64 `json:"total_api_keys"`
	ActiveAPIKeys int64 `json:"active_api_keys"` // 状态为 active 的 API Key 数

	// 账户统计
	TotalAccounts     int64 `json:"total_accounts"`
	NormalAccounts    int64 `json:"normal_accounts"`    // 正常账户数 (schedulable=true, status=active)
	ErrorAccounts     int64 `json:"error_accounts"`     // 异常账户数 (status=error)
	RateLimitAccounts int64 `json:"ratelimit_accounts"` // 限流账户数
	OverloadAccounts  int64 `json:"overload_accounts"`  // 过载账户数

	// 累计 Token 使用统计
	TotalRequests            int64   `json:"total_requests"`
	TotalInputTokens         int64   `json:"total_input_tokens"`
	TotalOutputTokens        int64   `json:"total_output_tokens"`
	TotalCacheCreationTokens int64   `json:"total_cache_creation_tokens"`
	TotalCacheReadTokens     int64   `json:"total_cache_read_tokens"`
	TotalTokens              int64   `json:"total_tokens"`
	TotalCost                float64 `json:"total_cost"`         // 累计标准计费
	TotalActualCost          float64 `json:"total_actual_cost"`  // 累计实际扣除
	TotalAccountCost         float64 `json:"total_account_cost"` // 累计账号成本

	// 今日 Token 使用统计
	TodayRequests            int64   `json:"today_requests"`
	TodayInputTokens         int64   `json:"today_input_tokens"`
	TodayOutputTokens        int64   `json:"today_output_tokens"`
	TodayCacheCreationTokens int64   `json:"today_cache_creation_tokens"`
	TodayCacheReadTokens     int64   `json:"today_cache_read_tokens"`
	TodayTokens              int64   `json:"today_tokens"`
	TodayCost                float64 `json:"today_cost"`         // 今日标准计费
	TodayActualCost          float64 `json:"today_actual_cost"`  // 今日实际扣除
	TodayAccountCost         float64 `json:"today_account_cost"` // 今日账号成本

	// 系统运行统计
	AverageDurationMs float64 `json:"average_duration_ms"` // 平均响应时间

	// 性能指标
	Rpm int64 `json:"rpm"` // 近5分钟平均每分钟请求数
	Tpm int64 `json:"tpm"` // 近5分钟平均每分钟Token数
}

// TrendDataPoint represents a single point in trend data
type TrendDataPoint struct {
	Date                string               `json:"date"`
	Requests            int64                `json:"requests"`
	InputTokens         int64                `json:"input_tokens"`
	OutputTokens        int64                `json:"output_tokens"`
	CacheCreationTokens int64                `json:"cache_creation_tokens"`
	CacheReadTokens     int64                `json:"cache_read_tokens"`
	TotalTokens         int64                `json:"total_tokens"`
	Cost                float64              `json:"cost"`        // 标准计费
	ActualCost          float64              `json:"actual_cost"` // 实际扣除
	ActualCostBreakdown *ActualCostBreakdown `json:"actual_cost_breakdown,omitempty"`
	ModelSpend          []TrendModelSpend    `json:"model_spend,omitempty"`
}

// TrendModelSpend is applied spend attributed to the user's requested model.
type TrendModelSpend struct {
	Model      string  `json:"model"`
	ActualCost float64 `json:"actual_cost"`
}

// ActualCostBreakdown allocates applied spend using each request's stored reference costs.
// It is an attribution of actual credits, not a separate billing ledger.
type ActualCostBreakdown struct {
	Input         float64 `json:"input"`
	Output        float64 `json:"output"`
	CacheCreation float64 `json:"cache_creation"`
	CacheRead     float64 `json:"cache_read"`
	Other         float64 `json:"other"`
}

// ModelStat represents usage statistics for a single model
type ModelStat struct {
	Model               string  `json:"model"`
	Requests            int64   `json:"requests"`
	InputTokens         int64   `json:"input_tokens"`
	OutputTokens        int64   `json:"output_tokens"`
	CacheCreationTokens int64   `json:"cache_creation_tokens"`
	CacheReadTokens     int64   `json:"cache_read_tokens"`
	TotalTokens         int64   `json:"total_tokens"`
	Cost                float64 `json:"cost"`         // 标准计费
	ActualCost          float64 `json:"actual_cost"`  // 实际扣除
	AccountCost         float64 `json:"account_cost"` // 账号成本
}

// EndpointStat represents usage statistics for a single request endpoint.
type EndpointStat struct {
	Endpoint    string  `json:"endpoint"`
	Requests    int64   `json:"requests"`
	TotalTokens int64   `json:"total_tokens"`
	Cost        float64 `json:"cost"`                   // 标准计费
	ActualCost  float64 `json:"actual_cost"`            // 实际扣除
	AccountCost float64 `json:"account_cost,omitempty"` // 账号成本（仅管理员接口返回）
}

// GroupUsageSummary represents service-timezone today, yesterday, and cumulative cost.
type GroupUsageSummary struct {
	GroupID       int64   `json:"group_id"`
	TodayCost     float64 `json:"today_cost"`
	YesterdayCost float64 `json:"yesterday_cost"`
	TotalCost     float64 `json:"total_cost"`
}

// GroupStat represents usage statistics for a single group
type GroupStat struct {
	GroupID     int64   `json:"group_id"`
	GroupName   string  `json:"group_name"`
	Requests    int64   `json:"requests"`
	TotalTokens int64   `json:"total_tokens"`
	Cost        float64 `json:"cost"`         // 标准计费
	ActualCost  float64 `json:"actual_cost"`  // 实际扣除
	AccountCost float64 `json:"account_cost"` // 账号成本
	// InputTokens/CacheReadTokens 用于计算分组缓存命中率：read / (input + read)。
	InputTokens     int64 `json:"input_tokens"`
	CacheReadTokens int64 `json:"cache_read_tokens"`
}

// UserUsageTrendPoint represents user usage trend data point
type UserUsageTrendPoint struct {
	Date       string  `json:"date"`
	UserID     int64   `json:"user_id"`
	Email      string  `json:"email"`
	Username   string  `json:"username"`
	Requests   int64   `json:"requests"`
	Tokens     int64   `json:"tokens"`
	Cost       float64 `json:"cost"`        // 标准计费
	ActualCost float64 `json:"actual_cost"` // 实际扣除
}

// UserSpendingRankingItem represents a user spending ranking row.
type UserSpendingRankingItem struct {
	UserID     int64   `json:"user_id"`
	Email      string  `json:"email"`
	Username   string  `json:"username"`
	ActualCost float64 `json:"actual_cost"` // 实际扣除
	Requests   int64   `json:"requests"`
	Tokens     int64   `json:"tokens"`
}

// UserSpendingRankingResponse represents ranking rows plus total spend for the time range.
type UserSpendingRankingResponse struct {
	Ranking         []UserSpendingRankingItem `json:"ranking"`
	TotalActualCost float64                   `json:"total_actual_cost"`
	TotalRequests   int64                     `json:"total_requests"`
	TotalTokens     int64                     `json:"total_tokens"`
}

// UserLeaderboardItem represents one user-visible leaderboard row.
type UserLeaderboardItem struct {
	Rank                int64    `json:"rank"`
	UserID              int64    `json:"user_id"`
	DisplayName         string   `json:"display_name"`
	EmailMasked         string   `json:"email_masked"`
	AvatarURL           *string  `json:"avatar_url,omitempty"`
	ActualCost          float64  `json:"actual_cost"`
	Requests            int64    `json:"requests"`
	InputTokens         int64    `json:"input_tokens"`
	OutputTokens        int64    `json:"output_tokens"`
	CacheCreationTokens int64    `json:"cache_creation_tokens"`
	CacheReadTokens     int64    `json:"cache_read_tokens"`
	Tokens              int64    `json:"tokens"`
	CostPer1M           float64  `json:"cost_per_1m_tokens"`
	Balance             float64  `json:"balance"`
	Badges              []string `json:"badges,omitempty"`
	RankChange          *int64   `json:"rank_change,omitempty"`
	RankNew             bool     `json:"rank_new,omitempty"`
	IsCurrentUser       bool     `json:"is_current_user"`
	Username            string   `json:"-"`
	Email               string   `json:"-"`
}

// UserLeaderboardTokenTrendPoint represents one daily token total for the
// leaderboard summary trend.
type UserLeaderboardTokenTrendPoint struct {
	Date        string `json:"date"`
	TotalTokens int64  `json:"total_tokens"`
}

// UserLeaderboardDailyChampion represents one day's top token user for the
// leaderboard calendar.
type UserLeaderboardDailyChampion struct {
	Date        string  `json:"date"`
	UserID      int64   `json:"user_id"`
	DisplayName string  `json:"display_name"`
	EmailMasked string  `json:"email_masked"`
	AvatarURL   *string `json:"avatar_url,omitempty"`
	Tokens      int64   `json:"tokens"`
	Username    string  `json:"-"`
	Email       string  `json:"-"`
}

// UserLeaderboardModelItem represents one model row in the user-visible leaderboard.
type UserLeaderboardModelItem struct {
	Rank          int64    `json:"rank"`
	Model         string   `json:"model"`
	Requests      int64    `json:"requests"`
	InputTokens   int64    `json:"input_tokens"`
	OutputTokens  int64    `json:"output_tokens"`
	Tokens        int64    `json:"tokens"`
	GrowthPercent *float64 `json:"growth_percent,omitempty"`
	RankChange    *int64   `json:"rank_change,omitempty"`
}

// UserLeaderboardBadgeLeaders represents users that should receive special leaderboard badges.
type UserLeaderboardBadgeLeaders struct {
	WeeklyTokenKingUserID  int64
	MonthlyTokenKingUserID int64
	TotalTokenKingUserID   int64
	NightOwlUserID         int64
	BurstTokenKingUserID   int64
	CheckinKingUserID      int64
	CostSaverUserID        int64
	CostBurnerUserID       int64
}

// LeaderboardDailyRewardTier represents the configured balance reward for one rank.
type LeaderboardDailyRewardTier struct {
	Rank   int     `json:"rank"`
	Amount float64 `json:"amount"`
}

// LeaderboardDailyRewardTopUser represents one masked last-week top user.
type LeaderboardDailyRewardTopUser struct {
	Rank          int64    `json:"rank"`
	UserID        int64    `json:"user_id,omitempty"`
	DisplayName   string   `json:"display_name"`
	EmailMasked   string   `json:"email_masked,omitempty"`
	AvatarURL     *string  `json:"avatar_url,omitempty"`
	Tokens        int64    `json:"tokens,omitempty"`
	ActualCost    float64  `json:"actual_cost,omitempty"`
	Claimed       bool     `json:"claimed,omitempty"`
	ClaimedAmount *float64 `json:"claimed_amount,omitempty"`
	IsCurrentUser bool     `json:"is_current_user,omitempty"`
	LotteryWinner bool     `json:"lottery_winner,omitempty"`
	Username      string   `json:"-"`
	Email         string   `json:"-"`
}

// LeaderboardDailyRewards represents last week's reward settlement status.
type LeaderboardDailyRewards struct {
	RewardDate               string                          `json:"reward_date"`
	SettlementTimezone       string                          `json:"settlement_timezone"`
	SettlementReady          bool                            `json:"settlement_ready"`
	ClaimAvailableAt         string                          `json:"claim_available_at"`
	Enabled                  bool                            `json:"enabled"`
	MinTotalActualCost       float64                         `json:"min_total_actual_cost"`
	YesterdayTotalActualCost float64                         `json:"yesterday_total_actual_cost"`
	ThresholdMet             bool                            `json:"threshold_met"`
	RewardMode               string                          `json:"reward_mode,omitempty"`
	RedPacketPoolAmount      float64                         `json:"red_packet_pool_amount,omitempty"`
	RedPacketMinAmount       float64                         `json:"red_packet_min_amount,omitempty"`
	RedPacketMaxAmount       float64                         `json:"red_packet_max_amount,omitempty"`
	RedPacketCount           int                             `json:"red_packet_count,omitempty"`
	RedPacketClaimedCount    int                             `json:"red_packet_claimed_count,omitempty"`
	LotteryAmount            float64                         `json:"lottery_amount,omitempty"`
	LotteryCron              string                          `json:"lottery_cron,omitempty"`
	LotteryDrawAt            string                          `json:"lottery_draw_at,omitempty"`
	LotteryWinnerRank        *int64                          `json:"lottery_winner_rank,omitempty"`
	LotteryWinnerUserID      *int64                          `json:"lottery_winner_user_id,omitempty"`
	LotteryWinnerDisplayName *string                         `json:"lottery_winner_display_name,omitempty"`
	LotteryWinnerEmailMasked *string                         `json:"lottery_winner_email_masked,omitempty"`
	Rewards                  []LeaderboardDailyRewardTier    `json:"rewards"`
	TopUsers                 []LeaderboardDailyRewardTopUser `json:"top_users"`
	CurrentUserRank          int64                           `json:"current_user_rank"`
	CurrentUserRewardAmount  float64                         `json:"current_user_reward_amount"`
	CanClaim                 bool                            `json:"can_claim"`
	Claimed                  bool                            `json:"claimed"`
	Reason                   string                          `json:"reason"`
}

// UserLeaderboardResponse represents the user dashboard leaderboard payload.
type UserLeaderboardResponse struct {
	Period           string                           `json:"period"`
	StartDate        string                           `json:"start_date"`
	EndDate          string                           `json:"end_date"`
	GeneratedAt      string                           `json:"generated_at"`
	TotalActualCost  float64                          `json:"total_actual_cost"`
	TotalRequests    int64                            `json:"total_requests"`
	TotalTokens      int64                            `json:"total_tokens"`
	Ranking          []UserLeaderboardItem            `json:"ranking"`
	CurrentUserEntry *UserLeaderboardItem             `json:"current_user_entry"`
	ModelRanking     []UserLeaderboardModelItem       `json:"model_ranking"`
	TotalModels      int64                            `json:"total_models"`
	DailyRewards     *LeaderboardDailyRewards         `json:"daily_rewards,omitempty"`
	RecentTokenTrend []UserLeaderboardTokenTrendPoint `json:"recent_token_trend"`
	DailyChampions   []UserLeaderboardDailyChampion   `json:"daily_champions"`
}

// UserBreakdownItem represents per-user usage breakdown within a dimension (group, model, endpoint).
type UserBreakdownItem struct {
	UserID       int64   `json:"user_id"`
	Email        string  `json:"email"`
	Requests     int64   `json:"requests"`
	InputTokens  int64   `json:"input_tokens"`
	OutputTokens int64   `json:"output_tokens"`
	CacheTokens  int64   `json:"cache_tokens"`
	TotalTokens  int64   `json:"total_tokens"`
	Cost         float64 `json:"cost"`         // 标准计费
	ActualCost   float64 `json:"actual_cost"`  // 实际扣除
	AccountCost  float64 `json:"account_cost"` // 账号成本
}

// UserBreakdownDimension specifies the dimension to filter for user breakdown.
type UserBreakdownDimension struct {
	GroupID      int64  // filter by group_id (>0 to enable)
	Model        string // filter by model name (non-empty to enable)
	ModelType    string // "requested", "upstream", or "mapping"
	Endpoint     string // filter by endpoint value (non-empty to enable)
	EndpointType string // "inbound", "upstream", or "path"
	// Additional filter conditions
	UserID             int64  // filter by user_id (>0 to enable)
	APIKeyID           int64  // filter by api_key_id (>0 to enable)
	AccountID          int64  // filter by account_id (>0 to enable)
	RequestType        *int16 // filter by request_type (non-nil to enable)
	Stream             *bool  // filter by stream flag (non-nil to enable)
	NativeCompactionV2 *bool  // filter by native compaction flag
	BillingType        *int8  // filter by billing_type (non-nil to enable)
	SortBy             string // repository allowlisted sort key
}

// APIKeyUsageTrendPoint represents API key usage trend data point
type APIKeyUsageTrendPoint struct {
	Date     string `json:"date"`
	APIKeyID int64  `json:"api_key_id"`
	KeyName  string `json:"key_name"`
	Requests int64  `json:"requests"`
	Tokens   int64  `json:"tokens"`
}

// APIKeyDailyUsagePoint represents one day of usage for a single API key.
type APIKeyDailyUsagePoint struct {
	Date             string  `json:"date"`
	Requests         int64   `json:"requests"`
	InputTokens      int64   `json:"input_tokens"`
	OutputTokens     int64   `json:"output_tokens"`
	CacheReadTokens  int64   `json:"cache_read_tokens"`
	CacheWriteTokens int64   `json:"cache_write_tokens"`
	TotalTokens      int64   `json:"total_tokens"`
	Cost             float64 `json:"cost"`        // 标准计费
	ActualCost       float64 `json:"actual_cost"` // 实际扣除
}

// UserDashboardStats 用户仪表盘统计
type UserDashboardStats struct {
	// API Key 统计
	TotalAPIKeys  int64 `json:"total_api_keys"`
	ActiveAPIKeys int64 `json:"active_api_keys"`

	// 累计 Token 使用统计
	TotalRequests            int64   `json:"total_requests"`
	TotalInputTokens         int64   `json:"total_input_tokens"`
	TotalOutputTokens        int64   `json:"total_output_tokens"`
	TotalCacheCreationTokens int64   `json:"total_cache_creation_tokens"`
	TotalCacheReadTokens     int64   `json:"total_cache_read_tokens"`
	TotalTokens              int64   `json:"total_tokens"`
	TotalCost                float64 `json:"total_cost"`        // 累计标准计费
	TotalActualCost          float64 `json:"total_actual_cost"` // 累计实际扣除

	// 今日 Token 使用统计
	TodayRequests            int64   `json:"today_requests"`
	TodayInputTokens         int64   `json:"today_input_tokens"`
	TodayOutputTokens        int64   `json:"today_output_tokens"`
	TodayCacheCreationTokens int64   `json:"today_cache_creation_tokens"`
	TodayCacheReadTokens     int64   `json:"today_cache_read_tokens"`
	TodayTokens              int64   `json:"today_tokens"`
	TodayCost                float64 `json:"today_cost"`        // 今日标准计费
	TodayActualCost          float64 `json:"today_actual_cost"` // 今日实际扣除
	PendingBillingCount      int64   `json:"pending_billing_count"`
	FailedBillingCount       int64   `json:"failed_billing_count"`
	PendingBillingCost       float64 `json:"pending_billing_cost"` // 已计算但尚未扣除
	FailedBillingCost        float64 `json:"failed_billing_cost"`  // 结算失败待人工/重试处理

	// 性能统计
	AverageDurationMs float64 `json:"average_duration_ms"`

	// 性能指标
	Rpm int64 `json:"rpm"` // 近5分钟平均每分钟请求数
	Tpm int64 `json:"tpm"` // 近5分钟平均每分钟Token数

	// 按"有效平台"维度拆分（与 ops 路径口径一致：group.platform 优先，否则 account.platform）
	ByPlatform []PlatformDashboardStats `json:"by_platform,omitempty"`
}

// PlatformDashboardStats 单个平台的用量明细。
type PlatformDashboardStats struct {
	Platform        string  `json:"platform"`
	TotalRequests   int64   `json:"total_requests"`
	TotalTokens     int64   `json:"total_tokens"`
	TotalActualCost float64 `json:"total_actual_cost"`
	TodayRequests   int64   `json:"today_requests"`
	TodayTokens     int64   `json:"today_tokens"`
	TodayActualCost float64 `json:"today_actual_cost"`
}

// UsageLogFilters represents filters for usage log queries
type UsageLogFilters struct {
	UserID    int64
	APIKeyID  int64
	AccountID int64
	GroupID   int64
	RequestID string
	Model     string
	// ModelFilterSource controls how Model is matched. Empty preserves raw usage_logs.model semantics.
	ModelFilterSource  string
	TrendTimezone      string // Resolved calendar timezone for trend buckets.
	IncludeModelSpend  bool   // Opt-in requested-model attribution for user trends.
	RequestType        *int16
	Stream             *bool
	NativeCompactionV2 *bool
	BillingType        *int8
	BillingMode        string
	// UpstreamModelMismatch is tri-state; false intentionally excludes NULL rows.
	UpstreamModelMismatch *bool
	StartTime             *time.Time
	EndTime               *time.Time
	// ExactTotal requests exact COUNT(*) for pagination. Default false for fast large-table paging.
	ExactTotal bool
}

// UsageStats represents usage statistics
type UsageStats struct {
	TotalRequests            int64          `json:"total_requests"`
	TotalInputTokens         int64          `json:"total_input_tokens"`
	TotalOutputTokens        int64          `json:"total_output_tokens"`
	TotalCacheTokens         int64          `json:"total_cache_tokens"`
	TotalCacheCreationTokens int64          `json:"total_cache_creation_tokens"`
	TotalCacheReadTokens     int64          `json:"total_cache_read_tokens"`
	TotalTokens              int64          `json:"total_tokens"`
	TotalCost                float64        `json:"total_cost"`
	TotalActualCost          float64        `json:"total_actual_cost"`
	TotalAccountCost         *float64       `json:"total_account_cost,omitempty"`
	AverageDurationMs        float64        `json:"average_duration_ms"`
	Endpoints                []EndpointStat `json:"endpoints,omitempty"`
	UpstreamEndpoints        []EndpointStat `json:"upstream_endpoints,omitempty"`
	EndpointPaths            []EndpointStat `json:"endpoint_paths,omitempty"`
}

// PlatformUsage 表示某用户/某 API key 在单个"有效平台"维度的用量明细。
// Platform 取值与 ops 路径口径一致：优先 groups.platform，否则 accounts.platform。
type PlatformUsage struct {
	Platform        string  `json:"platform"`
	TodayActualCost float64 `json:"today_actual_cost"`
	TotalActualCost float64 `json:"total_actual_cost"`
}

// BatchUserUsageStats represents usage stats for a single user
type BatchUserUsageStats struct {
	UserID          int64           `json:"user_id"`
	TodayActualCost float64         `json:"today_actual_cost"`
	TotalActualCost float64         `json:"total_actual_cost"`
	ByPlatform      []PlatformUsage `json:"by_platform,omitempty"`
}

// BatchAPIKeyUsageStats represents usage stats for a single API key
type BatchAPIKeyUsageStats struct {
	APIKeyID        int64   `json:"api_key_id"`
	TodayActualCost float64 `json:"today_actual_cost"`
	TotalActualCost float64 `json:"total_actual_cost"`
}

// AccountUsageHistory represents daily usage history for an account
type AccountUsageHistory struct {
	Date       string  `json:"date"`
	Label      string  `json:"label"`
	Requests   int64   `json:"requests"`
	Tokens     int64   `json:"tokens"`
	Cost       float64 `json:"cost"`        // 标准计费（total_cost）
	ActualCost float64 `json:"actual_cost"` // 账号口径费用（total_cost * account_rate_multiplier）
	UserCost   float64 `json:"user_cost"`   // 用户口径费用（actual_cost，受分组倍率影响）
}

// AccountUsageSummary represents summary statistics for an account
type AccountUsageSummary struct {
	Days              int     `json:"days"`
	ActualDaysUsed    int     `json:"actual_days_used"`
	TotalCost         float64 `json:"total_cost"`      // 账号口径费用
	TotalUserCost     float64 `json:"total_user_cost"` // 用户口径费用
	TotalStandardCost float64 `json:"total_standard_cost"`
	TotalRequests     int64   `json:"total_requests"`
	TotalTokens       int64   `json:"total_tokens"`
	AvgDailyCost      float64 `json:"avg_daily_cost"` // 账号口径日均
	AvgDailyUserCost  float64 `json:"avg_daily_user_cost"`
	AvgDailyRequests  float64 `json:"avg_daily_requests"`
	AvgDailyTokens    float64 `json:"avg_daily_tokens"`
	AvgDurationMs     float64 `json:"avg_duration_ms"`
	Today             *struct {
		Date     string  `json:"date"`
		Cost     float64 `json:"cost"`
		UserCost float64 `json:"user_cost"`
		Requests int64   `json:"requests"`
		Tokens   int64   `json:"tokens"`
	} `json:"today"`
	HighestCostDay *struct {
		Date     string  `json:"date"`
		Label    string  `json:"label"`
		Cost     float64 `json:"cost"`
		UserCost float64 `json:"user_cost"`
		Requests int64   `json:"requests"`
	} `json:"highest_cost_day"`
	HighestRequestDay *struct {
		Date     string  `json:"date"`
		Label    string  `json:"label"`
		Requests int64   `json:"requests"`
		Cost     float64 `json:"cost"`
		UserCost float64 `json:"user_cost"`
	} `json:"highest_request_day"`
}

// AccountUsageStatsResponse represents the full usage statistics response for an account
type AccountUsageStatsResponse struct {
	History           []AccountUsageHistory `json:"history"`
	Summary           AccountUsageSummary   `json:"summary"`
	Models            []ModelStat           `json:"models"`
	Endpoints         []EndpointStat        `json:"endpoints"`
	UpstreamEndpoints []EndpointStat        `json:"upstream_endpoints"`
}
