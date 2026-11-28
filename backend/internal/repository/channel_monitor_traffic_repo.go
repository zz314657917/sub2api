package repository

import (
	"context"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

// One indexed range per bound business channel in a single query. Each row is
// read once. Use a paired numerator/denominator: unknown cache telemetry never
// contributes input tokens, while an explicit zero hit does. No user/account join.
const channelTrafficSQL = `
WITH samples AS (
    SELECT channel_id, created_at,
           CASE WHEN stream AND first_token_ms >= 0 THEN first_token_ms END AS ttft,
           CASE WHEN observed_cache_read_tokens BETWEEN 0 AND observed_cache_input_tokens AND observed_cache_input_tokens > 0 THEN observed_cache_read_tokens END AS hits,
           CASE WHEN observed_cache_read_tokens BETWEEN 0 AND observed_cache_input_tokens AND observed_cache_input_tokens > 0 THEN observed_cache_input_tokens END AS inputs
    FROM usage_logs
    WHERE channel_id = ANY($1::bigint[]) AND created_at >= $2 AND created_at < $5
)
SELECT channel_id,
       AVG(ttft) FILTER (WHERE created_at >= $4),
       100.0 * SUM(hits) FILTER (WHERE created_at >= $4) / NULLIF(SUM(inputs) FILTER (WHERE created_at >= $4), 0),
       AVG(ttft) FILTER (WHERE created_at >= $3),
       100.0 * SUM(hits) FILTER (WHERE created_at >= $3) / NULLIF(SUM(inputs) FILTER (WHERE created_at >= $3), 0),
       AVG(ttft), 100.0 * SUM(hits) / NULLIF(SUM(inputs), 0)
FROM samples GROUP BY channel_id`

func (r *channelMonitorRepository) ComputeTrafficMetrics(ctx context.Context, channelIDs []int64, asOf time.Time) (map[int64]*service.ChannelTrafficMetrics, error) {
	out := make(map[int64]*service.ChannelTrafficMetrics, len(channelIDs))
	if len(channelIDs) == 0 {
		return out, nil
	}
	for _, id := range channelIDs {
		out[id] = &service.ChannelTrafficMetrics{}
	}
	rows, err := r.db.QueryContext(ctx, channelTrafficSQL, pq.Array(channelIDs), asOf.Add(-30*24*time.Hour), asOf.Add(-15*24*time.Hour), asOf.Add(-7*24*time.Hour), asOf)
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
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}
