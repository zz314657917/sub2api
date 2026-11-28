package service

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/json"
	"slices"
	"sync"
	"time"
)

const (
	groupStatsTTL        = 10 * time.Minute
	groupStatsTimeout    = 10 * time.Second
	groupStatsCapacity   = 1024
	groupStatsMaxFlights = 1024
	groupStatsMaxQueries = 8
)

type groupStats struct {
	traffic  *ChannelTrafficMetrics
	probe    GroupProbeMetrics
	cache    *float64
	status   string
	timeline []GroupMonitorPoint
}
type groupStatsKey struct {
	id          int64
	fingerprint [32]byte
}
type groupStatsFlightKey struct {
	groupStatsKey
	bindingRevision uint64
}
type groupStatsFlight struct {
	done  chan struct{}
	value groupStats
	err   error
}
type groupStatsSlot struct {
	key             groupStatsKey
	revision        uint64
	value           *groupStats
	bindingRevision uint64
}
type groupStatsGeneration struct {
	cutoff  time.Time
	slots   map[int64]*groupStatsSlot
	flights map[groupStatsFlightKey]*groupStatsFlight
}
type groupMonitorStatsCache struct {
	mu         sync.Mutex
	revision   uint64
	generation *groupStatsGeneration
	active     int
	queries    chan struct{}
}

// Called before reading bindings so a delayed older read cannot supersede a
// newer observation from another request after an admin changes the targets.
func (c *groupMonitorStatsCache) nextRevision() uint64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.revision++
	return c.revision
}

func groupStatsFingerprint(bindings []GroupMonitorBinding) [32]byte {
	type target struct {
		Monitor, Channel int64
		Model            string
	}
	targets := make([]target, 0, len(bindings))
	for _, b := range bindings {
		targets = append(targets, target{b.MonitorID, b.TrafficChannelID, b.PrimaryModel})
	}
	slices.SortFunc(targets, func(a, b target) int {
		if n := cmp.Compare(a.Monitor, b.Monitor); n != 0 {
			return n
		}
		if n := cmp.Compare(a.Channel, b.Channel); n != 0 {
			return n
		}
		return cmp.Compare(a.Model, b.Model)
	})
	encoded, _ := json.Marshal(slices.Compact(targets))
	return sha256.Sum256(encoded)
}

func (c *groupMonitorStatsCache) get(ctx context.Context, repo GroupMonitorRepository, ids []int64, bindings map[int64][]GroupMonitorBinding, now time.Time, revision uint64) (time.Time, map[int64]groupStats, error) {
	result := make(map[int64]groupStats, len(ids))
	waiting := make(map[int64]*groupStatsFlight)
	owned := make(map[groupStatsFlightKey]*groupStatsFlight)
	overflow := make([]int64, 0)
	missing := make([]int64, 0)
	keys := make([]groupStatsKey, 0, len(ids))
	for _, id := range ids {
		keys = append(keys, groupStatsKey{id, groupStatsFingerprint(bindings[id])})
	}
	c.mu.Lock()
	if c.queries == nil {
		c.queries = make(chan struct{}, groupStatsMaxQueries)
	}
	gen := c.generation
	if gen == nil || !now.Before(gen.cutoff.Add(groupStatsTTL)) {
		gen = &groupStatsGeneration{cutoff: now, slots: make(map[int64]*groupStatsSlot), flights: make(map[groupStatsFlightKey]*groupStatsFlight)}
		c.generation = gen
	}
	for _, key := range keys {
		id := key.id
		slot := gen.slots[id]
		if slot == nil && len(gen.slots) < groupStatsCapacity {
			slot = &groupStatsSlot{key: key, revision: revision, bindingRevision: revision}
			gen.slots[id] = slot
		} else if slot != nil && revision >= slot.revision {
			if slot.key != key {
				slot.key = key
				slot.value = nil
				slot.bindingRevision = revision
			}
			slot.revision = revision
		}
		if slot != nil && slot.key == key && slot.value != nil {
			result[id] = *slot.value
			continue
		}
		flightKey := groupStatsFlightKey{key, revision}
		if slot != nil && slot.key == key {
			flightKey.bindingRevision = slot.bindingRevision
		}
		if f := gen.flights[flightKey]; f != nil {
			waiting[id] = f
			continue
		}
		if slot == nil || c.active >= groupStatsMaxFlights {
			overflow = append(overflow, id)
			continue
		}
		f := &groupStatsFlight{done: make(chan struct{})}
		gen.flights[flightKey] = f
		waiting[id] = f
		owned[flightKey] = f
		missing = append(missing, id)
		c.active++
	}
	c.mu.Unlock()
	if len(missing) > 0 {
		go func() {
			values, err := c.query(context.WithoutCancel(ctx), repo, missing, bindings, gen.cutoff)
			c.mu.Lock()
			defer c.mu.Unlock()
			for key, f := range owned {
				f.value, f.err = values[key.id], err
				if slot := gen.slots[key.id]; err == nil && c.generation == gen && slot != nil && slot.key == key.groupStatsKey && slot.bindingRevision == key.bindingRevision {
					v := f.value
					slot.value = &v
				}
				delete(gen.flights, key)
				c.active--
				close(f.done)
			}
		}()
	}
	if len(overflow) > 0 {
		values, err := c.query(ctx, repo, overflow, bindings, gen.cutoff)
		if err != nil {
			return gen.cutoff, nil, err
		}
		for id, v := range values {
			result[id] = v
		}
	}
	for id, f := range waiting {
		select {
		case <-ctx.Done():
			return gen.cutoff, nil, ctx.Err()
		case <-f.done:
		}
		if f.err != nil {
			return gen.cutoff, nil, f.err
		}
		result[id] = f.value
	}
	return gen.cutoff, result, nil
}

func (c *groupMonitorStatsCache) query(ctx context.Context, repo GroupMonitorRepository, ids []int64, byGroup map[int64][]GroupMonitorBinding, cutoff time.Time) (map[int64]groupStats, error) {
	ctx, cancel := context.WithTimeout(ctx, groupStatsTimeout)
	defer cancel()
	select {
	case c.queries <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-c.queries }()
	var bindings []GroupMonitorBinding
	for _, id := range ids {
		bindings = append(bindings, byGroup[id]...)
	}
	traffic, err := repo.ComputeGroupTrafficMetrics(ctx, ids, cutoff)
	if err != nil {
		return nil, err
	}
	probe, err := repo.ComputeGroupProbeMetrics(ctx, bindings, cutoff)
	if err != nil {
		return nil, err
	}
	cache, err := repo.ComputeGroupCache24h(ctx, ids, cutoff)
	if err != nil {
		return nil, err
	}
	events, err := repo.ListGroupMonitorEvents(ctx, bindings, cutoff)
	if err != nil {
		return nil, err
	}
	latest := make(map[[2]int64]string)
	timelines := make(map[int64][]GroupMonitorPoint)
	for _, e := range events {
		if !e.CheckedAt.Before(cutoff) {
			continue
		}
		if e.Latest {
			latest[[2]int64{e.GroupID, e.MonitorID}] = e.Status
		}
		if e.InTimeline {
			e.CheckedAt = e.CheckedAt.UTC()
			timelines[e.GroupID] = append(timelines[e.GroupID], e.GroupMonitorPoint)
		}
	}
	result := make(map[int64]groupStats, len(ids))
	for _, id := range ids {
		v := groupStats{traffic: traffic[id], probe: probe[id], cache: cache[id], status: "unmonitored", timeline: timelines[id]}
		if len(byGroup[id]) > 0 {
			statuses := make([]string, 0, len(byGroup[id]))
			for _, b := range byGroup[id] {
				statuses = append(statuses, latest[[2]int64{id, b.MonitorID}])
			}
			v.status = aggregateGroupMonitorStatus(statuses)
		}
		result[id] = v
	}
	return result, nil
}
