// Package db — Module E: SQLite WAL + Write Queue (v1.4.0 Sprint.24)
//
// Provides:
//   - EnableWAL: configures SQLite WAL mode + recommended PRAGMAs
//   - WriteQueue: single-writer goroutine that serialises all mutations,
//     eliminating SQLITE_BUSY under concurrent writes
//   - Checkpoint: manual WAL checkpoint (useful before backup or shutdown)
package db

import (
	"fmt"
	"sync"

	"gorm.io/gorm"
)

// ---- WAL configuration --------------------------------------------------

// WALConfig holds the PRAGMA values applied by EnableWAL.
// All values are safe for a single-node NAS workload.
var WALConfig = []string{
	"PRAGMA journal_mode=WAL",
	// NORMAL is crash-safe with WAL; FULL/EXTRA add unnecessary fsync latency.
	"PRAGMA synchronous=NORMAL",
	// 32 MB page cache reduces I/O on repeated reads.
	"PRAGMA cache_size=-32000",
	// Keep temp tables in memory.
	"PRAGMA temp_store=MEMORY",
	// 128 MB memory-mapped I/O for large sequential scans.
	"PRAGMA mmap_size=134217728",
	// Wait up to 5 s instead of returning SQLITE_BUSY immediately.
	"PRAGMA busy_timeout=5000",
	// Checkpoint every 1000 WAL pages (~4 MB at default page_size=4096).
	"PRAGMA wal_autocheckpoint=1000",
	// Foreign-key enforcement ON.
	"PRAGMA foreign_keys=ON",
}

// EnableWAL applies WALConfig to a GORM DB.
// Must be called immediately after db.Open() and before any queries.
func EnableWAL(db *gorm.DB) error {
	sqlDB, err := db.DB()
	if err != nil {
		return fmt.Errorf("db.DB(): %w", err)
	}
	for _, pragma := range WALConfig {
		if _, err := sqlDB.Exec(pragma); err != nil {
			return fmt.Errorf("%s: %w", pragma, err)
		}
	}
	return nil
}

// Checkpoint triggers a WAL checkpoint with TRUNCATE mode.
// This resets the WAL file size to zero, reducing disk usage.
// Call before a backup snapshot or graceful shutdown.
func Checkpoint(db *gorm.DB) error {
	sqlDB, err := db.DB()
	if err != nil {
		return err
	}
	_, err = sqlDB.Exec("PRAGMA wal_checkpoint(TRUNCATE)")
	return err
}

// ---- Write Queue ---------------------------------------------------------

// WriteResult is the completion signal for one queued write.
type WriteResult struct {
	Err error
}

// writeRequest is one pending mutation.
type writeRequest struct {
	fn     func(db *gorm.DB) error
	result chan<- error
}

// WriteQueue serialises all database write operations through a single goroutine,
// preventing SQLITE_BUSY errors that occur when multiple goroutines attempt
// concurrent writes to the same SQLite file.
//
// Usage:
//
//	wq := db.NewWriteQueue(gormDB, 128)
//	err := wq.Submit(func(tx *gorm.DB) error {
//	    return tx.Create(&myModel).Error
//	})
type WriteQueue struct {
	db    *gorm.DB
	queue chan writeRequest
	once  sync.Once
}

// NewWriteQueue creates a serialised write queue backed by gormDB.
// depth is the maximum number of pending writes before Submit blocks
// (recommended: 64–256 depending on burst write patterns).
func NewWriteQueue(gormDB *gorm.DB, depth int) *WriteQueue {
	if depth <= 0 {
		depth = 128
	}
	wq := &WriteQueue{
		db:    gormDB,
		queue: make(chan writeRequest, depth),
	}
	wq.once.Do(func() { go wq.run() })
	return wq
}

// run is the single writer goroutine.  It executes each queued fn inside
// a GORM transaction; if fn returns an error the transaction is rolled back.
func (wq *WriteQueue) run() {
	for req := range wq.queue {
		req.result <- wq.db.Transaction(req.fn)
	}
}

// Submit enqueues a write operation and blocks until it completes.
// fn receives a *gorm.DB transaction context; return nil to commit, non-nil to rollback.
func (wq *WriteQueue) Submit(fn func(tx *gorm.DB) error) error {
	result := make(chan error, 1)
	wq.queue <- writeRequest{fn: fn, result: result}
	return <-result
}

// SubmitAsync enqueues a write operation and returns immediately.
// The returned channel receives the error (or nil) when the write completes.
func (wq *WriteQueue) SubmitAsync(fn func(tx *gorm.DB) error) <-chan error {
	result := make(chan error, 1)
	wq.queue <- writeRequest{fn: fn, result: result}
	return result
}

// Depth returns the current number of pending write requests.
func (wq *WriteQueue) Depth() int {
	return len(wq.queue)
}
