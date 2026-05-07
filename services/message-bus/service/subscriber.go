// Package service — SubscriberOwnership: idempotent reconnect model (v1.6.0 Sprint.26)
//
// Ensures each (SessionID, SourceID, Name) triple maps to exactly one live
// subscriber channel.  On WebSocket reconnect with the same SessionID, any
// stale channels from the previous connection are force-removed before the
// new channel is registered.
//
// Stale subscriber cleanup:
//   - A subscriber is "stale" when LastHeartbeat has not been refreshed within
//     heartbeatExpiry (default 60 s).
//   - The cleanup goroutine runs every 30 s.
package service

import (
	"sync"
	"sync/atomic"
	"time"

	"github.com/iampmpksamy/6dainas-os/common/utils/logger"
	"github.com/iampmpksamy/6dainas-os/services/message-bus/model"
	"go.uber.org/zap"
)

const (
	heartbeatExpiry     = 60 * time.Second
	staleCleanupInterval = 30 * time.Second
)

// Subscriber represents a single active WebSocket subscriber.
type Subscriber struct {
	SubscriberID  string         // globally unique ID for this subscriber slot
	ConnectionID  string         // current underlying TCP/WS connection identifier
	SessionID     string         // browser/client session identifier (stable across reconnects)
	SourceID      string         // event SourceID this sub listens on
	EventName     string         // event Name this sub listens on
	LastHeartbeat int64          // unix-ms of last heartbeat ACK from client
	Ch            chan model.Event
}

// TouchHeartbeat refreshes the last-heartbeat timestamp.
func (s *Subscriber) TouchHeartbeat() {
	atomic.StoreInt64(&s.LastHeartbeat, time.Now().UnixMilli())
}

// IsStale returns true when the subscriber has not acked a heartbeat within expiry.
func (s *Subscriber) IsStale() bool {
	last := atomic.LoadInt64(&s.LastHeartbeat)
	if last == 0 {
		return false // never received heartbeat yet — grace period
	}
	return time.Since(time.UnixMilli(last)) > heartbeatExpiry
}

// OwnershipRegistry maintains the canonical subscriber set with ownership enforcement.
// It is safe for concurrent use.
type OwnershipRegistry struct {
	mu   sync.Mutex
	subs map[string]*Subscriber // key: sessionID+":"+sourceID+":"+name

	// Global metrics
	activeCount atomic.Int64
	staleRemoved atomic.Int64
}

// NewOwnershipRegistry creates an empty registry and starts the stale-cleanup loop.
func NewOwnershipRegistry(stop <-chan struct{}) *OwnershipRegistry {
	r := &OwnershipRegistry{
		subs: make(map[string]*Subscriber),
	}
	go r.runStaleCleanup(stop)
	return r
}

func ownershipKey(sessionID, sourceID, name string) string {
	return sessionID + "\x00" + sourceID + "\x00" + name
}

// Claim registers a new subscriber for (sessionID, sourceID, name).
// If a previous subscriber exists for the same triple, it is returned so the
// caller can call Unsubscribe on it before the new channel goes live.
// This enforces the idempotent-reconnect contract.
func (r *OwnershipRegistry) Claim(sub *Subscriber) (evicted *Subscriber) {
	key := ownershipKey(sub.SessionID, sub.SourceID, sub.EventName)
	sub.TouchHeartbeat()

	r.mu.Lock()
	defer r.mu.Unlock()

	if old, ok := r.subs[key]; ok {
		evicted = old
		r.activeCount.Add(-1)
		logger.Info("subscriber replaced — stale connection evicted",
			zap.String("session_id", sub.SessionID),
			zap.String("old_conn", old.ConnectionID),
			zap.String("new_conn", sub.ConnectionID),
		)
	}

	r.subs[key] = sub
	r.activeCount.Add(1)
	return evicted
}

// Release removes the subscriber registered for (sessionID, sourceID, name).
// No-op if no matching entry exists.
func (r *OwnershipRegistry) Release(sessionID, sourceID, name string) {
	key := ownershipKey(sessionID, sourceID, name)

	r.mu.Lock()
	defer r.mu.Unlock()

	if _, ok := r.subs[key]; ok {
		delete(r.subs, key)
		r.activeCount.Add(-1)
	}
}

// ReleaseSession removes all subscribers belonging to sessionID.
// Returns the list of channels that were evicted (caller should drain/close them).
func (r *OwnershipRegistry) ReleaseSession(sessionID string) []chan model.Event {
	r.mu.Lock()
	defer r.mu.Unlock()

	var evicted []chan model.Event
	prefix := sessionID + "\x00"
	for key, sub := range r.subs {
		if len(key) > len(prefix) && key[:len(prefix)] == prefix {
			evicted = append(evicted, sub.Ch)
			delete(r.subs, key)
			r.activeCount.Add(-1)
		}
	}
	return evicted
}

// HeartbeatSession refreshes the heartbeat timestamp for all subs in the session.
func (r *OwnershipRegistry) HeartbeatSession(sessionID string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	prefix := sessionID + "\x00"
	for key, sub := range r.subs {
		if len(key) > len(prefix) && key[:len(prefix)] == prefix {
			sub.TouchHeartbeat()
		}
	}
}

// ActiveCount returns the total number of live subscribers.
func (r *OwnershipRegistry) ActiveCount() int64 { return r.activeCount.Load() }

// StaleRemovedTotal returns the cumulative count of stale subscribers evicted.
func (r *OwnershipRegistry) StaleRemovedTotal() int64 { return r.staleRemoved.Load() }

func (r *OwnershipRegistry) runStaleCleanup(stop <-chan struct{}) {
	ticker := time.NewTicker(staleCleanupInterval)
	defer ticker.Stop()

	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			r.evictStale()
		}
	}
}

func (r *OwnershipRegistry) evictStale() {
	r.mu.Lock()
	defer r.mu.Unlock()

	var removed int64
	for key, sub := range r.subs {
		if sub.IsStale() {
			logger.Warn("stale subscriber evicted",
				zap.String("session_id", sub.SessionID),
				zap.String("source_id", sub.SourceID),
				zap.String("name", sub.EventName),
				zap.Int64("last_heartbeat_ms", atomic.LoadInt64(&sub.LastHeartbeat)),
			)
			delete(r.subs, key)
			r.activeCount.Add(-1)
			removed++
		}
	}
	r.staleRemoved.Add(removed)
}
