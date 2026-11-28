package service

import (
	"context"
	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

type groupMonitorRepoStub struct {
	ChannelMonitorRepository
	bindings  []GroupMonitorBinding
	events    []GroupMonitorEvent
	metricIDs []int64
	cutoff    time.Time
}

func (r *groupMonitorRepoStub) ListGroupMonitorBindings(context.Context, []int64) ([]GroupMonitorBinding, error) {
	return r.bindings, nil
}
func (r *groupMonitorRepoStub) ComputeGroupProbeMetrics(context.Context, []GroupMonitorBinding, time.Time) (map[int64]GroupProbeMetrics, error) {
	zero := 0.0
	return map[int64]GroupProbeMetrics{1: {Days7: GroupProbeWindow{AvgFirstTokenMs: &zero}}}, nil
}
func (r *groupMonitorRepoStub) ComputeGroupCache24h(context.Context, []int64, time.Time) (map[int64]*float64, error) {
	zero := 0.0
	return map[int64]*float64{2: &zero}, nil
}
func (r *groupMonitorRepoStub) ListGroupMonitorEvents(_ context.Context, _ []GroupMonitorBinding, end time.Time) ([]GroupMonitorEvent, error) {
	r.cutoff = end
	return r.events, nil
}
func (r *groupMonitorRepoStub) ComputeGroupTrafficMetrics(_ context.Context, ids []int64, end time.Time) (map[int64]*ChannelTrafficMetrics, error) {
	r.metricIDs = ids
	r.cutoff = end
	zero := 0.0
	return map[int64]*ChannelTrafficMetrics{2: {Days7: ChannelTrafficWindow{CacheReadPct: &zero}}}, nil
}
func TestGroupMonitorAggregationAndWindows(t *testing.T) {
	asOf := time.Date(2026, 11, 25, 12, 3, 0, 0, time.UTC)
	r := &groupMonitorRepoStub{bindings: []GroupMonitorBinding{{GroupID: 1, MonitorID: 10}, {GroupID: 1, MonitorID: 11}}, events: []GroupMonitorEvent{
		{GroupID: 1, MonitorID: 11, Latest: true, GroupMonitorPoint: GroupMonitorPoint{CheckedAt: asOf.Add(-time.Hour), Status: "failed"}},
		{GroupID: 1, MonitorID: 10, InTimeline: true, GroupMonitorPoint: GroupMonitorPoint{CheckedAt: asOf.Add(-time.Minute), Status: "degraded"}},
		{GroupID: 1, MonitorID: 10, Latest: true, InTimeline: true, GroupMonitorPoint: GroupMonitorPoint{CheckedAt: asOf.Add(-time.Minute), Status: "operational"}},
		{GroupID: 1, MonitorID: 10, Latest: true, InTimeline: true, GroupMonitorPoint: GroupMonitorPoint{CheckedAt: asOf, Status: "failed"}},
	}}
	s := NewChannelMonitorService(r, nil)
	out, err := s.ListGroupUserView(context.Background(), []Group{{ID: 1, Name: "same"}, {ID: 2, Name: "same"}}, map[int64]float64{1: 0}, asOf)
	require.NoError(t, err)
	require.Equal(t, []int64{1, 2}, r.metricIDs)
	require.Equal(t, asOf, r.cutoff)
	require.Len(t, out.Items, 2)
	a, b := out.Items[0], out.Items[1]
	require.Equal(t, "partial", a.Status)
	require.Len(t, a.Timeline, 2)
	require.Equal(t, a.Timeline[0].CheckedAt, a.Timeline[1].CheckedAt)
	require.Equal(t, "degraded", a.Timeline[0].Status)
	require.Equal(t, "operational", a.Timeline[1].Status)
	require.Equal(t, 0.0, *a.ProbeMetrics.Days7.AvgFirstTokenMs)
	require.Nil(t, b.ProbeMetrics.Days7.AvgFirstTokenMs)
	require.Nil(t, a.CacheReadPct24h)
	require.Equal(t, 0.0, *b.CacheReadPct24h)
	require.Equal(t, 0.0, *a.UserRateMultiplier)
	require.Nil(t, b.UserRateMultiplier)
	require.Equal(t, "unmonitored", b.Status)
	require.Empty(t, b.Timeline)
	require.NotNil(t, b.Monitors)
	require.Nil(t, a.TrafficMetrics.Days7.CacheReadPct)
	require.Equal(t, 0.0, *b.TrafficMetrics.Days7.CacheReadPct)
	// A request by another user must not reuse the prior user's personal zero rate.
	second, err := s.ListGroupUserView(context.Background(), []Group{{ID: 1}}, nil, asOf)
	require.NoError(t, err)
	require.Nil(t, second.Items[0].UserRateMultiplier)
}
func TestGroupMonitorStatusTruthTable(t *testing.T) {
	for _, tc := range []struct {
		in   []string
		want string
	}{{[]string{"operational", "operational"}, "operational"}, {[]string{"failed", "error"}, "failed"}, {[]string{"failed", "unknown"}, "partial"}, {[]string{"degraded", "unknown"}, "partial"}, {[]string{"operational", "unknown"}, "unknown"}, {[]string{"unknown"}, "unknown"}} {
		require.Equal(t, tc.want, aggregateGroupMonitorStatus(tc.in))
	}
}
func TestGroupMonitorCreateRejectsInactiveOrRevokedBeforePersist(t *testing.T) {
	for _, tc := range []struct {
		name  string
		group Group
	}{{"inactive", Group{ID: 37, Status: "disabled"}}, {"revoked", Group{ID: 37, Status: StatusActive, IsExclusive: true}}} {
		t.Run(tc.name, func(t *testing.T) {
			for _, route := range []bool{false, true} {
				svc := &APIKeyService{apiKeyRepo: &roomPolicyAPIKeyRepoStub{}, userRepo: &s91APIKeyUserRepo{user: &User{ID: 42, Status: StatusActive}}, groupRepo: &roomPolicyGroupRepoStub{group: &tc.group}}
				id := tc.group.ID
				req := CreateAPIKeyRequest{AccountPoolStrategy: AccountPoolStrategySharedOnly}
				if route {
					req.MultiGroupRoutes = []domain.APIKeyMultiGroupRoute{{GroupID: id}}
				} else {
					req.GroupID = &id
				}
				_, err := svc.Create(context.Background(), 42, req)
				require.ErrorIs(t, err, ErrGroupNotAllowed)
			}
		})
	}
	// Preserve explicit administrator skip and old-key route bindings.
	svc := &APIKeyService{groupRepo: &roomPolicyGroupRepoStub{group: &Group{ID: 37, Status: "disabled"}}}
	routes := []domain.APIKeyMultiGroupRoute{{GroupID: 37}}
	require.NoError(t, svc.validateAPIKeyRouteGroups(context.Background(), nil, routes, true, nil))
	require.NoError(t, svc.validateAPIKeyRouteGroups(context.Background(), nil, routes, false, map[int64]struct{}{37: {}}))
}
