package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	dbaccount "github.com/Wei-Shaw/sub2api/ent/account"
	dbapikey "github.com/Wei-Shaw/sub2api/ent/apikey"
	dbgroup "github.com/Wei-Shaw/sub2api/ent/group"
	dbuser "github.com/Wei-Shaw/sub2api/ent/user"
	dbusersub "github.com/Wei-Shaw/sub2api/ent/usersubscription"
	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
	gocache "github.com/patrickmn/go-cache"
)

const usageLogSelectColumns = "id, user_id, api_key_id, account_id, request_id, model, requested_model, upstream_model, upstream_response_model, upstream_model_mismatch, group_id, subscription_id, input_tokens, output_tokens, cache_creation_tokens, cache_read_tokens, cache_creation_5m_tokens, cache_creation_1h_tokens, image_output_tokens, image_output_cost, image_input_tokens, image_input_cost, input_cost, output_cost, cache_creation_cost, cache_read_cost, total_cost, actual_cost, rate_multiplier, long_context_billing_applied, account_rate_multiplier, billing_type, request_type, stream, openai_ws_mode, duration_ms, first_token_ms, user_agent, ip_address, session_id, native_compaction_v2, image_count, image_size, image_input_size, image_output_size, image_size_source, image_size_breakdown, service_tier, reasoning_effort, inbound_endpoint, upstream_endpoint, cache_ttl_overridden, channel_id, model_mapping_chain, billing_tier, billing_mode, account_stats_cost, media_type, created_at, " + usageLogDisplayBillingStatus + ", billing_error"

// The original receipt may already be applied while its final price is pending.
// Keep the wallet/outbox state and charged-cost aggregates untouched; expose only
// the effective status on the usage read path, never private upstream evidence.
const usageLogDisplayBillingStatus = `CASE WHEN billing_status='applied' AND EXISTS (SELECT 1 FROM apimart_actual_settlements a WHERE (a.usage_log_id=usage_logs.id OR (a.kind='video' AND a.local_request_id=usage_logs.request_id)) AND a.user_id=usage_logs.user_id AND a.api_key_id=usage_logs.api_key_id AND a.account_id=usage_logs.account_id AND a.status='pending') THEN 'pending' ELSE billing_status END AS billing_status`

// usageLogInsertArgTypes must stay in the same order as:
//  1. prepareUsageLogInsert().args
//  2. every INSERT/CTE VALUES column list in this file
//  3. execUsageLogInsertNoResult placeholder positions
//  4. scanUsageLog selected column order (via usageLogSelectColumns)
//
// When adding a usage_logs column, update all of those call sites together.
var usageLogInsertArgTypes = [...]string{
	"bigint",      // user_id
	"bigint",      // api_key_id
	"bigint",      // account_id
	"text",        // request_id
	"text",        // model
	"text",        // requested_model
	"text",        // upstream_model
	"text",        // upstream_response_model
	"boolean",     // upstream_model_mismatch
	"bigint",      // group_id
	"bigint",      // subscription_id
	"integer",     // input_tokens
	"integer",     // output_tokens
	"integer",     // cache_creation_tokens
	"integer",     // cache_read_tokens
	"integer",     // cache_creation_5m_tokens
	"integer",     // cache_creation_1h_tokens
	"integer",     // image_output_tokens
	"numeric",     // image_output_cost
	"integer",     // image_input_tokens
	"numeric",     // image_input_cost
	"numeric",     // input_cost
	"numeric",     // output_cost
	"numeric",     // cache_creation_cost
	"numeric",     // cache_read_cost
	"numeric",     // total_cost
	"numeric",     // actual_cost
	"numeric",     // rate_multiplier
	"boolean",     // long_context_billing_applied
	"numeric",     // account_rate_multiplier
	"smallint",    // billing_type
	"smallint",    // request_type
	"boolean",     // stream
	"boolean",     // openai_ws_mode
	"integer",     // duration_ms
	"integer",     // first_token_ms
	"text",        // user_agent
	"text",        // ip_address
	"text",        // session_id
	"boolean",     // native_compaction_v2
	"integer",     // image_count
	"text",        // image_size
	"text",        // image_input_size
	"text",        // image_output_size
	"text",        // image_size_source
	"jsonb",       // image_size_breakdown
	"text",        // service_tier
	"text",        // reasoning_effort
	"text",        // inbound_endpoint
	"text",        // upstream_endpoint
	"boolean",     // cache_ttl_overridden
	"bigint",      // channel_id
	"text",        // model_mapping_chain
	"text",        // billing_tier
	"text",        // billing_mode
	"numeric",     // account_stats_cost
	"text",        // media_type
	"timestamptz", // created_at
	"cidr",        // risk_source_key (write-only)
	"integer",     // observed_cache_read_tokens
	"integer",     // observed_cache_input_tokens
}

const rawUsageLogModelColumn = "model"

// rawUsageLogModelColumn preserves the exact stored usage_logs.model semantics for direct filters.
// Historical rows may contain upstream/billing model values, while newer rows store requested_model.
// Requested/upstream/mapping analytics must use resolveModelDimensionExpression instead.

// usageLogSuccessFilterUL 用于把"失败请求 usage log"（tokens=0、cost=0、不计费的占位记录）
// 从统计性聚合中排除，避免污染 Dashboard / 用量拆分等指标。
//
// 结算状态与成本分离：只有 applied 的请求才进入已完成计费统计；
// pending/failed 即使保留 actual_cost，也不能被当作已扣款。
// 早期版本用 4 项 token 和 > 0 判定会把"按次/按图计费"与"image_output_tokens 独立计费"的纯图片
// 请求误判为失败，导致这部分请求从用量统计里消失，故改用 actual_cost。
// 配合 `FROM usage_logs ul` JOIN 查询使用。
const usageLogSuccessFilterUL = "ul.billing_status = 'applied' AND ul.actual_cost > 0"

// usageLogAppliedActualCostExpr is the user-facing "actually charged" cost
// expression. A usage log keeps the measured cost while settlement is pending
// or failed, so every user/API-key/reporting aggregate must explicitly include
// only rows whose billing side effects were applied.
const usageLogAppliedActualCostExpr = "COALESCE(SUM(CASE WHEN billing_status = 'applied' THEN actual_cost ELSE 0 END), 0)"
const usageLogAccountCostPerRequestExpr = "COALESCE(account_stats_cost, total_cost) * COALESCE(account_rate_multiplier, 1)"
const usageLogDistributionCosts = usageLogAppliedActualCostExpr + " as actual_cost, COALESCE(SUM(" + usageLogAccountCostPerRequestExpr + "), 0) as account_cost"
const usageLogAppliedActualCostExprUL = "COALESCE(SUM(CASE WHEN ul.billing_status = 'applied' THEN ul.actual_cost ELSE 0 END), 0)"

// usageDashboardActualCostExpr reads the already-settled value persisted by the
// dashboard aggregation job. Aggregation tables do not carry billing_status.
const usageDashboardActualCostExpr = "COALESCE(SUM(actual_cost), 0)"

// usageLogEffectivePlatformExpr 用于按"有效平台"维度聚合 usage_logs：
// 优先取请求实际走的分组 platform，若分组未设置 platform 再 fallback 到 account.platform。
// 配套要求查询里 LEFT JOIN groups g ON g.id = ul.group_id 与 LEFT JOIN accounts a ON a.id = ul.account_id。
const usageLogEffectivePlatformExpr = "COALESCE(NULLIF(g.platform,''), a.platform)"

// dateFormatWhitelist 将 granularity 参数映射为 PostgreSQL TO_CHAR 格式字符串，防止外部输入直接拼入 SQL
var dateFormatWhitelist = map[string]string{
	"hour":  "YYYY-MM-DD HH24:00",
	"day":   "YYYY-MM-DD",
	"week":  "IYYY-IW",
	"month": "YYYY-MM",
}

// safeDateFormat 根据白名单获取 dateFormat，未匹配时返回默认值
func safeDateFormat(granularity string) string {
	if f, ok := dateFormatWhitelist[granularity]; ok {
		return f
	}
	return "YYYY-MM-DD"
}

// appendRawUsageLogModelWhereCondition keeps direct model filters on the raw model column for backward
// compatibility with historical rows. Requested/upstream analytics must use
// resolveModelDimensionExpression instead.
func appendRawUsageLogModelWhereCondition(conditions []string, args []any, model string) ([]string, []any) {
	if strings.TrimSpace(model) == "" {
		return conditions, args
	}
	conditions = append(conditions, fmt.Sprintf("%s = $%d", rawUsageLogModelColumn, len(args)+1))
	args = append(args, model)
	return conditions, args
}

func appendUsageLogBillingModeWhereCondition(conditions []string, args []any, billingMode string) ([]string, []any) {
	return appendUsageLogBillingModeWhereConditionWithAlias(conditions, args, billingMode, "")
}

func appendUsageLogBillingModeWhereConditionWithAlias(conditions []string, args []any, billingMode, alias string) ([]string, []any) {
	mode := strings.TrimSpace(billingMode)
	if mode == "" {
		return conditions, args
	}
	column := func(name string) string {
		if alias == "" {
			return name
		}
		return alias + "." + name
	}
	placeholder := fmt.Sprintf("$%d", len(args)+1)
	switch service.BillingMode(mode) {
	case service.BillingModeImage:
		conditions = append(conditions, fmt.Sprintf("(%s = %s OR COALESCE(%s, 0) > 0)", column("billing_mode"), placeholder, column("image_count")))
	case service.BillingModeToken:
		conditions = append(conditions, fmt.Sprintf("(%s = %s OR ((%s IS NULL OR %s = '') AND COALESCE(%s, 0) <= 0))", column("billing_mode"), placeholder, column("billing_mode"), column("billing_mode"), column("image_count")))
	default:
		conditions = append(conditions, fmt.Sprintf("%s = %s", column("billing_mode"), placeholder))
	}
	args = append(args, mode)
	return conditions, args
}

func appendUsageLogBillingModeQueryFilter(query string, args []any, billingMode, alias string) (string, []any) {
	conditions, args := appendUsageLogBillingModeWhereConditionWithAlias(nil, args, billingMode, alias)
	if len(conditions) == 0 {
		return query, args
	}
	return query + " AND " + conditions[0], args
}

func appendUsageLogModelWhereCondition(conditions []string, args []any, model, source string) ([]string, []any) {
	if strings.TrimSpace(source) == "" {
		return appendRawUsageLogModelWhereCondition(conditions, args, model)
	}
	if strings.TrimSpace(model) == "" {
		return conditions, args
	}
	conditions = append(conditions, fmt.Sprintf("%s = $%d", resolveModelDimensionExpression(source), len(args)+1))
	args = append(args, model)
	return conditions, args
}

// appendRawUsageLogModelQueryFilter keeps direct model filters on the raw model column for backward
// compatibility with historical rows. Requested/upstream analytics must use
// resolveModelDimensionExpression instead.
func appendRawUsageLogModelQueryFilter(query string, args []any, model string) (string, []any) {
	if strings.TrimSpace(model) == "" {
		return query, args
	}
	query += fmt.Sprintf(" AND %s = $%d", rawUsageLogModelColumn, len(args)+1)
	args = append(args, model)
	return query, args
}

func appendUsageLogModelQueryFilter(query string, args []any, model, source string) (string, []any) {
	if strings.TrimSpace(source) == "" {
		return appendRawUsageLogModelQueryFilter(query, args, model)
	}
	if strings.TrimSpace(model) == "" {
		return query, args
	}
	query += fmt.Sprintf(" AND %s = $%d", resolveModelDimensionExpression(source), len(args)+1)
	args = append(args, model)
	return query, args
}

func (r *usageLogRepository) GetUserAnnualUsageDailyStats(ctx context.Context, userID int64, startDate, endDate time.Time) ([]service.UserAnnualUsageDailyStat, time.Time, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT usage_date, requests, tokens, input_tokens, output_tokens, cache_creation_tokens, cache_read_tokens, actual_cost::float8, night_requests
		FROM user_usage_daily_stats
		WHERE user_id = $1 AND usage_date >= $2::date AND usage_date < $3::date
		ORDER BY usage_date`, userID, startDate.Format("2006-01-02"), endDate.Format("2006-01-02"))
	if err != nil {
		return nil, time.Time{}, err
	}
	defer rows.Close()
	stats := make([]service.UserAnnualUsageDailyStat, 0)
	var earliest time.Time
	for rows.Next() {
		var item service.UserAnnualUsageDailyStat
		if err := rows.Scan(&item.Date, &item.Requests, &item.Tokens, &item.InputTokens, &item.OutputTokens, &item.CacheCreationTokens, &item.CacheReadTokens, &item.ActualCost, &item.NightRequests); err != nil {
			return nil, time.Time{}, err
		}
		if earliest.IsZero() {
			earliest = item.Date
		}
		stats = append(stats, item)
	}
	return stats, earliest, rows.Err()
}

func (r *usageLogRepository) GetUserAnnualUsageHighlights(ctx context.Context, userID int64, yearStart, yearEndExclusive, generatedAt time.Time) ([]service.UserAnnualReportModelStat, time.Time, error) {
	// Do not fall back to model: historical rows can store an upstream/billing
	// model there. The latest call still comes from the full set of groups.
	// Trim the Unicode White_Space set (as in strings.TrimSpace) before grouping.
	const query = `
		WITH by_model AS (
			SELECT NULLIF(BTRIM(requested_model, E' \t\n\r\f\013\u0085\u00A0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200A\u2028\u2029\u202F\u205F\u3000'), '') COLLATE "C" AS requested_name,
			       COUNT(*) AS requests,
			       SUM(input_tokens::bigint + output_tokens + cache_creation_tokens + cache_read_tokens) AS tokens,
			       MAX(created_at) AS last_call_at
			FROM usage_logs
			WHERE user_id = $1 AND created_at >= $2 AND created_at < $3 AND created_at <= $4
			GROUP BY 1
		), top_models AS (
			SELECT requested_name, requests, tokens FROM by_model WHERE requested_name IS NOT NULL
			ORDER BY tokens DESC, requested_name ASC LIMIT 5
		)
		SELECT (SELECT COALESCE(json_agg(json_build_object('model', requested_name, 'requests', requests, 'tokens', tokens)
		                        ORDER BY tokens DESC, requested_name ASC), '[]'::json) FROM top_models),
		       MAX(last_call_at)
		FROM by_model`
	var encoded []byte
	var lastCall sql.NullTime
	if err := scanSingleRow(ctx, r.db, query, []any{userID, yearStart, yearEndExclusive, generatedAt.Truncate(time.Microsecond)}, &encoded, &lastCall); err != nil {
		return nil, time.Time{}, err
	}
	var topModels []service.UserAnnualReportModelStat
	if err := json.Unmarshal(encoded, &topModels); err != nil {
		return nil, time.Time{}, fmt.Errorf("decode annual usage top models: %w", err)
	}
	return topModels, lastCall.Time, nil
}

type usageLogRepository struct {
	client             *dbent.Client
	sql                sqlExecutor
	db                 *sql.DB
	lobbyUsageRecorder service.CafeLobbyUsageRecorder

	createBatchOnce     sync.Once
	createBatchCh       chan usageLogCreateRequest
	bestEffortBatchOnce sync.Once
	bestEffortBatchCh   chan usageLogBestEffortRequest
	bestEffortRecent    *gocache.Cache
}

const (
	usageLogCreateBatchMaxSize  = 64
	usageLogCreateBatchWindow   = 3 * time.Millisecond
	usageLogCreateBatchQueueCap = 4096
	usageLogCreateCancelWait    = 2 * time.Second

	usageLogBestEffortBatchMaxSize  = 256
	usageLogBestEffortBatchWindow   = 20 * time.Millisecond
	usageLogBestEffortBatchQueueCap = 32768
	usageLogBestEffortRecentTTL     = 30 * time.Second
)

type usageLogCreateRequest struct {
	log      *service.UsageLog
	prepared usageLogInsertPrepared
	shared   *usageLogCreateShared
	resultCh chan usageLogCreateResult
}

type usageLogCreateResult struct {
	inserted bool
	err      error
}

type usageLogBestEffortRequest struct {
	log      *service.UsageLog
	prepared usageLogInsertPrepared
	apiKeyID int64
	resultCh chan error
}

type usageLogInsertPrepared struct {
	createdAt      time.Time
	requestID      string
	rateMultiplier float64
	requestType    int16
	args           []any
}

type usageLogBatchState struct {
	ID        int64
	CreatedAt time.Time
}

type usageLogBatchRow struct {
	RequestID string    `json:"request_id"`
	APIKeyID  int64     `json:"api_key_id"`
	ID        int64     `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	Inserted  bool      `json:"inserted"`
}

type usageLogCreateShared struct {
	state atomic.Int32
}

const (
	usageLogCreateStateQueued int32 = iota
	usageLogCreateStateProcessing
	usageLogCreateStateCompleted
	usageLogCreateStateCanceled
)

func NewUsageLogRepository(client *dbent.Client, sqlDB *sql.DB) service.UsageLogRepository {
	return newUsageLogRepositoryWithSQL(client, sqlDB)
}

// ProvideUsageLogRepository adds the optional, non-blocking Cafe activity observer
// without changing the public usage-log repository contract.
func ProvideUsageLogRepository(client *dbent.Client, sqlDB *sql.DB, lobbyUsageRecorder service.CafeLobbyUsageRecorder) service.UsageLogRepository {
	repo := newUsageLogRepositoryWithSQL(client, sqlDB)
	repo.lobbyUsageRecorder = lobbyUsageRecorder
	return repo
}

func newUsageLogRepositoryWithSQL(client *dbent.Client, sqlq sqlExecutor) *usageLogRepository {
	// 使用 scanSingleRow 替代 QueryRowContext，保证 ent.Tx 作为 sqlExecutor 可用。
	repo := &usageLogRepository{client: client, sql: sqlq}
	if db, ok := sqlq.(*sql.DB); ok {
		repo.db = db
	}
	repo.bestEffortRecent = gocache.New(usageLogBestEffortRecentTTL, time.Minute)
	return repo
}

// getPerformanceStats 获取 RPM 和 TPM（近5分钟平均值，可选按用户过滤）
func (r *usageLogRepository) getPerformanceStats(ctx context.Context, userID int64) (rpm, tpm int64, err error) {
	fiveMinutesAgo := time.Now().Add(-5 * time.Minute)
	query := `
		SELECT
			COUNT(*) as request_count,
			COALESCE(SUM(input_tokens + output_tokens), 0) as token_count
		FROM usage_logs
		WHERE created_at >= $1`
	args := []any{fiveMinutesAgo}
	if userID > 0 {
		query += " AND user_id = $2"
		args = append(args, userID)
	}

	var requestCount int64
	var tokenCount int64
	if err := scanSingleRow(ctx, r.sql, query, args, &requestCount, &tokenCount); err != nil {
		return 0, 0, err
	}
	return requestCount / 5, tokenCount / 5, nil
}

func (r *usageLogRepository) Create(ctx context.Context, log *service.UsageLog) (bool, error) {
	if log == nil {
		return false, nil
	}

	if tx := dbent.TxFromContext(ctx); tx != nil {
		return r.createSingle(ctx, tx.Client(), log)
	}
	requestID := strings.TrimSpace(log.RequestID)
	if requestID == "" {
		return r.createSingle(ctx, r.sql, log)
	}
	log.RequestID = requestID
	return r.createBatched(ctx, log)
}

// CreatePending atomically persists the authoritative usage snapshot and its
// local billing replay command. It is intentionally separate from Create so
// existing callers and test doubles keep their original contract.
func (r *usageLogRepository) CreatePending(ctx context.Context, log *service.UsageLog, cmd *service.UsageBillingCommand) error {
	if cmd == nil {
		return errors.New("usage billing settlement command is nil")
	}
	payload := &service.UsageBillingSettlementPayload{Version: 1, Primary: *cmd}
	return r.CreatePendingPayload(ctx, log, payload)
}

func (r *usageLogRepository) CreatePendingPayload(ctx context.Context, log *service.UsageLog, payload *service.UsageBillingSettlementPayload) error {
	_, _, err := r.CreatePendingPayloadWithOwnership(ctx, log, payload)
	return err
}

func (r *usageLogRepository) CreatePendingPayloadWithOwnership(ctx context.Context, log *service.UsageLog, payload *service.UsageBillingSettlementPayload) (owned bool, settled bool, err error) {
	if r == nil || r.db == nil || log == nil || payload == nil {
		return false, false, errors.New("usage billing settlement repository is not ready")
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return false, false, err
	}
	defer func() { _ = tx.Rollback() }()

	inserted, err := r.createSingle(ctx, tx, log)
	if err != nil {
		return false, false, err
	}
	if log.ID <= 0 {
		return false, false, errors.New("usage billing settlement has no usage log id")
	}
	// createSingle also maintains the user daily rollup. A pending log must
	// retain its measured actual_cost in usage_logs but must not enter the
	// "actually charged" rollup until settlement is applied.
	if inserted && log.ActualCost != 0 {
		if err := adjustUserUsageDailyActualCost(ctx, tx, log, -log.ActualCost); err != nil {
			return false, false, err
		}
	}
	payload.Primary.UsageLogID = log.ID
	payload.Primary.Normalize()
	if payload.Overage != nil {
		payload.Overage.UsageLogID = log.ID
		payload.Overage.Normalize()
	}
	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return false, false, err
	}
	statusPredicate := "billing_status <> 'applied'"
	if inserted {
		statusPredicate = "TRUE"
	}
	statusResult, err := tx.ExecContext(ctx, `
		UPDATE usage_logs
		SET billing_status = 'pending', billing_error = NULL
		WHERE id = $1 AND `+statusPredicate,
		log.ID)
	if err != nil {
		return false, false, err
	}
	statusRows, err := statusResult.RowsAffected()
	if err != nil {
		return false, false, err
	}
	if statusRows == 0 {
		// A duplicate request found an already-applied usage log. This is also
		// the normal state for historical rows created before the outbox
		// migration, so do not create a new processing task or re-run billing.
		if err := tx.Commit(); err != nil {
			return false, false, err
		}
		log.BillingStatus = service.BillingSettlementApplied
		log.BillingError = nil
		return false, true, nil
	}
	outboxResult, err := tx.ExecContext(ctx, `
		INSERT INTO usage_billing_settlement_outbox (usage_log_id, request_id, api_key_id, payload, status, available_at, lease_until)
		VALUES ($1, $2, $3, $4::jsonb, 'processing', NOW(), NOW() + (30 * INTERVAL '1 second'))
		ON CONFLICT (usage_log_id) DO UPDATE
		SET status = 'processing', available_at = NOW(),
			lease_until = NOW() + (30 * INTERVAL '1 second'),
			last_error = NULL, updated_at = NOW()
		WHERE usage_billing_settlement_outbox.status IN ('pending', 'failed')
		  AND (NOT (usage_billing_settlement_outbox.payload->'primary' ? 'APIMartSettlement' OR EXCLUDED.payload->'primary' ? 'APIMartSettlement')
		       OR usage_billing_settlement_outbox.payload->'primary'->>'RequestFingerprint' = EXCLUDED.payload->'primary'->>'RequestFingerprint')
	`, log.ID, payload.Primary.RequestID, payload.Primary.APIKeyID, payloadBytes)
	if err != nil {
		return false, false, err
	}
	outboxRows, err := outboxResult.RowsAffected()
	if err != nil {
		return false, false, err
	}
	if err := tx.Commit(); err != nil {
		return false, false, err
	}
	log.BillingStatus = service.BillingSettlementPending
	log.BillingError = nil
	return outboxRows > 0, false, nil
}

// adjustUserUsageDailyActualCost changes only the charged-cost component of
// the pre-aggregated user daily row. Requests and token counters are written
// when the usage log is created and must not be duplicated on settlement
// retries. A positive delta uses an upsert so historical/repaired rows without
// a rollup bucket can still be reconciled safely.
func adjustUserUsageDailyActualCost(ctx context.Context, exec sqlExecutor, log *service.UsageLog, delta float64) error {
	if exec == nil || log == nil || log.UserID <= 0 || delta == 0 {
		return nil
	}
	tzName := usageStatsTimezoneName()
	if delta > 0 {
		_, err := exec.ExecContext(ctx, `
			INSERT INTO user_usage_daily_stats (
				user_id, usage_date, requests, input_tokens, output_tokens,
				cache_creation_tokens, cache_read_tokens, tokens, actual_cost,
				night_requests, updated_at
			)
			VALUES ($1, ($2::timestamptz AT TIME ZONE $4)::date, 0, 0, 0, 0, 0, 0, $3, 0, NOW())
			ON CONFLICT (user_id, usage_date) DO UPDATE SET
				actual_cost = user_usage_daily_stats.actual_cost + EXCLUDED.actual_cost,
				updated_at = NOW()
		`, log.UserID, log.CreatedAt.UTC(), delta, tzName)
		return err
	}
	result, err := exec.ExecContext(ctx, `
		UPDATE user_usage_daily_stats
		SET actual_cost = actual_cost + $3, updated_at = NOW()
		WHERE user_id = $1 AND usage_date = ($2::timestamptz AT TIME ZONE $4)::date
	`, log.UserID, log.CreatedAt.UTC(), delta, tzName)
	if err != nil {
		return err
	}
	if rows, err := result.RowsAffected(); err == nil && rows == 0 {
		return fmt.Errorf("user usage daily rollup missing for user_id=%d created_at=%s", log.UserID, log.CreatedAt.UTC().Format(time.RFC3339))
	}
	return nil
}

func (r *usageLogRepository) MarkPendingError(ctx context.Context, usageLogID int64, billingErr error) error {
	if r == nil || r.db == nil || usageLogID <= 0 {
		return errors.New("usage billing settlement repository is not ready")
	}
	message := "billing settlement failed"
	if billingErr != nil {
		message = billingErr.Error()
	}
	_, err := r.db.ExecContext(ctx, `
		WITH updated AS (
			UPDATE usage_logs
			SET billing_status = 'pending', billing_error = $2
			WHERE id = $1 AND billing_status <> 'applied'
			RETURNING id
		)
		UPDATE usage_billing_settlement_outbox
		SET status = 'pending', available_at = NOW(), lease_until = NULL,
			last_error = $2, updated_at = NOW()
		WHERE usage_log_id IN (SELECT id FROM updated)
	`, usageLogID, message)
	return err
}

func (r *usageLogRepository) MarkApplied(ctx context.Context, usageLogID int64) error {
	if r == nil || r.db == nil || usageLogID <= 0 {
		return errors.New("usage billing settlement repository is not ready")
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var log service.UsageLog
	err = tx.QueryRowContext(ctx, `
		UPDATE usage_logs
		SET billing_status = 'applied', billing_error = NULL
		WHERE id = $1 AND billing_status <> 'applied'
		RETURNING user_id, created_at, actual_cost
	`, usageLogID).Scan(&log.UserID, &log.CreatedAt, &log.ActualCost)
	if errors.Is(err, sql.ErrNoRows) {
		// Already applied (or a legacy row without a status transition). The
		// outbox can still be closed, but the daily charged-cost rollup must not
		// be incremented a second time.
		err = nil
	} else if err != nil {
		return err
	} else if log.ActualCost != 0 {
		if err := adjustUserUsageDailyActualCost(ctx, tx, &log, log.ActualCost); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE usage_billing_settlement_outbox
		SET status = 'applied', lease_until = NULL, last_error = NULL, updated_at = NOW()
		WHERE usage_log_id = $1
	`, usageLogID); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return nil
}

// MarkAppliedAttempt finalizes only the outbox lease that the current worker
// claimed. The attempts value acts as the lease generation token: when a
// lease expires and another worker claims the row, the stale worker's update
// affects no rows and returns marked=false. This prevents an old worker from
// moving a newer pending/failed attempt back to applied or duplicating its
// post-settlement side effects.
func (r *usageLogRepository) MarkAppliedAttempt(ctx context.Context, taskID int64, attempts int, usageLogID int64) (marked bool, err error) {
	if r == nil || r.db == nil || taskID <= 0 || attempts <= 0 || usageLogID <= 0 {
		return false, errors.New("usage billing settlement repository is not ready")
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()

	var claimedUsageLogID int64
	err = tx.QueryRowContext(ctx, `
		UPDATE usage_billing_settlement_outbox
		SET status = 'applied', lease_until = NULL, last_error = NULL, updated_at = NOW()
		WHERE id = $1
		  AND usage_log_id = $3
		  AND status = 'processing'
		  AND attempts = $2
		RETURNING usage_log_id
	`, taskID, attempts, usageLogID).Scan(&claimedUsageLogID)
	if errors.Is(err, sql.ErrNoRows) {
		// The row may already be applied by the competing worker, or the
		// lease generation may have moved on. Both cases are safe to ignore;
		// the caller must not run duplicate side effects.
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var log service.UsageLog
	err = tx.QueryRowContext(ctx, `
		UPDATE usage_logs
		SET billing_status = 'applied', billing_error = NULL
		WHERE id = $1 AND billing_status <> 'applied'
		RETURNING user_id, created_at, actual_cost
	`, claimedUsageLogID).Scan(&log.UserID, &log.CreatedAt, &log.ActualCost)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	} else if err != nil {
		return false, err
	} else if log.ActualCost != 0 {
		if err := adjustUserUsageDailyActualCost(ctx, tx, &log, log.ActualCost); err != nil {
			return false, err
		}
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

func (r *usageLogRepository) ClaimPending(ctx context.Context, limit int, lease time.Duration) ([]service.UsageBillingSettlementTask, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("usage billing settlement repository is not ready")
	}
	if limit <= 0 {
		limit = 32
	}
	if lease <= 0 {
		lease = time.Minute
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	rows, err := tx.QueryContext(ctx, `
		WITH claimable AS (
			SELECT id
			FROM usage_billing_settlement_outbox
			WHERE (status = 'pending' AND available_at <= NOW())
			   OR (status = 'processing' AND lease_until <= NOW())
			ORDER BY id
			FOR UPDATE SKIP LOCKED
			LIMIT $1
		)
		UPDATE usage_billing_settlement_outbox o
		SET status = 'processing', attempts = o.attempts + 1,
			lease_until = NOW() + ($2 * INTERVAL '1 second'), updated_at = NOW()
		FROM claimable c
		WHERE o.id = c.id
		RETURNING o.id, o.usage_log_id, o.payload, o.attempts
	`, limit, int64(lease.Seconds()))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var tasks []service.UsageBillingSettlementTask
	type malformedSettlement struct {
		id, usageLogID int64
		err            error
	}
	var malformed []malformedSettlement
	for rows.Next() {
		var task service.UsageBillingSettlementTask
		var payload []byte
		if err := rows.Scan(&task.ID, &task.UsageLogID, &payload, &task.Attempts); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(payload, &task.Payload); err != nil {
			malformed = append(malformed, malformedSettlement{id: task.ID, usageLogID: task.UsageLogID, err: err})
			continue
		}
		if task.Payload.Version == 0 || task.Payload.Primary.RequestID == "" {
			// Backward compatibility for rows written before the composite
			// payload was introduced: the payload itself was a command object.
			if err := json.Unmarshal(payload, &task.Command); err != nil {
				return nil, fmt.Errorf("decode legacy usage billing settlement payload %d: %w", task.ID, err)
			}
			task.Payload = service.UsageBillingSettlementPayload{Version: 1, Primary: task.Command}
		}
		task.Command = task.Payload.Primary
		task.Command.UsageLogID = task.UsageLogID
		if !task.Command.FinalizeUsageLog && task.Payload.Overage == nil && task.Payload.Trial == nil {
			task.Command.FinalizeUsageLog = true
		}
		task.Payload.Primary.UsageLogID = task.UsageLogID
		if task.Payload.Overage != nil {
			task.Payload.Overage.UsageLogID = task.UsageLogID
		}
		tasks = append(tasks, task)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(malformed) > 0 {
		rows.Close()
		for _, bad := range malformed {
			message := fmt.Sprintf("decode usage billing settlement payload: %v", bad.err)
			if _, err := tx.ExecContext(ctx, `
				UPDATE usage_billing_settlement_outbox
				SET status = 'failed', lease_until = NULL, last_error = $2, updated_at = NOW()
				WHERE id = $1
			`, bad.id, message); err != nil {
				return nil, err
			}
			if _, err := tx.ExecContext(ctx, `
				UPDATE usage_logs
				SET billing_status = 'failed', billing_error = $2
				WHERE id = $1 AND billing_status <> 'applied'
			`, bad.usageLogID, message); err != nil {
				return nil, err
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return tasks, nil
}

func (r *usageLogRepository) MarkRetry(ctx context.Context, taskID int64, attempts int, billingErr error, nextAttempt time.Time, terminal bool) error {
	if r == nil || r.db == nil || taskID <= 0 {
		return errors.New("usage billing settlement repository is not ready")
	}
	message := "billing settlement failed"
	if billingErr != nil {
		message = billingErr.Error()
	}
	status := service.BillingSettlementPending
	outboxStatus := "pending"
	if terminal {
		status = service.BillingSettlementFailed
		outboxStatus = "failed"
	}
	_, err := r.db.ExecContext(ctx, `
		WITH updated AS (
			UPDATE usage_billing_settlement_outbox
			SET status = $2, available_at = $3, lease_until = NULL, last_error = $4, updated_at = NOW()
			WHERE id = $1 AND status = 'processing' AND attempts = $6
			RETURNING usage_log_id
		)
		UPDATE usage_logs ul
		SET billing_status = $5, billing_error = $4
		FROM updated u WHERE ul.id = u.usage_log_id
	`, taskID, outboxStatus, nextAttempt, message, status, attempts)
	return err
}

func (r *usageLogRepository) CreateBestEffort(ctx context.Context, log *service.UsageLog) error {
	if log == nil {
		return nil
	}

	if tx := dbent.TxFromContext(ctx); tx != nil {
		_, err := r.createSingle(ctx, tx.Client(), log)
		return err
	}
	if r.db == nil {
		_, err := r.createSingle(ctx, r.sql, log)
		return err
	}

	r.ensureBestEffortBatcher()
	if r.bestEffortBatchCh == nil {
		_, err := r.createSingle(ctx, r.sql, log)
		return err
	}

	req := usageLogBestEffortRequest{
		log:      log,
		prepared: prepareUsageLogInsert(log),
		apiKeyID: log.APIKeyID,
		resultCh: make(chan error, 1),
	}
	if key, ok := r.bestEffortRecentKey(req.prepared.requestID, req.apiKeyID); ok {
		if _, exists := r.bestEffortRecent.Get(key); exists {
			return nil
		}
	}

	// 队列满时阻塞等待而非立即丢弃：批处理器持续排空队列，短暂等待即可入队。
	// 立即丢弃会造成“已扣费但无 usage_log”的永久数据缺口（issue #3656）；
	// 阻塞上限由调用方 ctx 期限约束，超时后由上层同步兜底。
	select {
	case r.bestEffortBatchCh <- req:
	case <-ctx.Done():
		return service.MarkUsageLogCreateDropped(ctx.Err())
	}

	select {
	case err := <-req.resultCh:
		return err
	case <-ctx.Done():
		return service.MarkUsageLogCreateDropped(ctx.Err())
	}
}

func (r *usageLogRepository) createSingle(ctx context.Context, sqlq sqlExecutor, log *service.UsageLog) (bool, error) {
	prepared := prepareUsageLogInsert(log)
	if sqlq == nil {
		sqlq = r.sql
	}
	if ctx != nil && ctx.Err() != nil {
		return false, service.MarkUsageLogCreateNotPersisted(ctx.Err())
	}

	query := `
		WITH inserted AS (
			INSERT INTO usage_logs (
			user_id,
			api_key_id,
			account_id,
			request_id,
			model,
			requested_model,
			upstream_model,
			upstream_response_model,
			upstream_model_mismatch,
			group_id,
			subscription_id,
			input_tokens,
			output_tokens,
			cache_creation_tokens,
			cache_read_tokens,
			cache_creation_5m_tokens,
			cache_creation_1h_tokens,
			image_output_tokens,
			image_output_cost,
			image_input_tokens,
			image_input_cost,
			input_cost,
			output_cost,
			cache_creation_cost,
			cache_read_cost,
			total_cost,
			actual_cost,
			rate_multiplier,
			long_context_billing_applied,
			account_rate_multiplier,
			billing_type,
			request_type,
			stream,
			openai_ws_mode,
			duration_ms,
			first_token_ms,
			user_agent,
			ip_address,
			session_id,
			native_compaction_v2,
			image_count,
			image_size,
			image_input_size,
			image_output_size,
			image_size_source,
			image_size_breakdown,
			service_tier,
			reasoning_effort,
			inbound_endpoint,
			upstream_endpoint,
			cache_ttl_overridden,
			channel_id,
			model_mapping_chain,
			billing_tier,
			billing_mode,
			account_stats_cost,
			media_type,
			created_at,
			risk_source_key,
			observed_cache_read_tokens,
			observed_cache_input_tokens
		) VALUES (
			$1, $2, $3, $4, $5, $6, $7, $8, $9,
			$10, $11,
			$12, $13, $14, $15,
			$16, $17, $18, $19,
			$20, $21, $22, $23, $24, $25,
			$26, $27, $28, $29, $30, $31, $32, $33, $34, $35, $36, $37, $38, $39, $40, $41, $42, $43, $44, $45, $46, $47, $48, $49, $50, $51, $52, $53, $54, $55, $56, $57, $58, $59, $60, $61
		)
		ON CONFLICT (request_id, api_key_id) DO NOTHING
		RETURNING id, created_at, user_id, input_tokens, output_tokens, cache_creation_tokens, cache_read_tokens, actual_cost
		),
		daily_stats AS (
			INSERT INTO user_usage_daily_stats (
				user_id,
				usage_date,
				requests,
				input_tokens,
				output_tokens,
				cache_creation_tokens,
				cache_read_tokens,
				tokens,
				actual_cost,
				night_requests,
				updated_at
			)
			SELECT
				user_id,
				(created_at AT TIME ZONE $62)::date AS usage_date,
				1 AS requests,
				COALESCE(input_tokens, 0) AS input_tokens,
				COALESCE(output_tokens, 0) AS output_tokens,
				COALESCE(cache_creation_tokens, 0) AS cache_creation_tokens,
				COALESCE(cache_read_tokens, 0) AS cache_read_tokens,
				COALESCE(input_tokens + output_tokens + cache_creation_tokens + cache_read_tokens, 0) AS tokens,
				actual_cost,
				CASE
					WHEN EXTRACT(HOUR FROM created_at AT TIME ZONE $62) >= 0
						AND EXTRACT(HOUR FROM created_at AT TIME ZONE $62) < 6 THEN 1
					ELSE 0
				END AS night_requests,
				NOW() AS updated_at
			FROM inserted
			ON CONFLICT (user_id, usage_date) DO UPDATE SET
				requests = user_usage_daily_stats.requests + EXCLUDED.requests,
				input_tokens = user_usage_daily_stats.input_tokens + EXCLUDED.input_tokens,
				output_tokens = user_usage_daily_stats.output_tokens + EXCLUDED.output_tokens,
				cache_creation_tokens = user_usage_daily_stats.cache_creation_tokens + EXCLUDED.cache_creation_tokens,
				cache_read_tokens = user_usage_daily_stats.cache_read_tokens + EXCLUDED.cache_read_tokens,
				tokens = user_usage_daily_stats.tokens + EXCLUDED.tokens,
				actual_cost = user_usage_daily_stats.actual_cost + EXCLUDED.actual_cost,
				night_requests = user_usage_daily_stats.night_requests + EXCLUDED.night_requests,
				updated_at = NOW()
			RETURNING 1
		)
		SELECT id, created_at FROM inserted
	`

	args := appendUsageStatsTimezoneArg(prepared.args)
	if err := scanSingleRow(ctx, sqlq, query, args, &log.ID, &log.CreatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) && prepared.requestID != "" {
			selectQuery := "SELECT id, created_at FROM usage_logs WHERE request_id = $1 AND api_key_id = $2"
			if err := scanSingleRow(ctx, sqlq, selectQuery, []any{prepared.requestID, log.APIKeyID}, &log.ID, &log.CreatedAt); err != nil {
				return false, err
			}
			log.RateMultiplier = prepared.rateMultiplier
			return false, nil
		} else {
			return false, err
		}
	}
	log.RateMultiplier = prepared.rateMultiplier
	r.recordPersistedUsage(log.UserID, log.CreatedAt)
	return true, nil
}

func (r *usageLogRepository) createBatched(ctx context.Context, log *service.UsageLog) (bool, error) {
	if r.db == nil {
		return r.createSingle(ctx, r.sql, log)
	}
	r.ensureCreateBatcher()
	if r.createBatchCh == nil {
		return r.createSingle(ctx, r.sql, log)
	}

	req := usageLogCreateRequest{
		log:      log,
		prepared: prepareUsageLogInsert(log),
		shared:   &usageLogCreateShared{},
		resultCh: make(chan usageLogCreateResult, 1),
	}

	// 队列满时阻塞等待而非立即报错：本路径是 best-effort 丢弃后的最后兜底，
	// 立即失败会让日志永久丢失；阻塞上限由调用方 ctx 期限约束。
	select {
	case r.createBatchCh <- req:
	case <-ctx.Done():
		return false, service.MarkUsageLogCreateNotPersisted(ctx.Err())
	}

	select {
	case res := <-req.resultCh:
		return res.inserted, res.err
	case <-ctx.Done():
		if req.shared != nil && req.shared.state.CompareAndSwap(usageLogCreateStateQueued, usageLogCreateStateCanceled) {
			return false, service.MarkUsageLogCreateNotPersisted(ctx.Err())
		}
		timer := time.NewTimer(usageLogCreateCancelWait)
		defer timer.Stop()
		select {
		case res := <-req.resultCh:
			return res.inserted, res.err
		case <-timer.C:
			return false, ctx.Err()
		}
	}
}

func (r *usageLogRepository) ensureCreateBatcher() {
	if r == nil || r.db == nil {
		return
	}
	// nil 检查必须在 Once 内部：在外层做无同步快路径读会与 Once 内的写构成数据竞争。
	r.createBatchOnce.Do(func() {
		if r.createBatchCh == nil {
			r.createBatchCh = make(chan usageLogCreateRequest, usageLogCreateBatchQueueCap)
			go r.runCreateBatcher(r.db)
		}
	})
}

func (r *usageLogRepository) ensureBestEffortBatcher() {
	if r == nil || r.db == nil {
		return
	}
	// 同 ensureCreateBatcher：nil 检查放在 Once 内部以避免数据竞争。
	r.bestEffortBatchOnce.Do(func() {
		if r.bestEffortBatchCh == nil {
			r.bestEffortBatchCh = make(chan usageLogBestEffortRequest, usageLogBestEffortBatchQueueCap)
			go r.runBestEffortBatcher(r.db)
		}
	})
}

func (r *usageLogRepository) runCreateBatcher(db *sql.DB) {
	for {
		first, ok := <-r.createBatchCh
		if !ok {
			return
		}

		batch := make([]usageLogCreateRequest, 0, usageLogCreateBatchMaxSize)
		batch = append(batch, first)

		timer := time.NewTimer(usageLogCreateBatchWindow)
	batchLoop:
		for len(batch) < usageLogCreateBatchMaxSize {
			select {
			case req, ok := <-r.createBatchCh:
				if !ok {
					break batchLoop
				}
				batch = append(batch, req)
			case <-timer.C:
				break batchLoop
			}
		}
		if !timer.Stop() {
			select {
			case <-timer.C:
			default:
			}
		}

		r.flushCreateBatch(db, batch)
	}
}

func (r *usageLogRepository) runBestEffortBatcher(db *sql.DB) {
	for {
		first, ok := <-r.bestEffortBatchCh
		if !ok {
			return
		}

		batch := make([]usageLogBestEffortRequest, 0, usageLogBestEffortBatchMaxSize)
		batch = append(batch, first)

		timer := time.NewTimer(usageLogBestEffortBatchWindow)
	bestEffortLoop:
		for len(batch) < usageLogBestEffortBatchMaxSize {
			select {
			case req, ok := <-r.bestEffortBatchCh:
				if !ok {
					break bestEffortLoop
				}
				batch = append(batch, req)
			case <-timer.C:
				break bestEffortLoop
			}
		}
		if !timer.Stop() {
			select {
			case <-timer.C:
			default:
			}
		}

		r.flushBestEffortBatch(db, batch)
	}
}

func (r *usageLogRepository) flushCreateBatch(db *sql.DB, batch []usageLogCreateRequest) {
	if len(batch) == 0 {
		return
	}

	uniqueOrder := make([]string, 0, len(batch))
	preparedByKey := make(map[string]usageLogInsertPrepared, len(batch))
	requestsByKey := make(map[string][]usageLogCreateRequest, len(batch))
	fallback := make([]usageLogCreateRequest, 0)

	for _, req := range batch {
		if req.log == nil {
			completeUsageLogCreateRequest(req, usageLogCreateResult{inserted: false, err: nil})
			continue
		}
		if req.shared != nil && !req.shared.state.CompareAndSwap(usageLogCreateStateQueued, usageLogCreateStateProcessing) {
			if req.shared.state.Load() == usageLogCreateStateCanceled {
				completeUsageLogCreateRequest(req, usageLogCreateResult{
					inserted: false,
					err:      service.MarkUsageLogCreateNotPersisted(context.Canceled),
				})
				continue
			}
		}
		prepared := req.prepared
		if prepared.requestID == "" {
			fallback = append(fallback, req)
			continue
		}
		key := usageLogBatchKey(prepared.requestID, req.log.APIKeyID)
		if _, exists := requestsByKey[key]; !exists {
			uniqueOrder = append(uniqueOrder, key)
			preparedByKey[key] = prepared
		}
		requestsByKey[key] = append(requestsByKey[key], req)
	}

	if len(uniqueOrder) > 0 {
		insertedMap, stateMap, safeFallback, err := r.batchInsertUsageLogs(db, uniqueOrder, preparedByKey)
		if err != nil {
			if safeFallback {
				for _, key := range uniqueOrder {
					fallback = append(fallback, requestsByKey[key]...)
				}
			} else {
				for _, key := range uniqueOrder {
					reqs := requestsByKey[key]
					state, hasState := stateMap[key]
					inserted := insertedMap[key]
					for idx, req := range reqs {
						req.log.RateMultiplier = preparedByKey[key].rateMultiplier
						if hasState {
							req.log.ID = state.ID
							req.log.CreatedAt = state.CreatedAt
						}
						switch {
						case inserted && idx == 0:
							completeUsageLogCreateRequest(req, usageLogCreateResult{inserted: true, err: nil})
						case inserted:
							completeUsageLogCreateRequest(req, usageLogCreateResult{inserted: false, err: nil})
						case hasState:
							completeUsageLogCreateRequest(req, usageLogCreateResult{inserted: false, err: nil})
						case idx == 0:
							completeUsageLogCreateRequest(req, usageLogCreateResult{inserted: false, err: err})
						default:
							completeUsageLogCreateRequest(req, usageLogCreateResult{inserted: false, err: nil})
						}
					}
				}
			}
		} else {
			for _, key := range uniqueOrder {
				reqs := requestsByKey[key]
				state, ok := stateMap[key]
				if !ok {
					for _, req := range reqs {
						completeUsageLogCreateRequest(req, usageLogCreateResult{
							inserted: false,
							err:      fmt.Errorf("usage log batch state missing for key=%s", key),
						})
					}
					continue
				}
				for idx, req := range reqs {
					req.log.ID = state.ID
					req.log.CreatedAt = state.CreatedAt
					req.log.RateMultiplier = preparedByKey[key].rateMultiplier
					if idx == 0 && insertedMap[key] {
						r.recordPersistedUsage(req.log.UserID, req.log.CreatedAt)
					}
					completeUsageLogCreateRequest(req, usageLogCreateResult{
						inserted: idx == 0 && insertedMap[key],
						err:      nil,
					})
				}
			}
		}
	}

	if len(fallback) == 0 {
		return
	}

	for _, req := range fallback {
		fallbackCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		inserted, err := r.createSingle(fallbackCtx, db, req.log)
		cancel()
		completeUsageLogCreateRequest(req, usageLogCreateResult{inserted: inserted, err: err})
	}
}

func (r *usageLogRepository) flushBestEffortBatch(db *sql.DB, batch []usageLogBestEffortRequest) {
	if len(batch) == 0 {
		return
	}

	type bestEffortGroup struct {
		log      *service.UsageLog
		prepared usageLogInsertPrepared
		apiKeyID int64
		key      string
		inputIdx int
		reqs     []usageLogBestEffortRequest
	}

	groupsByKey := make(map[string]*bestEffortGroup, len(batch))
	groupOrder := make([]*bestEffortGroup, 0, len(batch))
	preparedList := make([]usageLogInsertPrepared, 0, len(batch))

	for idx, req := range batch {
		prepared := req.prepared
		key := fmt.Sprintf("__best_effort_%d", idx)
		if prepared.requestID != "" {
			key = usageLogBatchKey(prepared.requestID, req.apiKeyID)
		}
		group, exists := groupsByKey[key]
		if !exists {
			group = &bestEffortGroup{
				log:      req.log,
				prepared: prepared,
				apiKeyID: req.apiKeyID,
				key:      key,
				inputIdx: len(preparedList),
			}
			groupsByKey[key] = group
			groupOrder = append(groupOrder, group)
			preparedList = append(preparedList, prepared)
		}
		group.reqs = append(group.reqs, req)
	}

	if len(preparedList) == 0 {
		for _, req := range batch {
			sendUsageLogBestEffortResult(req.resultCh, nil)
		}
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	query, args := buildUsageLogBestEffortInsertStateQuery(preparedList)
	var payload []byte
	if err := db.QueryRowContext(ctx, query, args...).Scan(&payload); err != nil {
		logger.LegacyPrintf("repository.usage_log", "best-effort batch insert failed: %v", err)
		for _, group := range groupOrder {
			var singleErr error
			if group.log != nil {
				_, singleErr = r.createSingle(ctx, db, group.log)
			} else {
				singleErr = execUsageLogInsertNoResult(ctx, db, group.prepared)
			}
			if singleErr != nil {
				logger.LegacyPrintf("repository.usage_log", "best-effort single fallback insert failed: %v", singleErr)
			} else if group.prepared.requestID != "" && r != nil && r.bestEffortRecent != nil {
				r.bestEffortRecent.SetDefault(group.key, struct{}{})
			}
			for _, req := range group.reqs {
				sendUsageLogBestEffortResult(req.resultCh, singleErr)
			}
		}
		return
	}
	var rows []usageLogBestEffortBatchRow
	if err := json.Unmarshal(payload, &rows); err != nil {
		logger.LegacyPrintf("repository.usage_log", "best-effort batch state decode failed: %v", err)
		for _, group := range groupOrder {
			for _, req := range group.reqs {
				sendUsageLogBestEffortResult(req.resultCh, nil)
			}
		}
		return
	}
	rowsByInput := make(map[int]usageLogBestEffortBatchRow, len(rows))
	for _, row := range rows {
		rowsByInput[row.InputIdx] = row
	}
	for _, group := range groupOrder {
		if row, ok := rowsByInput[group.inputIdx]; ok && row.Inserted {
			r.recordPersistedUsage(row.UserID, row.CreatedAt)
		}
		if group.prepared.requestID != "" && r != nil && r.bestEffortRecent != nil {
			r.bestEffortRecent.SetDefault(group.key, struct{}{})
		}
		for _, req := range group.reqs {
			sendUsageLogBestEffortResult(req.resultCh, nil)
		}
	}
}

type usageLogBestEffortBatchRow struct {
	InputIdx  int       `json:"input_idx"`
	UserID    int64     `json:"user_id"`
	CreatedAt time.Time `json:"created_at"`
	Inserted  bool      `json:"inserted"`
}

func (r *usageLogRepository) recordPersistedUsage(userID int64, createdAt time.Time) {
	if r == nil || r.lobbyUsageRecorder == nil || userID <= 0 {
		return
	}
	r.lobbyUsageRecorder.RecordPersistedUsage(userID, createdAt)
}

func sendUsageLogBestEffortResult(ch chan error, err error) {
	if ch == nil {
		return
	}
	select {
	case ch <- err:
	default:
	}
}

func completeUsageLogCreateRequest(req usageLogCreateRequest, res usageLogCreateResult) {
	if req.shared != nil {
		req.shared.state.Store(usageLogCreateStateCompleted)
	}
	sendUsageLogCreateResult(req.resultCh, res)
}

func (r *usageLogRepository) batchInsertUsageLogs(db *sql.DB, keys []string, preparedByKey map[string]usageLogInsertPrepared) (map[string]bool, map[string]usageLogBatchState, bool, error) {
	if len(keys) == 0 {
		return map[string]bool{}, map[string]usageLogBatchState{}, false, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	query, args := buildUsageLogBatchInsertQuery(keys, preparedByKey)
	var payload []byte
	if err := db.QueryRowContext(ctx, query, args...).Scan(&payload); err != nil {
		return nil, nil, true, err
	}
	var rows []usageLogBatchRow
	if err := json.Unmarshal(payload, &rows); err != nil {
		return nil, nil, false, err
	}
	insertedMap := make(map[string]bool, len(keys))
	stateMap := make(map[string]usageLogBatchState, len(keys))
	for _, row := range rows {
		key := usageLogBatchKey(row.RequestID, row.APIKeyID)
		insertedMap[key] = row.Inserted
		stateMap[key] = usageLogBatchState{
			ID:        row.ID,
			CreatedAt: row.CreatedAt,
		}
	}
	if len(stateMap) != len(keys) {
		return insertedMap, stateMap, false, fmt.Errorf("usage log batch state count mismatch: got=%d want=%d", len(stateMap), len(keys))
	}
	return insertedMap, stateMap, false, nil
}

func buildUsageLogBatchInsertQuery(keys []string, preparedByKey map[string]usageLogInsertPrepared) (string, []any) {
	var query strings.Builder
	_, _ = query.WriteString(`
		WITH input (
			input_idx,
			user_id,
			api_key_id,
			account_id,
			request_id,
			model,
			requested_model,
			upstream_model,
			upstream_response_model,
			upstream_model_mismatch,
			group_id,
			subscription_id,
			input_tokens,
			output_tokens,
			cache_creation_tokens,
			cache_read_tokens,
			cache_creation_5m_tokens,
			cache_creation_1h_tokens,
			image_output_tokens,
			image_output_cost,
			image_input_tokens,
			image_input_cost,
			input_cost,
			output_cost,
			cache_creation_cost,
			cache_read_cost,
			total_cost,
			actual_cost,
			rate_multiplier,
			long_context_billing_applied,
			account_rate_multiplier,
			billing_type,
			request_type,
			stream,
			openai_ws_mode,
			duration_ms,
			first_token_ms,
			user_agent,
			ip_address,
			session_id,
			native_compaction_v2,
			image_count,
			image_size,
			image_input_size,
			image_output_size,
			image_size_source,
			image_size_breakdown,
			service_tier,
			reasoning_effort,
			inbound_endpoint,
			upstream_endpoint,
			cache_ttl_overridden,
			channel_id,
			model_mapping_chain,
			billing_tier,
			billing_mode,
			account_stats_cost,
			media_type,
			created_at,
			risk_source_key,
			observed_cache_read_tokens,
			observed_cache_input_tokens
		) AS (VALUES `)

	args := make([]any, 0, len(keys)*(len(usageLogInsertArgTypes)+1))
	argPos := 1
	for idx, key := range keys {
		if idx > 0 {
			_, _ = query.WriteString(",")
		}
		_, _ = query.WriteString("(")
		_, _ = query.WriteString("$")
		_, _ = query.WriteString(strconv.Itoa(argPos))
		args = append(args, idx)
		argPos++
		prepared := preparedByKey[key]
		for i := 0; i < len(prepared.args); i++ {
			_, _ = query.WriteString(",")
			_, _ = query.WriteString("$")
			_, _ = query.WriteString(strconv.Itoa(argPos))
			if i < len(usageLogInsertArgTypes) {
				_, _ = query.WriteString("::")
				_, _ = query.WriteString(usageLogInsertArgTypes[i])
			}
			argPos++
		}
		_, _ = query.WriteString(")")
		args = append(args, prepared.args...)
	}
	_, _ = query.WriteString(`
		),
		inserted AS (
			INSERT INTO usage_logs (
				user_id,
				api_key_id,
				account_id,
				request_id,
				model,
				requested_model,
				upstream_model,
				upstream_response_model,
				upstream_model_mismatch,
				group_id,
				subscription_id,
				input_tokens,
				output_tokens,
				cache_creation_tokens,
				cache_read_tokens,
				cache_creation_5m_tokens,
				cache_creation_1h_tokens,
				image_output_tokens,
				image_output_cost,
				image_input_tokens,
				image_input_cost,
				input_cost,
				output_cost,
				cache_creation_cost,
				cache_read_cost,
				total_cost,
				actual_cost,
				rate_multiplier,
				long_context_billing_applied,
				account_rate_multiplier,
				billing_type,
				request_type,
				stream,
				openai_ws_mode,
				duration_ms,
				first_token_ms,
			user_agent,
			ip_address,
			session_id,
			native_compaction_v2,
			image_count,
				image_size,
				image_input_size,
				image_output_size,
				image_size_source,
				image_size_breakdown,
				service_tier,
				reasoning_effort,
				inbound_endpoint,
				upstream_endpoint,
				cache_ttl_overridden,
				channel_id,
				model_mapping_chain,
				billing_tier,
				billing_mode,
				account_stats_cost,
				media_type,
				created_at,
				risk_source_key,
				observed_cache_read_tokens,
				observed_cache_input_tokens
			)
			SELECT
				user_id,
				api_key_id,
				account_id,
				request_id,
				model,
				requested_model,
				upstream_model,
				upstream_response_model,
				upstream_model_mismatch,
				group_id,
				subscription_id,
				input_tokens,
				output_tokens,
				cache_creation_tokens,
				cache_read_tokens,
				cache_creation_5m_tokens,
				cache_creation_1h_tokens,
				image_output_tokens,
				image_output_cost,
				image_input_tokens,
				image_input_cost,
				input_cost,
				output_cost,
				cache_creation_cost,
				cache_read_cost,
				total_cost,
				actual_cost,
				rate_multiplier,
				long_context_billing_applied,
				account_rate_multiplier,
				billing_type,
				request_type,
				stream,
				openai_ws_mode,
				duration_ms,
				first_token_ms,
			user_agent,
			ip_address,
			session_id,
			native_compaction_v2,
			image_count,
				image_size,
				image_input_size,
				image_output_size,
				image_size_source,
				image_size_breakdown,
				service_tier,
				reasoning_effort,
				inbound_endpoint,
				upstream_endpoint,
				cache_ttl_overridden,
				channel_id,
				model_mapping_chain,
				billing_tier,
				billing_mode,
				account_stats_cost,
				media_type,
				created_at,
				risk_source_key,
				observed_cache_read_tokens,
				observed_cache_input_tokens
			FROM input
			ON CONFLICT (request_id, api_key_id) DO NOTHING
			RETURNING request_id, api_key_id, id, created_at, user_id, input_tokens, output_tokens, cache_creation_tokens, cache_read_tokens, actual_cost
		),
		daily_stats AS (
			INSERT INTO user_usage_daily_stats (
				user_id,
				usage_date,
				requests,
				input_tokens,
				output_tokens,
				cache_creation_tokens,
				cache_read_tokens,
				tokens,
				actual_cost,
				night_requests,
				updated_at
			)
			SELECT
				user_id,
				(created_at AT TIME ZONE $`)
	_, _ = query.WriteString(strconv.Itoa(argPos))
	_, _ = query.WriteString(`)::date AS usage_date,
				COUNT(*) AS requests,
				COALESCE(SUM(input_tokens), 0) AS input_tokens,
				COALESCE(SUM(output_tokens), 0) AS output_tokens,
				COALESCE(SUM(cache_creation_tokens), 0) AS cache_creation_tokens,
				COALESCE(SUM(cache_read_tokens), 0) AS cache_read_tokens,
				COALESCE(SUM(input_tokens + output_tokens + cache_creation_tokens + cache_read_tokens), 0) AS tokens,
				COALESCE(SUM(actual_cost), 0) AS actual_cost,
				COALESCE(SUM(CASE
					WHEN EXTRACT(HOUR FROM created_at AT TIME ZONE $`)
	_, _ = query.WriteString(strconv.Itoa(argPos))
	_, _ = query.WriteString(`) >= 0
						AND EXTRACT(HOUR FROM created_at AT TIME ZONE $`)
	_, _ = query.WriteString(strconv.Itoa(argPos))
	_, _ = query.WriteString(`) < 6 THEN 1
					ELSE 0
				END), 0) AS night_requests,
				NOW() AS updated_at
			FROM inserted
			GROUP BY user_id, (created_at AT TIME ZONE $`)
	_, _ = query.WriteString(strconv.Itoa(argPos))
	_, _ = query.WriteString(`)::date
			ON CONFLICT (user_id, usage_date) DO UPDATE SET
				requests = user_usage_daily_stats.requests + EXCLUDED.requests,
				input_tokens = user_usage_daily_stats.input_tokens + EXCLUDED.input_tokens,
				output_tokens = user_usage_daily_stats.output_tokens + EXCLUDED.output_tokens,
				cache_creation_tokens = user_usage_daily_stats.cache_creation_tokens + EXCLUDED.cache_creation_tokens,
				cache_read_tokens = user_usage_daily_stats.cache_read_tokens + EXCLUDED.cache_read_tokens,
				tokens = user_usage_daily_stats.tokens + EXCLUDED.tokens,
				actual_cost = user_usage_daily_stats.actual_cost + EXCLUDED.actual_cost,
				night_requests = user_usage_daily_stats.night_requests + EXCLUDED.night_requests,
				updated_at = NOW()
			RETURNING 1
		),
		resolved AS (
			SELECT
				input.input_idx,
				input.request_id,
				input.api_key_id,
				COALESCE(inserted.id, existing.id) AS id,
				COALESCE(inserted.created_at, existing.created_at) AS created_at,
				(inserted.id IS NOT NULL) AS inserted
			FROM input
			LEFT JOIN inserted
				ON inserted.request_id = input.request_id
				AND inserted.api_key_id = input.api_key_id
			LEFT JOIN usage_logs existing
				ON existing.request_id = input.request_id
				AND existing.api_key_id = input.api_key_id
		)
		SELECT COALESCE(
			json_agg(
				json_build_object(
					'request_id', resolved.request_id,
					'api_key_id', resolved.api_key_id,
					'id', resolved.id,
					'created_at', resolved.created_at,
					'inserted', resolved.inserted
				)
				ORDER BY resolved.input_idx
			),
			'[]'::json
		)
		FROM resolved
	`)
	args = append(args, usageStatsTimezoneName())
	return query.String(), args
}

func buildUsageLogBestEffortInsertQuery(preparedList []usageLogInsertPrepared) (string, []any) {
	return buildUsageLogBestEffortInsertQueryInternal(preparedList, false)
}

func buildUsageLogBestEffortInsertStateQuery(preparedList []usageLogInsertPrepared) (string, []any) {
	return buildUsageLogBestEffortInsertQueryInternal(preparedList, true)
}

func buildUsageLogBestEffortInsertQueryInternal(preparedList []usageLogInsertPrepared, withState bool) (string, []any) {
	var query strings.Builder
	_, _ = query.WriteString(`
		WITH input (
			`)
	if withState {
		_, _ = query.WriteString("input_idx,\n\t\t\t")
	}
	_, _ = query.WriteString(`user_id,
			api_key_id,
			account_id,
			request_id,
			model,
			requested_model,
			upstream_model,
			upstream_response_model,
			upstream_model_mismatch,
			group_id,
			subscription_id,
			input_tokens,
			output_tokens,
			cache_creation_tokens,
			cache_read_tokens,
			cache_creation_5m_tokens,
			cache_creation_1h_tokens,
			image_output_tokens,
			image_output_cost,
			image_input_tokens,
			image_input_cost,
			input_cost,
			output_cost,
			cache_creation_cost,
			cache_read_cost,
			total_cost,
			actual_cost,
			rate_multiplier,
			long_context_billing_applied,
			account_rate_multiplier,
			billing_type,
			request_type,
			stream,
			openai_ws_mode,
			duration_ms,
			first_token_ms,
			user_agent,
			ip_address,
			session_id,
			native_compaction_v2,
			image_count,
			image_size,
			image_input_size,
			image_output_size,
			image_size_source,
			image_size_breakdown,
			service_tier,
			reasoning_effort,
			inbound_endpoint,
			upstream_endpoint,
			cache_ttl_overridden,
			channel_id,
			model_mapping_chain,
			billing_tier,
			billing_mode,
			account_stats_cost,
			media_type,
			created_at,
			risk_source_key,
			observed_cache_read_tokens,
			observed_cache_input_tokens
		) AS (VALUES `)

	argSize := len(preparedList) * len(usageLogInsertArgTypes)
	if withState {
		argSize += len(preparedList)
	}
	args := make([]any, 0, argSize)
	argPos := 1
	for idx, prepared := range preparedList {
		if idx > 0 {
			_, _ = query.WriteString(",")
		}
		_, _ = query.WriteString("(")
		if withState {
			_, _ = query.WriteString("$")
			_, _ = query.WriteString(strconv.Itoa(argPos))
			_, _ = query.WriteString("::integer")
			args = append(args, idx)
			argPos++
		}
		for i := 0; i < len(prepared.args); i++ {
			if i > 0 || withState {
				_, _ = query.WriteString(",")
			}
			_, _ = query.WriteString("$")
			_, _ = query.WriteString(strconv.Itoa(argPos))
			if i < len(usageLogInsertArgTypes) {
				_, _ = query.WriteString("::")
				_, _ = query.WriteString(usageLogInsertArgTypes[i])
			}
			argPos++
		}
		_, _ = query.WriteString(")")
		args = append(args, prepared.args...)
	}

	_, _ = query.WriteString(`
		),
		inserted AS (
			INSERT INTO usage_logs (
			user_id,
			api_key_id,
			account_id,
			request_id,
			model,
			requested_model,
			upstream_model,
			upstream_response_model,
			upstream_model_mismatch,
			group_id,
			subscription_id,
			input_tokens,
			output_tokens,
			cache_creation_tokens,
			cache_read_tokens,
			cache_creation_5m_tokens,
			cache_creation_1h_tokens,
			image_output_tokens,
			image_output_cost,
			image_input_tokens,
			image_input_cost,
			input_cost,
			output_cost,
			cache_creation_cost,
			cache_read_cost,
			total_cost,
			actual_cost,
			rate_multiplier,
			long_context_billing_applied,
			account_rate_multiplier,
			billing_type,
			request_type,
			stream,
			openai_ws_mode,
			duration_ms,
			first_token_ms,
			user_agent,
			ip_address,
			session_id,
			native_compaction_v2,
			image_count,
			image_size,
			image_input_size,
			image_output_size,
			image_size_source,
			image_size_breakdown,
			service_tier,
			reasoning_effort,
			inbound_endpoint,
			upstream_endpoint,
			cache_ttl_overridden,
			channel_id,
			model_mapping_chain,
			billing_tier,
			billing_mode,
			account_stats_cost,
			media_type,
			created_at,
			risk_source_key,
			observed_cache_read_tokens,
			observed_cache_input_tokens
		)
		SELECT
			user_id,
			api_key_id,
			account_id,
			request_id,
			model,
			requested_model,
			upstream_model,
			upstream_response_model,
			upstream_model_mismatch,
			group_id,
			subscription_id,
			input_tokens,
			output_tokens,
			cache_creation_tokens,
			cache_read_tokens,
			cache_creation_5m_tokens,
			cache_creation_1h_tokens,
			image_output_tokens,
			image_output_cost,
			image_input_tokens,
			image_input_cost,
			input_cost,
			output_cost,
			cache_creation_cost,
			cache_read_cost,
			total_cost,
			actual_cost,
			rate_multiplier,
			long_context_billing_applied,
			account_rate_multiplier,
			billing_type,
			request_type,
			stream,
			openai_ws_mode,
			duration_ms,
			first_token_ms,
			user_agent,
			ip_address,
			session_id,
			native_compaction_v2,
			image_count,
			image_size,
			image_input_size,
			image_output_size,
			image_size_source,
			image_size_breakdown,
			service_tier,
			reasoning_effort,
			inbound_endpoint,
			upstream_endpoint,
			cache_ttl_overridden,
			channel_id,
			model_mapping_chain,
			billing_tier,
			billing_mode,
			account_stats_cost,
			media_type,
			created_at,
			risk_source_key,
			observed_cache_read_tokens,
			observed_cache_input_tokens
		FROM input
		ON CONFLICT (request_id, api_key_id) DO NOTHING
		RETURNING request_id, api_key_id, id, created_at, user_id, input_tokens, output_tokens, cache_creation_tokens, cache_read_tokens, actual_cost
		),
		daily_stats AS (
			INSERT INTO user_usage_daily_stats (
				user_id,
				usage_date,
				requests,
				input_tokens,
				output_tokens,
				cache_creation_tokens,
				cache_read_tokens,
				tokens,
				actual_cost,
				night_requests,
				updated_at
			)
			SELECT
				user_id,
				(created_at AT TIME ZONE $`)
	_, _ = query.WriteString(strconv.Itoa(argPos))
	_, _ = query.WriteString(`)::date AS usage_date,
				COUNT(*) AS requests,
				COALESCE(SUM(input_tokens), 0) AS input_tokens,
				COALESCE(SUM(output_tokens), 0) AS output_tokens,
				COALESCE(SUM(cache_creation_tokens), 0) AS cache_creation_tokens,
				COALESCE(SUM(cache_read_tokens), 0) AS cache_read_tokens,
				COALESCE(SUM(input_tokens + output_tokens + cache_creation_tokens + cache_read_tokens), 0) AS tokens,
				COALESCE(SUM(actual_cost), 0) AS actual_cost,
				COALESCE(SUM(CASE
					WHEN EXTRACT(HOUR FROM created_at AT TIME ZONE $`)
	_, _ = query.WriteString(strconv.Itoa(argPos))
	_, _ = query.WriteString(`) >= 0
						AND EXTRACT(HOUR FROM created_at AT TIME ZONE $`)
	_, _ = query.WriteString(strconv.Itoa(argPos))
	_, _ = query.WriteString(`) < 6 THEN 1
					ELSE 0
				END), 0) AS night_requests,
				NOW() AS updated_at
			FROM inserted
			GROUP BY user_id, (created_at AT TIME ZONE $`)
	_, _ = query.WriteString(strconv.Itoa(argPos))
	_, _ = query.WriteString(`)::date
			ON CONFLICT (user_id, usage_date) DO UPDATE SET
				requests = user_usage_daily_stats.requests + EXCLUDED.requests,
				input_tokens = user_usage_daily_stats.input_tokens + EXCLUDED.input_tokens,
				output_tokens = user_usage_daily_stats.output_tokens + EXCLUDED.output_tokens,
				cache_creation_tokens = user_usage_daily_stats.cache_creation_tokens + EXCLUDED.cache_creation_tokens,
				cache_read_tokens = user_usage_daily_stats.cache_read_tokens + EXCLUDED.cache_read_tokens,
				tokens = user_usage_daily_stats.tokens + EXCLUDED.tokens,
				actual_cost = user_usage_daily_stats.actual_cost + EXCLUDED.actual_cost,
				night_requests = user_usage_daily_stats.night_requests + EXCLUDED.night_requests,
				updated_at = NOW()
			RETURNING 1
		)`)
	if withState {
		_, _ = query.WriteString(`,
		resolved AS (
			SELECT
				input.input_idx,
				input.user_id,
				COALESCE(inserted.created_at, input.created_at) AS created_at,
				(input.request_id IS NULL OR inserted.id IS NOT NULL) AS inserted
			FROM input
			LEFT JOIN inserted
				ON input.request_id IS NOT NULL
				AND inserted.request_id = input.request_id
				AND inserted.api_key_id = input.api_key_id
		)
		SELECT COALESCE(
			json_agg(
				json_build_object(
					'input_idx', resolved.input_idx,
					'user_id', resolved.user_id,
					'created_at', resolved.created_at,
					'inserted', resolved.inserted
				)
				ORDER BY resolved.input_idx
			),
			'[]'::json
		)
		FROM resolved
	`)
	} else {
		_, _ = query.WriteString(`
		SELECT COUNT(*) FROM inserted
	`)
	}
	args = append(args, usageStatsTimezoneName())

	return query.String(), args
}

func execUsageLogInsertNoResult(ctx context.Context, sqlq sqlExecutor, prepared usageLogInsertPrepared) error {
	args := appendUsageStatsTimezoneArg(prepared.args)
	_, err := sqlq.ExecContext(ctx, `
		WITH inserted AS (
			INSERT INTO usage_logs (
			user_id,
			api_key_id,
			account_id,
			request_id,
			model,
			requested_model,
			upstream_model,
			upstream_response_model,
			upstream_model_mismatch,
			group_id,
			subscription_id,
			input_tokens,
			output_tokens,
			cache_creation_tokens,
			cache_read_tokens,
			cache_creation_5m_tokens,
			cache_creation_1h_tokens,
			image_output_tokens,
			image_output_cost,
			image_input_tokens,
			image_input_cost,
			input_cost,
			output_cost,
			cache_creation_cost,
			cache_read_cost,
			total_cost,
			actual_cost,
			rate_multiplier,
			long_context_billing_applied,
			account_rate_multiplier,
			billing_type,
			request_type,
			stream,
			openai_ws_mode,
			duration_ms,
			first_token_ms,
			user_agent,
			ip_address,
			session_id,
			native_compaction_v2,
			image_count,
			image_size,
			image_input_size,
			image_output_size,
			image_size_source,
			image_size_breakdown,
			service_tier,
			reasoning_effort,
			inbound_endpoint,
			upstream_endpoint,
			cache_ttl_overridden,
			channel_id,
			model_mapping_chain,
			billing_tier,
			billing_mode,
			account_stats_cost,
			media_type,
			created_at,
			risk_source_key,
			observed_cache_read_tokens,
			observed_cache_input_tokens
		) VALUES (
			$1, $2, $3, $4, $5, $6, $7, $8, $9,
			$10, $11,
			$12, $13, $14, $15,
			$16, $17, $18, $19,
			$20, $21, $22, $23, $24, $25,
			$26, $27, $28, $29, $30, $31, $32, $33, $34, $35, $36, $37, $38, $39, $40, $41, $42, $43, $44, $45, $46, $47, $48, $49, $50, $51, $52, $53, $54, $55, $56, $57, $58, $59, $60, $61
		)
		ON CONFLICT (request_id, api_key_id) DO NOTHING
		RETURNING id, created_at, user_id, input_tokens, output_tokens, cache_creation_tokens, cache_read_tokens, actual_cost
		),
		daily_stats AS (
			INSERT INTO user_usage_daily_stats (
				user_id,
				usage_date,
				requests,
				input_tokens,
				output_tokens,
				cache_creation_tokens,
				cache_read_tokens,
				tokens,
				actual_cost,
				night_requests,
				updated_at
			)
			SELECT
				user_id,
				(created_at AT TIME ZONE $62)::date AS usage_date,
				1 AS requests,
				COALESCE(input_tokens, 0) AS input_tokens,
				COALESCE(output_tokens, 0) AS output_tokens,
				COALESCE(cache_creation_tokens, 0) AS cache_creation_tokens,
				COALESCE(cache_read_tokens, 0) AS cache_read_tokens,
				COALESCE(input_tokens + output_tokens + cache_creation_tokens + cache_read_tokens, 0) AS tokens,
				actual_cost,
				CASE
					WHEN EXTRACT(HOUR FROM created_at AT TIME ZONE $62) >= 0
						AND EXTRACT(HOUR FROM created_at AT TIME ZONE $62) < 6 THEN 1
					ELSE 0
				END AS night_requests,
				NOW() AS updated_at
			FROM inserted
			ON CONFLICT (user_id, usage_date) DO UPDATE SET
				requests = user_usage_daily_stats.requests + EXCLUDED.requests,
				input_tokens = user_usage_daily_stats.input_tokens + EXCLUDED.input_tokens,
				output_tokens = user_usage_daily_stats.output_tokens + EXCLUDED.output_tokens,
				cache_creation_tokens = user_usage_daily_stats.cache_creation_tokens + EXCLUDED.cache_creation_tokens,
				cache_read_tokens = user_usage_daily_stats.cache_read_tokens + EXCLUDED.cache_read_tokens,
				tokens = user_usage_daily_stats.tokens + EXCLUDED.tokens,
				actual_cost = user_usage_daily_stats.actual_cost + EXCLUDED.actual_cost,
				night_requests = user_usage_daily_stats.night_requests + EXCLUDED.night_requests,
				updated_at = NOW()
			RETURNING 1
		)
		SELECT COUNT(*) FROM inserted
	`, args...)
	return err
}

func prepareUsageLogInsert(log *service.UsageLog) usageLogInsertPrepared {
	createdAt := log.CreatedAt
	if createdAt.IsZero() {
		createdAt = time.Now()
	}

	requestID := strings.TrimSpace(log.RequestID)
	log.RequestID = requestID

	rateMultiplier := log.RateMultiplier
	log.SyncRequestTypeAndLegacyFields()
	requestType := int16(log.RequestType)

	groupID := nullInt64(log.GroupID)
	subscriptionID := nullInt64(log.SubscriptionID)
	duration := nullInt(log.DurationMs)
	firstToken := nullInt(log.FirstTokenMs)
	userAgent := nullString(log.UserAgent)
	ipAddress := nullString(log.IPAddress)
	sessionID := nullString(log.SessionID)
	imageSize := nullString(log.ImageSize)
	imageInputSize := nullString(log.ImageInputSize)
	imageOutputSize := nullString(log.ImageOutputSize)
	imageSizeSource := nullString(log.ImageSizeSource)
	imageSizeBreakdown := nullStringIntMapJSON(log.ImageSizeBreakdown)
	serviceTier := nullString(log.ServiceTier)
	reasoningEffort := nullString(log.ReasoningEffort)
	inboundEndpoint := nullString(log.InboundEndpoint)
	upstreamEndpoint := nullString(log.UpstreamEndpoint)
	channelID := nullInt64(log.ChannelID)
	modelMappingChain := nullString(log.ModelMappingChain)
	billingTier := nullString(log.BillingTier)
	billingMode := nullString(log.BillingMode)
	mediaType := nullString(log.MediaType)
	requestedModel := strings.TrimSpace(log.RequestedModel)
	if requestedModel == "" {
		requestedModel = strings.TrimSpace(log.Model)
	}
	upstreamModel := nullString(log.UpstreamModel)
	upstreamResponseModel := nullString(log.UpstreamResponseModel)
	upstreamModelMismatch := nullBool(log.UpstreamModelMismatch)

	var requestIDArg any
	if requestID != "" {
		requestIDArg = requestID
	}

	return usageLogInsertPrepared{
		createdAt:      createdAt,
		requestID:      requestID,
		rateMultiplier: rateMultiplier,
		requestType:    requestType,
		args: []any{
			log.UserID,
			log.APIKeyID,
			log.AccountID,
			requestIDArg,
			log.Model,
			nullString(&requestedModel),
			upstreamModel,
			upstreamResponseModel,
			upstreamModelMismatch,
			groupID,
			subscriptionID,
			log.InputTokens,
			log.OutputTokens,
			log.CacheCreationTokens,
			log.CacheReadTokens,
			log.CacheCreation5mTokens,
			log.CacheCreation1hTokens,
			log.ImageOutputTokens,
			log.ImageOutputCost,
			log.ImageInputTokens,
			log.ImageInputCost,
			log.InputCost,
			log.OutputCost,
			log.CacheCreationCost,
			log.CacheReadCost,
			log.TotalCost,
			log.ActualCost,
			rateMultiplier,
			log.LongContextBillingApplied,
			log.AccountRateMultiplier,
			log.BillingType,
			requestType,
			log.Stream,
			log.OpenAIWSMode,
			duration,
			firstToken,
			userAgent,
			ipAddress,
			sessionID,
			log.NativeCompactionV2,
			log.ImageCount,
			imageSize,
			imageInputSize,
			imageOutputSize,
			imageSizeSource,
			imageSizeBreakdown,
			serviceTier,
			reasoningEffort,
			inboundEndpoint,
			upstreamEndpoint,
			log.CacheTTLOverridden,
			channelID,
			modelMappingChain,
			billingTier,
			billingMode,
			log.AccountStatsCost, // account_stats_cost
			mediaType,
			createdAt,
			nullString(log.RiskSourceKey),
			log.ObservedCacheReadTokens,
			log.ObservedCacheInputTokens,
		},
	}
}

func appendUsageStatsTimezoneArg(args []any) []any {
	out := make([]any, 0, len(args)+1)
	out = append(out, args...)
	out = append(out, usageStatsTimezoneName())
	return out
}

func usageStatsTimezoneName() string {
	name := timezone.Name()
	if name == "Local" || strings.TrimSpace(name) == "" {
		return "UTC"
	}
	return name
}

func usageLogBatchKey(requestID string, apiKeyID int64) string {
	return requestID + "\x1f" + strconv.FormatInt(apiKeyID, 10)
}

func sendUsageLogCreateResult(ch chan usageLogCreateResult, res usageLogCreateResult) {
	if ch == nil {
		return
	}
	select {
	case ch <- res:
	default:
	}
}

func (r *usageLogRepository) bestEffortRecentKey(requestID string, apiKeyID int64) (string, bool) {
	requestID = strings.TrimSpace(requestID)
	if requestID == "" || r == nil || r.bestEffortRecent == nil {
		return "", false
	}
	return usageLogBatchKey(requestID, apiKeyID), true
}

func (r *usageLogRepository) GetByID(ctx context.Context, id int64) (log *service.UsageLog, err error) {
	query := "SELECT " + usageLogSelectColumns + " FROM usage_logs WHERE id = $1"
	rows, err := r.sql.QueryContext(ctx, query, id)
	if err != nil {
		return nil, err
	}
	defer func() {
		// 保持主错误优先；仅在无错误时回传 Close 失败。
		// 同时清空返回值，避免误用不完整结果。
		if closeErr := rows.Close(); closeErr != nil && err == nil {
			err = closeErr
			log = nil
		}
	}()
	if !rows.Next() {
		if err = rows.Err(); err != nil {
			return nil, err
		}
		return nil, service.ErrUsageLogNotFound
	}
	log, err = scanUsageLog(rows)
	if err != nil {
		return nil, err
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	if log.ImageCount > 0 && log.AccountID > 0 && r.client != nil {
		if err = rows.Close(); err != nil {
			return nil, err
		}
		accounts, err := r.loadAccounts(ctx, []int64{log.AccountID})
		if err != nil {
			return nil, err
		}
		log.Account = accounts[log.AccountID]
	}
	return log, nil
}

func (r *usageLogRepository) ListByUser(ctx context.Context, userID int64, params pagination.PaginationParams) ([]service.UsageLog, *pagination.PaginationResult, error) {
	return r.listUsageLogsWithPagination(ctx, "WHERE user_id = $1", []any{userID}, params)
}

func (r *usageLogRepository) ListByAPIKey(ctx context.Context, apiKeyID int64, params pagination.PaginationParams) ([]service.UsageLog, *pagination.PaginationResult, error) {
	return r.listUsageLogsWithPagination(ctx, "WHERE api_key_id = $1", []any{apiKeyID}, params)
}

// UserStats 用户使用统计
type UserStats struct {
	TotalRequests   int64   `json:"total_requests"`
	TotalTokens     int64   `json:"total_tokens"`
	TotalCost       float64 `json:"total_cost"`
	InputTokens     int64   `json:"input_tokens"`
	OutputTokens    int64   `json:"output_tokens"`
	CacheReadTokens int64   `json:"cache_read_tokens"`
}

func (r *usageLogRepository) GetUserStats(ctx context.Context, userID int64, startTime, endTime time.Time) (*UserStats, error) {
	query := `
		SELECT
			COUNT(*) as total_requests,
			COALESCE(SUM(input_tokens + output_tokens + cache_creation_tokens + cache_read_tokens), 0) as total_tokens,
			` + usageLogAppliedActualCostExpr + ` as total_cost,
			COALESCE(SUM(input_tokens), 0) as input_tokens,
			COALESCE(SUM(output_tokens), 0) as output_tokens,
			COALESCE(SUM(cache_read_tokens), 0) as cache_read_tokens
		FROM usage_logs
		WHERE user_id = $1 AND created_at >= $2 AND created_at < $3
	`

	stats := &UserStats{}
	if err := scanSingleRow(
		ctx,
		r.sql,
		query,
		[]any{userID, startTime, endTime},
		&stats.TotalRequests,
		&stats.TotalTokens,
		&stats.TotalCost,
		&stats.InputTokens,
		&stats.OutputTokens,
		&stats.CacheReadTokens,
	); err != nil {
		return nil, err
	}
	return stats, nil
}

// DashboardStats 仪表盘统计
type DashboardStats = usagestats.DashboardStats

func (r *usageLogRepository) GetDashboardStats(ctx context.Context) (*DashboardStats, error) {
	stats := &DashboardStats{}
	now := timezone.Now()
	todayStart := timezone.Today()

	if err := r.fillDashboardEntityStats(ctx, stats, todayStart, now); err != nil {
		return nil, err
	}
	if err := r.fillDashboardUsageStatsAggregated(ctx, stats, todayStart, now); err != nil {
		return nil, err
	}

	rpm, tpm, err := r.getPerformanceStats(ctx, 0)
	if err != nil {
		return nil, err
	}
	stats.Rpm = rpm
	stats.Tpm = tpm

	return stats, nil
}

func (r *usageLogRepository) GetDashboardStatsWithRange(ctx context.Context, start, end time.Time) (*DashboardStats, error) {
	startUTC := start.UTC()
	endUTC := end.UTC()
	if !endUTC.After(startUTC) {
		return nil, errors.New("统计时间范围无效")
	}

	stats := &DashboardStats{}
	now := timezone.Now()
	todayStart := timezone.Today()

	if err := r.fillDashboardEntityStats(ctx, stats, todayStart, now); err != nil {
		return nil, err
	}
	if err := r.fillDashboardUsageStatsFromUsageLogs(ctx, stats, startUTC, endUTC, todayStart, now); err != nil {
		return nil, err
	}

	rpm, tpm, err := r.getPerformanceStats(ctx, 0)
	if err != nil {
		return nil, err
	}
	stats.Rpm = rpm
	stats.Tpm = tpm

	return stats, nil
}

func (r *usageLogRepository) fillDashboardEntityStats(ctx context.Context, stats *DashboardStats, todayUTC, now time.Time) error {
	userStatsQuery := `
		SELECT
			COUNT(*) as total_users,
			COUNT(CASE WHEN created_at >= $1 THEN 1 END) as today_new_users
		FROM users
		WHERE deleted_at IS NULL
	`
	if err := scanSingleRow(
		ctx,
		r.sql,
		userStatsQuery,
		[]any{todayUTC},
		&stats.TotalUsers,
		&stats.TodayNewUsers,
	); err != nil {
		return err
	}

	apiKeyStatsQuery := `
		SELECT
			COUNT(*) as total_api_keys,
			COUNT(CASE WHEN status = $1 THEN 1 END) as active_api_keys
		FROM api_keys
		WHERE deleted_at IS NULL
	`
	if err := scanSingleRow(
		ctx,
		r.sql,
		apiKeyStatsQuery,
		[]any{service.StatusActive},
		&stats.TotalAPIKeys,
		&stats.ActiveAPIKeys,
	); err != nil {
		return err
	}

	accountStatsQuery := `
		SELECT
			COUNT(*) as total_accounts,
			COUNT(CASE WHEN status = $1 AND schedulable = true THEN 1 END) as normal_accounts,
			COUNT(CASE WHEN status = $2 THEN 1 END) as error_accounts,
			COUNT(CASE WHEN rate_limited_at IS NOT NULL AND rate_limit_reset_at > $3 THEN 1 END) as ratelimit_accounts,
			COUNT(CASE WHEN overload_until IS NOT NULL AND overload_until > $4 THEN 1 END) as overload_accounts
		FROM accounts
		WHERE deleted_at IS NULL
	`
	if err := scanSingleRow(
		ctx,
		r.sql,
		accountStatsQuery,
		[]any{service.StatusActive, service.StatusError, now, now},
		&stats.TotalAccounts,
		&stats.NormalAccounts,
		&stats.ErrorAccounts,
		&stats.RateLimitAccounts,
		&stats.OverloadAccounts,
	); err != nil {
		return err
	}

	return nil
}

func (r *usageLogRepository) fillDashboardUsageStatsAggregated(ctx context.Context, stats *DashboardStats, todayUTC, now time.Time) error {
	totalStatsQuery := `
		SELECT
			COALESCE(SUM(total_requests), 0) as total_requests,
			COALESCE(SUM(input_tokens), 0) as total_input_tokens,
			COALESCE(SUM(output_tokens), 0) as total_output_tokens,
			COALESCE(SUM(cache_creation_tokens), 0) as total_cache_creation_tokens,
			COALESCE(SUM(cache_read_tokens), 0) as total_cache_read_tokens,
			COALESCE(SUM(total_cost), 0) as total_cost,
			` + usageDashboardActualCostExpr + ` as total_actual_cost,
			COALESCE(SUM(account_cost), 0) as total_account_cost,
			COALESCE(SUM(total_duration_ms), 0) as total_duration_ms
		FROM usage_dashboard_daily
	`
	var totalDurationMs int64
	if err := scanSingleRow(
		ctx,
		r.sql,
		totalStatsQuery,
		nil,
		&stats.TotalRequests,
		&stats.TotalInputTokens,
		&stats.TotalOutputTokens,
		&stats.TotalCacheCreationTokens,
		&stats.TotalCacheReadTokens,
		&stats.TotalCost,
		&stats.TotalActualCost,
		&stats.TotalAccountCost,
		&totalDurationMs,
	); err != nil {
		return err
	}
	stats.TotalTokens = stats.TotalInputTokens + stats.TotalOutputTokens + stats.TotalCacheCreationTokens + stats.TotalCacheReadTokens
	if stats.TotalRequests > 0 {
		stats.AverageDurationMs = float64(totalDurationMs) / float64(stats.TotalRequests)
	}

	todayStatsQuery := `
		SELECT
			total_requests as today_requests,
			input_tokens as today_input_tokens,
			output_tokens as today_output_tokens,
			cache_creation_tokens as today_cache_creation_tokens,
			cache_read_tokens as today_cache_read_tokens,
			total_cost as today_cost,
			actual_cost as today_actual_cost,
			account_cost as today_account_cost,
			active_users as active_users
		FROM usage_dashboard_daily
		WHERE bucket_date = $1::date
	`
	if err := scanSingleRow(
		ctx,
		r.sql,
		todayStatsQuery,
		[]any{todayUTC},
		&stats.TodayRequests,
		&stats.TodayInputTokens,
		&stats.TodayOutputTokens,
		&stats.TodayCacheCreationTokens,
		&stats.TodayCacheReadTokens,
		&stats.TodayCost,
		&stats.TodayActualCost,
		&stats.TodayAccountCost,
		&stats.ActiveUsers,
	); err != nil {
		if err != sql.ErrNoRows {
			return err
		}
	}
	stats.TodayTokens = stats.TodayInputTokens + stats.TodayOutputTokens + stats.TodayCacheCreationTokens + stats.TodayCacheReadTokens
	hourlyActiveQuery := `
		SELECT active_users
		FROM usage_dashboard_hourly
		WHERE bucket_start = $1
	`
	hourStart := now.In(timezone.Location()).Truncate(time.Hour)
	if err := scanSingleRow(ctx, r.sql, hourlyActiveQuery, []any{hourStart}, &stats.HourlyActiveUsers); err != nil {
		if err != sql.ErrNoRows {
			return err
		}
	}

	return nil
}

func (r *usageLogRepository) fillDashboardUsageStatsFromUsageLogs(ctx context.Context, stats *DashboardStats, startUTC, endUTC, todayUTC, now time.Time) error {
	todayEnd := todayUTC.Add(24 * time.Hour)
	combinedStatsQuery := `
		WITH scoped AS (
			SELECT
				created_at,
				input_tokens,
				output_tokens,
				cache_creation_tokens,
				cache_read_tokens,
				total_cost,
				actual_cost,
				COALESCE(account_stats_cost, total_cost) * COALESCE(account_rate_multiplier, 1) AS account_cost,
				COALESCE(duration_ms, 0) AS duration_ms
			FROM usage_logs
			WHERE created_at >= LEAST($1::timestamptz, $3::timestamptz)
				AND created_at < GREATEST($2::timestamptz, $4::timestamptz)
		)
		SELECT
			COUNT(*) FILTER (WHERE created_at >= $1::timestamptz AND created_at < $2::timestamptz) AS total_requests,
			COALESCE(SUM(input_tokens) FILTER (WHERE created_at >= $1::timestamptz AND created_at < $2::timestamptz), 0) AS total_input_tokens,
			COALESCE(SUM(output_tokens) FILTER (WHERE created_at >= $1::timestamptz AND created_at < $2::timestamptz), 0) AS total_output_tokens,
			COALESCE(SUM(cache_creation_tokens) FILTER (WHERE created_at >= $1::timestamptz AND created_at < $2::timestamptz), 0) AS total_cache_creation_tokens,
			COALESCE(SUM(cache_read_tokens) FILTER (WHERE created_at >= $1::timestamptz AND created_at < $2::timestamptz), 0) AS total_cache_read_tokens,
			COALESCE(SUM(total_cost) FILTER (WHERE created_at >= $1::timestamptz AND created_at < $2::timestamptz), 0) AS total_cost,
			COALESCE(SUM(CASE WHEN billing_status = 'applied' THEN actual_cost ELSE 0 END) FILTER (WHERE created_at >= $1::timestamptz AND created_at < $2::timestamptz), 0) AS total_actual_cost,
			COALESCE(SUM(account_cost) FILTER (WHERE created_at >= $1::timestamptz AND created_at < $2::timestamptz), 0) AS total_account_cost,
			COALESCE(SUM(duration_ms) FILTER (WHERE created_at >= $1::timestamptz AND created_at < $2::timestamptz), 0) AS total_duration_ms,
			COUNT(*) FILTER (WHERE created_at >= $3::timestamptz AND created_at < $4::timestamptz) AS today_requests,
			COALESCE(SUM(input_tokens) FILTER (WHERE created_at >= $3::timestamptz AND created_at < $4::timestamptz), 0) AS today_input_tokens,
			COALESCE(SUM(output_tokens) FILTER (WHERE created_at >= $3::timestamptz AND created_at < $4::timestamptz), 0) AS today_output_tokens,
			COALESCE(SUM(cache_creation_tokens) FILTER (WHERE created_at >= $3::timestamptz AND created_at < $4::timestamptz), 0) AS today_cache_creation_tokens,
			COALESCE(SUM(cache_read_tokens) FILTER (WHERE created_at >= $3::timestamptz AND created_at < $4::timestamptz), 0) AS today_cache_read_tokens,
			COALESCE(SUM(total_cost) FILTER (WHERE created_at >= $3::timestamptz AND created_at < $4::timestamptz), 0) AS today_cost,
			COALESCE(SUM(CASE WHEN billing_status = 'applied' THEN actual_cost ELSE 0 END) FILTER (WHERE created_at >= $3::timestamptz AND created_at < $4::timestamptz), 0) AS today_actual_cost,
			COALESCE(SUM(account_cost) FILTER (WHERE created_at >= $3::timestamptz AND created_at < $4::timestamptz), 0) AS today_account_cost
		FROM scoped
	`
	var totalDurationMs int64
	if err := scanSingleRow(
		ctx,
		r.sql,
		combinedStatsQuery,
		[]any{startUTC, endUTC, todayUTC, todayEnd},
		&stats.TotalRequests,
		&stats.TotalInputTokens,
		&stats.TotalOutputTokens,
		&stats.TotalCacheCreationTokens,
		&stats.TotalCacheReadTokens,
		&stats.TotalCost,
		&stats.TotalActualCost,
		&stats.TotalAccountCost,
		&totalDurationMs,
		&stats.TodayRequests,
		&stats.TodayInputTokens,
		&stats.TodayOutputTokens,
		&stats.TodayCacheCreationTokens,
		&stats.TodayCacheReadTokens,
		&stats.TodayCost,
		&stats.TodayActualCost,
		&stats.TodayAccountCost,
	); err != nil {
		return err
	}
	stats.TotalTokens = stats.TotalInputTokens + stats.TotalOutputTokens + stats.TotalCacheCreationTokens + stats.TotalCacheReadTokens
	if stats.TotalRequests > 0 {
		stats.AverageDurationMs = float64(totalDurationMs) / float64(stats.TotalRequests)
	}

	stats.TodayTokens = stats.TodayInputTokens + stats.TodayOutputTokens + stats.TodayCacheCreationTokens + stats.TodayCacheReadTokens

	hourStart := now.UTC().Truncate(time.Hour)
	hourEnd := hourStart.Add(time.Hour)
	activeUsersQuery := `
		WITH scoped AS (
			SELECT user_id, created_at
			FROM usage_logs
			WHERE created_at >= LEAST($1::timestamptz, $3::timestamptz)
				AND created_at < GREATEST($2::timestamptz, $4::timestamptz)
		)
		SELECT
			COUNT(DISTINCT CASE WHEN created_at >= $1::timestamptz AND created_at < $2::timestamptz THEN user_id END) AS active_users,
			COUNT(DISTINCT CASE WHEN created_at >= $3::timestamptz AND created_at < $4::timestamptz THEN user_id END) AS hourly_active_users
		FROM scoped
	`
	if err := scanSingleRow(ctx, r.sql, activeUsersQuery, []any{todayUTC, todayEnd, hourStart, hourEnd}, &stats.ActiveUsers, &stats.HourlyActiveUsers); err != nil {
		return err
	}

	return nil
}

func (r *usageLogRepository) ListByAccount(ctx context.Context, accountID int64, params pagination.PaginationParams) ([]service.UsageLog, *pagination.PaginationResult, error) {
	return r.listUsageLogsWithPagination(ctx, "WHERE account_id = $1", []any{accountID}, params)
}

func (r *usageLogRepository) ListByUserAndTimeRange(ctx context.Context, userID int64, startTime, endTime time.Time) ([]service.UsageLog, *pagination.PaginationResult, error) {
	query := "SELECT " + usageLogSelectColumns + " FROM usage_logs WHERE user_id = $1 AND created_at >= $2 AND created_at < $3 ORDER BY id DESC LIMIT 10000"
	logs, err := r.queryUsageLogs(ctx, query, userID, startTime, endTime)
	return logs, nil, err
}

// GetUserStatsAggregated returns aggregated usage statistics for a user using database-level aggregation
func (r *usageLogRepository) GetUserStatsAggregated(ctx context.Context, userID int64, startTime, endTime time.Time) (*usagestats.UsageStats, error) {
	query := `
		SELECT
			COUNT(*) as total_requests,
			COALESCE(SUM(input_tokens), 0) as total_input_tokens,
			COALESCE(SUM(output_tokens), 0) as total_output_tokens,
			COALESCE(SUM(cache_creation_tokens + cache_read_tokens), 0) as total_cache_tokens,
			COALESCE(SUM(cache_creation_tokens), 0) as total_cache_creation_tokens,
			COALESCE(SUM(cache_read_tokens), 0) as total_cache_read_tokens,
			COALESCE(SUM(total_cost), 0) as total_cost,
			` + usageLogAppliedActualCostExpr + ` as total_actual_cost,
			COALESCE(AVG(COALESCE(duration_ms, 0)), 0) as avg_duration_ms
		FROM usage_logs
		WHERE user_id = $1 AND created_at >= $2 AND created_at < $3
	`

	var stats usagestats.UsageStats
	if err := scanSingleRow(
		ctx,
		r.sql,
		query,
		[]any{userID, startTime, endTime},
		&stats.TotalRequests,
		&stats.TotalInputTokens,
		&stats.TotalOutputTokens,
		&stats.TotalCacheTokens,
		&stats.TotalCacheCreationTokens,
		&stats.TotalCacheReadTokens,
		&stats.TotalCost,
		&stats.TotalActualCost,
		&stats.AverageDurationMs,
	); err != nil {
		return nil, err
	}
	stats.TotalTokens = stats.TotalInputTokens + stats.TotalOutputTokens + stats.TotalCacheTokens
	return &stats, nil
}

// GetAPIKeyStatsAggregated returns aggregated usage statistics for an API key using database-level aggregation
func (r *usageLogRepository) GetAPIKeyStatsAggregated(ctx context.Context, apiKeyID int64, startTime, endTime time.Time) (*usagestats.UsageStats, error) {
	query := `
		SELECT
			COUNT(*) as total_requests,
			COALESCE(SUM(input_tokens), 0) as total_input_tokens,
			COALESCE(SUM(output_tokens), 0) as total_output_tokens,
			COALESCE(SUM(cache_creation_tokens + cache_read_tokens), 0) as total_cache_tokens,
			COALESCE(SUM(cache_creation_tokens), 0) as total_cache_creation_tokens,
			COALESCE(SUM(cache_read_tokens), 0) as total_cache_read_tokens,
			COALESCE(SUM(total_cost), 0) as total_cost,
			` + usageLogAppliedActualCostExpr + ` as total_actual_cost,
			COALESCE(AVG(COALESCE(duration_ms, 0)), 0) as avg_duration_ms
		FROM usage_logs
		WHERE api_key_id = $1 AND created_at >= $2 AND created_at < $3
	`

	var stats usagestats.UsageStats
	if err := scanSingleRow(
		ctx,
		r.sql,
		query,
		[]any{apiKeyID, startTime, endTime},
		&stats.TotalRequests,
		&stats.TotalInputTokens,
		&stats.TotalOutputTokens,
		&stats.TotalCacheTokens,
		&stats.TotalCacheCreationTokens,
		&stats.TotalCacheReadTokens,
		&stats.TotalCost,
		&stats.TotalActualCost,
		&stats.AverageDurationMs,
	); err != nil {
		return nil, err
	}
	stats.TotalTokens = stats.TotalInputTokens + stats.TotalOutputTokens + stats.TotalCacheTokens
	return &stats, nil
}

// GetAccountStatsAggregated 使用 SQL 聚合统计账号使用数据
//
// 性能优化说明：
// 原实现先查询所有日志记录，再在应用层循环计算统计值：
// 1. 需要传输大量数据到应用层
// 2. 应用层循环计算增加 CPU 和内存开销
//
// 新实现使用 SQL 聚合函数：
// 1. 在数据库层完成 COUNT/SUM/AVG 计算
// 2. 只返回单行聚合结果，大幅减少数据传输量
// 3. 利用数据库索引优化聚合查询性能
func (r *usageLogRepository) GetAccountStatsAggregated(ctx context.Context, accountID int64, startTime, endTime time.Time) (*usagestats.UsageStats, error) {
	query := `
		SELECT
			COUNT(*) as total_requests,
			COALESCE(SUM(input_tokens), 0) as total_input_tokens,
			COALESCE(SUM(output_tokens), 0) as total_output_tokens,
			COALESCE(SUM(cache_creation_tokens + cache_read_tokens), 0) as total_cache_tokens,
			COALESCE(SUM(cache_creation_tokens), 0) as total_cache_creation_tokens,
			COALESCE(SUM(cache_read_tokens), 0) as total_cache_read_tokens,
			COALESCE(SUM(total_cost), 0) as total_cost,
			` + usageLogAppliedActualCostExpr + ` as total_actual_cost,
			COALESCE(AVG(COALESCE(duration_ms, 0)), 0) as avg_duration_ms
		FROM usage_logs
		WHERE account_id = $1 AND created_at >= $2 AND created_at < $3
	`

	var stats usagestats.UsageStats
	if err := scanSingleRow(
		ctx,
		r.sql,
		query,
		[]any{accountID, startTime, endTime},
		&stats.TotalRequests,
		&stats.TotalInputTokens,
		&stats.TotalOutputTokens,
		&stats.TotalCacheTokens,
		&stats.TotalCacheCreationTokens,
		&stats.TotalCacheReadTokens,
		&stats.TotalCost,
		&stats.TotalActualCost,
		&stats.AverageDurationMs,
	); err != nil {
		return nil, err
	}
	stats.TotalTokens = stats.TotalInputTokens + stats.TotalOutputTokens + stats.TotalCacheTokens
	return &stats, nil
}

// GetModelStatsAggregated 使用 SQL 聚合统计模型使用数据
// 性能优化：数据库层聚合计算，避免应用层循环统计
func (r *usageLogRepository) GetModelStatsAggregated(ctx context.Context, modelName string, startTime, endTime time.Time) (*usagestats.UsageStats, error) {
	query := fmt.Sprintf(`
		SELECT
			COUNT(*) as total_requests,
			COALESCE(SUM(input_tokens), 0) as total_input_tokens,
			COALESCE(SUM(output_tokens), 0) as total_output_tokens,
			COALESCE(SUM(cache_creation_tokens + cache_read_tokens), 0) as total_cache_tokens,
			COALESCE(SUM(cache_creation_tokens), 0) as total_cache_creation_tokens,
			COALESCE(SUM(cache_read_tokens), 0) as total_cache_read_tokens,
			COALESCE(SUM(total_cost), 0) as total_cost,
			`+usageLogAppliedActualCostExpr+` as total_actual_cost,
			COALESCE(AVG(COALESCE(duration_ms, 0)), 0) as avg_duration_ms
		FROM usage_logs
		WHERE %s = $1 AND created_at >= $2 AND created_at < $3
	`, rawUsageLogModelColumn)

	var stats usagestats.UsageStats
	if err := scanSingleRow(
		ctx,
		r.sql,
		query,
		[]any{modelName, startTime, endTime},
		&stats.TotalRequests,
		&stats.TotalInputTokens,
		&stats.TotalOutputTokens,
		&stats.TotalCacheTokens,
		&stats.TotalCacheCreationTokens,
		&stats.TotalCacheReadTokens,
		&stats.TotalCost,
		&stats.TotalActualCost,
		&stats.AverageDurationMs,
	); err != nil {
		return nil, err
	}
	stats.TotalTokens = stats.TotalInputTokens + stats.TotalOutputTokens + stats.TotalCacheTokens
	return &stats, nil
}

// GetDailyStatsAggregated 使用 SQL 聚合统计用户的每日使用数据
// 性能优化：使用 GROUP BY 在数据库层按日期分组聚合，避免应用层循环分组统计
func (r *usageLogRepository) GetDailyStatsAggregated(ctx context.Context, userID int64, startTime, endTime time.Time) (result []map[string]any, err error) {
	tzName := resolveUsageStatsTimezone()
	query := `
		SELECT
			-- 使用应用时区分组，避免数据库会话时区导致日边界偏移。
			TO_CHAR(created_at AT TIME ZONE $4, 'YYYY-MM-DD') as date,
			COUNT(*) as total_requests,
			COALESCE(SUM(input_tokens), 0) as total_input_tokens,
			COALESCE(SUM(output_tokens), 0) as total_output_tokens,
			COALESCE(SUM(cache_creation_tokens + cache_read_tokens), 0) as total_cache_tokens,
			COALESCE(SUM(total_cost), 0) as total_cost,
			` + usageLogAppliedActualCostExpr + ` as total_actual_cost,
			COALESCE(AVG(COALESCE(duration_ms, 0)), 0) as avg_duration_ms
		FROM usage_logs
		WHERE user_id = $1 AND created_at >= $2 AND created_at < $3
		GROUP BY 1
		ORDER BY 1
	`

	rows, err := r.sql.QueryContext(ctx, query, userID, startTime, endTime, tzName)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil && err == nil {
			err = closeErr
			result = nil
		}
	}()

	result = make([]map[string]any, 0)
	for rows.Next() {
		var (
			date              string
			totalRequests     int64
			totalInputTokens  int64
			totalOutputTokens int64
			totalCacheTokens  int64
			totalCost         float64
			totalActualCost   float64
			avgDurationMs     float64
		)
		if err = rows.Scan(
			&date,
			&totalRequests,
			&totalInputTokens,
			&totalOutputTokens,
			&totalCacheTokens,
			&totalCost,
			&totalActualCost,
			&avgDurationMs,
		); err != nil {
			return nil, err
		}
		result = append(result, map[string]any{
			"date":                date,
			"total_requests":      totalRequests,
			"total_input_tokens":  totalInputTokens,
			"total_output_tokens": totalOutputTokens,
			"total_cache_tokens":  totalCacheTokens,
			"total_tokens":        totalInputTokens + totalOutputTokens + totalCacheTokens,
			"total_cost":          totalCost,
			"total_actual_cost":   totalActualCost,
			"average_duration_ms": avgDurationMs,
		})
	}

	if err = rows.Err(); err != nil {
		return nil, err
	}

	return result, nil
}

// resolveUsageStatsTimezone 获取用于 SQL 分组的时区名称。
// 优先使用应用初始化的时区，其次尝试读取 TZ 环境变量，最后回落为 UTC。
func resolveUsageStatsTimezone() string {
	tzName := timezone.Name()
	if tzName != "" && tzName != "Local" {
		return tzName
	}
	if envTZ := strings.TrimSpace(os.Getenv("TZ")); envTZ != "" {
		return envTZ
	}
	return "UTC"
}

func (r *usageLogRepository) ListByAPIKeyAndTimeRange(ctx context.Context, apiKeyID int64, startTime, endTime time.Time) ([]service.UsageLog, *pagination.PaginationResult, error) {
	query := "SELECT " + usageLogSelectColumns + " FROM usage_logs WHERE api_key_id = $1 AND created_at >= $2 AND created_at < $3 ORDER BY id DESC LIMIT 10000"
	logs, err := r.queryUsageLogs(ctx, query, apiKeyID, startTime, endTime)
	return logs, nil, err
}

func (r *usageLogRepository) ListByAccountAndTimeRange(ctx context.Context, accountID int64, startTime, endTime time.Time) ([]service.UsageLog, *pagination.PaginationResult, error) {
	query := "SELECT " + usageLogSelectColumns + " FROM usage_logs WHERE account_id = $1 AND created_at >= $2 AND created_at < $3 ORDER BY id DESC LIMIT 10000"
	logs, err := r.queryUsageLogs(ctx, query, accountID, startTime, endTime)
	return logs, nil, err
}

func (r *usageLogRepository) ListByModelAndTimeRange(ctx context.Context, modelName string, startTime, endTime time.Time) ([]service.UsageLog, *pagination.PaginationResult, error) {
	query := fmt.Sprintf("SELECT %s FROM usage_logs WHERE %s = $1 AND created_at >= $2 AND created_at < $3 ORDER BY id DESC LIMIT 10000", usageLogSelectColumns, rawUsageLogModelColumn)
	logs, err := r.queryUsageLogs(ctx, query, modelName, startTime, endTime)
	return logs, nil, err
}

func (r *usageLogRepository) Delete(ctx context.Context, id int64) error {
	_, err := r.sql.ExecContext(ctx, "DELETE FROM usage_logs WHERE id = $1", id)
	return err
}

// GetAccountTodayStats 获取账号今日统计
func (r *usageLogRepository) GetAccountTodayStats(ctx context.Context, accountID int64) (*usagestats.AccountStats, error) {
	today := timezone.Today()

	query := `
		SELECT
			COUNT(*) as requests,
			COALESCE(SUM(input_tokens + output_tokens + cache_creation_tokens + cache_read_tokens), 0) as tokens,
			COALESCE(SUM(COALESCE(account_stats_cost, total_cost) * COALESCE(account_rate_multiplier, 1)), 0) as cost,
			COALESCE(SUM(total_cost), 0) as standard_cost,
			` + usageLogAppliedActualCostExpr + ` as user_cost
		FROM usage_logs
		WHERE account_id = $1 AND created_at >= $2
	`

	stats := &usagestats.AccountStats{}
	if err := scanSingleRow(
		ctx,
		r.sql,
		query,
		[]any{accountID, today},
		&stats.Requests,
		&stats.Tokens,
		&stats.Cost,
		&stats.StandardCost,
		&stats.UserCost,
	); err != nil {
		return nil, err
	}
	return stats, nil
}

// GetAccountWindowStats 获取账号时间窗口内的统计
func (r *usageLogRepository) GetAccountWindowStats(ctx context.Context, accountID int64, startTime time.Time) (*usagestats.AccountStats, error) {
	query := `
		SELECT
			COUNT(*) as requests,
			COALESCE(SUM(input_tokens + output_tokens + cache_creation_tokens + cache_read_tokens), 0) as tokens,
			COALESCE(SUM(COALESCE(account_stats_cost, total_cost) * COALESCE(account_rate_multiplier, 1)), 0) as cost,
			COALESCE(SUM(total_cost), 0) as standard_cost,
			` + usageLogAppliedActualCostExpr + ` as user_cost
		FROM usage_logs
		WHERE account_id = $1 AND created_at >= $2
	`

	stats := &usagestats.AccountStats{}
	if err := scanSingleRow(
		ctx,
		r.sql,
		query,
		[]any{accountID, startTime},
		&stats.Requests,
		&stats.Tokens,
		&stats.Cost,
		&stats.StandardCost,
		&stats.UserCost,
	); err != nil {
		return nil, err
	}
	return stats, nil
}

// GetAccountWindowStatsBatch 批量获取同一窗口起点下多个账号的统计数据。
// 返回 map[accountID]*AccountStats，未命中的账号会返回零值统计，便于上层直接复用。
func (r *usageLogRepository) GetAccountWindowStatsBatch(ctx context.Context, accountIDs []int64, startTime time.Time) (map[int64]*usagestats.AccountStats, error) {
	result := make(map[int64]*usagestats.AccountStats, len(accountIDs))
	if len(accountIDs) == 0 {
		return result, nil
	}

	query := `
		SELECT
			account_id,
			COUNT(*) as requests,
			COALESCE(SUM(input_tokens + output_tokens + cache_creation_tokens + cache_read_tokens), 0) as tokens,
			COALESCE(SUM(COALESCE(account_stats_cost, total_cost) * COALESCE(account_rate_multiplier, 1)), 0) as cost,
			COALESCE(SUM(total_cost), 0) as standard_cost,
			` + usageLogAppliedActualCostExpr + ` as user_cost
		FROM usage_logs
		WHERE account_id = ANY($1) AND created_at >= $2
		GROUP BY account_id
	`
	rows, err := r.sql.QueryContext(ctx, query, pq.Array(accountIDs), startTime)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		var accountID int64
		stats := &usagestats.AccountStats{}
		if err := rows.Scan(
			&accountID,
			&stats.Requests,
			&stats.Tokens,
			&stats.Cost,
			&stats.StandardCost,
			&stats.UserCost,
		); err != nil {
			return nil, err
		}
		result[accountID] = stats
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	for _, accountID := range accountIDs {
		if _, ok := result[accountID]; !ok {
			result[accountID] = &usagestats.AccountStats{}
		}
	}
	return result, nil
}

// GetGeminiUsageTotalsBatch 批量聚合 Gemini 账号在窗口内的 Pro/Flash 请求与用量。
// 模型分类规则与 service.geminiModelClassFromName 一致：model 包含 flash/lite 视为 flash，其余视为 pro。
func (r *usageLogRepository) GetGeminiUsageTotalsBatch(ctx context.Context, accountIDs []int64, startTime, endTime time.Time) (map[int64]service.GeminiUsageTotals, error) {
	result := make(map[int64]service.GeminiUsageTotals, len(accountIDs))
	if len(accountIDs) == 0 {
		return result, nil
	}

	query := `
		SELECT
			account_id,
			COALESCE(SUM(CASE WHEN LOWER(COALESCE(model, '')) LIKE '%flash%' OR LOWER(COALESCE(model, '')) LIKE '%lite%' THEN 1 ELSE 0 END), 0) AS flash_requests,
			COALESCE(SUM(CASE WHEN LOWER(COALESCE(model, '')) LIKE '%flash%' OR LOWER(COALESCE(model, '')) LIKE '%lite%' THEN 0 ELSE 1 END), 0) AS pro_requests,
			COALESCE(SUM(CASE WHEN LOWER(COALESCE(model, '')) LIKE '%flash%' OR LOWER(COALESCE(model, '')) LIKE '%lite%' THEN (input_tokens + output_tokens + cache_creation_tokens + cache_read_tokens) ELSE 0 END), 0) AS flash_tokens,
			COALESCE(SUM(CASE WHEN LOWER(COALESCE(model, '')) LIKE '%flash%' OR LOWER(COALESCE(model, '')) LIKE '%lite%' THEN 0 ELSE (input_tokens + output_tokens + cache_creation_tokens + cache_read_tokens) END), 0) AS pro_tokens,
			COALESCE(SUM(CASE WHEN LOWER(COALESCE(model, '')) LIKE '%flash%' OR LOWER(COALESCE(model, '')) LIKE '%lite%' THEN ` + usageLogAccountCostPerRequestExpr + ` ELSE 0 END), 0) AS flash_cost,
			COALESCE(SUM(CASE WHEN LOWER(COALESCE(model, '')) LIKE '%flash%' OR LOWER(COALESCE(model, '')) LIKE '%lite%' THEN 0 ELSE ` + usageLogAccountCostPerRequestExpr + ` END), 0) AS pro_cost
		FROM usage_logs
		WHERE account_id = ANY($1) AND created_at >= $2 AND created_at < $3
		GROUP BY account_id
	`
	rows, err := r.sql.QueryContext(ctx, query, pq.Array(accountIDs), startTime, endTime)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		var accountID int64
		var totals service.GeminiUsageTotals
		if err := rows.Scan(
			&accountID,
			&totals.FlashRequests,
			&totals.ProRequests,
			&totals.FlashTokens,
			&totals.ProTokens,
			&totals.FlashCost,
			&totals.ProCost,
		); err != nil {
			return nil, err
		}
		result[accountID] = totals
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	for _, accountID := range accountIDs {
		if _, ok := result[accountID]; !ok {
			result[accountID] = service.GeminiUsageTotals{}
		}
	}
	return result, nil
}

// TrendDataPoint represents a single point in trend data
type TrendDataPoint = usagestats.TrendDataPoint

// ModelStat represents usage statistics for a single model
type ModelStat = usagestats.ModelStat

// UserUsageTrendPoint represents user usage trend data point
type UserUsageTrendPoint = usagestats.UserUsageTrendPoint

// UserSpendingRankingItem represents a user spending ranking row.
type UserSpendingRankingItem = usagestats.UserSpendingRankingItem
type UserSpendingRankingResponse = usagestats.UserSpendingRankingResponse
type UserLeaderboardItem = usagestats.UserLeaderboardItem
type UserLeaderboardDailyChampion = usagestats.UserLeaderboardDailyChampion
type UserLeaderboardModelItem = usagestats.UserLeaderboardModelItem
type UserLeaderboardResponse = usagestats.UserLeaderboardResponse
type UserLeaderboardBadgeLeaders = usagestats.UserLeaderboardBadgeLeaders

// APIKeyUsageTrendPoint represents API key usage trend data point
type APIKeyUsageTrendPoint = usagestats.APIKeyUsageTrendPoint

// GetAPIKeyUsageTrend returns usage trend data grouped by API key and date
func (r *usageLogRepository) GetAPIKeyUsageTrend(ctx context.Context, startTime, endTime time.Time, granularity string, limit int) (results []APIKeyUsageTrendPoint, err error) {
	dateFormat := safeDateFormat(granularity)

	query := fmt.Sprintf(`
		WITH top_keys AS (
			SELECT api_key_id
			FROM usage_logs
			WHERE created_at >= $1 AND created_at < $2
			GROUP BY api_key_id
			ORDER BY SUM(input_tokens + output_tokens + cache_creation_tokens + cache_read_tokens) DESC
			LIMIT $3
		)
		SELECT
			TO_CHAR(u.created_at, '%s') as date,
			u.api_key_id,
			COALESCE(k.name, '') as key_name,
			COUNT(*) as requests,
			COALESCE(SUM(u.input_tokens + u.output_tokens + u.cache_creation_tokens + u.cache_read_tokens), 0) as tokens
		FROM usage_logs u
		LEFT JOIN api_keys k ON u.api_key_id = k.id
		WHERE u.api_key_id IN (SELECT api_key_id FROM top_keys)
		  AND u.created_at >= $4 AND u.created_at < $5
		GROUP BY date, u.api_key_id, k.name
		ORDER BY date ASC, tokens DESC
	`, dateFormat)

	rows, err := r.sql.QueryContext(ctx, query, startTime, endTime, limit, startTime, endTime)
	if err != nil {
		return nil, err
	}
	defer func() {
		// 保持主错误优先；仅在无错误时回传 Close 失败。
		// 同时清空返回值，避免误用不完整结果。
		if closeErr := rows.Close(); closeErr != nil && err == nil {
			err = closeErr
			results = nil
		}
	}()

	results = make([]APIKeyUsageTrendPoint, 0)
	for rows.Next() {
		var row APIKeyUsageTrendPoint
		if err = rows.Scan(&row.Date, &row.APIKeyID, &row.KeyName, &row.Requests, &row.Tokens); err != nil {
			return nil, err
		}
		results = append(results, row)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}

	return results, nil
}

// GetUserUsageTrend returns usage trend data grouped by user and date
func (r *usageLogRepository) GetUserUsageTrend(ctx context.Context, startTime, endTime time.Time, granularity string, limit int) (results []UserUsageTrendPoint, err error) {
	dateFormat := safeDateFormat(granularity)

	query := fmt.Sprintf(`
		WITH top_users AS (
			SELECT user_id
			FROM usage_logs
			WHERE created_at >= $1 AND created_at < $2
			GROUP BY user_id
			ORDER BY SUM(input_tokens + output_tokens + cache_creation_tokens + cache_read_tokens) DESC
			LIMIT $3
		)
		SELECT
			TO_CHAR(u.created_at, '%s') as date,
			u.user_id,
			COALESCE(us.email, '') as email,
			COALESCE(us.username, '') as username,
			COUNT(*) as requests,
			COALESCE(SUM(u.input_tokens + u.output_tokens + u.cache_creation_tokens + u.cache_read_tokens), 0) as tokens,
			COALESCE(SUM(u.total_cost), 0) as cost,
				COALESCE(SUM(CASE WHEN u.billing_status = 'applied' THEN u.actual_cost ELSE 0 END), 0) as actual_cost
		FROM usage_logs u
		LEFT JOIN users us ON u.user_id = us.id
		WHERE u.user_id IN (SELECT user_id FROM top_users)
		  AND u.created_at >= $4 AND u.created_at < $5
		GROUP BY date, u.user_id, us.email, us.username
		ORDER BY date ASC, tokens DESC
	`, dateFormat)

	rows, err := r.sql.QueryContext(ctx, query, startTime, endTime, limit, startTime, endTime)
	if err != nil {
		return nil, err
	}
	defer func() {
		// 保持主错误优先；仅在无错误时回传 Close 失败。
		// 同时清空返回值，避免误用不完整结果。
		if closeErr := rows.Close(); closeErr != nil && err == nil {
			err = closeErr
			results = nil
		}
	}()

	results = make([]UserUsageTrendPoint, 0)
	for rows.Next() {
		var row UserUsageTrendPoint
		if err = rows.Scan(&row.Date, &row.UserID, &row.Email, &row.Username, &row.Requests, &row.Tokens, &row.Cost, &row.ActualCost); err != nil {
			return nil, err
		}
		results = append(results, row)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}

	return results, nil
}

// GetUserSpendingRanking returns user spending ranking aggregated within the time range.
func (r *usageLogRepository) GetUserSpendingRanking(ctx context.Context, startTime, endTime time.Time, limit int) (result *UserSpendingRankingResponse, err error) {
	if limit <= 0 {
		limit = 12
	}

	query := `
		WITH user_spend AS (
			SELECT
				u.user_id,
				COALESCE(us.email, '') as email,
				COALESCE(us.username, '') as username,
				COALESCE(SUM(CASE WHEN u.billing_status = 'applied' THEN u.actual_cost ELSE 0 END), 0) as actual_cost,
				COUNT(*) as requests,
				COALESCE(SUM(u.input_tokens + u.output_tokens + u.cache_creation_tokens + u.cache_read_tokens), 0) as tokens
			FROM usage_logs u
			LEFT JOIN users us ON u.user_id = us.id
			WHERE u.created_at >= $1 AND u.created_at < $2
			GROUP BY u.user_id, us.email, us.username
		),
		ranked AS (
			SELECT
				user_id,
				email,
				username,
				actual_cost,
				requests,
				tokens,
				COALESCE(SUM(actual_cost) OVER (), 0) as total_actual_cost,
				COALESCE(SUM(requests) OVER (), 0) as total_requests,
				COALESCE(SUM(tokens) OVER (), 0) as total_tokens
			FROM user_spend
			ORDER BY actual_cost DESC, tokens DESC, user_id ASC
			LIMIT $3
		)
		SELECT
			user_id,
			email,
			username,
			actual_cost,
			requests,
			tokens,
			total_actual_cost,
			total_requests,
			total_tokens
		FROM ranked
		ORDER BY actual_cost DESC, tokens DESC, user_id ASC
	`

	rows, err := r.sql.QueryContext(ctx, query, startTime, endTime, limit)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil && err == nil {
			err = closeErr
			result = nil
		}
	}()

	ranking := make([]UserSpendingRankingItem, 0)
	totalActualCost := 0.0
	totalRequests := int64(0)
	totalTokens := int64(0)
	for rows.Next() {
		var row UserSpendingRankingItem
		if err = rows.Scan(&row.UserID, &row.Email, &row.Username, &row.ActualCost, &row.Requests, &row.Tokens, &totalActualCost, &totalRequests, &totalTokens); err != nil {
			return nil, err
		}
		ranking = append(ranking, row)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}

	return &UserSpendingRankingResponse{
		Ranking:         ranking,
		TotalActualCost: totalActualCost,
		TotalRequests:   totalRequests,
		TotalTokens:     totalTokens,
	}, nil
}

// UserDashboardStats 用户仪表盘统计
type UserDashboardStats = usagestats.UserDashboardStats

// GetUserLeaderboard returns user-visible leaderboard rows and keeps the current
// user's entry available even when it falls outside the requested top limit.
func (r *usageLogRepository) GetUserLeaderboard(ctx context.Context, startTime, endTime time.Time, limit int, currentUserID int64) (result *UserLeaderboardResponse, err error) {
	if limit <= 0 {
		limit = 10
	}
	if shouldUseDailyStatsUserLeaderboard(startTime, endTime) {
		return r.getUserLeaderboardFromDailyStats(ctx, startTime, endTime, limit, currentUserID)
	}

	conditions := []string{"COALESCE(us.exclude_from_leaderboard, false) = false"}
	previousConditions := make([]string, 0, 3)
	args := make([]any, 0, 6)
	if !startTime.IsZero() {
		args = append(args, startTime)
		conditions = append(conditions, fmt.Sprintf("u.created_at >= $%d", len(args)))
	}
	if !endTime.IsZero() {
		args = append(args, endTime)
		conditions = append(conditions, fmt.Sprintf("u.created_at < $%d", len(args)))
	}

	whereClause := ""
	if len(conditions) > 0 {
		whereClause = "WHERE " + strings.Join(conditions, " AND ")
	}

	previousWhereClause := "WHERE false"
	rankNewExpr := "false"
	if !startTime.IsZero() && !endTime.IsZero() && endTime.After(startTime) {
		window := endTime.Sub(startTime)
		previousStart := startTime.Add(-window)
		args = append(args, previousStart)
		previousConditions = append(previousConditions, "COALESCE(previous_user.exclude_from_leaderboard, false) = false")
		previousConditions = append(previousConditions, fmt.Sprintf("previous_usage.created_at >= $%d", len(args)))
		args = append(args, startTime)
		previousConditions = append(previousConditions, fmt.Sprintf("previous_usage.created_at < $%d", len(args)))
		previousWhereClause = "WHERE " + strings.Join(previousConditions, " AND ")
		rankNewExpr = "EXISTS (SELECT 1 FROM previous_user_spend) AND previous_ranked.previous_rank IS NULL"
	}

	limitArg := len(args) + 1
	currentUserArg := len(args) + 2
	query := fmt.Sprintf(`
		WITH user_spend AS (
			SELECT
				u.user_id,
				COALESCE(us.username, '') as username,
				COALESCE(us.email, '') as email,
				COALESCE(ua.url, '') as avatar_url,
				COALESCE(us.balance, 0) as balance,
				COALESCE(SUM(CASE WHEN u.billing_status = 'applied' THEN u.actual_cost ELSE 0 END), 0) as actual_cost,
				COUNT(*) as requests,
				COALESCE(SUM(u.input_tokens), 0) as input_tokens,
				COALESCE(SUM(u.output_tokens), 0) as output_tokens,
				COALESCE(SUM(u.cache_creation_tokens), 0) as cache_creation_tokens,
				COALESCE(SUM(u.cache_read_tokens), 0) as cache_read_tokens,
				COALESCE(SUM(u.input_tokens + u.output_tokens + u.cache_creation_tokens + u.cache_read_tokens), 0) as tokens
			FROM usage_logs u
			LEFT JOIN users us ON u.user_id = us.id
			LEFT JOIN user_avatars ua ON u.user_id = ua.user_id
			%s
			GROUP BY u.user_id, us.username, us.email, us.balance, ua.url
		),
		previous_user_spend AS (
			SELECT
				previous_usage.user_id,
				COALESCE(SUM(CASE WHEN previous_usage.billing_status = 'applied' THEN previous_usage.actual_cost ELSE 0 END), 0) as previous_actual_cost,
				COUNT(*) as previous_requests,
				COALESCE(SUM(previous_usage.input_tokens + previous_usage.output_tokens + previous_usage.cache_creation_tokens + previous_usage.cache_read_tokens), 0) as previous_tokens
			FROM usage_logs previous_usage
			LEFT JOIN users previous_user ON previous_usage.user_id = previous_user.id
			%s
			GROUP BY previous_usage.user_id
		),
		previous_ranked AS (
			SELECT
				ROW_NUMBER() OVER (ORDER BY previous_tokens DESC, previous_actual_cost DESC, user_id ASC) as previous_rank,
				user_id,
				previous_tokens
			FROM previous_user_spend
		),
		current_ranked AS (
			SELECT
				ROW_NUMBER() OVER (ORDER BY tokens DESC, actual_cost DESC, user_id ASC) as rank,
				user_id,
				username,
				email,
				avatar_url,
				balance,
				actual_cost,
				requests,
				input_tokens,
				output_tokens,
				cache_creation_tokens,
				cache_read_tokens,
				tokens,
				CASE WHEN tokens > 0 THEN actual_cost * 1000000.0 / tokens ELSE 0 END as cost_per_1m_tokens,
				COALESCE(SUM(actual_cost) OVER (), 0) as total_actual_cost,
				COALESCE(SUM(requests) OVER (), 0) as total_requests,
				COALESCE(SUM(tokens) OVER (), 0) as total_tokens
			FROM user_spend
		),
		ranked AS (
			SELECT
				current_ranked.*,
				CASE
					WHEN previous_ranked.previous_rank IS NULL THEN NULL
					ELSE previous_ranked.previous_rank - current_ranked.rank
				END as rank_change,
				%s as rank_new,
				previous_ranked.previous_tokens
			FROM current_ranked
			LEFT JOIN previous_ranked ON previous_ranked.user_id = current_ranked.user_id
		),
		selected AS (
			SELECT *
			FROM ranked
			WHERE rank <= $%d OR user_id = $%d
		)
		SELECT
			rank,
			user_id,
			username,
			email,
			NULLIF(avatar_url, '') as avatar_url,
			balance,
			actual_cost,
			requests,
			input_tokens,
			output_tokens,
			cache_creation_tokens,
			cache_read_tokens,
			tokens,
			cost_per_1m_tokens,
			rank_change,
			rank_new,
			total_actual_cost,
			total_requests,
			total_tokens
		FROM selected
		ORDER BY rank ASC
	`, whereClause, previousWhereClause, rankNewExpr, limitArg, currentUserArg)

	args = append(args, limit, currentUserID)
	rows, err := r.sql.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil && err == nil {
			err = closeErr
			result = nil
		}
	}()

	ranking := make([]UserLeaderboardItem, 0)
	var currentUserEntry *UserLeaderboardItem
	totalActualCost := 0.0
	totalRequests := int64(0)
	totalTokens := int64(0)
	for rows.Next() {
		var row UserLeaderboardItem
		var avatarURL sql.NullString
		var rankChange sql.NullInt64
		if err = rows.Scan(
			&row.Rank,
			&row.UserID,
			&row.Username,
			&row.Email,
			&avatarURL,
			&row.Balance,
			&row.ActualCost,
			&row.Requests,
			&row.InputTokens,
			&row.OutputTokens,
			&row.CacheCreationTokens,
			&row.CacheReadTokens,
			&row.Tokens,
			&row.CostPer1M,
			&rankChange,
			&row.RankNew,
			&totalActualCost,
			&totalRequests,
			&totalTokens,
		); err != nil {
			return nil, err
		}
		if avatarURL.Valid && strings.TrimSpace(avatarURL.String) != "" {
			value := avatarURL.String
			row.AvatarURL = &value
		}
		if rankChange.Valid {
			value := rankChange.Int64
			row.RankChange = &value
		}
		row.IsCurrentUser = row.UserID == currentUserID
		if row.Rank <= int64(limit) {
			ranking = append(ranking, row)
		}
		if row.IsCurrentUser {
			current := row
			currentUserEntry = &current
		}
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}

	return &UserLeaderboardResponse{
		Ranking:          ranking,
		CurrentUserEntry: currentUserEntry,
		TotalActualCost:  totalActualCost,
		TotalRequests:    totalRequests,
		TotalTokens:      totalTokens,
	}, nil
}

func shouldUseDailyStatsUserLeaderboard(startTime, endTime time.Time) bool {
	if startTime.IsZero() || endTime.IsZero() {
		return true
	}
	return endTime.After(startTime) && endTime.Sub(startTime) >= 28*24*time.Hour
}

func (r *usageLogRepository) getUserLeaderboardFromDailyStats(ctx context.Context, startTime, endTime time.Time, limit int, currentUserID int64) (result *UserLeaderboardResponse, err error) {
	conditions := []string{"COALESCE(us.exclude_from_leaderboard, false) = false"}
	previousConditions := make([]string, 0, 3)
	args := make([]any, 0, 6)
	if !startTime.IsZero() {
		args = append(args, leaderboardDailyStatsDateArg(startTime))
		conditions = append(conditions, fmt.Sprintf("stats.usage_date >= $%d::date", len(args)))
	}
	if !endTime.IsZero() {
		args = append(args, leaderboardDailyStatsDateArg(endTime))
		conditions = append(conditions, fmt.Sprintf("stats.usage_date < $%d::date", len(args)))
	}

	whereClause := ""
	if len(conditions) > 0 {
		whereClause = "WHERE " + strings.Join(conditions, " AND ")
	}

	previousWhereClause := "WHERE false"
	rankNewExpr := "false"
	if !startTime.IsZero() && !endTime.IsZero() && endTime.After(startTime) {
		window := endTime.Sub(startTime)
		previousStart := startTime.Add(-window)
		args = append(args, leaderboardDailyStatsDateArg(previousStart))
		previousConditions = append(previousConditions, "COALESCE(previous_user.exclude_from_leaderboard, false) = false")
		previousConditions = append(previousConditions, fmt.Sprintf("previous_stats.usage_date >= $%d::date", len(args)))
		args = append(args, leaderboardDailyStatsDateArg(startTime))
		previousConditions = append(previousConditions, fmt.Sprintf("previous_stats.usage_date < $%d::date", len(args)))
		previousWhereClause = "WHERE " + strings.Join(previousConditions, " AND ")
		rankNewExpr = "EXISTS (SELECT 1 FROM previous_user_spend) AND previous_ranked.previous_rank IS NULL"
	}

	limitArg := len(args) + 1
	currentUserArg := len(args) + 2
	query := fmt.Sprintf(`
		WITH user_spend AS (
			SELECT
				stats.user_id,
				COALESCE(us.username, '') as username,
				COALESCE(us.email, '') as email,
				COALESCE(ua.url, '') as avatar_url,
				COALESCE(us.balance, 0) as balance,
				COALESCE(SUM(stats.actual_cost), 0)::float8 as actual_cost,
				COALESCE(SUM(stats.requests), 0)::bigint as requests,
				COALESCE(SUM(stats.input_tokens), 0)::bigint as input_tokens,
				COALESCE(SUM(stats.output_tokens), 0)::bigint as output_tokens,
				COALESCE(SUM(stats.cache_creation_tokens), 0)::bigint as cache_creation_tokens,
				COALESCE(SUM(stats.cache_read_tokens), 0)::bigint as cache_read_tokens,
				COALESCE(SUM(stats.tokens), 0)::bigint as tokens
			FROM user_usage_daily_stats stats
			LEFT JOIN users us ON stats.user_id = us.id
			LEFT JOIN user_avatars ua ON stats.user_id = ua.user_id
			%s
			GROUP BY stats.user_id, us.username, us.email, us.balance, ua.url
		),
		previous_user_spend AS (
			SELECT
				previous_stats.user_id,
				COALESCE(SUM(previous_stats.actual_cost), 0)::float8 as previous_actual_cost,
				COALESCE(SUM(previous_stats.requests), 0)::bigint as previous_requests,
				COALESCE(SUM(previous_stats.tokens), 0)::bigint as previous_tokens
			FROM user_usage_daily_stats previous_stats
			LEFT JOIN users previous_user ON previous_stats.user_id = previous_user.id
			%s
			GROUP BY previous_stats.user_id
		),
		previous_ranked AS (
			SELECT
				ROW_NUMBER() OVER (ORDER BY previous_tokens DESC, previous_actual_cost DESC, user_id ASC) as previous_rank,
				user_id,
				previous_tokens
			FROM previous_user_spend
		),
		current_ranked AS (
			SELECT
				ROW_NUMBER() OVER (ORDER BY tokens DESC, actual_cost DESC, user_id ASC) as rank,
				user_id,
				username,
				email,
				avatar_url,
				balance,
				actual_cost,
				requests,
				input_tokens,
				output_tokens,
				cache_creation_tokens,
				cache_read_tokens,
				tokens,
				CASE WHEN tokens > 0 THEN actual_cost * 1000000.0 / tokens ELSE 0 END as cost_per_1m_tokens,
				COALESCE(SUM(actual_cost) OVER (), 0)::float8 as total_actual_cost,
				COALESCE(SUM(requests) OVER (), 0)::bigint as total_requests,
				COALESCE(SUM(tokens) OVER (), 0)::bigint as total_tokens
			FROM user_spend
		),
		ranked AS (
			SELECT
				current_ranked.*,
				CASE
					WHEN previous_ranked.previous_rank IS NULL THEN NULL
					ELSE previous_ranked.previous_rank - current_ranked.rank
				END as rank_change,
				%s as rank_new,
				previous_ranked.previous_tokens
			FROM current_ranked
			LEFT JOIN previous_ranked ON previous_ranked.user_id = current_ranked.user_id
		),
		selected AS (
			SELECT *
			FROM ranked
			WHERE rank <= $%d OR user_id = $%d
		)
		SELECT
			rank,
			user_id,
			username,
			email,
			NULLIF(avatar_url, '') as avatar_url,
			balance,
			actual_cost,
			requests,
			input_tokens,
			output_tokens,
			cache_creation_tokens,
			cache_read_tokens,
			tokens,
			cost_per_1m_tokens,
			rank_change,
			rank_new,
			total_actual_cost,
			total_requests,
			total_tokens
		FROM selected
		ORDER BY rank ASC
	`, whereClause, previousWhereClause, rankNewExpr, limitArg, currentUserArg)

	args = append(args, limit, currentUserID)
	rows, err := r.sql.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil && err == nil {
			err = closeErr
			result = nil
		}
	}()

	ranking := make([]UserLeaderboardItem, 0)
	var currentUserEntry *UserLeaderboardItem
	totalActualCost := 0.0
	totalRequests := int64(0)
	totalTokens := int64(0)
	for rows.Next() {
		var row UserLeaderboardItem
		var avatarURL sql.NullString
		var rankChange sql.NullInt64
		if err = rows.Scan(
			&row.Rank,
			&row.UserID,
			&row.Username,
			&row.Email,
			&avatarURL,
			&row.Balance,
			&row.ActualCost,
			&row.Requests,
			&row.InputTokens,
			&row.OutputTokens,
			&row.CacheCreationTokens,
			&row.CacheReadTokens,
			&row.Tokens,
			&row.CostPer1M,
			&rankChange,
			&row.RankNew,
			&totalActualCost,
			&totalRequests,
			&totalTokens,
		); err != nil {
			return nil, err
		}
		if avatarURL.Valid && strings.TrimSpace(avatarURL.String) != "" {
			value := avatarURL.String
			row.AvatarURL = &value
		}
		if rankChange.Valid {
			value := rankChange.Int64
			row.RankChange = &value
		}
		row.IsCurrentUser = row.UserID == currentUserID
		if row.Rank <= int64(limit) {
			ranking = append(ranking, row)
		}
		if row.IsCurrentUser {
			current := row
			currentUserEntry = &current
		}
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}

	return &UserLeaderboardResponse{
		Ranking:          ranking,
		CurrentUserEntry: currentUserEntry,
		TotalActualCost:  totalActualCost,
		TotalRequests:    totalRequests,
		TotalTokens:      totalTokens,
	}, nil
}

func leaderboardDailyStatsDateArg(value time.Time) string {
	loc, err := time.LoadLocation(usageStatsTimezoneName())
	if err != nil {
		loc = time.UTC
	}
	return value.In(loc).Format("2006-01-02")
}

// GetLeaderboardDailyChampions returns the top token user for each day in the
// requested leaderboard calendar window.
func (r *usageLogRepository) GetLeaderboardDailyChampions(ctx context.Context, startTime, endTime time.Time) (result []UserLeaderboardDailyChampion, err error) {
	query := `
		WITH ranked_daily AS (
			SELECT
				stats.usage_date,
				stats.user_id,
				COALESCE(us.username, '') AS username,
				COALESCE(us.email, '') AS email,
				NULLIF(COALESCE(ua.url, ''), '') AS avatar_url,
				COALESCE(stats.tokens, 0) AS tokens,
				ROW_NUMBER() OVER (
					PARTITION BY stats.usage_date
					ORDER BY stats.tokens DESC, stats.user_id ASC
				) AS rn
			FROM user_usage_daily_stats stats
			LEFT JOIN users us ON stats.user_id = us.id
			LEFT JOIN user_avatars ua ON stats.user_id = ua.user_id
			WHERE stats.usage_date >= $1::date
				AND stats.usage_date < $2::date
				AND COALESCE(stats.tokens, 0) > 0
				AND COALESCE(us.exclude_from_leaderboard, false) = false
		)
		SELECT
			usage_date::text,
			user_id,
			username,
			email,
			avatar_url,
			tokens
		FROM ranked_daily
		WHERE rn = 1
		ORDER BY usage_date ASC
	`

	loc := leaderboardBadgeStatsLocation()
	rows, err := r.sql.QueryContext(ctx, query,
		leaderboardBadgeDateArg(startTime, loc),
		leaderboardBadgeDateArg(endTime, loc),
	)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil && err == nil {
			err = closeErr
			result = nil
		}
	}()

	champions := make([]UserLeaderboardDailyChampion, 0)
	for rows.Next() {
		var row UserLeaderboardDailyChampion
		var avatarURL sql.NullString
		if err = rows.Scan(
			&row.Date,
			&row.UserID,
			&row.Username,
			&row.Email,
			&avatarURL,
			&row.Tokens,
		); err != nil {
			return nil, err
		}
		if avatarURL.Valid && strings.TrimSpace(avatarURL.String) != "" {
			value := avatarURL.String
			row.AvatarURL = &value
		}
		champions = append(champions, row)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	return champions, nil
}

// GetLeaderboardModelRanking returns model-level token ranking for the user-visible leaderboard.
func (r *usageLogRepository) GetLeaderboardModelRanking(ctx context.Context, startTime, endTime time.Time, limit int) (items []UserLeaderboardModelItem, totalModels int64, err error) {
	if limit <= 0 {
		limit = 10
	}

	conditions := []string{"COALESCE(leader_user.exclude_from_leaderboard, false) = false"}
	previousConditions := make([]string, 0, 3)
	args := make([]any, 0, 5)
	if !startTime.IsZero() {
		args = append(args, startTime)
		conditions = append(conditions, fmt.Sprintf("usage.created_at >= $%d", len(args)))
	}
	if !endTime.IsZero() {
		args = append(args, endTime)
		conditions = append(conditions, fmt.Sprintf("usage.created_at < $%d", len(args)))
	}

	whereClause := ""
	if len(conditions) > 0 {
		whereClause = "WHERE " + strings.Join(conditions, " AND ")
	}

	previousWhereClause := "WHERE false"
	if !startTime.IsZero() && !endTime.IsZero() && endTime.After(startTime) {
		window := endTime.Sub(startTime)
		previousStart := startTime.Add(-window)
		args = append(args, previousStart)
		previousConditions = append(previousConditions, "COALESCE(previous_user.exclude_from_leaderboard, false) = false")
		previousConditions = append(previousConditions, fmt.Sprintf("previous_usage.created_at >= $%d", len(args)))
		args = append(args, startTime)
		previousConditions = append(previousConditions, fmt.Sprintf("previous_usage.created_at < $%d", len(args)))
		previousWhereClause = "WHERE " + strings.Join(previousConditions, " AND ")
	}

	limitArg := len(args) + 1
	query := fmt.Sprintf(`
		WITH model_usage AS (
			SELECT
				COALESCE(NULLIF(TRIM(usage.model), ''), 'unknown') as model,
				COUNT(*) as requests,
				COALESCE(SUM(usage.input_tokens), 0) as input_tokens,
				COALESCE(SUM(usage.output_tokens), 0) as output_tokens,
				COALESCE(SUM(usage.input_tokens + usage.output_tokens + usage.cache_creation_tokens + usage.cache_read_tokens), 0) as tokens
			FROM usage_logs usage
			LEFT JOIN users leader_user ON usage.user_id = leader_user.id
			%s
			GROUP BY COALESCE(NULLIF(TRIM(usage.model), ''), 'unknown')
		),
		previous_model_usage AS (
			SELECT
				COALESCE(NULLIF(TRIM(previous_usage.model), ''), 'unknown') as model,
				COUNT(*) as previous_requests,
				COALESCE(SUM(previous_usage.input_tokens + previous_usage.output_tokens + previous_usage.cache_creation_tokens + previous_usage.cache_read_tokens), 0) as previous_tokens
			FROM usage_logs previous_usage
			LEFT JOIN users previous_user ON previous_usage.user_id = previous_user.id
			%s
			GROUP BY COALESCE(NULLIF(TRIM(previous_usage.model), ''), 'unknown')
		),
		previous_ranked AS (
			SELECT
				ROW_NUMBER() OVER (ORDER BY previous_tokens DESC, previous_requests DESC, model ASC) as previous_rank,
				model,
				previous_tokens
			FROM previous_model_usage
		),
		ranked AS (
			SELECT
				ROW_NUMBER() OVER (ORDER BY tokens DESC, requests DESC, model ASC) as rank,
				model,
				requests,
				input_tokens,
				output_tokens,
				tokens,
				COUNT(*) OVER () as total_models
			FROM model_usage
		)
		SELECT
			ranked.rank,
			ranked.model,
			ranked.requests,
			ranked.input_tokens,
			ranked.output_tokens,
			ranked.tokens,
			ranked.total_models,
			CASE
				WHEN previous_ranked.previous_tokens IS NULL THEN NULL
				WHEN previous_ranked.previous_tokens = 0 AND ranked.tokens > 0 THEN 100
				WHEN previous_ranked.previous_tokens = 0 THEN 0
				ELSE ROUND(((ranked.tokens - previous_ranked.previous_tokens)::numeric / previous_ranked.previous_tokens::numeric) * 100, 1)
			END as growth_percent,
			CASE
				WHEN previous_ranked.previous_rank IS NULL THEN NULL
				ELSE previous_ranked.previous_rank - ranked.rank
			END as rank_change
		FROM ranked
		LEFT JOIN previous_ranked ON previous_ranked.model = ranked.model
		WHERE ranked.rank <= $%d
		ORDER BY ranked.rank ASC
	`, whereClause, previousWhereClause, limitArg)

	args = append(args, limit)
	rows, err := r.sql.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil && err == nil {
			err = closeErr
			items = nil
			totalModels = 0
		}
	}()

	items = make([]UserLeaderboardModelItem, 0)
	for rows.Next() {
		var row UserLeaderboardModelItem
		var growthPercent sql.NullFloat64
		var rankChange sql.NullInt64
		if err = rows.Scan(&row.Rank, &row.Model, &row.Requests, &row.InputTokens, &row.OutputTokens, &row.Tokens, &totalModels, &growthPercent, &rankChange); err != nil {
			return nil, 0, err
		}
		if growthPercent.Valid {
			row.GrowthPercent = &growthPercent.Float64
		}
		if rankChange.Valid {
			row.RankChange = &rankChange.Int64
		}
		items = append(items, row)
	}
	if err = rows.Err(); err != nil {
		return nil, 0, err
	}
	return items, totalModels, nil
}

// GetLeaderboardRecentTokenTrend returns daily token totals for users that
// participate in leaderboard results without changing generic usage reporting.
func (r *usageLogRepository) GetLeaderboardRecentTokenTrend(ctx context.Context, startTime, endTime time.Time) (points []usagestats.UserLeaderboardTokenTrendPoint, err error) {
	query := fmt.Sprintf(`
		SELECT
			TO_CHAR(usage.created_at, '%s') AS date,
			COALESCE(SUM(usage.input_tokens + usage.output_tokens + usage.cache_creation_tokens + usage.cache_read_tokens), 0) AS total_tokens
		FROM usage_logs usage
		LEFT JOIN users leaderboard_user ON usage.user_id = leaderboard_user.id
		WHERE usage.created_at >= $1
			AND usage.created_at < $2
			AND COALESCE(leaderboard_user.exclude_from_leaderboard, false) = false
		GROUP BY date
		ORDER BY date ASC
	`, safeDateFormat("day"))

	rows, err := r.sql.QueryContext(ctx, query, startTime, endTime)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil && err == nil {
			err = closeErr
			points = nil
		}
	}()

	points = make([]usagestats.UserLeaderboardTokenTrendPoint, 0)
	for rows.Next() {
		var point usagestats.UserLeaderboardTokenTrendPoint
		if err = rows.Scan(&point.Date, &point.TotalTokens); err != nil {
			return nil, err
		}
		points = append(points, point)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	return points, nil
}

// GetUserLeaderboardBadgeLeaders returns user IDs that should receive special leaderboard badges.
func (r *usageLogRepository) GetUserLeaderboardBadgeLeaders(ctx context.Context, weekStart, weekEnd, monthStart, monthEnd, costStart, costEnd time.Time, userTZ string) (*UserLeaderboardBadgeLeaders, error) {
	query := `
		WITH leaderboard_user_stats AS (
			SELECT stats.*
			FROM user_usage_daily_stats stats
			LEFT JOIN users us ON stats.user_id = us.id
			WHERE COALESCE(us.exclude_from_leaderboard, false) = false
		),
		weekly_tokens AS (
			SELECT
				user_id,
				COALESCE(SUM(tokens), 0) AS tokens
			FROM leaderboard_user_stats
			WHERE usage_date >= $1::date AND usage_date < $2::date
			GROUP BY user_id
			HAVING COALESCE(SUM(tokens), 0) > 0
			ORDER BY tokens DESC, user_id ASC
			LIMIT 1
		),
		monthly_tokens AS (
			SELECT
				user_id,
				COALESCE(SUM(tokens), 0) AS tokens
			FROM leaderboard_user_stats
			WHERE usage_date >= $3::date AND usage_date < $4::date
			GROUP BY user_id
			HAVING COALESCE(SUM(tokens), 0) > 0
			ORDER BY tokens DESC, user_id ASC
			LIMIT 1
		),
		total_tokens AS (
			SELECT
				user_id,
				COALESCE(SUM(tokens), 0) AS tokens
			FROM leaderboard_user_stats
			GROUP BY user_id
			HAVING COALESCE(SUM(tokens), 0) > 0
			ORDER BY tokens DESC, user_id ASC
			LIMIT 1
		),
		daily_tokens AS (
			SELECT
				user_id,
				usage_date,
				COALESCE(tokens, 0) AS tokens
			FROM leaderboard_user_stats
			WHERE usage_date >= $7::date AND usage_date < $9::date
		),
		burst_candidates AS (
			SELECT
				yesterday.user_id,
				yesterday.tokens AS yesterday_tokens,
				COALESCE(SUM(previous.tokens), 0) / 7.0 AS previous_avg_tokens,
				yesterday.tokens - (COALESCE(SUM(previous.tokens), 0) / 7.0) AS token_gain
			FROM daily_tokens yesterday
			LEFT JOIN daily_tokens previous
				ON previous.user_id = yesterday.user_id
				AND previous.usage_date >= $7::date
				AND previous.usage_date < $8::date
			WHERE yesterday.usage_date = $8::date
				AND yesterday.tokens > 0
			GROUP BY yesterday.user_id, yesterday.tokens
			HAVING yesterday.tokens > COALESCE(SUM(previous.tokens), 0) / 7.0
		),
		burst_token_king AS (
			SELECT user_id
			FROM burst_candidates
			ORDER BY token_gain DESC, yesterday_tokens DESC, user_id ASC
			LIMIT 1
		),
		active_dates AS (
			SELECT
				user_id,
				usage_date
			FROM leaderboard_user_stats
			WHERE usage_date <= $8::date
				AND requests > 0
		),
		checkin_streaks AS (
			SELECT
				user_id,
				COUNT(*) AS streak_days
			FROM (
				SELECT user_id, usage_date
				FROM (
					SELECT
						user_id,
						usage_date,
						$8::date - usage_date AS day_gap,
						ROW_NUMBER() OVER (PARTITION BY user_id ORDER BY usage_date DESC) - 1 AS rn
					FROM active_dates
					WHERE usage_date <= $8::date
				) ranked_dates
				WHERE day_gap = rn
			) consecutive_dates
			GROUP BY user_id
			ORDER BY streak_days DESC, user_id ASC
			LIMIT 1
		),
		cost_efficiency AS (
			SELECT
				user_id,
				COALESCE(SUM(actual_cost), 0) AS actual_cost,
				COALESCE(SUM(tokens), 0) AS tokens
			FROM leaderboard_user_stats
			WHERE ($5::date IS NULL OR usage_date >= $5::date)
				AND ($6::date IS NULL OR usage_date < $6::date)
			GROUP BY user_id
			HAVING COALESCE(SUM(actual_cost), 0) > 0
				AND COALESCE(SUM(tokens), 0) > 0
		),
		night_owl AS (
			SELECT
				user_id,
				COALESCE(SUM(night_requests), 0) AS night_requests
			FROM leaderboard_user_stats
			WHERE ($5::date IS NULL OR usage_date >= $5::date)
				AND ($6::date IS NULL OR usage_date < $6::date)
			GROUP BY user_id
			HAVING COALESCE(SUM(night_requests), 0) > 0
			ORDER BY night_requests DESC, user_id ASC
			LIMIT 1
		),
		cost_saver AS (
			SELECT user_id
			FROM cost_efficiency
			ORDER BY (actual_cost / tokens) ASC, tokens DESC, user_id ASC
			LIMIT 1
		),
		cost_burner AS (
			SELECT user_id
			FROM cost_efficiency
			ORDER BY (actual_cost / tokens) DESC, tokens DESC, user_id ASC
			LIMIT 1
		)
		SELECT
			(SELECT user_id FROM weekly_tokens) AS weekly_token_king_user_id,
			(SELECT user_id FROM monthly_tokens) AS monthly_token_king_user_id,
			(SELECT user_id FROM total_tokens) AS total_token_king_user_id,
			(SELECT user_id FROM night_owl) AS night_owl_user_id,
			(SELECT user_id FROM burst_token_king) AS burst_token_king_user_id,
			(SELECT user_id FROM checkin_streaks) AS checkin_king_user_id,
			(SELECT user_id FROM cost_saver) AS cost_saver_user_id,
			(SELECT user_id FROM cost_burner) AS cost_burner_user_id
	`

	var weekly sql.NullInt64
	var monthly sql.NullInt64
	var totalToken sql.NullInt64
	var nightOwl sql.NullInt64
	var burstToken sql.NullInt64
	var checkin sql.NullInt64
	var saver sql.NullInt64
	var burner sql.NullInt64
	badgeLoc := leaderboardBadgeStatsLocation()
	yesterdayDate, todayDate, burstLookbackDate := leaderboardBadgeDailyDates(badgeLoc)
	if err := scanSingleRow(ctx, r.sql, query, []any{
		leaderboardBadgeDateArg(weekStart, badgeLoc),
		leaderboardBadgeDateArg(weekEnd, badgeLoc),
		leaderboardBadgeDateArg(monthStart, badgeLoc),
		leaderboardBadgeDateArg(monthEnd, badgeLoc),
		leaderboardBadgeDateArg(costStart, badgeLoc),
		leaderboardBadgeDateArg(costEnd, badgeLoc),
		burstLookbackDate,
		yesterdayDate,
		todayDate,
	},
		&weekly,
		&monthly,
		&totalToken,
		&nightOwl,
		&burstToken,
		&checkin,
		&saver,
		&burner,
	); err != nil {
		return nil, err
	}

	return &UserLeaderboardBadgeLeaders{
		WeeklyTokenKingUserID:  int64FromNull(weekly),
		MonthlyTokenKingUserID: int64FromNull(monthly),
		TotalTokenKingUserID:   int64FromNull(totalToken),
		NightOwlUserID:         int64FromNull(nightOwl),
		BurstTokenKingUserID:   int64FromNull(burstToken),
		CheckinKingUserID:      int64FromNull(checkin),
		CostSaverUserID:        int64FromNull(saver),
		CostBurnerUserID:       int64FromNull(burner),
	}, nil
}

func leaderboardBadgeDailyDates(loc *time.Location) (string, string, string) {
	now := time.Now().In(loc)
	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	yesterdayStart := todayStart.AddDate(0, 0, -1)
	burstLookbackStart := yesterdayStart.AddDate(0, 0, -7)
	return yesterdayStart.Format("2006-01-02"), todayStart.Format("2006-01-02"), burstLookbackStart.Format("2006-01-02")
}

func leaderboardBadgeStatsLocation() *time.Location {
	loc, err := time.LoadLocation(usageStatsTimezoneName())
	if err == nil {
		return loc
	}
	return timezone.Location()
}

func leaderboardBadgeDateArg(value time.Time, loc *time.Location) any {
	if value.IsZero() {
		return nil
	}
	return value.In(loc).Format("2006-01-02")
}

func int64FromNull(value sql.NullInt64) int64 {
	if !value.Valid {
		return 0
	}
	return value.Int64
}

func (r *usageLogRepository) leaderboardRewardClaimExecutor(ctx context.Context) (sqlExecutor, error) {
	if tx := dbent.TxFromContext(ctx); tx != nil {
		return tx.Client(), nil
	}
	if r.sql != nil {
		return r.sql, nil
	}
	if r.client != nil {
		return r.client, nil
	}
	return nil, fmt.Errorf("leaderboard reward claim sql executor is not configured")
}

func (r *usageLogRepository) GetLeaderboardDailyRewardClaim(ctx context.Context, rewardDate string, userID int64) (*service.LeaderboardDailyRewardClaim, error) {
	return r.getLeaderboardDailyRewardClaim(ctx, rewardDate, "", userID)
}

func (r *usageLogRepository) GetLeaderboardDailyRewardClaimByMode(ctx context.Context, rewardDate, rewardMode string, userID int64) (*service.LeaderboardDailyRewardClaim, error) {
	return r.getLeaderboardDailyRewardClaim(ctx, rewardDate, rewardMode, userID)
}

func (r *usageLogRepository) getLeaderboardDailyRewardClaim(ctx context.Context, rewardDate, rewardMode string, userID int64) (*service.LeaderboardDailyRewardClaim, error) {
	exec, err := r.leaderboardRewardClaimExecutor(ctx)
	if err != nil {
		return nil, err
	}
	mode := service.NormalizeLeaderboardDailyRewardMode(rewardMode)
	if strings.TrimSpace(rewardMode) == "" {
		mode = ""
	}
	rows, err := exec.QueryContext(ctx, `
		SELECT id, reward_date::text, user_id, rank, amount, total_actual_cost, redeem_code_id, created_at, reward_mode, packet_id, lottery_run_id
		FROM leaderboard_daily_reward_claims
		WHERE reward_date = $1
		  AND user_id = $2
		  AND ($3 = '' OR reward_mode = $3)
	`, rewardDate, userID, mode)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return nil, err
		}
		return nil, service.ErrLeaderboardDailyRewardClaimNotFound
	}
	var claim service.LeaderboardDailyRewardClaim
	var redeemCodeID sql.NullInt64
	var rewardModeValue sql.NullString
	var packetID sql.NullInt64
	var lotteryRunID sql.NullInt64
	if err := rows.Scan(
		&claim.ID,
		&claim.RewardDate,
		&claim.UserID,
		&claim.Rank,
		&claim.Amount,
		&claim.TotalActualCost,
		&redeemCodeID,
		&claim.CreatedAt,
		&rewardModeValue,
		&packetID,
		&lotteryRunID,
	); err != nil {
		return nil, err
	}
	if redeemCodeID.Valid {
		claim.RedeemCodeID = &redeemCodeID.Int64
	}
	if rewardModeValue.Valid {
		claim.RewardMode = rewardModeValue.String
	}
	if packetID.Valid {
		claim.PacketID = &packetID.Int64
	}
	if lotteryRunID.Valid {
		claim.LotteryRunID = &lotteryRunID.Int64
	}
	return &claim, nil
}

func (r *usageLogRepository) CreateLeaderboardDailyRewardClaim(ctx context.Context, claim *service.LeaderboardDailyRewardClaim) error {
	exec, err := r.leaderboardRewardClaimExecutor(ctx)
	if err != nil {
		return err
	}
	rows, err := exec.QueryContext(ctx, `
		INSERT INTO leaderboard_daily_reward_claims (
			reward_date, user_id, rank, amount, total_actual_cost, redeem_code_id, reward_mode, packet_id, lottery_run_id
		)
		VALUES ($1, $2, $3, $4, $5, $6, COALESCE(NULLIF($7, ''), 'red_packet'), $8, $9)
		RETURNING id, created_at
	`, claim.RewardDate, claim.UserID, claim.Rank, claim.Amount, claim.TotalActualCost, claim.RedeemCodeID, claim.RewardMode, claim.PacketID, claim.LotteryRunID)
	if err != nil {
		if isLeaderboardRewardUniqueViolation(err) {
			return service.ErrLeaderboardDailyRewardAlreadyClaimed
		}
		return err
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return err
		}
		return fmt.Errorf("create leaderboard daily reward claim returned no row")
	}
	return rows.Scan(&claim.ID, &claim.CreatedAt)
}

func (r *usageLogRepository) AttachLeaderboardDailyRewardClaimRedeemCode(ctx context.Context, claimID, redeemCodeID int64) error {
	exec, err := r.leaderboardRewardClaimExecutor(ctx)
	if err != nil {
		return err
	}
	result, err := exec.ExecContext(ctx, `
		UPDATE leaderboard_daily_reward_claims
		SET redeem_code_id = $2
		WHERE id = $1
	`, claimID, redeemCodeID)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return service.ErrLeaderboardDailyRewardClaimNotFound
	}
	return nil
}

func (r *usageLogRepository) EnsureLeaderboardRedPackets(ctx context.Context, rewardDate string, amounts []float64) error {
	exec, err := r.leaderboardRewardClaimExecutor(ctx)
	if err != nil {
		return err
	}
	for i, amount := range amounts {
		if _, err := exec.ExecContext(ctx, `
			INSERT INTO leaderboard_red_packets (reward_date, packet_no, amount)
			VALUES ($1, $2, $3)
			ON CONFLICT (reward_date, packet_no) DO NOTHING
		`, rewardDate, i+1, amount); err != nil {
			return err
		}
	}
	return nil
}

func (r *usageLogRepository) ClaimRandomLeaderboardRedPacket(ctx context.Context, rewardDate string, userID int64, claimID int64) (*service.LeaderboardRedPacket, error) {
	exec, err := r.leaderboardRewardClaimExecutor(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := exec.QueryContext(ctx, `
		WITH picked AS (
			SELECT id
			FROM leaderboard_red_packets
			WHERE reward_date = $1 AND claimed_by IS NULL
			ORDER BY random()
			FOR UPDATE SKIP LOCKED
			LIMIT 1
		),
		updated AS (
			UPDATE leaderboard_red_packets p
			SET claimed_by = $2, claim_id = $3, claimed_at = NOW()
			FROM picked
			WHERE p.id = picked.id
			RETURNING p.id, p.reward_date, p.packet_no, p.amount, p.claimed_by, p.claim_id, p.claimed_at, p.created_at
		),
		claim_update AS (
			UPDATE leaderboard_daily_reward_claims c
			SET amount = updated.amount, packet_id = updated.id
			FROM updated
			WHERE c.id = $3
			RETURNING 1
		)
		SELECT id, reward_date, packet_no, amount, claimed_by, claim_id, claimed_at, created_at FROM updated
	`, rewardDate, userID, claimID)
	if err != nil {
		if isLeaderboardRewardUniqueViolation(err) {
			return nil, service.ErrLeaderboardDailyRewardAlreadyClaimed
		}
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	packet, err := scanLeaderboardRedPacketRows(rows)
	if err != nil {
		return nil, err
	}
	return packet, nil
}

func (r *usageLogRepository) GetLeaderboardRedPackets(ctx context.Context, rewardDate string) ([]service.LeaderboardRedPacket, error) {
	exec, err := r.leaderboardRewardClaimExecutor(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := exec.QueryContext(ctx, `
		SELECT id, reward_date, packet_no, amount, claimed_by, claim_id, claimed_at, created_at
		FROM leaderboard_red_packets
		WHERE reward_date = $1
		ORDER BY packet_no ASC
	`, rewardDate)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var packets []service.LeaderboardRedPacket
	for rows.Next() {
		packet, err := scanLeaderboardRedPacketRow(rows)
		if err != nil {
			return nil, err
		}
		packets = append(packets, *packet)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(packets) == 0 {
		return nil, service.ErrLeaderboardDailyRewardClaimNotFound
	}
	return packets, nil
}

func (r *usageLogRepository) GetLeaderboardLotteryRun(ctx context.Context, rewardDate string) (*service.LeaderboardLotteryRun, error) {
	exec, err := r.leaderboardRewardClaimExecutor(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := exec.QueryContext(ctx, `
		SELECT id, reward_date, winner_user_id, winner_rank, amount, total_actual_cost, redeem_code_id, created_at
		FROM leaderboard_lottery_runs
		WHERE reward_date = $1
	`, rewardDate)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return nil, err
		}
		return nil, service.ErrLeaderboardDailyRewardClaimNotFound
	}
	run, err := scanLeaderboardLotteryRunRow(rows)
	if err != nil {
		return nil, err
	}
	return run, nil
}

func (r *usageLogRepository) CreateLeaderboardLotteryRun(ctx context.Context, run *service.LeaderboardLotteryRun) error {
	exec, err := r.leaderboardRewardClaimExecutor(ctx)
	if err != nil {
		return err
	}
	rows, err := exec.QueryContext(ctx, `
		INSERT INTO leaderboard_lottery_runs (
			reward_date, winner_user_id, winner_rank, amount, total_actual_cost, redeem_code_id
		)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, created_at
	`, run.RewardDate, run.WinnerUserID, run.WinnerRank, run.Amount, run.TotalActualCost, run.RedeemCodeID)
	if err != nil {
		if isLeaderboardRewardUniqueViolation(err) {
			return service.ErrLeaderboardDailyRewardAlreadyClaimed
		}
		return err
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return err
		}
		return fmt.Errorf("create leaderboard lottery run returned no row")
	}
	return rows.Scan(&run.ID, &run.CreatedAt)
}

func (r *usageLogRepository) AttachLeaderboardLotteryRunRedeemCode(ctx context.Context, runID, redeemCodeID int64) error {
	exec, err := r.leaderboardRewardClaimExecutor(ctx)
	if err != nil {
		return err
	}
	result, err := exec.ExecContext(ctx, `
		UPDATE leaderboard_lottery_runs
		SET redeem_code_id = $2
		WHERE id = $1 AND redeem_code_id IS NULL
	`, runID, redeemCodeID)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return service.ErrLeaderboardDailyRewardClaimNotFound
	}
	return nil
}

func scanLeaderboardRedPacketRows(rows *sql.Rows) (*service.LeaderboardRedPacket, error) {
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return nil, err
		}
		return nil, service.ErrLeaderboardRedPacketUnavailable
	}
	return scanLeaderboardRedPacketRow(rows)
}

func scanLeaderboardRedPacketRow(scanner interface{ Scan(...any) error }) (*service.LeaderboardRedPacket, error) {
	var packet service.LeaderboardRedPacket
	var claimedBy sql.NullInt64
	var claimID sql.NullInt64
	var claimedAt sql.NullTime
	if err := scanner.Scan(
		&packet.ID,
		&packet.RewardDate,
		&packet.PacketNo,
		&packet.Amount,
		&claimedBy,
		&claimID,
		&claimedAt,
		&packet.CreatedAt,
	); err != nil {
		return nil, err
	}
	if claimedBy.Valid {
		packet.ClaimedBy = &claimedBy.Int64
	}
	if claimID.Valid {
		packet.ClaimID = &claimID.Int64
	}
	if claimedAt.Valid {
		packet.ClaimedAt = &claimedAt.Time
	}
	return &packet, nil
}

func scanLeaderboardLotteryRunRow(scanner interface{ Scan(...any) error }) (*service.LeaderboardLotteryRun, error) {
	var run service.LeaderboardLotteryRun
	var redeemCodeID sql.NullInt64
	if err := scanner.Scan(
		&run.ID,
		&run.RewardDate,
		&run.WinnerUserID,
		&run.WinnerRank,
		&run.Amount,
		&run.TotalActualCost,
		&redeemCodeID,
		&run.CreatedAt,
	); err != nil {
		return nil, err
	}
	if redeemCodeID.Valid {
		run.RedeemCodeID = &redeemCodeID.Int64
	}
	return &run, nil
}

func isLeaderboardRewardUniqueViolation(err error) bool {
	var pqErr *pq.Error
	return errors.As(err, &pqErr) && string(pqErr.Code) == "23505"
}

// PlatformDashboardStats 单平台用量明细
type PlatformDashboardStats = usagestats.PlatformDashboardStats

// GetUserDashboardStats 获取用户专属的仪表盘统计
func (r *usageLogRepository) GetUserDashboardStats(ctx context.Context, userID int64) (*UserDashboardStats, error) {
	stats := &UserDashboardStats{}
	today := timezone.Today()

	// API Key 统计
	if err := scanSingleRow(
		ctx,
		r.sql,
		"SELECT COUNT(*) FROM api_keys WHERE user_id = $1 AND deleted_at IS NULL",
		[]any{userID},
		&stats.TotalAPIKeys,
	); err != nil {
		return nil, err
	}
	if err := scanSingleRow(
		ctx,
		r.sql,
		"SELECT COUNT(*) FROM api_keys WHERE user_id = $1 AND status = $2 AND deleted_at IS NULL",
		[]any{userID, service.StatusActive},
		&stats.ActiveAPIKeys,
	); err != nil {
		return nil, err
	}

	// 累计 Token 统计
	totalStatsQuery := `
		SELECT
			COUNT(*) as total_requests,
			COALESCE(SUM(input_tokens), 0) as total_input_tokens,
			COALESCE(SUM(output_tokens), 0) as total_output_tokens,
			COALESCE(SUM(cache_creation_tokens), 0) as total_cache_creation_tokens,
			COALESCE(SUM(cache_read_tokens), 0) as total_cache_read_tokens,
			COALESCE(SUM(total_cost), 0) as total_cost,
			` + usageLogAppliedActualCostExpr + ` as total_actual_cost,
			COALESCE(AVG(duration_ms), 0) as avg_duration_ms
		FROM usage_logs
		WHERE user_id = $1
	`
	if err := scanSingleRow(
		ctx,
		r.sql,
		totalStatsQuery,
		[]any{userID},
		&stats.TotalRequests,
		&stats.TotalInputTokens,
		&stats.TotalOutputTokens,
		&stats.TotalCacheCreationTokens,
		&stats.TotalCacheReadTokens,
		&stats.TotalCost,
		&stats.TotalActualCost,
		&stats.AverageDurationMs,
	); err != nil {
		return nil, err
	}
	stats.TotalTokens = stats.TotalInputTokens + stats.TotalOutputTokens + stats.TotalCacheCreationTokens + stats.TotalCacheReadTokens

	// 今日 Token 统计
	todayStatsQuery := `
		SELECT
			COUNT(*) as today_requests,
			COALESCE(SUM(input_tokens), 0) as today_input_tokens,
			COALESCE(SUM(output_tokens), 0) as today_output_tokens,
			COALESCE(SUM(cache_creation_tokens), 0) as today_cache_creation_tokens,
			COALESCE(SUM(cache_read_tokens), 0) as today_cache_read_tokens,
			COALESCE(SUM(total_cost), 0) as today_cost,
			` + usageLogAppliedActualCostExpr + ` as today_actual_cost
		FROM usage_logs
		WHERE user_id = $1 AND created_at >= $2
	`
	if err := scanSingleRow(
		ctx,
		r.sql,
		todayStatsQuery,
		[]any{userID, today},
		&stats.TodayRequests,
		&stats.TodayInputTokens,
		&stats.TodayOutputTokens,
		&stats.TodayCacheCreationTokens,
		&stats.TodayCacheReadTokens,
		&stats.TodayCost,
		&stats.TodayActualCost,
	); err != nil {
		return nil, err
	}
	stats.TodayTokens = stats.TodayInputTokens + stats.TodayOutputTokens + stats.TodayCacheCreationTokens + stats.TodayCacheReadTokens
	if err := scanSingleRow(ctx, r.sql, `
		SELECT COUNT(*) FILTER (WHERE billing_status = 'pending'),
		       COUNT(*) FILTER (WHERE billing_status = 'failed'),
		       COALESCE(SUM(actual_cost) FILTER (WHERE billing_status = 'pending'), 0),
		       COALESCE(SUM(actual_cost) FILTER (WHERE billing_status = 'failed'), 0)
		FROM usage_logs WHERE user_id = $1
	`, []any{userID}, &stats.PendingBillingCount, &stats.FailedBillingCount, &stats.PendingBillingCost, &stats.FailedBillingCost); err != nil {
		return nil, err
	}

	// 性能指标：RPM 和 TPM（最近1分钟，仅统计该用户的请求）
	rpm, tpm, err := r.getPerformanceStats(ctx, userID)
	if err != nil {
		return nil, err
	}
	stats.Rpm = rpm
	stats.Tpm = tpm

	// 按"有效平台"维度拆分（group.platform 优先，否则 account.platform）。
	// 与 ops 路径口径一致；HAVING 过滤掉无法确定平台的行（避免出现空字符串平台）。
	// 与上面 totalStatsQuery/todayStatsQuery 的总值可能略微差异，原因有二：
	//   1) 无平台归属的极少数行（group/account 都没 platform）会被 HAVING 排除；
	//   2) usageLogSuccessFilterUL 会把 actual_cost = 0 的失败 placeholder 行排除，
	//      而 totalStatsQuery/todayStatsQuery 没有这层过滤、会把这些行的 request 计数算进去。
	platformQuery := `
		SELECT
			` + usageLogEffectivePlatformExpr + ` as platform,
			COUNT(*) as total_requests,
			COALESCE(SUM(ul.input_tokens + ul.output_tokens + ul.cache_creation_tokens + ul.cache_read_tokens), 0) as total_tokens,
			` + usageLogAppliedActualCostExprUL + ` as total_actual_cost,
			COUNT(*) FILTER (WHERE ul.created_at >= $2) as today_requests,
			COALESCE(SUM(ul.input_tokens + ul.output_tokens + ul.cache_creation_tokens + ul.cache_read_tokens) FILTER (WHERE ul.created_at >= $2), 0) as today_tokens,
			COALESCE(SUM(CASE WHEN ul.billing_status = 'applied' THEN ul.actual_cost ELSE 0 END) FILTER (WHERE ul.created_at >= $2), 0) as today_actual_cost
		FROM usage_logs ul
		LEFT JOIN groups g ON g.id = ul.group_id
		LEFT JOIN accounts a ON a.id = ul.account_id
		WHERE ul.user_id = $1
		  AND ` + usageLogSuccessFilterUL + `
		GROUP BY ` + usageLogEffectivePlatformExpr + `
		HAVING ` + usageLogEffectivePlatformExpr + ` IS NOT NULL AND ` + usageLogEffectivePlatformExpr + ` <> ''
		ORDER BY total_actual_cost DESC
	`
	rows, err := r.sql.QueryContext(ctx, platformQuery, userID, today)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var p PlatformDashboardStats
		if err := rows.Scan(
			&p.Platform,
			&p.TotalRequests,
			&p.TotalTokens,
			&p.TotalActualCost,
			&p.TodayRequests,
			&p.TodayTokens,
			&p.TodayActualCost,
		); err != nil {
			_ = rows.Close()
			return nil, err
		}
		stats.ByPlatform = append(stats.ByPlatform, p)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return stats, nil
}

// getPerformanceStatsByAPIKey 获取指定 API Key 的 RPM 和 TPM（近5分钟平均值）
func (r *usageLogRepository) getPerformanceStatsByAPIKey(ctx context.Context, apiKeyID int64) (rpm, tpm int64, err error) {
	fiveMinutesAgo := time.Now().Add(-5 * time.Minute)
	query := `
		SELECT
			COUNT(*) as request_count,
			COALESCE(SUM(input_tokens + output_tokens + cache_creation_tokens + cache_read_tokens), 0) as token_count
		FROM usage_logs
		WHERE created_at >= $1 AND api_key_id = $2`
	args := []any{fiveMinutesAgo, apiKeyID}

	var requestCount int64
	var tokenCount int64
	if err := scanSingleRow(ctx, r.sql, query, args, &requestCount, &tokenCount); err != nil {
		return 0, 0, err
	}
	return requestCount / 5, tokenCount / 5, nil
}

// GetAPIKeyDashboardStats 获取指定 API Key 的仪表盘统计（按 api_key_id 过滤）
func (r *usageLogRepository) GetAPIKeyDashboardStats(ctx context.Context, apiKeyID int64) (*UserDashboardStats, error) {
	stats := &UserDashboardStats{}
	today := timezone.Today()

	// API Key 维度不需要统计 key 数量，设为 1
	stats.TotalAPIKeys = 1
	stats.ActiveAPIKeys = 1

	// 累计 Token 统计
	totalStatsQuery := `
		SELECT
			COUNT(*) as total_requests,
			COALESCE(SUM(input_tokens), 0) as total_input_tokens,
			COALESCE(SUM(output_tokens), 0) as total_output_tokens,
			COALESCE(SUM(cache_creation_tokens), 0) as total_cache_creation_tokens,
			COALESCE(SUM(cache_read_tokens), 0) as total_cache_read_tokens,
			COALESCE(SUM(total_cost), 0) as total_cost,
			` + usageLogAppliedActualCostExpr + ` as total_actual_cost,
			COALESCE(AVG(duration_ms), 0) as avg_duration_ms
		FROM usage_logs
		WHERE api_key_id = $1
	`
	if err := scanSingleRow(
		ctx,
		r.sql,
		totalStatsQuery,
		[]any{apiKeyID},
		&stats.TotalRequests,
		&stats.TotalInputTokens,
		&stats.TotalOutputTokens,
		&stats.TotalCacheCreationTokens,
		&stats.TotalCacheReadTokens,
		&stats.TotalCost,
		&stats.TotalActualCost,
		&stats.AverageDurationMs,
	); err != nil {
		return nil, err
	}
	stats.TotalTokens = stats.TotalInputTokens + stats.TotalOutputTokens + stats.TotalCacheCreationTokens + stats.TotalCacheReadTokens

	// 今日 Token 统计
	todayStatsQuery := `
		SELECT
			COUNT(*) as today_requests,
			COALESCE(SUM(input_tokens), 0) as today_input_tokens,
			COALESCE(SUM(output_tokens), 0) as today_output_tokens,
			COALESCE(SUM(cache_creation_tokens), 0) as today_cache_creation_tokens,
			COALESCE(SUM(cache_read_tokens), 0) as today_cache_read_tokens,
			COALESCE(SUM(total_cost), 0) as today_cost,
			` + usageLogAppliedActualCostExpr + ` as today_actual_cost
		FROM usage_logs
		WHERE api_key_id = $1 AND created_at >= $2
	`
	if err := scanSingleRow(
		ctx,
		r.sql,
		todayStatsQuery,
		[]any{apiKeyID, today},
		&stats.TodayRequests,
		&stats.TodayInputTokens,
		&stats.TodayOutputTokens,
		&stats.TodayCacheCreationTokens,
		&stats.TodayCacheReadTokens,
		&stats.TodayCost,
		&stats.TodayActualCost,
	); err != nil {
		return nil, err
	}
	stats.TodayTokens = stats.TodayInputTokens + stats.TodayOutputTokens + stats.TodayCacheCreationTokens + stats.TodayCacheReadTokens

	// 性能指标：RPM 和 TPM（最近5分钟，按 API Key 过滤）
	if err := scanSingleRow(ctx, r.sql, `
		SELECT COUNT(*) FILTER (WHERE billing_status = 'pending'),
		       COUNT(*) FILTER (WHERE billing_status = 'failed'),
		       COALESCE(SUM(actual_cost) FILTER (WHERE billing_status = 'pending'), 0),
		       COALESCE(SUM(actual_cost) FILTER (WHERE billing_status = 'failed'), 0)
		FROM usage_logs WHERE api_key_id = $1
	`, []any{apiKeyID}, &stats.PendingBillingCount, &stats.FailedBillingCount, &stats.PendingBillingCost, &stats.FailedBillingCost); err != nil {
		return nil, err
	}

	rpm, tpm, err := r.getPerformanceStatsByAPIKey(ctx, apiKeyID)
	if err != nil {
		return nil, err
	}
	stats.Rpm = rpm
	stats.Tpm = tpm

	return stats, nil
}

// GetUserUsageTrendByUserID 获取指定用户的使用趋势
func (r *usageLogRepository) GetUserUsageTrendByUserID(ctx context.Context, userID int64, startTime, endTime time.Time, granularity string) (results []TrendDataPoint, err error) {
	dateFormat := safeDateFormat(granularity)

	query := fmt.Sprintf(`
		SELECT
			TO_CHAR(created_at, '%s') as date,
			COUNT(*) as requests,
			COALESCE(SUM(input_tokens), 0) as input_tokens,
			COALESCE(SUM(output_tokens), 0) as output_tokens,
			COALESCE(SUM(cache_creation_tokens), 0) as cache_creation_tokens,
			COALESCE(SUM(cache_read_tokens), 0) as cache_read_tokens,
			COALESCE(SUM(input_tokens + output_tokens + cache_creation_tokens + cache_read_tokens), 0) as total_tokens,
			COALESCE(SUM(total_cost), 0) as cost,
			`+usageLogAppliedActualCostExpr+` as actual_cost`+userTrendSpendColumns()+`
		FROM usage_logs
		WHERE user_id = $1 AND created_at >= $2 AND created_at < $3
		GROUP BY date
		ORDER BY date ASC
	`, dateFormat)

	rows, err := r.sql.QueryContext(ctx, query, userID, startTime, endTime)
	if err != nil {
		return nil, err
	}
	defer func() {
		// 保持主错误优先；仅在无错误时回传 Close 失败。
		// 同时清空返回值，避免误用不完整结果。
		if closeErr := rows.Close(); closeErr != nil && err == nil {
			err = closeErr
			results = nil
		}
	}()

	results, err = scanUserTrendRows(rows)
	if err != nil {
		return nil, err
	}
	return results, nil
}

// GetUserModelStats 获取指定用户的模型统计
func (r *usageLogRepository) GetUserModelStats(ctx context.Context, userID int64, startTime, endTime time.Time) (results []ModelStat, err error) {
	return r.getModelStatsWithFiltersBySource(ctx, startTime, endTime, userID, 0, 0, 0, "", nil, nil, nil, usagestats.ModelSourceRequested, "", nil, nil)
}

// UsageLogFilters represents filters for usage log queries
type UsageLogFilters = usagestats.UsageLogFilters

// ListWithFilters lists usage logs with optional filters (for admin)
func (r *usageLogRepository) ListWithFilters(ctx context.Context, params pagination.PaginationParams, filters UsageLogFilters) ([]service.UsageLog, *pagination.PaginationResult, error) {
	conditions := make([]string, 0, 9)
	args := make([]any, 0, 9)

	if filters.UserID > 0 {
		conditions = append(conditions, fmt.Sprintf("user_id = $%d", len(args)+1))
		args = append(args, filters.UserID)
	}
	if filters.APIKeyID > 0 {
		conditions = append(conditions, fmt.Sprintf("api_key_id = $%d", len(args)+1))
		args = append(args, filters.APIKeyID)
	}
	if filters.AccountID > 0 {
		conditions = append(conditions, fmt.Sprintf("account_id = $%d", len(args)+1))
		args = append(args, filters.AccountID)
	}
	if filters.GroupID > 0 {
		conditions = append(conditions, fmt.Sprintf("group_id = $%d", len(args)+1))
		args = append(args, filters.GroupID)
	}
	if requestID := strings.TrimSpace(filters.RequestID); requestID != "" {
		conditions = append(conditions, fmt.Sprintf("request_id = $%d", len(args)+1))
		args = append(args, requestID)
	}
	conditions, args = appendUsageLogModelWhereCondition(conditions, args, filters.Model, filters.ModelFilterSource)
	conditions, args = appendRequestTypeOrStreamWhereCondition(conditions, args, filters.RequestType, filters.Stream)
	conditions, args = appendNativeCompactionV2WhereCondition(conditions, args, filters.NativeCompactionV2, "")
	if filters.BillingType != nil {
		conditions = append(conditions, fmt.Sprintf("billing_type = $%d", len(args)+1))
		args = append(args, int16(*filters.BillingType))
	}
	conditions, args = appendUsageLogBillingModeWhereCondition(conditions, args, filters.BillingMode)
	conditions, args = appendUpstreamModelMismatchWhereCondition(conditions, args, filters.UpstreamModelMismatch, "")
	if filters.StartTime != nil {
		conditions = append(conditions, fmt.Sprintf("created_at >= $%d", len(args)+1))
		args = append(args, *filters.StartTime)
	}
	if filters.EndTime != nil {
		conditions = append(conditions, fmt.Sprintf("created_at < $%d", len(args)+1))
		args = append(args, *filters.EndTime)
	}

	whereClause := buildWhere(conditions)
	var (
		logs []service.UsageLog
		page *pagination.PaginationResult
		err  error
	)
	if shouldUseFastUsageLogTotal(filters) {
		logs, page, err = r.listUsageLogsWithFastPagination(ctx, whereClause, args, params)
	} else {
		logs, page, err = r.listUsageLogsWithPagination(ctx, whereClause, args, params)
	}
	if err != nil {
		return nil, nil, err
	}

	if err := r.hydrateUsageLogAssociations(ctx, logs); err != nil {
		return nil, nil, err
	}
	return logs, page, nil
}

func shouldUseFastUsageLogTotal(filters UsageLogFilters) bool {
	if filters.ExactTotal {
		return false
	}
	// 强选择过滤下记录集通常较小，保留精确总数。
	return filters.UserID == 0 && filters.APIKeyID == 0 && filters.AccountID == 0 && filters.UpstreamModelMismatch == nil
}

// UsageStats represents usage statistics
type UsageStats = usagestats.UsageStats

// BatchUserUsageStats represents usage stats for a single user
type BatchUserUsageStats = usagestats.BatchUserUsageStats

// PlatformUsage represents per-platform usage breakdown
type PlatformUsage = usagestats.PlatformUsage

func normalizePositiveInt64IDs(ids []int64) []int64 {
	if len(ids) == 0 {
		return nil
	}
	seen := make(map[int64]struct{}, len(ids))
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id <= 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

// GetBatchUserUsageStats gets today and total actual_cost for multiple users within a time range.
// If startTime is zero, defaults to 30 days ago.
func (r *usageLogRepository) GetBatchUserUsageStats(ctx context.Context, userIDs []int64, startTime, endTime time.Time) (map[int64]*BatchUserUsageStats, error) {
	result := make(map[int64]*BatchUserUsageStats)
	normalizedUserIDs := normalizePositiveInt64IDs(userIDs)
	if len(normalizedUserIDs) == 0 {
		return result, nil
	}

	// 默认最近 30 天
	if startTime.IsZero() {
		startTime = time.Now().AddDate(0, 0, -30)
	}
	if endTime.IsZero() {
		endTime = time.Now()
	}

	for _, id := range normalizedUserIDs {
		result[id] = &BatchUserUsageStats{UserID: id}
	}

	// GROUP BY (user_id, effective_platform) 一次查询同时得到总值与按平台拆分。
	// 应用层把同一 user_id 的多行累加为总值，并把非空 platform 行收集到 ByPlatform。
	query := `
		SELECT
			ul.user_id,
			` + usageLogEffectivePlatformExpr + ` as platform,
			COALESCE(SUM(CASE WHEN ul.billing_status = 'applied' THEN ul.actual_cost ELSE 0 END) FILTER (WHERE ul.created_at >= $2 AND ul.created_at < $3), 0) as total_cost,
			COALESCE(SUM(CASE WHEN ul.billing_status = 'applied' THEN ul.actual_cost ELSE 0 END) FILTER (WHERE ul.created_at >= $4), 0) as today_cost
		FROM usage_logs ul
		LEFT JOIN groups g ON g.id = ul.group_id
		LEFT JOIN accounts a ON a.id = ul.account_id
		WHERE ul.user_id = ANY($1)
		  AND ul.created_at >= LEAST($2, $4)
		  AND ` + usageLogSuccessFilterUL + `
		GROUP BY ul.user_id, ` + usageLogEffectivePlatformExpr + `
	`
	today := timezone.Today()
	rows, err := r.sql.QueryContext(ctx, query, pq.Array(normalizedUserIDs), startTime, endTime, today)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var userID int64
		var platform sql.NullString
		var total float64
		var todayTotal float64
		if err := rows.Scan(&userID, &platform, &total, &todayTotal); err != nil {
			_ = rows.Close()
			return nil, err
		}
		stats, ok := result[userID]
		if !ok {
			continue
		}
		stats.TotalActualCost += total
		stats.TodayActualCost += todayTotal
		if platform.Valid && platform.String != "" {
			stats.ByPlatform = append(stats.ByPlatform, PlatformUsage{
				Platform:        platform.String,
				TotalActualCost: total,
				TodayActualCost: todayTotal,
			})
		}
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return result, nil
}

// BatchAPIKeyUsageStats represents usage stats for a single API key
type BatchAPIKeyUsageStats = usagestats.BatchAPIKeyUsageStats

// GetBatchAPIKeyUsageStats gets today and total actual_cost for multiple API keys within a time range.
// If startTime is zero, defaults to 30 days ago.
func (r *usageLogRepository) GetBatchAPIKeyUsageStats(ctx context.Context, apiKeyIDs []int64, startTime, endTime time.Time) (map[int64]*BatchAPIKeyUsageStats, error) {
	result := make(map[int64]*BatchAPIKeyUsageStats)
	normalizedAPIKeyIDs := normalizePositiveInt64IDs(apiKeyIDs)
	if len(normalizedAPIKeyIDs) == 0 {
		return result, nil
	}

	// 默认最近 30 天
	if startTime.IsZero() {
		startTime = time.Now().AddDate(0, 0, -30)
	}
	if endTime.IsZero() {
		endTime = time.Now()
	}

	for _, id := range normalizedAPIKeyIDs {
		result[id] = &BatchAPIKeyUsageStats{APIKeyID: id}
	}

	query := `
		SELECT
			api_key_id,
			COALESCE(SUM(CASE WHEN billing_status = 'applied' THEN actual_cost ELSE 0 END) FILTER (WHERE created_at >= $2 AND created_at < $3), 0) as total_cost,
			COALESCE(SUM(CASE WHEN billing_status = 'applied' THEN actual_cost ELSE 0 END) FILTER (WHERE created_at >= $4), 0) as today_cost
		FROM usage_logs
		WHERE api_key_id = ANY($1)
		  AND created_at >= LEAST($2, $4)
		GROUP BY api_key_id
	`
	today := timezone.Today()
	rows, err := r.sql.QueryContext(ctx, query, pq.Array(normalizedAPIKeyIDs), startTime, endTime, today)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var apiKeyID int64
		var total float64
		var todayTotal float64
		if err := rows.Scan(&apiKeyID, &total, &todayTotal); err != nil {
			_ = rows.Close()
			return nil, err
		}
		if stats, ok := result[apiKeyID]; ok {
			stats.TotalActualCost = total
			stats.TodayActualCost = todayTotal
		}
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return result, nil
}

// GetUsageTrendWithFilters returns usage trend data with optional filters
func (r *usageLogRepository) GetUsageTrendWithFilters(ctx context.Context, startTime, endTime time.Time, granularity string, userID, apiKeyID, accountID, groupID int64, model string, requestType *int16, stream *bool, billingType *int8) (results []TrendDataPoint, err error) {
	return r.getUsageTrendWithFilters(ctx, startTime, endTime, granularity, userID, apiKeyID, accountID, groupID, model, "", requestType, stream, billingType, "", nil, nil, "", false)
}

func (r *usageLogRepository) GetUsageTrendWithUsageFilters(ctx context.Context, startTime, endTime time.Time, granularity string, filters UsageLogFilters) (results []TrendDataPoint, err error) {
	return r.getUsageTrendWithFilters(ctx, startTime, endTime, granularity, filters.UserID, filters.APIKeyID, filters.AccountID, filters.GroupID, filters.Model, filters.ModelFilterSource, filters.RequestType, filters.Stream, filters.BillingType, filters.BillingMode, filters.UpstreamModelMismatch, filters.NativeCompactionV2, filters.TrendTimezone, filters.IncludeModelSpend)
}

func (r *usageLogRepository) getUsageTrendWithFilters(ctx context.Context, startTime, endTime time.Time, granularity string, userID, apiKeyID, accountID, groupID int64, model, modelSource string, requestType *int16, stream *bool, billingType *int8, billingMode string, upstreamModelMismatch, nativeCompactionV2 *bool, trendTimezone string, includeModelSpend bool) (results []TrendDataPoint, err error) {
	includeModelSpend = includeModelSpend && userID > 0
	if upstreamModelMismatch == nil && nativeCompactionV2 == nil && shouldUsePreaggregatedTrend(granularity, userID, apiKeyID, accountID, groupID, model, requestType, stream, billingType, billingMode) {
		aggregated, aggregatedErr := r.getUsageTrendFromAggregates(ctx, startTime, endTime, granularity)
		if aggregatedErr == nil && len(aggregated) > 0 {
			return aggregated, nil
		}
	}

	dateFormat := safeDateFormat(granularity)
	spendColumns := ""
	args := []any{startTime, endTime}
	bucketTimestamp := "created_at"
	if userID > 0 {
		spendColumns = userTrendSpendColumns()
		if trendTimezone != "" {
			bucketTimestamp = "created_at AT TIME ZONE $3"
			args = append(args, trendTimezone)
		}
	}

	modelColumn := ""
	if includeModelSpend {
		modelColumn = resolveModelDimensionExpression(usagestats.ModelSourceRequested) + " AS requested_model_name,"
	}
	query := fmt.Sprintf(`
		SELECT
			TO_CHAR(%s, '%s') as date,
			%s
			COUNT(*) as requests,
			COALESCE(SUM(input_tokens), 0) as input_tokens,
			COALESCE(SUM(output_tokens), 0) as output_tokens,
			COALESCE(SUM(cache_creation_tokens), 0) as cache_creation_tokens,
			COALESCE(SUM(cache_read_tokens), 0) as cache_read_tokens,
			COALESCE(SUM(input_tokens + output_tokens + cache_creation_tokens + cache_read_tokens), 0) as total_tokens,
			COALESCE(SUM(total_cost), 0) as cost,
			`+usageLogAppliedActualCostExpr+` as actual_cost`+spendColumns+`
		FROM usage_logs
		WHERE created_at >= $1 AND created_at < $2
	`, bucketTimestamp, dateFormat, modelColumn)

	if userID > 0 {
		query += fmt.Sprintf(" AND user_id = $%d", len(args)+1)
		args = append(args, userID)
	}
	if apiKeyID > 0 {
		query += fmt.Sprintf(" AND api_key_id = $%d", len(args)+1)
		args = append(args, apiKeyID)
	}
	if accountID > 0 {
		query += fmt.Sprintf(" AND account_id = $%d", len(args)+1)
		args = append(args, accountID)
	}
	if groupID > 0 {
		query += fmt.Sprintf(" AND group_id = $%d", len(args)+1)
		args = append(args, groupID)
	}
	query, args = appendUsageLogModelQueryFilter(query, args, model, modelSource)
	query, args = appendRequestTypeOrStreamQueryFilter(query, args, requestType, stream)
	query, args = appendNativeCompactionV2QueryFilter(query, args, nativeCompactionV2, "")
	if billingType != nil {
		query += fmt.Sprintf(" AND billing_type = $%d", len(args)+1)
		args = append(args, int16(*billingType))
	}
	query, args = appendUsageLogBillingModeQueryFilter(query, args, billingMode, "")
	query, args = appendUpstreamModelMismatchQueryFilter(query, args, upstreamModelMismatch, "")
	if includeModelSpend {
		query = userTrendWithModelSpend(query)
	} else {
		query += " GROUP BY date ORDER BY date ASC"
	}

	rows, err := r.sql.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() {
		// 保持主错误优先；仅在无错误时回传 Close 失败。
		// 同时清空返回值，避免误用不完整结果。
		if closeErr := rows.Close(); closeErr != nil && err == nil {
			err = closeErr
			results = nil
		}
	}()

	if userID > 0 {
		results, err = scanUserTrendRowsWithModelSpend(rows, includeModelSpend)
	} else {
		results, err = scanTrendRows(rows)
	}
	if err != nil {
		return nil, err
	}
	return results, nil
}

func shouldUsePreaggregatedTrend(granularity string, userID, apiKeyID, accountID, groupID int64, model string, requestType *int16, stream *bool, billingType *int8, billingMode string) bool {
	if granularity != "day" && granularity != "hour" {
		return false
	}
	return userID == 0 &&
		apiKeyID == 0 &&
		accountID == 0 &&
		groupID == 0 &&
		model == "" &&
		requestType == nil &&
		stream == nil &&
		billingType == nil &&
		billingMode == ""
}

func (r *usageLogRepository) getUsageTrendFromAggregates(ctx context.Context, startTime, endTime time.Time, granularity string) (results []TrendDataPoint, err error) {
	dateFormat := safeDateFormat(granularity)
	query := ""
	args := []any{startTime, endTime}

	switch granularity {
	case "hour":
		query = fmt.Sprintf(`
			SELECT
				TO_CHAR(bucket_start, '%s') as date,
				total_requests as requests,
				input_tokens,
				output_tokens,
				cache_creation_tokens,
				cache_read_tokens,
				(input_tokens + output_tokens + cache_creation_tokens + cache_read_tokens) as total_tokens,
				total_cost as cost,
				actual_cost
			FROM usage_dashboard_hourly
			WHERE bucket_start >= $1 AND bucket_start < $2
			ORDER BY bucket_start ASC
		`, dateFormat)
	case "day":
		query = fmt.Sprintf(`
			SELECT
				TO_CHAR(bucket_date::timestamp, '%s') as date,
				total_requests as requests,
				input_tokens,
				output_tokens,
				cache_creation_tokens,
				cache_read_tokens,
				(input_tokens + output_tokens + cache_creation_tokens + cache_read_tokens) as total_tokens,
				total_cost as cost,
				actual_cost
			FROM usage_dashboard_daily
			WHERE bucket_date >= $1::date AND bucket_date < $2::date
			ORDER BY bucket_date ASC
		`, dateFormat)
	default:
		return nil, nil
	}

	rows, err := r.sql.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil && err == nil {
			err = closeErr
			results = nil
		}
	}()

	results, err = scanTrendRows(rows)
	if err != nil {
		return nil, err
	}
	return results, nil
}

// GetModelStatsWithFilters returns model statistics with optional filters
func (r *usageLogRepository) GetModelStatsWithFilters(ctx context.Context, startTime, endTime time.Time, userID, apiKeyID, accountID, groupID int64, requestType *int16, stream *bool, billingType *int8) (results []ModelStat, err error) {
	return r.getModelStatsWithFiltersBySource(ctx, startTime, endTime, userID, apiKeyID, accountID, groupID, "", requestType, stream, billingType, usagestats.ModelSourceRequested, "", nil, nil)
}

// GetModelStatsWithFiltersBySource returns model statistics with optional filters and model source dimension.
// source: requested | upstream | mapping.
func (r *usageLogRepository) GetModelStatsWithFiltersBySource(ctx context.Context, startTime, endTime time.Time, userID, apiKeyID, accountID, groupID int64, requestType *int16, stream *bool, billingType *int8, source string) (results []ModelStat, err error) {
	return r.getModelStatsWithFiltersBySource(ctx, startTime, endTime, userID, apiKeyID, accountID, groupID, "", requestType, stream, billingType, source, "", nil, nil)
}

func (r *usageLogRepository) GetModelStatsWithUsageFiltersBySource(ctx context.Context, startTime, endTime time.Time, filters UsageLogFilters, source string) (results []ModelStat, err error) {
	return r.getModelStatsWithFiltersBySource(ctx, startTime, endTime, filters.UserID, filters.APIKeyID, filters.AccountID, filters.GroupID, filters.Model, filters.RequestType, filters.Stream, filters.BillingType, source, filters.BillingMode, filters.UpstreamModelMismatch, filters.NativeCompactionV2)
}

func (r *usageLogRepository) getModelStatsWithFiltersBySource(ctx context.Context, startTime, endTime time.Time, userID, apiKeyID, accountID, groupID int64, model string, requestType *int16, stream *bool, billingType *int8, source, billingMode string, upstreamModelMismatch, nativeCompactionV2 *bool) (results []ModelStat, err error) {
	modelExpr := resolveModelDimensionExpression(source)

	query := fmt.Sprintf(`
		SELECT
			%s as model,
			COUNT(*) as requests,
			COALESCE(SUM(input_tokens), 0) as input_tokens,
			COALESCE(SUM(output_tokens), 0) as output_tokens,
			COALESCE(SUM(cache_creation_tokens), 0) as cache_creation_tokens,
			COALESCE(SUM(cache_read_tokens), 0) as cache_read_tokens,
			COALESCE(SUM(input_tokens + output_tokens + cache_creation_tokens + cache_read_tokens), 0) as total_tokens,
			COALESCE(SUM(total_cost), 0) as cost,
			%s
		FROM usage_logs
		WHERE created_at >= $1 AND created_at < $2
	`, modelExpr, usageLogDistributionCosts)

	args := []any{startTime, endTime}
	if userID > 0 {
		query += fmt.Sprintf(" AND user_id = $%d", len(args)+1)
		args = append(args, userID)
	}
	if apiKeyID > 0 {
		query += fmt.Sprintf(" AND api_key_id = $%d", len(args)+1)
		args = append(args, apiKeyID)
	}
	if accountID > 0 {
		query += fmt.Sprintf(" AND account_id = $%d", len(args)+1)
		args = append(args, accountID)
	}
	if groupID > 0 {
		query += fmt.Sprintf(" AND group_id = $%d", len(args)+1)
		args = append(args, groupID)
	}
	if strings.TrimSpace(model) != "" {
		query += fmt.Sprintf(" AND %s = $%d", modelExpr, len(args)+1)
		args = append(args, model)
	}
	query, args = appendRequestTypeOrStreamQueryFilter(query, args, requestType, stream)
	query, args = appendNativeCompactionV2QueryFilter(query, args, nativeCompactionV2, "")
	if billingType != nil {
		query += fmt.Sprintf(" AND billing_type = $%d", len(args)+1)
		args = append(args, int16(*billingType))
	}
	query, args = appendUsageLogBillingModeQueryFilter(query, args, billingMode, "")
	query, args = appendUpstreamModelMismatchQueryFilter(query, args, upstreamModelMismatch, "")
	query += fmt.Sprintf(" GROUP BY %s ORDER BY total_tokens DESC", modelExpr)

	rows, err := r.sql.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() {
		// 保持主错误优先；仅在无错误时回传 Close 失败。
		// 同时清空返回值，避免误用不完整结果。
		if closeErr := rows.Close(); closeErr != nil && err == nil {
			err = closeErr
			results = nil
		}
	}()

	results, err = scanModelStatsRows(rows)
	if err != nil {
		return nil, err
	}
	return results, nil
}

// GetGroupStatsWithFilters returns group usage statistics with optional filters
func (r *usageLogRepository) GetGroupStatsWithFilters(ctx context.Context, startTime, endTime time.Time, userID, apiKeyID, accountID, groupID int64, requestType *int16, stream *bool, billingType *int8) (results []usagestats.GroupStat, err error) {
	return r.getGroupStatsWithFilters(ctx, startTime, endTime, userID, apiKeyID, accountID, groupID, "", requestType, stream, billingType, "", nil, nil)
}

func (r *usageLogRepository) GetGroupStatsWithUsageFilters(ctx context.Context, startTime, endTime time.Time, filters UsageLogFilters) (results []usagestats.GroupStat, err error) {
	return r.getGroupStatsWithFilters(ctx, startTime, endTime, filters.UserID, filters.APIKeyID, filters.AccountID, filters.GroupID, filters.Model, filters.RequestType, filters.Stream, filters.BillingType, filters.BillingMode, filters.UpstreamModelMismatch, filters.NativeCompactionV2)
}

func (r *usageLogRepository) getGroupStatsWithFilters(ctx context.Context, startTime, endTime time.Time, userID, apiKeyID, accountID, groupID int64, model string, requestType *int16, stream *bool, billingType *int8, billingMode string, upstreamModelMismatch, nativeCompactionV2 *bool) (results []usagestats.GroupStat, err error) {
	query := `
		SELECT
			COALESCE(ul.group_id, 0) as group_id,
			COALESCE(g.name, '') as group_name,
			COUNT(*) as requests,
			COALESCE(SUM(ul.input_tokens + ul.output_tokens + ul.cache_creation_tokens + ul.cache_read_tokens), 0) as total_tokens,
			COALESCE(SUM(ul.total_cost), 0) as cost,
			` + usageLogAppliedActualCostExprUL + ` as actual_cost,
			COALESCE(SUM(COALESCE(ul.account_stats_cost, ul.total_cost) * COALESCE(ul.account_rate_multiplier, 1)), 0) as account_cost,
			COALESCE(SUM(ul.input_tokens), 0) as input_tokens,
			COALESCE(SUM(ul.cache_read_tokens), 0) as cache_read_tokens
		FROM usage_logs ul
		LEFT JOIN groups g ON g.id = ul.group_id
		WHERE ul.created_at >= $1 AND ul.created_at < $2
	`

	args := []any{startTime, endTime}
	if userID > 0 {
		query += fmt.Sprintf(" AND ul.user_id = $%d", len(args)+1)
		args = append(args, userID)
	}
	if apiKeyID > 0 {
		query += fmt.Sprintf(" AND ul.api_key_id = $%d", len(args)+1)
		args = append(args, apiKeyID)
	}
	if accountID > 0 {
		query += fmt.Sprintf(" AND ul.account_id = $%d", len(args)+1)
		args = append(args, accountID)
	}
	if groupID > 0 {
		query += fmt.Sprintf(" AND ul.group_id = $%d", len(args)+1)
		args = append(args, groupID)
	}
	if strings.TrimSpace(model) != "" {
		modelExpr := resolveModelDimensionExpressionWithAlias(usagestats.ModelSourceRequested, "ul")
		query += fmt.Sprintf(" AND %s = $%d", modelExpr, len(args)+1)
		args = append(args, model)
	}
	query, args = appendRequestTypeOrStreamQueryFilter(query, args, requestType, stream)
	query, args = appendNativeCompactionV2QueryFilter(query, args, nativeCompactionV2, "ul")
	if billingType != nil {
		query += fmt.Sprintf(" AND ul.billing_type = $%d", len(args)+1)
		args = append(args, int16(*billingType))
	}
	query, args = appendUsageLogBillingModeQueryFilter(query, args, billingMode, "ul")
	query, args = appendUpstreamModelMismatchQueryFilter(query, args, upstreamModelMismatch, "ul")
	query += " GROUP BY ul.group_id, g.name ORDER BY total_tokens DESC"

	rows, err := r.sql.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil && err == nil {
			err = closeErr
			results = nil
		}
	}()

	results = make([]usagestats.GroupStat, 0)
	for rows.Next() {
		var row usagestats.GroupStat
		if err := rows.Scan(
			&row.GroupID,
			&row.GroupName,
			&row.Requests,
			&row.TotalTokens,
			&row.Cost,
			&row.ActualCost,
			&row.AccountCost,
			&row.InputTokens,
			&row.CacheReadTokens,
		); err != nil {
			return nil, err
		}
		results = append(results, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return results, nil
}

// GetUserBreakdownStats returns per-user usage breakdown within a specific dimension.
func (r *usageLogRepository) GetUserBreakdownStats(ctx context.Context, startTime, endTime time.Time, dim usagestats.UserBreakdownDimension, limit int) (results []usagestats.UserBreakdownItem, err error) {
	query := `
		SELECT
			COALESCE(ul.user_id, 0) as user_id,
			COALESCE(u.email, '') as email,
			COUNT(*) as requests,
			COALESCE(SUM(ul.input_tokens), 0) as input_tokens,
			COALESCE(SUM(ul.output_tokens), 0) as output_tokens,
			COALESCE(SUM(ul.cache_creation_tokens + ul.cache_read_tokens), 0) as cache_tokens,
			COALESCE(SUM(ul.input_tokens + ul.output_tokens + ul.cache_creation_tokens + ul.cache_read_tokens), 0) as total_tokens,
			COALESCE(SUM(ul.total_cost), 0) as cost,
			` + usageLogAppliedActualCostExprUL + ` as actual_cost,
			COALESCE(SUM(COALESCE(ul.account_stats_cost, ul.total_cost) * COALESCE(ul.account_rate_multiplier, 1)), 0) as account_cost
		FROM usage_logs ul
		LEFT JOIN users u ON u.id = ul.user_id
		WHERE ul.created_at >= $1 AND ul.created_at < $2
	`
	args := []any{startTime, endTime}

	if dim.GroupID > 0 {
		query += fmt.Sprintf(" AND ul.group_id = $%d", len(args)+1)
		args = append(args, dim.GroupID)
	}
	if dim.Model != "" {
		query += fmt.Sprintf(" AND %s = $%d", resolveModelDimensionExpression(dim.ModelType), len(args)+1)
		args = append(args, dim.Model)
	}
	if dim.Endpoint != "" {
		col := resolveEndpointColumn(dim.EndpointType)
		query += fmt.Sprintf(" AND %s = $%d", col, len(args)+1)
		args = append(args, dim.Endpoint)
	}
	if dim.UserID > 0 {
		query += fmt.Sprintf(" AND ul.user_id = $%d", len(args)+1)
		args = append(args, dim.UserID)
	}
	if dim.APIKeyID > 0 {
		query += fmt.Sprintf(" AND ul.api_key_id = $%d", len(args)+1)
		args = append(args, dim.APIKeyID)
	}
	if dim.AccountID > 0 {
		query += fmt.Sprintf(" AND ul.account_id = $%d", len(args)+1)
		args = append(args, dim.AccountID)
	}
	if dim.RequestType != nil {
		condition, conditionArgs := buildRequestTypeFilterConditionWithAlias(len(args)+1, *dim.RequestType, "ul")
		query += " AND " + condition
		args = append(args, conditionArgs...)
	}
	if dim.Stream != nil {
		query += fmt.Sprintf(" AND ul.stream = $%d", len(args)+1)
		args = append(args, *dim.Stream)
	}
	query, args = appendNativeCompactionV2QueryFilter(query, args, dim.NativeCompactionV2, "ul")
	if dim.BillingType != nil {
		query += fmt.Sprintf(" AND ul.billing_type = $%d", len(args)+1)
		args = append(args, *dim.BillingType)
	}

	query += " GROUP BY ul.user_id, u.email ORDER BY " + userBreakdownSortColumn(dim.SortBy) + " DESC, ul.user_id ASC"
	if limit > 0 {
		query += fmt.Sprintf(" LIMIT %d", limit)
	}

	rows, err := r.sql.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil && err == nil {
			err = closeErr
			results = nil
		}
	}()

	results = make([]usagestats.UserBreakdownItem, 0)
	for rows.Next() {
		var row usagestats.UserBreakdownItem
		if err := rows.Scan(
			&row.UserID,
			&row.Email,
			&row.Requests,
			&row.InputTokens,
			&row.OutputTokens,
			&row.CacheTokens,
			&row.TotalTokens,
			&row.Cost,
			&row.ActualCost,
			&row.AccountCost,
		); err != nil {
			return nil, err
		}
		results = append(results, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return results, nil
}

func userBreakdownSortColumn(sortBy string) string {
	switch strings.ToLower(strings.TrimSpace(sortBy)) {
	case "requests":
		return "requests"
	case "input_tokens":
		return "input_tokens"
	case "output_tokens":
		return "output_tokens"
	case "cache_tokens":
		return "cache_tokens"
	case "total_tokens":
		return "total_tokens"
	case "actual_cost":
		return "actual_cost"
	default:
		return "actual_cost"
	}
}

// GetAllGroupUsageSummary returns service-timezone today, yesterday, and retained total costs.
func (r *usageLogRepository) GetAllGroupUsageSummary(ctx context.Context, todayStart time.Time) ([]usagestats.GroupUsageSummary, error) {
	return r.getAllGroupUsageSummaryFromRollups(ctx, todayStart)
}

// resolveModelDimensionExpression maps model source type to a safe SQL expression.
func resolveModelDimensionExpression(modelType string) string {
	return resolveModelDimensionExpressionWithAlias(modelType, "")
}

func resolveModelDimensionExpressionWithAlias(modelType, alias string) string {
	column := func(name string) string {
		if alias == "" {
			return name
		}
		return alias + "." + name
	}
	requestedExpr := fmt.Sprintf("COALESCE(NULLIF(TRIM(%s), ''), %s)", column("requested_model"), column("model"))
	switch usagestats.NormalizeModelSource(modelType) {
	case usagestats.ModelSourceUpstream:
		return fmt.Sprintf("COALESCE(NULLIF(TRIM(%s), ''), %s)", column("upstream_model"), requestedExpr)
	case usagestats.ModelSourceMapping:
		return fmt.Sprintf("(%s || ' -> ' || COALESCE(NULLIF(TRIM(%s), ''), %s))", requestedExpr, column("upstream_model"), requestedExpr)
	default:
		return requestedExpr
	}
}

// resolveEndpointColumn maps endpoint type to the corresponding DB column name.
func resolveEndpointColumn(endpointType string) string {
	switch endpointType {
	case "upstream":
		return "ul.upstream_endpoint"
	case "path":
		return "ul.inbound_endpoint || ' -> ' || ul.upstream_endpoint"
	default:
		return "ul.inbound_endpoint"
	}
}

// GetGlobalStats gets usage statistics for all users within a time range
func (r *usageLogRepository) GetGlobalStats(ctx context.Context, startTime, endTime time.Time) (*UsageStats, error) {
	query := `
		SELECT
			COUNT(*) as total_requests,
			COALESCE(SUM(input_tokens), 0) as total_input_tokens,
			COALESCE(SUM(output_tokens), 0) as total_output_tokens,
			COALESCE(SUM(cache_creation_tokens + cache_read_tokens), 0) as total_cache_tokens,
			COALESCE(SUM(total_cost), 0) as total_cost,
			` + usageLogAppliedActualCostExpr + ` as total_actual_cost,
			COALESCE(AVG(duration_ms), 0) as avg_duration_ms
		FROM usage_logs
		WHERE created_at >= $1 AND created_at < $2
	`

	stats := &UsageStats{}
	if err := scanSingleRow(
		ctx,
		r.sql,
		query,
		[]any{startTime, endTime},
		&stats.TotalRequests,
		&stats.TotalInputTokens,
		&stats.TotalOutputTokens,
		&stats.TotalCacheTokens,
		&stats.TotalCost,
		&stats.TotalActualCost,
		&stats.AverageDurationMs,
	); err != nil {
		return nil, err
	}
	stats.TotalTokens = stats.TotalInputTokens + stats.TotalOutputTokens + stats.TotalCacheTokens
	return stats, nil
}

// GetStatsWithFilters gets usage statistics with optional filters
func (r *usageLogRepository) GetStatsWithFilters(ctx context.Context, filters UsageLogFilters) (*UsageStats, error) {
	conditions := make([]string, 0, 9)
	args := make([]any, 0, 9)

	if filters.UserID > 0 {
		conditions = append(conditions, fmt.Sprintf("user_id = $%d", len(args)+1))
		args = append(args, filters.UserID)
	}
	if filters.APIKeyID > 0 {
		conditions = append(conditions, fmt.Sprintf("api_key_id = $%d", len(args)+1))
		args = append(args, filters.APIKeyID)
	}
	if filters.AccountID > 0 {
		conditions = append(conditions, fmt.Sprintf("account_id = $%d", len(args)+1))
		args = append(args, filters.AccountID)
	}
	if filters.GroupID > 0 {
		conditions = append(conditions, fmt.Sprintf("group_id = $%d", len(args)+1))
		args = append(args, filters.GroupID)
	}
	conditions, args = appendUsageLogModelWhereCondition(conditions, args, filters.Model, filters.ModelFilterSource)
	conditions, args = appendRequestTypeOrStreamWhereCondition(conditions, args, filters.RequestType, filters.Stream)
	conditions, args = appendNativeCompactionV2WhereCondition(conditions, args, filters.NativeCompactionV2, "")
	if filters.BillingType != nil {
		conditions = append(conditions, fmt.Sprintf("billing_type = $%d", len(args)+1))
		args = append(args, int16(*filters.BillingType))
	}
	conditions, args = appendUsageLogBillingModeWhereCondition(conditions, args, filters.BillingMode)
	conditions, args = appendUpstreamModelMismatchWhereCondition(conditions, args, filters.UpstreamModelMismatch, "")
	if filters.StartTime != nil {
		conditions = append(conditions, fmt.Sprintf("created_at >= $%d", len(args)+1))
		args = append(args, *filters.StartTime)
	}
	if filters.EndTime != nil {
		conditions = append(conditions, fmt.Sprintf("created_at < $%d", len(args)+1))
		args = append(args, *filters.EndTime)
	}

	query := fmt.Sprintf(`
		SELECT
			COUNT(*) as total_requests,
			COALESCE(SUM(input_tokens), 0) as total_input_tokens,
			COALESCE(SUM(output_tokens), 0) as total_output_tokens,
			COALESCE(SUM(cache_creation_tokens + cache_read_tokens), 0) as total_cache_tokens,
			COALESCE(SUM(total_cost), 0) as total_cost,
			`+usageLogAppliedActualCostExpr+` as total_actual_cost,
			COALESCE(SUM(COALESCE(account_stats_cost, total_cost) * COALESCE(account_rate_multiplier, 1)), 0) as total_account_cost,
			COALESCE(AVG(duration_ms), 0) as avg_duration_ms
		FROM usage_logs
		%s
	`, buildWhere(conditions))

	stats := &UsageStats{}
	var totalAccountCost float64
	if err := scanSingleRow(
		ctx,
		r.sql,
		query,
		args,
		&stats.TotalRequests,
		&stats.TotalInputTokens,
		&stats.TotalOutputTokens,
		&stats.TotalCacheTokens,
		&stats.TotalCost,
		&stats.TotalActualCost,
		&totalAccountCost,
		&stats.AverageDurationMs,
	); err != nil {
		return nil, err
	}
	stats.TotalAccountCost = &totalAccountCost
	stats.TotalTokens = stats.TotalInputTokens + stats.TotalOutputTokens + stats.TotalCacheTokens

	start := time.Unix(0, 0).UTC()
	if filters.StartTime != nil {
		start = *filters.StartTime
	}
	end := time.Now().UTC()
	if filters.EndTime != nil {
		end = *filters.EndTime
	}

	endpoints, endpointErr := r.getEndpointStatsByColumnWithFilters(ctx, "inbound_endpoint", start, end, filters.UserID, filters.APIKeyID, filters.AccountID, filters.GroupID, filters.Model, filters.ModelFilterSource, filters.RequestType, filters.Stream, filters.BillingType, filters.BillingMode)
	if endpointErr != nil {
		logger.LegacyPrintf("repository.usage_log", "GetEndpointStatsWithFilters failed in GetStatsWithFilters: %v", endpointErr)
		endpoints = []EndpointStat{}
	}
	upstreamEndpoints, upstreamEndpointErr := r.getEndpointStatsByColumnWithFilters(ctx, "upstream_endpoint", start, end, filters.UserID, filters.APIKeyID, filters.AccountID, filters.GroupID, filters.Model, filters.ModelFilterSource, filters.RequestType, filters.Stream, filters.BillingType, filters.BillingMode)
	if upstreamEndpointErr != nil {
		logger.LegacyPrintf("repository.usage_log", "GetUpstreamEndpointStatsWithFilters failed in GetStatsWithFilters: %v", upstreamEndpointErr)
		upstreamEndpoints = []EndpointStat{}
	}
	endpointPaths, endpointPathErr := r.getEndpointPathStatsWithFilters(ctx, start, end, filters.UserID, filters.APIKeyID, filters.AccountID, filters.GroupID, filters.Model, filters.ModelFilterSource, filters.RequestType, filters.Stream, filters.BillingType, filters.BillingMode)
	if endpointPathErr != nil {
		logger.LegacyPrintf("repository.usage_log", "getEndpointPathStatsWithFilters failed in GetStatsWithFilters: %v", endpointPathErr)
		endpointPaths = []EndpointStat{}
	}
	stats.Endpoints = endpoints
	stats.UpstreamEndpoints = upstreamEndpoints
	stats.EndpointPaths = endpointPaths

	return stats, nil
}

// AccountUsageHistory represents daily usage history for an account
type AccountUsageHistory = usagestats.AccountUsageHistory

// AccountUsageSummary represents summary statistics for an account
type AccountUsageSummary = usagestats.AccountUsageSummary

// AccountUsageStatsResponse represents the full usage statistics response for an account
type AccountUsageStatsResponse = usagestats.AccountUsageStatsResponse

// EndpointStat represents endpoint usage statistics row.
type EndpointStat = usagestats.EndpointStat

func (r *usageLogRepository) getEndpointStatsByColumnWithFilters(ctx context.Context, endpointColumn string, startTime, endTime time.Time, userID, apiKeyID, accountID, groupID int64, model, modelSource string, requestType *int16, stream *bool, billingType *int8, billingMode string) (results []EndpointStat, err error) {
	query := fmt.Sprintf(`
		SELECT
			COALESCE(NULLIF(TRIM(%s), ''), 'unknown') AS endpoint,
			COUNT(*) AS requests,
			COALESCE(SUM(input_tokens + output_tokens + cache_creation_tokens + cache_read_tokens), 0) AS total_tokens,
			COALESCE(SUM(total_cost), 0) as cost,
			%s
		FROM usage_logs
		WHERE created_at >= $1 AND created_at < $2
	`, endpointColumn, usageLogDistributionCosts)

	args := []any{startTime, endTime}
	if userID > 0 {
		query += fmt.Sprintf(" AND user_id = $%d", len(args)+1)
		args = append(args, userID)
	}
	if apiKeyID > 0 {
		query += fmt.Sprintf(" AND api_key_id = $%d", len(args)+1)
		args = append(args, apiKeyID)
	}
	if accountID > 0 {
		query += fmt.Sprintf(" AND account_id = $%d", len(args)+1)
		args = append(args, accountID)
	}
	if groupID > 0 {
		query += fmt.Sprintf(" AND group_id = $%d", len(args)+1)
		args = append(args, groupID)
	}
	query, args = appendUsageLogModelQueryFilter(query, args, model, modelSource)
	query, args = appendRequestTypeOrStreamQueryFilter(query, args, requestType, stream)
	if billingType != nil {
		query += fmt.Sprintf(" AND billing_type = $%d", len(args)+1)
		args = append(args, int16(*billingType))
	}
	query, args = appendUsageLogBillingModeQueryFilter(query, args, billingMode, "")
	query += " GROUP BY endpoint ORDER BY requests DESC"

	rows, err := r.sql.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil && err == nil {
			err = closeErr
			results = nil
		}
	}()

	results = make([]EndpointStat, 0)
	for rows.Next() {
		var row EndpointStat
		if err := rows.Scan(&row.Endpoint, &row.Requests, &row.TotalTokens, &row.Cost, &row.ActualCost, &row.AccountCost); err != nil {
			return nil, err
		}
		results = append(results, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return results, nil
}

func (r *usageLogRepository) getEndpointPathStatsWithFilters(ctx context.Context, startTime, endTime time.Time, userID, apiKeyID, accountID, groupID int64, model, modelSource string, requestType *int16, stream *bool, billingType *int8, billingMode string) (results []EndpointStat, err error) {
	query := fmt.Sprintf(`
		SELECT
			CONCAT(
				COALESCE(NULLIF(TRIM(inbound_endpoint), ''), 'unknown'),
				' -> ',
				COALESCE(NULLIF(TRIM(upstream_endpoint), ''), 'unknown')
			) AS endpoint,
			COUNT(*) AS requests,
			COALESCE(SUM(input_tokens + output_tokens + cache_creation_tokens + cache_read_tokens), 0) AS total_tokens,
			COALESCE(SUM(total_cost), 0) as cost,
			%s
		FROM usage_logs
		WHERE created_at >= $1 AND created_at < $2
	`, usageLogDistributionCosts)

	args := []any{startTime, endTime}
	if userID > 0 {
		query += fmt.Sprintf(" AND user_id = $%d", len(args)+1)
		args = append(args, userID)
	}
	if apiKeyID > 0 {
		query += fmt.Sprintf(" AND api_key_id = $%d", len(args)+1)
		args = append(args, apiKeyID)
	}
	if accountID > 0 {
		query += fmt.Sprintf(" AND account_id = $%d", len(args)+1)
		args = append(args, accountID)
	}
	if groupID > 0 {
		query += fmt.Sprintf(" AND group_id = $%d", len(args)+1)
		args = append(args, groupID)
	}
	query, args = appendUsageLogModelQueryFilter(query, args, model, modelSource)
	query, args = appendRequestTypeOrStreamQueryFilter(query, args, requestType, stream)
	if billingType != nil {
		query += fmt.Sprintf(" AND billing_type = $%d", len(args)+1)
		args = append(args, int16(*billingType))
	}
	query, args = appendUsageLogBillingModeQueryFilter(query, args, billingMode, "")
	query += " GROUP BY endpoint ORDER BY requests DESC"

	rows, err := r.sql.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil && err == nil {
			err = closeErr
			results = nil
		}
	}()

	results = make([]EndpointStat, 0)
	for rows.Next() {
		var row EndpointStat
		if err := rows.Scan(&row.Endpoint, &row.Requests, &row.TotalTokens, &row.Cost, &row.ActualCost, &row.AccountCost); err != nil {
			return nil, err
		}
		results = append(results, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return results, nil
}

// GetEndpointStatsWithFilters returns inbound endpoint statistics with optional filters.
func (r *usageLogRepository) GetEndpointStatsWithFilters(ctx context.Context, startTime, endTime time.Time, userID, apiKeyID, accountID, groupID int64, model string, requestType *int16, stream *bool, billingType *int8) ([]EndpointStat, error) {
	return r.getEndpointStatsByColumnWithFilters(ctx, "inbound_endpoint", startTime, endTime, userID, apiKeyID, accountID, groupID, model, "", requestType, stream, billingType, "")
}

// GetUpstreamEndpointStatsWithFilters returns upstream endpoint statistics with optional filters.
func (r *usageLogRepository) GetUpstreamEndpointStatsWithFilters(ctx context.Context, startTime, endTime time.Time, userID, apiKeyID, accountID, groupID int64, model string, requestType *int16, stream *bool, billingType *int8) ([]EndpointStat, error) {
	return r.getEndpointStatsByColumnWithFilters(ctx, "upstream_endpoint", startTime, endTime, userID, apiKeyID, accountID, groupID, model, "", requestType, stream, billingType, "")
}

// GetAccountUsageStats returns comprehensive usage statistics for an account over a time range
func (r *usageLogRepository) GetAccountUsageStats(ctx context.Context, accountID int64, startTime, endTime time.Time) (resp *AccountUsageStatsResponse, err error) {
	daysCount := int(endTime.Sub(startTime).Hours()/24) + 1
	if daysCount <= 0 {
		daysCount = 30
	}

	query := `
		SELECT
			TO_CHAR(created_at, 'YYYY-MM-DD') as date,
			COUNT(*) as requests,
			COALESCE(SUM(input_tokens + output_tokens + cache_creation_tokens + cache_read_tokens), 0) as tokens,
			COALESCE(SUM(total_cost), 0) as cost,
			COALESCE(SUM(COALESCE(account_stats_cost, total_cost) * COALESCE(account_rate_multiplier, 1)), 0) as actual_cost,
			` + usageLogAppliedActualCostExpr + ` as user_cost
		FROM usage_logs
		WHERE account_id = $1 AND created_at >= $2 AND created_at < $3
		GROUP BY date
		ORDER BY date ASC
	`

	rows, err := r.sql.QueryContext(ctx, query, accountID, startTime, endTime)
	if err != nil {
		return nil, err
	}
	defer func() {
		// 保持主错误优先；仅在无错误时回传 Close 失败。
		// 同时清空返回值，避免误用不完整结果。
		if closeErr := rows.Close(); closeErr != nil && err == nil {
			err = closeErr
			resp = nil
		}
	}()

	history := make([]AccountUsageHistory, 0)
	for rows.Next() {
		var date string
		var requests int64
		var tokens int64
		var cost float64
		var actualCost float64
		var userCost float64
		if err = rows.Scan(&date, &requests, &tokens, &cost, &actualCost, &userCost); err != nil {
			return nil, err
		}
		t, _ := time.Parse("2006-01-02", date)
		history = append(history, AccountUsageHistory{
			Date:       date,
			Label:      t.Format("01/02"),
			Requests:   requests,
			Tokens:     tokens,
			Cost:       cost,
			ActualCost: actualCost,
			UserCost:   userCost,
		})
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}

	var totalAccountCost, totalUserCost, totalStandardCost float64
	var totalRequests, totalTokens int64
	var highestCostDay, highestRequestDay *AccountUsageHistory

	for i := range history {
		h := &history[i]
		totalAccountCost += h.ActualCost
		totalUserCost += h.UserCost
		totalStandardCost += h.Cost
		totalRequests += h.Requests
		totalTokens += h.Tokens

		if highestCostDay == nil || h.ActualCost > highestCostDay.ActualCost {
			highestCostDay = h
		}
		if highestRequestDay == nil || h.Requests > highestRequestDay.Requests {
			highestRequestDay = h
		}
	}

	actualDaysUsed := len(history)
	if actualDaysUsed == 0 {
		actualDaysUsed = 1
	}

	avgQuery := "SELECT COALESCE(AVG(duration_ms), 0) as avg_duration_ms FROM usage_logs WHERE account_id = $1 AND created_at >= $2 AND created_at < $3"
	var avgDuration float64
	if err := scanSingleRow(ctx, r.sql, avgQuery, []any{accountID, startTime, endTime}, &avgDuration); err != nil {
		return nil, err
	}

	summary := AccountUsageSummary{
		Days:              daysCount,
		ActualDaysUsed:    actualDaysUsed,
		TotalCost:         totalAccountCost,
		TotalUserCost:     totalUserCost,
		TotalStandardCost: totalStandardCost,
		TotalRequests:     totalRequests,
		TotalTokens:       totalTokens,
		AvgDailyCost:      totalAccountCost / float64(actualDaysUsed),
		AvgDailyUserCost:  totalUserCost / float64(actualDaysUsed),
		AvgDailyRequests:  float64(totalRequests) / float64(actualDaysUsed),
		AvgDailyTokens:    float64(totalTokens) / float64(actualDaysUsed),
		AvgDurationMs:     avgDuration,
	}

	todayStr := timezone.Now().Format("2006-01-02")
	for i := range history {
		if history[i].Date == todayStr {
			summary.Today = &struct {
				Date     string  `json:"date"`
				Cost     float64 `json:"cost"`
				UserCost float64 `json:"user_cost"`
				Requests int64   `json:"requests"`
				Tokens   int64   `json:"tokens"`
			}{
				Date:     history[i].Date,
				Cost:     history[i].ActualCost,
				UserCost: history[i].UserCost,
				Requests: history[i].Requests,
				Tokens:   history[i].Tokens,
			}
			break
		}
	}

	if highestCostDay != nil {
		summary.HighestCostDay = &struct {
			Date     string  `json:"date"`
			Label    string  `json:"label"`
			Cost     float64 `json:"cost"`
			UserCost float64 `json:"user_cost"`
			Requests int64   `json:"requests"`
		}{
			Date:     highestCostDay.Date,
			Label:    highestCostDay.Label,
			Cost:     highestCostDay.ActualCost,
			UserCost: highestCostDay.UserCost,
			Requests: highestCostDay.Requests,
		}
	}

	if highestRequestDay != nil {
		summary.HighestRequestDay = &struct {
			Date     string  `json:"date"`
			Label    string  `json:"label"`
			Requests int64   `json:"requests"`
			Cost     float64 `json:"cost"`
			UserCost float64 `json:"user_cost"`
		}{
			Date:     highestRequestDay.Date,
			Label:    highestRequestDay.Label,
			Requests: highestRequestDay.Requests,
			Cost:     highestRequestDay.ActualCost,
			UserCost: highestRequestDay.UserCost,
		}
	}

	models, err := r.GetModelStatsWithFilters(ctx, startTime, endTime, 0, 0, accountID, 0, nil, nil, nil)
	if err != nil {
		models = []ModelStat{}
	}
	endpoints, endpointErr := r.GetEndpointStatsWithFilters(ctx, startTime, endTime, 0, 0, accountID, 0, "", nil, nil, nil)
	if endpointErr != nil {
		logger.LegacyPrintf("repository.usage_log", "GetEndpointStatsWithFilters failed in GetAccountUsageStats: %v", endpointErr)
		endpoints = []EndpointStat{}
	}
	upstreamEndpoints, upstreamEndpointErr := r.GetUpstreamEndpointStatsWithFilters(ctx, startTime, endTime, 0, 0, accountID, 0, "", nil, nil, nil)
	if upstreamEndpointErr != nil {
		logger.LegacyPrintf("repository.usage_log", "GetUpstreamEndpointStatsWithFilters failed in GetAccountUsageStats: %v", upstreamEndpointErr)
		upstreamEndpoints = []EndpointStat{}
	}

	resp = &AccountUsageStatsResponse{
		History:           history,
		Summary:           summary,
		Models:            models,
		Endpoints:         endpoints,
		UpstreamEndpoints: upstreamEndpoints,
	}
	return resp, nil
}

func (r *usageLogRepository) listUsageLogsWithPagination(ctx context.Context, whereClause string, args []any, params pagination.PaginationParams) ([]service.UsageLog, *pagination.PaginationResult, error) {
	countQuery := "SELECT COUNT(*) FROM usage_logs " + whereClause
	var total int64
	if err := scanSingleRow(ctx, r.sql, countQuery, args, &total); err != nil {
		return nil, nil, err
	}

	limitPos := len(args) + 1
	offsetPos := len(args) + 2
	listArgs := append(append([]any{}, args...), params.Limit(), params.Offset())
	query := fmt.Sprintf("SELECT %s FROM usage_logs %s ORDER BY %s LIMIT $%d OFFSET $%d", usageLogSelectColumns, whereClause, usageLogOrderBy(params), limitPos, offsetPos)
	logs, err := r.queryUsageLogs(ctx, query, listArgs...)
	if err != nil {
		return nil, nil, err
	}
	return logs, paginationResultFromTotal(total, params), nil
}

func (r *usageLogRepository) listUsageLogsWithFastPagination(ctx context.Context, whereClause string, args []any, params pagination.PaginationParams) ([]service.UsageLog, *pagination.PaginationResult, error) {
	limit := params.Limit()
	offset := params.Offset()

	limitPos := len(args) + 1
	offsetPos := len(args) + 2
	listArgs := append(append([]any{}, args...), limit+1, offset)
	query := fmt.Sprintf("SELECT %s FROM usage_logs %s ORDER BY %s LIMIT $%d OFFSET $%d", usageLogSelectColumns, whereClause, usageLogOrderBy(params), limitPos, offsetPos)

	logs, err := r.queryUsageLogs(ctx, query, listArgs...)
	if err != nil {
		return nil, nil, err
	}

	hasMore := false
	if len(logs) > limit {
		hasMore = true
		logs = logs[:limit]
	}

	total := int64(offset) + int64(len(logs))
	if hasMore {
		// 只保证“还有下一页”，避免对超大表做全量 COUNT(*)。
		total = int64(offset) + int64(limit) + 1
	}

	return logs, paginationResultFromTotal(total, params), nil
}

func usageLogOrderBy(params pagination.PaginationParams) string {
	sortBy := strings.ToLower(strings.TrimSpace(params.SortBy))
	sortOrder := strings.ToUpper(params.NormalizedSortOrder(pagination.SortOrderDesc))

	var column string
	switch sortBy {
	case "model":
		column = "COALESCE(NULLIF(TRIM(requested_model), ''), model)"
	case "created_at":
		column = "created_at"
	default:
		column = "id"
	}

	if column == "id" {
		return fmt.Sprintf("id %s", sortOrder)
	}
	return fmt.Sprintf("%s %s, id %s", column, sortOrder, sortOrder)
}

func (r *usageLogRepository) queryUsageLogs(ctx context.Context, query string, args ...any) (logs []service.UsageLog, err error) {
	rows, err := r.sql.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() {
		// 保持主错误优先；仅在无错误时回传 Close 失败。
		// 同时清空返回值，避免误用不完整结果。
		if closeErr := rows.Close(); closeErr != nil && err == nil {
			err = closeErr
			logs = nil
		}
	}()

	logs = make([]service.UsageLog, 0)
	for rows.Next() {
		var log *service.UsageLog
		log, err = scanUsageLog(rows)
		if err != nil {
			return nil, err
		}
		logs = append(logs, *log)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	return logs, nil
}

func (r *usageLogRepository) hydrateUsageLogAssociations(ctx context.Context, logs []service.UsageLog) error {
	// 关联数据使用 Ent 批量加载，避免把复杂 SQL 继续膨胀。
	if len(logs) == 0 {
		return nil
	}

	ids := collectUsageLogIDs(logs)
	users, err := r.loadUsers(ctx, ids.userIDs)
	if err != nil {
		return err
	}
	apiKeys, err := r.loadAPIKeys(ctx, ids.apiKeyIDs)
	if err != nil {
		return err
	}
	accounts, err := r.loadAccounts(ctx, ids.accountIDs)
	if err != nil {
		return err
	}
	groups, err := r.loadGroups(ctx, ids.groupIDs)
	if err != nil {
		return err
	}
	subs, err := r.loadSubscriptions(ctx, ids.subscriptionIDs)
	if err != nil {
		return err
	}

	for i := range logs {
		if user, ok := users[logs[i].UserID]; ok {
			logs[i].User = user
		}
		if key, ok := apiKeys[logs[i].APIKeyID]; ok {
			logs[i].APIKey = key
		}
		if acc, ok := accounts[logs[i].AccountID]; ok {
			logs[i].Account = acc
		}
		if logs[i].GroupID != nil {
			if group, ok := groups[*logs[i].GroupID]; ok {
				logs[i].Group = group
			}
		}
		if logs[i].SubscriptionID != nil {
			if sub, ok := subs[*logs[i].SubscriptionID]; ok {
				logs[i].Subscription = sub
			}
		}
	}
	return nil
}

type usageLogIDs struct {
	userIDs         []int64
	apiKeyIDs       []int64
	accountIDs      []int64
	groupIDs        []int64
	subscriptionIDs []int64
}

func collectUsageLogIDs(logs []service.UsageLog) usageLogIDs {
	idSet := func() map[int64]struct{} { return make(map[int64]struct{}) }

	userIDs := idSet()
	apiKeyIDs := idSet()
	accountIDs := idSet()
	groupIDs := idSet()
	subscriptionIDs := idSet()

	for i := range logs {
		userIDs[logs[i].UserID] = struct{}{}
		apiKeyIDs[logs[i].APIKeyID] = struct{}{}
		accountIDs[logs[i].AccountID] = struct{}{}
		if logs[i].GroupID != nil {
			groupIDs[*logs[i].GroupID] = struct{}{}
		}
		if logs[i].SubscriptionID != nil {
			subscriptionIDs[*logs[i].SubscriptionID] = struct{}{}
		}
	}

	return usageLogIDs{
		userIDs:         setToSlice(userIDs),
		apiKeyIDs:       setToSlice(apiKeyIDs),
		accountIDs:      setToSlice(accountIDs),
		groupIDs:        setToSlice(groupIDs),
		subscriptionIDs: setToSlice(subscriptionIDs),
	}
}

func (r *usageLogRepository) loadUsers(ctx context.Context, ids []int64) (map[int64]*service.User, error) {
	out := make(map[int64]*service.User)
	if len(ids) == 0 {
		return out, nil
	}
	models, err := r.client.User.Query().Where(dbuser.IDIn(ids...)).All(ctx)
	if err != nil {
		return nil, err
	}
	for _, m := range models {
		out[m.ID] = userEntityToService(m)
	}
	return out, nil
}

func (r *usageLogRepository) loadAPIKeys(ctx context.Context, ids []int64) (map[int64]*service.APIKey, error) {
	out := make(map[int64]*service.APIKey)
	if len(ids) == 0 {
		return out, nil
	}
	models, err := r.client.APIKey.Query().Where(dbapikey.IDIn(ids...)).All(ctx)
	if err != nil {
		return nil, err
	}
	for _, m := range models {
		out[m.ID] = apiKeyEntityToService(m)
	}
	return out, nil
}

func (r *usageLogRepository) loadAccounts(ctx context.Context, ids []int64) (map[int64]*service.Account, error) {
	out := make(map[int64]*service.Account)
	if len(ids) == 0 {
		return out, nil
	}
	models, err := r.client.Account.Query().Where(dbaccount.IDIn(ids...)).All(ctx)
	if err != nil {
		return nil, err
	}
	for _, m := range models {
		out[m.ID] = accountEntityToService(m)
	}
	return out, nil
}

func (r *usageLogRepository) loadGroups(ctx context.Context, ids []int64) (map[int64]*service.Group, error) {
	out := make(map[int64]*service.Group)
	if len(ids) == 0 {
		return out, nil
	}
	models, err := r.client.Group.Query().Where(dbgroup.IDIn(ids...)).All(ctx)
	if err != nil {
		return nil, err
	}
	for _, m := range models {
		out[m.ID] = groupEntityToService(m)
	}
	return out, nil
}

func (r *usageLogRepository) loadSubscriptions(ctx context.Context, ids []int64) (map[int64]*service.UserSubscription, error) {
	out := make(map[int64]*service.UserSubscription)
	if len(ids) == 0 {
		return out, nil
	}
	models, err := r.client.UserSubscription.Query().Where(dbusersub.IDIn(ids...)).All(ctx)
	if err != nil {
		return nil, err
	}
	for _, m := range models {
		out[m.ID] = userSubscriptionEntityToService(m)
	}
	return out, nil
}

func scanUsageLog(scanner interface{ Scan(...any) error }) (*service.UsageLog, error) {
	var (
		id                        int64
		userID                    int64
		apiKeyID                  int64
		accountID                 int64
		requestID                 sql.NullString
		model                     string
		requestedModel            sql.NullString
		upstreamModel             sql.NullString
		upstreamResponseModel     sql.NullString
		upstreamModelMismatch     sql.NullBool
		groupID                   sql.NullInt64
		subscriptionID            sql.NullInt64
		inputTokens               int
		outputTokens              int
		cacheCreationTokens       int
		cacheReadTokens           int
		cacheCreation5m           int
		cacheCreation1h           int
		imageOutputTokens         int
		imageOutputCost           float64
		imageInputTokens          int
		imageInputCost            float64
		inputCost                 float64
		outputCost                float64
		cacheCreationCost         float64
		cacheReadCost             float64
		totalCost                 float64
		actualCost                float64
		rateMultiplier            float64
		longContextBillingApplied bool
		accountRateMultiplier     sql.NullFloat64
		billingType               int16
		requestTypeRaw            int16
		stream                    bool
		openaiWSMode              bool
		durationMs                sql.NullInt64
		firstTokenMs              sql.NullInt64
		userAgent                 sql.NullString
		ipAddress                 sql.NullString
		sessionID                 sql.NullString
		nativeCompactionV2        bool
		imageCount                int
		imageSize                 sql.NullString
		imageInputSize            sql.NullString
		imageOutputSize           sql.NullString
		imageSizeSource           sql.NullString
		imageSizeBreakdown        sql.NullString
		serviceTier               sql.NullString
		reasoningEffort           sql.NullString
		inboundEndpoint           sql.NullString
		upstreamEndpoint          sql.NullString
		cacheTTLOverridden        bool
		channelID                 sql.NullInt64
		modelMappingChain         sql.NullString
		billingTier               sql.NullString
		billingMode               sql.NullString
		accountStatsCost          sql.NullFloat64
		mediaType                 sql.NullString
		createdAt                 time.Time
		billingStatus             sql.NullString
		billingError              sql.NullString
	)

	if err := scanner.Scan(
		&id,
		&userID,
		&apiKeyID,
		&accountID,
		&requestID,
		&model,
		&requestedModel,
		&upstreamModel,
		&upstreamResponseModel,
		&upstreamModelMismatch,
		&groupID,
		&subscriptionID,
		&inputTokens,
		&outputTokens,
		&cacheCreationTokens,
		&cacheReadTokens,
		&cacheCreation5m,
		&cacheCreation1h,
		&imageOutputTokens,
		&imageOutputCost,
		&imageInputTokens,
		&imageInputCost,
		&inputCost,
		&outputCost,
		&cacheCreationCost,
		&cacheReadCost,
		&totalCost,
		&actualCost,
		&rateMultiplier,
		&longContextBillingApplied,
		&accountRateMultiplier,
		&billingType,
		&requestTypeRaw,
		&stream,
		&openaiWSMode,
		&durationMs,
		&firstTokenMs,
		&userAgent,
		&ipAddress,
		&sessionID,
		&nativeCompactionV2,
		&imageCount,
		&imageSize,
		&imageInputSize,
		&imageOutputSize,
		&imageSizeSource,
		&imageSizeBreakdown,
		&serviceTier,
		&reasoningEffort,
		&inboundEndpoint,
		&upstreamEndpoint,
		&cacheTTLOverridden,
		&channelID,
		&modelMappingChain,
		&billingTier,
		&billingMode,
		&accountStatsCost,
		&mediaType,
		&createdAt,
		&billingStatus,
		&billingError,
	); err != nil {
		return nil, err
	}

	log := &service.UsageLog{
		ID:                        id,
		UserID:                    userID,
		APIKeyID:                  apiKeyID,
		AccountID:                 accountID,
		Model:                     model,
		RequestedModel:            coalesceTrimmedString(requestedModel, model),
		InputTokens:               inputTokens,
		OutputTokens:              outputTokens,
		CacheCreationTokens:       cacheCreationTokens,
		CacheReadTokens:           cacheReadTokens,
		CacheCreation5mTokens:     cacheCreation5m,
		CacheCreation1hTokens:     cacheCreation1h,
		ImageOutputTokens:         imageOutputTokens,
		ImageOutputCost:           imageOutputCost,
		ImageInputTokens:          imageInputTokens,
		ImageInputCost:            imageInputCost,
		InputCost:                 inputCost,
		OutputCost:                outputCost,
		CacheCreationCost:         cacheCreationCost,
		CacheReadCost:             cacheReadCost,
		TotalCost:                 totalCost,
		ActualCost:                actualCost,
		RateMultiplier:            rateMultiplier,
		LongContextBillingApplied: longContextBillingApplied,
		AccountRateMultiplier:     nullFloat64Ptr(accountRateMultiplier),
		BillingType:               int8(billingType),
		RequestType:               service.RequestTypeFromInt16(requestTypeRaw),
		NativeCompactionV2:        nativeCompactionV2,
		ImageCount:                imageCount,
		CacheTTLOverridden:        cacheTTLOverridden,
		CreatedAt:                 createdAt,
		BillingStatus:             coalesceTrimmedString(billingStatus, service.BillingSettlementApplied),
		BillingError:              nullStringPtr(billingError),
	}
	// 先回填 legacy 字段，再基于 legacy + request_type 计算最终请求类型，保证历史数据兼容。
	log.Stream = stream
	log.OpenAIWSMode = openaiWSMode
	log.RequestType = log.EffectiveRequestType()
	log.Stream, log.OpenAIWSMode = service.ApplyLegacyRequestFields(log.RequestType, stream, openaiWSMode)

	if requestID.Valid {
		log.RequestID = requestID.String
	}
	if groupID.Valid {
		value := groupID.Int64
		log.GroupID = &value
	}
	if subscriptionID.Valid {
		value := subscriptionID.Int64
		log.SubscriptionID = &value
	}
	if durationMs.Valid {
		value := int(durationMs.Int64)
		log.DurationMs = &value
	}
	if firstTokenMs.Valid {
		value := int(firstTokenMs.Int64)
		log.FirstTokenMs = &value
	}
	if userAgent.Valid {
		log.UserAgent = &userAgent.String
	}
	if ipAddress.Valid {
		log.IPAddress = &ipAddress.String
	}
	if sessionID.Valid {
		log.SessionID = &sessionID.String
	}
	if imageSize.Valid {
		log.ImageSize = &imageSize.String
	}
	if imageInputSize.Valid {
		log.ImageInputSize = &imageInputSize.String
	}
	if imageOutputSize.Valid {
		log.ImageOutputSize = &imageOutputSize.String
	}
	if imageSizeSource.Valid {
		log.ImageSizeSource = &imageSizeSource.String
	}
	log.ImageSizeBreakdown = stringIntMapFromNullJSON(imageSizeBreakdown)
	if serviceTier.Valid {
		log.ServiceTier = &serviceTier.String
	}
	if reasoningEffort.Valid {
		log.ReasoningEffort = &reasoningEffort.String
	}
	if inboundEndpoint.Valid {
		log.InboundEndpoint = &inboundEndpoint.String
	}
	if upstreamEndpoint.Valid {
		log.UpstreamEndpoint = &upstreamEndpoint.String
	}
	if upstreamModel.Valid {
		log.UpstreamModel = &upstreamModel.String
	}
	if upstreamResponseModel.Valid {
		log.UpstreamResponseModel = &upstreamResponseModel.String
	}
	if upstreamModelMismatch.Valid {
		value := upstreamModelMismatch.Bool
		log.UpstreamModelMismatch = &value
	}
	if channelID.Valid {
		value := channelID.Int64
		log.ChannelID = &value
	}
	if modelMappingChain.Valid {
		log.ModelMappingChain = &modelMappingChain.String
	}
	if billingTier.Valid {
		log.BillingTier = &billingTier.String
	}
	if billingMode.Valid {
		log.BillingMode = &billingMode.String
	}
	if accountStatsCost.Valid {
		log.AccountStatsCost = &accountStatsCost.Float64
	}
	if mediaType.Valid {
		log.MediaType = &mediaType.String
	}

	return log, nil
}

func scanTrendRows(rows *sql.Rows) ([]TrendDataPoint, error) {
	results := make([]TrendDataPoint, 0)
	for rows.Next() {
		var row TrendDataPoint
		if err := rows.Scan(
			&row.Date,
			&row.Requests,
			&row.InputTokens,
			&row.OutputTokens,
			&row.CacheCreationTokens,
			&row.CacheReadTokens,
			&row.TotalTokens,
			&row.Cost,
			&row.ActualCost,
		); err != nil {
			return nil, err
		}
		results = append(results, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return results, nil
}

func scanModelStatsRows(rows *sql.Rows) ([]ModelStat, error) {
	results := make([]ModelStat, 0)
	for rows.Next() {
		var row ModelStat
		if err := rows.Scan(
			&row.Model,
			&row.Requests,
			&row.InputTokens,
			&row.OutputTokens,
			&row.CacheCreationTokens,
			&row.CacheReadTokens,
			&row.TotalTokens,
			&row.Cost,
			&row.ActualCost,
			&row.AccountCost,
		); err != nil {
			return nil, err
		}
		results = append(results, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return results, nil
}

func buildWhere(conditions []string) string {
	if len(conditions) == 0 {
		return ""
	}
	return "WHERE " + strings.Join(conditions, " AND ")
}

func appendNativeCompactionV2WhereCondition(conditions []string, args []any, value *bool, alias string) ([]string, []any) {
	if value == nil {
		return conditions, args
	}
	column := "native_compaction_v2"
	if alias != "" {
		column = alias + "." + column
	}
	conditions = append(conditions, fmt.Sprintf("%s = $%d", column, len(args)+1))
	return conditions, append(args, *value)
}

func appendNativeCompactionV2QueryFilter(query string, args []any, value *bool, alias string) (string, []any) {
	conditions, args := appendNativeCompactionV2WhereCondition(nil, args, value, alias)
	if len(conditions) == 0 {
		return query, args
	}
	return query + " AND " + conditions[0], args
}

func appendRequestTypeOrStreamWhereCondition(conditions []string, args []any, requestType *int16, stream *bool) ([]string, []any) {
	if requestType != nil {
		condition, conditionArgs := buildRequestTypeFilterCondition(len(args)+1, *requestType)
		conditions = append(conditions, condition)
		args = append(args, conditionArgs...)
		return conditions, args
	}
	if stream != nil {
		conditions = append(conditions, fmt.Sprintf("stream = $%d", len(args)+1))
		args = append(args, *stream)
	}
	return conditions, args
}

func appendRequestTypeOrStreamQueryFilter(query string, args []any, requestType *int16, stream *bool) (string, []any) {
	if requestType != nil {
		condition, conditionArgs := buildRequestTypeFilterCondition(len(args)+1, *requestType)
		query += " AND " + condition
		args = append(args, conditionArgs...)
		return query, args
	}
	if stream != nil {
		query += fmt.Sprintf(" AND stream = $%d", len(args)+1)
		args = append(args, *stream)
	}
	return query, args
}

// appendUpstreamModelMismatchWhereCondition preserves SQL three-valued logic:
// false means IS FALSE and never includes rows where the audit field is NULL.
func appendUpstreamModelMismatchWhereCondition(conditions []string, args []any, mismatch *bool, alias string) ([]string, []any) {
	if mismatch == nil {
		return conditions, args
	}
	column := "upstream_model_mismatch"
	if alias != "" {
		column = alias + "." + column
	}
	return append(conditions, upstreamModelMismatchCondition(column, *mismatch)), args
}

func appendUpstreamModelMismatchQueryFilter(query string, args []any, mismatch *bool, alias string) (string, []any) {
	conditions, unchangedArgs := appendUpstreamModelMismatchWhereCondition(nil, args, mismatch, alias)
	if len(conditions) == 0 {
		return query, unchangedArgs
	}
	return query + " AND " + conditions[0], unchangedArgs
}

func upstreamModelMismatchCondition(column string, mismatch bool) string {
	if mismatch {
		return column + " IS TRUE"
	}
	return column + " IS FALSE"
}

// buildRequestTypeFilterCondition 在 request_type 过滤时兼容 legacy 字段，避免历史数据漏查。
func buildRequestTypeFilterCondition(startArgIndex int, requestType int16) (string, []any) {
	return buildRequestTypeFilterConditionWithAlias(startArgIndex, requestType, "")
}

func buildRequestTypeFilterConditionWithAlias(startArgIndex int, requestType int16, alias string) (string, []any) {
	normalized := service.RequestTypeFromInt16(requestType)
	requestTypeArg := int16(normalized)
	prefix := ""
	if alias != "" {
		prefix = alias + "."
	}
	switch normalized {
	case service.RequestTypeSync:
		return fmt.Sprintf("(%srequest_type = $%d OR (%srequest_type = %d AND %sstream = FALSE AND %sopenai_ws_mode = FALSE))", prefix, startArgIndex, prefix, int16(service.RequestTypeUnknown), prefix, prefix), []any{requestTypeArg}
	case service.RequestTypeStream:
		return fmt.Sprintf("(%srequest_type = $%d OR (%srequest_type = %d AND %sstream = TRUE AND %sopenai_ws_mode = FALSE))", prefix, startArgIndex, prefix, int16(service.RequestTypeUnknown), prefix, prefix), []any{requestTypeArg}
	case service.RequestTypeWSV2:
		return fmt.Sprintf("(%srequest_type = $%d OR (%srequest_type = %d AND %sopenai_ws_mode = TRUE))", prefix, startArgIndex, prefix, int16(service.RequestTypeUnknown), prefix), []any{requestTypeArg}
	default:
		return fmt.Sprintf("%srequest_type = $%d", prefix, startArgIndex), []any{requestTypeArg}
	}
}

func nullInt64(v *int64) sql.NullInt64 {
	if v == nil {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: *v, Valid: true}
}

func nullInt(v *int) sql.NullInt64 {
	if v == nil {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: int64(*v), Valid: true}
}

func nullFloat64Ptr(v sql.NullFloat64) *float64 {
	if !v.Valid {
		return nil
	}
	out := v.Float64
	return &out
}

func nullString(v *string) sql.NullString {
	if v == nil || *v == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: *v, Valid: true}
}

func nullStringIntMapJSON(v map[string]int) any {
	if len(v) == 0 {
		return nil
	}
	payload, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	return string(payload)
}

func stringIntMapFromNullJSON(v sql.NullString) map[string]int {
	if !v.Valid || strings.TrimSpace(v.String) == "" {
		return nil
	}
	var out map[string]int
	if err := json.Unmarshal([]byte(v.String), &out); err != nil {
		return nil
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func coalesceTrimmedString(v sql.NullString, fallback string) string {
	if v.Valid && strings.TrimSpace(v.String) != "" {
		return v.String
	}
	return fallback
}

func nullStringPtr(v sql.NullString) *string {
	if !v.Valid {
		return nil
	}
	value := v.String
	return &value
}

func setToSlice(set map[int64]struct{}) []int64 {
	out := make([]int64, 0, len(set))
	for id := range set {
		out = append(out, id)
	}
	return out
}
