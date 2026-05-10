package service

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/iampmpksamy/6dainas-os/services/app-management/common"
	"github.com/iampmpksamy/6dainas-os/services/app-management/pkg/config"
	"github.com/iampmpksamy/6dainas-os/common/utils/file"
	"github.com/iampmpksamy/6dainas-os/common/utils/logger"
	timeutils "github.com/iampmpksamy/6dainas-os/common/utils/time"
	"gopkg.in/yaml.v3"

	"github.com/docker/cli/cli/command"
	"github.com/docker/cli/cli/flags"
	"github.com/docker/compose/v2/pkg/api"
	"github.com/docker/compose/v2/pkg/compose"
	"github.com/docker/docker/client"

	"go.uber.org/zap"
)

// validAppNameRE enforces CasaOS/Docker-compatible app IDs:
// lowercase alphanumeric, hyphens, underscores; must start with alphanumeric.
var validAppNameRE = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

// casaOSAppsPath is the old upstream install path, used for migration fallback.
const casaOSAppsPath = "/var/lib/casaos/apps"

type ComposeService struct {
	installationInProgress sync.Map
}

func (s *ComposeService) PrepareWorkingDirectory(name string) (string, error) {
	workingDirectory := filepath.Join(config.AppInfo.AppsPath, name)

	if err := file.IsNotExistMkDir(workingDirectory); err != nil {
		logger.Error("failed to create working dir", zap.Error(err), zap.String("path", workingDirectory))
		return "", err
	}

	return workingDirectory, nil
}

func (s *ComposeService) IsInstalling(appName string) bool {
	_, ok := s.installationInProgress.Load(appName)
	return ok
}

func (s *ComposeService) Install(ctx context.Context, composeApp *ComposeApp) error {
	// Validate app name before creating any directories or Docker resources.
	// This catches any residual invalid names that slip past NewComposeAppFromYAML's
	// pre-check (e.g. from internal/update code paths that bypass that function).
	if err := validateAppName(composeApp.Name); err != nil {
		logger.Error("[INSTALL] invalid app name — rejecting install",
			zap.String("name", composeApp.Name), zap.Error(err))
		return err
	}

	// Pre-install storage quota check: reject if disk space or inodes are critically low.
	// This prevents mid-pull ENOSPC failures that leave orphaned layer directories and
	// a half-written compose file that confuses the reconciler on next boot.
	if err := CheckPreInstallQuota(); err != nil {
		logger.Error("[INSTALL] pre-install storage quota check failed — rejecting install",
			zap.String("name", composeApp.Name), zap.Error(err))
		return err
	}

	// set store_app_id (by convention is the same as app name at install time if it does not exist)
	_, isStoreApp := composeApp.SetStoreAppID(composeApp.Name)
	if !isStoreApp {
		logger.Info("[INSTALL] the compose app getting installed is not a store app, skipping store app id setting.")
	}

	logger.Info("[INSTALL] installing compose app", zap.String("name", composeApp.Name))

	composeYAMLInterpolated, err := yaml.Marshal(composeApp)
	if err != nil {
		return err
	}

	// yaml.Marshal on a compose-go types.Project strips both the name: field (yaml:"-"
	// tag on types.Project.Name) and x-casaos/x-6dainas extension blocks.
	// Always reinject both so the on-disk YAML is a valid named compose file and
	// installed apps retain their store metadata (icon, title, category).
	composeYAMLInterpolated = reinjectNameAndExtensions(composeYAMLInterpolated, composeApp.Name, composeApp.Extensions)

	workingDirectory, err := s.PrepareWorkingDirectory(composeApp.Name)
	if err != nil {
		return err
	}

	yamlFilePath := filepath.Join(workingDirectory, common.ComposeYAMLFileName)

	if err := os.WriteFile(yamlFilePath, composeYAMLInterpolated, 0o600); err != nil {
		logger.Error("[INSTALL] failed to save compose file", zap.Error(err), zap.String("path", yamlFilePath))

		if err := file.RMDir(workingDirectory); err != nil {
			logger.Error("[INSTALL] failed to cleanup working dir after failing to save compose file", zap.Error(err), zap.String("path", workingDirectory))
		}
		return err
	}

	// Persist metadata.json alongside the compose file so the app can be
	// identified during recovery even if the compose file is later deleted.
	PersistAppMetadata(composeApp.Name, isStoreApp, "")

	// Mark the app as installing in the runtime registry so the debug API
	// and reconciler can observe in-progress installs across restarts.
	registrySource := "custom"
	if isStoreApp {
		registrySource = "appstore"
	}
	UpsertRegistryEntry(RegistryEntry{
		ID:          composeApp.Name,
		ComposeName: composeApp.Name,
		Source:      registrySource,
		InstallState: InstallStateInstalling,
		ComposePath:  yamlFilePath,
		MetadataPath: filepath.Join(workingDirectory, "metadata.json"),
	})

	// load project
	composeApp, err = LoadComposeAppFromConfigFile(composeApp.Name, yamlFilePath)

	if err != nil {
		logger.Error("failed to install compose app", zap.Error(err), zap.String("name", composeApp.Name))
		cleanup(workingDirectory)
		return err
	}

	// prepare for message bus events
	eventProperties := common.PropertiesFromContext(ctx)
	eventProperties[common.PropertyTypeAppName.Name] = composeApp.Name

	if err := composeApp.UpdateEventPropertiesFromStoreInfo(eventProperties); err != nil {
		logger.Info("failed to update event properties from store info", zap.Error(err), zap.String("name", composeApp.Name))
	}

	// The install runs in a goroutine that must outlive the HTTP request.
	// Use a detached background context that inherits the message-bus event
	// properties (app name, icon, title) but is NOT cancelled when the HTTP
	// client disconnects. Without this, a client refresh mid-pull would cancel
	// the Docker image pull, leave partial overlay2 layers, and mark the install
	// as failed even though Docker had nearly finished pulling.
	installCtx := common.WithProperties(context.Background(), common.PropertiesFromContext(ctx))

	go func(ctx context.Context) {
		defer func() {
			if r := recover(); r != nil {
				logger.Error("recovered panic in install goroutine", zap.Any("panic", r), zap.String("name", composeApp.Name))
			}
		}()
		s.installationInProgress.Store(composeApp.Name, true)
		defer func() {
			s.installationInProgress.Delete(composeApp.Name)
		}()

		// Write a lock file so startup reconciliation can detect a crash mid-install.
		lockPath := filepath.Join(workingDirectory, ".install-lock")
		_ = os.WriteFile(lockPath, []byte(time.Now().UTC().Format(time.RFC3339)), 0o600)

		go PublishEventWrapper(ctx, common.EventTypeAppInstallBegin, nil)

		defer PublishEventWrapper(ctx, common.EventTypeAppInstallEnd, nil)

		if err := composeApp.PullAndInstall(ctx); err != nil {
			go PublishEventWrapper(ctx, common.EventTypeAppInstallError, map[string]string{
				common.PropertyTypeMessage.Name: err.Error(),
			})
			UpsertRegistryEntry(RegistryEntry{
				ID:           composeApp.Name,
				ComposeName:  composeApp.Name,
				Source:       registrySource,
				InstallState: InstallStateFailed,
				ComposePath:  yamlFilePath,
				MetadataPath: filepath.Join(workingDirectory, "metadata.json"),
			})
			_ = os.Remove(lockPath)
			logger.Error("failed to install compose app", zap.Error(err), zap.String("name", composeApp.Name))
		} else {
			UpsertRegistryEntry(RegistryEntry{
				ID:           composeApp.Name,
				ComposeName:  composeApp.Name,
				Source:       registrySource,
				InstallState: InstallStateInstalled,
				ComposePath:  yamlFilePath,
				MetadataPath: filepath.Join(workingDirectory, "metadata.json"),
			})
			_ = os.Remove(lockPath)
		}
	}(installCtx)

	return nil
}

func (s *ComposeService) Uninstall(ctx context.Context, composeApp *ComposeApp, deleteConfigFolder bool) error {
	// prepare for message bus events
	eventProperties := common.PropertiesFromContext(ctx)
	eventProperties[common.PropertyTypeAppName.Name] = composeApp.Name

	if err := composeApp.UpdateEventPropertiesFromStoreInfo(eventProperties); err != nil {
		logger.Info("failed to update event properties from store info", zap.Error(err), zap.String("name", composeApp.Name))
	}

	go func(ctx context.Context) {
		go PublishEventWrapper(ctx, common.EventTypeAppUninstallBegin, nil)

		defer PublishEventWrapper(ctx, common.EventTypeAppUninstallEnd, nil)

		if err := composeApp.Uninstall(ctx, deleteConfigFolder); err != nil {
			go PublishEventWrapper(ctx, common.EventTypeAppUninstallError, map[string]string{
				common.PropertyTypeMessage.Name: err.Error(),
			})
			logger.Error("failed to uninstall compose app", zap.Error(err), zap.String("name", composeApp.Name))
		} else {
			RemoveRegistryEntry(composeApp.Name)
		}
	}(ctx)

	return nil
}

func (s *ComposeService) Status(ctx context.Context, appID string) (string, error) {
	service, dockerClient, err := apiService()
	if err != nil {
		return "", err
	}
	defer dockerClient.Close()

	stackList, err := service.List(ctx, api.ListOptions{
		All: true,
	})
	if err != nil {
		return "", err
	}

	for _, stack := range stackList {
		if stack.ID == appID {
			return stack.Status, nil
		}
	}

	return "", ErrComposeAppNotFound
}

func (s *ComposeService) List(ctx context.Context) (map[string]*ComposeApp, error) {
	service, dockerClient, err := apiService()
	if err != nil {
		return nil, err
	}
	defer dockerClient.Close()

	stackList, err := service.List(ctx, api.ListOptions{
		All: true,
	})
	if err != nil {
		return nil, err
	}

	result := map[string]*ComposeApp{}

	for _, stack := range stackList {

		composeApp, err := LoadComposeAppFromConfigFile(stack.ID, stack.ConfigFiles)
		if err != nil {
			// Attempt path migration: apps installed under old CasaOS path
			// (/var/lib/casaos/apps/) are now expected at /var/lib/6dainas/apps/.
			migratedPath := strings.Replace(
				stack.ConfigFiles,
				casaOSAppsPath,
				config.AppInfo.AppsPath,
				1,
			)
			if migratedPath != stack.ConfigFiles {
				composeApp, err = LoadComposeAppFromConfigFile(stack.ID, migratedPath)
			}

			if err != nil {
				// Both primary and migration paths failed. Attempt runtime reconciliation:
				// if Docker still has containers for this project, reconstruct a minimal
				// compose file from their labels so the dashboard can show the running app.
				recoveredPath, recoverErr := ReconcileAppFromDocker(ctx, stack.ID)
				if recoverErr != nil {
					logger.Warn("[RUNTIME] installed app has missing compose file — skipping (recovery also failed)",
						zap.String("id", stack.ID),
						zap.String("path", stack.ConfigFiles),
						zap.Error(err),
						zap.NamedError("recoverErr", recoverErr),
					)
					continue
				}
				composeApp, err = LoadComposeAppFromConfigFile(stack.ID, recoveredPath)
				if err != nil {
					logger.Warn("[RUNTIME] recovered compose file failed to load — skipping",
						zap.String("id", stack.ID),
						zap.String("recoveredPath", recoveredPath),
						zap.Error(err),
					)
					continue
				}
				logger.Info("[RECOVERY] app restored from Docker runtime", zap.String("id", stack.ID))
			}
		}

		result[stack.ID] = composeApp
	}

	return result, nil
}

func NewComposeService() *ComposeService {
	return &ComposeService{
		installationInProgress: sync.Map{},
	}
}

func baseInterpolationMap() map[string]string {
	return map[string]string{
		"DefaultUserName": common.DefaultUserName,
		"DefaultPassword": common.DefaultPassword,
		"PUID":            common.DefaultPUID,
		"PGID":            common.DefaultPGID,
		"TZ":              timeutils.GetSystemTimeZoneName(),
	}
}

func apiService() (api.Service, client.APIClient, error) {
	dockerCli, err := command.NewDockerCli()
	if err != nil {
		return nil, nil, err
	}

	if err := dockerCli.Initialize(&flags.ClientOptions{}); err != nil {
		return nil, nil, err
	}

	return compose.NewComposeService(dockerCli), dockerCli.Client(), nil
}

func ApiService() (api.Service, client.APIClient, error) {
	return apiService()
}

func cleanup(workDir string) {
	logger.Info("[INSTALL] cleaning up working dir", zap.String("path", workDir))
	if err := file.RMDir(workDir); err != nil {
		logger.Error("[INSTALL] failed to cleanup working dir", zap.Error(err), zap.String("path", workDir))
	}
}

// validateAppName ensures the app ID is safe for use as a Docker project name,
// a filesystem directory name, and a WebSocket event key.
func validateAppName(name string) error {
	if name == "" {
		return ErrComposeAppNameMissing
	}
	if !validAppNameRE.MatchString(name) {
		return ErrComposeAppNameInvalid
	}
	return nil
}

// reinjectNameAndExtensions adds the name: field and x-casaos/x-6dainas extension
// blocks back into compose YAML produced by yaml.Marshal(*types.Project).
//
// compose-go's types.Project.Name has a `yaml:"-"` tag so yaml.Marshal strips it.
// Extensions are also stripped. Without this, the on-disk compose file is anonymous
// (Docker Compose derives a random or directory-based project name) and installed
// apps lose their store metadata (icon, title, category).
func reinjectNameAndExtensions(composeYAML []byte, name string, extensions map[string]interface{}) []byte {
	var doc map[string]interface{}
	if err := yaml.Unmarshal(composeYAML, &doc); err != nil {
		logger.Warn("[INSTALL] failed to parse compose YAML for name/extension injection — writing without", zap.Error(err))
		return composeYAML
	}
	if doc == nil {
		doc = make(map[string]interface{})
	}
	if name != "" {
		doc["name"] = name
	}
	for k, v := range extensions {
		doc[k] = v
	}
	enriched, err := yaml.Marshal(doc)
	if err != nil {
		logger.Warn("[INSTALL] failed to re-marshal compose YAML with name/extensions — writing without", zap.Error(err))
		return composeYAML
	}
	return enriched
}
