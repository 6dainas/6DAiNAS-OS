// Package runtime — Sequencer: per-source sequence gap detector (v1.5.0 Sprint.25)
//
// Tracks the highest seen sequence number per SourceNode and reports
// duplicates and gaps on each incoming event. A gap indicates a lost or
// out-of-order event that operators may wish to replay from the EventJournal.
//
// Usage:
//
//	seq := runtime.NewSequencer()
//	result := seq.Accept("message-bus", event.Sequence)
//	if result.Duplicate { /* drop */ }
//	if result.Gap       { /* log gap, optionally trigger replay */ }
package runtime

import (
	"sync"
)

// AcceptResult describes how a (sourceNode, sequence) pair was classified.
type AcceptResult struct {
	// Duplicate is true if this sequence was already seen for the source.
	Duplicate bool
	// Gap is true if sequence > last+1, indicating at least one lost event.
	Gap bool
	// Missing is the count of sequence numbers that were skipped (0 when Gap is false).
	Missing uint64
}

// Sequencer tracks per-source monotonic sequence numbers.
// It is safe for concurrent use.
type Sequencer struct {
	mu   sync.Mutex
	last map[string]uint64 // sourceNode → last accepted sequence
}

// NewSequencer creates an empty Sequencer.
func NewSequencer() *Sequencer {
	return &Sequencer{
		last: make(map[string]uint64),
	}
}

// Accept records sequence for sourceNode and classifies the event.
// Sequence numbers must be positive (SeqGen starts at 1).
func (s *Sequencer) Accept(sourceNode string, sequence uint64) AcceptResult {
	s.mu.Lock()
	defer s.mu.Unlock()

	prev, known := s.last[sourceNode]

	if !known {
		// First event from this source — always accepted.
		s.last[sourceNode] = sequence
		return AcceptResult{}
	}

	if sequence <= prev {
		return AcceptResult{Duplicate: true}
	}

	var missing uint64
	if sequence > prev+1 {
		missing = sequence - prev - 1
	}

	s.last[sourceNode] = sequence
	return AcceptResult{Gap: missing > 0, Missing: missing}
}

// LastSequence returns the highest accepted sequence for sourceNode (0 if unknown).
func (s *Sequencer) LastSequence(sourceNode string) uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.last[sourceNode]
}

// KnownSources returns all source nodes seen so far.
func (s *Sequencer) KnownSources() []string {
	s.mu.Lock()
	defer s.mu.Unlock()

	out := make([]string, 0, len(s.last))
	for k := range s.last {
		out = append(out, k)
	}
	return out
}

// Reset removes all state for sourceNode (useful for testing or reconnect scenarios).
func (s *Sequencer) Reset(sourceNode string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.last, sourceNode)
}
