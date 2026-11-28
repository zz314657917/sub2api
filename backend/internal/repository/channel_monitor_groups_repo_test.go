package repository

import (
	"context"
	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/service"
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
func TestGroupMonitorProbeAndCacheWindows(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	r := &channelMonitorRepository{db: db}
	asOf := time.Date(2026, 11, 28, 14, 30, 0, 0, time.UTC)
	const day = 24 * time.Hour
	mock.ExpectQuery(`AVG\(h.probe_first_token_ms\) FILTER \(WHERE h.checked_at >= \$6\)[\s\S]*unnest[\s\S]*h.model=t.primary_model[\s\S]*h.checked_at >= \$4 AND h.checked_at < \$7[\s\S]*h.status IN \('operational','degraded'\)`).
		WithArgs("{1}", "{3}", `{"model"}`, asOf.Add(-30*day), asOf.Add(-15*day), asOf.Add(-7*day), asOf).
		WillReturnRows(sqlmock.NewRows([]string{"group_id", "7d", "15d", "30d"}).AddRow(1, 0., 12.5, 20.))
	probe, err := r.ComputeGroupProbeMetrics(context.Background(), []service.GroupMonitorBinding{{GroupID: 1, MonitorID: 3, PrimaryModel: "model"}}, asOf)
	require.NoError(t, err)
	require.Equal(t, 0., *probe[1].Days7.AvgFirstTokenMs)
	require.Equal(t, 12.5, *probe[1].Days15.AvgFirstTokenMs)
	require.Nil(t, probe[2].Days30.AvgFirstTokenMs)
	mock.ExpectQuery(`SUM\(observed_cache_read_tokens\)[\s\S]*FROM usage_logs WHERE group_id=ANY[\s\S]*created_at >= \$2 AND created_at < \$3[\s\S]*observed_cache_read_tokens BETWEEN 0 AND observed_cache_input_tokens`).
		WithArgs("{1,2}", asOf.Add(-day), asOf).
		WillReturnRows(sqlmock.NewRows([]string{"group_id", "cache"}).AddRow(2, 0.))
	cache, err := r.ComputeGroupCache24h(context.Background(), []int64{1, 2}, asOf)
	require.NoError(t, err)
	require.Nil(t, cache[1])
	require.Equal(t, 0., *cache[2])
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestGroupMonitorBindingsOnlyExplicitEnabledRelation(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	r := &channelMonitorRepository{db: db}
	mock.ExpectQuery(`SELECT cg.group_id, cm.id, cm.name, cm.traffic_channel_id[\s\S]*cm.traffic_channel_id=cg.channel_id[\s\S]*cm.enabled=true`).WithArgs("{17}").WillReturnRows(sqlmock.NewRows([]string{"group_id", "id", "name", "traffic_channel_id", "primary_model"}).AddRow(17, 5, "same", 31, "a").AddRow(17, 6, "same", 31, "b"))
	got, err := r.ListGroupMonitorBindings(context.Background(), []int64{17})
	require.NoError(t, err)
	require.Len(t, got, 2)
	require.NoError(t, mock.ExpectationsWereMet())
	start := time.Now().UTC().Truncate(5 * time.Minute)
	end := start.Add(3 * time.Minute)
	mock.ExpectQuery(`WITH ranked AS[\s\S]*h.model=t.primary_model AND h.checked_at < \$4[\s\S]*h.checked_at DESC,h.id DESC LIMIT 20[\s\S]*monitor_rank=1 OR group_rank<=20`).WithArgs("{17,17}", "{5,6}", `{"a","b"}`, end).WillReturnRows(sqlmock.NewRows([]string{"group_id", "monitor_id", "checked_at", "status", "latest", "timeline"}).AddRow(17, 5, start, "operational", true, true))
	events, err := r.ListGroupMonitorEvents(context.Background(), got, end)
	require.NoError(t, err)
	require.Len(t, events, 1)
	require.NoError(t, mock.ExpectationsWereMet())
}
