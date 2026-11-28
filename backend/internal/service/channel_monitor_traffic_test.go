package service

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type trafficRepoSpy struct {
	ChannelMonitorRepository
	calls    atomic.Int32
	channels []int64
}

func (r *trafficRepoSpy) ComputeTrafficMetrics(_ context.Context, ids []int64, _ time.Time) (map[int64]*ChannelTrafficMetrics, error) {
	r.calls.Add(1)
	r.channels = ids
	return map[int64]*ChannelTrafficMetrics{42: {}}, nil
}

func TestChannelTrafficConcurrentViewersShareExplicitChannelBatch(t *testing.T) {
	r := &trafficRepoSpy{}
	s := NewChannelMonitorService(r, nil)
	c, d, disabled := int64(42), int64(51), int64(17)
	monitors := []*ChannelMonitor{
		{ID: 42, Enabled: true, AccountID: &c, GroupName: "42"}, // no binding despite three collisions
		{ID: 1, Enabled: true, TrafficChannelID: &d}, {ID: 2, Enabled: true, TrafficChannelID: &c},
		{ID: 3, Enabled: true, TrafficChannelID: &d}, {ID: 4, Enabled: false, TrafficChannelID: &disabled},
	}
	require.Nil(t, s.batchTrafficMetrics(context.Background(), monitors[:1]))
	var wg sync.WaitGroup
	for i := 0; i < 64; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if got := s.batchTrafficMetrics(context.Background(), monitors); got[42] == nil {
				t.Error("expected bound channel metrics")
			}
		}()
	}
	wg.Wait()
	require.Equal(t, int32(1), r.calls.Load())
	require.Equal(t, []int64{42, 51}, r.channels)
	// New channel set must take effect immediately; never reuse the old binding.
	s.batchTrafficMetrics(context.Background(), monitors[1:2])
	require.Equal(t, int32(2), r.calls.Load())
	require.Equal(t, []int64{51}, r.channels)
	// Expired snapshot refreshes independently of the set of viewers.
	s.trafficCache.until = time.Now().Add(-time.Second)
	s.batchTrafficMetrics(context.Background(), monitors[1:2])
	require.Equal(t, int32(3), r.calls.Load())
}
