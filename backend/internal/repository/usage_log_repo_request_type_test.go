package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

func TestUsageLogRepositoryCreateSyncRequestTypeAndLegacyFields(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := &usageLogRepository{sql: db}

	createdAt := time.Date(2025, 1, 1, 12, 0, 0, 0, time.UTC)
	log := &service.UsageLog{
		UserID:         1,
		APIKeyID:       2,
		AccountID:      3,
		RequestID:      "req-1",
		Model:          "gpt-5",
		RequestedModel: "gpt-5",
		InputTokens:    10,
		OutputTokens:   20,
		TotalCost:      1,
		ActualCost:     1,
		BillingType:    service.BillingTypeBalance,
		RequestType:    service.RequestTypeWSV2,
		Stream:         false,
		OpenAIWSMode:   false,
		CreatedAt:      createdAt,
	}

	mock.ExpectQuery("INSERT INTO usage_logs").
		WithArgs(
			log.UserID,
			log.APIKeyID,
			log.AccountID,
			log.RequestID,
			log.Model,
			log.RequestedModel,
			sqlmock.AnyArg(), // upstream_model
			sqlmock.AnyArg(), // upstream_response_model
			sqlmock.AnyArg(), // upstream_model_mismatch
			sqlmock.AnyArg(), // group_id
			sqlmock.AnyArg(), // subscription_id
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
			log.RateMultiplier,
			log.LongContextBillingApplied,
			log.AccountRateMultiplier,
			log.BillingType,
			int16(service.RequestTypeWSV2),
			true,
			true,
			sqlmock.AnyArg(), // duration_ms
			sqlmock.AnyArg(), // first_token_ms
			sqlmock.AnyArg(), // user_agent
			sqlmock.AnyArg(), // ip_address
			sqlmock.AnyArg(), // session_id
			log.NativeCompactionV2,
			log.ImageCount,
			sqlmock.AnyArg(), // image_size
			sqlmock.AnyArg(), // image_input_size
			sqlmock.AnyArg(), // image_output_size
			sqlmock.AnyArg(), // image_size_source
			sqlmock.AnyArg(), // image_size_breakdown
			sqlmock.AnyArg(), // service_tier
			sqlmock.AnyArg(), // reasoning_effort
			sqlmock.AnyArg(), // inbound_endpoint
			sqlmock.AnyArg(), // upstream_endpoint
			log.CacheTTLOverridden,
			sqlmock.AnyArg(), // channel_id
			sqlmock.AnyArg(), // model_mapping_chain
			sqlmock.AnyArg(), // billing_tier
			sqlmock.AnyArg(), // billing_mode
			sqlmock.AnyArg(), // account_stats_cost
			sqlmock.AnyArg(), // media_type
			createdAt,
			nil,              // risk_source_key
			nil,              // observed_cache_read_tokens
			nil,              // observed_cache_input_tokens
			sqlmock.AnyArg(), // usage stats timezone
		).
		WillReturnRows(sqlmock.NewRows([]string{"id", "created_at"}).AddRow(int64(99), createdAt))

	inserted, err := repo.Create(context.Background(), log)
	require.NoError(t, err)
	require.True(t, inserted)
	require.Equal(t, int64(99), log.ID)
	require.Nil(t, log.ServiceTier)
	require.Equal(t, service.RequestTypeWSV2, log.RequestType)
	require.True(t, log.Stream)
	require.True(t, log.OpenAIWSMode)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestUsageLogRepositoryCreate_PersistsServiceTier(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := &usageLogRepository{sql: db}

	createdAt := time.Date(2025, 1, 2, 12, 0, 0, 0, time.UTC)
	serviceTier := "priority"
	log := &service.UsageLog{
		UserID:         1,
		APIKeyID:       2,
		AccountID:      3,
		RequestID:      "req-service-tier",
		Model:          "gpt-5.4",
		RequestedModel: "gpt-5.4",
		ServiceTier:    &serviceTier,
		CreatedAt:      createdAt,
	}

	mock.ExpectQuery("INSERT INTO usage_logs").
		WithArgs(
			log.UserID,
			log.APIKeyID,
			log.AccountID,
			log.RequestID,
			log.Model,
			log.RequestedModel,
			sqlmock.AnyArg(),
			sqlmock.AnyArg(),
			sqlmock.AnyArg(),
			sqlmock.AnyArg(),
			sqlmock.AnyArg(),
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
			log.RateMultiplier,
			log.LongContextBillingApplied,
			log.AccountRateMultiplier,
			log.BillingType,
			int16(service.RequestTypeSync),
			false,
			false,
			sqlmock.AnyArg(),
			sqlmock.AnyArg(),
			sqlmock.AnyArg(),
			sqlmock.AnyArg(),
			sqlmock.AnyArg(), // session_id
			log.NativeCompactionV2,
			log.ImageCount,
			sqlmock.AnyArg(),
			sqlmock.AnyArg(), // image_input_size
			sqlmock.AnyArg(), // image_output_size
			sqlmock.AnyArg(), // image_size_source
			sqlmock.AnyArg(), // image_size_breakdown
			serviceTier,
			sqlmock.AnyArg(),
			sqlmock.AnyArg(),
			sqlmock.AnyArg(),
			log.CacheTTLOverridden,
			sqlmock.AnyArg(), // channel_id
			sqlmock.AnyArg(), // model_mapping_chain
			sqlmock.AnyArg(), // billing_tier
			sqlmock.AnyArg(), // billing_mode
			sqlmock.AnyArg(), // account_stats_cost
			sqlmock.AnyArg(), // media_type
			createdAt,
			nil,              // risk_source_key
			nil,              // observed_cache_read_tokens
			nil,              // observed_cache_input_tokens
			sqlmock.AnyArg(), // usage stats timezone
		).
		WillReturnRows(sqlmock.NewRows([]string{"id", "created_at"}).AddRow(int64(100), createdAt))

	inserted, err := repo.Create(context.Background(), log)
	require.NoError(t, err)
	require.True(t, inserted)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestBuildUsageLogBestEffortInsertQuery_IncludesRequestedModelColumn(t *testing.T) {
	prepared := prepareUsageLogInsert(&service.UsageLog{
		UserID:         1,
		APIKeyID:       2,
		AccountID:      3,
		RequestID:      "req-best-effort-query",
		Model:          "gpt-5",
		RequestedModel: "gpt-5",
		CreatedAt:      time.Date(2025, 1, 3, 12, 0, 0, 0, time.UTC),
	})

	query, args := buildUsageLogBestEffortInsertQuery([]usageLogInsertPrepared{prepared})

	require.Contains(t, query, "INSERT INTO usage_logs (")
	require.Contains(t, query, "\n\t\t\tmodel,\n\t\t\trequested_model,\n\t\t\tupstream_model,")
	require.Contains(t, query, "\n\t\t\trequest_id,\n\t\t\tmodel,\n\t\t\trequested_model,\n\t\t\tupstream_model,")
	require.Len(t, args, len(prepared.args)+1)
	require.Equal(t, prepared.args[5], args[5])
	require.Equal(t, usageStatsTimezoneName(), args[len(args)-1])
}

func TestExecUsageLogInsertNoResult_PersistsRequestedModel(t *testing.T) {
	db, mock := newSQLMock(t)
	prepared := prepareUsageLogInsert(&service.UsageLog{
		UserID:         1,
		APIKeyID:       2,
		AccountID:      3,
		RequestID:      "req-best-effort-exec",
		Model:          "gpt-5",
		RequestedModel: "gpt-5",
		CreatedAt:      time.Date(2025, 1, 4, 12, 0, 0, 0, time.UTC),
	})

	mock.ExpectExec("INSERT INTO usage_logs").
		WithArgs(anySliceToDriverValues(appendUsageStatsTimezoneArg(prepared.args))...).
		WillReturnResult(sqlmock.NewResult(0, 1))

	err := execUsageLogInsertNoResult(context.Background(), db, prepared)
	require.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestPrepareUsageLogInsert_ArgCountMatchesTypes(t *testing.T) {
	prepared := prepareUsageLogInsert(&service.UsageLog{
		UserID:         1,
		APIKeyID:       2,
		AccountID:      3,
		RequestID:      "req-arg-count",
		Model:          "gpt-5",
		RequestedModel: "gpt-5",
		CreatedAt:      time.Date(2025, 1, 5, 12, 0, 0, 0, time.UTC),
	})

	require.Len(t, prepared.args, len(usageLogInsertArgTypes))
}

func TestPrepareUsageLogInsert_ObservedCacheSamples(t *testing.T) {
	zero, total := 0, 100
	for _, sample := range []*service.UsageLog{
		{CacheReadTokens: 42},
		{CacheReadTokens: 42, ObservedCacheReadTokens: &zero, ObservedCacheInputTokens: &total},
	} {
		prepared := prepareUsageLogInsert(sample)
		check := func(args []any) {
			t.Helper()
			require.Equal(t, sample.ObservedCacheReadTokens, args[len(args)-2])
			require.Equal(t, sample.ObservedCacheInputTokens, args[len(args)-1])
		}
		check(prepared.args)
		batch, batchArgs := buildUsageLogBatchInsertQuery([]string{"k"}, map[string]usageLogInsertPrepared{"k": prepared})
		bestEffort, bestEffortArgs := buildUsageLogBestEffortInsertQuery([]usageLogInsertPrepared{prepared})
		for _, query := range []string{batch, bestEffort} {
			require.Equal(t, 3, strings.Count(query, "observed_cache_read_tokens,"))
			require.Equal(t, 3, strings.Count(query, "observed_cache_input_tokens"))
		}
		check(batchArgs[:len(batchArgs)-1]) // exclude timezone
		check(bestEffortArgs[:len(bestEffortArgs)-1])
	}
}

func TestPrepareUsageLogInsert_PersistsImageSizeMetadata(t *testing.T) {
	imageSize := "4K"
	inputSize := "1024x1024"
	outputSize := "3840x2160"
	source := "output"
	prepared := prepareUsageLogInsert(&service.UsageLog{
		UserID:             1,
		APIKeyID:           2,
		AccountID:          3,
		RequestID:          "req-image-metadata",
		Model:              "gpt-image-2",
		RequestedModel:     "gpt-image-2",
		ImageCount:         2,
		ImageSize:          &imageSize,
		ImageInputSize:     &inputSize,
		ImageOutputSize:    &outputSize,
		ImageSizeSource:    &source,
		ImageSizeBreakdown: map[string]int{"1K": 1, "4K": 1},
		CreatedAt:          time.Date(2025, 1, 6, 12, 0, 0, 0, time.UTC),
	})

	require.Equal(t, 2, prepared.args[40]) // image_count
	require.Equal(t, sql.NullString{String: imageSize, Valid: true}, prepared.args[41])
	require.Equal(t, sql.NullString{String: inputSize, Valid: true}, prepared.args[42])
	require.Equal(t, sql.NullString{String: outputSize, Valid: true}, prepared.args[43])
	require.Equal(t, sql.NullString{String: source, Valid: true}, prepared.args[44])
	breakdownJSON, ok := prepared.args[45].(string)
	require.True(t, ok)
	require.JSONEq(t, `{"1K":1,"4K":1}`, breakdownJSON)
}

func TestCoalesceTrimmedString(t *testing.T) {
	require.Equal(t, "fallback", coalesceTrimmedString(sql.NullString{}, "fallback"))
	require.Equal(t, "fallback", coalesceTrimmedString(sql.NullString{Valid: true, String: "   "}, "fallback"))
	require.Equal(t, "value", coalesceTrimmedString(sql.NullString{Valid: true, String: "value"}, "fallback"))
}

func TestAppendUsageLogBillingModeWhereCondition(t *testing.T) {
	tests := []struct {
		name          string
		billingMode   string
		wantCondition string
	}{
		{
			name:          "image includes legacy image rows",
			billingMode:   string(service.BillingModeImage),
			wantCondition: "(billing_mode = $1 OR COALESCE(image_count, 0) > 0)",
		},
		{
			name:          "token includes legacy non-image rows",
			billingMode:   string(service.BillingModeToken),
			wantCondition: "(billing_mode = $1 OR ((billing_mode IS NULL OR billing_mode = '') AND COALESCE(image_count, 0) <= 0))",
		},
		{
			name:          "per request remains exact",
			billingMode:   string(service.BillingModePerRequest),
			wantCondition: "billing_mode = $1",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conditions, args := appendUsageLogBillingModeWhereCondition(nil, nil, tt.billingMode)
			require.Equal(t, []string{tt.wantCondition}, conditions)
			require.Equal(t, []any{tt.billingMode}, args)
		})
	}
}

func anySliceToDriverValues(values []any) []driver.Value {
	out := make([]driver.Value, 0, len(values))
	for _, value := range values {
		out = append(out, value)
	}
	return out
}

func TestUsageLogRepositoryListWithFiltersRequestTypePriority(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := &usageLogRepository{sql: db}

	requestType := int16(service.RequestTypeWSV2)
	stream := false
	filters := usagestats.UsageLogFilters{
		RequestType: &requestType,
		Stream:      &stream,
		ExactTotal:  true,
	}

	mock.ExpectQuery("SELECT COUNT\\(\\*\\) FROM usage_logs WHERE \\(request_type = \\$1 OR \\(request_type = 0 AND openai_ws_mode = TRUE\\)\\)").
		WithArgs(requestType).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(int64(0)))
	mock.ExpectQuery("SELECT .* FROM usage_logs WHERE \\(request_type = \\$1 OR \\(request_type = 0 AND openai_ws_mode = TRUE\\)\\) ORDER BY id DESC LIMIT \\$2 OFFSET \\$3").
		WithArgs(requestType, 20, 0).
		WillReturnRows(sqlmock.NewRows([]string{"id"}))

	logs, page, err := repo.ListWithFilters(context.Background(), pagination.PaginationParams{Page: 1, PageSize: 20}, filters)
	require.NoError(t, err)
	require.Empty(t, logs)
	require.NotNil(t, page)
	require.Equal(t, int64(0), page.Total)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestUsageLogRepositoryListWithFiltersRequestID(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := &usageLogRepository{sql: db}

	filters := usagestats.UsageLogFilters{RequestID: " req-0123 "}

	mock.ExpectQuery("SELECT .* FROM usage_logs WHERE request_id = \\$1 ORDER BY id DESC LIMIT \\$2 OFFSET \\$3").
		WithArgs("req-0123", 21, 0).
		WillReturnRows(sqlmock.NewRows([]string{"id"}))

	logs, page, err := repo.ListWithFilters(context.Background(), pagination.PaginationParams{Page: 1, PageSize: 20}, filters)
	require.NoError(t, err)
	require.Empty(t, logs)
	require.NotNil(t, page)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestUsageTrendBucketsUseRequestedTimezone(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := &usageLogRepository{sql: db}
	start := time.Date(2026, 11, 1, 7, 0, 0, 0, time.UTC)
	end := start.Add(25 * time.Hour) // Los Angeles fall-back day.
	mock.ExpectQuery(`TO_CHAR\(created_at AT TIME ZONE \$3, 'YYYY-MM-DD'\).*user_id = \$4`).
		WithArgs(start, end, "America/Los_Angeles", int64(1)).
		WillReturnRows(sqlmock.NewRows([]string{"date"}))
	_, err := repo.GetUsageTrendWithUsageFilters(context.Background(), start, end, "day", UsageLogFilters{UserID: 1, TrendTimezone: "America/Los_Angeles"})
	require.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestUsageLogRepositoryGetUsageTrendWithFiltersRequestTypePriority(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := &usageLogRepository{sql: db}

	start := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	end := start.Add(24 * time.Hour)
	requestType := int16(service.RequestTypeStream)
	stream := true

	mock.ExpectQuery("AND \\(request_type = \\$3 OR \\(request_type = 0 AND stream = TRUE AND openai_ws_mode = FALSE\\)\\)").
		WithArgs(start, end, requestType).
		WillReturnRows(sqlmock.NewRows([]string{"date", "requests", "input_tokens", "output_tokens", "cache_creation_tokens", "cache_read_tokens", "total_tokens", "cost", "actual_cost"}))

	trend, err := repo.GetUsageTrendWithFilters(context.Background(), start, end, "day", 0, 0, 0, 0, "", &requestType, &stream, nil)
	require.NoError(t, err)
	require.Empty(t, trend)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestUsageLogRepositoryGetModelStatsWithFiltersRequestTypePriority(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := &usageLogRepository{sql: db}

	start := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	end := start.Add(24 * time.Hour)
	requestType := int16(service.RequestTypeWSV2)
	stream := false

	mock.ExpectQuery("AND \\(request_type = \\$3 OR \\(request_type = 0 AND openai_ws_mode = TRUE\\)\\)").
		WithArgs(start, end, requestType).
		WillReturnRows(sqlmock.NewRows([]string{"model", "requests", "input_tokens", "output_tokens", "cache_creation_tokens", "cache_read_tokens", "total_tokens", "cost", "actual_cost", "account_cost"}))

	stats, err := repo.GetModelStatsWithFilters(context.Background(), start, end, 0, 0, 0, 0, &requestType, &stream, nil)
	require.NoError(t, err)
	require.Empty(t, stats)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestUsageLogRepositoryGetStatsWithFiltersRequestTypePriority(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := &usageLogRepository{sql: db}

	requestType := int16(service.RequestTypeSync)
	stream := true
	filters := usagestats.UsageLogFilters{
		RequestType: &requestType,
		Stream:      &stream,
	}

	mock.ExpectQuery("FROM usage_logs\\s+WHERE \\(request_type = \\$1 OR \\(request_type = 0 AND stream = FALSE AND openai_ws_mode = FALSE\\)\\)").
		WithArgs(requestType).
		WillReturnRows(sqlmock.NewRows([]string{
			"total_requests",
			"total_input_tokens",
			"total_output_tokens",
			"total_cache_tokens",
			"total_cost",
			"total_actual_cost",
			"total_account_cost",
			"avg_duration_ms",
		}).AddRow(int64(1), int64(2), int64(3), int64(4), 1.2, 1.0, 1.2, 20.0))
	mock.ExpectQuery("SELECT COALESCE\\(NULLIF\\(TRIM\\(inbound_endpoint\\), ''\\), 'unknown'\\) AS endpoint").
		WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg(), requestType).
		WillReturnRows(sqlmock.NewRows([]string{"endpoint", "requests", "total_tokens", "cost", "actual_cost", "account_cost"}))
	mock.ExpectQuery("SELECT COALESCE\\(NULLIF\\(TRIM\\(upstream_endpoint\\), ''\\), 'unknown'\\) AS endpoint").
		WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg(), requestType).
		WillReturnRows(sqlmock.NewRows([]string{"endpoint", "requests", "total_tokens", "cost", "actual_cost", "account_cost"}))
	mock.ExpectQuery("SELECT CONCAT\\(").
		WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg(), requestType).
		WillReturnRows(sqlmock.NewRows([]string{"endpoint", "requests", "total_tokens", "cost", "actual_cost", "account_cost"}))

	stats, err := repo.GetStatsWithFilters(context.Background(), filters)
	require.NoError(t, err)
	require.Equal(t, int64(1), stats.TotalRequests)
	require.Equal(t, int64(9), stats.TotalTokens)
	require.NotNil(t, stats.TotalAccountCost, "TotalAccountCost should always be returned")
	require.Equal(t, 1.2, *stats.TotalAccountCost)
	require.NoError(t, mock.ExpectationsWereMet())
}

const expectedDistributionCosts = `COALESCE\(SUM\(CASE WHEN billing_status = 'applied' THEN actual_cost ELSE 0 END\), 0\) as actual_cost,\s+COALESCE\(SUM\(COALESCE\(account_stats_cost, total_cost\) \* COALESCE\(account_rate_multiplier, 1\)\), 0\) as account_cost`

func TestUsageLogRepositoryEndpointDistributionsKeepActualAndAccountCosts(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := &usageLogRepository{sql: db}
	start := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	end := start.Add(24 * time.Hour)
	const accountID int64 = 42
	for _, dimension := range []string{"inbound_endpoint", "upstream_endpoint", "path"} {
		mock.ExpectQuery(expectedDistributionCosts+` FROM usage_logs WHERE created_at >= \$1 AND created_at < \$2 AND account_id = \$3`).
			WithArgs(start, end, accountID).
			WillReturnRows(sqlmock.NewRows([]string{"endpoint", "requests", "total_tokens", "cost", "actual_cost", "account_cost"}).AddRow(dimension, 3, 30, 6.0, 2.4, 0.9))
		var rows []EndpointStat
		var err error
		if dimension == "path" {
			rows, err = repo.getEndpointPathStatsWithFilters(context.Background(), start, end, 0, 0, accountID, 0, "", "", nil, nil, nil, "")
		} else {
			rows, err = repo.getEndpointStatsByColumnWithFilters(context.Background(), dimension, start, end, 0, 0, accountID, 0, "", "", nil, nil, nil, "")
		}
		require.NoError(t, err)
		require.Equal(t, []EndpointStat{{Endpoint: dimension, Requests: 3, TotalTokens: 30, Cost: 6, ActualCost: 2.4, AccountCost: 0.9}}, rows)
	}
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestUsageLogRepositoryGetModelStatsAccountCostColumn(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := &usageLogRepository{sql: db}

	start := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	end := start.Add(24 * time.Hour)

	const accountID int64 = 42
	mock.ExpectQuery(expectedDistributionCosts+` FROM usage_logs WHERE created_at >= \$1 AND created_at < \$2 AND account_id = \$3`).
		WithArgs(start, end, accountID).
		WillReturnRows(sqlmock.NewRows([]string{
			"model", "requests", "input_tokens", "output_tokens",
			"cache_creation_tokens", "cache_read_tokens", "total_tokens",
			"cost", "actual_cost", "account_cost",
		}).
			AddRow("claude-opus-4-6", int64(10), int64(100), int64(200), int64(5), int64(3), int64(308), 2.5, 2.0, 1.8).
			AddRow("claude-sonnet-4-6", int64(5), int64(50), int64(100), int64(0), int64(0), int64(150), 1.0, 0.8, 0.7))

	results, err := repo.GetModelStatsWithFilters(context.Background(), start, end, 0, 0, accountID, 0, nil, nil, nil)
	require.NoError(t, err)
	require.Len(t, results, 2)
	require.Equal(t, "claude-opus-4-6", results[0].Model)
	require.Equal(t, 2.5, results[0].Cost)
	require.Equal(t, 2.0, results[0].ActualCost)
	require.Equal(t, 1.8, results[0].AccountCost)
	require.Equal(t, "claude-sonnet-4-6", results[1].Model)
	require.Equal(t, 0.7, results[1].AccountCost)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestUsageLogRepositoryGetUserModelStatsUsesRequestedModel(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := &usageLogRepository{sql: db}

	start := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	end := start.Add(24 * time.Hour)

	mock.ExpectQuery("(?s)SELECT\\s+COALESCE\\(NULLIF\\(TRIM\\(requested_model\\), ''\\), model\\) as model,.*WHERE created_at >= \\$1 AND created_at < \\$2\\s+AND user_id = \\$3.*GROUP BY COALESCE\\(NULLIF\\(TRIM\\(requested_model\\), ''\\), model\\) ORDER BY total_tokens DESC").
		WithArgs(start, end, int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{
			"model", "requests", "input_tokens", "output_tokens",
			"cache_creation_tokens", "cache_read_tokens", "total_tokens",
			"cost", "actual_cost", "account_cost",
		}).AddRow("gpt-5.5", int64(2), int64(10), int64(20), int64(0), int64(0), int64(30), 0.1, 0.08, 0.07))

	stats, err := repo.GetUserModelStats(context.Background(), 7, start, end)
	require.NoError(t, err)
	require.Len(t, stats, 1)
	require.Equal(t, "gpt-5.5", stats[0].Model)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestUsageLogRepositoryGetGroupStatsAccountCostColumn(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := &usageLogRepository{sql: db}

	start := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	end := start.Add(24 * time.Hour)

	mock.ExpectQuery("FROM usage_logs").
		WithArgs(start, end).
		WillReturnRows(sqlmock.NewRows([]string{
			"group_id", "group_name", "requests", "total_tokens",
			"cost", "actual_cost", "account_cost",
			"input_tokens", "cache_read_tokens",
		}).
			AddRow(int64(1), "azure-cc", int64(100), int64(5000), 10.0, 8.5, 7.2, int64(1000), int64(3000)).
			AddRow(int64(2), "max", int64(50), int64(2000), 5.0, 4.0, 3.5, int64(0), int64(0)))

	results, err := repo.GetGroupStatsWithFilters(context.Background(), start, end, 0, 0, 0, 0, nil, nil, nil)
	require.NoError(t, err)
	require.Len(t, results, 2)
	require.Equal(t, int64(1), results[0].GroupID)
	require.Equal(t, "azure-cc", results[0].GroupName)
	require.Equal(t, 10.0, results[0].Cost)
	require.Equal(t, 8.5, results[0].ActualCost)
	require.Equal(t, 7.2, results[0].AccountCost)
	require.Equal(t, int64(1000), results[0].InputTokens)
	require.Equal(t, int64(3000), results[0].CacheReadTokens)
	require.Equal(t, int64(2), results[1].GroupID)
	require.Equal(t, 3.5, results[1].AccountCost)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestUsageLogRepositoryGetStatsWithFiltersAlwaysReturnsAccountCost(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := &usageLogRepository{sql: db}

	// No AccountID filter set - TotalAccountCost should still be returned
	filters := usagestats.UsageLogFilters{}

	mock.ExpectQuery("FROM usage_logs").
		WillReturnRows(sqlmock.NewRows([]string{
			"total_requests", "total_input_tokens", "total_output_tokens",
			"total_cache_tokens", "total_cost", "total_actual_cost",
			"total_account_cost", "avg_duration_ms",
		}).AddRow(int64(50), int64(1000), int64(2000), int64(100), 15.0, 12.5, 11.0, 100.0))
	mock.ExpectQuery("SELECT COALESCE\\(NULLIF\\(TRIM\\(inbound_endpoint\\)").
		WillReturnRows(sqlmock.NewRows([]string{"endpoint", "requests", "total_tokens", "cost", "actual_cost", "account_cost"}))
	mock.ExpectQuery("SELECT COALESCE\\(NULLIF\\(TRIM\\(upstream_endpoint\\)").
		WillReturnRows(sqlmock.NewRows([]string{"endpoint", "requests", "total_tokens", "cost", "actual_cost", "account_cost"}))
	mock.ExpectQuery("SELECT CONCAT\\(").
		WillReturnRows(sqlmock.NewRows([]string{"endpoint", "requests", "total_tokens", "cost", "actual_cost", "account_cost"}))

	stats, err := repo.GetStatsWithFilters(context.Background(), filters)
	require.NoError(t, err)
	require.NotNil(t, stats.TotalAccountCost, "TotalAccountCost must always be returned, even without AccountID filter")
	require.Equal(t, 11.0, *stats.TotalAccountCost)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestUsageLogRepositoryGetUserSpendingRanking(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := &usageLogRepository{sql: db}

	start := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	end := start.Add(24 * time.Hour)

	rows := sqlmock.NewRows([]string{"user_id", "email", "username", "actual_cost", "requests", "tokens", "total_actual_cost", "total_requests", "total_tokens"}).
		AddRow(int64(2), "beta@example.com", "beta", 12.5, int64(9), int64(900), 40.0, int64(30), int64(2600)).
		AddRow(int64(1), "alpha@example.com", "alpha", 12.5, int64(8), int64(800), 40.0, int64(30), int64(2600)).
		AddRow(int64(3), "gamma@example.com", "", 4.25, int64(5), int64(300), 40.0, int64(30), int64(2600))

	mock.ExpectQuery("WITH user_spend AS \\(").
		WithArgs(start, end, 12).
		WillReturnRows(rows)

	got, err := repo.GetUserSpendingRanking(context.Background(), start, end, 12)
	require.NoError(t, err)
	require.Equal(t, &usagestats.UserSpendingRankingResponse{
		Ranking: []usagestats.UserSpendingRankingItem{
			{UserID: 2, Email: "beta@example.com", Username: "beta", ActualCost: 12.5, Requests: 9, Tokens: 900},
			{UserID: 1, Email: "alpha@example.com", Username: "alpha", ActualCost: 12.5, Requests: 8, Tokens: 800},
			{UserID: 3, Email: "gamma@example.com", ActualCost: 4.25, Requests: 5, Tokens: 300},
		},
		TotalActualCost: 40.0,
		TotalRequests:   30,
		TotalTokens:     2600,
	}, got)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestUsageLogRepositoryGetUserLeaderboardRanksCurrentUserInTop(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := &usageLogRepository{sql: db}

	start := time.Date(2026, 5, 4, 0, 0, 0, 0, time.UTC)
	end := start.Add(7 * 24 * time.Hour)

	rows := sqlmock.NewRows([]string{
		"rank", "user_id", "username", "email", "avatar_url", "balance", "actual_cost", "requests", "input_tokens", "output_tokens", "cache_creation_tokens", "cache_read_tokens", "tokens", "cost_per_1m_tokens",
		"rank_change", "rank_new", "total_actual_cost", "total_requests", "total_tokens",
	}).
		AddRow(int64(1), int64(2), "beta", "beta@example.com", nil, 1.25, 8.0, int64(9), int64(500), int64(350), int64(30), int64(20), int64(900), 8888.888888, int64(1), false, 40.0, int64(30), int64(2600)).
		AddRow(int64(2), int64(1), "", "alpha@example.com", "https://cdn.example.com/a.png", 2.5, 12.5, int64(8), int64(600), int64(150), int64(25), int64(25), int64(800), 15625.0, int64(-1), false, 40.0, int64(30), int64(2600))

	mock.ExpectQuery("ROW_NUMBER\\(\\) OVER \\(ORDER BY tokens DESC, actual_cost DESC, user_id ASC\\)").
		WithArgs(start, end, start.Add(-7*24*time.Hour), start, 2, int64(1)).
		WillReturnRows(rows)

	got, err := repo.GetUserLeaderboard(context.Background(), start, end, 2, 1)
	require.NoError(t, err)
	require.Len(t, got.Ranking, 2)
	require.Equal(t, int64(1), got.Ranking[0].Rank)
	require.False(t, got.Ranking[0].IsCurrentUser)
	require.Equal(t, int64(2), got.Ranking[1].Rank)
	require.True(t, got.Ranking[1].IsCurrentUser)
	require.Equal(t, 2.5, got.Ranking[1].Balance)
	require.Equal(t, int64(600), got.Ranking[1].InputTokens)
	require.Equal(t, int64(150), got.Ranking[1].OutputTokens)
	require.Equal(t, int64(25), got.Ranking[1].CacheCreationTokens)
	require.Equal(t, int64(25), got.Ranking[1].CacheReadTokens)
	require.Equal(t, 15625.0, got.Ranking[1].CostPer1M)
	require.NotNil(t, got.Ranking[0].RankChange)
	require.Equal(t, int64(1), *got.Ranking[0].RankChange)
	require.False(t, got.Ranking[0].RankNew)
	require.NotNil(t, got.Ranking[1].RankChange)
	require.Equal(t, int64(-1), *got.Ranking[1].RankChange)
	require.False(t, got.Ranking[1].RankNew)
	require.NotNil(t, got.CurrentUserEntry)
	require.Equal(t, got.Ranking[1], *got.CurrentUserEntry)
	require.Equal(t, 40.0, got.TotalActualCost)
	require.Equal(t, int64(30), got.TotalRequests)
	require.Equal(t, int64(2600), got.TotalTokens)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestUsageLogRepositoryGetUserLeaderboardKeepsCurrentUserEntryOutsideLimit(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := &usageLogRepository{sql: db}

	start := time.Date(2026, 5, 4, 0, 0, 0, 0, time.UTC)
	end := start.Add(7 * 24 * time.Hour)

	rows := sqlmock.NewRows([]string{
		"rank", "user_id", "username", "email", "avatar_url", "balance", "actual_cost", "requests", "input_tokens", "output_tokens", "cache_creation_tokens", "cache_read_tokens", "tokens", "cost_per_1m_tokens",
		"rank_change", "rank_new", "total_actual_cost", "total_requests", "total_tokens",
	}).
		AddRow(int64(1), int64(2), "beta", "beta@example.com", nil, 1.25, 20.0, int64(9), int64(450), int64(400), int64(20), int64(30), int64(900), 22222.222222, nil, true, 30.0, int64(12), int64(1200)).
		AddRow(int64(4), int64(9), "", "outside@example.com", nil, 0.75, 1.0, int64(1), int64(30), int64(15), int64(2), int64(3), int64(50), 20000.0, int64(-2), false, 30.0, int64(12), int64(1200))

	mock.ExpectQuery("ROW_NUMBER\\(\\) OVER \\(ORDER BY tokens DESC, actual_cost DESC, user_id ASC\\)").
		WithArgs(start, end, start.Add(-7*24*time.Hour), start, 1, int64(9)).
		WillReturnRows(rows)

	got, err := repo.GetUserLeaderboard(context.Background(), start, end, 1, 9)
	require.NoError(t, err)
	require.Len(t, got.Ranking, 1)
	require.Equal(t, int64(2), got.Ranking[0].UserID)
	require.True(t, got.Ranking[0].RankNew)
	require.NotNil(t, got.CurrentUserEntry)
	require.Equal(t, int64(4), got.CurrentUserEntry.Rank)
	require.Equal(t, int64(9), got.CurrentUserEntry.UserID)
	require.Equal(t, int64(30), got.CurrentUserEntry.InputTokens)
	require.Equal(t, int64(15), got.CurrentUserEntry.OutputTokens)
	require.Equal(t, int64(2), got.CurrentUserEntry.CacheCreationTokens)
	require.Equal(t, int64(3), got.CurrentUserEntry.CacheReadTokens)
	require.Equal(t, 20000.0, got.CurrentUserEntry.CostPer1M)
	require.NotNil(t, got.CurrentUserEntry.RankChange)
	require.Equal(t, int64(-2), *got.CurrentUserEntry.RankChange)
	require.False(t, got.CurrentUserEntry.RankNew)
	require.True(t, got.CurrentUserEntry.IsCurrentUser)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestUsageLogRepositoryGetUserLeaderboardUsesDailyStatsForLongWindows(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := &usageLogRepository{sql: db}

	start := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 1, 0)

	rows := sqlmock.NewRows([]string{
		"rank", "user_id", "username", "email", "avatar_url", "balance", "actual_cost", "requests", "input_tokens", "output_tokens", "cache_creation_tokens", "cache_read_tokens", "tokens", "cost_per_1m_tokens",
		"rank_change", "rank_new", "total_actual_cost", "total_requests", "total_tokens",
	}).
		AddRow(int64(1), int64(2), "beta", "beta@example.com", nil, 1.25, 18.0, int64(90), int64(6000), int64(2500), int64(300), int64(200), int64(9000), 2000.0, int64(1), false, 40.0, int64(120), int64(16000)).
		AddRow(int64(3), int64(9), "outside", "outside@example.com", nil, 0.75, 4.0, int64(10), int64(600), int64(250), int64(100), int64(50), int64(1000), 4000.0, nil, true, 40.0, int64(120), int64(16000))

	mock.ExpectQuery(`(?s)FROM user_usage_daily_stats stats.*ROW_NUMBER\(\) OVER \(ORDER BY tokens DESC, actual_cost DESC, user_id ASC\)`).
		WithArgs("2026-05-01", "2026-06-01", "2026-03-31", "2026-05-01", 1, int64(9)).
		WillReturnRows(rows)

	got, err := repo.GetUserLeaderboard(context.Background(), start, end, 1, 9)
	require.NoError(t, err)
	require.Len(t, got.Ranking, 1)
	require.Equal(t, int64(2), got.Ranking[0].UserID)
	require.Equal(t, int64(6000), got.Ranking[0].InputTokens)
	require.Equal(t, int64(2500), got.Ranking[0].OutputTokens)
	require.Equal(t, int64(300), got.Ranking[0].CacheCreationTokens)
	require.Equal(t, int64(200), got.Ranking[0].CacheReadTokens)
	require.NotNil(t, got.CurrentUserEntry)
	require.Equal(t, int64(9), got.CurrentUserEntry.UserID)
	require.True(t, got.CurrentUserEntry.RankNew)
	require.Equal(t, int64(16000), got.TotalTokens)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestUsageLogRepositoryGetUserLeaderboardUsesDailyStatsForAllTime(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := &usageLogRepository{sql: db}

	rows := sqlmock.NewRows([]string{
		"rank", "user_id", "username", "email", "avatar_url", "balance", "actual_cost", "requests", "input_tokens", "output_tokens", "cache_creation_tokens", "cache_read_tokens", "tokens", "cost_per_1m_tokens",
		"rank_change", "rank_new", "total_actual_cost", "total_requests", "total_tokens",
	}).
		AddRow(int64(1), int64(2), "beta", "beta@example.com", nil, 1.25, 18.0, int64(90), int64(6000), int64(2500), int64(300), int64(200), int64(9000), 2000.0, nil, false, 18.0, int64(90), int64(9000))

	mock.ExpectQuery(`(?s)FROM user_usage_daily_stats stats.*WHERE rank <= \$1 OR user_id = \$2`).
		WithArgs(10, int64(2)).
		WillReturnRows(rows)

	got, err := repo.GetUserLeaderboard(context.Background(), time.Time{}, time.Time{}, 10, 2)
	require.NoError(t, err)
	require.Len(t, got.Ranking, 1)
	require.Equal(t, int64(2), got.Ranking[0].UserID)
	require.Equal(t, int64(6000), got.Ranking[0].InputTokens)
	require.Equal(t, int64(2500), got.Ranking[0].OutputTokens)
	require.Equal(t, int64(300), got.Ranking[0].CacheCreationTokens)
	require.Equal(t, int64(200), got.Ranking[0].CacheReadTokens)
	require.NotNil(t, got.CurrentUserEntry)
	require.Equal(t, int64(2), got.CurrentUserEntry.UserID)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestUsageLogRepositoryGetLeaderboardModelRanking(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := &usageLogRepository{sql: db}

	start := time.Date(2026, 5, 4, 0, 0, 0, 0, time.UTC)
	end := start.Add(7 * 24 * time.Hour)

	rows := sqlmock.NewRows([]string{
		"rank", "model", "requests", "input_tokens", "output_tokens", "tokens", "total_models", "growth_percent", "rank_change",
	}).
		AddRow(int64(1), "gpt-5.5", int64(12), int64(700), int64(300), int64(1000), int64(4), 66.7, int64(2)).
		AddRow(int64(2), "claude-opus-4-8", int64(5), int64(400), int64(100), int64(500), int64(4), -20.5, int64(-1))

	mock.ExpectQuery(`(?s)WITH model_usage AS.*SELECT\s+ranked\.rank,\s+ranked\.model,\s+ranked\.requests,\s+ranked\.input_tokens,\s+ranked\.output_tokens,\s+ranked\.tokens,\s+ranked\.total_models.*WHERE ranked\.rank <= \$5.*ORDER BY ranked\.rank ASC`).
		WithArgs(start, end, start.Add(-7*24*time.Hour), start, 10).
		WillReturnRows(rows)

	got, totalModels, err := repo.GetLeaderboardModelRanking(context.Background(), start, end, 10)
	require.NoError(t, err)
	require.Equal(t, int64(4), totalModels)
	gptGrowth := 66.7
	gptRankChange := int64(2)
	claudeGrowth := -20.5
	claudeRankChange := int64(-1)
	require.Equal(t, []usagestats.UserLeaderboardModelItem{
		{Rank: 1, Model: "gpt-5.5", Requests: 12, InputTokens: 700, OutputTokens: 300, Tokens: 1000, GrowthPercent: &gptGrowth, RankChange: &gptRankChange},
		{Rank: 2, Model: "claude-opus-4-8", Requests: 5, InputTokens: 400, OutputTokens: 100, Tokens: 500, GrowthPercent: &claudeGrowth, RankChange: &claudeRankChange},
	}, got)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestUsageLogRepositoryGetLeaderboardDailyChampions(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := &usageLogRepository{sql: db}

	start := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	end := time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)
	rows := sqlmock.NewRows([]string{
		"usage_date", "user_id", "username", "email", "avatar_url", "tokens",
	}).
		AddRow("2026-06-10", int64(4), "alpha", "alpha@example.com", "https://cdn.example.com/a.png", int64(48_163_000)).
		AddRow("2026-06-11", int64(2), "", "beta@example.com", nil, int64(12_000))
	avatarURL := "https://cdn.example.com/a.png"

	mock.ExpectQuery(`(?s)WITH ranked_daily AS.*PARTITION BY stats\.usage_date\s+ORDER BY stats\.tokens DESC, stats\.user_id ASC.*WHERE rn = 1`).
		WithArgs("2026-06-01", "2026-08-01").
		WillReturnRows(rows)

	got, err := repo.GetLeaderboardDailyChampions(context.Background(), start, end)
	require.NoError(t, err)
	require.Equal(t, []UserLeaderboardDailyChampion{
		{
			Date:      "2026-06-10",
			UserID:    4,
			Username:  "alpha",
			Email:     "alpha@example.com",
			AvatarURL: &avatarURL,
			Tokens:    48_163_000,
		},
		{
			Date:     "2026-06-11",
			UserID:   2,
			Username: "",
			Email:    "beta@example.com",
			Tokens:   12_000,
		},
	}, got)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestUsageLogRepositoryGetUserLeaderboardBadgeLeaders(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := &usageLogRepository{sql: db}

	weekStart := time.Date(2026, 5, 4, 0, 0, 0, 0, time.UTC)
	weekEnd := weekStart.Add(7 * 24 * time.Hour)
	monthStart := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	monthEnd := monthStart.AddDate(0, 1, 0)
	costStart := weekStart
	costEnd := weekEnd

	rows := sqlmock.NewRows([]string{
		"weekly_token_king_user_id",
		"monthly_token_king_user_id",
		"total_token_king_user_id",
		"night_owl_user_id",
		"burst_token_king_user_id",
		"checkin_king_user_id",
		"cost_saver_user_id",
		"cost_burner_user_id",
	}).AddRow(int64(2), int64(9), int64(8), int64(7), int64(6), int64(5), int64(9), int64(2))

	mock.ExpectQuery(`(?s)WITH leaderboard_user_stats AS.*exclude_from_leaderboard`).
		WithArgs("2026-05-04", "2026-05-11", "2026-05-01", "2026-06-01", "2026-05-04", "2026-05-11", sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg()).
		WillReturnRows(rows)

	got, err := repo.GetUserLeaderboardBadgeLeaders(context.Background(), weekStart, weekEnd, monthStart, monthEnd, costStart, costEnd, "Asia/Shanghai")
	require.NoError(t, err)
	require.Equal(t, int64(2), got.WeeklyTokenKingUserID)
	require.Equal(t, int64(9), got.MonthlyTokenKingUserID)
	require.Equal(t, int64(8), got.TotalTokenKingUserID)
	require.Equal(t, int64(7), got.NightOwlUserID)
	require.Equal(t, int64(6), got.BurstTokenKingUserID)
	require.Equal(t, int64(5), got.CheckinKingUserID)
	require.Equal(t, int64(9), got.CostSaverUserID)
	require.Equal(t, int64(2), got.CostBurnerUserID)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestUsageLogRepositoryLeaderboardDailyRewardClaimCreateAndRead(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := &usageLogRepository{sql: db}
	createdAt := time.Date(2026, 5, 9, 1, 2, 3, 0, time.UTC)
	rewardDate := "2026-05-04~2026-05-10"

	mock.ExpectQuery("INSERT INTO leaderboard_daily_reward_claims").
		WithArgs(rewardDate, int64(42), 1, 5.0, 101.0, nil, service.LeaderboardRewardModeRedPacket, nil, nil).
		WillReturnRows(sqlmock.NewRows([]string{"id", "created_at"}).AddRow(int64(99), createdAt))

	claim := &service.LeaderboardDailyRewardClaim{
		RewardDate:      rewardDate,
		RewardMode:      service.LeaderboardRewardModeRedPacket,
		UserID:          42,
		Rank:            1,
		Amount:          5,
		TotalActualCost: 101,
	}
	require.NoError(t, repo.CreateLeaderboardDailyRewardClaim(context.Background(), claim))
	require.Equal(t, int64(99), claim.ID)

	mock.ExpectQuery("SELECT id, reward_date::text, user_id, rank, amount, total_actual_cost, redeem_code_id, created_at").
		WithArgs(rewardDate, int64(42), service.LeaderboardRewardModeRedPacket).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "reward_date", "user_id", "rank", "amount", "total_actual_cost", "redeem_code_id", "created_at", "reward_mode", "packet_id", "lottery_run_id",
		}).AddRow(int64(99), rewardDate, int64(42), 1, 5.0, 101.0, int64(700), createdAt, service.LeaderboardRewardModeRedPacket, nil, nil))

	got, err := repo.GetLeaderboardDailyRewardClaimByMode(context.Background(), rewardDate, service.LeaderboardRewardModeRedPacket, 42)
	require.NoError(t, err)
	require.Equal(t, int64(99), got.ID)
	require.Equal(t, rewardDate, got.RewardDate)
	require.NotNil(t, got.RedeemCodeID)
	require.Equal(t, int64(700), *got.RedeemCodeID)
	require.Equal(t, service.LeaderboardRewardModeRedPacket, got.RewardMode)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestUsageLogRepositoryLeaderboardDailyRewardClaimUniqueConflict(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := &usageLogRepository{sql: db}

	mock.ExpectQuery("INSERT INTO leaderboard_daily_reward_claims").
		WillReturnError(&pq.Error{Code: "23505"})

	err := repo.CreateLeaderboardDailyRewardClaim(context.Background(), &service.LeaderboardDailyRewardClaim{
		RewardDate:      "2026-05-04~2026-05-10",
		UserID:          42,
		Rank:            1,
		Amount:          5,
		TotalActualCost: 101,
	})
	require.ErrorIs(t, err, service.ErrLeaderboardDailyRewardAlreadyClaimed)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestUsageLogRepositoryLeaderboardRedPacketEnsureGetAndClaim(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := &usageLogRepository{sql: db}
	rewardDate := "2026-05-04~2026-05-10"
	claimedAt := time.Date(2026, 5, 14, 12, 1, 0, 0, time.UTC)
	createdAt := time.Date(2026, 5, 14, 12, 0, 0, 0, time.UTC)

	mock.ExpectExec("INSERT INTO leaderboard_red_packets").
		WithArgs(rewardDate, 1, 1.25).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("INSERT INTO leaderboard_red_packets").
		WithArgs(rewardDate, 2, 2.75).
		WillReturnResult(sqlmock.NewResult(0, 1))
	require.NoError(t, repo.EnsureLeaderboardRedPackets(context.Background(), rewardDate, []float64{1.25, 2.75}))

	mock.ExpectQuery("FROM leaderboard_red_packets").
		WithArgs(rewardDate).
		WillReturnRows(sqlmock.NewRows([]string{"id", "reward_date", "packet_no", "amount", "claimed_by", "claim_id", "claimed_at", "created_at"}).
			AddRow(int64(1), rewardDate, 1, 1.25, int64(42), int64(100), claimedAt, createdAt).
			AddRow(int64(2), rewardDate, 2, 2.75, nil, nil, nil, createdAt))
	packets, err := repo.GetLeaderboardRedPackets(context.Background(), rewardDate)
	require.NoError(t, err)
	require.Len(t, packets, 2)
	require.NotNil(t, packets[0].ClaimedBy)
	require.Equal(t, int64(42), *packets[0].ClaimedBy)

	mock.ExpectQuery("WITH picked AS").
		WithArgs(rewardDate, int64(42), int64(100)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "reward_date", "packet_no", "amount", "claimed_by", "claim_id", "claimed_at", "created_at"}).
			AddRow(int64(1), rewardDate, 1, 1.25, int64(42), int64(100), claimedAt, createdAt))
	claimed, err := repo.ClaimRandomLeaderboardRedPacket(context.Background(), rewardDate, 42, 100)
	require.NoError(t, err)
	require.Equal(t, 1.25, claimed.Amount)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestUsageLogRepositoryLeaderboardLotteryRunCreateGetAndAttach(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := &usageLogRepository{sql: db}
	rewardDate := "2026-05-04~2026-05-10"
	createdAt := time.Date(2026, 5, 14, 12, 0, 0, 0, time.UTC)

	run := &service.LeaderboardLotteryRun{
		RewardDate:      rewardDate,
		WinnerUserID:    42,
		WinnerRank:      2,
		Amount:          8,
		TotalActualCost: 101,
	}
	mock.ExpectQuery("INSERT INTO leaderboard_lottery_runs").
		WithArgs(rewardDate, int64(42), 2, 8.0, 101.0, nil).
		WillReturnRows(sqlmock.NewRows([]string{"id", "created_at"}).AddRow(int64(900), createdAt))
	require.NoError(t, repo.CreateLeaderboardLotteryRun(context.Background(), run))
	require.Equal(t, int64(900), run.ID)

	mock.ExpectQuery("FROM leaderboard_lottery_runs").
		WithArgs(rewardDate).
		WillReturnRows(sqlmock.NewRows([]string{"id", "reward_date", "winner_user_id", "winner_rank", "amount", "total_actual_cost", "redeem_code_id", "created_at"}).
			AddRow(int64(900), rewardDate, int64(42), 2, 8.0, 101.0, int64(700), createdAt))
	got, err := repo.GetLeaderboardLotteryRun(context.Background(), rewardDate)
	require.NoError(t, err)
	require.NotNil(t, got.RedeemCodeID)
	require.Equal(t, int64(700), *got.RedeemCodeID)

	mock.ExpectExec("UPDATE leaderboard_lottery_runs").
		WithArgs(int64(900), int64(701)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	require.NoError(t, repo.AttachLeaderboardLotteryRunRedeemCode(context.Background(), 900, 701))
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestBuildRequestTypeFilterConditionLegacyFallback(t *testing.T) {
	tests := []struct {
		name      string
		request   int16
		wantWhere string
		wantArg   int16
	}{
		{
			name:      "sync_with_legacy_fallback",
			request:   int16(service.RequestTypeSync),
			wantWhere: "(request_type = $3 OR (request_type = 0 AND stream = FALSE AND openai_ws_mode = FALSE))",
			wantArg:   int16(service.RequestTypeSync),
		},
		{
			name:      "stream_with_legacy_fallback",
			request:   int16(service.RequestTypeStream),
			wantWhere: "(request_type = $3 OR (request_type = 0 AND stream = TRUE AND openai_ws_mode = FALSE))",
			wantArg:   int16(service.RequestTypeStream),
		},
		{
			name:      "ws_v2_with_legacy_fallback",
			request:   int16(service.RequestTypeWSV2),
			wantWhere: "(request_type = $3 OR (request_type = 0 AND openai_ws_mode = TRUE))",
			wantArg:   int16(service.RequestTypeWSV2),
		},
		{
			name:      "invalid_request_type_normalized_to_unknown",
			request:   int16(99),
			wantWhere: "request_type = $3",
			wantArg:   int16(service.RequestTypeUnknown),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			where, args := buildRequestTypeFilterCondition(3, tt.request)
			require.Equal(t, tt.wantWhere, where)
			require.Equal(t, []any{tt.wantArg}, args)
		})
	}
}

func TestBuildRequestTypeFilterConditionWithAliasLegacyFallbackMatrix(t *testing.T) {
	tests := []struct {
		name      string
		request   int16
		wantWhere string
		wantArg   int16
	}{
		{
			name:      "sync_with_aliased_legacy_fallback",
			request:   int16(service.RequestTypeSync),
			wantWhere: "(ul.request_type = $3 OR (ul.request_type = 0 AND ul.stream = FALSE AND ul.openai_ws_mode = FALSE))",
			wantArg:   int16(service.RequestTypeSync),
		},
		{
			name:      "stream_with_aliased_legacy_fallback",
			request:   int16(service.RequestTypeStream),
			wantWhere: "(ul.request_type = $3 OR (ul.request_type = 0 AND ul.stream = TRUE AND ul.openai_ws_mode = FALSE))",
			wantArg:   int16(service.RequestTypeStream),
		},
		{
			name:      "ws_v2_with_aliased_legacy_fallback",
			request:   int16(service.RequestTypeWSV2),
			wantWhere: "(ul.request_type = $3 OR (ul.request_type = 0 AND ul.openai_ws_mode = TRUE))",
			wantArg:   int16(service.RequestTypeWSV2),
		},
		{
			name:      "invalid_request_type_stays_aliased_unknown",
			request:   int16(99),
			wantWhere: "ul.request_type = $3",
			wantArg:   int16(service.RequestTypeUnknown),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			where, args := buildRequestTypeFilterConditionWithAlias(3, tt.request, "ul")
			require.Equal(t, tt.wantWhere, where)
			require.Equal(t, []any{tt.wantArg}, args)
		})
	}
}

func TestGetUserBreakdownStatsRequestTypeLegacyFallbackMatrix(t *testing.T) {
	start := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	end := start.Add(24 * time.Hour)
	streamFalse := false
	streamTrue := true
	billingType := int8(service.BillingTypeBalance)

	tests := []struct {
		name          string
		dim           usagestats.UserBreakdownDimension
		limit         int
		wantCondition string
		wantArgs      []driver.Value
		wantFragments []string
	}{
		{
			name: "sync_preserves_dimensions_and_extra_stream_filter",
			dim: usagestats.UserBreakdownDimension{
				GroupID:      7,
				Model:        "gpt-5.6",
				ModelType:    "requested",
				Endpoint:     "/v1/responses -> https://upstream.example/v1/responses",
				EndpointType: "path",
				UserID:       42,
				APIKeyID:     52,
				AccountID:    62,
				RequestType:  requestTypePtr(service.RequestTypeSync),
				Stream:       &streamFalse,
				BillingType:  &billingType,
			},
			limit:         5,
			wantCondition: "(ul.request_type = $9 OR (ul.request_type = 0 AND ul.stream = FALSE AND ul.openai_ws_mode = FALSE))",
			wantArgs: []driver.Value{
				start, end, int64(7), "gpt-5.6", "/v1/responses -> https://upstream.example/v1/responses",
				int64(42), int64(52), int64(62), int16(service.RequestTypeSync), false, billingType,
			},
			wantFragments: []string{
				"AND ul.group_id = $3",
				"AND COALESCE(NULLIF(TRIM(requested_model), ''), model) = $4",
				"AND ul.inbound_endpoint || ' -> ' || ul.upstream_endpoint = $5",
				"AND ul.user_id = $6",
				"AND ul.api_key_id = $7",
				"AND ul.account_id = $8",
				"AND ul.stream = $10",
				"AND ul.billing_type = $11",
			},
		},
		{
			name: "stream_uses_only_stream_legacy_rows_and_extra_stream_filter",
			dim: usagestats.UserBreakdownDimension{
				RequestType: requestTypePtr(service.RequestTypeStream),
				Stream:      &streamTrue,
			},
			limit:         7,
			wantCondition: "(ul.request_type = $3 OR (ul.request_type = 0 AND ul.stream = TRUE AND ul.openai_ws_mode = FALSE))",
			wantArgs:      []driver.Value{start, end, int16(service.RequestTypeStream), true},
			wantFragments: []string{"AND ul.stream = $4"},
		},
		{
			name: "ws_v2_uses_only_openai_ws_legacy_rows",
			dim: usagestats.UserBreakdownDimension{
				RequestType: requestTypePtr(service.RequestTypeWSV2),
			},
			limit:         9,
			wantCondition: "(ul.request_type = $3 OR (ul.request_type = 0 AND ul.openai_ws_mode = TRUE))",
			wantArgs:      []driver.Value{start, end, int16(service.RequestTypeWSV2)},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var capturedQuery string
			db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherFunc(func(_, actualSQL string) error {
				capturedQuery = actualSQL
				return nil
			})))
			require.NoError(t, err)
			t.Cleanup(func() { _ = db.Close() })
			repo := &usageLogRepository{sql: db}

			mock.ExpectQuery("user breakdown query").
				WithArgs(tt.wantArgs...).
				WillReturnRows(sqlmock.NewRows([]string{
					"user_id", "email", "requests", "input_tokens", "output_tokens", "cache_tokens", "total_tokens", "cost", "actual_cost", "account_cost",
				}).AddRow(int64(42), "user@example.com", int64(3), int64(50), int64(30), int64(10), int64(90), 1.5, 1.25, 0.75))

			rows, err := repo.GetUserBreakdownStats(context.Background(), start, end, tt.dim, tt.limit)
			require.NoError(t, err)
			require.Equal(t, []usagestats.UserBreakdownItem{{
				UserID:       42,
				Email:        "user@example.com",
				Requests:     3,
				InputTokens:  50,
				OutputTokens: 30,
				CacheTokens:  10,
				TotalTokens:  90,
				Cost:         1.5,
				ActualCost:   1.25,
				AccountCost:  0.75,
			}}, rows)
			require.NoError(t, mock.ExpectationsWereMet())

			normalizedQuery := strings.Join(strings.Fields(capturedQuery), " ")
			require.Contains(t, normalizedQuery, tt.wantCondition)
			for _, fragment := range tt.wantFragments {
				require.Contains(t, normalizedQuery, fragment)
			}
			require.Contains(t, normalizedQuery, "GROUP BY ul.user_id, u.email ORDER BY actual_cost DESC")
			require.Contains(t, normalizedQuery, fmt.Sprintf("LIMIT %d", tt.limit))
			require.NotContains(t, normalizedQuery, "exclude_from_leaderboard")
		})
	}
}

func requestTypePtr(requestType service.RequestType) *int16 {
	value := int16(requestType)
	return &value
}

type usageLogScannerStub struct {
	values []any
}

func (s usageLogScannerStub) Scan(dest ...any) error {
	if len(dest) != len(s.values) {
		return fmt.Errorf("scan arg count mismatch: got %d want %d", len(dest), len(s.values))
	}
	for i := range dest {
		dv := reflect.ValueOf(dest[i])
		if dv.Kind() != reflect.Ptr {
			return fmt.Errorf("dest[%d] is not pointer", i)
		}
		dv.Elem().Set(reflect.ValueOf(s.values[i]))
	}
	return nil
}

func TestScanUsageLogRequestTypeAndLegacyFallback(t *testing.T) {
	t.Run("image_size_metadata_is_scanned", func(t *testing.T) {
		now := time.Now().UTC()
		log, err := scanUsageLog(usageLogScannerStub{values: []any{
			int64(4),
			int64(13),
			int64(23),
			int64(33),
			sql.NullString{Valid: true, String: "req-image-metadata"},
			"gpt-image-2",
			sql.NullString{Valid: true, String: "gpt-image-2"},
			sql.NullString{},
			sql.NullString{},
			sql.NullBool{},
			sql.NullInt64{},
			sql.NullInt64{},
			0, 0, 0, 0, 0, 0,
			0, 0.0, // image_output_tokens, image_output_cost
			352, 0.002816, // image_input_tokens, image_input_cost
			0.0, 0.0, 0.0, 0.0, 0.8, 0.8,
			1.0,
			false,
			sql.NullFloat64{},
			int16(service.BillingTypeBalance),
			int16(service.RequestTypeSync),
			false,
			false,
			sql.NullInt64{},
			sql.NullInt64{},
			sql.NullString{},
			sql.NullString{},
			sql.NullString{}, // session_id
			false,            // native_compaction_v2
			2,
			sql.NullString{Valid: true, String: "4K"},
			sql.NullString{Valid: true, String: "1024x1024"},
			sql.NullString{Valid: true, String: "3840x2160"},
			sql.NullString{Valid: true, String: "output"},
			sql.NullString{Valid: true, String: `{"4K":2}`},
			sql.NullString{},
			sql.NullString{},
			sql.NullString{},
			sql.NullString{},
			false,
			sql.NullInt64{},
			sql.NullString{},
			sql.NullString{},
			sql.NullString{},
			sql.NullFloat64{},
			sql.NullString{},
			now,
			sql.NullString{Valid: true, String: service.BillingSettlementApplied},
			sql.NullString{},
		}})
		require.NoError(t, err)
		require.Equal(t, 2, log.ImageCount)
		require.NotNil(t, log.ImageSize)
		require.Equal(t, "4K", *log.ImageSize)
		require.NotNil(t, log.ImageInputSize)
		require.Equal(t, "1024x1024", *log.ImageInputSize)
		require.NotNil(t, log.ImageOutputSize)
		require.Equal(t, "3840x2160", *log.ImageOutputSize)
		require.NotNil(t, log.ImageSizeSource)
		require.Equal(t, "output", *log.ImageSizeSource)
		require.Equal(t, map[string]int{"4K": 2}, log.ImageSizeBreakdown)
		require.Equal(t, 352, log.ImageInputTokens)
		require.InDelta(t, 0.002816, log.ImageInputCost, 1e-12)
	})

	t.Run("request_type_ws_v2_overrides_legacy", func(t *testing.T) {
		now := time.Now().UTC()
		log, err := scanUsageLog(usageLogScannerStub{values: []any{
			int64(1),  // id
			int64(10), // user_id
			int64(20), // api_key_id
			int64(30), // account_id
			sql.NullString{Valid: true, String: "req-1"},
			"gpt-5", // model
			sql.NullString{Valid: true, String: "gpt-5"}, // requested_model
			sql.NullString{},  // upstream_model
			sql.NullString{},  // upstream_response_model
			sql.NullBool{},    // upstream_model_mismatch
			sql.NullInt64{},   // group_id
			sql.NullInt64{},   // subscription_id
			1,                 // input_tokens
			2,                 // output_tokens
			3,                 // cache_creation_tokens
			4,                 // cache_read_tokens
			5,                 // cache_creation_5m_tokens
			6,                 // cache_creation_1h_tokens
			0,                 // image_output_tokens
			0.0,               // image_output_cost
			0,                 // image_input_tokens
			0.0,               // image_input_cost
			0.1,               // input_cost
			0.2,               // output_cost
			0.3,               // cache_creation_cost
			0.4,               // cache_read_cost
			1.0,               // total_cost
			0.9,               // actual_cost
			1.0,               // rate_multiplier
			false,             // long_context_billing_applied
			sql.NullFloat64{}, // account_rate_multiplier
			int16(service.BillingTypeBalance),
			int16(service.RequestTypeWSV2),
			false, // legacy stream
			false, // legacy openai ws
			sql.NullInt64{},
			sql.NullInt64{},
			sql.NullString{},
			sql.NullString{},
			sql.NullString{}, // session_id
			false,            // native_compaction_v2
			0,
			sql.NullString{},
			sql.NullString{}, // image_input_size
			sql.NullString{}, // image_output_size
			sql.NullString{}, // image_size_source
			sql.NullString{}, // image_size_breakdown
			sql.NullString{Valid: true, String: "priority"},
			sql.NullString{},
			sql.NullString{},
			sql.NullString{},
			false,
			sql.NullInt64{},   // channel_id
			sql.NullString{},  // model_mapping_chain
			sql.NullString{},  // billing_tier
			sql.NullString{},  // billing_mode
			sql.NullFloat64{}, // account_stats_cost
			sql.NullString{},  // media_type
			now,
			sql.NullString{Valid: true, String: service.BillingSettlementApplied},
			sql.NullString{},
		}})
		require.NoError(t, err)
		require.NotNil(t, log.ServiceTier)
		require.Equal(t, "priority", *log.ServiceTier)
		require.Equal(t, service.RequestTypeWSV2, log.RequestType)
		require.True(t, log.Stream)
		require.True(t, log.OpenAIWSMode)
	})

	t.Run("request_type_unknown_falls_back_to_legacy", func(t *testing.T) {
		now := time.Now().UTC()
		log, err := scanUsageLog(usageLogScannerStub{values: []any{
			int64(2),
			int64(11),
			int64(21),
			int64(31),
			sql.NullString{Valid: true, String: "req-2"},
			"gpt-5",
			sql.NullString{Valid: true, String: "gpt-5"},
			sql.NullString{},
			sql.NullString{},
			sql.NullBool{},
			sql.NullInt64{},
			sql.NullInt64{},
			1, 2, 3, 4, 5, 6,
			0, 0.0, // image_output_tokens, image_output_cost
			0, 0.0, // image_input_tokens, image_input_cost
			0.1, 0.2, 0.3, 0.4, 1.0, 0.9,
			1.0,
			false,
			sql.NullFloat64{},
			int16(service.BillingTypeBalance),
			int16(service.RequestTypeUnknown),
			true,
			false,
			sql.NullInt64{},
			sql.NullInt64{},
			sql.NullString{},
			sql.NullString{},
			sql.NullString{}, // session_id
			false,            // native_compaction_v2
			0,
			sql.NullString{},
			sql.NullString{}, // image_input_size
			sql.NullString{}, // image_output_size
			sql.NullString{}, // image_size_source
			sql.NullString{}, // image_size_breakdown
			sql.NullString{Valid: true, String: "flex"},
			sql.NullString{},
			sql.NullString{},
			sql.NullString{},
			false,
			sql.NullInt64{},   // channel_id
			sql.NullString{},  // model_mapping_chain
			sql.NullString{},  // billing_tier
			sql.NullString{},  // billing_mode
			sql.NullFloat64{}, // account_stats_cost
			sql.NullString{},  // media_type
			now,
			sql.NullString{Valid: true, String: service.BillingSettlementApplied},
			sql.NullString{},
		}})
		require.NoError(t, err)
		require.NotNil(t, log.ServiceTier)
		require.Equal(t, "flex", *log.ServiceTier)
		require.Equal(t, service.RequestTypeStream, log.RequestType)
		require.True(t, log.Stream)
		require.False(t, log.OpenAIWSMode)
	})

	t.Run("service_tier_is_scanned", func(t *testing.T) {
		now := time.Now().UTC()
		log, err := scanUsageLog(usageLogScannerStub{values: []any{
			int64(3),
			int64(12),
			int64(22),
			int64(32),
			sql.NullString{Valid: true, String: "req-3"},
			"gpt-5.4",
			sql.NullString{Valid: true, String: "gpt-5.4"},
			sql.NullString{},
			sql.NullString{},
			sql.NullBool{},
			sql.NullInt64{},
			sql.NullInt64{},
			1, 2, 3, 4, 5, 6,
			0, 0.0, // image_output_tokens, image_output_cost
			0, 0.0, // image_input_tokens, image_input_cost
			0.1, 0.2, 0.3, 0.4, 1.0, 0.9,
			1.0,
			false,
			sql.NullFloat64{},
			int16(service.BillingTypeBalance),
			int16(service.RequestTypeSync),
			false,
			false,
			sql.NullInt64{},
			sql.NullInt64{},
			sql.NullString{},
			sql.NullString{},
			sql.NullString{}, // session_id
			false,            // native_compaction_v2
			0,
			sql.NullString{},
			sql.NullString{}, // image_input_size
			sql.NullString{}, // image_output_size
			sql.NullString{}, // image_size_source
			sql.NullString{}, // image_size_breakdown
			sql.NullString{Valid: true, String: "priority"},
			sql.NullString{},
			sql.NullString{},
			sql.NullString{},
			false,
			sql.NullInt64{},   // channel_id
			sql.NullString{},  // model_mapping_chain
			sql.NullString{},  // billing_tier
			sql.NullString{},  // billing_mode
			sql.NullFloat64{}, // account_stats_cost
			sql.NullString{},  // media_type
			now,
			sql.NullString{Valid: true, String: service.BillingSettlementApplied},
			sql.NullString{},
		}})
		require.NoError(t, err)
		require.NotNil(t, log.ServiceTier)
		require.Equal(t, "priority", *log.ServiceTier)
	})

}
