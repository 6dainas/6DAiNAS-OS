package service

// Runtime persistence and reconciliation engine.
//
// Two complementary responsibilities:
//  1. PersistAppMetadata — write metadata.json alongside docker-compose.yml at install time.
//     This breadcrumb survives even if compose-go strips extensions during marshal.
//     It lets a future reconciler identify the app without parsing the compose YAML.
//
//  2. ReconcileAppFromDocker — when the working directory was deleted (e.g. partial
//     cleanup) but Docker still has running containers for that project, reconstruct
//     a valid minimal compose file from Docker container labels and write it to disk
//     so ComposeService.List() can resume normal operation.
//
// Neither function is on the hot path. PersistAppMetadata is called once per install;
// ReconcileAppFromDocker is called only when LoadComposeAppFromConfigFile has already
// failed for both the primary and the legacy-migration path.

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	dockertypes "github.com/docker/docker/api/types"
	"github.com/docker/docker/api/types/filters"
	dockerclient "github.com/docker/docker/client"
	"go.uber.org/zap"
	"gopkg.in/yaml.v3"

	"github.com/iampmpksamy/6dainas-os/services/app-management/common"
	"github.com/iampmpksamy/6dainas-os/services/app-management/pkg/config"
	"github.com/iampmpksamy/6dainas-os/common/utils/logger"
)

// _ ensures the package-level json variable (jsoniter) is used for MarshalIndent below.
// encoding/json is intentionally NOT imported — this package uses the shared jsoniter alias.
var _ = json // suppress "declared but not used" lint if json is never used directly in this file

// AppMetadata is a lightweight descriptor persisted alongside docker-compose.yml.
// If the compose file is later deleted, metadata.json provides a recovery breadcrumb.
type AppMetadata struct {
	ID             string    `json:"id"`
	Title          string    `json:"title,omitempty"`
	StoreApp       bool      `json:"store_app"`
	InstalledAt    time.Time `json:"installed_at"`
	Source         string    `json:"source"`          // "appstore" | "custom"
	ComposePath    string    `json:"compose_path"`
	ComposeName    string    `json:"compose_name"`    // mirrors the top-level name: field in docker-compose.yml
	RuntimeManaged bool      `json:"runtime_managed"` // true when written by the runtime recovery engine
}

// PersistAppMetadata writes metadata.json into the app's working directory via an
// atomic temp-file rename. Errors are logged but never returned — metadata is
// best-effort and must never block an install.
func PersistAppMetadata(appID string, isStoreApp bool, title string) {
	dir := filepath.Join(config.AppInfo.AppsPath, appID)
	path := filepath.Join(dir, "metadata.json")

	source := "custom"
	if isStoreApp {
		source = "appstore"
	}
	if title == "" {
		title = appID
	}

	meta := AppMetadata{
		ID:          appID,
		Title:       title,
		StoreApp:    isStoreApp,
		InstalledAt: time.Now().UTC(),
		Source:      source,
		ComposePath: filepath.Join(dir, common.ComposeYAMLFileName),
		ComposeName: appID, // by convention: compose name == app ID at install time
	}

	data, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		logger.Error("[PERSISTENCE] failed to marshal metadata.json", zap.String("app", appID), zap.Error(err))
		return
	}

	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		logger.Error("[PERSISTENCE] failed to write metadata.json (tmp)", zap.String("app", appID), zap.Error(err))
		return
	}
	if err := os.Rename(tmp, path); err != nil {
		logger.Error("[PERSISTENCE] atomic rename of metadata.json failed", zap.String("app", appID), zap.Error(err))
		_ = os.Remove(tmp)
		return
	}
	logger.Info("[PERSISTENCE] metadata.json saved", zap.String("app", appID), zap.String("path", path))
}

// ReconcileAppFromDocker reconstructs a minimal valid compose file for appID by
// inspecting Docker containers that are still running for the project. Called by
// ComposeService.List() when the compose file is missing but Docker reports the
// project as active.
//
// The reconstructed file contains a minimal x-casaos extension block so that
// StoreInfo() and SetStoreAppID() can recognise and track the recovered app.
// Returns the absolute path of the written compose file, or a non-nil error.
func ReconcileAppFromDocker(ctx context.Context, appID string) (string, error) {
	cli, err := dockerclient.NewClientWithOpts(dockerclient.FromEnv, dockerclient.WithAPIVersionNegotiation())
	if err != nil {
		return "", fmt.Errorf("[RECOVERY] docker client: %w", err)
	}
	defer cli.Close()

	f := filters.NewArgs(filters.Arg("label", "com.docker.compose.project="+appID))
	containers, err := cli.ContainerList(ctx, dockertypes.ContainerListOptions{
		All:     true,
		Filters: f,
	})
	if err != nil {
		return "", fmt.Errorf("[RECOVERY] ContainerList: %w", err)
	}
	if len(containers) == 0 {
		return "", fmt.Errorf("[RECOVERY] no Docker containers found for project %q — nothing to recover", appID)
	}

	// Build service entries from running containers.
	services := make(map[string]interface{}, len(containers))
	mainSvc := ""
	for _, c := range containers {
		svcName := c.Labels["com.docker.compose.service"]
		if svcName == "" {
			svcName = appID
		}

		image := c.Image
		// Docker may store a sha256 reference; get the original name from inspect.
		if strings.HasPrefix(image, "sha256:") || image == "" {
			if ins, insErr := cli.ContainerInspect(ctx, c.ID); insErr == nil &&
				ins.Config != nil && ins.Config.Image != "" &&
				!strings.HasPrefix(ins.Config.Image, "sha256:") {
				image = ins.Config.Image
			}
		}
		if image == "" {
			image = appID + ":latest"
		}

		cname := ""
		if len(c.Names) > 0 {
			cname = strings.TrimPrefix(c.Names[0], "/")
		}

		// Stable 6DAiNAS labels allow container lookup via
		// --filter label=com.6dainas.app.id=<appID>, independent of
		// Docker Compose project name normalization.
		services[svcName] = map[string]interface{}{
			"image":          image,
			"container_name": cname,
			"restart":        "unless-stopped",
			"labels": map[string]string{
				"com.6dainas.app.id":          appID,
				"com.6dainas.runtime.managed": "true",
			},
		}
		if mainSvc == "" {
			mainSvc = svcName
		}
	}

	// Minimal compose document. The x-casaos extension is required so that:
	//   StoreInfo()     — finds the extension and returns store metadata
	//   SetStoreAppID() — injects store_app_id on the next install/update cycle
	//   composeAppsWithStoreInfo() — resolves the main service name
	doc := map[string]interface{}{
		"name":     appID,
		"services": services,
		common.ComposeExtensionNameXCasaOSLegacy: map[string]interface{}{
			"main":         mainSvc,
			"store_app_id": appID,
			"title":        map[string]string{common.DefaultLanguage: appID},
		},
	}

	yamlData, err := yaml.Marshal(doc)
	if err != nil {
		return "", fmt.Errorf("[RECOVERY] marshal compose YAML: %w", err)
	}

	workDir := filepath.Join(config.AppInfo.AppsPath, appID)
	if err := os.MkdirAll(workDir, 0o750); err != nil {
		return "", fmt.Errorf("[RECOVERY] mkdir %s: %w", workDir, err)
	}

	composePath := filepath.Join(workDir, common.ComposeYAMLFileName)
	tmp := composePath + ".tmp"
	if err := os.WriteFile(tmp, yamlData, 0o600); err != nil {
		return "", fmt.Errorf("[RECOVERY] write compose.tmp: %w", err)
	}
	if err := os.Rename(tmp, composePath); err != nil {
		_ = os.Remove(tmp)
		return "", fmt.Errorf("[RECOVERY] rename compose.tmp: %w", err)
	}

	logger.Info("[RECOVERY] compose file reconstructed from Docker runtime",
		zap.String("app", appID),
		zap.String("path", composePath),
		zap.Int("containers", len(containers)),
		zap.String("main_service", mainSvc),
	)

	// Persist recovery metadata so subsequent restarts can identify this app's
	// source without re-inspecting Docker containers.
	recoveredMeta := AppMetadata{
		ID:             appID,
		Title:          appID,
		StoreApp:       false,
		InstalledAt:    time.Now().UTC(),
		Source:         "recovered",
		ComposePath:    composePath,
		ComposeName:    appID,
		RuntimeManaged: true,
	}
	metaPath := filepath.Join(workDir, "metadata.json")
	metaData, err := json.MarshalIndent(recoveredMeta, "", "  ")
	if err == nil {
		tmp := metaPath + ".tmp"
		if writeErr := os.WriteFile(tmp, metaData, 0o600); writeErr == nil {
			if renameErr := os.Rename(tmp, metaPath); renameErr != nil {
				_ = os.Remove(tmp)
				metaPath = "" // write failed — don't reference bad path in registry
			}
		} else {
			metaPath = ""
		}
	} else {
		metaPath = ""
	}

	// Record recovered app in the runtime registry so the debug API and
	// periodic reconciler treat it as a known, managed entry.
	UpsertRegistryEntry(RegistryEntry{
		ID:             appID,
		ComposeName:    appID,
		Source:         "recovered",
		InstallState:   InstallStateRecovered,
		ComposePath:    composePath,
		MetadataPath:   metaPath,
		RuntimeManaged: true,
	})

	return composePath, nil
}
