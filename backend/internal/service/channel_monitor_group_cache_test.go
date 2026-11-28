package service

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type groupCacheTestRepo struct {
	groupMonitorRepoStub
	traffic func(context.Context, []int64, time.Time) (map[int64]*ChannelTrafficMetrics, error)
}

func (r *groupCacheTestRepo) ComputeGroupTrafficMetrics(ctx context.Context, ids []int64, cutoff time.Time) (map[int64]*ChannelTrafficMetrics, error) {
	return r.traffic(ctx, ids, cutoff)
}
func (*groupCacheTestRepo) ListGroupMonitorEvents(context.Context, []GroupMonitorBinding, time.Time) ([]GroupMonitorEvent, error) {
	return nil, nil
}

func TestGroupMonitorCacheOldRefreshCannotReplaceNewBindings(t *testing.T) {
	for _, nextAge := range []time.Duration{time.Second, 10 * time.Minute} {
		t.Run(nextAge.String(), func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			var c groupMonitorStatsCache
			var calls atomic.Int32
			started, release := make(chan struct{}), make(chan struct{})
			defer closeIfOpen(release)
			repo := &groupCacheTestRepo{traffic: func(ctx context.Context, _ []int64, _ time.Time) (map[int64]*ChannelTrafficMetrics, error) {
				n := float64(calls.Add(1))
				if n == 1 {
					close(started)
					select {
					case <-release:
					case <-ctx.Done():
						return nil, ctx.Err()
					}
				}
				return map[int64]*ChannelTrafficMetrics{1: {Days7: ChannelTrafficWindow{AvgFirstTokenMs: &n}}}, nil
			}}
			now := time.Now().UTC()
			old := map[int64][]GroupMonitorBinding{1: {{GroupID: 1, MonitorID: 1, PrimaryModel: "old"}}}
			changed := map[int64][]GroupMonitorBinding{1: {{GroupID: 1, MonitorID: 1, PrimaryModel: "new"}}}
			completed := make(chan error, 1)
			go func() { _, _, e := c.get(ctx, repo, []int64{1}, old, now, c.nextRevision()); completed <- e }()
			select {
			case <-started:
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			cutoff, rows, err := c.get(ctx, repo, []int64{1}, changed, now.Add(nextAge), c.nextRevision())
			require.NoError(t, err)
			require.Equal(t, 2., *rows[1].traffic.Days7.AvgFirstTokenMs)
			if nextAge < 10*time.Minute {
				require.Equal(t, now, cutoff)
			} else {
				require.Equal(t, now.Add(nextAge), cutoff)
			}
			close(release)
			require.NoError(t, <-completed)
			_, rows, err = c.get(ctx, repo, []int64{1}, changed, now.Add(nextAge), c.nextRevision())
			require.NoError(t, err)
			require.Equal(t, 2., *rows[1].traffic.Days7.AvgFirstTokenMs)
			require.EqualValues(t, 2, calls.Load())
		})
	}
}
func TestGroupMonitorCacheMergesOverlappingBatches(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var c groupMonitorStatsCache
	batches := make(chan []int64, 3)
	release := make(chan struct{})
	defer closeIfOpen(release)
	repo := &groupCacheTestRepo{traffic: func(ctx context.Context, ids []int64, _ time.Time) (map[int64]*ChannelTrafficMetrics, error) {
		batches <- ids
		if ids[0] == 1 {
			select {
			case <-release:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		return nil, nil
	}}
	now := time.Now().UTC()
	type outcome struct {
		cutoff time.Time
		count  int
		err    error
	}
	query := func(ids []int64, at time.Time) <-chan outcome {
		done := make(chan outcome, 1)
		go func() {
			cutoff, rows, err := c.get(ctx, repo, ids, nil, at, c.nextRevision())
			done <- outcome{cutoff, len(rows), err}
		}()
		return done
	}
	batch := func() []int64 {
		select {
		case ids := <-batches:
			return ids
		case <-ctx.Done():
			t.Fatal(ctx.Err())
			return nil
		}
	}
	first := query([]int64{1, 2}, now)
	require.Equal(t, []int64{1, 2}, batch())
	second := query([]int64{2, 3}, now.Add(time.Second))
	require.Equal(t, []int64{3}, batch())
	close(release)
	for _, done := range []<-chan outcome{first, second} {
		v := <-done
		require.NoError(t, v.err)
		require.Equal(t, now, v.cutoff)
		require.Equal(t, 2, v.count)
	}
	require.Empty(t, batches)
}

func closeIfOpen(ch chan struct{}) {
	select {
	case <-ch:
	default:
		close(ch)
	}
}

func TestGroupMonitorCacheCancellationCapacityAndRetry(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var c groupMonitorStatsCache
	var calls atomic.Int32
	first := errors.New("temporary failure")
	repo := &groupCacheTestRepo{traffic: func(_ context.Context, _ []int64, _ time.Time) (map[int64]*ChannelTrafficMetrics, error) {
		if calls.Add(1) == 1 {
			return nil, first
		}
		return nil, nil
	}}
	now := time.Now().UTC()
	_, _, err := c.get(ctx, repo, []int64{1}, nil, now, c.nextRevision())
	require.ErrorIs(t, err, first)
	ids := make([]int64, groupStatsCapacity+1)
	for i := range ids {
		ids[i] = int64(i + 1)
	}
	_, rows, err := c.get(ctx, repo, ids, nil, now, c.nextRevision())
	require.NoError(t, err)
	require.Len(t, rows, len(ids))
	_, rows, err = c.get(ctx, repo, ids, nil, now.Add(9*time.Minute), c.nextRevision())
	require.NoError(t, err)
	require.Len(t, rows, len(ids))
	require.EqualValues(t, 4, calls.Load())
	var concurrent groupMonitorStatsCache
	started, release := make(chan struct{}), make(chan struct{})
	defer closeIfOpen(release)
	shared := &groupCacheTestRepo{traffic: func(ctx context.Context, _ []int64, _ time.Time) (map[int64]*ChannelTrafficMetrics, error) {
		calls.Add(1)
		close(started)
		select {
		case <-release:
			return nil, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}}
	waiter, cancelWaiter := context.WithCancel(ctx)
	defer cancelWaiter()
	done := make(chan error, 1)
	go func() {
		_, _, e := concurrent.get(waiter, shared, []int64{1}, nil, now, concurrent.nextRevision())
		done <- e
	}()
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	cancelWaiter()
	require.ErrorIs(t, <-done, context.Canceled)
	close(release)
	_, _, err = concurrent.get(ctx, shared, []int64{1}, nil, now, concurrent.nextRevision())
	require.NoError(t, err)
	require.EqualValues(t, 5, calls.Load())
}
