package repository

import (
	"context"
	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
	"strings"
	"testing"
	"time"
)

func TestGroupMonitorTrafficBatchAndEligibility(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	require.NoError(t, err)
	defer db.Close()
	r := &channelMonitorRepository{db: db}
	end := time.Now().UTC()
	day := 24 * time.Hour
	require.NotContains(t, groupTrafficSQL, "channel_id")
	require.Contains(t, groupTrafficSQL, "GROUP BY group_id")
	require.Contains(t, groupTrafficSQL, "stream AND first_token_ms >= 0")
	require.Contains(t, groupTrafficSQL, "created_at < $5")
	require.True(t, strings.Contains(groupTrafficSQL, "SUM(hits)") && !strings.Contains(groupTrafficSQL, "AVG(hits)"))
	mock.ExpectQuery(groupTrafficSQL).WithArgs("{10,20}", end.Add(-30*day), end.Add(-15*day), end.Add(-7*day), end).WillReturnRows(sqlmock.NewRows([]string{"group_id", "a", "b", "c", "d", "e", "f"}).AddRow(20, 0., 0., nil, nil, nil, nil))
	got, err := r.ComputeGroupTrafficMetrics(context.Background(), []int64{10, 20}, end)
	require.NoError(t, err)
	require.Nil(t, got[10].Days7.CacheReadPct)
	require.Equal(t, 0., *got[20].Days7.CacheReadPct)
	require.Equal(t, 0., *got[20].Days7.AvgFirstTokenMs)
	require.NoError(t, mock.ExpectationsWereMet())
}
func TestGroupMonitorBindingsOnlyExplicitEnabledRelation(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	r := &channelMonitorRepository{db: db}
	mock.ExpectQuery(`SELECT cg.group_id, cm.id, cm.name, cm.traffic_channel_id[\s\S]*cm.traffic_channel_id=cg.channel_id[\s\S]*cm.enabled=true`).WithArgs("{17}").WillReturnRows(sqlmock.NewRows([]string{"group_id", "id", "name", "traffic_channel_id"}).AddRow(17, 5, "same", 31).AddRow(17, 6, "same", 31))
	got, err := r.ListGroupMonitorBindings(context.Background(), []int64{17})
	require.NoError(t, err)
	require.Len(t, got, 2)
	require.NoError(t, mock.ExpectationsWereMet())
	start := time.Now().UTC().Truncate(5 * time.Minute)
	end := start.Add(3 * time.Minute)
	mock.ExpectQuery(`SELECT DISTINCT ON[\s\S]*cm.primary_model=h.model[\s\S]*h.checked_at >= \$2 AND h.checked_at < \$3[\s\S]*h.checked_at DESC,h.id DESC`).WithArgs("{5,6}", start, end).WillReturnRows(sqlmock.NewRows([]string{"monitor_id", "checked_at", "status"}).AddRow(5, start, "operational"))
	events, err := r.ListGroupMonitorEvents(context.Background(), []int64{5, 6}, start, end)
	require.NoError(t, err)
	require.Len(t, events, 1)
	require.NoError(t, mock.ExpectationsWereMet())
}
