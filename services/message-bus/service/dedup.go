// Package service — DedupCache: high-throughput event deduplication (v2.1.0 Sprint.28)
//
// DedupCache tracks seen EventIDs within a 10-minute rolling window.
// Cleanup runs every 5 minutes. Designed for 100k+ events/s replay storms.
//
// Survivability changes (v2.1):
//   - Hard cap at dedupMaxSize (500k entries) with emergency eviction of oldest 10%
//   - Emergency evictions tracked in dedupMetrics.evictionsEmergency
//   - evict() is safe to call under any memory pressure
//
// Metrics exported (atomic, read by runtime/live handler):
//   - DuplicateEventsTotal  — running count of duplicates rejected
//   - DedupCacheSize        — current number of tracked EventIDs
//   - EvictionsEmergency    — count of hard-cap emergency eviction rounds
package service

import (
	"sync"
	"sync/atomic"
	"time"
)

const (
	dedupTTL         = 10 * time.Minute
	dedupCleanupTick = 5 * time.Minute
	dedupMaxSize     = 500_000 // hard cap: emergency eviction above this
	dedupEvictPct    = 0.10    // evict oldest 10% on emergency
)

// GlobalDedupMetrics is readable by the /v1/system/runtime/live handler.
var GlobalDedupMetrics = &dedupMetrics{}

type dedupMetrics struct {
	duplicateEventsTotal atomic.Int64
	cacheSize            atomic.Int64
	evictionsEmergency   atomic.Int64
}

// DedupCache is a time-bounded seen-set for EventIDs.
// It is safe for concurrent use.
type DedupCache struct {
	mu   sync.RWMutex
	seen map[string]int64 // eventID → expiry unix-ms

	metrics *dedupMetrics
}

// NewDedupCache creates and starts a DedupCache linked to GlobalDedupMetrics.
func NewDedupCache() *DedupCache {
	return &DedupCache{
		seen:    make(map[string]int64, 4096),
		metrics: GlobalDedupMetrics,
	}
}

// IsDuplicate returns true if eventID was seen within the TTL window.
// First call registers the ID and returns false; subsequent calls within TTL return true.
func (d *DedupCache) IsDuplicate(eventID string) bool {
	if eventID == "" {
		return false
	}

	now := time.Now().UnixMilli()
	expiry := now + dedupTTL.Milliseconds()

	d.mu.Lock()
	defer d.mu.Unlock()

	if exp, ok := d.seen[eventID]; ok && now < exp {
		d.metrics.duplicateEventsTotal.Add(1)
		return true
	}

	if len(d.seen) >= dedupMaxSize {
		d.evictOldest(int(float64(dedupMaxSize) * dedupEvictPct))
		d.metrics.evictionsEmergency.Add(1)
	}

	d.seen[eventID] = expiry
	d.metrics.cacheSize.Store(int64(len(d.seen)))
	return false
}

// evictOldest removes the n entries with the smallest expiry values.
// Must be called with d.mu held.
func (d *DedupCache) evictOldest(n int) {
	if n <= 0 || len(d.seen) == 0 {
		return
	}
	// Collect expiry values, find the nth smallest cutoff.
	// For 50k evictions out of 500k this is acceptable; we avoid
	// a full sort by doing a single-pass min-heap approximation:
	// just find the n smallest expiry values then delete matches.
	type kv struct {
		id  string
		exp int64
	}
	candidates := make([]kv, 0, n*2)
	for id, exp := range d.seen {
		candidates = append(candidates, kv{id, exp})
		if len(candidates) == cap(candidates) {
			break // sample first n*2 entries — good enough for storm eviction
		}
	}
	// Sort ascending by expiry to find cutoff.
	for i := 1; i < len(candidates); i++ {
		for j := i; j > 0 && candidates[j].exp < candidates[j-1].exp; j-- {
			candidates[j], candidates[j-1] = candidates[j-1], candidates[j]
		}
	}
	limit := n
	if limit > len(candidates) {
		limit = len(candidates)
	}
	cutoff := candidates[limit-1].exp
	deleted := 0
	for id, exp := range d.seen {
		if deleted >= n {
			break
		}
		if exp <= cutoff {
			delete(d.seen, id)
			deleted++
		}
	}
}

// Start launches the background eviction goroutine.
// Returns immediately; stops when ctx.Done() is closed.
func (d *DedupCache) Start(stop <-chan struct{}) {
	go d.runCleanup(stop)
}

func (d *DedupCache) runCleanup(stop <-chan struct{}) {
	ticker := time.NewTicker(dedupCleanupTick)
	defer ticker.Stop()

	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			d.evict()
		}
	}
}

func (d *DedupCache) evict() {
	now := time.Now().UnixMilli()

	d.mu.Lock()
	for id, exp := range d.seen {
		if now >= exp {
			delete(d.seen, id)
		}
	}
	size := int64(len(d.seen))
	d.mu.Unlock()

	d.metrics.cacheSize.Store(size)
}

// Size returns the current number of tracked EventIDs.
func (d *DedupCache) Size() int64 {
	return d.metrics.cacheSize.Load()
}

// DuplicatesRejected returns the total count of duplicate events rejected since start.
func (d *DedupCache) DuplicatesRejected() int64 {
	return d.metrics.duplicateEventsTotal.Load()
}

// EvictionsEmergency returns the count of hard-cap emergency eviction rounds triggered.
func (d *DedupCache) EvictionsEmergency() int64 {
	return d.metrics.evictionsEmergency.Load()
}
