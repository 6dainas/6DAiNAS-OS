// Package service — DedupCache: high-throughput event deduplication (v1.6.0 Sprint.26)
//
// DedupCache tracks seen EventIDs within a 10-minute rolling window.
// Cleanup runs every 5 minutes. Designed for 100k+ events/s replay storms.
//
// Metrics exported (atomic, read by runtime/live handler):
//   - DuplicateEventsTotal  — running count of duplicates rejected
//   - DedupCacheSize        — current number of tracked EventIDs
package service

import (
	"sync"
	"sync/atomic"
	"time"
)

const (
	dedupTTL         = 10 * time.Minute
	dedupCleanupTick = 5 * time.Minute
)

// GlobalDedupMetrics is readable by the /v1/system/runtime/live handler.
var GlobalDedupMetrics = &dedupMetrics{}

type dedupMetrics struct {
	duplicateEventsTotal atomic.Int64
	cacheSize            atomic.Int64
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

	d.seen[eventID] = expiry
	d.metrics.cacheSize.Store(int64(len(d.seen)))
	return false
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
