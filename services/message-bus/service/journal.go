// Package service — Module A: Persistent Event Journal (v2.5.0 Sprint.32)
//
// Provides durable, append-only event storage with:
//   - ACK tracking per subscriber
//   - Replay from arbitrary timestamp
//   - Unacknowledged event query (for reconnect replay)
//   - 24-hour retention with hourly cleanup
//   - Dead-letter queue (DLQ) for events that exceed MaxRetries
package service

import (
	"sync"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)


const journalMaxRetries = 5 // events exceeding this retry count are moved to DLQ

// JournalEntry is one persisted event in the durable event log.
type JournalEntry struct {
	ID          uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	EventName   string    `gorm:"index;not null"           json:"event_name"`
	SourceID    string    `gorm:"index"                    json:"source_id"`
	Properties  string    `gorm:"type:text"                json:"properties"` // JSON payload
	PublishedAt time.Time `gorm:"index;not null"           json:"published_at"`
	AckCount    int       `gorm:"default:0"                json:"ack_count"`
	RetryCount  int       `gorm:"default:0"                json:"retry_count"`
}

// ACKRecord tracks which subscribers acknowledged a given journal entry.
type ACKRecord struct {
	ID           uint      `gorm:"primaryKey;autoIncrement"`
	JournalID    uint      `gorm:"index;not null"`
	SubscriberID string    `gorm:"index;not null"`
	AckedAt      time.Time `gorm:"autoCreateTime"`
}

// DeadLetterEntry holds events that exceeded journalMaxRetries without being
// acknowledged. The DLQ is kept for forensic inspection and manual replay.
type DeadLetterEntry struct {
	ID          uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	EventName   string    `gorm:"index;not null"           json:"event_name"`
	SourceID    string    `gorm:"index"                    json:"source_id"`
	Properties  string    `gorm:"type:text"                json:"properties"`
	PublishedAt time.Time `gorm:"index;not null"           json:"published_at"`
	MovedAt     time.Time `gorm:"autoCreateTime"           json:"moved_at"`
	Reason      string    `gorm:"type:text"                json:"reason"`
}

// EventJournal is a thread-safe durable event log backed by SQLite.
type EventJournal struct {
	mu     sync.Mutex
	db     *gorm.DB
	maxAge time.Duration
}

// NewEventJournal opens (or creates) the journal at dbPath and starts
// the retention goroutine.  Call once at message-bus startup.
func NewEventJournal(dbPath string) (*EventJournal, error) {
	db, err := gorm.Open(sqlite.Open(dbPath), &gorm.Config{
		Logger: logger.Discard,
	})
	if err != nil {
		return nil, err
	}

	// WAL mode for concurrent readers alongside the single writer.
	sqlDB, _ := db.DB()
	for _, pragma := range []string{
		"PRAGMA journal_mode=WAL",
		"PRAGMA synchronous=NORMAL",
		"PRAGMA busy_timeout=5000",
	} {
		sqlDB.Exec(pragma) //nolint:errcheck
	}

	if err := db.AutoMigrate(&JournalEntry{}, &ACKRecord{}, &DeadLetterEntry{}); err != nil {
		return nil, err
	}

	j := &EventJournal{db: db, maxAge: 24 * time.Hour}
	go j.runRetention()
	return j, nil
}

// Append writes one event to the journal and returns its row ID.
// propertiesJSON is the raw JSON payload already serialised by the caller.
func (j *EventJournal) Append(eventName, sourceID, propertiesJSON string) (uint, error) {
	entry := JournalEntry{
		EventName:   eventName,
		SourceID:    sourceID,
		Properties:  propertiesJSON,
		PublishedAt: time.Now().UTC(),
	}
	if err := j.db.Create(&entry).Error; err != nil {
		return 0, err
	}
	return entry.ID, nil
}

// Replay returns all journal entries published after since, in ascending order.
func (j *EventJournal) Replay(since time.Time) ([]JournalEntry, error) {
	var entries []JournalEntry
	err := j.db.Where("published_at > ?", since).
		Order("published_at asc").
		Find(&entries).Error
	return entries, err
}

// ReplayEvent returns entries for a specific event name published after since.
func (j *EventJournal) ReplayEvent(eventName string, since time.Time) ([]JournalEntry, error) {
	var entries []JournalEntry
	err := j.db.Where("event_name = ? AND published_at > ?", eventName, since).
		Order("published_at asc").
		Find(&entries).Error
	return entries, err
}

// Acknowledge marks that subscriberID has processed journalID.
func (j *EventJournal) Acknowledge(journalID uint, subscriberID string) error {
	ack := ACKRecord{JournalID: journalID, SubscriberID: subscriberID}
	if err := j.db.Create(&ack).Error; err != nil {
		return err
	}
	return j.db.Model(&JournalEntry{}).
		Where("id = ?", journalID).
		UpdateColumn("ack_count", gorm.Expr("ack_count + 1")).Error
}

// Unacknowledged returns all entries since the given time that subscriberID
// has not yet acknowledged.  Used on WebSocket reconnect to replay missed events.
func (j *EventJournal) Unacknowledged(subscriberID string, since time.Time) ([]JournalEntry, error) {
	var entries []JournalEntry
	err := j.db.Raw(`
		SELECT je.* FROM journal_entries je
		LEFT JOIN ack_records ar
		       ON ar.journal_id = je.id
		      AND ar.subscriber_id = ?
		WHERE je.published_at > ?
		  AND ar.id IS NULL
		ORDER BY je.published_at ASC
	`, subscriberID, since).Scan(&entries).Error
	return entries, err
}

// IncrementRetry increments the retry counter for journalID.
// If the new count exceeds journalMaxRetries, the entry is automatically
// moved to the dead-letter queue with reason "max retries exceeded".
func (j *EventJournal) IncrementRetry(journalID uint) error {
	j.mu.Lock()
	defer j.mu.Unlock()

	if err := j.db.Model(&JournalEntry{}).Where("id = ?", journalID).
		UpdateColumn("retry_count", gorm.Expr("retry_count + 1")).Error; err != nil {
		return err
	}

	var entry JournalEntry
	if err := j.db.First(&entry, journalID).Error; err != nil {
		return err
	}
	if entry.RetryCount >= journalMaxRetries {
		return j.moveToDLQ(&entry, "max retries exceeded")
	}
	return nil
}

// moveToDLQ copies the entry into dead_letter_entries and deletes it from
// journal_entries + ack_records. Must be called with j.mu held.
func (j *EventJournal) moveToDLQ(entry *JournalEntry, reason string) error {
	dlq := DeadLetterEntry{
		EventName:   entry.EventName,
		SourceID:    entry.SourceID,
		Properties:  entry.Properties,
		PublishedAt: entry.PublishedAt,
		Reason:      reason,
	}
	if err := j.db.Create(&dlq).Error; err != nil {
		return err
	}
	j.db.Exec(`DELETE FROM ack_records WHERE journal_id = ?`, entry.ID)
	return j.db.Delete(&JournalEntry{}, entry.ID).Error
}

// DeadLetterQueue returns all dead-letter entries, most recent first.
func (j *EventJournal) DeadLetterQueue() ([]DeadLetterEntry, error) {
	var entries []DeadLetterEntry
	err := j.db.Order("moved_at desc").Find(&entries).Error
	return entries, err
}

// PurgeDLQ removes all dead-letter entries older than maxAge.
func (j *EventJournal) PurgeDLQ(maxAge time.Duration) error {
	cutoff := time.Now().Add(-maxAge)
	return j.db.Where("moved_at < ?", cutoff).Delete(&DeadLetterEntry{}).Error
}

// Stats returns basic journal health numbers.
func (j *EventJournal) Stats() map[string]interface{} {
	var total, acked, dlq int64
	j.db.Model(&JournalEntry{}).Count(&total)
	j.db.Model(&ACKRecord{}).Count(&acked)
	j.db.Model(&DeadLetterEntry{}).Count(&dlq)
	return map[string]interface{}{
		"total_entries":    total,
		"total_acks":       acked,
		"dlq_entries":      dlq,
		"max_age_hours":    j.maxAge.Hours(),
		"max_retries":      journalMaxRetries,
	}
}

// runRetention deletes entries (and their ACKs) older than maxAge.
// Runs every hour in the background.
func (j *EventJournal) runRetention() {
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for range ticker.C {
		cutoff := time.Now().Add(-j.maxAge)
		// Delete ACKs first (foreign-key order).
		j.db.Exec(`DELETE FROM ack_records WHERE journal_id IN
			(SELECT id FROM journal_entries WHERE published_at < ?)`, cutoff)
		j.db.Where("published_at < ?", cutoff).Delete(&JournalEntry{})
	}
}
