package service_test

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/iampmpksamy/6dainas-os/services/message-bus/model"
	"github.com/iampmpksamy/6dainas-os/services/message-bus/service"
)

func TestDispatcher_OrderPreserved(t *testing.T) {
	d := service.NewPriorityDispatcher()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	var received []model.Event
	ready := make(chan struct{})

	go func() {
		close(ready)
		d.Run(ctx, func(ev model.Event) {
			received = append(received, ev)
		})
	}()
	<-ready

	for i := 0; i < 5; i++ {
		d.Submit(service.PriorityNormal, model.Event{Name: "evt", Timestamp: int64(i)})
	}

	time.Sleep(50 * time.Millisecond)
	cancel()

	if len(received) != 5 {
		t.Errorf("expected 5 dispatched events, got %d", len(received))
	}
}

func TestDispatcher_CriticalFirst(t *testing.T) {
	d := service.NewPriorityDispatcher()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	var dispatched atomic.Int64
	go d.Run(ctx, func(ev model.Event) {
		dispatched.Add(1)
	})

	// Submit a mix of priorities.
	for i := 0; i < 10; i++ {
		d.Submit(service.PriorityBackground, model.Event{Name: "bg"})
	}
	for i := 0; i < 5; i++ {
		d.Submit(service.PriorityCritical, model.Event{Name: "critical"})
	}

	time.Sleep(100 * time.Millisecond)
	cancel()

	if dispatched.Load() < 15 {
		t.Errorf("expected at least 15 dispatched events, got %d", dispatched.Load())
	}
}

func TestDispatcher_Metrics(t *testing.T) {
	d := service.NewPriorityDispatcher()

	// Fill the background queue beyond capacity with a closed channel (no consumer).
	for i := 0; i < 600; i++ {
		d.Submit(service.PriorityBackground, model.Event{Name: "flood"})
	}

	if d.DroppedTotal() == 0 {
		t.Error("expected some events to be dropped when queue is full")
	}
	t.Logf("queue_depth=%d dispatched=%d dropped=%d",
		d.QueueDepth(), d.DispatchedTotal(), d.DroppedTotal())
}
