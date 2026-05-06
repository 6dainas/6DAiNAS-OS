// Package config provides INI-based configuration schema versioning and
// migration for 6DAiNAS-OS services.
//
// Each service config file should contain a [schema] section:
//
//	[schema]
//	config_version = 1
//
// On startup, call MigrateINI to detect the current version and apply any
// pending migrations in order before the rest of the config is parsed.
package config

import (
	"fmt"
	"log"

	"gopkg.in/ini.v1"
)

const CurrentVersion = 1

// MigrationFunc upgrades a config file from one version to the next.
// The function receives the loaded ini.File and may modify it in-place.
// Returning an error aborts the migration.
type MigrationFunc func(cfg *ini.File) error

// migrations maps (fromVersion → toVersion migration).
// Add entries here as the schema evolves.
var migrations = map[int]MigrationFunc{
	// v0 → v1: no field changes; simply stamps the version.
	0: func(_ *ini.File) error { return nil },
}

// MigrateINI reads the config_version from cfg, applies any registered
// migrations up to CurrentVersion in order, updates the version field, and
// saves the file.  If the [schema] section or config_version key is absent,
// the file is treated as version 0.
//
// Call this immediately after loading the ini.File and before mapping sections
// to Go structs so that all subsequent code sees a fully-migrated config.
func MigrateINI(cfg *ini.File, filePath string) error {
	section := cfg.Section("schema")

	version := 0
	if key, err := section.GetKey("config_version"); err == nil {
		version, _ = key.Int()
	}

	if version == CurrentVersion {
		return nil
	}

	if version > CurrentVersion {
		return fmt.Errorf("config_version %d is newer than this binary supports (%d); upgrade required",
			version, CurrentVersion)
	}

	for v := version; v < CurrentVersion; v++ {
		fn, ok := migrations[v]
		if !ok {
			return fmt.Errorf("no migration defined from config_version %d to %d", v, v+1)
		}
		log.Printf("migrating config %s: v%d → v%d", filePath, v, v+1)
		if err := fn(cfg); err != nil {
			return fmt.Errorf("migration v%d→v%d failed: %w", v, v+1, err)
		}
	}

	section.Key("config_version").SetValue(fmt.Sprintf("%d", CurrentVersion))

	if err := cfg.SaveTo(filePath); err != nil {
		return fmt.Errorf("failed to save migrated config to %s: %w", filePath, err)
	}

	return nil
}
