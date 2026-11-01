package service

import (
	"errors"
	"sync"
	"sync/atomic"

	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"go.uber.org/zap"
)

// SubscriberQueueSize is how many messages a subscriber can fall behind
// before newer messages for it are dropped (and counted). Each subscriber
// receives its messages in publish order.
const SubscriberQueueSize = 256

// dropLogEvery limits drop warnings to the first drop and then one in every
// dropLogEvery drops for a subscriber, so a stuck client can't flood the log.
const dropLogEvery = 100

// ErrBusStopped is returned by Subscribe once the bus has shut down.
var ErrBusStopped = errors.New("message bus is shutting down")

// BusStats is a snapshot of a broker's state.
type BusStats struct {
	Subscribers int
	Dropped     uint64
}

// subscription is one subscriber: a single queue registered under one or
// more names of one source.
type subscription[T any] struct {
	ch       chan T
	sourceID string
	names    map[string]struct{}
	dropped  atomic.Uint64
}

// broker fans messages out to subscribers.
//
// It replaces the old fan-out (#30), which read the subscriber maps without
// a lock, could deadlock in Unsubscribe, let consumers close channels the
// dispatcher was still sending on, and silently dropped messages into
// one-slot buffers. Here:
//   - every map access holds mu; publishers hold the read lock, so publishes
//     run in parallel and never block (sends are non-blocking);
//   - the broker owns every channel and closes it only under the write lock,
//     after removing it, so a send can never hit a closed channel;
//   - each subscriber gets an ordered queue of SubscriberQueueSize messages;
//     a message is dropped only when that subscriber's queue is full, and
//     every drop is counted.
type broker[T any] struct {
	kind string // "event" or "action", for log messages

	mu     sync.RWMutex
	closed bool
	// sourceID -> name -> subscribers
	routes map[string]map[string]map[*subscription[T]]struct{}
	byChan map[<-chan T]*subscription[T]

	dropped atomic.Uint64
}

func newBroker[T any](kind string) *broker[T] {
	return &broker[T]{
		kind:   kind,
		routes: make(map[string]map[string]map[*subscription[T]]struct{}),
		byChan: make(map[<-chan T]*subscription[T]),
	}
}

// subscribe registers a new subscriber for names of sourceID.
func (b *broker[T]) subscribe(sourceID string, names []string) (<-chan T, error) {
	sub := &subscription[T]{
		ch:       make(chan T, SubscriberQueueSize),
		sourceID: sourceID,
		names:    make(map[string]struct{}, len(names)),
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	if b.closed {
		return nil, ErrBusStopped
	}

	source := b.routes[sourceID]
	if source == nil {
		source = make(map[string]map[*subscription[T]]struct{})
		b.routes[sourceID] = source
	}
	for _, name := range names {
		if source[name] == nil {
			source[name] = make(map[*subscription[T]]struct{})
		}
		source[name][sub] = struct{}{}
		sub.names[name] = struct{}{}
	}
	b.byChan[sub.ch] = sub
	return sub.ch, nil
}

// unsubscribe removes c from name. Once c has no names left it is closed,
// which ends the subscriber's receive loop. errNotFound is returned when c
// isn't subscribed to name (for example because the bus already stopped).
func (b *broker[T]) unsubscribe(sourceID, name string, c <-chan T, errNotFound error) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	sub, ok := b.byChan[c]
	if !ok || sub.sourceID != sourceID {
		return errNotFound
	}
	if _, ok := sub.names[name]; !ok {
		return errNotFound
	}

	delete(sub.names, name)
	if subs := b.routes[sourceID][name]; subs != nil {
		delete(subs, sub)
		if len(subs) == 0 {
			delete(b.routes[sourceID], name)
		}
	}
	if len(b.routes[sourceID]) == 0 {
		delete(b.routes, sourceID)
	}

	if len(sub.names) == 0 {
		delete(b.byChan, c)
		close(sub.ch)
	}
	return nil
}

// unsubscribeAll removes c from every name and closes it. It reports
// whether c was still subscribed.
func (b *broker[T]) unsubscribeAll(c <-chan T) bool {
	b.mu.Lock()
	defer b.mu.Unlock()

	sub, ok := b.byChan[c]
	if !ok {
		return false
	}
	for name := range sub.names {
		if subs := b.routes[sub.sourceID][name]; subs != nil {
			delete(subs, sub)
			if len(subs) == 0 {
				delete(b.routes[sub.sourceID], name)
			}
		}
	}
	if len(b.routes[sub.sourceID]) == 0 {
		delete(b.routes, sub.sourceID)
	}
	delete(b.byChan, c)
	close(sub.ch)
	return true
}

// publish queues msg for every subscriber of name on sourceID. It never
// blocks.
func (b *broker[T]) publish(sourceID, name string, msg T) {
	b.mu.RLock()
	defer b.mu.RUnlock()

	for sub := range b.routes[sourceID][name] {
		b.deliver(sub, msg)
	}
}

// broadcast queues msg for every subscriber once (used for heartbeats).
func (b *broker[T]) broadcast(msg T) {
	b.mu.RLock()
	defer b.mu.RUnlock()

	for _, sub := range b.byChan {
		b.deliver(sub, msg)
	}
}

// deliver must be called with at least the read lock held, which keeps
// sub.ch open for the duration of the send.
func (b *broker[T]) deliver(sub *subscription[T], msg T) {
	select {
	case sub.ch <- msg:
	default:
		n := sub.dropped.Add(1)
		b.dropped.Add(1)
		if n == 1 || n%dropLogEvery == 0 {
			logger.Error("message bus subscriber is not keeping up; dropping "+b.kind,
				zap.String("source_id", sub.sourceID),
				zap.Uint64("dropped_for_subscriber", n),
				zap.Int("queue_size", SubscriberQueueSize))
		}
	}
}

// close stops the broker: every subscriber channel is closed, and later
// subscribes fail. Safe to call more than once.
func (b *broker[T]) close() {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.closed {
		return
	}
	b.closed = true
	for c, sub := range b.byChan {
		close(sub.ch)
		delete(b.byChan, c)
	}
	b.routes = make(map[string]map[string]map[*subscription[T]]struct{})
}

func (b *broker[T]) stats() BusStats {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return BusStats{Subscribers: len(b.byChan), Dropped: b.dropped.Load()}
}
