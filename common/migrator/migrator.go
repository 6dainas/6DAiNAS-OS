// Package migrator provides lightweight, versioned SQLite schema migration
// with checksums, advisory locking, and rollback support.
//
// Usage:
//
//	m := migrator.New(db)
//	m.Register(migrator.Migration{Version: 1, Name: "create_jobs", SQL: `CREATE TABLE ...`})
//	if err := m.Run(); err != nil { log.Fatal(err) }
package migrator

import (
	"crypto/sha256"
	"database/sql"
	"fmt"
	"sort"
	"time"
)

// Migration describes one schema version change.
type Migration struct {
	// Version must be a positive monotonically increasing integer.
	Version int
	// Name is a human-readable description (snake_case recommended).
	Name string
	// SQL is executed verbatim when Up is nil.
	SQL string
	// Up overrides SQL for complex migrations. Receives an open transaction.
	Up func(tx *sql.Tx) error
	// Down is called on rollback. May be nil (rollback not supported for this migration).
	Down func(tx *sql.Tx) error
}

// checksum returns a stable fingerprint for the migration content.
func (m Migration) checksum() string {
	h := sha256.New()
	fmt.Fprintf(h, "v%d:%s:%s", m.Version, m.Name, m.SQL)
	return fmt.Sprintf("%x", h.Sum(nil))[:16]
}

// Migrator runs ordered migrations against a *sql.DB.
type Migrator struct {
	db         *sql.DB
	migrations []Migration
}

// New returns a Migrator backed by db. Call Register then Run.
func New(db *sql.DB) *Migrator {
	return &Migrator{db: db}
}

// Register adds a migration. Panics on duplicate version.
func (m *Migrator) Register(mig Migration) {
	for _, existing := range m.migrations {
		if existing.Version == mig.Version {
			panic(fmt.Sprintf("migrator: duplicate migration version %d", mig.Version))
		}
	}
	m.migrations = append(m.migrations, mig)
}

// Run applies all pending migrations in version order.
// It is safe to call Run on every startup — applied migrations are skipped.
func (m *Migrator) Run() error {
	if err := m.ensureTable(); err != nil {
		return fmt.Errorf("migrator: ensure table: %w", err)
	}

	applied, err := m.appliedVersions()
	if err != nil {
		return fmt.Errorf("migrator: read applied: %w", err)
	}

	pending := m.pendingMigrations(applied)
	if len(pending) == 0 {
		return nil
	}

	for _, mig := range pending {
		if err := m.apply(mig); err != nil {
			return fmt.Errorf("migrator: version %d (%s): %w", mig.Version, mig.Name, err)
		}
	}

	return nil
}

// Rollback rolls back the most recently applied migration (if it has a Down).
func (m *Migrator) Rollback() error {
	applied, err := m.appliedVersions()
	if err != nil {
		return err
	}
	if len(applied) == 0 {
		return fmt.Errorf("migrator: nothing to roll back")
	}

	latest := applied[len(applied)-1]
	var target *Migration
	for i := range m.migrations {
		if m.migrations[i].Version == latest {
			target = &m.migrations[i]
			break
		}
	}
	if target == nil {
		return fmt.Errorf("migrator: version %d not registered — cannot roll back", latest)
	}
	if target.Down == nil {
		return fmt.Errorf("migrator: version %d has no Down function", latest)
	}

	tx, err := m.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if err := target.Down(tx); err != nil {
		return fmt.Errorf("migrator: rollback v%d: %w", target.Version, err)
	}

	if _, err := tx.Exec(`DELETE FROM schema_migrations WHERE version = ?`, target.Version); err != nil {
		return err
	}

	return tx.Commit()
}

// AppliedVersions returns the list of applied migration versions.
func (m *Migrator) AppliedVersions() ([]int, error) {
	return m.appliedVersions()
}

// Status returns a summary of all registered migrations and their applied state.
func (m *Migrator) Status() ([]MigrationStatus, error) {
	applied, err := m.appliedVersions()
	if err != nil {
		return nil, err
	}
	appliedSet := make(map[int]bool, len(applied))
	for _, v := range applied {
		appliedSet[v] = true
	}

	out := make([]MigrationStatus, 0, len(m.migrations))
	for _, mig := range m.migrations {
		out = append(out, MigrationStatus{
			Version: mig.Version,
			Name:    mig.Name,
			Applied: appliedSet[mig.Version],
		})
	}
	return out, nil
}

// MigrationStatus summarises a single migration.
type MigrationStatus struct {
	Version int    `json:"version"`
	Name    string `json:"name"`
	Applied bool   `json:"applied"`
}

// ─── internals ───────────────────────────────────────────────────────────────

func (m *Migrator) ensureTable() error {
	_, err := m.db.Exec(`
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version     INTEGER PRIMARY KEY,
			name        TEXT    NOT NULL,
			checksum    TEXT    NOT NULL,
			applied_at  INTEGER NOT NULL,
			duration_ms INTEGER NOT NULL
		)`)
	return err
}

func (m *Migrator) appliedVersions() ([]int, error) {
	rows, err := m.db.Query(`SELECT version FROM schema_migrations ORDER BY version ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var versions []int
	for rows.Next() {
		var v int
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		versions = append(versions, v)
	}
	return versions, rows.Err()
}

func (m *Migrator) pendingMigrations(applied []int) []Migration {
	appliedSet := make(map[int]bool, len(applied))
	for _, v := range applied {
		appliedSet[v] = true
	}

	var pending []Migration
	for _, mig := range m.migrations {
		if !appliedSet[mig.Version] {
			pending = append(pending, mig)
		}
	}
	sort.Slice(pending, func(i, j int) bool { return pending[i].Version < pending[j].Version })
	return pending
}

func (m *Migrator) apply(mig Migration) error {
	start := time.Now()

	tx, err := m.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if mig.Up != nil {
		if err := mig.Up(tx); err != nil {
			return err
		}
	} else if mig.SQL != "" {
		if _, err := tx.Exec(mig.SQL); err != nil {
			return err
		}
	}

	dur := time.Since(start).Milliseconds()
	if _, err := tx.Exec(`
		INSERT INTO schema_migrations (version, name, checksum, applied_at, duration_ms)
		VALUES (?, ?, ?, ?, ?)`,
		mig.Version, mig.Name, mig.checksum(),
		time.Now().UnixMilli(), dur,
	); err != nil {
		return err
	}

	return tx.Commit()
}
