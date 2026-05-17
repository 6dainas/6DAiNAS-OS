// Package platform exposes the canonical filesystem paths 6DAiNAS-OS
// services and tooling read from and write to.
//
// All paths are functions (not constants) so that:
//   - environment-variable overrides resolve at call time, not init time
//   - tests can swap them per-test via t.Setenv
//   - container, dev, and future multi-node deployments can redirect the
//     root locations without recompiling
//
// Defaults intentionally point at the LEGACY casaos paths so this package
// can be introduced WITHOUT any user-visible behavior change. The default
// flip to /etc/6dainas-os/, /var/lib/6dainas-os/, etc. ships in a future
// release alongside an on-disk migration script — see
// docs/Refactor-Planning.md.
//
// Environment overrides (highest priority):
//
//	SIXDAINAS_CONFIG_DIR    →  ConfigDir()
//	SIXDAINAS_DATA_DIR      →  DataDir()
//	SIXDAINAS_RUNTIME_DIR   →  RuntimeDir()
//	SIXDAINAS_LOG_DIR       →  LogDir()
//	SIXDAINAS_SHARE_DIR     →  ShareDir()
package platform

import (
	"os"
	"path/filepath"
)

// Default roots. As of v0.6.0 these resolve to the renamed 6dainas-os
// paths. In-place upgrades from v0.5.x are handled by the migration
// script installer/6dainas-migrate-paths.sh which moves the legacy
// /etc/casaos, /var/lib/casaos, etc. dirs to the new locations + leaves
// compat symlinks behind. See docs/Refactor-Planning.md § 7 for the
// migration design and § 4 for the conditions under which this flip
// is safe to ship.
const (
	defaultConfigDir  = "/etc/6dainas-os"
	defaultDataDir    = "/var/lib/6dainas-os"
	defaultRuntimeDir = "/var/run/6dainas-os"
	defaultLogDir     = "/var/log/6dainas-os"
	defaultShareDir   = "/usr/share/6dainas-os"
)

// Environment variable names. Set any of these to override the default
// root for the corresponding category. Empty / unset = use the default.
const (
	EnvConfigDir  = "SIXDAINAS_CONFIG_DIR"
	EnvDataDir    = "SIXDAINAS_DATA_DIR"
	EnvRuntimeDir = "SIXDAINAS_RUNTIME_DIR"
	EnvLogDir     = "SIXDAINAS_LOG_DIR"
	EnvShareDir   = "SIXDAINAS_SHARE_DIR"
)

func envOr(envKey, def string) string {
	if v := os.Getenv(envKey); v != "" {
		return v
	}
	return def
}

// ── Roots ────────────────────────────────────────────────────────────────────

// ConfigDir returns the directory holding live service config files
// (gateway.ini, casaos.conf, user-service.conf, etc.).
func ConfigDir() string { return envOr(EnvConfigDir, defaultConfigDir) }

// DataDir returns the directory holding persistent service state — DBs,
// installed-app compose files, AppData volumes, www UI assets, appstore cache.
func DataDir() string { return envOr(EnvDataDir, defaultDataDir) }

// RuntimeDir returns the directory holding ephemeral inter-service state —
// URL files for discovery, PID files, the gateway's routes.json.
func RuntimeDir() string { return envOr(EnvRuntimeDir, defaultRuntimeDir) }

// LogDir returns the directory each service writes its per-service log file to.
func LogDir() string { return envOr(EnvLogDir, defaultLogDir) }

// ShareDir returns the directory holding shell helpers, cleanup scripts,
// and static (non-data) UI assets shipped at install time.
func ShareDir() string { return envOr(EnvShareDir, defaultShareDir) }

// ── Data sub-roots (in use today) ────────────────────────────────────────────

// DBDir returns the directory holding SQLite databases for each service.
func DBDir() string { return filepath.Join(DataDir(), "db") }

// AppsDir returns the directory holding compose projects for installed apps.
// Each app lives at AppsDir()/<name>/docker-compose.yml.
func AppsDir() string { return filepath.Join(DataDir(), "apps") }

// AppDataDir returns the host-side directory that user-app containers
// bind-mount for their persistent data. Per-app data is at AppDataDir()/<name>/.
func AppDataDir() string { return filepath.Join(DataDir(), "AppData") }

// AppStoreDir returns the directory holding the cached app-store catalog.
func AppStoreDir() string { return filepath.Join(DataDir(), "appstore") }

// WWWDir returns the directory the gateway serves the UI from.
func WWWDir() string { return filepath.Join(DataDir(), "www") }

// FilesDir returns the local-storage default merge-source directory
// (corresponds to upstream constants.DefaultFilePath).
func FilesDir() string { return filepath.Join(DataDir(), "files") }

// ── Share sub-roots ──────────────────────────────────────────────────────────

// ShellDir returns the directory holding shell helpers that services
// call out to at runtime (USB mount, USB unmount, etc.).
func ShellDir() string { return filepath.Join(ShareDir(), "shell") }

// ── Future-platform sub-roots (directory contract only, no functional code yet) ──
//
// These are reserved for upcoming phases. Setup scripts create the
// directories at install time so the contract exists; the features that
// fill them ship in their own future plans. See docs/Refactor-Planning.md § 8.

// BackupDir returns the directory used by scripts/backup.sh for system backups.
func BackupDir() string { return filepath.Join(DataDir(), "backups") }

// SnapshotDir returns the directory reserved for LVM / ZFS snapshot metadata.
func SnapshotDir() string { return filepath.Join(DataDir(), "snapshots") }

// MonitoringDir returns the directory reserved for Prometheus textfile-collector
// output, Grafana dashboards, and alert rules.
func MonitoringDir() string { return filepath.Join(DataDir(), "monitoring") }

// PluginsDir returns the directory reserved for drop-in plugin discovery.
// Each plugin lives at PluginsDir()/<name>/manifest.json + binaries.
func PluginsDir() string { return filepath.Join(DataDir(), "plugins") }

// ModelsDir returns the directory reserved for local LLM model weights
// used by on-device inference features.
func ModelsDir() string { return filepath.Join(DataDir(), "models") }

// AIDir returns the directory reserved for AI pipeline state — fine-tuning
// datasets, vector indexes, embeddings cache.
func AIDir() string { return filepath.Join(DataDir(), "ai") }

// ── Per-service file helpers ─────────────────────────────────────────────────
//
// These cover the most-repeated patterns in the codebase: every service
// writes a URL file, a PID file, a log file, and reads a conf file.
// Centralising the join logic eliminates ~50 inline filepath.Join calls.

// ServiceURLFile returns the per-service URL file used for file-based
// service discovery (e.g., RuntimeDir()/gateway.url).
func ServiceURLFile(serviceName string) string {
	return filepath.Join(RuntimeDir(), serviceName+".url")
}

// ServicePIDFile returns the per-service PID file (RuntimeDir()/<svc>.pid).
func ServicePIDFile(serviceName string) string {
	return filepath.Join(RuntimeDir(), serviceName+".pid")
}

// ServiceLogFile returns the per-service log file (LogDir()/<svc>.log).
func ServiceLogFile(serviceName string) string {
	return filepath.Join(LogDir(), serviceName+".log")
}

// ServiceConfFile returns the per-service config file (ConfigDir()/<svc>.conf).
func ServiceConfFile(serviceName string) string {
	return filepath.Join(ConfigDir(), serviceName+".conf")
}
