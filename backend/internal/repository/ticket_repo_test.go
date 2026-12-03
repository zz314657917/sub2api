package repository

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"github.com/DATA-DOG/go-sqlmock"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestTicketWithUserSelectSQL_UsesSingleUserJoin(t *testing.T) {
	query := ticketWithUserSelectSQL()

	require.Contains(t, query, "LEFT JOIN users ticket_user ON ticket_user.id = support_tickets.user_id")
	require.Contains(t, query, "COALESCE(ticket_user.id, 0)")
	require.Contains(t, query, "COALESCE(ticket_user.username, '')")
	require.Contains(t, query, "COALESCE(ticket_user.email, '')")
	require.Equal(t, 1, strings.Count(query, "JOIN users"))
}

func TestTicketRepository_GetDefaultSystemTicketUsesExactReadOnlyQuery(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	repo := NewTicketRepository(db)

	mock.ExpectQuery(`SELECT .* FROM support_tickets .* WHERE support_tickets\.user_id = \$1 AND support_tickets\.ticket_type = 'system' AND support_tickets\.system_key = \$2$`).
		WithArgs(int64(42), service.SystemTicketKeyDefault).
		WillReturnRows(sqlmock.NewRows([]string{"id"}))
	ticket, err := repo.GetDefaultSystemTicket(context.Background(), 42)
	require.NoError(t, err)
	require.Nil(t, ticket)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestTicketRepository_CreateTicketWithMessageTransactions(t *testing.T) {
	for _, tc := range []struct {
		name        string
		outerTx     bool
		failMessage bool
	}{
		{name: "repository commits"},
		{name: "repository rolls back on message error", failMessage: true},
		{name: "caller can roll back both inserts", outerTx: true},
		{name: "caller owns rollback on message error", outerTx: true, failMessage: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer db.Close()
			repo := NewTicketRepository(db)
			var outer *dbent.Tx
			if tc.outerTx {
				// A separate pool makes either INSERT escaping to the repository DB fail.
				txDB, txMock, err := sqlmock.New()
				require.NoError(t, err)
				client := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, txDB)))
				defer client.Close()
				mock = txMock
				mock.ExpectBegin()
				outer, err = client.Tx(ctx)
				require.NoError(t, err)
				ctx = dbent.NewTxContext(ctx, outer)
			} else {
				mock.ExpectBegin()
			}

			now := time.Now()
			mock.ExpectQuery(`INSERT INTO support_tickets `).
				WithArgs(42, "title", service.TicketStatusPendingAdmin, service.TicketTypeSupport, "message", 0, 1).
				WillReturnRows(sqlmock.NewRows([]string{"id", "user_id", "title", "status", "ticket_type", "system_key", "last_message_preview", "last_message_at", "user_unread_count", "admin_unread_count", "created_at", "updated_at", "closed_at"}).
					AddRow(17, 42, "title", service.TicketStatusPendingAdmin, service.TicketTypeSupport, "", "message", now, 0, 1, now, now, nil))
			message := mock.ExpectQuery(`INSERT INTO support_ticket_messages `).WithArgs(17, service.TicketSenderUser, 42, "message")
			messageErr := errors.New("message insert failed")
			if tc.failMessage {
				message.WillReturnError(messageErr)
			} else {
				message.WillReturnRows(sqlmock.NewRows([]string{"id", "ticket_id", "sender_type", "sender_user_id", "content", "event_type", "event_key", "metadata", "created_at"}).
					AddRow(18, 17, service.TicketSenderUser, 42, "message", "", "", []byte("{}"), now))
			}
			if outer == nil {
				if tc.failMessage {
					mock.ExpectRollback()
				} else {
					mock.ExpectCommit()
				}
			}

			ticket, err := repo.CreateTicketWithMessage(ctx, 42, "title", "message")
			if tc.failMessage {
				require.ErrorIs(t, err, messageErr)
				require.Nil(t, ticket)
			} else {
				require.NoError(t, err)
				require.Equal(t, int64(17), ticket.ID)
			}
			if outer != nil {
				mock.ExpectRollback()
				require.NoError(t, outer.Rollback())
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestBuildTicketWhere_SystemAuditFilters(t *testing.T) {
	from := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 6, 2, 0, 0, 0, 0, time.UTC)

	where, args := buildTicketWhere(service.TicketListFilter{
		UserID:     12,
		TicketType: service.TicketTypeSystem,
		EventType:  service.SystemTicketEventGroupChanged,
		EventKey:   "group_changed:12",
		DateFrom:   from,
		DateTo:     to,
	})

	require.Contains(t, where, "user_id = $1")
	require.Contains(t, where, "ticket_type = $2")
	require.Contains(t, where, "stm_event_type.event_type = $3")
	require.Contains(t, where, "stm_event_key.event_key ILIKE $4")
	require.Contains(t, where, "last_message_at >= $5")
	require.Contains(t, where, "last_message_at < $6")
	require.Equal(t, []any{
		int64(12),
		service.TicketTypeSystem,
		service.SystemTicketEventGroupChanged,
		"%group_changed:12%",
		from,
		to.AddDate(0, 0, 1),
	}, args)
}
