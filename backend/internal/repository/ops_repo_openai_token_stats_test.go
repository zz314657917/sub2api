package repository

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

const tokenStatsPageQuery = `WITH stats AS MATERIALIZED \(.*GROUP BY ul\.model.*ORDER BY request_count DESC, model ASC\s+`
const tokenStatsTotalJoin = `\s*\).*SELECT totals\.total,.*FROM \(SELECT COUNT\(\*\) AS total FROM stats\) totals LEFT JOIN page ON TRUE ORDER BY page\.request_count DESC, page\.model ASC`

func TestOpsRepositoryGetOpenAITokenStats_PaginationMode(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := &opsRepository{db: db}

	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	end := start.Add(24 * time.Hour)
	groupID := int64(9)

	filter := &service.OpsOpenAITokenStatsFilter{
		TimeRange: "1d",
		StartTime: start,
		EndTime:   end,
		Platform:  " OpenAI ",
		GroupID:   &groupID,
		Page:      2,
		PageSize:  10,
	}

	rows := sqlmock.NewRows([]string{
		"total",
		"model",
		"request_count",
		"avg_tokens_per_sec",
		"avg_first_token_ms",
		"total_output_tokens",
		"avg_duration_ms",
		"requests_with_first_token",
	}).
		AddRow(int64(13), "gpt-4.1", int64(20), 10.2, 240.0, int64(2500), int64(900), int64(20)).
		AddRow(int64(13), "gpt-4o-mini", int64(20), 21.56, 120.34, int64(3000), int64(850), int64(18))

	mock.ExpectQuery(tokenStatsPageQuery+`LIMIT \$5 OFFSET \$6`+tokenStatsTotalJoin).
		WithArgs(start, end, groupID, "openai", 10, 10).
		WillReturnRows(rows)

	resp, err := repo.GetOpenAITokenStats(context.Background(), filter)
	require.NoError(t, err)
	require.NotNil(t, resp)
	require.Equal(t, int64(13), resp.Total)
	require.Equal(t, 2, resp.Page)
	require.Equal(t, 10, resp.PageSize)
	require.Nil(t, resp.TopN)
	require.Equal(t, "openai", resp.Platform)
	require.NotNil(t, resp.GroupID)
	require.Equal(t, groupID, *resp.GroupID)
	require.Len(t, resp.Items, 2)
	require.Equal(t, "gpt-4o-mini", resp.Items[1].Model)
	require.NotNil(t, resp.Items[1].AvgTokensPerSec)
	require.InDelta(t, 21.56, *resp.Items[1].AvgTokensPerSec, 0.0001)
	require.NotNil(t, resp.Items[1].AvgFirstTokenMs)
	require.InDelta(t, 120.34, *resp.Items[1].AvgFirstTokenMs, 0.0001)

	require.NoError(t, mock.ExpectationsWereMet())
}

func TestOpsRepositoryGetOpenAITokenStats_TopNMode(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := &opsRepository{db: db}

	start := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	end := start.Add(time.Hour)
	filter := &service.OpsOpenAITokenStatsFilter{
		TimeRange: "1h",
		StartTime: start,
		EndTime:   end,
		TopN:      5,
	}

	rows := sqlmock.NewRows([]string{
		"total",
		"model",
		"request_count",
		"avg_tokens_per_sec",
		"avg_first_token_ms",
		"total_output_tokens",
		"avg_duration_ms",
		"requests_with_first_token",
	}).
		AddRow(int64(1), "gpt-4o", int64(5), nil, nil, int64(0), int64(0), int64(0))

	mock.ExpectQuery(tokenStatsPageQuery+`LIMIT \$3`+tokenStatsTotalJoin).
		WithArgs(start, end, 5).
		WillReturnRows(rows)

	resp, err := repo.GetOpenAITokenStats(context.Background(), filter)
	require.NoError(t, err)
	require.NotNil(t, resp)
	require.NotNil(t, resp.TopN)
	require.Equal(t, 5, *resp.TopN)
	require.Equal(t, 0, resp.Page)
	require.Equal(t, 0, resp.PageSize)
	require.Len(t, resp.Items, 1)
	require.Nil(t, resp.Items[0].AvgTokensPerSec)
	require.Nil(t, resp.Items[0].AvgFirstTokenMs)

	require.NoError(t, mock.ExpectationsWereMet())
}

// Run against a disposable, task-owned PostgreSQL instance only.
func TestOpsRepositoryGetOpenAITokenStats_Postgres(t *testing.T) {
	dsn := os.Getenv("OPS_TOKEN_STATS_TEST_DSN")
	if dsn == "" {
		t.Skip("OPS_TOKEN_STATS_TEST_DSN not set; requires disposable PostgreSQL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	admin, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer admin.Close()
	schema := fmt.Sprintf("ops_token_stats_%d", time.Now().UnixNano())
	_, err = admin.ExecContext(ctx, "CREATE SCHEMA "+schema)
	require.NoError(t, err)
	defer func() { _, err := admin.Exec("DROP SCHEMA " + schema + " CASCADE"); require.NoError(t, err) }()
	u, err := url.Parse(dsn)
	require.NoError(t, err)
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	db, err := sql.Open("postgres", u.String())
	require.NoError(t, err)
	defer db.Close()
	_, err = db.ExecContext(ctx, `
CREATE TABLE accounts (id bigint PRIMARY KEY, platform text);
CREATE TABLE groups (id bigint PRIMARY KEY, platform text);
CREATE TABLE usage_logs (group_id bigint, account_id bigint, created_at timestamptz,
  model text, output_tokens integer NOT NULL, duration_ms integer, first_token_ms integer);
INSERT INTO accounts VALUES (1, 'openai'), (2, 'other');
INSERT INTO groups VALUES (1, 'openai'), (2, 'other');
INSERT INTO usage_logs VALUES
  (1, 2, '2026-06-01 00:00Z', 'gpt-b', 101, 1000, 123),
  (1, 2, '2026-06-01 00:01Z', 'gpt-b', 100, 4001, 124),
  (1, 1, '2026-06-01 00:02Z', 'gpt-b', 5, 0, NULL),
  (1, 1, '2026-06-01 00:03Z', 'gpt-b', 0, 9000, NULL),
  (1, 1, '2026-06-01 00:04Z', 'gpt-b', 7, NULL, NULL),
  (1, 1, '2026-06-01 00:05Z', 'gpt-a', 0, 500, NULL),
  (NULL, 1, '2026-06-01 00:06Z', 'gpt-c', 1, 200, 40),
  (2, 1, '2026-06-01 00:07Z', 'gpt-filtered-platform', 100, 100, 10),
  (1, 1, '2026-06-01 00:08Z', 'claude-filtered', 100, 100, 10),
  (1, 1, '2026-06-01 01:00Z', 'gpt-filtered-end', 100, 100, 10);
`)
	require.NoError(t, err)
	repo := &opsRepository{db: db}
	start := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	filter := &service.OpsOpenAITokenStatsFilter{
		StartTime: start, EndTime: start.Add(time.Hour), Platform: " OpenAI ", TopN: 2,
	}
	get := func() *service.OpsOpenAITokenStatsResponse {
		t.Helper()
		resp, err := repo.GetOpenAITokenStats(ctx, filter)
		require.NoError(t, err)
		return resp
	}
	resp := get()
	require.EqualValues(t, 3, resp.Total)
	require.NotNil(t, resp.TopN)
	require.Equal(t, 2, *resp.TopN)
	require.Len(t, resp.Items, 2)
	mixed, invalid := resp.Items[0], resp.Items[1]
	require.Equal(t, "gpt-b", mixed.Model)
	require.EqualValues(t, 5, mixed.RequestCount)
	require.EqualValues(t, 213, mixed.TotalOutputTokens)
	require.EqualValues(t, 3500, mixed.AvgDurationMs)
	require.EqualValues(t, 2, mixed.RequestsWithFirstToken)
	require.NotNil(t, mixed.AvgTokensPerSec)
	require.InDelta(t, 40.19, *mixed.AvgTokensPerSec, 0.0001)
	require.NotNil(t, mixed.AvgFirstTokenMs)
	require.InDelta(t, 123.5, *mixed.AvgFirstTokenMs, 0.0001)
	require.Equal(t, "gpt-a", invalid.Model)
	require.Nil(t, invalid.AvgTokensPerSec)
	require.Nil(t, invalid.AvgFirstTokenMs)

	groupID := int64(1)
	filter.GroupID, filter.TopN, filter.Page, filter.PageSize = &groupID, 0, 2, 1
	resp = get()
	require.EqualValues(t, 2, resp.Total)
	require.Equal(t, []*service.OpsOpenAITokenStatsItem{invalid}, resp.Items)
	filter.Page = 3
	resp = get()
	require.EqualValues(t, 2, resp.Total, "an empty page still reports the unpaginated group count")
	require.NotNil(t, resp.Items)
	require.Empty(t, resp.Items)
	filter.EndTime = start
	resp = get()
	require.Zero(t, resp.Total)
	require.NotNil(t, resp.Items)
	require.Empty(t, resp.Items)
}

func TestOpsRepositoryGetOpenAITokenStats_EmptyResult(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := &opsRepository{db: db}

	start := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	end := start.Add(30 * time.Minute)
	filter := &service.OpsOpenAITokenStatsFilter{
		TimeRange: "30m",
		StartTime: start,
		EndTime:   end,
		Page:      1,
		PageSize:  20,
	}

	mock.ExpectQuery(tokenStatsPageQuery+`LIMIT \$3 OFFSET \$4`+tokenStatsTotalJoin).
		WithArgs(start, end, 20, 0).
		WillReturnRows(sqlmock.NewRows([]string{
			"total",
			"model",
			"request_count",
			"avg_tokens_per_sec",
			"avg_first_token_ms",
			"total_output_tokens",
			"avg_duration_ms",
			"requests_with_first_token",
		}).AddRow(int64(0), nil, nil, nil, nil, nil, nil, nil))

	resp, err := repo.GetOpenAITokenStats(context.Background(), filter)
	require.NoError(t, err)
	require.NotNil(t, resp)
	require.Equal(t, int64(0), resp.Total)
	require.Len(t, resp.Items, 0)
	require.Equal(t, 1, resp.Page)
	require.Equal(t, 20, resp.PageSize)

	require.NoError(t, mock.ExpectationsWereMet())
}
