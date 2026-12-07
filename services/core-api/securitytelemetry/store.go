package securitytelemetry

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	_ "github.com/glebarez/go-sqlite"
)

const eventStoreSchemaVersion = 1

type eventStore struct {
	db              *sql.DB
	path            string
	retention       time.Duration
	maxObservations int
	maxBytes        int64
	maintenanceMu   sync.Mutex
	insertCount     int
	lastMaintenance time.Time
	overBudget      bool
}

type fileCheckpoint struct {
	Inode  uint64
	Offset int64
}

func openEventStore(cfg Config) (*eventStore, error) {
	if cfg.DatabasePath == "" {
		return nil, errors.New("security telemetry database path is empty")
	}
	if err := os.MkdirAll(filepath.Dir(cfg.DatabasePath), 0o700); err != nil {
		return nil, fmt.Errorf("create security database directory: %w", err)
	}
	if info, err := os.Lstat(cfg.DatabasePath); err == nil {
		if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			return nil, errors.New("security telemetry database must be a regular file")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("inspect security database: %w", err)
	} else {
		file, createErr := os.OpenFile(cfg.DatabasePath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if createErr != nil {
			return nil, fmt.Errorf("create security database: %w", createErr)
		}
		if closeErr := file.Close(); closeErr != nil {
			return nil, fmt.Errorf("close new security database: %w", closeErr)
		}
	}
	if err := os.Chmod(cfg.DatabasePath, 0o600); err != nil {
		return nil, fmt.Errorf("secure security database permissions: %w", err)
	}

	db, err := sql.Open("sqlite", "file:"+cfg.DatabasePath)
	if err != nil {
		return nil, fmt.Errorf("open security database: %w", err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	store := &eventStore{
		db: db, path: cfg.DatabasePath, retention: time.Duration(cfg.RetentionHours) * time.Hour,
		maxObservations: cfg.MaxObservations, maxBytes: cfg.MaxDatabaseBytes,
	}
	if err := store.initialize(); err != nil {
		db.Close()
		return nil, err
	}
	if err := store.maintain(time.Now().UTC(), true); err != nil {
		db.Close()
		return nil, err
	}
	return store, nil
}

func (s *eventStore) initialize() error {
	statements := []string{
		`PRAGMA journal_mode=WAL`,
		`PRAGMA synchronous=NORMAL`,
		`PRAGMA busy_timeout=5000`,
		`PRAGMA foreign_keys=ON`,
		// Retention is a privacy boundary, not only a query filter. Overwrite
		// deleted cells before their pages enter SQLite's freelist so expired
		// source metadata is not recoverable from the database file.
		`PRAGMA secure_delete=ON`,
		`CREATE TABLE IF NOT EXISTS observations (
			id TEXT PRIMARY KEY,
			dedupe_key TEXT NOT NULL UNIQUE,
			observed_at INTEGER NOT NULL,
			sensor TEXT NOT NULL CHECK(sensor IN ('suricata','fail2ban')),
			severity TEXT NOT NULL CHECK(severity IN ('critical','high','medium','low')),
			category TEXT NOT NULL,
			action TEXT NOT NULL CHECK(action IN ('observed','blocked')),
			source_label TEXT NOT NULL,
			source_key TEXT NOT NULL,
			country_code TEXT NOT NULL DEFAULT '',
			country TEXT NOT NULL DEFAULT '',
			region TEXT NOT NULL DEFAULT '',
			city TEXT NOT NULL DEFAULT '',
			latitude REAL,
			longitude REAL,
			accuracy_radius_km REAL,
			target_service TEXT NOT NULL DEFAULT '',
			target_port INTEGER NOT NULL DEFAULT 0,
			target_protocol TEXT NOT NULL DEFAULT '',
			count INTEGER NOT NULL DEFAULT 1 CHECK(count > 0),
			evidence TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS observations_time_idx ON observations(observed_at DESC)`,
		`CREATE INDEX IF NOT EXISTS observations_filter_idx ON observations(sensor, severity, observed_at DESC)`,
		`CREATE TABLE IF NOT EXISTS ingested_events (
			event_key TEXT PRIMARY KEY,
			observed_at INTEGER NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS ingested_events_time_idx ON ingested_events(observed_at ASC)`,
		`CREATE TABLE IF NOT EXISTS collector_checkpoints (
			collector TEXT PRIMARY KEY,
			inode INTEGER NOT NULL,
			offset INTEGER NOT NULL CHECK(offset >= 0),
			updated_at INTEGER NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS collector_cursors (
			collector TEXT PRIMARY KEY,
			cursor TEXT NOT NULL,
			updated_at INTEGER NOT NULL
		)`,
	}
	for _, statement := range statements {
		if _, err := s.db.Exec(statement); err != nil {
			return fmt.Errorf("initialize security database: %w", err)
		}
	}
	return s.migrateObservationSemantics()
}

// migrateObservationSemantics repairs rows written by the initial beta
// producer. That producer shifted every Suricata priority up one UI severity
// and GeoIP-enriched locally assigned public IPv6 sources. Raw addresses are
// intentionally never retained, so the only safe repair for old Suricata
// locations is to clear them; future inbound observations are enriched using
// the corrected local-network exclusion.
func (s *eventStore) migrateObservationSemantics() error {
	var version int
	if err := s.db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		return fmt.Errorf("read security database schema version: %w", err)
	}
	if version > eventStoreSchemaVersion {
		return fmt.Errorf("security database schema version %d is newer than supported version %d", version, eventStoreSchemaVersion)
	}
	if version == eventStoreSchemaVersion {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("begin security database semantic migration: %w", err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM observations
		WHERE sensor = 'suricata'
		AND lower(trim(category)) = 'generic protocol command decode'
		AND lower(trim(evidence)) LIKE 'suricata alert: suricata %'`); err != nil {
		return fmt.Errorf("remove legacy Suricata decoder diagnostics: %w", err)
	}
	if _, err := tx.Exec(`UPDATE observations SET severity = CASE
		WHEN severity = 'critical' AND action = 'blocked' THEN 'critical'
		WHEN severity = 'critical' THEN 'high'
		WHEN severity = 'high' THEN 'medium'
		WHEN severity = 'medium' THEN 'low'
		ELSE severity END
		WHERE sensor = 'suricata'`); err != nil {
		return fmt.Errorf("repair legacy Suricata severities: %w", err)
	}
	if _, err := tx.Exec(`UPDATE observations SET
		country_code = '', country = '', region = '', city = '',
		latitude = NULL, longitude = NULL, accuracy_radius_km = NULL
		WHERE sensor = 'suricata'`); err != nil {
		return fmt.Errorf("clear legacy Suricata GeoIP enrichment: %w", err)
	}
	if _, err := tx.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, eventStoreSchemaVersion)); err != nil {
		return fmt.Errorf("record security database schema version: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit security database semantic migration: %w", err)
	}
	return nil
}

func (s *eventStore) upsert(ctx context.Context, observation storedObservation) error {
	s.maintenanceMu.Lock()
	overBudget := s.overBudget
	s.maintenanceMu.Unlock()
	if overBudget {
		return errors.New("security telemetry database is at its configured size limit")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin security observation transaction: %w", err)
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `INSERT INTO ingested_events(event_key, observed_at)
		VALUES (?, ?) ON CONFLICT(event_key) DO NOTHING`, observation.eventKey, observation.ObservedAt.UnixMilli())
	if err != nil {
		return fmt.Errorf("deduplicate security observation: %w", err)
	}
	inserted, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("inspect security observation deduplication: %w", err)
	}
	if inserted == 0 {
		return nil
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO observations (
		id, dedupe_key, observed_at, sensor, severity, category, action, source_label, source_key,
		country_code, country, region, city, latitude, longitude, accuracy_radius_km,
		target_service, target_port, target_protocol, count, evidence
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	ON CONFLICT(dedupe_key) DO UPDATE SET
		observed_at = MAX(observations.observed_at, excluded.observed_at),
		count = observations.count + excluded.count`,
		observation.ID, observation.dedupeKey, observation.ObservedAt.UnixMilli(), observation.Sensor,
		observation.Severity, observation.Category, observation.Action, observation.SourceIP, observation.sourceKey,
		observation.Source.CountryCode, observation.Source.Country, observation.Source.Region, observation.Source.City,
		nullableFloat(observation.Source.Latitude), nullableFloat(observation.Source.Longitude), nullableFloat(observation.Source.AccuracyRadiusKM),
		observation.Target.Service, observation.Target.Port, observation.Target.Protocol, observation.Count, observation.Evidence,
	)
	if err != nil {
		return fmt.Errorf("store security observation: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit security observation: %w", err)
	}
	s.maintenanceMu.Lock()
	s.insertCount++
	due := s.insertCount >= 100 || time.Since(s.lastMaintenance) >= time.Minute
	s.maintenanceMu.Unlock()
	if due {
		return s.maintain(time.Now().UTC(), false)
	}
	return nil
}

func nullableFloat(value *float64) any {
	if value == nil {
		return nil
	}
	return *value
}

func (s *eventStore) maintain(now time.Time, force bool) error {
	s.maintenanceMu.Lock()
	defer s.maintenanceMu.Unlock()
	if !force && s.insertCount < 100 && now.Sub(s.lastMaintenance) < time.Minute {
		return nil
	}
	cutoff := now.Add(-s.retention).UnixMilli()
	if _, err := s.db.Exec(`DELETE FROM observations WHERE observed_at < ?`, cutoff); err != nil {
		return fmt.Errorf("expire security observations: %w", err)
	}
	if _, err := s.db.Exec(`DELETE FROM ingested_events WHERE observed_at < ?`, cutoff); err != nil {
		return fmt.Errorf("expire security event deduplication keys: %w", err)
	}
	if _, err := s.db.Exec(`DELETE FROM observations WHERE id IN (
		SELECT id FROM observations ORDER BY observed_at DESC LIMIT -1 OFFSET ?
	)`, s.maxObservations); err != nil {
		return fmt.Errorf("bound security observation rows: %w", err)
	}
	s.insertCount = 0
	s.lastMaintenance = now
	if _, err := s.db.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
		return fmt.Errorf("checkpoint security database: %w", err)
	}
	if s.databaseBytes() > s.maxBytes {
		// Remove the oldest quarter and compact. This loop is deliberately
		// bounded so corrupt metadata cannot cause an unbounded maintenance job.
		for attempts := 0; attempts < 4 && s.databaseBytes() > s.maxBytes; attempts++ {
			deleteCount := s.maxObservations / 4
			if deleteCount < 100 {
				deleteCount = 100
			}
			if _, err := s.db.Exec(`DELETE FROM observations WHERE id IN (
				SELECT id FROM observations ORDER BY observed_at ASC LIMIT ?
			)`, deleteCount); err != nil {
				return fmt.Errorf("shrink security database rows: %w", err)
			}
			// Exact replay keys are retained for at least one hour and then pruned
			// oldest-first under storage pressure. Persisted file checkpoints make
			// normal replay impossible; the recent ledger covers crash windows.
			ledgerCutoff := now.Add(-time.Hour).UnixMilli()
			if _, err := s.db.Exec(`DELETE FROM ingested_events WHERE event_key IN (
				SELECT event_key FROM ingested_events WHERE observed_at < ? ORDER BY observed_at ASC LIMIT ?
			)`, ledgerCutoff, deleteCount*5); err != nil {
				return fmt.Errorf("shrink security deduplication ledger: %w", err)
			}
			if _, err := s.db.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
				return fmt.Errorf("checkpoint shrunken security database: %w", err)
			}
			if _, err := s.db.Exec(`VACUUM`); err != nil {
				return fmt.Errorf("compact security database: %w", err)
			}
		}
	}
	s.overBudget = s.databaseBytes() > s.maxBytes
	return nil
}

func (s *eventStore) databaseBytes() int64 {
	var total int64
	for _, path := range []string{s.path, s.path + "-wal", s.path + "-shm"} {
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			total += info.Size()
		}
	}
	return total
}

func (s *eventStore) checkpoint(ctx context.Context, collector string) (fileCheckpoint, bool, error) {
	var checkpoint fileCheckpoint
	err := s.db.QueryRowContext(ctx, `SELECT inode, offset FROM collector_checkpoints WHERE collector = ?`, collector).
		Scan(&checkpoint.Inode, &checkpoint.Offset)
	if errors.Is(err, sql.ErrNoRows) {
		return fileCheckpoint{}, false, nil
	}
	if err != nil {
		return fileCheckpoint{}, false, fmt.Errorf("read collector checkpoint: %w", err)
	}
	return checkpoint, true, nil
}

func (s *eventStore) saveCheckpoint(ctx context.Context, collector string, checkpoint fileCheckpoint) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO collector_checkpoints(collector, inode, offset, updated_at)
		VALUES (?, ?, ?, ?) ON CONFLICT(collector) DO UPDATE SET
		inode=excluded.inode, offset=excluded.offset, updated_at=excluded.updated_at`,
		collector, checkpoint.Inode, checkpoint.Offset, time.Now().UTC().UnixMilli())
	if err != nil {
		return fmt.Errorf("save collector checkpoint: %w", err)
	}
	return nil
}

func (s *eventStore) cursor(ctx context.Context, collector string) (string, error) {
	var cursor string
	err := s.db.QueryRowContext(ctx, `SELECT cursor FROM collector_cursors WHERE collector = ?`, collector).Scan(&cursor)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read collector cursor: %w", err)
	}
	return cursor, nil
}

func (s *eventStore) saveCursor(ctx context.Context, collector, cursor string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO collector_cursors(collector, cursor, updated_at)
		VALUES (?, ?, ?) ON CONFLICT(collector) DO UPDATE SET
		cursor=excluded.cursor, updated_at=excluded.updated_at`, collector, cursor, time.Now().UTC().UnixMilli())
	if err != nil {
		return fmt.Errorf("save collector cursor: %w", err)
	}
	return nil
}

func (s *eventStore) query(ctx context.Context, query Query, now time.Time) (Summary, []storedObservation, error) {
	duration, _ := windowDuration(query.Window)
	cutoff := now.Add(-duration).UnixMilli()
	where, args := buildFilter(cutoff, now.Add(5*time.Minute).UnixMilli(), query)
	var summary Summary
	var total sql.NullInt64
	err := s.db.QueryRowContext(ctx, `SELECT
		COALESCE(SUM(count), 0),
		COALESCE(SUM(CASE WHEN latitude IS NOT NULL AND longitude IS NOT NULL THEN count ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN latitude IS NULL OR longitude IS NULL THEN count ELSE 0 END), 0),
		COUNT(DISTINCT source_key)
		FROM observations WHERE `+where, args...).Scan(
		&total, &summary.GeolocatedEvents, &summary.UnlocatedEvents, &summary.UniqueSources,
	)
	if err != nil {
		return Summary{}, nil, fmt.Errorf("summarize security observations: %w", err)
	}
	summary.TotalEvents = int(total.Int64)

	rows, err := s.db.QueryContext(ctx, `SELECT id, observed_at, sensor, severity, category, action,
		source_label, source_key, country_code, country, region, city, latitude, longitude,
		accuracy_radius_km, target_service, target_port, target_protocol, count, evidence
		FROM observations WHERE `+where+` ORDER BY observed_at DESC, id ASC LIMIT ?`, append(args, query.Limit)...)
	if err != nil {
		return Summary{}, nil, fmt.Errorf("query security observations: %w", err)
	}
	defer rows.Close()
	observations := make([]storedObservation, 0, query.Limit)
	for rows.Next() {
		var observation storedObservation
		var observedAt int64
		var latitude, longitude, accuracy sql.NullFloat64
		if err := rows.Scan(
			&observation.ID, &observedAt, &observation.Sensor, &observation.Severity,
			&observation.Category, &observation.Action, &observation.SourceIP, &observation.sourceKey,
			&observation.Source.CountryCode, &observation.Source.Country, &observation.Source.Region,
			&observation.Source.City, &latitude, &longitude, &accuracy,
			&observation.Target.Service, &observation.Target.Port, &observation.Target.Protocol,
			&observation.Count, &observation.Evidence,
		); err != nil {
			return Summary{}, nil, fmt.Errorf("scan security observation: %w", err)
		}
		observation.ObservedAt = time.UnixMilli(observedAt).UTC()
		observation.Source.Latitude = floatPointer(latitude)
		observation.Source.Longitude = floatPointer(longitude)
		observation.Source.AccuracyRadiusKM = floatPointer(accuracy)
		observations = append(observations, observation)
	}
	if err := rows.Err(); err != nil {
		return Summary{}, nil, fmt.Errorf("iterate security observations: %w", err)
	}
	return summary, observations, nil
}

func buildFilter(cutoff, upperBound int64, query Query) (string, []any) {
	parts := []string{"observed_at >= ?", "observed_at <= ?"}
	args := []any{cutoff, upperBound}
	if query.Severity != "all" {
		parts = append(parts, "severity = ?")
		args = append(args, query.Severity)
	}
	if query.Sensor != "all" {
		parts = append(parts, "sensor = ?")
		args = append(args, query.Sensor)
	}
	return strings.Join(parts, " AND "), args
}

func floatPointer(value sql.NullFloat64) *float64 {
	if !value.Valid {
		return nil
	}
	result := value.Float64
	return &result
}

func (s *eventStore) close() error {
	if s == nil || s.db == nil {
		return nil
	}
	_ = s.maintain(time.Now().UTC(), true)
	return s.db.Close()
}
