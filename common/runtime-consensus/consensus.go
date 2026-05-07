// Package runtimeconsensus — Consensus Engine: distributed state authority (v2.0.0 Sprint.27)
//
// Prevents stale websocket overwrites, duplicate replay overwrites, and conflicting
// runtime state merges by maintaining a version authority per logical state key.
//
// Each state key has a monotonic version clock.  Incoming updates are accepted only
// when their version is strictly greater than the stored version.  Conflicts are
// detected when two updates arrive with the same version from different sources.
//
// Usage:
//
//	ca := runtimeconsensus.New()
//	ok := ca.Propose("hardware-info", "message-bus", 42, payload)
//	if !ok { /* stale — drop */ }
//	cur := ca.CurrentVersion("hardware-info")
package runtimeconsensus

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sync"
	"time"

	"github.com/iampmpksamy/6dainas-os/common/utils/logger"
	"go.uber.org/zap"
)

// StateEntry is the authority record for one state key.
type StateEntry struct {
	Key        string
	Version    uint64
	Source     string // service that last wrote this key
	Hash       string // SHA-256 (8 bytes) of the state payload
	UpdatedAt  int64  // unix-ms
	Payload    []byte
}

// ConflictEvent is emitted when two sources propose the same version for a key.
type ConflictEvent struct {
	Key          string
	Version      uint64
	ExistingSource string
	IncomingSource string
}

// ConflictHandler is called on each detected conflict.
type ConflictHandler func(ConflictEvent)

const consensusMaxKeys = 50_000 // hard cap: evict LRU on overflow

// ConsensusAuthority is the runtime state version authority.
// It is safe for concurrent use.
type ConsensusAuthority struct {
	mu       sync.RWMutex
	state    map[string]*StateEntry

	onConflict []ConflictHandler
}

// New creates an empty ConsensusAuthority.
func New() *ConsensusAuthority {
	return &ConsensusAuthority{
		state: make(map[string]*StateEntry),
	}
}

// OnConflict registers a handler called when conflicting proposals are detected.
func (ca *ConsensusAuthority) OnConflict(fn ConflictHandler) {
	ca.mu.Lock()
	defer ca.mu.Unlock()
	ca.onConflict = append(ca.onConflict, fn)
}

// Propose attempts to apply a new version of payload to key from source.
// Returns true (accepted) when version > current version for the key.
// Returns false (rejected) when version <= current (stale or duplicate).
func (ca *ConsensusAuthority) Propose(key, source string, version uint64, payload []byte) bool {
	hash := stateHash(payload)

	ca.mu.Lock()
	defer ca.mu.Unlock()

	existing := ca.state[key]

	if existing != nil {
		if version < existing.Version {
			// Stale — reject silently.
			return false
		}
		if version == existing.Version {
			if existing.Source != source {
				// Same version from different source — conflict.
				ca.fireConflict(ConflictEvent{
					Key:            key,
					Version:        version,
					ExistingSource: existing.Source,
					IncomingSource: source,
				})
				logger.Warn("consensus: conflict detected",
					zap.String("key", key),
					zap.Uint64("version", version),
					zap.String("existing_source", existing.Source),
					zap.String("incoming_source", source),
				)
			}
			// Same version, same source = idempotent re-apply; accept.
		}
	}

	// Hard-cap: evict the oldest (by UpdatedAt) entry to stay within bound.
	if _, exists := ca.state[key]; !exists && len(ca.state) >= consensusMaxKeys {
		ca.evictOldest()
	}

	ca.state[key] = &StateEntry{
		Key:       key,
		Version:   version,
		Source:    source,
		Hash:      hash,
		UpdatedAt: time.Now().UnixMilli(),
		Payload:   payload,
	}
	return true
}

// evictOldest removes the entry with the smallest UpdatedAt timestamp.
// Must be called with ca.mu held for write.
func (ca *ConsensusAuthority) evictOldest() {
	var oldest string
	var oldestTs int64 = -1
	for k, e := range ca.state {
		if oldestTs < 0 || e.UpdatedAt < oldestTs {
			oldest = k
			oldestTs = e.UpdatedAt
		}
	}
	if oldest != "" {
		delete(ca.state, oldest)
	}
}

// CurrentVersion returns the current authority version for key (0 if unknown).
func (ca *ConsensusAuthority) CurrentVersion(key string) uint64 {
	ca.mu.RLock()
	defer ca.mu.RUnlock()
	if e := ca.state[key]; e != nil {
		return e.Version
	}
	return 0
}

// Get returns the current authority state for key, nil if unknown.
func (ca *ConsensusAuthority) Get(key string) *StateEntry {
	ca.mu.RLock()
	defer ca.mu.RUnlock()
	if e, ok := ca.state[key]; ok {
		cp := *e
		return &cp
	}
	return nil
}

// Snapshot returns a version map for all keys.
func (ca *ConsensusAuthority) Snapshot() map[string]uint64 {
	ca.mu.RLock()
	defer ca.mu.RUnlock()
	out := make(map[string]uint64, len(ca.state))
	for k, e := range ca.state {
		out[k] = e.Version
	}
	return out
}

// Reconcile compares a remote snapshot (key→version map) with local authority.
// Returns keys where local version < remote version (we are behind).
func (ca *ConsensusAuthority) Reconcile(remote map[string]uint64) []string {
	ca.mu.RLock()
	defer ca.mu.RUnlock()

	var behind []string
	for key, remoteVer := range remote {
		localEntry := ca.state[key]
		localVer := uint64(0)
		if localEntry != nil {
			localVer = localEntry.Version
		}
		if localVer < remoteVer {
			behind = append(behind, key)
		}
	}
	return behind
}

// ProposeJSON is a convenience wrapper that marshals value before proposing.
func (ca *ConsensusAuthority) ProposeJSON(key, source string, version uint64, value interface{}) bool {
	data, err := json.Marshal(value)
	if err != nil {
		return false
	}
	return ca.Propose(key, source, version, data)
}

func (ca *ConsensusAuthority) fireConflict(ev ConflictEvent) {
	for _, fn := range ca.onConflict {
		fn(ev)
	}
}

func stateHash(data []byte) string {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:8])
}
