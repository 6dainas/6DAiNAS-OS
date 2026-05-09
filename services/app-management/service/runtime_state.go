package service

// Runtime Registry — a canonical, append-friendly JSON ledger that tracks every
// compose app installed on this machine.
//
// Design goals:
//  1. Survive reboots, Docker restarts, and compose file deletions.
//  2. Provide a single, authoritative source for the debug API and self-healing.
//  3. Never block an install — all writes are best-effort (errors logged, not propagated).
//  4. Atomic writes via temp-file rename; concurrent-safe via package-level mutex.
//
// File location: /var/lib/6dainas/runtime/runtime-registry.json
// (derived from config.AppInfo.AppsPath so it respects test overrides)

import (
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/iampmpksamy/6dainas-os/services/app-management/pkg/config"
	"github.com/iampmpksamy/6dainas-os/common/utils/logger"
	"go.uber.org/zap"
)

// InstallState is the lifecycle state of a compose app as tracked by the registry.
type InstallState string

const (
	InstallStateInstalling InstallState = "installing"
	InstallStateInstalled  InstallState = "installed"
	InstallStateFailed     InstallState = "failed"
	InstallStateRecovered  InstallState = "recovered"
)

// RegistryEntry is a single row in the runtime registry.
// It mirrors the key fields from AppMetadata but is indexed for fast lookup.
type RegistryEntry struct {
	ID             string       `json:"id"`
	ComposeName    string       `json:"compose_name"`
	Source         string       `json:"source"`          // "appstore" | "custom" | "recovered"
	InstallState   InstallState `json:"install_state"`
	InstalledAt    time.Time    `json:"installed_at"`
	UpdatedAt      time.Time    `json:"updated_at"`
	RuntimeManaged bool         `json:"runtime_managed"` // true for entries written by the recovery engine
	ComposePath    string       `json:"compose_path"`
	MetadataPath   string       `json:"metadata_path"`
}

// RuntimeRegistryFile is the on-disk structure of runtime-registry.json.
type RuntimeRegistryFile struct {
	Version   string                   `json:"version"`
	UpdatedAt time.Time                `json:"updated_at"`
	Apps      map[string]RegistryEntry `json:"apps"`
}

// registryMu guards all reads and writes to the registry file.
var registryMu sync.RWMutex

// runtimeRegistryPath returns the absolute path to runtime-registry.json.
// Derived from AppsPath so it respects any runtime override of config.AppInfo.
func runtimeRegistryPath() string {
	// AppsPath  = /var/lib/6dainas/apps
	// Registry  = /var/lib/6dainas/runtime/runtime-registry.json
	return filepath.Join(filepath.Dir(config.AppInfo.AppsPath), "runtime", "runtime-registry.json")
}

// LoadRuntimeRegistry reads the on-disk registry. Returns an empty registry
// when the file does not yet exist (first boot, fresh install).
func LoadRuntimeRegistry() (*RuntimeRegistryFile, error) {
	registryMu.RLock()
	defer registryMu.RUnlock()
	return loadRegistryUnlocked()
}

// loadRegistryUnlocked must be called with registryMu held (read or write).
func loadRegistryUnlocked() (*RuntimeRegistryFile, error) {
	path := runtimeRegistryPath()
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return &RuntimeRegistryFile{
			Version:   "1",
			UpdatedAt: time.Now().UTC(),
			Apps:      make(map[string]RegistryEntry),
		}, nil
	}
	if err != nil {
		return nil, err
	}
	var reg RuntimeRegistryFile
	if err := json.Unmarshal(data, &reg); err != nil {
		// Primary file is corrupt — attempt to load backup instead.
		logger.Warn("[REGISTRY] primary registry is corrupt, attempting backup",
			zap.String("path", path), zap.Error(err))
		bakData, bakErr := os.ReadFile(path + ".bak")
		if bakErr == nil {
			var bakReg RuntimeRegistryFile
			if bakErr = json.Unmarshal(bakData, &bakReg); bakErr == nil {
				if bakReg.Apps == nil {
					bakReg.Apps = make(map[string]RegistryEntry)
				}
				logger.Info("[REGISTRY] loaded registry from backup", zap.String("path", path+".bak"))
				return &bakReg, nil
			}
		}
		// Both primary and backup failed — degrade gracefully with empty registry.
		logger.Error("[REGISTRY] backup also failed or absent — starting with empty registry",
			zap.String("path", path))
		return &RuntimeRegistryFile{
			Version:   "1",
			UpdatedAt: time.Now().UTC(),
			Apps:      make(map[string]RegistryEntry),
		}, nil
	}
	if reg.Apps == nil {
		reg.Apps = make(map[string]RegistryEntry)
	}
	return &reg, nil
}

// copyFileNoLock copies src to dst as a best-effort backup. Errors are silently ignored.
func copyFileNoLock(src, dst string) {
	data, err := os.ReadFile(src)
	if err != nil {
		return
	}
	_ = os.WriteFile(dst, data, 0o600)
}

// saveRegistryUnlocked atomically persists the registry. Must be called with
// registryMu write-locked.
func saveRegistryUnlocked(reg *RuntimeRegistryFile) error {
	path := runtimeRegistryPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	// Best-effort backup of current file before overwriting.
	if _, statErr := os.Stat(path); statErr == nil {
		copyFileNoLock(path, path+".bak")
	}
	reg.UpdatedAt = time.Now().UTC()
	data, err := json.MarshalIndent(reg, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// CleanStaleInstallingEntries marks any registry entry stuck in InstallStateInstalling
// for longer than threshold as InstallStateFailed. Called during startup reconciliation.
// Best-effort: errors are logged, not returned.
func CleanStaleInstallingEntries(threshold time.Duration) {
	registryMu.Lock()
	defer registryMu.Unlock()

	reg, err := loadRegistryUnlocked()
	if err != nil {
		logger.Error("[REGISTRY] CleanStaleInstallingEntries: failed to load registry", zap.Error(err))
		return
	}

	changed := false
	for id, entry := range reg.Apps {
		if entry.InstallState == InstallStateInstalling && time.Since(entry.UpdatedAt) > threshold {
			entry.InstallState = InstallStateFailed
			entry.UpdatedAt = time.Now().UTC()
			reg.Apps[id] = entry
			changed = true
			logger.Warn("[REGISTRY] stale installing entry marked as failed",
				zap.String("app", id),
				zap.Duration("age", time.Since(entry.InstalledAt)),
			)
		}
	}

	if changed {
		if err := saveRegistryUnlocked(reg); err != nil {
			logger.Error("[REGISTRY] CleanStaleInstallingEntries: failed to save registry", zap.Error(err))
		}
	}
}

// UpsertRegistryEntry writes or updates a single app entry. Best-effort: errors
// are logged but never propagated to callers so they never block an install.
func UpsertRegistryEntry(entry RegistryEntry) {
	registryMu.Lock()
	defer registryMu.Unlock()

	reg, err := loadRegistryUnlocked()
	if err != nil {
		logger.Error("[REGISTRY] failed to load registry for upsert",
			zap.String("app", entry.ID), zap.Error(err))
		return
	}

	entry.UpdatedAt = time.Now().UTC()
	if entry.InstalledAt.IsZero() {
		// Preserve existing InstalledAt on updates
		if existing, ok := reg.Apps[entry.ID]; ok && !existing.InstalledAt.IsZero() {
			entry.InstalledAt = existing.InstalledAt
		} else {
			entry.InstalledAt = entry.UpdatedAt
		}
	}
	reg.Apps[entry.ID] = entry

	if err := saveRegistryUnlocked(reg); err != nil {
		logger.Error("[REGISTRY] failed to save registry after upsert",
			zap.String("app", entry.ID), zap.Error(err))
		return
	}
	logger.Info("[REGISTRY] entry updated",
		zap.String("app", entry.ID),
		zap.String("state", string(entry.InstallState)))
}

// RemoveRegistryEntry removes a single app from the registry on uninstall.
// Best-effort: errors are logged, not propagated.
func RemoveRegistryEntry(appID string) {
	registryMu.Lock()
	defer registryMu.Unlock()

	reg, err := loadRegistryUnlocked()
	if err != nil {
		logger.Error("[REGISTRY] failed to load registry for removal",
			zap.String("app", appID), zap.Error(err))
		return
	}

	if _, ok := reg.Apps[appID]; !ok {
		return // already absent — idempotent
	}

	delete(reg.Apps, appID)

	if err := saveRegistryUnlocked(reg); err != nil {
		logger.Error("[REGISTRY] failed to save registry after removal",
			zap.String("app", appID), zap.Error(err))
		return
	}
	logger.Info("[REGISTRY] entry removed", zap.String("app", appID))
}
