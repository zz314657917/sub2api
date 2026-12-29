package repository

import (
	"context"
	"database/sql"
	"errors"
	"net"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestAnnualReportHighlightsSQL(t *testing.T) {
	loc := time.FixedZone("UTC+8", 8*3600)
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, loc)
	end := start.AddDate(1, 0, 0)
	now := time.Date(2026, 12, 23, 21, 0, 30, 123456789, loc)
	const selection = `^WITH by_model AS \( SELECT NULLIF\(BTRIM\(requested_model, .+?\), ''\) COLLATE "C" AS requested_name, COUNT\(\*\) AS requests, MAX\(created_at\) AS last_call_at FROM usage_logs WHERE user_id = \$1 AND created_at >= \$2 AND created_at < \$3 AND created_at <= \$4 GROUP BY 1 \), top_models AS \( SELECT requested_name, requests FROM by_model WHERE requested_name IS NOT NULL ORDER BY requests DESC, requested_name ASC LIMIT 5 \) SELECT \(SELECT COALESCE\(json_agg\(json_build_object\('model', requested_name, 'requests', requests\) ORDER BY requests DESC, requested_name ASC\), '\[\]'::json\) FROM top_models\), MAX\(last_call_at\) FROM by_model$`
	for _, tc := range []struct {
		name    string
		payload string
		models  []service.UserAnnualReportModelStat
		last    *time.Time
	}{
		{
			name: "models and latest", payload: `[{"model":"a-model","requests":9007199254740993},{"model":"z-model","requests":2}]`,
			models: []service.UserAnnualReportModelStat{{Model: "a-model", Requests: 9007199254740993}, {Model: "z-model", Requests: 2}},
			last:   new(now.Add(-time.Second)),
		},
		{name: "latest without requested model", payload: `[]`, models: []service.UserAnnualReportModelStat{}, last: new(now.Add(-time.Second))},
		{name: "no retained rows", payload: `[]`, models: []service.UserAnnualReportModelStat{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer db.Close()
			mock.ExpectQuery(selection).WithArgs(int64(42), start, end, now.Truncate(time.Microsecond)).
				WillReturnRows(sqlmock.NewRows([]string{"top_models", "last_call_at"}).AddRow(tc.payload, tc.last))
			models, last, err := (&usageLogRepository{db: db}).GetUserAnnualUsageHighlights(context.Background(), 42, start, end, now)
			require.NoError(t, err)
			require.Equal(t, tc.models, models)
			if tc.last == nil {
				require.True(t, last.IsZero())
			} else {
				require.Equal(t, *tc.last, last)
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestAnnualReportHighlightsQueryError(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	now := time.Now().UTC()
	broken := errors.New("retained usage unavailable")
	mock.ExpectQuery(`^WITH by_model`).WillReturnError(broken)
	models, last, err := (&usageLogRepository{db: db}).GetUserAnnualUsageHighlights(context.Background(), 42, now, now, now)
	require.ErrorIs(t, err, broken)
	require.Nil(t, models)
	require.True(t, last.IsZero())
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestAnnualReportHighlightsPostgres(t *testing.T) {
	// Uses only a fresh temporary table on a disposable local cluster. Do not
	// run the application migrations or read any real usage logs for this test.
	db := annualReportDisposablePostgres(t)
	ctx := context.Background()
	db.SetMaxOpenConns(1)
	_, err := db.ExecContext(ctx, `CREATE TEMP TABLE usage_logs (
		user_id BIGINT NOT NULL, created_at TIMESTAMPTZ NOT NULL,
		requested_model TEXT, model TEXT, upstream_model TEXT, request_id TEXT
	)`)
	require.NoError(t, err)
	loc := time.FixedZone("UTC+8", 8*3600)
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, loc)
	end := start.AddDate(1, 0, 0)
	now := end.Add(-time.Hour)
	insert := func(id int64, at time.Time, requested any) {
		t.Helper()
		_, err := db.ExecContext(ctx, `INSERT INTO usage_logs VALUES ($1, $2, $3, 'legacy-private', 'mapped-private', 'request-private')`, id, at, requested)
		require.NoError(t, err)
	}
	insert(42, start, "\t\u00a0a-model\u3000 ") // Exact year start; trims before grouping.
	for range 4 {
		insert(42, start.Add(time.Second), "a-model")
		insert(42, start.Add(time.Second), "z-model")
		insert(42, start.Add(time.Second), "\t\r\n\u3000 ")
		insert(42, start.Add(time.Second), nil)
	}
	for range 3 {
		insert(42, start.Add(time.Second), "middle")
	}
	for range 2 {
		insert(42, start.Add(time.Second), "D-model")
		insert(42, start.Add(time.Second), "Z-model")
	}
	insert(42, start.Add(time.Second), "b-model")
	insert(42, now, "b-model") // Latest at generation, but loses the tie for fifth under C collation.
	insert(42, now.Add(time.Microsecond), nil)
	insert(42, now.Add(2*time.Microsecond), "\t\u00a0 ")
	insert(42, start.Add(-time.Microsecond), "z-model")
	insert(42, end, "z-model")
	for range 5 {
		insert(43, now, "user-43")
	}
	insert(45, now, " \t ")

	want := []service.UserAnnualReportModelStat{
		{Model: "a-model", Requests: 5}, {Model: "z-model", Requests: 4}, {Model: "middle", Requests: 3},
		{Model: "D-model", Requests: 2}, {Model: "Z-model", Requests: 2},
	}
	repo := &usageLogRepository{db: db}
	models, last, err := repo.GetUserAnnualUsageHighlights(ctx, 42, start, end, now.Add(999*time.Nanosecond))
	require.NoError(t, err)
	require.Equal(t, want, models)
	require.True(t, last.Equal(now))
	models, last, err = repo.GetUserAnnualUsageHighlights(ctx, 42, start, end, end)
	require.NoError(t, err)
	require.Equal(t, want, models)
	require.True(t, last.Equal(now.Add(2*time.Microsecond)))
	models, last, err = repo.GetUserAnnualUsageHighlights(ctx, 43, start, end, now)
	require.NoError(t, err)
	require.Equal(t, []service.UserAnnualReportModelStat{{Model: "user-43", Requests: 5}}, models)
	require.True(t, last.Equal(now))
	models, last, err = repo.GetUserAnnualUsageHighlights(ctx, 44, start, end, now)
	require.NoError(t, err)
	require.Equal(t, []service.UserAnnualReportModelStat{}, models)
	require.True(t, last.IsZero())
	models, last, err = repo.GetUserAnnualUsageHighlights(ctx, 45, start, end, now)
	require.NoError(t, err)
	require.Equal(t, []service.UserAnnualReportModelStat{}, models)
	require.True(t, last.Equal(now))
}

func annualReportDisposablePostgres(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("ANNUAL_REPORT_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set ANNUAL_REPORT_TEST_POSTGRES_DSN for a disposable loopback PostgreSQL database")
	}
	u, err := url.Parse(dsn)
	require.NoError(t, err)
	require.Equal(t, "postgres", u.Scheme)
	ip := net.ParseIP(u.Hostname())
	require.NotNil(t, ip)
	require.True(t, ip.IsLoopback())
	require.Equal(t, "/annual_report_test", u.Path)
	// Reject query parameters that could override the URL's connection target.
	require.Equal(t, "sslmode=disable", u.RawQuery)
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	return db
}
