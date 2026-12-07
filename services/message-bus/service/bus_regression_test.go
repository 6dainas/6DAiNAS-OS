package service

// Regression tests for #30. They only use the public Subscribe, Publish,
// Trigger, Unsubscribe and Start methods, so the same file also runs against
// the old implementation to show the bugs.

import (
	"context"
	"os"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"github.com/IceWhaleTech/CasaOS-MessageBus/model"
	"github.com/IceWhaleTech/CasaOS-MessageBus/repository"
	"gotest.tools/assert"
)

func TestMain(m *testing.M) {
	logger.LogInitConsoleOnly()
	os.Exit(m.Run())
}

func newTestRepository(t *testing.T) *repository.Repository {
	t.Helper()
	repo, err := repository.NewDatabaseRepositoryInMemory()
	assert.NilError(t, err)
	t.Cleanup(repo.Close)
	return &repo
}

// startEventService returns a running EventServiceWS with event types
// "a" and "b" registered for sourceID.
func startEventService(t *testing.T, sourceID string) *EventServiceWS {
	t.Helper()
	typeService := NewEventTypeService(newTestRepository(t))
	for _, name := range []string{"a", "b"} {
		_, err := typeService.RegisterEventType(model.EventType{SourceID: sourceID, Name: name})
		assert.NilError(t, err)
	}
	svc := NewEventServiceWS(typeService)

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go svc.Start(&ctx)
	time.Sleep(50 * time.Millisecond) // the old implementation set up its channels in Start
	return svc
}

func startActionService(t *testing.T, sourceID string) *ActionServiceWS {
	t.Helper()
	typeService := NewActionTypeService(newTestRepository(t))
	for _, name := range []string{"a", "b"} {
		_, err := typeService.RegisterActionType(model.ActionType{SourceID: sourceID, Name: name})
		assert.NilError(t, err)
	}
	svc := NewActionServiceWS(typeService)

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go svc.Start(&ctx)
	time.Sleep(50 * time.Millisecond)
	return svc
}

// within fails the test if f doesn't return in d. A deadlocked f is left
// behind; the test binary exits soon after.
func within(t *testing.T, d time.Duration, what string, f func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		f()
	}()
	select {
	case <-done:
	case <-time.After(d):
		t.Fatalf("%s did not return within %s (deadlock)", what, d)
	}
}

func TestEventUnsubscribeLaterSubscriberDoesNotDeadlock(t *testing.T) {
	svc := startEventService(t, "reg-unsub-event")

	first, err := svc.Subscribe("reg-unsub-event", []string{"a"})
	assert.NilError(t, err)
	second, err := svc.Subscribe("reg-unsub-event", []string{"a"})
	assert.NilError(t, err)

	within(t, 2*time.Second, "Unsubscribe of the second subscriber", func() {
		if err := svc.Unsubscribe("reg-unsub-event", "a", second); err != nil {
			t.Errorf("Unsubscribe: %v", err)
		}
	})
	within(t, 2*time.Second, "Subscribe after an unsubscribe", func() {
		if _, err := svc.Subscribe("reg-unsub-event", []string{"a"}); err != nil {
			t.Errorf("Subscribe: %v", err)
		}
	})
	within(t, 2*time.Second, "Unsubscribe of the first subscriber", func() {
		if err := svc.Unsubscribe("reg-unsub-event", "a", first); err != nil {
			t.Errorf("Unsubscribe: %v", err)
		}
	})
}

func TestActionUnsubscribeLaterSubscriberDoesNotDeadlock(t *testing.T) {
	svc := startActionService(t, "reg-unsub-action")

	first, err := svc.Subscribe("reg-unsub-action", []string{"a"})
	assert.NilError(t, err)
	second, err := svc.Subscribe("reg-unsub-action", []string{"a"})
	assert.NilError(t, err)

	within(t, 2*time.Second, "Unsubscribe of the second subscriber", func() {
		if err := svc.Unsubscribe("reg-unsub-action", "a", second); err != nil {
			t.Errorf("Unsubscribe: %v", err)
		}
	})
	within(t, 2*time.Second, "Unsubscribe of the first subscriber", func() {
		if err := svc.Unsubscribe("reg-unsub-action", "a", first); err != nil {
			t.Errorf("Unsubscribe: %v", err)
		}
	})
}

// Subscribers come and go while events are published. Run with -race.
func TestEventBusConcurrentSubscribePublishUnsubscribe(t *testing.T) {
	const source = "reg-concurrent"
	svc := startEventService(t, source)

	within(t, 20*time.Second, "concurrent subscribe/publish/unsubscribe", func() {
		var wg sync.WaitGroup
		stop := make(chan struct{})

		for p := 0; p < 4; p++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for {
					select {
					case <-stop:
						return
					default:
						svc.Publish(model.Event{SourceID: source, Name: "a"})
						svc.Publish(model.Event{SourceID: source, Name: "b"})
					}
				}
			}()
		}

		var subs sync.WaitGroup
		for w := 0; w < 16; w++ {
			subs.Add(1)
			go func() {
				defer subs.Done()
				for i := 0; i < 50; i++ {
					ch, err := svc.Subscribe(source, []string{"a", "b"})
					if err != nil {
						t.Errorf("Subscribe: %v", err)
						return
					}
					for drained := false; !drained; {
						select {
						case <-ch:
						default:
							drained = true
						}
					}
					for _, name := range []string{"a", "b"} {
						if err := svc.Unsubscribe(source, name, ch); err != nil {
							t.Errorf("Unsubscribe(%s): %v", name, err)
						}
					}
				}
			}()
		}
		subs.Wait()
		close(stop)
		wg.Wait()
	})
}

// A burst of events from one publisher reaches a subscriber complete and in
// order. The old bus dropped any event published while its dispatcher was
// busy, and any event that arrived while the one-slot subscriber buffer was
// full.
func TestEventPublishBurstDeliversEveryEventInOrder(t *testing.T) {
	const (
		source = "reg-burst"
		total  = 200
	)
	svc := startEventService(t, source)

	ch, err := svc.Subscribe(source, []string{"a"})
	assert.NilError(t, err)

	got := make(chan []int, 1)
	go func() {
		var seqs []int
		for len(seqs) < total {
			select {
			case ev := <-ch:
				n, err := strconv.Atoi(ev.Properties["seq"])
				if err == nil {
					seqs = append(seqs, n)
				}
			case <-time.After(time.Second):
				got <- seqs
				return
			}
		}
		got <- seqs
	}()

	for i := 0; i < total; i++ {
		svc.Publish(model.Event{SourceID: source, Name: "a", Properties: map[string]string{"seq": strconv.Itoa(i)}})
	}

	seqs := <-got
	if len(seqs) != total {
		t.Fatalf("subscriber received %d of %d events", len(seqs), total)
	}
	for i, n := range seqs {
		if n != i {
			t.Fatalf("event %d arrived out of order: got seq %d", i, n)
		}
	}
}
