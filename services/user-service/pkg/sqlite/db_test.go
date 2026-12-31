package sqlite

import (
	"path/filepath"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func openTestDb(t *testing.T, dir string) *gorm.DB {
	t.Helper()
	gdb = nil
	db, err := GetDb(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if c, err := db.DB(); err == nil {
			_ = c.Close()
		}
		gdb = nil
	})
	return db
}

// #53: every connection waits for locks and uses the write-ahead log.
func TestGetDbUsesWALAndBusyTimeout(t *testing.T) {
	openTestDb(t, t.TempDir())

	var mode string
	if err := gdb.Raw("PRAGMA journal_mode").Scan(&mode).Error; err != nil {
		t.Fatal(err)
	}
	if mode != "wal" {
		t.Errorf("journal_mode = %q, want wal", mode)
	}
	var timeout int
	if err := gdb.Raw("PRAGMA busy_timeout").Scan(&timeout).Error; err != nil {
		t.Fatal(err)
	}
	if timeout != 5000 {
		t.Errorf("busy_timeout = %d, want 5000", timeout)
	}
}

// A schema that cannot be migrated must stop startup instead of being
// printed and ignored (#53).
func TestGetDbFailsWhenTheSchemaCannotBeMigrated(t *testing.T) {
	dir := t.TempDir()
	// o_users exists as a view, so AutoMigrate's CREATE TABLE fails.
	raw, err := gorm.Open(sqlite.Open(filepath.Join(dir, "user.db")), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := raw.Exec("CREATE VIEW o_users AS SELECT 1 AS id").Error; err != nil {
		t.Fatal(err)
	}
	if c, err := raw.DB(); err == nil {
		_ = c.Close()
	}
	gdb = nil
	t.Cleanup(func() { gdb = nil })
	if _, err := GetDb(dir); err == nil {
		t.Fatal("GetDb succeeded although the schema could not be migrated")
	}
	if gdb != nil {
		t.Error("a database that failed to migrate was cached for later callers")
	}
}
