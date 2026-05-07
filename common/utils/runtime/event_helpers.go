// Package runtime — Event helpers: validation, enrichment, tracing (v1.6.0 Sprint.26)
//
// Extends RuntimeEvent with:
//   - ValidateRuntimeEvent — field-level contract enforcement
//   - Enrich              — sets defaults (CorrelationID = EventID when no parent)
//   - TracingFields       — structured key/value pairs for log correlation
//   - MarshalEvent /
//     UnmarshalEvent      — encoding/json wrappers with validation
package runtime

import (
	"encoding/json"
	"errors"
	"strings"
)

// Sentinel validation errors — callers can use errors.Is() for field-specific handling.
var (
	ErrMissingEventID    = errors.New("RuntimeEvent: EventID is required")
	ErrMissingSourceNode = errors.New("RuntimeEvent: SourceNode is required")
	ErrMissingType       = errors.New("RuntimeEvent: Type is required")
	ErrMissingTimestamp  = errors.New("RuntimeEvent: Timestamp must be > 0")
	ErrMissingSequence   = errors.New("RuntimeEvent: Sequence must be > 0")
	ErrInvalidTypeFormat = errors.New("RuntimeEvent: Type must follow '<source>:<name>' convention")
)

// ValidateRuntimeEvent enforces the RuntimeEvent contract.
// Returns the first validation error found, or nil.
func ValidateRuntimeEvent(ev RuntimeEvent) error {
	if ev.EventID == "" {
		return ErrMissingEventID
	}
	if ev.SourceNode == "" {
		return ErrMissingSourceNode
	}
	if ev.Type == "" {
		return ErrMissingType
	}
	if ev.Timestamp <= 0 {
		return ErrMissingTimestamp
	}
	if ev.Sequence == 0 {
		return ErrMissingSequence
	}
	if !strings.Contains(ev.Type, ":") {
		return ErrInvalidTypeFormat
	}
	return nil
}

// Enrich sets default fields on ev when they are not already populated:
//   - If CorrelationID is empty, it is set to EventID (self-correlation).
//   - If EventID is empty (e.g. manually constructed), a new ID is generated.
//
// Call Enrich after manually building a RuntimeEvent, before publishing.
func Enrich(ev *RuntimeEvent) {
	if ev.EventID == "" {
		ev.EventID = NewEventID()
	}
	if ev.CorrelationID == "" {
		ev.CorrelationID = ev.EventID
	}
}

// EnrichChild propagates the parent CorrelationID into child.
// This links causally related events across service boundaries.
func EnrichChild(child *RuntimeEvent, parentCorrelationID string) {
	Enrich(child)
	if parentCorrelationID != "" {
		child.CorrelationID = parentCorrelationID
	}
}

// TracingFields returns a flat key/value slice for structured logging.
// Compatible with zap.String, logrus.Fields, or any k/v logger.
//
//	logger.With(TracingFields(ev)...).Info("event dispatched")
func TracingFields(ev RuntimeEvent) []interface{} {
	return []interface{}{
		"event_id", ev.EventID,
		"correlation_id", ev.CorrelationID,
		"source_node", ev.SourceNode,
		"sequence", ev.Sequence,
		"type", ev.Type,
	}
}

// MarshalEvent serialises ev to JSON, returning an error if validation fails first.
func MarshalEvent(ev RuntimeEvent) ([]byte, error) {
	if err := ValidateRuntimeEvent(ev); err != nil {
		return nil, err
	}
	return json.Marshal(ev)
}

// UnmarshalEvent deserialises data into a RuntimeEvent and validates it.
func UnmarshalEvent(data []byte) (RuntimeEvent, error) {
	var ev RuntimeEvent
	if err := json.Unmarshal(data, &ev); err != nil {
		return RuntimeEvent{}, err
	}
	if err := ValidateRuntimeEvent(ev); err != nil {
		return RuntimeEvent{}, err
	}
	return ev, nil
}

// SourceFromType extracts the source portion of a Type string.
// "message-bus:heartbeat" → "message-bus", "".
func SourceFromType(eventType string) string {
	if idx := strings.Index(eventType, ":"); idx > 0 {
		return eventType[:idx]
	}
	return ""
}

// NameFromType extracts the event-name portion of a Type string.
// "message-bus:heartbeat" → "heartbeat".
func NameFromType(eventType string) string {
	if idx := strings.Index(eventType, ":"); idx >= 0 && idx+1 < len(eventType) {
		return eventType[idx+1:]
	}
	return eventType
}
