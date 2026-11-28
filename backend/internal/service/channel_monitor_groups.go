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
}
type GroupMonitorEvent struct {
	MonitorID int64
	CheckedAt time.Time
	Status    string
}
type GroupMonitorBucket struct {
	StartAt time.Time `json:"start_at"`
	EndAt   time.Time `json:"end_at"`
	Status  string    `json:"status"`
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
	Timeline           []GroupMonitorBucket   `json:"timeline"`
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
	ListGroupMonitorEvents(context.Context, []int64, time.Time, time.Time) ([]GroupMonitorEvent, error)
	ComputeGroupTrafficMetrics(context.Context, []int64, time.Time) (map[int64]*ChannelTrafficMetrics, error)
}

func groupMonitorStart(asOf time.Time) time.Time {
	last := asOf.UTC().Truncate(5 * time.Minute)
	if last.Equal(asOf) {
		last = last.Add(-5 * time.Minute)
	}
	return last.Add(-19 * 5 * time.Minute)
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
// deliberately has no cross-user cache and uses a single exclusive time cutoff.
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
	bindings, err := repo.ListGroupMonitorBindings(ctx, ids)
	if err != nil {
		return nil, err
	}
	metrics, err := repo.ComputeGroupTrafficMetrics(ctx, ids, asOf)
	if err != nil {
		return nil, err
	}
	byGroup := make(map[int64][]GroupMonitorBinding)
	monitorIDs := []int64{}
	seen := map[int64]bool{}
	for _, b := range bindings {
		byGroup[b.GroupID] = append(byGroup[b.GroupID], b)
		if !seen[b.MonitorID] {
			seen[b.MonitorID] = true
			monitorIDs = append(monitorIDs, b.MonitorID)
		}
	}
	start := groupMonitorStart(asOf)
	events, err := repo.ListGroupMonitorEvents(ctx, monitorIDs, start, asOf)
	if err != nil {
		return nil, err
	}
	// Repository returns only the latest event per monitor/grid bucket.
	samples := make(map[int64]map[int]string)
	for _, e := range events {
		if e.CheckedAt.Before(start) || !e.CheckedAt.Before(asOf) {
			continue
		}
		bucket := int(e.CheckedAt.Sub(start) / (5 * time.Minute))
		if samples[e.MonitorID] == nil {
			samples[e.MonitorID] = map[int]string{}
		}
		samples[e.MonitorID][bucket] = e.Status
	}
	for _, g := range groups {
		v := GroupMonitorView{GroupID: g.ID, Name: g.Name, Platform: g.Platform, SubscriptionType: g.SubscriptionType, RateMultiplier: g.RateMultiplier, PeakRateEnabled: g.PeakRateEnabled, PeakStart: g.PeakStart, PeakEnd: g.PeakEnd, PeakRateMultiplier: g.PeakRateMultiplier, Status: "unmonitored", Timeline: []GroupMonitorBucket{}, Monitors: byGroup[g.ID], TrafficMetrics: metrics[g.ID]}
		if rate, ok := rates[g.ID]; ok {
			v.UserRateMultiplier = &rate
		}
		if v.Monitors == nil {
			v.Monitors = []GroupMonitorBinding{}
		}
		if v.TrafficMetrics == nil {
			v.TrafficMetrics = &ChannelTrafficMetrics{}
		}
		if len(v.Monitors) > 0 {
			for i := 0; i < 20; i++ {
				statuses := make([]string, 0, len(v.Monitors))
				for _, b := range v.Monitors {
					status := samples[b.MonitorID][i]
					if status == "" {
						status = "unknown"
					}
					statuses = append(statuses, status)
				}
				end := start.Add(time.Duration(i+1) * 5 * time.Minute)
				if i == 19 {
					end = asOf
				}
				v.Timeline = append(v.Timeline, GroupMonitorBucket{StartAt: start.Add(time.Duration(i) * 5 * time.Minute), EndAt: end, Status: aggregateGroupMonitorStatus(statuses)})
			}
			v.Status = v.Timeline[19].Status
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
