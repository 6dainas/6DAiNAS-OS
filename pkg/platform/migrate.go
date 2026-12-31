package platform

// Versioned database migrations (#53).
//
// The services used to run gorm's AutoMigrate at every start and kept no
// record of the schema a database file has. A change AutoMigrate cannot
// express (renaming or dropping a column, rewriting data) had no place to
// go. Each service now has an ordered list of numbered migrations, and the
// database records which of them it has had in schema_migrations.
//
// This file only needs database/sql, so pkg/platform stays free of a SQLite
// driver. The engine is tested in services/core-api/pkg/sqlite.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// ErrDatabaseTooNew means the database was last used by a newer release
// whose migrations this one does not know. Running against it could damage
// it, so the service must not start.
var ErrDatabaseTooNew = errors.New("the database was created by a newer version of 6DAiNAS OS")

// Migration is one step of a database schema. Once released, a migration is
// never edited, renumbered or removed: a schema change is a new migration.
type Migration struct {
	Version int // 1, 2, 3, ... without gaps
	Name    string
	// Up makes the change. It runs in a transaction that also records the
	// version, so a migration is applied completely or not at all.
	Up func(tx *sql.Tx) error
}

// MigrateSQLite applies the migrations db has not had yet, in order. path is
// the database file; before changing a database that already has a recorded
// version, a copy is kept next to it as <path>.pre-v<N> (N is the first
// version applied). Only the newest copy is kept. An empty path makes none.
//
// Two processes may call it on the same file at once (a service and its
// command line reset, for example): each migration still runs only once.
func MigrateSQLite(ctx context.Context, db *sql.DB, path string, migrations []Migration) error {
	for i, m := range migrations {
		if m.Version != i+1 {
			return fmt.Errorf("migration %q has version %d, want %d", m.Name, m.Version, i+1)
		}
	}
	if _, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version INTEGER PRIMARY KEY,
		name TEXT NOT NULL,
		applied_at INTEGER NOT NULL
	)`); err != nil {
		return fmt.Errorf("create schema_migrations: %w", err)
	}

	current, err := SchemaVersion(ctx, db)
	if err != nil {
		return err
	}
	if current > len(migrations) {
		return fmt.Errorf("%w: it has schema version %d, this version knows up to %d", ErrDatabaseTooNew, current, len(migrations))
	}
	if current == len(migrations) {
		return nil
	}

	if current > 0 && path != "" {
		backup := fmt.Sprintf("%s.pre-v%d", path, current+1)
		if err := BackupSQLite(ctx, db, backup); err != nil {
			return fmt.Errorf("copy the database before migrating it: %w", err)
		}
		old, _ := filepath.Glob(path + ".pre-v*")
		for _, f := range old {
			if f != backup {
				_ = os.Remove(f)
			}
		}
	}

	for _, m := range migrations[current:] {
		if err := applyMigration(ctx, db, m); err != nil {
			return fmt.Errorf("migration %d (%s): %w", m.Version, m.Name, err)
		}
	}
	return nil
}

// SchemaVersion returns the newest migration recorded in db, 0 if none.
func SchemaVersion(ctx context.Context, db *sql.DB) (int, error) {
	var version int
	if err := db.QueryRowContext(ctx, `SELECT COALESCE(MAX(version), 0) FROM schema_migrations`).Scan(&version); err != nil {
		return 0, fmt.Errorf("read schema version: %w", err)
	}
	return version, nil
}

func applyMigration(ctx context.Context, db *sql.DB, m Migration) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }() // no effect after Commit

	// The version is recorded first because this write takes the database
	// lock (and waits for it). If another process has applied the migration
	// in the meantime, the row is there and nothing is left to do.
	res, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO schema_migrations (version, name, applied_at) VALUES (?, ?, ?)`,
		m.Version, m.Name, time.Now().Unix())
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return nil
	}
	if err := m.Up(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// BackupSQLite writes a consistent copy of an open database to dest,
// including commits that are still in the write-ahead log, while other
// connections keep using it. Copying the file with cp does neither. The copy
// is readable by its owner only, and replaces dest once it is complete.
func BackupSQLite(ctx context.Context, db *sql.DB, dest string) (err error) {
	// VACUUM INTO accepts an existing file if it is empty. Creating it first
	// means the content is never in a file others can read.
	tmp, err := os.CreateTemp(filepath.Dir(dest), "."+filepath.Base(dest)+".tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer func() {
		if err != nil {
			_ = os.Remove(name)
		}
	}()
	if err = tmp.Close(); err != nil {
		return err
	}
	if _, err = db.ExecContext(ctx, `VACUUM INTO ?`, name); err != nil {
		return err
	}
	f, err := os.Open(name)
	if err != nil {
		return err
	}
	err = f.Sync()
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err = os.Rename(name, dest); err != nil {
		return err
	}
	return syncDir(filepath.Dir(dest))
}
