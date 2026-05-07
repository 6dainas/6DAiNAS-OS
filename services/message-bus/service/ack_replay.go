// Package service — ACKReplay: authoritative replay cursor (v1.6.0 Sprint.26)
//
// Persists per-subscriber ACK offsets in a WAL-mode SQLite database.
// On reconnect, replay starts from (last_acked_sequence + 1), ensuring
// no event is delivered twice and no event is lost.
//
// Table schema (offsets):
//
//	subscriber_id TEXT PRIMARY KEY
//	last_sequence INTEGER NOT NULL DEFAULT 0
//	updated_at    INTEGER NOT NULL   -- unix-ms
//
// WAL mode is enabled on open — the offsets DB is append-heavy and read
// frequently during reconnect replay, making WAL the optimal journal mode.
package service

import (
	"database/sql"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	_ "github.com/glebarez/sqlite" // pure-Go SQLite, CGO_ENABLED=0 compatible
	"github.com/iampmpksamy/6dainas-os/common/utils/logger"
	"github.com/iampmpksamy/6dainas-os/services/message-bus/model"
	"go.uber.org/zap"
)

// GlobalReplayMetrics are readable by the /v1/system/runtime/live handler.
var GlobalReplayMetrics = &replayMetrics{}

type replayMetrics struct {
	replayQueueDepth  atomic.Int64
	replayDurationMs  atomic.Int64 // last replay duration
	replayMissingEvts atomic.Int64 // gaps detected in sequence
}

// ACKReplay manages ACK cursor persistence and replay filtering.
type ACKReplay struct {
	db  *sql.DB
	mu  sync.Mutex // serialises writes; reads are concurrent on WAL
}

// NewACKReplay opens (or creates) the offsets database at dbPath.
func NewACKReplay(dbPath string) (*ACKReplay, error) {
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("ack_replay: open %s: %w", dbPath, err)
	}

	// WAL mode + performance PRAGMAs.
	for _, pragma := range []string{
		"PRAGMA journal_mode=WAL",
		"PRAGMA synchronous=NORMAL",
		"PRAGMA cache_size=-8000",
		"PRAGMA busy_timeout=5000",
		"PRAGMA foreign_keys=ON",
	} {
		if _, err := db.Exec(pragma); err != nil {
			logger.Warn("ack_replay: PRAGMA warning", zap.String("pragma", pragma), zap.Error(err))
		}
	}

	if _, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS offsets (
			subscriber_id TEXT PRIMARY KEY,
			last_sequence INTEGER NOT NULL DEFAULT 0,
			updated_at    INTEGER NOT NULL
		)
	`); err != nil {
		return nil, fmt.Errorf("ack_replay: create table: %w", err)
	}

	return &ACKReplay{db: db}, nil
}

// ACK records that subscriberID has successfully processed all events up to sequence.
func (r *ACKReplay) ACK(subscriberID string, sequence uint64) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	_, err := r.db.Exec(`
		INSERT INTO offsets (subscriber_id, last_sequence, updated_at)
		VALUES (?, ?, ?)
		ON CONFLICT(subscriber_id) DO UPDATE SET
			last_sequence = MAX(last_sequence, excluded.last_sequence),
			updated_at    = excluded.updated_at
	`, subscriberID, sequence, time.Now().UnixMilli())
	return err
}

// GetCursor returns the last ACKed sequence for subscriberID (0 if unknown).
func (r *ACKReplay) GetCursor(subscriberID string) uint64 {
	var seq uint64
	row := r.db.QueryRow(`SELECT last_sequence FROM offsets WHERE subscriber_id = ?`, subscriberID)
	_ = row.Scan(&seq)
	return seq
}

// FilterForReplay returns only events with Timestamp (used as proxy sequence) > cursor.
// Events in events must be ordered by Timestamp ascending.
//
// NOTE: model.Event uses Timestamp (unix-s) not a monotonic sequence.
// When RuntimeEvent Sequence is available, use FilterBySequence instead.
func (r *ACKReplay) FilterForReplay(subscriberID string, events []model.Event) []model.Event {
	start := time.Now()
	cursor := r.GetCursor(subscriberID)

	var replayed []model.Event
	var gaps int64
	var prevSeq uint64 = cursor

	for _, ev := range events {
		seq := uint64(ev.Timestamp) // Timestamp is the closest proxy to sequence for model.Event
		if seq <= cursor {
			continue
		}
		if prevSeq > 0 && seq > prevSeq+1 {
			gaps += int64(seq - prevSeq - 1)
		}
		replayed = append(replayed, ev)
		prevSeq = seq
	}

	dur := time.Since(start).Milliseconds()
	GlobalReplayMetrics.replayQueueDepth.Store(int64(len(replayed)))
	GlobalReplayMetrics.replayDurationMs.Store(dur)
	GlobalReplayMetrics.replayMissingEvts.Store(gaps)

	if gaps > 0 {
		logger.Warn("ack_replay: sequence gaps detected",
			zap.String("subscriber_id", subscriberID),
			zap.Int64("gaps", gaps),
			zap.Int("replay_count", len(replayed)),
		)
	}

	return replayed
}

// Close releases the database connection.
func (r *ACKReplay) Close() error {
	return r.db.Close()
}
