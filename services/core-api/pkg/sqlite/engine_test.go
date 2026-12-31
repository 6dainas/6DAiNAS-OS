package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
)

// Tests of platform.MigrateSQLite and platform.BackupSQLite. They live here
// because pkg/platform has no SQLite driver.

func openSQL(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", path+connectionPragmas)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func execStep(version int, statement string) platform.Migration {
	return platform.Migration{Version: version, Name: statement, Up: func(tx *sql.Tx) error {
		_, err := tx.Exec(statement)
		return err
	}}
}

func wantVersion(t *testing.T, db *sql.DB, want int) {
	t.Helper()
	got, err := platform.SchemaVersion(context.Background(), db)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("schema version = %d, want %d", got, want)
	}
}

func TestMigrateRunsPendingStepsOnceAndKeepsACopy(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "test.db")
	db := openSQL(t, path)
	steps := []platform.Migration{
		execStep(1, "CREATE TABLE notes (body TEXT)"),
		execStep(2, "ALTER TABLE notes RENAME COLUMN body TO content"),
		execStep(3, "ALTER TABLE notes ADD COLUMN author TEXT"),
	}

	// A new database needs no copy.
	if err := platform.MigrateSQLite(ctx, db, path, steps[:1]); err != nil {
		t.Fatal(err)
	}
	wantVersion(t, db, 1)
	if old, _ := filepath.Glob(path + ".pre-v*"); len(old) != 0 {
		t.Errorf("copies of a new database: %v", old)
	}
	if _, err := db.Exec("INSERT INTO notes (body) VALUES ('hello')"); err != nil {
		t.Fatal(err)
	}

	// Running every step again and again applies only the pending one.
	for i := 0; i < 2; i++ {
		if err := platform.MigrateSQLite(ctx, db, path, steps[:2]); err != nil {
			t.Fatal(err)
		}
	}
	wantVersion(t, db, 2)
	var content string
	if err := db.QueryRow("SELECT content FROM notes").Scan(&content); err != nil || content != "hello" {
		t.Errorf("content = %q, %v; want the row from before the migration", content, err)
	}

	// The copy has the old schema, the last commit, and is private.
	fi, err := os.Stat(path + ".pre-v2")
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Errorf("copy mode = %v, want 0600", fi.Mode().Perm())
	}
	var body string
	if err := openSQL(t, path+".pre-v2").QueryRow("SELECT body FROM notes").Scan(&body); err != nil || body != "hello" {
		t.Errorf("copy: body = %q, %v", body, err)
	}

	if err := platform.MigrateSQLite(ctx, db, path, steps); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path + ".pre-v3"); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(path + ".pre-v2"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the older copy was not removed: %v", err)
	}
}

func TestFailedMigrationChangesNothing(t *testing.T) {
	ctx := context.Background()
	db := openSQL(t, filepath.Join(t.TempDir(), "test.db"))
	boom := errors.New("boom")
	steps := []platform.Migration{
		execStep(1, "CREATE TABLE notes (body TEXT)"),
		{Version: 2, Name: "half done", Up: func(tx *sql.Tx) error {
			if _, err := tx.Exec("DROP TABLE notes"); err != nil {
				return err
			}
			return boom
		}},
	}
	if err := platform.MigrateSQLite(ctx, db, "", steps); !errors.Is(err, boom) {
		t.Fatalf("err = %v, want boom", err)
	}
	wantVersion(t, db, 1)
	if _, err := db.Exec("INSERT INTO notes (body) VALUES ('still here')"); err != nil {
		t.Errorf("the failed migration was not rolled back: %v", err)
	}
}

func TestMigrateRefusesANewerDatabaseAndABadList(t *testing.T) {
	ctx := context.Background()
	db := openSQL(t, filepath.Join(t.TempDir(), "test.db"))
	steps := []platform.Migration{execStep(1, "CREATE TABLE a (x)"), execStep(2, "CREATE TABLE b (x)")}
	if err := platform.MigrateSQLite(ctx, db, "", steps); err != nil {
		t.Fatal(err)
	}
	if err := platform.MigrateSQLite(ctx, db, "", steps[:1]); !errors.Is(err, platform.ErrDatabaseTooNew) {
		t.Errorf("older release: err = %v, want ErrDatabaseTooNew", err)
	}
	if err := platform.MigrateSQLite(ctx, db, "", steps[1:]); err == nil {
		t.Error("a list that does not start at version 1 was accepted")
	}
}

// Two processes can open the same database at once, for example the service
// and its command line password reset.
func TestConcurrentMigrationsRunEachStepOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	steps := []platform.Migration{
		execStep(1, "CREATE TABLE counter (n)"),
		execStep(2, "INSERT INTO counter VALUES (1)"),
	}
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		db := openSQL(t, path)
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := platform.MigrateSQLite(context.Background(), db, "", steps); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	var n int
	if err := openSQL(t, path).QueryRow("SELECT COUNT(*) FROM counter").Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("step 2 ran %d times, want once", n)
	}
}

// cp would miss this commit: it is still in the write-ahead log.
func TestBackupSQLiteIncludesTheWriteAheadLog(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	path, dest := filepath.Join(dir, "live.db"), filepath.Join(dir, "it's a copy.db")
	db := openSQL(t, path)
	for _, s := range []string{"PRAGMA wal_autocheckpoint = 0", "CREATE TABLE notes (body TEXT)", "INSERT INTO notes VALUES ('recent')"} {
		if _, err := db.Exec(s); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(dest, []byte("an older copy"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := platform.BackupSQLite(ctx, db, dest); err != nil {
		t.Fatal(err)
	}
	var body string
	if err := openSQL(t, dest).QueryRow("SELECT body FROM notes").Scan(&body); err != nil || body != "recent" {
		t.Errorf("body = %q, %v", body, err)
	}
	if err := platform.BackupSQLite(ctx, db, filepath.Join(dir, "missing", "x.db")); err == nil {
		t.Error("a copy into a missing directory succeeded")
	}
	if left, _ := filepath.Glob(filepath.Join(dir, ".*.tmp-*")); len(left) != 0 {
		t.Errorf("temporary files left: %v", left)
	}
}
