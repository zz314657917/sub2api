package repository

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func newInflightTestEnv(t *testing.T, enabled bool, ttlSeconds int) (*miniredis.Miniredis, *billingCache, *service.BillingCacheService) {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	cache := &billingCache{rdb: rdb}
	cfg := &config.Config{}
	cfg.Billing.InflightReservation = config.InflightReservationConfig{Enabled: enabled, TTLSeconds: ttlSeconds}
	svc := service.NewBillingCacheService(cache, nil, nil, nil, nil, nil, cfg)
	t.Cleanup(svc.Stop)
	return mr, cache, svc
}

func inflightCount(t *testing.T, cache *billingCache, userID int64) int64 {
	t.Helper()
	zkey, _ := billingInflightKeys(userID)
	n, err := cache.rdb.ZCard(context.Background(), zkey).Result()
	require.NoError(t, err)
	return n
}

func TestReserveFixedChargeConcurrentCaps(t *testing.T) {
	for _, tc := range []struct {
		name    string
		balance float64
		key     *service.APIKey
		wantErr error
	}{
		{name: "balance", balance: 1, wantErr: service.ErrInsufficientBalance},
		{name: "API key quota", balance: 100, key: &service.APIKey{ID: 9, UserID: 42, Quota: 1}, wantErr: service.ErrAPIKeyQuotaExhausted},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, cache, svc := newInflightTestEnv(t, true, 60)
			ctx := context.Background()
			user := &service.User{ID: 42}
			require.NoError(t, cache.SetUserBalance(ctx, user.ID, tc.balance))

			const n = 20
			reservations := make(chan *service.InflightReservation, n)
			var wg sync.WaitGroup
			start := make(chan struct{})
			for i := 0; i < n; i++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					<-start
					res, err := svc.ReserveFixedCharge(ctx, user, tc.key, nil, nil, 0.3)
					if err != nil {
						if !errors.Is(err, tc.wantErr) {
							t.Errorf("unexpected error: %v", err)
						}
						return
					}
					reservations <- res
				}()
			}
			close(start)
			wg.Wait()
			close(reservations)

			require.Equal(t, 3, len(reservations), "a cap of 1 allows exactly three held charges of 0.3")
			for res := range reservations {
				res.Release()
				res.Release()
			}
			require.Zero(t, inflightCount(t, cache, user.ID))
			if tc.key != nil {
				zkey, _ := billingInflightScopeKeys("apikey:9")
				remaining, err := cache.rdb.ZCard(ctx, zkey).Result()
				require.NoError(t, err)
				require.Zero(t, remaining)
			}
			res, err := svc.ReserveFixedCharge(ctx, user, tc.key, nil, nil, 0.3)
			require.NoError(t, err)
			res.HandlerDone()
		})
	}
}

func TestReserveFixedChargeHoldUntilBillingFinishes(t *testing.T) {
	_, cache, svc := newInflightTestEnv(t, true, 60)
	ctx := context.Background()
	user := &service.User{ID: 77}
	require.NoError(t, cache.SetUserBalance(ctx, user.ID, 1))

	const cost = 0.9
	res, err := svc.ReserveFixedCharge(ctx, user, nil, nil, nil, cost)
	require.NoError(t, err)
	finish := res.Acquire()
	res.HandlerDone()
	require.Equal(t, int64(1), inflightCount(t, cache, user.ID))
	_, err = svc.ReserveFixedCharge(ctx, user, nil, nil, nil, cost)
	require.ErrorIs(t, err, service.ErrInsufficientBalance)

	require.NoError(t, cache.DeductUserBalance(ctx, user.ID, cost))
	finish()
	finish()
	require.Zero(t, inflightCount(t, cache, user.ID))
	_, err = svc.ReserveFixedCharge(ctx, user, nil, nil, nil, cost)
	require.ErrorIs(t, err, service.ErrInsufficientBalance)
}

func TestReserveFixedChargeBalanceTTL(t *testing.T) {
	mr, cache, svc := newInflightTestEnv(t, true, 1)
	ctx := context.Background()
	user := &service.User{ID: 9}
	require.NoError(t, cache.SetUserBalance(ctx, user.ID, 1))
	_, err := svc.ReserveFixedCharge(ctx, user, nil, nil, nil, 0.8)
	require.NoError(t, err)
	_, err = svc.ReserveFixedCharge(ctx, user, nil, nil, nil, 0.8)
	require.ErrorIs(t, err, service.ErrInsufficientBalance)

	mr.FastForward(time.Minute)
	res, err := svc.ReserveFixedCharge(ctx, user, nil, nil, nil, 0.8)
	require.NoError(t, err)
	require.Equal(t, int64(1), inflightCount(t, cache, user.ID))
	res.HandlerDone()
}

func TestReserveFixedChargeDisabledStillChecksAmount(t *testing.T) {
	_, cache, svc := newInflightTestEnv(t, false, 60)
	ctx := context.Background()
	user := &service.User{ID: 11}
	require.NoError(t, cache.SetUserBalance(ctx, user.ID, 1))
	_, err := svc.ReserveFixedCharge(ctx, user, nil, nil, nil, 2)
	require.ErrorIs(t, err, service.ErrInsufficientBalance)
	res, err := svc.ReserveFixedCharge(ctx, user, nil, nil, nil, 0.8)
	require.NoError(t, err)
	require.Nil(t, res)
	require.Zero(t, inflightCount(t, cache, user.ID))
}

func TestInflightScopeReservation_ReturnsOthersAndReleases(t *testing.T) {
	mr, cache, _ := newInflightTestEnv(t, true, 60)
	ctx := context.Background()

	others, err := cache.ReserveInflightScope(ctx, "apikey:7", "r1", 3, time.Minute)
	require.NoError(t, err)
	require.Zero(t, others)
	others, err = cache.ReserveInflightScope(ctx, "apikey:7", "r2", 2, time.Minute)
	require.NoError(t, err)
	require.InDelta(t, 3, others, 1e-9)
	others, err = cache.ReserveInflightScope(ctx, "sub:7", "r3", 5, time.Minute)
	require.NoError(t, err)
	require.Zero(t, others)

	require.NoError(t, cache.ReleaseInflightScope(ctx, "apikey:7", "r1"))
	require.NoError(t, cache.ReleaseInflightScope(ctx, "apikey:7", "r1"))
	others, err = cache.ReserveInflightScope(ctx, "apikey:7", "r4", 1, time.Minute)
	require.NoError(t, err)
	require.InDelta(t, 2, others, 1e-9)

	mr.FastForward(2 * time.Minute)
	others, err = cache.ReserveInflightScope(ctx, "apikey:7", "r5", 1, time.Minute)
	require.NoError(t, err)
	require.Zero(t, others)
}
