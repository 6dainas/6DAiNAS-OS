package service_test

import (
	"fmt"
	"sync"
	"testing"

	"github.com/iampmpksamy/6dainas-os/services/message-bus/service"
)

func TestDedupCache_BasicDedup(t *testing.T) {
	d := service.NewDedupCache()
	stop := make(chan struct{})
	defer close(stop)
	d.Start(stop)

	if d.IsDuplicate("evt-001") {
		t.Fatal("first occurrence must not be a duplicate")
	}
	if !d.IsDuplicate("evt-001") {
		t.Fatal("second occurrence must be a duplicate")
	}
}

func TestDedupCache_EmptyID(t *testing.T) {
	d := service.NewDedupCache()
	if d.IsDuplicate("") {
		t.Fatal("empty EventID must never be flagged as duplicate")
	}
	if d.IsDuplicate("") {
		t.Fatal("empty EventID must never be flagged as duplicate (second call)")
	}
}

func TestDedupCache_ConcurrentAccess(t *testing.T) {
	d := service.NewDedupCache()
	stop := make(chan struct{})
	defer close(stop)
	d.Start(stop)

	const goroutines = 100
	const eventsPerGoroutine = 1000

	var wg sync.WaitGroup
	var duplicatesDetected sync.Map

	for g := 0; g < goroutines; g++ {
		wg.Add(1)
		go func(gID int) {
			defer wg.Done()
			for i := 0; i < eventsPerGoroutine; i++ {
				id := fmt.Sprintf("g%d-evt-%d", gID, i)
				// First call: should not be dup
				d.IsDuplicate(id)
				// Second call: should be dup
				if dup := d.IsDuplicate(id); dup {
					duplicatesDetected.Store(id, true)
				}
			}
		}(g)
	}

	wg.Wait()

	// Every ID should have been detected as duplicate on the second call.
	count := 0
	duplicatesDetected.Range(func(_, _ interface{}) bool { count++; return true })
	expected := goroutines * eventsPerGoroutine
	if count != expected {
		t.Errorf("expected %d duplicates detected, got %d", expected, count)
	}
}

// TestDedupCache_ReplayStorm simulates a 100k-event replay storm.
func TestDedupCache_ReplayStorm(t *testing.T) {
	d := service.NewDedupCache()
	stop := make(chan struct{})
	defer close(stop)
	d.Start(stop)

	const total = 100_000

	// Phase 1: ingest all events (none should be dup)
	for i := 0; i < total; i++ {
		id := fmt.Sprintf("storm-evt-%d", i)
		if d.IsDuplicate(id) {
			t.Fatalf("unexpected duplicate on first ingestion at i=%d", i)
		}
	}

	// Phase 2: replay all events (all must be dup)
	var replayed int
	for i := 0; i < total; i++ {
		id := fmt.Sprintf("storm-evt-%d", i)
		if d.IsDuplicate(id) {
			replayed++
		}
	}

	if replayed != total {
		t.Errorf("replay storm: expected %d duplicates, got %d", total, replayed)
	}
	t.Logf("replay storm: %d events correctly deduplicated", replayed)
}
