// Package service — PriorityDispatcher: authoritative single-loop event dispatcher (v1.6.0 Sprint.26)
//
// Replaces ad-hoc goroutine fan-out with a single authoritative dispatch goroutine.
// Events are enqueued by priority (CRITICAL > NORMAL > BACKGROUND); the dispatch
// goroutine drains higher-priority queues first, preserving ordering within each tier.
//
// Metrics:
//   - QueueDepth()        — current pending events across all tiers
//   - DispatchedTotal()   — cumulative events dispatched successfully
//   - DroppedTotal()      — events dropped due to full queue (backpressure)
package service

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/iampmpksamy/6dainas-os/common/utils/logger"
	"github.com/iampmpksamy/6dainas-os/services/message-bus/model"
	"go.uber.org/zap"
)

// EventPriority classifies dispatch urgency.
type EventPriority int

const (
	PriorityCritical   EventPriority = 0 // heartbeats, session lifecycle
	PriorityNormal     EventPriority = 1 // regular domain events
	PriorityBackground EventPriority = 2 // replay, journal sync
)

const (
	criticalQueueCap   = 256
	normalQueueCap     = 1024
	backgroundQueueCap = 512
	dispatchTimeout    = 5 * time.Second
)

// PriorityEvent wraps an event with its dispatch priority.
type PriorityEvent struct {
	Priority EventPriority
	Event    model.Event
}

// DeliverFunc is the callback the dispatcher calls for each event.
// It must not block; use a buffered channel internally.
type DeliverFunc func(event model.Event)

// PriorityDispatcher is a single-goroutine event dispatcher with three priority tiers.
// It is safe for concurrent use on the submission side.
type PriorityDispatcher struct {
	critical   chan model.Event
	normal     chan model.Event
	background chan model.Event

	dispatched atomic.Int64
	dropped    atomic.Int64
}

// NewPriorityDispatcher creates a dispatcher with pre-allocated priority queues.
func NewPriorityDispatcher() *PriorityDispatcher {
	return &PriorityDispatcher{
		critical:   make(chan model.Event, criticalQueueCap),
		normal:     make(chan model.Event, normalQueueCap),
		background: make(chan model.Event, backgroundQueueCap),
	}
}

// Submit enqueues an event at the given priority tier.
// Returns false and increments DroppedTotal when the tier queue is full.
func (d *PriorityDispatcher) Submit(priority EventPriority, event model.Event) bool {
	var q chan model.Event
	switch priority {
	case PriorityCritical:
		q = d.critical
	case PriorityBackground:
		q = d.background
	default:
		q = d.normal
	}

	select {
	case q <- event:
		return true
	default:
		d.dropped.Add(1)
		logger.Warn("dispatcher queue full — event dropped",
			zap.Int("priority", int(priority)),
			zap.String("source_id", event.SourceID),
			zap.String("name", event.Name),
		)
		return false
	}
}

// Run starts the dispatch goroutine and blocks until ctx is cancelled.
// deliver is called once per event; it must not block.
// Run recovers from panics in deliver and logs them.
func (d *PriorityDispatcher) Run(ctx context.Context, deliver DeliverFunc) {
	for {
		// Drain critical first, then normal, then background.
		select {
		case <-ctx.Done():
			return
		case ev := <-d.critical:
			d.safeDeliver(deliver, ev)
			continue
		default:
		}

		select {
		case <-ctx.Done():
			return
		case ev := <-d.critical:
			d.safeDeliver(deliver, ev)
		case ev := <-d.normal:
			d.safeDeliver(deliver, ev)
		default:
		}

		select {
		case <-ctx.Done():
			return
		case ev := <-d.critical:
			d.safeDeliver(deliver, ev)
		case ev := <-d.normal:
			d.safeDeliver(deliver, ev)
		case ev := <-d.background:
			d.safeDeliver(deliver, ev)
		case <-time.After(1 * time.Millisecond):
			// yield to prevent busy-spin when all queues are empty
		}
	}
}

func (d *PriorityDispatcher) safeDeliver(deliver DeliverFunc, ev model.Event) {
	defer func() {
		if r := recover(); r != nil {
			logger.Error("dispatcher: panic in deliver callback",
				zap.Any("recover", r),
				zap.String("source_id", ev.SourceID),
				zap.String("name", ev.Name),
			)
		}
	}()
	deliver(ev)
	d.dispatched.Add(1)
}

// QueueDepth returns the total number of events queued across all tiers.
func (d *PriorityDispatcher) QueueDepth() int {
	return len(d.critical) + len(d.normal) + len(d.background)
}

// DispatchedTotal returns the cumulative count of successfully dispatched events.
func (d *PriorityDispatcher) DispatchedTotal() int64 { return d.dispatched.Load() }

// DroppedTotal returns the cumulative count of events dropped due to full queues.
func (d *PriorityDispatcher) DroppedTotal() int64 { return d.dropped.Load() }
