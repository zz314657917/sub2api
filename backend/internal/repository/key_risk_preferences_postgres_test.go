package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	entschema "entgo.io/ent/dialect/sql/schema"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/migrate"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/Wei-Shaw/sub2api/migrations"
	"github.com/stretchr/testify/require"
)

func newKeyRiskPostgresSchema(t *testing.T) (context.Context, *sql.DB, *sql.DB) {
	t.Helper()
	dsn := os.Getenv("KEY_RISK_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("requires disposable PostgreSQL")
	}
	admin, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = admin.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	schema := fmt.Sprintf("backend_keyrisk_%d_%d", os.Getpid(), time.Now().UnixNano())
	_, err = admin.ExecContext(ctx, "CREATE SCHEMA "+schema)
	require.NoError(t, err)
	t.Cleanup(func() { _, err := admin.Exec("DROP SCHEMA " + schema + " CASCADE"); require.NoError(t, err) })
	if strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://") {
		u, err := url.Parse(dsn)
		require.NoError(t, err)
		q := u.Query()
		q.Set("search_path", schema)
		u.RawQuery = q.Encode()
		dsn = u.String()
	} else {
		dsn += " search_path=" + schema
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	return ctx, db, admin
}

// Verify the actual Ent repositories (not just the SQL helpers) join and
// roll back the caller's transaction, and persist only explicit fields.
func TestKeyRiskPostgresEntPreferenceTransactions(t *testing.T) {
	ctx, db, _ := newKeyRiskPostgresSchema(t)
	client := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))
	var tables []*entschema.Table
	for _, src := range []*entschema.Table{migrate.UsersTable, migrate.UserAllowedGroupsTable, migrate.APIKeysTable} {
		table := *src
		table.ForeignKeys = nil
		tables = append(tables, &table)
	}
	require.NoError(t, migrate.Create(ctx, client.Schema, tables, migrate.WithForeignKeys(false)))
	_, err := db.ExecContext(ctx, `CREATE TABLE usage_logs(created_at timestamptz);`)
	require.NoError(t, err)
	migration, err := migrations.FS.ReadFile("268_api_key_risk_alerts.sql")
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, string(migration))
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `ALTER TABLE api_key_risk_alerts ADD COLUMN cancelled_at timestamptz`)
	require.NoError(t, err)
	u, err := client.User.Create().SetEmail("risk@example.test").SetPasswordHash("test").Save(ctx)
	require.NoError(t, err)
	users := newUserRepositoryWithSQL(client, db)
	keys := newAPIKeyRepositoryWithSQL(client, db)
	key := &service.APIKey{Key: "sk-risk-pref-test", Name: "test", UserID: u.ID, Status: service.StatusActive}
	require.NoError(t, keys.Create(ctx, key))
	_, err = db.ExecContext(ctx, `INSERT INTO api_key_risk_alerts(user_id,api_key_id,key_name,detected_at,last_hit_at,source_count) VALUES($1,$2,'test',now(),now(),2)`, u.ID, key.ID)
	require.NoError(t, err)
	check := func(enabled, muted, cancelled bool) {
		t.Helper()
		user, err := users.GetByID(ctx, u.ID)
		require.NoError(t, err)
		require.Equal(t, enabled, user.KeyRiskAlertsEnabled)
		k, err := keys.GetByID(ctx, key.ID)
		require.NoError(t, err)
		require.Equal(t, muted, k.RiskAlertsMuted)
		require.Equal(t, enabled, k.User.KeyRiskAlertsEnabled)
		var c, e bool
		require.NoError(t, db.QueryRowContext(ctx, `SELECT cancelled_at IS NOT NULL, ended_at IS NOT NULL FROM api_key_risk_alerts WHERE api_key_id=$1`, key.ID).Scan(&c, &e))
		require.Equal(t, cancelled, c)
		require.Equal(t, cancelled, e)
	}
	check(true, false, false)
	abort := errors.New("abort outer transaction")
	updateUser := func(txCtx context.Context) error {
		user, err := users.GetByID(txCtx, u.ID)
		if err != nil {
			return err
		}
		user.KeyRiskAlertsEnabled = false
		return users.Update(txCtx, user, service.UserUpdateFields{KeyRiskAlertsEnabled: true})
	}
	err = users.WithUserProfileIdentityTx(ctx, func(txCtx context.Context) error {
		if err := updateUser(txCtx); err != nil {
			return err
		}
		return abort
	})
	require.ErrorIs(t, err, abort)
	check(true, false, false)
	key.RiskAlertsMuted = true
	err = users.WithUserProfileIdentityTx(ctx, func(txCtx context.Context) error {
		if err := keys.Update(txCtx, key, service.APIKeyUpdateFields{RiskAlertsMuted: true}); err != nil {
			return err
		}
		return abort
	})
	require.ErrorIs(t, err, abort)
	check(true, false, false)
	require.NoError(t, users.WithUserProfileIdentityTx(ctx, updateUser))
	check(false, false, true)
	require.NoError(t, keys.Update(ctx, key, service.APIKeyUpdateFields{RiskAlertsMuted: true}))
	check(false, true, true)
	key.RiskAlertsMuted = false
	key.Name = "renamed"
	require.NoError(t, keys.Update(ctx, key, service.APIKeyUpdateFields{Name: true}))
	check(false, true, true)
	user, err := users.GetByID(ctx, u.ID)
	require.NoError(t, err)
	user.KeyRiskAlertsEnabled = true
	user.Username = "renamed"
	require.NoError(t, users.Update(ctx, user, service.UserUpdateFields{Username: true}))
	check(false, true, true)
	require.NoError(t, keys.Update(ctx, key, service.APIKeyUpdateFields{RiskAlertsMuted: true}))
	check(false, false, true)
}

// Separate connections are essential here: the final outbox check and scan
// must wait for the preference transaction, not use a snapshot taken before it.
func TestKeyRiskPreferencesPostgresRacesAndResume(t *testing.T) {
	ctx, db, admin := newKeyRiskPostgresSchema(t)
	exec := func(q string, args ...any) {
		t.Helper()
		_, err := db.ExecContext(ctx, q, args...)
		require.NoError(t, err)
	}
	exec(`CREATE TABLE users(id bigint PRIMARY KEY,created_at timestamptz DEFAULT now(), deleted_at timestamptz);
 CREATE TABLE api_keys(id bigint PRIMARY KEY,user_id bigint,name text,created_at timestamptz DEFAULT now(),deleted_at timestamptz);
 CREATE TABLE usage_logs(user_id bigint,api_key_id bigint,created_at timestamptz,ip_address text);
 INSERT INTO users(id) VALUES(1),(2); INSERT INTO api_keys(id,user_id,name) VALUES(10,1,'first'),(11,1,'second'),(20,2,'other')`)
	for _, m := range []string{"268_api_key_risk_alerts.sql", "271_key_risk_alert_preferences.sql", "164_support_tickets.sql"} {
		b, err := migrations.FS.ReadFile(m)
		require.NoError(t, err)
		exec(string(b))
	}
	r := NewKeyRiskAlertRepository(db)
	tickets := &ticketRepository{db: db, sql: db}
	w := 5 * time.Minute
	end := time.Now().UTC().Truncate(w)
	exec(`UPDATE api_key_risk_scan_state SET enabled_at=$1`, end.Add(-2*w))
	insertHits := func(window time.Time) {
		exec(`INSERT INTO usage_logs(user_id,api_key_id,created_at,risk_source_key)
 SELECT k.user_id,k.id,$1,s::cidr FROM api_keys k CROSS JOIN (VALUES('192.0.2.1'),('192.0.2.2')) ip(s) CROSS JOIN generate_series(1,2)`, window)
	}
	scan := func(end time.Time) error { return r.Scan(ctx, end.Add(-2*w), end.Add(-w), end) }
	insertHits(end.Add(-2 * w))
	insertHits(end.Add(-w))
	require.NoError(t, scan(end))
	insertHits(end)
	pending, err := r.PendingNotifications(ctx, 10)
	require.NoError(t, err)
	require.Len(t, pending, 3)
	keys := map[int64]string{}
	for _, e := range pending {
		keys[e.APIKeyID] = fmt.Sprintf("%s:%d", service.KeyRiskEventType, e.ID)
	}
	deliver := func(uid, keyID int64) (bool, error) {
		_, created, err := tickets.AddKeyRiskSystemMessage(ctx, uid, keys[keyID], "risk test", []byte(`{}`))
		return created, err
	}
	assertDelivery := func(uid, keyID int64, want bool) {
		t.Helper()
		created, err := deliver(uid, keyID)
		require.NoError(t, err)
		require.Equal(t, want, created)
	}
	visible := func(uid int64, want ...int64) {
		t.Helper()
		items, err := r.List(ctx, uid)
		require.NoError(t, err)
		var ids []int64
		for _, e := range items {
			ids = append(ids, e.APIKeyID)
		}
		require.ElementsMatch(t, want, ids)
	}
	prefTx := func() *sql.Tx {
		t.Helper()
		tx, err := db.BeginTx(ctx, nil)
		require.NoError(t, err)
		t.Cleanup(func() { _ = tx.Rollback() })
		require.NoError(t, lockKeyRiskPreferences(ctx, tx))
		return tx
	}
	// Committed delivery survives cancellation and retry, without extra unread.
	assertDelivery(1, 11, true)
	assertDelivery(1, 11, false)
	assertDelivery(2, 10, false)
	tx := prefTx()
	require.ErrorIs(t, setKeyRiskPreference(ctx, tx, 2, 10, true), service.ErrAPIKeyNotFound)
	require.NoError(t, setKeyRiskPreference(ctx, tx, 1, 10, true))
	var blocker int
	require.NoError(t, tx.QueryRowContext(ctx, `SELECT pg_backend_pid()`).Scan(&blocker))
	type result struct {
		created bool
		err     error
	}
	delivery := make(chan result, 1)
	scanned := make(chan error, 1)
	go func() { created, err := deliver(1, 10); delivery <- result{created, err} }()
	go func() { scanned <- scan(end.Add(w)) }()
	require.Eventually(t, func() bool {
		var n int
		err := admin.QueryRowContext(ctx, `SELECT count(*) FROM pg_stat_activity WHERE wait_event_type='Lock' AND query LIKE '%FROM api_key_risk_scan_state%' AND pid<>$1 AND datname=current_database() AND cardinality(pg_blocking_pids(pid))>0 AND pid IN (WITH RECURSIVE waiting(pid) AS (SELECT $1::int UNION SELECT a.pid FROM waiting w JOIN pg_stat_activity a ON w.pid=ANY(pg_blocking_pids(a.pid))) SELECT pid FROM waiting)`, blocker).Scan(&n)
		return err == nil && n >= 2
	}, 5*time.Second, 20*time.Millisecond, "both delivery and scan must block on the held risk lock")
	require.NoError(t, tx.Commit())
	out := <-delivery
	require.NoError(t, out.err)
	require.False(t, out.created)
	require.NoError(t, <-scanned)
	visible(1, 11)
	visible(2, 20)
	tx = prefTx()
	require.NoError(t, setUserKeyRiskPreference(ctx, tx, 1, false))
	require.NoError(t, tx.Commit())
	visible(1)
	visible(2, 20)
	assertDelivery(1, 11, false)
	pending, err = r.PendingNotifications(ctx, 10)
	require.NoError(t, err)
	require.Len(t, pending, 1)
	require.EqualValues(t, 20, pending[0].APIKeyID)
	var unread, messages int
	require.NoError(t, db.QueryRowContext(ctx, `SELECT user_unread_count,(SELECT count(*) FROM support_ticket_messages) FROM support_tickets WHERE user_id=1`).Scan(&unread, &messages))
	require.Equal(t, 1, unread)
	require.Equal(t, 1, messages)
	// Set the user epoch, restore key later and verify idempotent saves preserve
	// both epochs. Move just the user epoch backwards to isolate the key cutoff.
	tx = prefTx()
	require.NoError(t, setUserKeyRiskPreference(ctx, tx, 1, true))
	require.NoError(t, setKeyRiskPreference(ctx, tx, 1, 10, false))
	require.NoError(t, tx.Commit())
	assertDelivery(1, 10, false)
	assertDelivery(1, 11, false)
	visible(1)
	epochs := func() (u, k time.Time) {
		require.NoError(t, db.QueryRowContext(ctx, `SELECT key_risk_alerts_enabled_at,risk_alerts_resumed_at FROM users u JOIN api_keys k ON k.user_id=u.id WHERE k.id=10`).Scan(&u, &k))
		return
	}
	u, k := epochs()
	tx = prefTx()
	require.NoError(t, setUserKeyRiskPreference(ctx, tx, 1, true))
	require.NoError(t, setKeyRiskPreference(ctx, tx, 1, 10, false))
	require.NoError(t, tx.Commit())
	u2, k2 := epochs()
	require.True(t, u.Equal(u2))
	require.True(t, k.Equal(k2))
	// First scan spans re-enable (start=end < epoch). Later start >= both
	// epochs; previous cancelled episodes must not be reopened or re-delivered.
	insertHits(end.Add(w))
	require.NoError(t, scan(end.Add(2*w)))
	visible(1)
	exec(`UPDATE users SET key_risk_alerts_enabled_at=$1 WHERE id=1`, end)
	exec(`UPDATE api_keys SET risk_alerts_resumed_at=$1 WHERE id=10`, end.Add(w+time.Second))
	insertHits(end.Add(2 * w))
	require.NoError(t, scan(end.Add(3*w)))
	visible(1, 11)
	insertHits(end.Add(3 * w))
	require.NoError(t, scan(end.Add(4*w)))
	visible(1, 10, 11)
	assertDelivery(1, 10, false)
	assertDelivery(1, 11, false)
}
