// Package oauthstate issues the one-time values that tie a cloud-drive OAuth
// callback to a sign-in started by a logged-in user (#21).
//
// The callback (/v1/recover/<driver>/<state>) is opened by the provider's
// redirect in a pop-up, so it can't carry the user's Authorization header.
// Instead, the authenticated driver list hands out a random state for each
// driver, the state travels through the OAuth relay as part of the
// redirect path, and the callback accepts it once. A request without a
// state that was issued here, for that driver, recently, is refused before
// any code is exchanged or storage mounted.
package oauthstate

import (
	"crypto/rand"
	"encoding/hex"
	"sync"
	"time"
)

const (
	// DefaultTTL is how long a state stays valid: enough to sign in at
	// the provider, short enough that a leaked one is soon useless.
	DefaultTTL = 30 * time.Minute
	// DefaultMaxPending bounds the number of outstanding states.
	DefaultMaxPending = 64

	stateBytes = 16
)

type pending struct {
	driver  string
	userID  string
	expires time.Time
	issued  time.Time
}

// Store holds the outstanding states. The zero value is not usable; call
// NewStore.
type Store struct {
	mu         sync.Mutex
	pending    map[string]pending
	ttl        time.Duration
	maxPending int
	now        func() time.Time
}

// NewStore returns a store whose states expire after ttl, keeping at most
// maxPending of them (the oldest are dropped first).
func NewStore(ttl time.Duration, maxPending int) *Store {
	return &Store{
		pending:    map[string]pending{},
		ttl:        ttl,
		maxPending: maxPending,
		now:        time.Now,
	}
}

// Default is the store used by the API.
var Default = NewStore(DefaultTTL, DefaultMaxPending)

// Issue returns a new state for driver, recorded as requested by userID.
// The state is 32 lowercase hex characters, safe in a URL path.
func (s *Store) Issue(driver, userID string) (string, error) {
	buf := make([]byte, stateBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	state := hex.EncodeToString(buf)

	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	s.pruneLocked(now)
	for len(s.pending) >= s.maxPending {
		s.dropOldestLocked()
	}
	s.pending[state] = pending{driver: driver, userID: userID, expires: now.Add(s.ttl), issued: now}
	return state, nil
}

// Consume reports whether state was issued for driver and hasn't expired
// or been used, and returns the user who requested it. A state can be
// consumed once; a state presented for the wrong driver is discarded too.
func (s *Store) Consume(driver, state string) (userID string, ok bool) {
	if len(state) != stateBytes*2 {
		return "", false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	p, found := s.pending[state]
	if !found {
		return "", false
	}
	delete(s.pending, state)
	if p.driver != driver || !s.now().Before(p.expires) {
		return "", false
	}
	return p.userID, true
}

func (s *Store) pruneLocked(now time.Time) {
	for state, p := range s.pending {
		if !now.Before(p.expires) {
			delete(s.pending, state)
		}
	}
}

func (s *Store) dropOldestLocked() {
	var oldest string
	var oldestAt time.Time
	for state, p := range s.pending {
		if oldest == "" || p.issued.Before(oldestAt) {
			oldest, oldestAt = state, p.issued
		}
	}
	delete(s.pending, oldest)
}
