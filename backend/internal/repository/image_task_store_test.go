package repository

import (
	"context"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func TestImageTaskStoreRoundTripAndTTL(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	store := NewImageTaskStore(rdb)
	task := &service.ImageTaskRecord{
		ID:        "imgtask_123",
		UserID:    7,
		APIKeyID:  9,
		Status:    service.ImageTaskStatusProcessing,
		CreatedAt: 100,
		ExpiresAt: 200,
	}

	require.NoError(t, store.Save(context.Background(), task, 24*time.Hour))
	got, err := store.Get(context.Background(), task.ID)
	require.NoError(t, err)
	require.Equal(t, task, got)
	require.Equal(t, 24*time.Hour, mr.TTL(imageTaskKey(task.ID)))
}

func TestMidjourneyRedisClaimIsAtomicAcrossInstances(t *testing.T) {
	mr := miniredis.RunT(t)
	db := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()
	store := NewImageTaskStore(db).(service.MidjourneyTaskStore)
	other := NewImageTaskStore(db).(service.MidjourneyTaskStore)
	expires := time.Now().Add(time.Hour).Unix()
	responses := make(chan bool, 2)
	errs := make(chan error, 2)
	for _, id := range []string{"first", "second"} {
		go func(id string) {
			ok, e := store.CompareAndSwapMJ(ctx, &service.MidjourneyTaskRecord{ID: id, Slot: "same", Status: "submitting", ExpiresAt: expires, Revision: 1}, 0)
			responses <- ok
			errs <- e
		}(id)
	}
	require.NotEqual(t, <-responses, <-responses)
	require.NoError(t, <-errs)
	require.NoError(t, <-errs)
	id, err := other.LookupMJSlot(ctx, "same")
	require.NoError(t, err)
	r, err := other.GetMJ(ctx, id)
	require.NoError(t, err)
	r.ProviderID = "bound"
	r.Status = "processing"
	r.Revision++
	ok, err := other.CompareAndSwapMJ(ctx, r, 1)
	require.NoError(t, err)
	require.True(t, ok)
	ok, err = store.CompareAndSwapMJ(ctx, r, 1)
	require.NoError(t, err)
	require.False(t, ok)
	mr.FastForward(2 * time.Hour)
	_, err = store.GetMJ(ctx, id)
	require.ErrorIs(t, err, service.ErrImageTaskNotFound)
	slot, err := store.LookupMJSlot(ctx, "same")
	require.NoError(t, err)
	require.Empty(t, slot)
}

func TestImageTaskStoreMissing(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	store := NewImageTaskStore(rdb)

	_, err := store.Get(context.Background(), "imgtask_missing")
	require.ErrorIs(t, err, service.ErrImageTaskNotFound)
}
