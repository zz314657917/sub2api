package repository

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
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
