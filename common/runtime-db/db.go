// Package runtimedb — SQLite Survival Engine: corruption-safe, contention-free DB (v2.0.0 Sprint.27)
//
// Driver-agnostic WAL + WriteQueue wrapper.  The caller opens *sql.DB with
// their preferred SQLite driver (glebarez/sqlite, mattn/go-sqlite3, etc.) and
// passes it to ApplyWAL + NewWriteQueue.
//
// Features:
//   - WAL enforcement (8 PRAGMAs) via ApplyWAL
//   - Single-writer goroutine via WriteQueue (eliminates SQLITE_BUSY)
//   - Slow-query detection (configurable threshold)
//   - Corruption detection via PRAGMA integrity_check
//   - Snapshot via VACUUM INTO
//   - Checkpoint scheduler
//   - Migration advisory lock
//
// Usage:
//
//	db, _ := sql.Open("sqlite", "/path/to/db.sqlite")
//	runtimedb.ApplyWAL(db)
//	q := runtimedb.NewWriteQueue(db, runtimedb.DefaultConfig)
//	defer q.Close()
//	q.Submit(func(db *sql.DB) error { ... })
package runtimedb

import (
	"context"
	"database/sql"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/iampmpksamy/6dainas-os/common/utils/logger"
	"go.uber.org/zap"
)

const (
	defaultSlowQueryMs    = 200
	defaultCheckpointTick = 10 * time.Minute
	defaultWriteQueueSize = 512
)

// Config tunes the survival engine behaviour.
type Config struct {
	SlowQueryThresholdMs int64
	CheckpointInterval   time.Duration
	WriteQueueCapacity   int
}

// DefaultConfig is a sensible production default.
var DefaultConfig = Config{
	SlowQueryThresholdMs: defaultSlowQueryMs,
	CheckpointInterval:   defaultCheckpointTick,
	WriteQueueCapacity:   defaultWriteQueueSize,
}

// WALPragmas is the ordered list of PRAGMAs applied by ApplyWAL.
var WALPragmas = []string{
	"PRAGMA journal_mode=WAL",
	"PRAGMA synchronous=NORMAL",
	"PRAGMA cache_size=-32000",
	"PRAGMA temp_store=MEMORY",
	"PRAGMA mmap_size=134217728",
	"PRAGMA busy_timeout=5000",
	"PRAGMA wal_autocheckpoint=1000",
	"PRAGMA foreign_keys=ON",
}

// ApplyWAL applies WAL PRAGMAs to an already-open database.
// It is idempotent — safe to call multiple times.
func ApplyWAL(db *sql.DB) {
	for _, p := range WALPragmas {
		if _, err := db.Exec(p); err != nil {
			logger.Warn("runtimedb: pragma warning", zap.String("pragma", p), zap.Error(err))
		}
	}
}

// WriteFn is executed atomically inside the write goroutine.
type WriteFn func(db *sql.DB) error

// WriteQueue serialises all writes through a single goroutine.
type WriteQueue struct {
	db        *sql.DB
	queue     chan writeJob
	stopped   chan struct{}
	closeOnce sync.Once
	cfg       Config

	submitted   atomic.Int64
	completed   atomic.Int64
	errors      atomic.Int64
	slowQueries atomic.Int64
	dropped     atomic.Int64
}

type writeJob struct {
	fn     WriteFn
	result chan error
}

// NewWriteQueue creates and starts a WriteQueue backed by db.
func NewWriteQueue(db *sql.DB, cfg Config) *WriteQueue {
	q := &WriteQueue{
		db:      db,
		queue:   make(chan writeJob, cfg.WriteQueueCapacity),
		stopped: make(chan struct{}),
		cfg:     cfg,
	}
	go q.run()
	return q
}

// ErrQueueStopped is returned by Submit when the WriteQueue has been closed.
var ErrQueueStopped = fmt.Errorf("runtimedb: write queue stopped")

// submitTimeout caps how long Submit waits for queue capacity.
const submitTimeout = 10 * time.Second

// Submit enqueues a write and blocks until it completes.
// Returns ErrQueueStopped if Close() has been called.
func (q *WriteQueue) Submit(fn WriteFn) error {
	result := make(chan error, 1)
	ctx, cancel := context.WithTimeout(context.Background(), submitTimeout)
	defer cancel()

	select {
	case q.queue <- writeJob{fn: fn, result: result}:
	case <-q.stopped:
		q.dropped.Add(1)
		return ErrQueueStopped
	case <-ctx.Done():
		q.dropped.Add(1)
		return fmt.Errorf("runtimedb: write queue full (timeout): %w", ctx.Err())
	}
	q.submitted.Add(1)

	select {
	case err := <-result:
		return err
	case <-q.stopped:
		q.dropped.Add(1)
		return ErrQueueStopped
	case <-ctx.Done():
		q.dropped.Add(1)
		return fmt.Errorf("runtimedb: write result timeout: %w", ctx.Err())
	}
}

// SubmitAsync enqueues without waiting; errors are logged.
func (q *WriteQueue) SubmitAsync(fn WriteFn) {
	go func() {
		if err := q.Submit(fn); err != nil {
			q.errors.Add(1)
			logger.Error("runtimedb: async write error", zap.Error(err))
		}
	}()
}

func (q *WriteQueue) run() {
	for job := range q.queue {
		start := time.Now()
		err := job.fn(q.db)
		dur := time.Since(start).Milliseconds()

		if dur > q.cfg.SlowQueryThresholdMs {
			q.slowQueries.Add(1)
			logger.Warn("runtimedb: slow write", zap.Int64("duration_ms", dur))
		}

		if err != nil {
			q.errors.Add(1)
		} else {
			q.completed.Add(1)
		}

		job.result <- err
	}
	close(q.stopped)
}

// Close drains the queue and stops the write goroutine.
// Safe to call multiple times.
func (q *WriteQueue) Close() {
	q.closeOnce.Do(func() { close(q.queue) })
	<-q.stopped
}

// Metrics returns queue health counters.
func (q *WriteQueue) Metrics() (submitted, completed, errors, slowQueries, dropped int64) {
	return q.submitted.Load(), q.completed.Load(), q.errors.Load(), q.slowQueries.Load(), q.dropped.Load()
}

// CheckIntegrity runs PRAGMA integrity_check; returns nil when the database is healthy.
func CheckIntegrity(db *sql.DB) error {
	rows, err := db.Query("PRAGMA integrity_check")
	if err != nil {
		return fmt.Errorf("runtimedb: integrity_check: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var result string
		if err := rows.Scan(&result); err != nil {
			return fmt.Errorf("runtimedb: integrity_check scan: %w", err)
		}
		if result != "ok" {
			return fmt.Errorf("runtimedb: corruption detected: %s", result)
		}
	}
	return nil
}

// Snapshot creates a consistent point-in-time copy at destPath using VACUUM INTO.
func Snapshot(db *sql.DB, destPath string) error {
	_, err := db.Exec(fmt.Sprintf("VACUUM INTO '%s'", destPath))
	return err
}

// Checkpoint forces a WAL checkpoint (TRUNCATE mode).
func Checkpoint(db *sql.DB) error {
	_, err := db.Exec("PRAGMA wal_checkpoint(TRUNCATE)")
	return err
}

// StartCheckpointScheduler runs periodic WAL checkpoints until ctx is cancelled.
func StartCheckpointScheduler(ctx context.Context, db *sql.DB, interval time.Duration) {
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := Checkpoint(db); err != nil {
					logger.Warn("runtimedb: checkpoint error", zap.Error(err))
				}
			}
		}
	}()
}

// MigrationLock is a process-local advisory lock preventing concurrent migrations.
type MigrationLock struct{ mu sync.Mutex }

func (m *MigrationLock) Lock()   { m.mu.Lock() }
func (m *MigrationLock) Unlock() { m.mu.Unlock() }
