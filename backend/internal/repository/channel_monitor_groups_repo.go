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
	rows, err := r.db.QueryContext(ctx, `SELECT cg.group_id, cm.id, cm.name, cm.traffic_channel_id
 FROM channel_groups cg JOIN channel_monitors cm ON cm.traffic_channel_id=cg.channel_id
 WHERE cg.group_id=ANY($1::bigint[]) AND cm.enabled=true ORDER BY cg.group_id,cm.id`, pq.Array(groupIDs))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var b service.GroupMonitorBinding
		if err := rows.Scan(&b.GroupID, &b.MonitorID, &b.Name, &b.TrafficChannelID); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// DISTINCT ON chooses latest timestamp and then greatest history ID, independently
// in each UTC grid bucket. Never carry a previous bucket's sample forward.
func (r *channelMonitorRepository) ListGroupMonitorEvents(ctx context.Context, ids []int64, start, asOf time.Time) ([]service.GroupMonitorEvent, error) {
	out := []service.GroupMonitorEvent{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := r.db.QueryContext(ctx, `SELECT DISTINCT ON (h.monitor_id, floor(extract(epoch FROM h.checked_at)/300)) h.monitor_id,h.checked_at,h.status
 FROM channel_monitor_histories h JOIN channel_monitors cm ON cm.id=h.monitor_id AND cm.primary_model=h.model
 WHERE h.monitor_id=ANY($1::bigint[]) AND cm.enabled=true AND h.checked_at >= $2 AND h.checked_at < $3
 ORDER BY h.monitor_id,floor(extract(epoch FROM h.checked_at)/300),h.checked_at DESC,h.id DESC`, pq.Array(ids), start, asOf)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var e service.GroupMonitorEvent
		if err := rows.Scan(&e.MonitorID, &e.CheckedAt, &e.Status); err != nil {
			return nil, err
		}
		out = append(out, e)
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
