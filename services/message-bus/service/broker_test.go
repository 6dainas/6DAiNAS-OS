package service

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/IceWhaleTech/CasaOS-MessageBus/common"
	"github.com/IceWhaleTech/CasaOS-MessageBus/model"
	"go.uber.org/goleak"
	"gotest.tools/assert"
)

// A subscriber that stops reading loses only the overflow, every loss is
// counted, and what it does get is in order.
func TestSubscriberQueueOverflowIsCountedAndOrdered(t *testing.T) {
	b := newBroker[int]("test")
	ch, err := b.subscribe("src", []string{"a"})
	assert.NilError(t, err)

	const extra = 10
	for i := 0; i < SubscriberQueueSize+extra; i++ {
		b.publish("src", "a", i)
	}

	assert.Equal(t, b.stats().Dropped, uint64(extra))
	for i := 0; i < SubscriberQueueSize; i++ {
		assert.Equal(t, <-ch, i)
	}
	select {
	case v := <-ch:
		t.Fatalf("unexpected extra message %d", v)
	default:
	}
}

func TestUnsubscribeClosesChannelAfterLastName(t *testing.T) {
	b := newBroker[int]("test")
	ch, err := b.subscribe("src", []string{"a", "b"})
	assert.NilError(t, err)

	assert.NilError(t, b.unsubscribe("src", "a", ch, ErrEventNameNotFound))
	assert.Equal(t, b.unsubscribe("src", "a", ch, ErrEventNameNotFound), ErrEventNameNotFound)

	// still subscribed to b
	b.publish("src", "a", 1)
	b.publish("src", "b", 2)
	assert.Equal(t, <-ch, 2)

	assert.NilError(t, b.unsubscribe("src", "b", ch, ErrEventNameNotFound))
	if _, ok := <-ch; ok {
		t.Fatal("channel still open after its last name was removed")
	}
	assert.Equal(t, b.stats().Subscribers, 0)
	assert.Equal(t, len(b.routes), 0)

	// releasing again is harmless
	assert.Equal(t, b.unsubscribeAll(ch), false)
	b.publish("src", "b", 3)
}

func TestHeartbeatReachesEachSubscriberOnce(t *testing.T) {
	b := newBroker[int]("test")
	one, err := b.subscribe("src", []string{"a", "b"})
	assert.NilError(t, err)
	two, err := b.subscribe("other", []string{"x"})
	assert.NilError(t, err)

	b.broadcast(7)
	assert.Equal(t, len(one), 1)
	assert.Equal(t, len(two), 1)
}

func TestStopClosesSubscriptionsAndRejectsNewOnes(t *testing.T) {
	const source = "stop-test"
	typeService := NewEventTypeService(newTestRepository(t))
	_, err := typeService.RegisterEventType(model.EventType{SourceID: source, Name: "a"})
	assert.NilError(t, err)
	svc := NewEventServiceWS(typeService)

	defer goleak.VerifyNone(t, goleak.IgnoreCurrent())

	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		svc.Start(&ctx)
	}()

	ch, err := svc.Subscribe(source, []string{"a"})
	assert.NilError(t, err)

	cancel()
	<-stopped

	select {
	case _, ok := <-ch:
		assert.Equal(t, ok, false)
	case <-time.After(time.Second):
		t.Fatal("subscription was not closed when the bus stopped")
	}

	_, err = svc.Subscribe(source, []string{"a"})
	assert.Equal(t, err, ErrBusStopped)

	// None of these may panic or block after shutdown.
	svc.Publish(model.Event{SourceID: source, Name: "a"})
	svc.UnsubscribeAll(ch)
	assert.Equal(t, svc.Unsubscribe(source, "a", ch), ErrEventNameNotFound)
}

// The YSK listener used to loop forever on a closed channel at 100% CPU.
// Now it returns when the bus stops.
func TestYSKListenerExitsWhenBusStops(t *testing.T) {
	repo := newTestRepository(t)
	typeService := NewEventTypeService(repo)
	ws := NewEventServiceWS(typeService)
	ysk := NewYSKService(repo, ws, typeService)

	defer goleak.VerifyNone(t, goleak.IgnoreCurrent())

	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		ws.Start(&ctx)
	}()

	ysk.Start(false)
	assert.Equal(t, ws.Stats().Subscribers, 1)

	// The listener still processes events while the bus runs.
	ws.Publish(model.Event{
		SourceID:   common.SERVICENAME,
		Name:       common.EventTypeYSKCardDelete.Name,
		Properties: map[string]string{common.PropertyTypeCardID.Name: "none-" + strconv.Itoa(1)},
	})

	cancel()
	<-stopped
	// goleak.VerifyNone (deferred) retries for a while and fails if the
	// listener goroutine is still running.
}
