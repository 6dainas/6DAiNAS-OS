// Package runtime — Event ID generation (v1.5.0 Sprint.25)
//
// Provides globally unique, time-ordered event identifiers and correlation IDs
// for the distributed consistency engine.
//
// Format: <13-hex-ms-timestamp>-<16-hex-random>
// Example: 018ffb2c3d7a-a1b2c3d4e5f607081234
//
// Properties:
//   - Globally unique: timestamp prefix + 8 random bytes = 2^64 collision space
//   - Time-ordered:    lexicographic sort approximates chronological order
//   - URL-safe:        hex only, no special characters
//   - Fast:            single rand.Read(8) + Printf, no UUID library needed
package runtime

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"
)

// NewEventID generates a globally unique, time-ordered event identifier.
// Safe for concurrent use — crypto/rand is goroutine-safe.
func NewEventID() string {
	b := make([]byte, 8)
	rand.Read(b) //nolint:errcheck
	return fmt.Sprintf("%013x-%s", time.Now().UnixMilli(), hex.EncodeToString(b))
}

// NewCorrelationID generates a correlation ID for grouping causally related events.
// Use the same CorrelationID for all events within one logical operation
// (e.g. an OTA transaction, a file-upload workflow).
func NewCorrelationID() string {
	b := make([]byte, 12)
	rand.Read(b) //nolint:errcheck
	return hex.EncodeToString(b)
}

// ExtractTimestamp parses the millisecond timestamp embedded in an EventID.
// Returns zero time if the ID is malformed.
func ExtractTimestamp(eventID string) time.Time {
	if len(eventID) < 13 {
		return time.Time{}
	}
	var ms int64
	if _, err := fmt.Sscanf(eventID[:13], "%x", &ms); err != nil {
		return time.Time{}
	}
	return time.UnixMilli(ms)
}
