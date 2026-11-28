package service

import (
	"context"
	"fmt"
	"time"
)

const GroupMonitorBucketSeconds = 300

type GroupMonitorBinding struct {
	GroupID          int64  `json:"-"`
	MonitorID        int64  `json:"monitor_id"`
	Name             string `json:"name"`
	TrafficChannelID int64  `json:"traffic_channel_id"`
	PrimaryModel     string `json:"-"`
}
type GroupMonitorEvent struct {
	GroupID, MonitorID int64
	Latest, InTimeline bool
	GroupMonitorPoint
}
type GroupMonitorPoint struct {
	CheckedAt time.Time `json:"checked_at"`
	Status    string    `json:"status"`
}
type GroupProbeWindow struct {
	AvgFirstTokenMs *float64 `json:"avg_first_token_ms"`
}
type GroupProbeMetrics struct {
	Days7  GroupProbeWindow `json:"7d"`
	Days15 GroupProbeWindow `json:"15d"`
	Days30 GroupProbeWindow `json:"30d"`
}
type GroupMonitorView struct {
	GroupID            int64                  `json:"group_id"`
	Name               string                 `json:"name"`
	Platform           string                 `json:"platform"`
	SubscriptionType   string                 `json:"subscription_type"`
	RateMultiplier     float64                `json:"rate_multiplier"`
	UserRateMultiplier *float64               `json:"user_rate_multiplier"`
	PeakRateEnabled    bool                   `json:"peak_rate_enabled"`
	PeakStart          string                 `json:"peak_start"`
	PeakEnd            string                 `json:"peak_end"`
	PeakRateMultiplier float64                `json:"peak_rate_multiplier"`
	Status             string                 `json:"status"`
	Timeline           []GroupMonitorPoint    `json:"timeline"`
	ProbeMetrics       GroupProbeMetrics      `json:"probe_metrics"`
	CacheReadPct24h    *float64               `json:"cache_read_pct_24h"`
	Monitors           []GroupMonitorBinding  `json:"monitors"`
	TrafficMetrics     *ChannelTrafficMetrics `json:"traffic_metrics"`
}
type GroupMonitorList struct {
	AsOf          time.Time          `json:"as_of"`
	BucketSeconds int                `json:"bucket_seconds"`
	Items         []GroupMonitorView `json:"items"`
}

// This optional repository capability leaves legacy channel consumers unchanged.
type GroupMonitorRepository interface {
	ListGroupMonitorBindings(context.Context, []int64) ([]GroupMonitorBinding, error)
	ListGroupMonitorEvents(context.Context, []GroupMonitorBinding, time.Time) ([]GroupMonitorEvent, error)
	ComputeGroupProbeMetrics(context.Context, []GroupMonitorBinding, time.Time) (map[int64]GroupProbeMetrics, error)
	ComputeGroupCache24h(context.Context, []int64, time.Time) (map[int64]*float64, error)
	ComputeGroupTrafficMetrics(context.Context, []int64, time.Time) (map[int64]*ChannelTrafficMetrics, error)
}

func aggregateGroupMonitorStatus(statuses []string) string {
	operational, failed, partial := 0, 0, false
	for _, status := range statuses {
		switch status {
		case "operational":
			operational++
		case "failed", "error":
			failed++
		case "degraded":
			partial = true
		}
	}
	if operational == len(statuses) && operational > 0 {
		return "operational"
	}
	if failed == len(statuses) && failed > 0 {
		return "failed"
	}
	if partial || failed > 0 {
		return "partial"
	}
	return "unknown"
}

// ListGroupUserView receives only the caller's current key-bindable groups. It
// shares only group statistics and uses a single exclusive time cutoff.
func (s *ChannelMonitorService) ListGroupUserView(ctx context.Context, groups []Group, rates map[int64]float64, asOf time.Time) (*GroupMonitorList, error) {
	asOf = asOf.UTC()
	out := &GroupMonitorList{AsOf: asOf, BucketSeconds: GroupMonitorBucketSeconds, Items: make([]GroupMonitorView, 0, len(groups))}
	if len(groups) == 0 {
		return out, nil
	}
	repo, ok := s.repo.(GroupMonitorRepository)
	if !ok {
		return nil, fmt.Errorf("group monitor repository unavailable")
	}
	ids := make([]int64, 0, len(groups))
	for _, g := range groups {
		ids = append(ids, g.ID)
	}
	revision := s.groupStatsCache.nextRevision()
	bindings, err := repo.ListGroupMonitorBindings(ctx, ids)
	if err != nil {
		return nil, err
	}
	byGroup := make(map[int64][]GroupMonitorBinding)
	for _, b := range bindings {
		byGroup[b.GroupID] = append(byGroup[b.GroupID], b)
	}
	cutoff, stats, err := s.groupStatsCache.get(ctx, repo, ids, byGroup, asOf, revision)
	if err != nil {
		return nil, err
	}
	out.AsOf = cutoff
	for _, g := range groups {
		v := GroupMonitorView{GroupID: g.ID, Name: g.Name, Platform: g.Platform, SubscriptionType: g.SubscriptionType, RateMultiplier: g.RateMultiplier, PeakRateEnabled: g.PeakRateEnabled, PeakStart: g.PeakStart, PeakEnd: g.PeakEnd, PeakRateMultiplier: g.PeakRateMultiplier, Status: stats[g.ID].status, Timeline: stats[g.ID].timeline, Monitors: byGroup[g.ID], TrafficMetrics: stats[g.ID].traffic, ProbeMetrics: stats[g.ID].probe, CacheReadPct24h: stats[g.ID].cache}
		if v.Timeline == nil {
			v.Timeline = []GroupMonitorPoint{}
		}
		if rate, ok := rates[g.ID]; ok {
			v.UserRateMultiplier = &rate
		}
		if v.Monitors == nil {
			v.Monitors = []GroupMonitorBinding{}
		}
		if v.TrafficMetrics == nil {
			v.TrafficMetrics = &ChannelTrafficMetrics{}
		}
		out.Items = append(out.Items, v)
	}
	return out, nil
}
func (s *ChannelMonitorService) IsGroupMonitorBound(ctx context.Context, groupID, monitorID int64) (bool, error) {
	repo, ok := s.repo.(GroupMonitorRepository)
	if !ok {
		return false, fmt.Errorf("group monitor repository unavailable")
	}
	bindings, err := repo.ListGroupMonitorBindings(ctx, []int64{groupID})
	if err != nil {
		return false, err
	}
	for _, b := range bindings {
		if b.MonitorID == monitorID {
			return true, nil
		}
	}
	return false, nil
}
