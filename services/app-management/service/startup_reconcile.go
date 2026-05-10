package service

// ReconcileOnStartup runs once at boot to heal registry/Docker divergence.
// It must be called after MyService is initialized. Called from main.go in a
// background goroutine so it never blocks the HTTP server from starting.
//
// Steps:
//  1. Clean stale .install-lock files left by a crash during an install.
//  2. Clean stale "installing" registry entries (threshold 30 min).
//  3. Call Compose().List(ctx) — triggers ReconcileAppFromDocker for any app
//     whose compose file is missing but Docker containers still exist.
//  4. For any Docker-known app not present in the registry — add as "recovered".
//  5. Log a startup reconciliation summary.

import (
	"context"
	"os"
	"path/filepath"
	"time"

	"github.com/iampmpksamy/6dainas-os/services/app-management/pkg/config"
	"github.com/iampmpksamy/6dainas-os/common/utils/logger"
	"go.uber.org/zap"
)

// ReconcileOnStartup performs a one-shot boot-time heal of registry/Docker state.
func ReconcileOnStartup(ctx context.Context) {
	// step 1 — remove stale .install-lock files left by a crash during install.
	entries, _ := os.ReadDir(config.AppInfo.AppsPath)
	for _, e := range entries {
		lockFile := filepath.Join(config.AppInfo.AppsPath, e.Name(), ".install-lock")
		if info, err := os.Stat(lockFile); err == nil {
			// If lock is older than 1 hour, it is stale (crash recovery).
			// Use 1 hour not 30 min because large image pulls can legitimately
			// take > 30 min on slow NAS devices with multi-GB images.
			if time.Since(info.ModTime()) > time.Hour {
				_ = os.Remove(lockFile)
				logger.Info("[STARTUP-RECONCILE] removed stale install lock", zap.String("app", e.Name()))
			}
		}

		// Remove any temp compose files (.new, .tmp) left by a crashed atomic write.
		for _, suffix := range []string{".new", ".tmp"} {
			tmpCompose := filepath.Join(config.AppInfo.AppsPath, e.Name(), "docker-compose.yml"+suffix)
			if _, err := os.Stat(tmpCompose); err == nil {
				_ = os.Remove(tmpCompose)
				logger.Info("[STARTUP-RECONCILE] removed orphaned temp compose file",
					zap.String("app", e.Name()), zap.String("file", tmpCompose))
			}
		}
	}

	// step 2 — mark registry entries stuck in "installing" as failed.
	// Use a 2-hour threshold to accommodate large image pulls (10+ GB AI images).
	CleanStaleInstallingEntries(2 * time.Hour)

	// step 3 — live Docker state (triggers per-app recovery for missing compose files).
	apps, err := MyService.Compose().List(ctx)
	if err != nil {
		logger.Error("[STARTUP-RECONCILE] failed to list compose apps", zap.Error(err))
		return
	}

	// step 4 — register Docker-known apps missing from registry.
	reg, err := LoadRuntimeRegistry()
	if err != nil {
		logger.Error("[STARTUP-RECONCILE] failed to load registry", zap.Error(err))
		return
	}
	added := 0
	for id := range apps {
		if _, ok := reg.Apps[id]; !ok {
			UpsertRegistryEntry(RegistryEntry{
				ID:           id,
				ComposeName:  id,
				Source:       "recovered",
				InstallState: InstallStateRecovered,
			})
			added++
		}
	}

	// step 5 — summary log.
	logger.Info("[STARTUP-RECONCILE] complete",
		zap.Int("live_apps", len(apps)),
		zap.Int("newly_registered", added),
	)
}
