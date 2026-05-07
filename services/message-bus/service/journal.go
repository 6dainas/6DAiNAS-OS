// Package service — Module A: Persistent Event Journal (v1.4.0 Sprint.24)
//
// Provides durable, append-only event storage with:
//   - ACK tracking per subscriber
//   - Replay from arbitrary timestamp
//   - Unacknowledged event query (for reconnect replay)
//   - 24-hour retention with hourly cleanup
package service

import (
	"sync"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// JournalEntry is one persisted event in the durable event log.
type JournalEntry struct {
	ID          uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	EventName   string    `gorm:"index;not null"           json:"event_name"`
	SourceID    string    `gorm:"index"                    json:"source_id"`
	Properties  string    `gorm:"type:text"                json:"properties"` // JSON payload
	PublishedAt time.Time `gorm:"index;not null"           json:"published_at"`
	AckCount    int       `gorm:"default:0"                json:"ack_count"`
}

// ACKRecord tracks which subscribers acknowledged a given journal entry.
type ACKRecord struct {
	ID           uint      `gorm:"primaryKey;autoIncrement"`
	JournalID    uint      `gorm:"index;not null"`
	SubscriberID string    `gorm:"index;not null"`
	AckedAt      time.Time `gorm:"autoCreateTime"`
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

	if err := db.AutoMigrate(&JournalEntry{}, &ACKRecord{}); err != nil {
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

// Stats returns basic journal health numbers.
func (j *EventJournal) Stats() map[string]interface{} {
	var total, acked int64
	j.db.Model(&JournalEntry{}).Count(&total)
	j.db.Model(&ACKRecord{}).Count(&acked)
	return map[string]interface{}{
		"total_entries": total,
		"total_acks":    acked,
		"max_age_hours": j.maxAge.Hours(),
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
