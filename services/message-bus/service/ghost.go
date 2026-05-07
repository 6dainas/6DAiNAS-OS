// Package service — SessionRegistry: ghost subscriber session tracker (v1.5.0 Sprint.25)
//
// Tracks which subscriber channels were created for each WebSocket session so
// that all channels can be removed atomically when the session disconnects.
// Without this, dead channels accumulate in subscriberChannels (ghost sessions)
// and continue to receive events until the next process restart.
//
// Usage:
//
//	reg := NewSessionRegistry()
//	sessionID := "ws-uuid-from-upgrade"
//
//	// On Subscribe():
//	reg.Track(sessionID, sourceID, eventName, ch)
//
//	// On WebSocket disconnect:
//	subs := reg.Flush(sessionID)
//	for _, sub := range subs {
//	    eventServiceWS.Unsubscribe(sub.SourceID, sub.Name, sub.Ch)
//	}
package service

import (
	"sync"

	"github.com/iampmpksamy/6dainas-os/services/message-bus/model"
)

// sessionSub holds the coordinates needed to call Unsubscribe.
type sessionSub struct {
	SourceID string
	Name     string
	Ch       chan model.Event
}

// SessionRegistry maps WebSocket session IDs to the subscriber channels they own.
// It is safe for concurrent use.
type SessionRegistry struct {
	mu       sync.Mutex
	sessions map[string][]sessionSub
}

// NewSessionRegistry creates an empty SessionRegistry.
func NewSessionRegistry() *SessionRegistry {
	return &SessionRegistry{
		sessions: make(map[string][]sessionSub),
	}
}

// Track registers a channel as belonging to sessionID.
// Call this immediately after EventServiceWS.Subscribe() returns a channel.
func (r *SessionRegistry) Track(sessionID, sourceID, eventName string, ch chan model.Event) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sessions[sessionID] = append(r.sessions[sessionID], sessionSub{
		SourceID: sourceID,
		Name:     eventName,
		Ch:       ch,
	})
}

// Flush removes and returns all subscriptions for sessionID.
// The caller must call EventServiceWS.Unsubscribe for each returned entry.
// Returns nil if the session was unknown.
func (r *SessionRegistry) Flush(sessionID string) []sessionSub {
	r.mu.Lock()
	defer r.mu.Unlock()

	subs, ok := r.sessions[sessionID]
	if !ok {
		return nil
	}
	delete(r.sessions, sessionID)
	return subs
}

// ActiveSessions returns the count of sessions currently tracked.
func (r *SessionRegistry) ActiveSessions() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.sessions)
}

// ActiveChannels returns the total number of subscriber channels tracked across all sessions.
func (r *SessionRegistry) ActiveChannels() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for _, subs := range r.sessions {
		n += len(subs)
	}
	return n
}
