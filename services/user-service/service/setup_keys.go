package service

import (
	"crypto/rand"
	"encoding/hex"
	"sync"
	"time"
)

// SetupKeys hands out the one-time keys that let a browser create the first
// account on a new install. Keys expire, there is a cap on how many can be
// outstanding, and all of them are dropped once the first account exists.
type SetupKeys struct {
	mu   sync.Mutex
	keys map[string]time.Time // key -> expiry
	ttl  time.Duration
	max  int
	now  func() time.Time
}

// NewSetupKeys returns a registry whose keys live for ttl, keeping at most
// max outstanding keys (the oldest is dropped when the cap is reached).
func NewSetupKeys(ttl time.Duration, max int) *SetupKeys {
	return &SetupKeys{keys: map[string]time.Time{}, ttl: ttl, max: max, now: time.Now}
}

// Issue creates a new key.
func (s *SetupKeys) Issue() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	key := hex.EncodeToString(buf)

	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.now()
	s.pruneLocked(now)
	if len(s.keys) >= s.max {
		var oldestKey string
		var oldest time.Time
		for k, exp := range s.keys {
			if oldestKey == "" || exp.Before(oldest) {
				oldestKey, oldest = k, exp
			}
		}
		delete(s.keys, oldestKey)
	}
	s.keys[key] = now.Add(s.ttl)
	return key, nil
}

// Valid reports whether key was issued and has not expired or been cleared.
func (s *SetupKeys) Valid(key string) bool {
	if key == "" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	exp, ok := s.keys[key]
	return ok && s.now().Before(exp)
}

// Clear drops every outstanding key.
func (s *SetupKeys) Clear() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.keys = map[string]time.Time{}
}

// Len returns the number of outstanding, unexpired keys.
func (s *SetupKeys) Len() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneLocked(s.now())
	return len(s.keys)
}

func (s *SetupKeys) pruneLocked(now time.Time) {
	for k, exp := range s.keys {
		if !now.Before(exp) {
			delete(s.keys, k)
		}
	}
}

// RegisterKeys are the setup keys for first-account registration.
var RegisterKeys = NewSetupKeys(30*time.Minute, 64)

// RegistrationMu serialises account registration so the "no users yet"
// check and the account creation can't interleave between two requests.
var RegistrationMu sync.Mutex
