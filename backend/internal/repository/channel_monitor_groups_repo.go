package repository

import (
	"context"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

func (r *channelMonitorRepository) ListGroupMonitorBindings(ctx context.Context, groupIDs []int64) ([]service.GroupMonitorBinding, error) {
	out := []service.GroupMonitorBinding{}
	if len(groupIDs) == 0 {
		return out, nil
	}
	rows, err := r.db.QueryContext(ctx, `SELECT cg.group_id, cm.id, cm.name, cm.traffic_channel_id, cm.primary_model
 FROM channel_groups cg JOIN channel_monitors cm ON cm.traffic_channel_id=cg.channel_id
 WHERE cg.group_id=ANY($1::bigint[]) AND cm.enabled=true ORDER BY cg.group_id,cm.id`, pq.Array(groupIDs))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var b service.GroupMonitorBinding
		if err := rows.Scan(&b.GroupID, &b.MonitorID, &b.Name, &b.TrafficChannelID, &b.PrimaryModel); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func groupMonitorTargetArgs(bindings []service.GroupMonitorBinding) (any, any, any) {
	groups, monitors, models := make([]int64, 0, len(bindings)), make([]int64, 0, len(bindings)), make([]string, 0, len(bindings))
	for _, b := range bindings {
		groups = append(groups, b.GroupID)
		monitors = append(monitors, b.MonitorID)
		models = append(models, b.PrimaryModel)
	}
	return pq.Array(groups), pq.Array(monitors), pq.Array(models)
}

// At most 20 indexed history rows per monitor are needed to find both its
// latest state and the latest 20 actual events across the entire group.
func (r *channelMonitorRepository) ListGroupMonitorEvents(ctx context.Context, bindings []service.GroupMonitorBinding, asOf time.Time) ([]service.GroupMonitorEvent, error) {
	out := []service.GroupMonitorEvent{}
	if len(bindings) == 0 {
		return out, nil
	}
	groups, monitors, models := groupMonitorTargetArgs(bindings)
	rows, err := r.db.QueryContext(ctx, `WITH ranked AS (
 SELECT t.group_id, t.monitor_id, h.checked_at, h.id, h.status,
        row_number() OVER (PARTITION BY t.group_id ORDER BY h.checked_at DESC,h.id DESC) AS group_rank,
        row_number() OVER (PARTITION BY t.group_id,t.monitor_id ORDER BY h.checked_at DESC,h.id DESC) AS monitor_rank
 FROM unnest($1::bigint[],$2::bigint[],$3::text[]) t(group_id,monitor_id,primary_model)
 CROSS JOIN LATERAL (
   SELECT h.checked_at,h.id,h.status FROM channel_monitor_histories h
   WHERE h.monitor_id=t.monitor_id AND h.model=t.primary_model AND h.checked_at < $4
   ORDER BY h.checked_at DESC,h.id DESC LIMIT 20
 ) h
 ) SELECT group_id,monitor_id,checked_at,status,monitor_rank=1,group_rank<=20
 FROM ranked WHERE monitor_rank=1 OR group_rank<=20 ORDER BY group_id,checked_at,id`, groups, monitors, models, asOf)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var e service.GroupMonitorEvent
		if err := rows.Scan(&e.GroupID, &e.MonitorID, &e.CheckedAt, &e.Status, &e.Latest, &e.InTimeline); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (r *channelMonitorRepository) ComputeGroupProbeMetrics(ctx context.Context, bindings []service.GroupMonitorBinding, asOf time.Time) (map[int64]service.GroupProbeMetrics, error) {
	out := make(map[int64]service.GroupProbeMetrics)
	if len(bindings) == 0 {
		return out, nil
	}
	groups, monitors, models := groupMonitorTargetArgs(bindings)
	rows, err := r.db.QueryContext(ctx, `SELECT t.group_id,
 AVG(h.probe_first_token_ms) FILTER (WHERE h.checked_at >= $6),
 AVG(h.probe_first_token_ms) FILTER (WHERE h.checked_at >= $5), AVG(h.probe_first_token_ms)
 FROM unnest($1::bigint[],$2::bigint[],$3::text[]) t(group_id,monitor_id,primary_model)
 JOIN channel_monitor_histories h ON h.monitor_id=t.monitor_id AND h.model=t.primary_model
 WHERE h.checked_at >= $4 AND h.checked_at < $7
 AND h.probe_first_token_ms >= 0 AND h.status IN ('operational','degraded') GROUP BY t.group_id`, groups, monitors, models, asOf.Add(-30*24*time.Hour), asOf.Add(-15*24*time.Hour), asOf.Add(-7*24*time.Hour), asOf)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var m service.GroupProbeMetrics
		if err := rows.Scan(&id, &m.Days7.AvgFirstTokenMs, &m.Days15.AvgFirstTokenMs, &m.Days30.AvgFirstTokenMs); err != nil {
			return nil, err
		}
		out[id] = m
	}
	return out, rows.Err()
}

func (r *channelMonitorRepository) ComputeGroupCache24h(ctx context.Context, ids []int64, asOf time.Time) (map[int64]*float64, error) {
	out := make(map[int64]*float64)
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := r.db.QueryContext(ctx, `SELECT group_id,100.0*SUM(observed_cache_read_tokens)/NULLIF(SUM(observed_cache_input_tokens),0)
 FROM usage_logs WHERE group_id=ANY($1::bigint[]) AND created_at >= $2 AND created_at < $3
 AND observed_cache_input_tokens > 0 AND observed_cache_read_tokens BETWEEN 0 AND observed_cache_input_tokens GROUP BY group_id`, pq.Array(ids), asOf.Add(-24*time.Hour), asOf)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var pct *float64
		if err := rows.Scan(&id, &pct); err != nil {
			return nil, err
		}
		out[id] = pct
	}
	return out, rows.Err()
}

// Use the identical telemetry eligibility and request-weighted SQL as channels,
// but group on usage_logs.group_id, including groups without any monitor binding.
var groupTrafficSQL = strings.ReplaceAll(channelTrafficSQL, "channel_id", "group_id")

func (r *channelMonitorRepository) ComputeGroupTrafficMetrics(ctx context.Context, ids []int64, asOf time.Time) (map[int64]*service.ChannelTrafficMetrics, error) {
	out := make(map[int64]*service.ChannelTrafficMetrics, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	for _, id := range ids {
		out[id] = &service.ChannelTrafficMetrics{}
	}
	rows, err := r.db.QueryContext(ctx, groupTrafficSQL, pq.Array(ids), asOf.Add(-30*24*time.Hour), asOf.Add(-15*24*time.Hour), asOf.Add(-7*24*time.Hour), asOf)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var m service.ChannelTrafficMetrics
		if err := rows.Scan(&id, &m.Days7.AvgFirstTokenMs, &m.Days7.CacheReadPct, &m.Days15.AvgFirstTokenMs, &m.Days15.CacheReadPct, &m.Days30.AvgFirstTokenMs, &m.Days30.CacheReadPct); err != nil {
			return nil, err
		}
		out[id] = &m
	}
	return out, rows.Err()
}
