// Package runtime — Module B: Global Runtime State Versioning (v1.4.0 Sprint.24)
//
// Provides a monotonic per-service version counter with:
//   - Atomic increment (lock-free per service slot)
//   - State hash (SHA-256 prefix for content equality)
//   - Full vector snapshot (all services at once)
//   - Conflict detection against a remote version vector
//   - JSON marshalling for /v1/system/runtime exposition
package runtime

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sync"
	"sync/atomic"
	"time"
)

// RuntimeVersion is the versioned state descriptor for one service.
type RuntimeVersion struct {
	ServiceID string    `json:"service_id"`
	Counter   uint64    `json:"counter"`
	Timestamp time.Time `json:"timestamp"`
	StateHash string    `json:"state_hash"` // 8-byte SHA256 prefix of state JSON
}

// Conflict describes a detected divergence between local and remote version vectors.
type Conflict struct {
	ServiceID  string        `json:"service_id"`
	LocalVer   uint64        `json:"local_version"`
	RemoteVer  uint64        `json:"remote_version"`
	DivergedBy time.Duration `json:"diverged_by_ms"`
}

// String implements fmt.Stringer for log output.
func (rv RuntimeVersion) String() string {
	return fmt.Sprintf("%s@v%d[%s]", rv.ServiceID, rv.Counter, rv.StateHash)
}

// ---- atomic slot --------------------------------------------------------

// atomicSlot is the lock-free storage for one service's version.
type atomicSlot struct {
	counter atomic.Uint64
	ts      atomic.Pointer[time.Time]
	hash    atomic.Pointer[string]
}

func newSlot() *atomicSlot {
	s := &atomicSlot{}
	now := time.Now()
	empty := ""
	s.ts.Store(&now)
	s.hash.Store(&empty)
	return s
}

func (s *atomicSlot) read(id string) RuntimeVersion {
	counter := s.counter.Load()
	ts := *s.ts.Load()
	hash := *s.hash.Load()
	return RuntimeVersion{ServiceID: id, Counter: counter, Timestamp: ts, StateHash: hash}
}

// ---- VersionStore --------------------------------------------------------

// VersionStore is the process-scoped global version registry.
// It is safe for concurrent use; per-service updates are lock-free.
type VersionStore struct {
	mu       sync.RWMutex
	slots    map[string]*atomicSlot
	epoch    time.Time
}

// global singleton.
var globalStore = &VersionStore{
	slots: make(map[string]*atomicSlot),
	epoch: time.Now(),
}

// Global returns the process-scoped VersionStore singleton.
func Global() *VersionStore { return globalStore }

// Register initialises a slot for serviceID.  Idempotent; safe to call multiple times.
func (s *VersionStore) Register(serviceID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.slots[serviceID]; !ok {
		s.slots[serviceID] = newSlot()
	}
}

// Bump atomically increments the counter for serviceID.
// stateJSON is an optional snapshot of the current service state;
// its SHA-256 prefix is stored for content-equality checks.
func (s *VersionStore) Bump(serviceID string, stateJSON []byte) RuntimeVersion {
	s.mu.RLock()
	slot, ok := s.slots[serviceID]
	s.mu.RUnlock()
	if !ok {
		s.Register(serviceID)
		return s.Bump(serviceID, stateJSON)
	}

	counter := slot.counter.Add(1)
	now := time.Now()
	slot.ts.Store(&now)

	hash := ""
	if len(stateJSON) > 0 {
		sum := sha256.Sum256(stateJSON)
		hash = hex.EncodeToString(sum[:8])
	}
	slot.hash.Store(&hash)

	return RuntimeVersion{
		ServiceID: serviceID,
		Counter:   counter,
		Timestamp: now,
		StateHash: hash,
	}
}

// Get returns the current RuntimeVersion for serviceID.
// Returns false if serviceID has not been registered.
func (s *VersionStore) Get(serviceID string) (RuntimeVersion, bool) {
	s.mu.RLock()
	slot, ok := s.slots[serviceID]
	s.mu.RUnlock()
	if !ok {
		return RuntimeVersion{}, false
	}
	return slot.read(serviceID), true
}

// Snapshot returns the complete version vector for all registered services.
// The map is a value copy; the caller may freely modify it.
func (s *VersionStore) Snapshot() map[string]RuntimeVersion {
	s.mu.RLock()
	ids := make([]string, 0, len(s.slots))
	for id := range s.slots {
		ids = append(ids, id)
	}
	s.mu.RUnlock()

	snap := make(map[string]RuntimeVersion, len(ids))
	for _, id := range ids {
		s.mu.RLock()
		slot := s.slots[id]
		s.mu.RUnlock()
		snap[id] = slot.read(id)
	}
	return snap
}

// DetectConflicts compares the local snapshot against a remote version vector
// (e.g. received from a peer node over the network).
// A conflict is raised whenever the remote counter exceeds the local counter
// for the same serviceID, indicating the remote has state we do not.
func (s *VersionStore) DetectConflicts(remote map[string]RuntimeVersion) []Conflict {
	local := s.Snapshot()
	var conflicts []Conflict
	for id, rem := range remote {
		loc, ok := local[id]
		if !ok || rem.Counter > loc.Counter {
			c := Conflict{ServiceID: id, RemoteVer: rem.Counter}
			if ok {
				c.LocalVer = loc.Counter
				d := rem.Timestamp.Sub(loc.Timestamp)
				if d < 0 {
					d = -d
				}
				c.DivergedBy = d
			}
			conflicts = append(conflicts, c)
		}
	}
	return conflicts
}

// CompareHash returns true if both versions carry identical, non-empty state hashes.
func CompareHash(a, b RuntimeVersion) bool {
	return a.StateHash != "" && b.StateHash != "" && a.StateHash == b.StateHash
}

// EpochSeconds returns seconds since the VersionStore was initialised.
func (s *VersionStore) EpochSeconds() float64 {
	return time.Since(s.epoch).Seconds()
}

// MarshalJSON serialises the full version store for API exposition.
func (s *VersionStore) MarshalJSON() ([]byte, error) {
	snap := s.Snapshot()
	type wireVer struct {
		ServiceID string `json:"service_id"`
		Counter   uint64 `json:"counter"`
		Timestamp string `json:"timestamp"`
		StateHash string `json:"state_hash"`
	}
	wires := make([]wireVer, 0, len(snap))
	for _, rv := range snap {
		wires = append(wires, wireVer{
			ServiceID: rv.ServiceID,
			Counter:   rv.Counter,
			Timestamp: rv.Timestamp.UTC().Format(time.RFC3339Nano),
			StateHash: rv.StateHash,
		})
	}
	return json.Marshal(map[string]interface{}{
		"epoch_started": s.epoch.UTC().Format(time.RFC3339),
		"epoch_seconds": s.EpochSeconds(),
		"services":      wires,
	})
}
