package sqlite

import (
	"path/filepath"
	"testing"

	model2 "github.com/IceWhaleTech/CasaOS/service/model"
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

// rawDb opens <dir>/casaOS.db without GetDb, to set up an existing install.
func rawDb(t *testing.T, dir string, statements ...string) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(dir, "casaOS.db")), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range statements {
		if err := db.Exec(s).Error; err != nil {
			t.Fatal(err)
		}
	}
	if c, err := db.DB(); err == nil {
		_ = c.Close()
	}
}

// #53: every connection waits for locks and uses the write-ahead log.
func TestGetDbUsesWALAndBusyTimeout(t *testing.T) {
	db := openTestDb(t, t.TempDir())

	var mode string
	if err := db.Raw("PRAGMA journal_mode").Scan(&mode).Error; err != nil {
		t.Fatal(err)
	}
	if mode != "wal" {
		t.Errorf("journal_mode = %q, want wal", mode)
	}
	var timeout int
	if err := db.Raw("PRAGMA busy_timeout").Scan(&timeout).Error; err != nil {
		t.Fatal(err)
	}
	if timeout != 5000 {
		t.Errorf("busy_timeout = %d, want 5000", timeout)
	}
}

// An install from before the switch to WAL keeps its data, and the legacy
// tables, and only they, are dropped. Opening twice must work too.
func TestGetDbKeepsLiveDataAndDropsOnlyLegacyTables(t *testing.T) {
	dir := t.TempDir()
	rawDb(t, dir,
		"CREATE TABLE o_application (id integer)",
		"CREATE TABLE o_friend (id integer)",
		"CREATE TABLE o_person_download (id integer)",
		"CREATE TABLE o_person_down_record (id integer)",
		"CREATE TABLE o_shares (id integer primary key, anonymous numeric, path text, name text, updated integer, created integer)",
		"INSERT INTO o_shares (path, name) VALUES ('/DATA/Media', 'Media')",
		"CREATE TABLE unrelated_user_table (id integer)",
	)

	for i := 0; i < 2; i++ {
		db := openTestDb(t, dir)
		for _, table := range legacyTables {
			if db.Migrator().HasTable(table) {
				t.Errorf("open %d: legacy table %s still exists", i, table)
			}
		}
		if !db.Migrator().HasTable("unrelated_user_table") {
			t.Errorf("open %d: a table that is not on the legacy list was dropped", i)
		}
		var shares []model2.SharesDBModel
		if err := db.Find(&shares).Error; err != nil {
			t.Fatal(err)
		}
		if len(shares) != 1 || shares[0].Path != "/DATA/Media" {
			t.Errorf("open %d: shares = %+v, want the existing /DATA/Media share", i, shares)
		}
		if c, err := db.DB(); err == nil {
			_ = c.Close()
		}
		gdb = nil
	}
}

// The legacy list must never name a table the service still uses.
func TestLegacyTablesAreNotLiveTables(t *testing.T) {
	db := openTestDb(t, t.TempDir())
	live := map[string]bool{}
	for _, m := range []interface{}{&model2.AppNotify{}, &model2.SharesDBModel{}, &model2.ConnectionsDBModel{}, &model2.PeerDriveDBModel{}, &model2.RelyDBModel{}} {
		stmt := &gorm.Statement{DB: db}
		if err := stmt.Parse(m); err != nil {
			t.Fatal(err)
		}
		live[stmt.Schema.Table] = true
	}
	for _, table := range legacyTables {
		if live[table] {
			t.Errorf("legacy table %s is used by a current model", table)
		}
	}
}

// A schema that cannot be migrated must stop startup instead of being
// printed and ignored (#53).
func TestGetDbFailsWhenTheSchemaCannotBeMigrated(t *testing.T) {
	dir := t.TempDir()
	// o_notify exists as a view, so AutoMigrate's CREATE TABLE fails.
	rawDb(t, dir, "CREATE VIEW o_notify AS SELECT 1 AS id")
	gdb = nil
	t.Cleanup(func() { gdb = nil })
	if _, err := GetDb(dir); err == nil {
		t.Fatal("GetDb succeeded although the schema could not be migrated")
	}
	if gdb != nil {
		t.Error("a database that failed to migrate was cached for later callers")
	}
}
