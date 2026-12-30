package service

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	apptimezone "github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"golang.org/x/text/unicode/norm"
)

var (
	ErrUsageLogNotFound = infraerrors.NotFound("USAGE_LOG_NOT_FOUND", "usage log not found")
)

const leaderboardStatsCacheTTL = time.Hour
const annualReportHighlightsTimeout = 3 * time.Second

// leaderboardFullRankingLimit asks the repository for every ranked user so a
// single cached ranking can serve all callers.
const leaderboardFullRankingLimit = math.MaxInt32

// CreateUsageLogRequest 创建使用日志请求
type CreateUsageLogRequest struct {
	UserID                int64   `json:"user_id"`
	APIKeyID              int64   `json:"api_key_id"`
	AccountID             int64   `json:"account_id"`
	RequestID             string  `json:"request_id"`
	Model                 string  `json:"model"`
	InputTokens           int     `json:"input_tokens"`
	OutputTokens          int     `json:"output_tokens"`
	CacheCreationTokens   int     `json:"cache_creation_tokens"`
	CacheReadTokens       int     `json:"cache_read_tokens"`
	CacheCreation5mTokens int     `json:"cache_creation_5m_tokens"`
	CacheCreation1hTokens int     `json:"cache_creation_1h_tokens"`
	InputCost             float64 `json:"input_cost"`
	OutputCost            float64 `json:"output_cost"`
	CacheCreationCost     float64 `json:"cache_creation_cost"`
	CacheReadCost         float64 `json:"cache_read_cost"`
	TotalCost             float64 `json:"total_cost"`
	ActualCost            float64 `json:"actual_cost"`
	RateMultiplier        float64 `json:"rate_multiplier"`
	Stream                bool    `json:"stream"`
	DurationMs            *int    `json:"duration_ms"`
}

// UsageStats 使用统计
type UsageStats struct {
	TotalRequests            int64   `json:"total_requests"`
	TotalInputTokens         int64   `json:"total_input_tokens"`
	TotalOutputTokens        int64   `json:"total_output_tokens"`
	TotalCacheTokens         int64   `json:"total_cache_tokens"`
	TotalCacheCreationTokens int64   `json:"total_cache_creation_tokens"`
	TotalCacheReadTokens     int64   `json:"total_cache_read_tokens"`
	TotalTokens              int64   `json:"total_tokens"`
	TotalCost                float64 `json:"total_cost"`
	TotalActualCost          float64 `json:"total_actual_cost"`
	AverageDurationMs        float64 `json:"average_duration_ms"`
}

// UsageService 使用统计服务
type UsageService struct {
	usageRepo            UsageLogRepository
	userRepo             UserRepository
	entClient            *dbent.Client
	authCacheInvalidator APIKeyAuthCacheInvalidator
	settingRepo          SettingRepository
	redeemRepo           RedeemCodeRepository
	badgeCacheMu         sync.Mutex
	badgeCache           map[string]leaderboardBadgeCacheEntry
	leaderboardCacheMu   sync.Mutex
	leaderboardRefreshMu sync.Mutex
	leaderboardRefreshes map[string]*leaderboardRefresh
	userLeaderboardCache map[string]leaderboardUserCacheEntry
	modelRankingCache    map[string]leaderboardModelRankingCacheEntry
	recentTrendCache     map[string]leaderboardRecentTrendCacheEntry
	dailyChampionsCache  map[string]leaderboardDailyChampionsCacheEntry
}

type userLeaderboardBadgeLeaderRepository interface {
	GetUserLeaderboardBadgeLeaders(ctx context.Context, weekStart, weekEnd, monthStart, monthEnd, costStart, costEnd time.Time, userTZ string) (*usagestats.UserLeaderboardBadgeLeaders, error)
}

type leaderboardModelRankingRepository interface {
	GetLeaderboardModelRanking(ctx context.Context, startTime, endTime time.Time, limit int) ([]usagestats.UserLeaderboardModelItem, int64, error)
}

type leaderboardRecentTrendRepository interface {
	GetLeaderboardRecentTokenTrend(ctx context.Context, startTime, endTime time.Time) ([]usagestats.UserLeaderboardTokenTrendPoint, error)
}

type leaderboardDailyChampionsRepository interface {
	GetLeaderboardDailyChampions(ctx context.Context, startTime, endTime time.Time) ([]usagestats.UserLeaderboardDailyChampion, error)
}

type userAnnualUsageRepository interface {
	GetUserAnnualUsageDailyStats(ctx context.Context, userID int64, startDate, endDateExclusive time.Time) ([]UserAnnualUsageDailyStat, time.Time, error)
}

// Retained request details are optional and independent of the daily rollups.
type userAnnualUsageHighlightsRepository interface {
	GetUserAnnualUsageHighlights(ctx context.Context, userID int64, yearStart, yearEndExclusive, generatedAt time.Time) (topModels []UserAnnualReportModelStat, lastCall time.Time, err error)
}

type UserAnnualUsageDailyStat struct {
	Date                time.Time
	Requests            int64
	Tokens              int64
	InputTokens         int64
	OutputTokens        int64
	CacheCreationTokens int64
	CacheReadTokens     int64
	ActualCost          float64
	NightRequests       int64
}

type UserAnnualReportModelStat struct {
	Model    string `json:"model"`
	Requests int64  `json:"requests"`
	Tokens   int64  `json:"tokens"`
}

type UserAnnualReport struct {
	Year                  int                          `json:"year"`
	Timezone              string                       `json:"timezone"`
	GeneratedAt           string                       `json:"generated_at"`
	MaskedUsername        *string                      `json:"masked_username"`
	DaysSinceRegistration *int                         `json:"days_since_registration"`
	FavoriteModel         *string                      `json:"favorite_model"`
	TopModels             []UserAnnualReportModelStat  `json:"top_models"`
	LastCallAt            *string                      `json:"last_call_at"`
	Coverage              UserAnnualReportCoverage     `json:"coverage"`
	Summary               UserAnnualReportSummary      `json:"summary"`
	Monthly               []UserAnnualReportMonth      `json:"monthly_trend"`
	DailyUsage            []UserAnnualReportDailyUsage `json:"daily_usage"`
	PeakDays              []UserAnnualReportPeakDay    `json:"peak_days"`
}

type UserAnnualReportDailyUsage struct {
	Date     string `json:"date"`
	Requests int64  `json:"requests"`
	Tokens   int64  `json:"tokens"`
}

type UserAnnualReportCoverage struct {
	StartDate        string `json:"start_date"`
	EndDateExclusive string `json:"end_date_exclusive"`
	Complete         bool   `json:"complete"`
	Status           string `json:"status"`
}

type UserAnnualReportSummary struct {
	Requests            int64   `json:"requests"`
	Tokens              int64   `json:"tokens"`
	InputTokens         int64   `json:"input_tokens"`
	OutputTokens        int64   `json:"output_tokens"`
	CacheCreationTokens int64   `json:"cache_creation_tokens"`
	CacheReadTokens     int64   `json:"cache_read_tokens"`
	ActualCost          float64 `json:"actual_cost"`
	ActiveDays          int     `json:"active_days"`
	NightRequests       int64   `json:"night_requests"`
}

type UserAnnualReportMonth struct {
	Month      string  `json:"month"`
	Available  bool    `json:"available"`
	Requests   int64   `json:"requests"`
	Tokens     int64   `json:"tokens"`
	ActualCost float64 `json:"actual_cost"`
}

type UserAnnualReportPeakDay struct {
	Date       string  `json:"date"`
	Requests   int64   `json:"requests"`
	Tokens     int64   `json:"tokens"`
	ActualCost float64 `json:"actual_cost"`
}

type leaderboardBadgeCacheEntry struct {
	expiresAt time.Time
	leaders   *usagestats.UserLeaderboardBadgeLeaders
}

type leaderboardUserCacheEntry struct {
	expiresAt   time.Time
	leaderboard *usagestats.UserLeaderboardResponse
}

type leaderboardModelRankingCacheEntry struct {
	expiresAt   time.Time
	items       []usagestats.UserLeaderboardModelItem
	totalModels int64
}

type leaderboardRecentTrendCacheEntry struct {
	expiresAt time.Time
	points    []usagestats.UserLeaderboardTokenTrendPoint
}

type leaderboardDailyChampionsCacheEntry struct {
	expiresAt time.Time
	champions []usagestats.UserLeaderboardDailyChampion
}

// NewUsageService 创建使用统计服务实例
func NewUsageService(usageRepo UsageLogRepository, userRepo UserRepository, entClient *dbent.Client, authCacheInvalidator APIKeyAuthCacheInvalidator) *UsageService {
	return &UsageService{
		usageRepo:            usageRepo,
		userRepo:             userRepo,
		entClient:            entClient,
		authCacheInvalidator: authCacheInvalidator,
		badgeCache:           make(map[string]leaderboardBadgeCacheEntry),
		userLeaderboardCache: make(map[string]leaderboardUserCacheEntry),
		modelRankingCache:    make(map[string]leaderboardModelRankingCacheEntry),
		recentTrendCache:     make(map[string]leaderboardRecentTrendCacheEntry),
		dailyChampionsCache:  make(map[string]leaderboardDailyChampionsCacheEntry),
	}
}

// SetLeaderboardRewardDependencies wires optional repositories used by leaderboard rewards.
func (s *UsageService) SetLeaderboardRewardDependencies(settingRepo SettingRepository, redeemRepo RedeemCodeRepository) {
	s.settingRepo = settingRepo
	s.redeemRepo = redeemRepo
}

// ProvideUsageService creates UsageService with optional leaderboard reward dependencies.
func ProvideUsageService(usageRepo UsageLogRepository, userRepo UserRepository, settingRepo SettingRepository, redeemRepo RedeemCodeRepository, entClient *dbent.Client, authCacheInvalidator APIKeyAuthCacheInvalidator) *UsageService {
	svc := NewUsageService(usageRepo, userRepo, entClient, authCacheInvalidator)
	svc.SetLeaderboardRewardDependencies(settingRepo, redeemRepo)
	return svc
}

// Create 创建使用日志
func (s *UsageService) Create(ctx context.Context, req CreateUsageLogRequest) (*UsageLog, error) {
	// 使用数据库事务保证「使用日志插入」与「扣费」的原子性，避免重复扣费或漏扣风险。
	tx, err := s.entClient.Tx(ctx)
	if err != nil && !errors.Is(err, dbent.ErrTxStarted) {
		return nil, fmt.Errorf("begin transaction: %w", err)
	}

	txCtx := ctx
	if err == nil {
		defer func() { _ = tx.Rollback() }()
		txCtx = dbent.NewTxContext(ctx, tx)
	}

	// 验证用户存在
	_, err = s.userRepo.GetByID(txCtx, req.UserID)
	if err != nil {
		return nil, fmt.Errorf("get user: %w", err)
	}

	// 创建使用日志
	usageLog := &UsageLog{
		UserID:                req.UserID,
		APIKeyID:              req.APIKeyID,
		AccountID:             req.AccountID,
		RequestID:             req.RequestID,
		Model:                 req.Model,
		InputTokens:           req.InputTokens,
		OutputTokens:          req.OutputTokens,
		CacheCreationTokens:   req.CacheCreationTokens,
		CacheReadTokens:       req.CacheReadTokens,
		CacheCreation5mTokens: req.CacheCreation5mTokens,
		CacheCreation1hTokens: req.CacheCreation1hTokens,
		InputCost:             req.InputCost,
		OutputCost:            req.OutputCost,
		CacheCreationCost:     req.CacheCreationCost,
		CacheReadCost:         req.CacheReadCost,
		TotalCost:             req.TotalCost,
		ActualCost:            req.ActualCost,
		RateMultiplier:        req.RateMultiplier,
		Stream:                req.Stream,
		DurationMs:            req.DurationMs,
	}

	inserted, err := s.usageRepo.Create(txCtx, usageLog)
	if err != nil {
		return nil, fmt.Errorf("create usage log: %w", err)
	}

	// 扣除用户余额
	balanceUpdated := false
	if inserted && req.ActualCost > 0 {
		if err := s.userRepo.DeductBalance(txCtx, req.UserID, req.ActualCost); err != nil {
			return nil, fmt.Errorf("deduct user balance: %w", err)
		}
		balanceUpdated = true
	}

	if tx != nil {
		if err := tx.Commit(); err != nil {
			return nil, fmt.Errorf("commit transaction: %w", err)
		}
	}

	s.invalidateUsageCaches(ctx, req.UserID, balanceUpdated)

	return usageLog, nil
}

func (s *UsageService) invalidateUsageCaches(ctx context.Context, userID int64, balanceUpdated bool) {
	if !balanceUpdated || s.authCacheInvalidator == nil {
		return
	}
	s.authCacheInvalidator.InvalidateAuthCacheByUserID(ctx, userID)
}

// InvalidateLeaderboardCaches clears cached leaderboard data after an
// administrator changes whether a user participates in leaderboard results.
func (s *UsageService) InvalidateLeaderboardCaches() {
	if s == nil {
		return
	}
	// Serialize invalidation with refresh publication. In-flight queries may
	// finish, but must not restore rankings that an administrator invalidated.
	s.leaderboardRefreshMu.Lock()
	defer s.leaderboardRefreshMu.Unlock()
	s.leaderboardRefreshes = nil
	s.badgeCacheMu.Lock()
	s.badgeCache = make(map[string]leaderboardBadgeCacheEntry)
	s.badgeCacheMu.Unlock()

	s.leaderboardCacheMu.Lock()
	s.userLeaderboardCache = make(map[string]leaderboardUserCacheEntry)
	s.modelRankingCache = make(map[string]leaderboardModelRankingCacheEntry)
	s.recentTrendCache = make(map[string]leaderboardRecentTrendCacheEntry)
	s.dailyChampionsCache = make(map[string]leaderboardDailyChampionsCacheEntry)
	s.leaderboardCacheMu.Unlock()
}

// GetByID 根据ID获取使用日志
func (s *UsageService) GetByID(ctx context.Context, id int64) (*UsageLog, error) {
	log, err := s.usageRepo.GetByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("get usage log: %w", err)
	}
	return log, nil
}

// ListByUser 获取用户的使用日志列表
func (s *UsageService) ListByUser(ctx context.Context, userID int64, params pagination.PaginationParams) ([]UsageLog, *pagination.PaginationResult, error) {
	logs, pagination, err := s.usageRepo.ListByUser(ctx, userID, params)
	if err != nil {
		return nil, nil, fmt.Errorf("list usage logs: %w", err)
	}
	return logs, pagination, nil
}

// ListByAPIKey 获取API Key的使用日志列表
func (s *UsageService) ListByAPIKey(ctx context.Context, apiKeyID int64, params pagination.PaginationParams) ([]UsageLog, *pagination.PaginationResult, error) {
	logs, pagination, err := s.usageRepo.ListByAPIKey(ctx, apiKeyID, params)
	if err != nil {
		return nil, nil, fmt.Errorf("list usage logs: %w", err)
	}
	return logs, pagination, nil
}

// ListByAccount 获取账号的使用日志列表
func (s *UsageService) ListByAccount(ctx context.Context, accountID int64, params pagination.PaginationParams) ([]UsageLog, *pagination.PaginationResult, error) {
	logs, pagination, err := s.usageRepo.ListByAccount(ctx, accountID, params)
	if err != nil {
		return nil, nil, fmt.Errorf("list usage logs: %w", err)
	}
	return logs, pagination, nil
}

// GetStatsByUser 获取用户的使用统计
func (s *UsageService) GetStatsByUser(ctx context.Context, userID int64, startTime, endTime time.Time) (*UsageStats, error) {
	stats, err := s.usageRepo.GetUserStatsAggregated(ctx, userID, startTime, endTime)
	if err != nil {
		return nil, fmt.Errorf("get user stats: %w", err)
	}

	return &UsageStats{
		TotalRequests:            stats.TotalRequests,
		TotalInputTokens:         stats.TotalInputTokens,
		TotalOutputTokens:        stats.TotalOutputTokens,
		TotalCacheTokens:         stats.TotalCacheTokens,
		TotalCacheCreationTokens: stats.TotalCacheCreationTokens,
		TotalCacheReadTokens:     stats.TotalCacheReadTokens,
		TotalTokens:              stats.TotalTokens,
		TotalCost:                stats.TotalCost,
		TotalActualCost:          stats.TotalActualCost,
		AverageDurationMs:        stats.AverageDurationMs,
	}, nil
}

// GetStatsByAPIKey 获取API Key的使用统计
func (s *UsageService) GetStatsByAPIKey(ctx context.Context, apiKeyID int64, startTime, endTime time.Time) (*UsageStats, error) {
	stats, err := s.usageRepo.GetAPIKeyStatsAggregated(ctx, apiKeyID, startTime, endTime)
	if err != nil {
		return nil, fmt.Errorf("get api key stats: %w", err)
	}

	return &UsageStats{
		TotalRequests:            stats.TotalRequests,
		TotalInputTokens:         stats.TotalInputTokens,
		TotalOutputTokens:        stats.TotalOutputTokens,
		TotalCacheTokens:         stats.TotalCacheTokens,
		TotalCacheCreationTokens: stats.TotalCacheCreationTokens,
		TotalCacheReadTokens:     stats.TotalCacheReadTokens,
		TotalTokens:              stats.TotalTokens,
		TotalCost:                stats.TotalCost,
		TotalActualCost:          stats.TotalActualCost,
		AverageDurationMs:        stats.AverageDurationMs,
	}, nil
}

// GetStatsByAccount 获取账号的使用统计
func (s *UsageService) GetStatsByAccount(ctx context.Context, accountID int64, startTime, endTime time.Time) (*UsageStats, error) {
	stats, err := s.usageRepo.GetAccountStatsAggregated(ctx, accountID, startTime, endTime)
	if err != nil {
		return nil, fmt.Errorf("get account stats: %w", err)
	}

	return &UsageStats{
		TotalRequests:            stats.TotalRequests,
		TotalInputTokens:         stats.TotalInputTokens,
		TotalOutputTokens:        stats.TotalOutputTokens,
		TotalCacheTokens:         stats.TotalCacheTokens,
		TotalCacheCreationTokens: stats.TotalCacheCreationTokens,
		TotalCacheReadTokens:     stats.TotalCacheReadTokens,
		TotalTokens:              stats.TotalTokens,
		TotalCost:                stats.TotalCost,
		TotalActualCost:          stats.TotalActualCost,
		AverageDurationMs:        stats.AverageDurationMs,
	}, nil
}

// GetStatsByModel 获取模型的使用统计
func (s *UsageService) GetStatsByModel(ctx context.Context, modelName string, startTime, endTime time.Time) (*UsageStats, error) {
	stats, err := s.usageRepo.GetModelStatsAggregated(ctx, modelName, startTime, endTime)
	if err != nil {
		return nil, fmt.Errorf("get model stats: %w", err)
	}

	return &UsageStats{
		TotalRequests:            stats.TotalRequests,
		TotalInputTokens:         stats.TotalInputTokens,
		TotalOutputTokens:        stats.TotalOutputTokens,
		TotalCacheTokens:         stats.TotalCacheTokens,
		TotalCacheCreationTokens: stats.TotalCacheCreationTokens,
		TotalCacheReadTokens:     stats.TotalCacheReadTokens,
		TotalTokens:              stats.TotalTokens,
		TotalCost:                stats.TotalCost,
		TotalActualCost:          stats.TotalActualCost,
		AverageDurationMs:        stats.AverageDurationMs,
	}, nil
}

// GetDailyStats 获取每日使用统计（最近N天）
func (s *UsageService) GetDailyStats(ctx context.Context, userID int64, days int) ([]map[string]any, error) {
	endTime := time.Now()
	startTime := endTime.AddDate(0, 0, -days)

	stats, err := s.usageRepo.GetDailyStatsAggregated(ctx, userID, startTime, endTime)
	if err != nil {
		return nil, fmt.Errorf("get daily stats: %w", err)
	}

	return stats, nil
}

// Delete 删除使用日志（管理员功能，谨慎使用）
func (s *UsageService) Delete(ctx context.Context, id int64) error {
	if err := s.usageRepo.Delete(ctx, id); err != nil {
		return fmt.Errorf("delete usage log: %w", err)
	}
	return nil
}

// GetUserDashboardStats returns per-user dashboard summary stats.
func (s *UsageService) GetUserDashboardStats(ctx context.Context, userID int64) (*usagestats.UserDashboardStats, error) {
	stats, err := s.usageRepo.GetUserDashboardStats(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("get user dashboard stats: %w", err)
	}
	return stats, nil
}

// GetAPIKeyDashboardStats returns dashboard summary stats filtered by API Key.
func (s *UsageService) GetAPIKeyDashboardStats(ctx context.Context, apiKeyID int64) (*usagestats.UserDashboardStats, error) {
	stats, err := s.usageRepo.GetAPIKeyDashboardStats(ctx, apiKeyID)
	if err != nil {
		return nil, fmt.Errorf("get api key dashboard stats: %w", err)
	}
	return stats, nil
}

// GetUserLeaderboard returns the user dashboard leaderboard for a time range.
// The full ranking for a window is cached once and shared by all users; the
// per-user view (top N plus the caller's own entry) is derived from it.
func (s *UsageService) GetUserLeaderboard(ctx context.Context, startTime, endTime time.Time, limit int, currentUserID int64) (*usagestats.UserLeaderboardResponse, error) {
	return s.getUserLeaderboard(ctx, startTime, endTime, limit, currentUserID, true)
}

// Reward settlement uses allowStale=false so display fallback cannot decide payouts.
func (s *UsageService) getUserLeaderboard(ctx context.Context, startTime, endTime time.Time, limit int, currentUserID int64, allowStale bool) (*usagestats.UserLeaderboardResponse, error) {
	if limit <= 0 {
		limit = 10
	}
	cacheKey := leaderboardStatsCacheKey(startTime, endTime, 0)
	full, err := cachedLeaderboard(ctx, s, "user:"+cacheKey, allowStale, func(cutoff time.Time) (*usagestats.UserLeaderboardResponse, bool) {
		full := s.getCachedUserLeaderboard(cacheKey, cutoff)
		return full, full != nil
	}, func(queryCtx context.Context) (*usagestats.UserLeaderboardResponse, error) {
		full, err := s.usageRepo.GetUserLeaderboard(queryCtx, startTime, endTime, leaderboardFullRankingLimit, 0)
		if err != nil {
			return nil, err
		}
		if full == nil {
			full = &usagestats.UserLeaderboardResponse{}
		}
		full = cloneUserLeaderboardResponse(full)
		full.GeneratedAt = time.Now().UTC().Format(time.RFC3339)
		return full, nil
	}, func(full *usagestats.UserLeaderboardResponse, now time.Time) {
		s.setCachedUserLeaderboard(cacheKey, full, now)
	})
	if err != nil {
		return nil, fmt.Errorf("get user leaderboard: %w", err)
	}
	return userLeaderboardView(full, limit, currentUserID), nil
}

// userLeaderboardView builds a caller-owned response containing the top
// `limit` rows of a cached full ranking plus the current user's entry.
func userLeaderboardView(full *usagestats.UserLeaderboardResponse, limit int, currentUserID int64) *usagestats.UserLeaderboardResponse {
	base := *full
	base.Ranking = nil
	base.CurrentUserEntry = nil
	view := cloneUserLeaderboardResponse(&base)

	top := limit
	if top > len(full.Ranking) {
		top = len(full.Ranking)
	}
	view.Ranking = make([]usagestats.UserLeaderboardItem, 0, top)
	for _, item := range full.Ranking {
		inTop := item.Rank <= int64(limit)
		isCurrent := currentUserID > 0 && item.UserID == currentUserID
		if !inTop && !isCurrent {
			if currentUserID <= 0 || view.CurrentUserEntry != nil {
				break
			}
			continue
		}
		row := cloneUserLeaderboardItem(item)
		row.IsCurrentUser = isCurrent
		if inTop {
			view.Ranking = append(view.Ranking, row)
		}
		if isCurrent {
			current := cloneUserLeaderboardItem(row)
			view.CurrentUserEntry = &current
		}
	}
	return view
}

// GetLeaderboardModelRanking returns global model usage ranking for the leaderboard period.
func (s *UsageService) GetLeaderboardModelRanking(ctx context.Context, startTime, endTime time.Time, limit int) ([]usagestats.UserLeaderboardModelItem, int64, error) {
	repo, ok := s.usageRepo.(leaderboardModelRankingRepository)
	if !ok {
		return []usagestats.UserLeaderboardModelItem{}, 0, nil
	}
	cacheKey := leaderboardStatsCacheKey(startTime, endTime, limit)
	result, err := cachedLeaderboard(ctx, s, "model:"+cacheKey, true, func(cutoff time.Time) (leaderboardModelRankingCacheEntry, bool) {
		items, total, ok := s.getCachedLeaderboardModelRanking(cacheKey, cutoff)
		return leaderboardModelRankingCacheEntry{items: items, totalModels: total}, ok
	}, func(queryCtx context.Context) (leaderboardModelRankingCacheEntry, error) {
		items, totalModels, err := repo.GetLeaderboardModelRanking(queryCtx, startTime, endTime, limit)
		if err != nil {
			return leaderboardModelRankingCacheEntry{}, err
		}
		if items == nil {
			items = []usagestats.UserLeaderboardModelItem{}
		}
		return leaderboardModelRankingCacheEntry{items: cloneUserLeaderboardModelItems(items), totalModels: totalModels}, nil
	}, func(result leaderboardModelRankingCacheEntry, now time.Time) {
		s.setCachedLeaderboardModelRanking(cacheKey, result.items, result.totalModels, now)
	})
	if err != nil {
		return nil, 0, fmt.Errorf("get leaderboard model ranking: %w", err)
	}
	if result.items == nil {
		result.items = []usagestats.UserLeaderboardModelItem{}
	}
	return cloneUserLeaderboardModelItems(result.items), result.totalModels, nil
}

// GetLeaderboardRecentTokenTrend returns global daily token totals for the leaderboard summary.
func (s *UsageService) GetLeaderboardRecentTokenTrend(ctx context.Context, startTime, endTime time.Time) ([]usagestats.UserLeaderboardTokenTrendPoint, error) {
	cacheKey := leaderboardStatsCacheKey(startTime, endTime, 0)
	points, err := cachedLeaderboard(ctx, s, "trend:"+cacheKey, true, func(cutoff time.Time) ([]usagestats.UserLeaderboardTokenTrendPoint, bool) {
		return s.getCachedLeaderboardRecentTrend(cacheKey, cutoff)
	}, func(queryCtx context.Context) ([]usagestats.UserLeaderboardTokenTrendPoint, error) {
		var points []usagestats.UserLeaderboardTokenTrendPoint
		if repo, ok := s.usageRepo.(leaderboardRecentTrendRepository); ok {
			trendPoints, trendErr := repo.GetLeaderboardRecentTokenTrend(queryCtx, startTime, endTime)
			if trendErr != nil {
				return nil, trendErr
			}
			points = trendPoints
		} else {
			trend, trendErr := s.usageRepo.GetUsageTrendWithFilters(queryCtx, startTime, endTime, "day", 0, 0, 0, 0, "", nil, nil, nil)
			if trendErr != nil {
				return nil, trendErr
			}
			points = make([]usagestats.UserLeaderboardTokenTrendPoint, 0, len(trend))
			for _, item := range trend {
				points = append(points, usagestats.UserLeaderboardTokenTrendPoint{
					Date:        item.Date,
					TotalTokens: item.TotalTokens,
				})
			}
		}
		return cloneLeaderboardRecentTrend(points), nil
	}, func(points []usagestats.UserLeaderboardTokenTrendPoint, now time.Time) {
		s.setCachedLeaderboardRecentTrend(cacheKey, points, now)
	})
	if err != nil {
		return nil, fmt.Errorf("get leaderboard recent token trend: %w", err)
	}
	return cloneLeaderboardRecentTrend(points), nil
}

// GetLeaderboardDailyChampions returns daily top token users for the leaderboard calendar.
func (s *UsageService) GetLeaderboardDailyChampions(ctx context.Context, startTime, endTime time.Time) ([]usagestats.UserLeaderboardDailyChampion, error) {
	repo, ok := s.usageRepo.(leaderboardDailyChampionsRepository)
	if !ok {
		return []usagestats.UserLeaderboardDailyChampion{}, nil
	}
	cacheKey := leaderboardStatsCacheKey(startTime, endTime, 0)
	champions, err := cachedLeaderboard(ctx, s, "daily-champions:"+cacheKey, true, func(cutoff time.Time) ([]usagestats.UserLeaderboardDailyChampion, bool) {
		return s.getCachedLeaderboardDailyChampions(cacheKey, cutoff)
	}, func(queryCtx context.Context) ([]usagestats.UserLeaderboardDailyChampion, error) {
		champions, err := repo.GetLeaderboardDailyChampions(queryCtx, startTime, endTime)
		if err != nil {
			return nil, err
		}
		if champions == nil {
			champions = []usagestats.UserLeaderboardDailyChampion{}
		}
		return cloneLeaderboardDailyChampions(champions), nil
	}, func(champions []usagestats.UserLeaderboardDailyChampion, now time.Time) {
		s.setCachedLeaderboardDailyChampions(cacheKey, champions, now)
	})
	if err != nil {
		return nil, fmt.Errorf("get leaderboard daily champions: %w", err)
	}
	return cloneLeaderboardDailyChampions(champions), nil
}

// GetUserLeaderboardBadgeLeaders returns special badge leader user IDs for the requested windows.
func (s *UsageService) GetUserLeaderboardBadgeLeaders(ctx context.Context, weekStart, weekEnd, monthStart, monthEnd, costStart, costEnd time.Time, userTZ string) (*usagestats.UserLeaderboardBadgeLeaders, error) {
	repo, ok := s.usageRepo.(userLeaderboardBadgeLeaderRepository)
	if !ok {
		return &usagestats.UserLeaderboardBadgeLeaders{}, nil
	}
	cacheKey := leaderboardBadgeCacheKey(weekStart, weekEnd, monthStart, monthEnd, costStart, costEnd, userTZ)
	leaders, err := cachedLeaderboard(ctx, s, "badge:"+cacheKey, true, func(cutoff time.Time) (*usagestats.UserLeaderboardBadgeLeaders, bool) {
		leaders := s.getCachedLeaderboardBadgeLeaders(cacheKey, cutoff)
		return leaders, leaders != nil
	}, func(queryCtx context.Context) (*usagestats.UserLeaderboardBadgeLeaders, error) {
		leaders, err := repo.GetUserLeaderboardBadgeLeaders(queryCtx, weekStart, weekEnd, monthStart, monthEnd, costStart, costEnd, userTZ)
		if leaders == nil && err == nil {
			leaders = &usagestats.UserLeaderboardBadgeLeaders{}
		}
		return leaders, err
	}, func(leaders *usagestats.UserLeaderboardBadgeLeaders, now time.Time) {
		expiresAt := leaderboardBadgeCacheExpiry(userTZ, now)
		if !leaderboardBadgeLeadersHasAny(leaders) {
			expiresAt = now.Add(leaderboardEmptyBadgeCacheTTL)
		}
		s.setCachedLeaderboardBadgeLeaders(cacheKey, leaders, expiresAt, now)
	})
	if err != nil {
		return nil, fmt.Errorf("get user leaderboard badge leaders: %w", err)
	}
	return cloneLeaderboardBadgeLeaders(leaders), nil
}

func (s *UsageService) getCachedLeaderboardBadgeLeaders(key string, now time.Time) *usagestats.UserLeaderboardBadgeLeaders {
	s.badgeCacheMu.Lock()
	defer s.badgeCacheMu.Unlock()
	entry, ok := s.badgeCache[key]
	if !ok || entry.leaders == nil || !now.Before(entry.expiresAt) {
		return nil
	}
	return cloneLeaderboardBadgeLeaders(entry.leaders)
}

func (s *UsageService) setCachedLeaderboardBadgeLeaders(key string, leaders *usagestats.UserLeaderboardBadgeLeaders, expiresAt, now time.Time) {
	s.badgeCacheMu.Lock()
	defer s.badgeCacheMu.Unlock()
	if s.badgeCache == nil {
		s.badgeCache = make(map[string]leaderboardBadgeCacheEntry)
	}
	for existingKey, entry := range s.badgeCache {
		if !now.Before(entry.expiresAt.Add(leaderboardStaleRetention)) {
			delete(s.badgeCache, existingKey)
		}
	}
	s.badgeCache[key] = leaderboardBadgeCacheEntry{
		expiresAt: expiresAt,
		leaders:   cloneLeaderboardBadgeLeaders(leaders),
	}
}

// getCachedUserLeaderboard returns the shared full ranking. Callers must treat
// it as read-only and derive their own copy via userLeaderboardView.
func (s *UsageService) getCachedUserLeaderboard(key string, now time.Time) *usagestats.UserLeaderboardResponse {
	if s == nil || key == "" {
		return nil
	}
	s.leaderboardCacheMu.Lock()
	defer s.leaderboardCacheMu.Unlock()
	entry, ok := s.userLeaderboardCache[key]
	if !ok || entry.leaderboard == nil || !now.Before(entry.expiresAt) {
		return nil
	}
	return entry.leaderboard
}

func (s *UsageService) setCachedUserLeaderboard(key string, leaderboard *usagestats.UserLeaderboardResponse, now time.Time) {
	if s == nil || key == "" || leaderboard == nil {
		return
	}
	s.leaderboardCacheMu.Lock()
	defer s.leaderboardCacheMu.Unlock()
	if s.userLeaderboardCache == nil {
		s.userLeaderboardCache = make(map[string]leaderboardUserCacheEntry)
	}
	for existingKey, entry := range s.userLeaderboardCache {
		if !now.Before(entry.expiresAt.Add(leaderboardStaleRetention)) {
			delete(s.userLeaderboardCache, existingKey)
		}
	}
	s.userLeaderboardCache[key] = leaderboardUserCacheEntry{
		expiresAt:   now.Add(leaderboardStatsCacheTTL),
		leaderboard: leaderboard,
	}
}

func (s *UsageService) getCachedLeaderboardModelRanking(key string, now time.Time) ([]usagestats.UserLeaderboardModelItem, int64, bool) {
	if s == nil || key == "" {
		return nil, 0, false
	}
	s.leaderboardCacheMu.Lock()
	defer s.leaderboardCacheMu.Unlock()
	entry, ok := s.modelRankingCache[key]
	if !ok || !now.Before(entry.expiresAt) {
		return nil, 0, false
	}
	return cloneUserLeaderboardModelItems(entry.items), entry.totalModels, true
}

func (s *UsageService) setCachedLeaderboardModelRanking(key string, items []usagestats.UserLeaderboardModelItem, totalModels int64, now time.Time) {
	if s == nil || key == "" {
		return
	}
	s.leaderboardCacheMu.Lock()
	defer s.leaderboardCacheMu.Unlock()
	if s.modelRankingCache == nil {
		s.modelRankingCache = make(map[string]leaderboardModelRankingCacheEntry)
	}
	for existingKey, entry := range s.modelRankingCache {
		if !now.Before(entry.expiresAt.Add(leaderboardStaleRetention)) {
			delete(s.modelRankingCache, existingKey)
		}
	}
	s.modelRankingCache[key] = leaderboardModelRankingCacheEntry{
		expiresAt:   now.Add(leaderboardStatsCacheTTL),
		items:       cloneUserLeaderboardModelItems(items),
		totalModels: totalModels,
	}
}

func (s *UsageService) getCachedLeaderboardRecentTrend(key string, now time.Time) ([]usagestats.UserLeaderboardTokenTrendPoint, bool) {
	if s == nil || key == "" {
		return nil, false
	}
	s.leaderboardCacheMu.Lock()
	defer s.leaderboardCacheMu.Unlock()
	entry, ok := s.recentTrendCache[key]
	if !ok || !now.Before(entry.expiresAt) {
		return nil, false
	}
	return cloneLeaderboardRecentTrend(entry.points), true
}

func (s *UsageService) setCachedLeaderboardRecentTrend(key string, points []usagestats.UserLeaderboardTokenTrendPoint, now time.Time) {
	if s == nil || key == "" {
		return
	}
	s.leaderboardCacheMu.Lock()
	defer s.leaderboardCacheMu.Unlock()
	if s.recentTrendCache == nil {
		s.recentTrendCache = make(map[string]leaderboardRecentTrendCacheEntry)
	}
	for existingKey, entry := range s.recentTrendCache {
		if !now.Before(entry.expiresAt.Add(leaderboardStaleRetention)) {
			delete(s.recentTrendCache, existingKey)
		}
	}
	s.recentTrendCache[key] = leaderboardRecentTrendCacheEntry{
		expiresAt: now.Add(leaderboardStatsCacheTTL),
		points:    cloneLeaderboardRecentTrend(points),
	}
}

func (s *UsageService) getCachedLeaderboardDailyChampions(key string, now time.Time) ([]usagestats.UserLeaderboardDailyChampion, bool) {
	if s == nil || key == "" {
		return nil, false
	}
	s.leaderboardCacheMu.Lock()
	defer s.leaderboardCacheMu.Unlock()
	entry, ok := s.dailyChampionsCache[key]
	if !ok || !now.Before(entry.expiresAt) {
		return nil, false
	}
	return cloneLeaderboardDailyChampions(entry.champions), true
}

func (s *UsageService) setCachedLeaderboardDailyChampions(key string, champions []usagestats.UserLeaderboardDailyChampion, now time.Time) {
	if s == nil || key == "" {
		return
	}
	s.leaderboardCacheMu.Lock()
	defer s.leaderboardCacheMu.Unlock()
	if s.dailyChampionsCache == nil {
		s.dailyChampionsCache = make(map[string]leaderboardDailyChampionsCacheEntry)
	}
	for existingKey, entry := range s.dailyChampionsCache {
		if !now.Before(entry.expiresAt.Add(leaderboardStaleRetention)) {
			delete(s.dailyChampionsCache, existingKey)
		}
	}
	s.dailyChampionsCache[key] = leaderboardDailyChampionsCacheEntry{
		expiresAt: now.Add(leaderboardStatsCacheTTL),
		champions: cloneLeaderboardDailyChampions(champions),
	}
}

func leaderboardStatsCacheKey(startTime, endTime time.Time, limit int) string {
	return strings.Join([]string{
		leaderboardStatsTimeKey(startTime),
		leaderboardStatsTimeKey(endTime),
		fmt.Sprintf("limit:%d", limit),
	}, "|")
}

func leaderboardStatsTimeKey(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.UTC().Format(time.RFC3339Nano)
}

func leaderboardBadgeCacheKey(weekStart, weekEnd, monthStart, monthEnd, costStart, costEnd time.Time, userTZ string) string {
	return strings.Join([]string{
		normalizeLeaderboardBadgeCacheTimezone(userTZ),
		leaderboardBadgeTimeKey(weekStart),
		leaderboardBadgeTimeKey(weekEnd),
		leaderboardBadgeTimeKey(monthStart),
		leaderboardBadgeTimeKey(monthEnd),
		leaderboardBadgeTimeKey(costStart),
		leaderboardBadgeTimeKey(costEnd),
	}, "|")
}

func leaderboardBadgeTimeKey(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.UTC().Format(time.RFC3339Nano)
}

func leaderboardBadgeCacheExpiry(_ string, now time.Time) time.Time {
	return now.Add(leaderboardStatsCacheTTL)
}

func normalizeLeaderboardBadgeCacheTimezone(userTZ string) string {
	value := strings.TrimSpace(userTZ)
	if value == "" {
		return apptimezone.Name()
	}
	if _, err := time.LoadLocation(value); err != nil {
		return apptimezone.Name()
	}
	return value
}

func cloneLeaderboardBadgeLeaders(leaders *usagestats.UserLeaderboardBadgeLeaders) *usagestats.UserLeaderboardBadgeLeaders {
	if leaders == nil {
		return &usagestats.UserLeaderboardBadgeLeaders{}
	}
	clone := *leaders
	return &clone
}

func cloneUserLeaderboardResponse(payload *usagestats.UserLeaderboardResponse) *usagestats.UserLeaderboardResponse {
	if payload == nil {
		return nil
	}
	clone := *payload
	clone.Ranking = cloneUserLeaderboardItems(payload.Ranking)
	if payload.CurrentUserEntry != nil {
		current := cloneUserLeaderboardItem(*payload.CurrentUserEntry)
		clone.CurrentUserEntry = &current
	}
	clone.ModelRanking = cloneUserLeaderboardModelItems(payload.ModelRanking)
	clone.RecentTokenTrend = cloneLeaderboardRecentTrend(payload.RecentTokenTrend)
	clone.DailyChampions = cloneLeaderboardDailyChampions(payload.DailyChampions)
	clone.DailyRewards = cloneLeaderboardDailyRewards(payload.DailyRewards)
	return &clone
}

func cloneUserLeaderboardItems(items []usagestats.UserLeaderboardItem) []usagestats.UserLeaderboardItem {
	if items == nil {
		return nil
	}
	clones := make([]usagestats.UserLeaderboardItem, len(items))
	for i, item := range items {
		clones[i] = cloneUserLeaderboardItem(item)
	}
	return clones
}

func cloneUserLeaderboardItem(item usagestats.UserLeaderboardItem) usagestats.UserLeaderboardItem {
	if item.AvatarURL != nil {
		avatarURL := *item.AvatarURL
		item.AvatarURL = &avatarURL
	}
	if item.RankChange != nil {
		rankChange := *item.RankChange
		item.RankChange = &rankChange
	}
	item.Badges = cloneStrings(item.Badges)
	return item
}

func cloneUserLeaderboardModelItems(items []usagestats.UserLeaderboardModelItem) []usagestats.UserLeaderboardModelItem {
	if items == nil {
		return nil
	}
	clones := make([]usagestats.UserLeaderboardModelItem, len(items))
	for i, item := range items {
		if item.GrowthPercent != nil {
			growthPercent := *item.GrowthPercent
			item.GrowthPercent = &growthPercent
		}
		if item.RankChange != nil {
			rankChange := *item.RankChange
			item.RankChange = &rankChange
		}
		clones[i] = item
	}
	return clones
}

func cloneLeaderboardRecentTrend(points []usagestats.UserLeaderboardTokenTrendPoint) []usagestats.UserLeaderboardTokenTrendPoint {
	if points == nil {
		return nil
	}
	clones := make([]usagestats.UserLeaderboardTokenTrendPoint, len(points))
	copy(clones, points)
	return clones
}

func cloneLeaderboardDailyChampions(champions []usagestats.UserLeaderboardDailyChampion) []usagestats.UserLeaderboardDailyChampion {
	if champions == nil {
		return nil
	}
	clones := make([]usagestats.UserLeaderboardDailyChampion, len(champions))
	for i, champion := range champions {
		if champion.AvatarURL != nil {
			avatarURL := *champion.AvatarURL
			champion.AvatarURL = &avatarURL
		}
		clones[i] = champion
	}
	return clones
}

func cloneLeaderboardDailyRewards(rewards *usagestats.LeaderboardDailyRewards) *usagestats.LeaderboardDailyRewards {
	if rewards == nil {
		return nil
	}
	clone := *rewards
	if rewards.Rewards != nil {
		clone.Rewards = make([]usagestats.LeaderboardDailyRewardTier, len(rewards.Rewards))
		copy(clone.Rewards, rewards.Rewards)
	}
	if rewards.TopUsers != nil {
		clone.TopUsers = make([]usagestats.LeaderboardDailyRewardTopUser, len(rewards.TopUsers))
		copy(clone.TopUsers, rewards.TopUsers)
		for i := range clone.TopUsers {
			if clone.TopUsers[i].AvatarURL != nil {
				avatarURL := *clone.TopUsers[i].AvatarURL
				clone.TopUsers[i].AvatarURL = &avatarURL
			}
		}
	}
	return &clone
}

func cloneStrings(values []string) []string {
	if values == nil {
		return nil
	}
	clones := make([]string, len(values))
	copy(clones, values)
	return clones
}

func leaderboardBadgeLeadersHasAny(leaders *usagestats.UserLeaderboardBadgeLeaders) bool {
	if leaders == nil {
		return false
	}
	return leaders.WeeklyTokenKingUserID > 0 ||
		leaders.MonthlyTokenKingUserID > 0 ||
		leaders.TotalTokenKingUserID > 0 ||
		leaders.NightOwlUserID > 0 ||
		leaders.BurstTokenKingUserID > 0 ||
		leaders.CheckinKingUserID > 0 ||
		leaders.CostSaverUserID > 0 ||
		leaders.CostBurnerUserID > 0
}

// GetUserUsageTrendByUserID returns per-user usage trend.
func (s *UsageService) GetUserUsageTrendByUserID(ctx context.Context, userID int64, startTime, endTime time.Time, granularity string) ([]usagestats.TrendDataPoint, error) {
	trend, err := s.usageRepo.GetUserUsageTrendByUserID(ctx, userID, startTime, endTime, granularity)
	if err != nil {
		return nil, fmt.Errorf("get user usage trend: %w", err)
	}
	return trend, nil
}

// GetUsageTrendWithFilters returns trend data using the shared usage filter shape.
func (s *UsageService) GetUsageTrendWithFilters(ctx context.Context, startTime, endTime time.Time, granularity string, filters usagestats.UsageLogFilters) ([]usagestats.TrendDataPoint, error) {
	type usageTrendWithFiltersRepo interface {
		GetUsageTrendWithUsageFilters(context.Context, time.Time, time.Time, string, usagestats.UsageLogFilters) ([]usagestats.TrendDataPoint, error)
	}
	if repo, ok := s.usageRepo.(usageTrendWithFiltersRepo); ok {
		trend, err := repo.GetUsageTrendWithUsageFilters(ctx, startTime, endTime, granularity, filters)
		if err != nil {
			return nil, fmt.Errorf("get usage trend with filters: %w", err)
		}
		return trend, nil
	}
	trend, err := s.usageRepo.GetUsageTrendWithFilters(ctx, startTime, endTime, granularity, filters.UserID, filters.APIKeyID, filters.AccountID, filters.GroupID, filters.Model, filters.RequestType, filters.Stream, filters.BillingType)
	if err != nil {
		return nil, fmt.Errorf("get usage trend with filters: %w", err)
	}
	return trend, nil
}

// GetUserModelStats returns per-user model usage stats.
func (s *UsageService) GetUserModelStats(ctx context.Context, userID int64, startTime, endTime time.Time) ([]usagestats.ModelStat, error) {
	stats, err := s.usageRepo.GetUserModelStats(ctx, userID, startTime, endTime)
	if err != nil {
		return nil, fmt.Errorf("get user model stats: %w", err)
	}
	return stats, nil
}

// GetModelStatsWithFiltersBySource returns model stats using the shared usage filter shape.
func (s *UsageService) GetModelStatsWithFiltersBySource(ctx context.Context, startTime, endTime time.Time, filters usagestats.UsageLogFilters, modelSource string) ([]usagestats.ModelStat, error) {
	normalizedSource := usagestats.NormalizeModelSource(modelSource)
	type modelStatsWithUsageFiltersRepo interface {
		GetModelStatsWithUsageFiltersBySource(context.Context, time.Time, time.Time, usagestats.UsageLogFilters, string) ([]usagestats.ModelStat, error)
	}
	if repo, ok := s.usageRepo.(modelStatsWithUsageFiltersRepo); ok {
		stats, err := repo.GetModelStatsWithUsageFiltersBySource(ctx, startTime, endTime, filters, normalizedSource)
		if err != nil {
			return nil, fmt.Errorf("get model stats with filters by source: %w", err)
		}
		return stats, nil
	}
	type modelStatsBySourceRepo interface {
		GetModelStatsWithFiltersBySource(context.Context, time.Time, time.Time, int64, int64, int64, int64, *int16, *bool, *int8, string) ([]usagestats.ModelStat, error)
	}
	if repo, ok := s.usageRepo.(modelStatsBySourceRepo); ok {
		stats, err := repo.GetModelStatsWithFiltersBySource(ctx, startTime, endTime, filters.UserID, filters.APIKeyID, filters.AccountID, filters.GroupID, filters.RequestType, filters.Stream, filters.BillingType, normalizedSource)
		if err != nil {
			return nil, fmt.Errorf("get model stats with filters by source: %w", err)
		}
		return stats, nil
	}
	stats, err := s.usageRepo.GetModelStatsWithFilters(ctx, startTime, endTime, filters.UserID, filters.APIKeyID, filters.AccountID, filters.GroupID, filters.RequestType, filters.Stream, filters.BillingType)
	if err != nil {
		return nil, fmt.Errorf("get model stats with filters: %w", err)
	}
	return stats, nil
}

// GetGroupStatsWithFilters returns group stats using the shared usage filter shape.
func (s *UsageService) GetGroupStatsWithFilters(ctx context.Context, startTime, endTime time.Time, filters usagestats.UsageLogFilters) ([]usagestats.GroupStat, error) {
	type groupStatsWithUsageFiltersRepo interface {
		GetGroupStatsWithUsageFilters(context.Context, time.Time, time.Time, usagestats.UsageLogFilters) ([]usagestats.GroupStat, error)
	}
	if repo, ok := s.usageRepo.(groupStatsWithUsageFiltersRepo); ok {
		stats, err := repo.GetGroupStatsWithUsageFilters(ctx, startTime, endTime, filters)
		if err != nil {
			return nil, fmt.Errorf("get group stats with filters: %w", err)
		}
		return stats, nil
	}
	stats, err := s.usageRepo.GetGroupStatsWithFilters(ctx, startTime, endTime, filters.UserID, filters.APIKeyID, filters.AccountID, filters.GroupID, filters.RequestType, filters.Stream, filters.BillingType)
	if err != nil {
		return nil, fmt.Errorf("get group stats with filters: %w", err)
	}
	return stats, nil
}

// GetAPIKeyModelStats returns per-model usage stats for a specific API Key.
func (s *UsageService) GetAPIKeyModelStats(ctx context.Context, apiKeyID int64, startTime, endTime time.Time) ([]usagestats.ModelStat, error) {
	stats, err := s.usageRepo.GetModelStatsWithFilters(ctx, startTime, endTime, 0, apiKeyID, 0, 0, nil, nil, nil)
	if err != nil {
		return nil, fmt.Errorf("get api key model stats: %w", err)
	}
	return stats, nil
}

// GetUserAnnualReport aggregates the current user's daily usage rollups for 2026.
func (s *UsageService) GetUserAnnualReport(ctx context.Context, userID int64, year int, siteTZ string, generatedAt time.Time) (*UserAnnualReport, error) {
	loc, err := time.LoadLocation(siteTZ)
	if err != nil {
		return nil, fmt.Errorf("load annual usage rollup timezone: %w", err)
	}
	now := generatedAt.In(loc)
	yearStart := time.Date(year, time.January, 1, 0, 0, 0, 0, loc)
	yearEnd := yearStart.AddDate(1, 0, 0)
	monthly := make([]UserAnnualReportMonth, 12)
	for i := range monthly {
		monthly[i].Month = fmt.Sprintf("%04d-%02d", year, i+1)
	}
	report := &UserAnnualReport{
		Year: year, Timezone: siteTZ, GeneratedAt: generatedAt.UTC().Format(time.RFC3339),
		Monthly: monthly, PeakDays: []UserAnnualReportPeakDay{}, TopModels: []UserAnnualReportModelStat{},
		DailyUsage: []UserAnnualReportDailyUsage{},
		Coverage:   UserAnnualReportCoverage{Status: "partial"},
	}
	if s.userRepo != nil {
		if user, err := s.userRepo.GetByID(ctx, userID); err == nil && user != nil {
			report.MaskedUsername = annualReportMaskedUsername(user.Username)
			cutoff := now
			if !now.Before(yearEnd) {
				cutoff = yearEnd.Add(-time.Nanosecond)
			}
			report.DaysSinceRegistration = annualReportRegistrationDays(user.CreatedAt, cutoff, loc)
		}
	}
	if now.Before(yearStart) {
		return report, nil
	}
	repo, ok := s.usageRepo.(userAnnualUsageRepository)
	if !ok {
		return nil, fmt.Errorf("annual usage rollup repository is not available")
	}
	// The current site's calendar day is available to the rollup query, but
	// request details must also be no later than this exact generation time.
	rollupEnd := yearEnd
	if now.Before(yearEnd) {
		rollupEnd = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc).AddDate(0, 0, 1)
	}
	rows, earliest, err := repo.GetUserAnnualUsageDailyStats(ctx, userID, yearStart, rollupEnd)
	if err != nil {
		return nil, fmt.Errorf("get user annual usage: %w", err)
	}
	if details, ok := s.usageRepo.(userAnnualUsageHighlightsRepository); ok {
		detailCtx, cancel := context.WithTimeout(ctx, annualReportHighlightsTimeout)
		topModels, lastCall, err := details.GetUserAnnualUsageHighlights(detailCtx, userID, yearStart, yearEnd, now)
		cancel()
		if err == nil {
			if len(topModels) > 0 {
				report.TopModels = topModels
				favorite := topModels[0].Model
				report.FavoriteModel = &favorite
			}
			if !lastCall.Before(yearStart) && lastCall.Before(yearEnd) && !lastCall.After(now) {
				formatted := lastCall.In(loc).Format(time.RFC3339)
				report.LastCallAt = &formatted
			}
		}
	}
	byDate := make([]UserAnnualReportPeakDay, 0, len(rows))
	for _, row := range rows {
		// The rollup date is already a site-local civil date, not an instant to convert.
		date := row.Date.Format(time.DateOnly)
		report.DailyUsage = append(report.DailyUsage, UserAnnualReportDailyUsage{Date: date, Requests: row.Requests, Tokens: row.Tokens})
		m := &report.Monthly[row.Date.Month()-1]
		m.Available = true
		m.Requests += row.Requests
		m.Tokens += row.Tokens
		m.ActualCost += row.ActualCost
		report.Summary.Requests += row.Requests
		report.Summary.Tokens += row.Tokens
		report.Summary.InputTokens += row.InputTokens
		report.Summary.OutputTokens += row.OutputTokens
		report.Summary.CacheCreationTokens += row.CacheCreationTokens
		report.Summary.CacheReadTokens += row.CacheReadTokens
		report.Summary.ActualCost += row.ActualCost
		report.Summary.NightRequests += row.NightRequests
		if row.Requests > 0 || row.Tokens > 0 {
			report.Summary.ActiveDays++
		}
		if row.Requests > 0 || row.Tokens > 0 {
			byDate = append(byDate, UserAnnualReportPeakDay{Date: date, Requests: row.Requests, Tokens: row.Tokens, ActualCost: row.ActualCost})
		}
	}
	sort.Slice(byDate, func(i, j int) bool {
		if byDate[i].Tokens != byDate[j].Tokens {
			return byDate[i].Tokens > byDate[j].Tokens
		}
		if byDate[i].Requests != byDate[j].Requests {
			return byDate[i].Requests > byDate[j].Requests
		}
		return byDate[i].Date < byDate[j].Date
	})
	if len(byDate) > 3 {
		byDate = byDate[:3]
	}
	report.PeakDays = byDate
	coverageStart := ""
	coverageEndExclusive := ""
	if !earliest.IsZero() && len(rows) > 0 {
		latest := rows[0].Date
		for _, row := range rows[1:] {
			if row.Date.Before(earliest) {
				earliest = row.Date
			}
			if row.Date.After(latest) {
				latest = row.Date
			}
		}
		coverageStart = earliest.Format("2006-01-02")
		coverageEndExclusive = latest.AddDate(0, 0, 1).Format("2006-01-02")
	}
	// Daily rows do not prove uninterrupted history; no coverage watermark exists yet.
	report.Coverage.StartDate = coverageStart
	report.Coverage.EndDateExclusive = coverageEndExclusive
	return report, nil
}

func annualReportMaskedUsername(username string) *string {
	name := strings.TrimSpace(norm.NFKC.String(username))
	if strings.ContainsAny(name, "@:/\\*") {
		return nil // Email, URL, or contact link rather than a public nickname.
	}
	chars := []rune(name)
	if len(chars) < 2 {
		return nil // A one-character mask must not reveal the whole nickname.
	}
	digits := 0
	for _, char := range chars {
		if unicode.IsControl(char) || unicode.Is(unicode.Cf, char) {
			return nil
		}
		if unicode.IsDigit(char) {
			digits++
		}
	}
	if digits >= 5 {
		return nil // Suspected phone/ID, including numbers with separators.
	}
	masked := string(chars[0]) + "***"
	return &masked
}

func annualReportRegistrationDays(createdAt, cutoff time.Time, loc *time.Location) *int {
	if createdAt.IsZero() || createdAt.After(cutoff) {
		return nil
	}
	// Compare civil dates in UTC so 23/25-hour DST days still count once.
	calendarDay := func(at time.Time) int64 {
		year, month, day := at.In(loc).Date()
		return time.Date(year, month, day, 0, 0, 0, 0, time.UTC).Unix() / 86400
	}
	days := int(calendarDay(cutoff)-calendarDay(createdAt)) + 1
	return &days
}

// GetAPIKeyDailyUsage returns daily usage stats for a user's API key.
func (s *UsageService) GetAPIKeyDailyUsage(ctx context.Context, userID, apiKeyID int64, startTime, endTime time.Time) ([]usagestats.APIKeyDailyUsagePoint, error) {
	trend, err := s.usageRepo.GetUsageTrendWithFilters(ctx, startTime, endTime, "day", userID, apiKeyID, 0, 0, "", nil, nil, nil)
	if err != nil {
		return nil, fmt.Errorf("get api key daily usage: %w", err)
	}

	points := make([]usagestats.APIKeyDailyUsagePoint, 0, len(trend))
	for _, row := range trend {
		points = append(points, usagestats.APIKeyDailyUsagePoint{
			Date:             row.Date,
			Requests:         row.Requests,
			InputTokens:      row.InputTokens,
			OutputTokens:     row.OutputTokens,
			CacheReadTokens:  row.CacheReadTokens,
			CacheWriteTokens: row.CacheCreationTokens,
			TotalTokens:      row.TotalTokens,
			Cost:             row.Cost,
			ActualCost:       row.ActualCost,
		})
	}
	return points, nil
}

// GetBatchAPIKeyUsageStats returns today/total actual_cost for given api keys.
func (s *UsageService) GetBatchAPIKeyUsageStats(ctx context.Context, apiKeyIDs []int64, startTime, endTime time.Time) (map[int64]*usagestats.BatchAPIKeyUsageStats, error) {
	stats, err := s.usageRepo.GetBatchAPIKeyUsageStats(ctx, apiKeyIDs, startTime, endTime)
	if err != nil {
		return nil, fmt.Errorf("get batch api key usage stats: %w", err)
	}
	return stats, nil
}

// ListWithFilters lists usage logs with admin filters.
func (s *UsageService) ListWithFilters(ctx context.Context, params pagination.PaginationParams, filters usagestats.UsageLogFilters) ([]UsageLog, *pagination.PaginationResult, error) {
	logs, result, err := s.usageRepo.ListWithFilters(ctx, params, filters)
	if err != nil {
		return nil, nil, fmt.Errorf("list usage logs with filters: %w", err)
	}
	return logs, result, nil
}

// GetGlobalStats returns global usage stats for a time range.
func (s *UsageService) GetGlobalStats(ctx context.Context, startTime, endTime time.Time) (*usagestats.UsageStats, error) {
	stats, err := s.usageRepo.GetGlobalStats(ctx, startTime, endTime)
	if err != nil {
		return nil, fmt.Errorf("get global usage stats: %w", err)
	}
	return stats, nil
}

// GetStatsWithFilters returns usage stats with optional filters.
func (s *UsageService) GetStatsWithFilters(ctx context.Context, filters usagestats.UsageLogFilters) (*usagestats.UsageStats, error) {
	stats, err := s.usageRepo.GetStatsWithFilters(ctx, filters)
	if err != nil {
		return nil, fmt.Errorf("get usage stats with filters: %w", err)
	}
	return stats, nil
}
