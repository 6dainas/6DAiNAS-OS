// Package runtime — RuntimeEvent: canonical distributed event envelope (v1.5.0 Sprint.25)
//
// RuntimeEvent replaces raw map-based event passing across all 6DAiNAS-OS services.
// Every event carries a globally unique EventID, a per-source monotonic Sequence,
// and an optional CorrelationID that groups causally related events.
//
// Usage:
//
//	gen := runtime.NewSeqGen("message-bus")
//	ev  := gen.Next("message-bus:heartbeat", nil)
//	// ev.EventID  → "018ffb2c3d7a-a1b2c3d4e5f60708"
//	// ev.Sequence → 1, 2, 3, … (never reused within process lifetime)
package runtime

import (
	"sync/atomic"
	"time"
)

// RuntimeEvent is the canonical event envelope for all 6DAiNAS-OS inter-service events.
// It is wire-compatible with the existing model.Event (UUID ↔ EventID).
type RuntimeEvent struct {
	// EventID is a globally unique, time-ordered identifier.
	// Format: <13-hex-ms>-<16-hex-random>  (see eventid.go).
	EventID string `json:"event_id"`

	// CorrelationID groups causally related events (e.g. all events from one OTA run).
	// Empty string if the event is uncorrelated.
	CorrelationID string `json:"correlation_id,omitempty"`

	// SourceNode identifies the originating service instance.
	// Convention: service slug, e.g. "message-bus", "main", "gateway".
	SourceNode string `json:"source_node"`

	// Sequence is a per-SourceNode monotonic counter.
	// Never decreasing within a process lifetime.
	// A gap in sequence numbers indicates a lost event.
	Sequence uint64 `json:"sequence"`

	// Timestamp is Unix milliseconds (UTC) at the moment of creation.
	Timestamp int64 `json:"timestamp"`

	// Type is the event classification: "<sourceID>:<eventName>".
	// Example: "message-bus:heartbeat", "local-storage:disk:changed"
	Type string `json:"type"`

	// Data carries the event payload.
	// Values must be JSON-serialisable primitives, arrays, or nested maps.
	Data map[string]interface{} `json:"data,omitempty"`
}

// SeqGen is a per-service, per-process monotonic sequence generator.
// It is safe for concurrent use.
type SeqGen struct {
	counter atomic.Uint64
	nodeID  string
}

// NewSeqGen creates a SeqGen for the given service node ID.
// nodeID should match the service slug used in event SourceNode fields.
func NewSeqGen(nodeID string) *SeqGen {
	return &SeqGen{nodeID: nodeID}
}

// Next creates the next RuntimeEvent for this node.
// eventType should follow the "<sourceID>:<name>" convention.
// data may be nil for events with no payload (e.g. heartbeat).
func (s *SeqGen) Next(eventType string, data map[string]interface{}) RuntimeEvent {
	return RuntimeEvent{
		EventID:    NewEventID(),
		SourceNode: s.nodeID,
		Sequence:   s.counter.Add(1),
		Timestamp:  time.Now().UnixMilli(),
		Type:       eventType,
		Data:       data,
	}
}

// NextWithCorrelation creates the next RuntimeEvent tagged with a CorrelationID.
// Use this for all events within a single logical operation.
func (s *SeqGen) NextWithCorrelation(eventType, correlationID string, data map[string]interface{}) RuntimeEvent {
	ev := s.Next(eventType, data)
	ev.CorrelationID = correlationID
	return ev
}

// NodeID returns the service identifier this generator belongs to.
func (s *SeqGen) NodeID() string { return s.nodeID }

// Counter returns the current sequence counter value (last sequence emitted).
func (s *SeqGen) Counter() uint64 { return s.counter.Load() }
