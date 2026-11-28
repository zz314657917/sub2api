package service

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"
)

// ChannelTrafficMetrics contains public aggregates only. A bound channel without
// samples still returns all windows; the two measures can be missing independently.
type ChannelTrafficMetrics struct {
	Days7  ChannelTrafficWindow `json:"7d"`
	Days15 ChannelTrafficWindow `json:"15d"`
	Days30 ChannelTrafficWindow `json:"30d"`
}

type ChannelTrafficWindow struct {
	AvgFirstTokenMs *float64 `json:"avg_first_token_ms"`
	CacheReadPct    *float64 `json:"cache_read_pct"`
}

// One immutable snapshot per process; the key is the set of explicitly bound
// channels, so an admin edit is visible without waiting for the TTL. No per-viewer state.
type channelTrafficCache struct {
	group  singleflight.Group
	mu     sync.Mutex
	key    string
	until  time.Time
	values map[int64]*ChannelTrafficMetrics
}

func (c *channelTrafficCache) lookup(key string) (map[int64]*ChannelTrafficMetrics, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.values, c.key == key && time.Now().Before(c.until)
}

func (s *ChannelMonitorService) batchTrafficMetrics(ctx context.Context, monitors []*ChannelMonitor) map[int64]*ChannelTrafficMetrics {
	ids := make([]int64, 0, len(monitors))
	for _, m := range monitors {
		if m.Enabled && m.TrafficChannelID != nil && *m.TrafficChannelID > 0 {
			ids = append(ids, *m.TrafficChannelID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	slices.Sort(ids)
	ids = slices.Compact(ids)
	key := fmt.Sprint(ids)
	c := &s.trafficCache
	if v, ok := c.lookup(key); ok {
		return v
	}
	result := c.group.DoChan(key, func() (any, error) {
		if v, ok := c.lookup(key); ok {
			return v, nil
		}
		// A viewer disconnecting must not cancel the shared refresh for other viewers.
		queryCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		v, err := s.repo.ComputeTrafficMetrics(queryCtx, ids, time.Now().UTC())
		ttl := time.Minute
		if err != nil {
			slog.Warn("channel_monitor: real traffic aggregation failed", "error", err)
			v = nil
			ttl = 10 * time.Second // avoid a poll storm if the database is unavailable
		}
		c.mu.Lock()
		c.key, c.values, c.until = key, v, time.Now().Add(ttl)
		c.mu.Unlock()
		return v, nil
	})
	select {
	case <-ctx.Done():
		return nil
	case r := <-result:
		return r.Val.(map[int64]*ChannelTrafficMetrics)
	}
}
