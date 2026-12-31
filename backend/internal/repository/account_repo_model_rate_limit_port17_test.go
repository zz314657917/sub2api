package repository

import (
	"context"
	"database/sql/driver"
	"regexp"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"github.com/DATA-DOG/go-sqlmock"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestPort17ModelRateLimitCompareAndSwap(t *testing.T) {
	reset := time.Date(2030, 1, 2, 3, 4, 5, 600_000_000, time.UTC)
	const model = "wire-model"
	const id = int64(17)
	for _, tc := range []struct {
		name       string
		previous   driver.Value
		concurrent driver.Value
		wantWrite  bool
	}{
		{name: "missing extends", wantWrite: true},
		{name: "empty extends", previous: "", wantWrite: true},
		{name: "malformed extends", previous: "unknown", wantWrite: true},
		{name: "later by offset is protected", previous: "2030-01-01T23:04:06-04:00"},
		{name: "later than stored precision is protected", previous: "2030-01-02T08:34:05.123456789+05:30"},
		{name: "equal instant is protected", previous: "2030-01-02T08:34:05+05:30"},
		{name: "earlier by offset extends", previous: "2030-01-02T08:34:04.9+05:30", wantWrite: true},
		{name: "concurrent longer reset wins", previous: "2030-01-02T03:04:04Z", concurrent: "2030-01-02T03:06:00Z", wantWrite: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			client := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))
			t.Cleanup(func() { _ = client.Close() })
			repo := newAccountRepositoryWithSQL(client, db, nil)
			expectRead := func(existing driver.Value) {
				mock.ExpectQuery(regexp.QuoteMeta("SELECT extra #>> ARRAY['model_rate_limits', $1, 'rate_limit_reset_at'] FROM accounts WHERE id = $2 AND deleted_at IS NULL")).
					WithArgs(model, id).WillReturnRows(sqlmock.NewRows([]string{"reset_at"}).AddRow(existing))
			}
			expectRead(tc.previous)
			if tc.wantWrite {
				var updates int64 = 1
				if tc.concurrent != nil {
					updates = 0
				}
				mock.ExpectExec(regexp.QuoteMeta("AND (extra #>> ARRAY['model_rate_limits', $1, 'rate_limit_reset_at']) IS NOT DISTINCT FROM $4::text")).
					WithArgs(model, sqlmock.AnyArg(), id, tc.previous).WillReturnResult(sqlmock.NewResult(0, updates))
				if tc.concurrent != nil {
					expectRead(tc.concurrent)
				} else {
					mock.ExpectExec(regexp.QuoteMeta("INSERT INTO scheduler_outbox")).
						WithArgs(service.SchedulerOutboxEventAccountChanged, id, nil, nil, sqlmock.AnyArg()).WillReturnResult(sqlmock.NewResult(1, 1))
				}
			}
			require.NoError(t, repo.SetModelRateLimitIfLater(context.Background(), id, model, reset))
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
