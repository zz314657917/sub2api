package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"github.com/DATA-DOG/go-sqlmock"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/enttest"
	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func desktopKeyTestRepo(t *testing.T) (*apiKeyRepository, *dbent.Client, int64) {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+t.Name()+"?mode=memory&cache=shared&_pragma=foreign_keys(1)")
	require.NoError(t, err)
	db.SetMaxOpenConns(1) // SQLite's transaction writer serialization; PostgreSQL uses owner FOR UPDATE.
	t.Cleanup(func() { _ = db.Close() })
	client := enttest.NewClient(t, enttest.WithOptions(dbent.Driver(entsql.OpenDB(dialect.SQLite, db))))
	t.Cleanup(func() { _ = client.Close() })
	migration, err := os.ReadFile("../../migrations/265_desktop_model_key_bindings.sql")
	require.NoError(t, err)
	_, err = db.Exec(string(migration))
	require.NoError(t, err)
	owner := mustCreateAPIKeyRepoUser(t, context.Background(), client, t.Name()+"@test.local")
	return &apiKeyRepository{client: client, dialect: dialect.SQLite}, client, owner.ID
}

func desktopKeyBuilder(userID int64, seq *atomic.Int64) func(context.Context) (*service.APIKey, *service.APIKey, error) {
	return func(context.Context) (*service.APIKey, *service.APIKey, error) {
		n := seq.Add(1)
		ordinary := &service.APIKey{UserID: userID, Key: fmt.Sprintf("sk-default-%d", n), Name: service.DefaultAPIKeyName, Status: service.StatusActive, AccountPoolStrategy: service.AccountPoolStrategySharedOnly}
		desktop := &service.APIKey{UserID: userID, Key: fmt.Sprintf("sk-desktop-%d", n), Name: "desktop", Status: service.StatusActive, AccountPoolStrategy: service.AccountPoolStrategySharedOnly,
			MultiGroupRoutes: []domain.APIKeyMultiGroupRoute{{GroupID: 77, Enabled: true, Weight: 1}}}
		return ordinary, desktop, nil
	}
}

func TestDesktopModelKeyPostgresLocksOwnerBeforeLookingUpBinding(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	client := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))
	r := newAPIKeyRepositoryWithSQL(client, db)
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT .* FROM "users" WHERE .* FOR UPDATE`).WithArgs(int64(9)).WillReturnRows(sqlmock.NewRows([]string{"id", "status"}).AddRow(9, service.StatusActive))
	mock.ExpectQuery(`SELECT api_key_id FROM desktop_model_key_bindings WHERE user_id = \$1 AND client_id = \$2`).WithArgs(int64(9), service.DesktopClient).WillReturnRows(sqlmock.NewRows([]string{"api_key_id"}))
	mock.ExpectRollback()
	_, err = r.EnsureDesktopModelKey(context.Background(), 9, service.DesktopClient, func(context.Context) (*service.APIKey, *service.APIKey, error) {
		return nil, nil, service.ErrDesktopModelKeyTemplate
	})
	require.ErrorIs(t, err, service.ErrDesktopModelKeyTemplate)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestDesktopModelKeyConcurrentClaimAndPreserve(t *testing.T) {
	r, client, owner := desktopKeyTestRepo(t)
	ctx := context.Background()
	var seq atomic.Int64
	build := desktopKeyBuilder(owner, &seq)
	var wg sync.WaitGroup
	ids := make(chan int64, 24)
	errs := make(chan error, 24)
	for range 24 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			key, err := r.EnsureDesktopModelKey(ctx, owner, service.DesktopClient, build)
			if err != nil {
				errs <- err
				return
			}
			ids <- key.ID
		}()
	}
	wg.Wait()
	close(ids)
	close(errs)
	for err := range errs {
		require.NoError(t, err)
	}
	var id int64
	for got := range ids {
		if id == 0 {
			id = got
		}
		require.Equal(t, id, got)
	}
	require.EqualValues(t, 1, seq.Load())
	keys, err := client.APIKey.Query().All(ctx)
	require.NoError(t, err)
	require.Len(t, keys, 2)
	ordinary, err := client.APIKey.Query().Order(dbent.Asc("id")).First(ctx)
	require.NoError(t, err)
	require.Equal(t, service.DefaultAPIKeyName, ordinary.Name)
	require.Less(t, ordinary.ID, id)
	_, err = client.APIKey.UpdateOneID(id).SetQuota(90).SetQuotaUsed(12).SetRateLimit5h(4).SetAccountPoolStrategy(service.AccountPoolStrategyPrivateOnly).SetMultiGroupRoutes([]domain.APIKeyMultiGroupRoute{{GroupID: 88, Enabled: true}}).Save(ctx)
	require.NoError(t, err)
	key, err := r.EnsureDesktopModelKey(ctx, owner, service.DesktopClient, func(context.Context) (*service.APIKey, *service.APIKey, error) {
		t.Error("must not reread template")
		return nil, nil, service.ErrDesktopModelKeyTemplate
	})
	require.NoError(t, err)
	require.Equal(t, id, key.ID)
	require.EqualValues(t, 90, key.Quota)
	require.EqualValues(t, 12, key.QuotaUsed)
	require.EqualValues(t, 4, key.RateLimit5h)
	require.Equal(t, service.AccountPoolStrategyPrivateOnly, key.AccountPoolStrategy)
	require.EqualValues(t, 88, key.MultiGroupRoutes[0].GroupID)
}

func TestDesktopModelKeyExistingDisabledOrdinaryStillCounts(t *testing.T) {
	r, client, owner := desktopKeyTestRepo(t)
	ctx := context.Background()
	old, err := client.APIKey.Create().SetUserID(owner).SetKey("old-disabled").SetName("existing").SetStatus(service.StatusAPIKeyDisabled).Save(ctx)
	require.NoError(t, err)
	var seq atomic.Int64
	key, err := r.EnsureDesktopModelKey(ctx, owner, service.DesktopClient, desktopKeyBuilder(owner, &seq))
	require.NoError(t, err)
	require.Greater(t, key.ID, old.ID)
	count, err := client.APIKey.Query().Count(ctx)
	require.NoError(t, err)
	require.Equal(t, 2, count)
}

func TestDesktopModelKeyTerminalBindingNeverRecreated(t *testing.T) {
	for _, state := range []string{"disabled", "expired-status", "exhausted-status", "expired-date", "exhausted-quota", "soft-delete", "hard-delete"} {
		t.Run(state, func(t *testing.T) {
			r, client, owner := desktopKeyTestRepo(t)
			ctx := context.Background()
			var seq atomic.Int64
			build := desktopKeyBuilder(owner, &seq)
			key, err := r.EnsureDesktopModelKey(ctx, owner, service.DesktopClient, build)
			require.NoError(t, err)
			update := client.APIKey.UpdateOneID(key.ID)
			switch state {
			case "disabled":
				update.SetStatus(service.StatusAPIKeyDisabled)
			case "expired-status":
				update.SetStatus(service.StatusAPIKeyExpired)
			case "exhausted-status":
				update.SetStatus(service.StatusAPIKeyQuotaExhausted)
			case "expired-date":
				update.SetExpiresAt(time.Now().Add(-time.Hour))
			case "exhausted-quota":
				update.SetQuota(2).SetQuotaUsed(2)
			case "soft-delete":
				update.SetDeletedAt(time.Now())
			}
			if state == "hard-delete" {
				err = client.APIKey.DeleteOneID(key.ID).Exec(ctx)
			} else {
				_, err = update.Save(ctx)
			}
			require.NoError(t, err)
			for range 2 {
				got, err := r.EnsureDesktopModelKey(ctx, owner, service.DesktopClient, build)
				require.ErrorIs(t, err, service.ErrDesktopModelKeyUnavailable)
				require.Nil(t, got)
			}
			require.EqualValues(t, 1, seq.Load())
		})
	}
}

func TestDesktopModelKeyCreationRollsBackAllFacts(t *testing.T) {
	for _, failure := range []string{"template", "second-key", "binding"} {
		t.Run(failure, func(t *testing.T) {
			r, client, owner := desktopKeyTestRepo(t)
			ctx := context.Background()
			var seq atomic.Int64
			builder := desktopKeyBuilder(owner, &seq)
			if failure == "binding" {
				_, err := client.ExecContext(ctx, `CREATE TRIGGER reject_desktop_binding BEFORE INSERT ON desktop_model_key_bindings BEGIN SELECT RAISE(ABORT, 'binding rejected'); END`)
				require.NoError(t, err)
			}
			_, err := r.EnsureDesktopModelKey(ctx, owner, service.DesktopClient, func(ctx context.Context) (*service.APIKey, *service.APIKey, error) {
				if failure == "template" {
					return nil, nil, service.ErrDesktopModelKeyTemplate
				}
				a, b, err := builder(ctx)
				if failure == "second-key" {
					b.Key = a.Key
				}
				return a, b, err
			})
			require.Error(t, err)
			count, err := client.APIKey.Query().Count(ctx)
			require.NoError(t, err)
			require.Zero(t, count)
			rows, err := client.QueryContext(ctx, `SELECT COUNT(*) FROM desktop_model_key_bindings`)
			require.NoError(t, err)
			defer rows.Close()
			require.True(t, rows.Next())
			var countBindings int
			require.NoError(t, rows.Scan(&countBindings))
			require.Zero(t, countBindings)
		})
	}
}

func TestDesktopModelKeyInvalidOwnerRejected(t *testing.T) {
	r, client, owner := desktopKeyTestRepo(t)
	ctx := context.Background()
	var seq atomic.Int64
	_, err := client.User.UpdateOneID(owner).SetStatus(service.StatusDisabled).Save(ctx)
	require.NoError(t, err)
	_, err = r.EnsureDesktopModelKey(ctx, owner, service.DesktopClient, desktopKeyBuilder(owner, &seq))
	require.True(t, errors.Is(err, service.ErrUserNotActive))
	require.Zero(t, seq.Load())
}
