// Package runtime — DedupFilter: sliding-window idempotency filter (v1.5.0 Sprint.25)
//
// Prevents duplicate events from being processed by tracking seen EventIDs
// within a configurable time window. Eviction runs in the background on the
// same cadence as the window duration.
//
// Usage:
//
//	df := runtime.NewDedupFilter(2 * time.Minute)
//	df.Start(ctx)
//	if df.IsDuplicate(event.UUID) {
//	    return // drop
//	}
package runtime

import (
	"context"
	"sync"
	"time"
)

type seenEntry struct {
	seenAt time.Time
}

// DedupFilter is a sliding-window seen-set keyed on EventID.
// It is safe for concurrent use.
type DedupFilter struct {
	mu      sync.Mutex
	seen    map[string]seenEntry
	window  time.Duration
	maxSize int
}

// NewDedupFilter creates a DedupFilter with the given deduplication window.
// maxSize caps the seen-set to prevent unbounded growth; oldest entries are
// evicted when the cap is reached.
func NewDedupFilter(window time.Duration) *DedupFilter {
	return &DedupFilter{
		seen:    make(map[string]seenEntry),
		window:  window,
		maxSize: 10_000,
	}
}

// IsDuplicate returns true if eventID was seen within the dedup window.
// First call for a given eventID registers it and returns false.
func (df *DedupFilter) IsDuplicate(eventID string) bool {
	if eventID == "" {
		return false
	}

	df.mu.Lock()
	defer df.mu.Unlock()

	if e, ok := df.seen[eventID]; ok {
		if time.Since(e.seenAt) < df.window {
			return true
		}
		// Entry expired — treat as new and refresh.
		delete(df.seen, eventID)
	}

	// Evict one random entry when at capacity to bound memory.
	if len(df.seen) >= df.maxSize {
		for k := range df.seen {
			delete(df.seen, k)
			break
		}
	}

	df.seen[eventID] = seenEntry{seenAt: time.Now()}
	return false
}

// Start launches the background eviction goroutine.
// It stops when ctx is cancelled.
func (df *DedupFilter) Start(ctx context.Context) {
	go df.runEviction(ctx)
}

func (df *DedupFilter) runEviction(ctx context.Context) {
	ticker := time.NewTicker(df.window)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			df.evict()
		}
	}
}

func (df *DedupFilter) evict() {
	cutoff := time.Now().Add(-df.window)
	df.mu.Lock()
	defer df.mu.Unlock()

	for id, e := range df.seen {
		if e.seenAt.Before(cutoff) {
			delete(df.seen, id)
		}
	}
}

// Size returns the current number of tracked event IDs.
func (df *DedupFilter) Size() int {
	df.mu.Lock()
	defer df.mu.Unlock()
	return len(df.seen)
}
