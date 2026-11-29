package repository

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/migrations"
	"github.com/stretchr/testify/require"
)

// Opt in only with a disposable test DB. One connection, pg_temp-only search
// path; apply the actual migration to this session's tables, never public.
func TestKeyRiskPostgresDetectionAndEpisodes(t *testing.T) {
	dsn := os.Getenv("KEY_RISK_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("requires a disposable PostgreSQL database")
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer db.Close()
	db.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	exec := func(query string, args ...any) {
		t.Helper()
		_, err := db.ExecContext(ctx, query, args...)
		require.NoError(t, err)
	}
	exec(`SET search_path TO pg_temp; CREATE TEMP TABLE users(id bigint PRIMARY KEY,deleted_at timestamptz);
 CREATE TEMP TABLE api_keys(id bigint PRIMARY KEY,user_id bigint,name text,deleted_at timestamptz);
 CREATE TEMP TABLE usage_logs(user_id bigint,api_key_id bigint,created_at timestamptz,ip_address text);
 INSERT INTO users VALUES (1),(2); INSERT INTO api_keys SELECT n,1,'key '||n,NULL FROM generate_series(1,7) n`)
	migration, err := migrations.FS.ReadFile("268_api_key_risk_alerts.sql")
	require.NoError(t, err)
	exec(string(migration))
	migration, err = migrations.FS.ReadFile("271_key_risk_alert_preferences.sql")
	require.NoError(t, err)
	exec(string(migration))
	r := NewKeyRiskAlertRepository(db)
	w := 5 * time.Minute
	end := time.Now().UTC().Truncate(w)
	start := end.Add(-2 * w)
	log := func(uid, k int, n int, at time.Time, source any) {
		exec(`INSERT INTO usage_logs SELECT $1,$2,$3,'192.0.2.1',$4::cidr FROM generate_series(1,$5::int)`, uid, k, at, source, n)
	}
	scan := func(at time.Time) { require.NoError(t, r.Scan(ctx, at.Add(-2*w), at.Add(-w), at)) }
	// Positive; switch A->B; AB->AC; insufficient per-source volume; missing
	// evidence; different owners; partial last window. No cross-key pooling.
	for i, at := range []time.Time{start, start.Add(w)} {
		log(1, 1, 2, at, "192.0.2.1")
		log(1, 1, 2, at, "2001:db8::/64")
		log(1, 2, 2, at, []string{"192.0.2.1", "192.0.2.2"}[i])
		log(1, 3, 2, at, "192.0.2.1")
		log(1, 3, 2, at, []string{"192.0.2.2", "192.0.2.3"}[i])
		log(1, 4, 2, at, "192.0.2.1")
		log(1, 4, 1, at, "192.0.2.2")
		log(1, 5, 4, at, nil)
		log(1, 6, 2, at, "192.0.2.1")
		log(2, 6, 2, at, "192.0.2.2")
		log(1, 7, 2, at, "192.0.2.1")
	}
	log(1, 7, 2, end.Add(-w), "192.0.2.2")
	log(1, 7, 2, end, "192.0.2.2")
	list := func(uid int64) int { items, err := r.List(ctx, uid); require.NoError(t, err); return len(items) }
	exec(`UPDATE api_key_risk_scan_state SET enabled_at=$1`, start.Add(time.Second))
	scan(end)
	require.Zero(t, list(1))
	exec(`UPDATE api_key_risk_scan_state SET enabled_at=$1`, start)
	scan(end)
	scan(end)
	items, err := r.List(ctx, 1)
	require.NoError(t, err)
	require.Len(t, items, 1)
	id := items[0].ID
	require.EqualValues(t, 1, items[0].APIKeyID)
	require.Equal(t, 2, items[0].SourceCount)
	require.Zero(t, list(2))
	ok, err := r.Ack(ctx, 2, id)
	require.NoError(t, err)
	require.False(t, ok)
	for i := 0; i < 2; i++ {
		ok, err = r.Ack(ctx, 1, id)
		require.NoError(t, err)
		require.True(t, ok)
	}
	require.Zero(t, list(1))
	log(1, 1, 2, end, "192.0.2.1")
	log(1, 1, 2, end, "2001:db8::/64")
	scan(end.Add(w))
	require.Zero(t, list(1))
	notes, err := r.PendingNotifications(ctx, 10)
	require.NoError(t, err)
	require.Len(t, notes, 1)
	require.Equal(t, id, notes[0].ID)
	require.NoError(t, r.MarkNotified(ctx, id))
	last := end.Add(w)
	var ended sql.NullTime
	scan(last.Add(24*time.Hour - w))
	require.NoError(t, db.QueryRowContext(ctx, `SELECT ended_at FROM api_key_risk_alerts WHERE id=$1`, id).Scan(&ended))
	require.False(t, ended.Valid)
	next := last.Add(24 * time.Hour)
	for _, at := range []time.Time{next.Add(-2 * w), next.Add(-w)} {
		log(1, 1, 2, at, "192.0.2.1")
		log(1, 1, 2, at, "2001:db8::/64")
	}
	scan(next)
	scan(last)
	items, err = r.List(ctx, 1)
	require.NoError(t, err)
	require.Len(t, items, 1)
	require.NotEqual(t, id, items[0].ID)
	require.NoError(t, db.QueryRowContext(ctx, `SELECT ended_at FROM api_key_risk_alerts WHERE id=$1`, id).Scan(&ended))
	require.True(t, ended.Time.Equal(next))
}
