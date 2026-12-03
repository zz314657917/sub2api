package repository

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/redis/go-redis/v9"
)

const imageTaskKeyPrefix = "image_task:"

type imageTaskStore struct {
	rdb *redis.Client
}

func NewImageTaskStore(rdb *redis.Client) service.ImageTaskStore {
	return &imageTaskStore{rdb: rdb}
}

func (s *imageTaskStore) Save(ctx context.Context, task *service.ImageTaskRecord, ttl time.Duration) error {
	data, err := json.Marshal(task)
	if err != nil {
		return err
	}
	return s.rdb.Set(ctx, imageTaskKey(task.ID), data, ttl).Err()
}

func (s *imageTaskStore) Get(ctx context.Context, id string) (*service.ImageTaskRecord, error) {
	data, err := s.rdb.Get(ctx, imageTaskKey(id)).Bytes()
	if err != nil {
		if err == redis.Nil {
			return nil, service.ErrImageTaskNotFound
		}
		return nil, err
	}
	var task service.ImageTaskRecord
	if err := json.Unmarshal(data, &task); err != nil {
		return nil, err
	}
	return &task, nil
}

// Keep action state outside the generic image task namespace. Redis compares
// the revision and writes its successor atomically, across gateway processes.
var mjTaskCAS = redis.NewScript(`
local slot = redis.call('GET', KEYS[2])
if slot and slot ~= ARGV[4] then return 0 end
local prev = redis.call('GET', KEYS[1])
if prev then
 if tonumber(cjson.decode(prev).Revision) ~= tonumber(ARGV[1]) then return 0 end
elseif tonumber(ARGV[1]) ~= 0 then return 0 end
redis.call('SET', KEYS[2], ARGV[4], 'PX', ARGV[3]); redis.call('SET', KEYS[1], ARGV[2], 'PX', ARGV[3]); return 1`)

func (s *imageTaskStore) LookupMJSlot(ctx context.Context, slot string) (string, error) {
	v, err := s.rdb.Get(ctx, "midjourney_slot:"+slot).Result()
	if err == redis.Nil {
		return "", nil
	}
	return v, err
}

func (s *imageTaskStore) GetMJ(ctx context.Context, id string) (*service.MidjourneyTaskRecord, error) {
	data, err := s.rdb.Get(ctx, "midjourney_task:"+id).Bytes()
	if err == redis.Nil {
		return nil, service.ErrImageTaskNotFound
	}
	if err != nil {
		return nil, err
	}
	var record service.MidjourneyTaskRecord
	if err := json.Unmarshal(data, &record); err != nil {
		return nil, err
	}
	return &record, nil
}
func (s *imageTaskStore) CompareAndSwapMJ(ctx context.Context, r *service.MidjourneyTaskRecord, rev int64) (bool, error) {
	ttl := time.Until(time.Unix(r.ExpiresAt, 0)).Milliseconds()
	if ttl <= 0 {
		return false, nil
	}
	data, err := json.Marshal(r)
	if err != nil {
		return false, err
	}
	value, err := mjTaskCAS.Run(ctx, s.rdb, []string{"midjourney_task:" + r.ID, "midjourney_slot:" + r.Slot}, rev, data, ttl, r.ID).Int64()
	return value == 1, err
}

func imageTaskKey(id string) string {
	return imageTaskKeyPrefix + strings.TrimSpace(id)
}
