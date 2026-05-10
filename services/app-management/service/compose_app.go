package service

import (
	"bytes"
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	v1 "github.com/iampmpksamy/6dainas-os/services/app-management/service/v1"

	"github.com/iampmpksamy/6dainas-os/services/app-management/codegen"
	"github.com/iampmpksamy/6dainas-os/services/app-management/common"
	"github.com/iampmpksamy/6dainas-os/services/app-management/pkg/config"
	"github.com/iampmpksamy/6dainas-os/services/app-management/pkg/docker"
	"github.com/iampmpksamy/6dainas-os/common/external"
	"github.com/iampmpksamy/6dainas-os/common/utils"
	"github.com/iampmpksamy/6dainas-os/common/utils/file"
	"github.com/iampmpksamy/6dainas-os/common/utils/logger"
	"github.com/iampmpksamy/6dainas-os/common/utils/port"
	"github.com/compose-spec/compose-go/cli"
	"github.com/compose-spec/compose-go/loader"
	"github.com/compose-spec/compose-go/types"
	composeCmd "github.com/docker/compose/v2/cmd/compose"

	"github.com/docker/compose/v2/cmd/formatter"
	"github.com/docker/compose/v2/pkg/api"
	"github.com/go-resty/resty/v2"
	"github.com/samber/lo"
	"go.uber.org/zap"
	"gopkg.in/yaml.v3"
)

type ComposeApp codegen.ComposeApp

func (a *ComposeApp) StoreInfo(includeApps bool) (*codegen.ComposeAppStoreInfo, error) {
	// prefer x-6dainas extension; fall back to x-casaos for CasaOS-compatible appstore compose files
	extensionKey := common.ComposeExtensionNameXCasaOS
	ex, ok := a.Extensions[extensionKey]
	if !ok {
		extensionKey = common.ComposeExtensionNameXCasaOSLegacy
		ex, ok = a.Extensions[extensionKey]
		if !ok {
			return nil, ErrComposeExtensionNameXCasaOSNotFound
		}
	}

	var storeInfo codegen.ComposeAppStoreInfo
	if err := loader.Transform(ex, &storeInfo); err != nil {
		logger.Error("Transform store info fail", zap.Error(err))
		return nil, err
	}

	// TODO refactor this with ComposeAppWithStoreInfo
	isUncontrolled, ok := a.Extensions[extensionKey].(map[string]interface{})[common.ComposeExtensionPropertyNameIsUncontrolled].(bool)
	if ok {
		storeInfo.IsUncontrolled = &isUncontrolled
	}

	// locate main app
	if storeInfo.Main == nil || *storeInfo.Main == "" {
		// if main app is not specified, use the first app
		for _, app := range a.Apps() {
			storeInfo.Main = &app.Name
			break
		}
	}

	if storeInfo.Scheme == nil || *storeInfo.Scheme == "" {
		storeInfo.Scheme = lo.ToPtr(codegen.Http)
	}

	if includeApps {
		apps := map[string]codegen.AppStoreInfo{}

		for _, app := range a.Apps() {
			appStoreInfo, err := app.StoreInfo()
			if err != nil {
				if err == ErrComposeExtensionNameXCasaOSNotFound {
					logger.Info("App does not have x-6dainas extension - skipping", zap.String("app", app.Name))
					continue
				}

				return nil, err
			}
			apps[app.Name] = appStoreInfo
		}

		storeInfo.Apps = &apps
	}

	return &storeInfo, nil
}

func (a *ComposeApp) AuthorType() codegen.StoreAppAuthorType {
	storeInfo, err := a.StoreInfo(false)
	if err != nil {
		return codegen.Unknown
	}

	if strings.EqualFold(storeInfo.Author, storeInfo.Developer) {
		return codegen.Official
	}
	if strings.EqualFold(storeInfo.Author, common.ComposeAppAuthorCasaOSTeam) {
		return codegen.ByCasaos
	}

	return codegen.Community
}

func (a *ComposeApp) SetStoreAppID(storeAppID string) (string, bool) {
	// Prefer x-6dainas extension; fall back to x-casaos (all 160 appstore apps use x-casaos).
	extension, ok := a.Extensions[common.ComposeExtensionNameXCasaOS]
	if !ok {
		extension, ok = a.Extensions[common.ComposeExtensionNameXCasaOSLegacy]
		if !ok {
			logger.Info("compose app does not have x-6dainas or x-casaos extension - might not be a compose app for 6DAiNAS-OS", zap.String("app", a.Name))
			return "", false
		}
	}

	composeAppStoreInfo, ok := extension.(map[string]interface{})
	if !ok {
		logger.Info("compose app does not have valid x-6dainas/x-casaos extension - might not be a compose app for 6DAiNAS-OS", zap.String("app", a.Name))
		return "", false
	}

	value, ok := composeAppStoreInfo[common.ComposeExtensionPropertyNameStoreAppID]
	if ok {
		currentStoreAppID, ok := value.(string)
		if ok {
			logger.Info("compose app already has store_app_id", zap.String("app", a.Name), zap.String("storeAppID", currentStoreAppID))
			return currentStoreAppID, true
		}
	}

	composeAppStoreInfo[common.ComposeExtensionPropertyNameStoreAppID] = storeAppID
	return storeAppID, true
}

func (a *ComposeApp) SetTitle(title, lang string) {
	if a.Extensions == nil {
		a.Extensions = make(map[string]interface{})
	}

	extension, ok := a.Extensions[common.ComposeExtensionNameXCasaOS]
	if !ok {
		extension = map[string]interface{}{}
		a.Extensions[common.ComposeExtensionNameXCasaOS] = extension
	}

	composeAppStoreInfo, ok := extension.(map[string]interface{})
	if !ok {
		logger.Info("compose app does not have valid x-6dainas extension - might not be a compose app for 6DAiNAS-OS", zap.String("app", a.Name))
		return
	}

	if _, ok := composeAppStoreInfo[common.ComposeExtensionPropertyNameTitle]; !ok {
		composeAppStoreInfo[common.ComposeExtensionPropertyNameTitle] = map[string]string{}
	}

	titleMap, ok := composeAppStoreInfo[common.ComposeExtensionPropertyNameTitle].(map[string]string)
	if !ok {
		logger.Info("compose app does not have valid title map in its x-6dainas extension - might not be a compose app for 6DAiNAS-OS", zap.String("app", a.Name))
		return
	}

	if _, ok := titleMap[lang]; !ok {
		titleMap[lang] = title
	}
}

func (a *ComposeApp) Update(ctx context.Context) error {
	if len(a.ComposeFiles) <= 0 {
		return ErrComposeFileNotFound
	}

	if len(a.ComposeFiles) > 1 {
		logger.Info("warning: multiple compose files found, only the first one will be used", zap.String("compose files", strings.Join(a.ComposeFiles, ",")))
	}

	storeInfo, err := a.StoreInfo(true)
	if err != nil {
		return err
	}

	if storeInfo == nil || storeInfo.StoreAppID == nil || *storeInfo.StoreAppID == "" {
		return ErrStoreInfoNotFound
	}

	storeComposeApp, err := MyService.AppStoreManagement().ComposeApp(*storeInfo.StoreAppID)
	if err != nil {
		return err
	}

	if storeComposeApp == nil {
		return ErrNotFoundInAppStore
	}

	localComposeAppServices := lo.Map(a.Services, func(service types.ServiceConfig, i int) string { return service.Name })
	storeComposeAppServices := lo.Map(storeComposeApp.Services, func(service types.ServiceConfig, i int) string { return service.Name })

	localAbsentOfStore, storeAbsentOfLocal := lo.Difference(localComposeAppServices, storeComposeAppServices)
	if len(localAbsentOfStore) > 0 {
		logger.Error("local compose app has container apps that are not present in store compose app, thus update is not possible", zap.Strings("absent", localAbsentOfStore))
		return ErrComposeAppNotMatch
	}

	if len(storeAbsentOfLocal) > 0 {
		logger.Error("store compose app has container apps that are not present in local compose app, thus update is not possible", zap.Strings("absent", storeAbsentOfLocal))
		return ErrComposeAppNotMatch
	}

	for _, service := range storeComposeApp.Services {
		localComposeAppService := a.App(service.Name)

		for _, tag := range common.NeedCheckDigestTags {
			if strings.HasSuffix(service.Image, tag) {
				// keep latest
			} else {
				localComposeAppService.Image = service.Image
			}
		}
	}

	// the code is need by stable diffusion.
	removeRuntime(a)

	newComposeYAML, err := yaml.Marshal(a)
	if err != nil {
		return err
	}

	// prepare for message bus events
	eventProperties := common.PropertiesFromContext(ctx)
	eventProperties[common.PropertyTypeAppName.Name] = a.Name

	if err := a.UpdateEventPropertiesFromStoreInfo(eventProperties); err != nil {
		logger.Info("failed to update event properties from store info", zap.Error(err), zap.String("name", a.Name))
	}

	go func(ctx context.Context) {
		go PublishEventWrapper(ctx, common.EventTypeAppUpdateBegin, nil)

		defer PublishEventWrapper(ctx, common.EventTypeAppUpdateEnd, nil)

		MyService.AppStoreManagement().StartUpgrade(a.Name)
		defer MyService.AppStoreManagement().FinishUpgrade(a.Name)

		if err := a.PullAndApply(ctx, newComposeYAML); err != nil {
			go PublishEventWrapper(ctx, common.EventTypeAppUpdateError, map[string]string{
				common.PropertyTypeMessage.Name: err.Error(),
			})

			logger.Error("failed to update compose app", zap.Error(err), zap.String("name", a.Name))
		}
	}(ctx)

	return nil
}

// TODO rename the function to service and add error return value
func (a *ComposeApp) App(name string) *App {
	if name == "" {
		return nil
	}

	for i, service := range a.Services {
		if service.Name == name {
			return (*App)(&a.Services[i])
		}
	}

	return nil
}

func (a *ComposeApp) Apps() map[string]*App {
	apps := make(map[string]*App)

	for i, service := range a.Services {
		apps[service.Name] = (*App)(&a.Services[i])
	}

	return apps
}

func (a *ComposeApp) MainService() (*App, error) {
	storeInfo, err := a.StoreInfo(false)
	if err != nil {
		return nil, err
	}

	if storeInfo.Main == nil || *storeInfo.Main == "" {
		return nil, ErrMainServiceNotSpecified
	}

	return a.App(*storeInfo.Main), nil
}

func (a *ComposeApp) MainTag() (string, error) {
	mainService, err := a.MainService()
	if err != nil {
		return "", err
	}
	_, newTag := docker.ExtractImageAndTag(mainService.Image)

	return newTag, nil
}

func (a *ComposeApp) Containers(ctx context.Context) (map[string][]api.ContainerSummary, error) {
	service, dockerClient, err := apiService()
	if err != nil {
		return nil, err
	}
	defer dockerClient.Close()

	containers, err := service.Ps(ctx, a.Name, api.PsOptions{
		All: true,
	})
	if err != nil {
		return nil, err
	}

	// it is possible a `service` contains multiple containers.
	// See https://docs.docker.com/compose/compose-file/deploy/#replicas
	return lo.GroupBy(containers, func(container api.ContainerSummary) string {
		return container.Service
	}), nil
}

func (a *ComposeApp) Pull(ctx context.Context) error {
	// pull — each image pull runs under a per-image deadline derived from the
	// parent context so a stalled Docker daemon does not block forever.
	serviceNum := len(a.Services)

	for i, app := range a.Services {
		if err := func() error {
			go PublishEventWrapper(ctx, common.EventTypeImagePullBegin, map[string]string{
				common.PropertyTypeImageName.Name: app.Image,
			})

			defer PublishEventWrapper(ctx, common.EventTypeImagePullEnd, map[string]string{
				common.PropertyTypeImageName.Name: app.Image,
			})

			// Wrap the pull in a per-image timeout (30 minutes). Large images can
			// take many minutes; 30 min is generous but prevents infinite hangs that
			// leave partial overlay2 layers and a stuck install goroutine.
			pullCtx, pullCancel := context.WithTimeout(ctx, 30*time.Minute)
			defer pullCancel()

			if err := docker.PullImage(pullCtx, app.Image, func(out io.ReadCloser) {
				pullImageProgress(ctx, out, "INSTALL", serviceNum, i+1)
			}); err != nil {
				go PublishEventWrapper(ctx, common.EventTypeImagePullError, map[string]string{
					common.PropertyTypeImageName.Name: app.Image,
					common.PropertyTypeMessage.Name:   err.Error(),
				})
				// Propagate the pull error so PullAndInstall can abort and rollback.
				// Previously this returned nil, silently continuing with a missing image
				// and producing a container that immediately exits.
				return fmt.Errorf("image pull failed for %s: %w", app.Image, err)
			}

			return nil
		}(); err != nil {
			return err
		}
	}

	return nil
}

func (a *ComposeApp) injectEnvVariableToComposeApp() {
	for _, service := range a.Services {
		for k, v := range config.Global {
			// if there is same name var declared in environment in compose yaml
			// we should not reassign a value to it.
			if service.Environment[k] == nil {
				service.Environment[k] = utils.Ptr(v)
			}
		}
	}
}

func (a *ComposeApp) Up(ctx context.Context, service api.Service) error {
	a.injectEnvVariableToComposeApp()

	if err := service.Up(ctx, (*codegen.ComposeApp)(a), api.UpOptions{
		Start: api.StartOptions{
			CascadeStop: true,
			Wait:        true,
		},
	}); err != nil {
		logger.Error("failed to start original compose app", zap.Error(err), zap.String("name", a.Name))
		return err
	}
	return nil
}

func (a *ComposeApp) UpWithCheckRequire(ctx context.Context, service api.Service) error {
	// prepare source path for volumes if not exist
	for i, app := range a.Services {
		for _, volume := range app.Volumes {
			if _, ok := a.Volumes[volume.Source]; ok {
				// this is a internal volume, so skip.
				continue
			}

			path := volume.Source
			if err := file.IsNotExistMkDir(path); err != nil {
				go PublishEventWrapper(ctx, common.EventTypeContainerStartError, map[string]string{
					common.PropertyTypeMessage.Name: err.Error(),
				})
				return err
			}
		}

		// check if each required device exists
		deviceMapFiltered := []string{}
		for _, deviceMap := range app.Devices {
			devicePath := strings.SplitN(deviceMap, ":", 2)[0]
			if file.CheckNotExist(devicePath) {
				logger.Info("device not found", zap.String("device", devicePath))
				continue
			}
			deviceMapFiltered = append(deviceMapFiltered, deviceMap)
		}
		a.Services[i].Devices = deviceMapFiltered
	}

	if err := a.Up(ctx, service); err != nil {
		go PublishEventWrapper(ctx, common.EventTypeContainerStartError, map[string]string{
			common.PropertyTypeMessage.Name: err.Error(),
		})
		return err
	}
	return nil
}

func (a *ComposeApp) PullAndApply(ctx context.Context, newComposeYAML []byte) error {
	// backup current compose file (atomic copy via temp file)
	currentComposeFile := a.ComposeFiles[0]
	backupComposeFile := currentComposeFile + ".bak"

	// Read original for atomic backup; preserve byte-for-byte including x-casaos blocks.
	origBytes, err := os.ReadFile(currentComposeFile)
	if err != nil {
		return fmt.Errorf("failed to read current compose file for backup: %w", err)
	}
	if err := os.WriteFile(backupComposeFile, origBytes, 0o600); err != nil {
		return fmt.Errorf("failed to write compose backup: %w", err)
	}

	// start compose app
	composeService, dockerClient, err := apiService()
	if err != nil {
		return err
	}
	defer dockerClient.Close()

	success := false

	defer func() {
		if !success {
			// Restore original compose file from backup (which retains x-casaos extensions).
			if err := os.WriteFile(currentComposeFile, origBytes, 0o600); err != nil {
				logger.Error("failed to restore original compose file from backup",
					zap.Error(err), zap.String("dst", currentComposeFile))
				return
			}

			rollbackCtx, rollbackCancel := context.WithTimeout(context.Background(), 3*time.Minute)
			defer rollbackCancel()
			if err := a.Up(rollbackCtx, composeService); err != nil {
				logger.Error("failed to restart original compose app after rollback",
					zap.Error(err), zap.String("name", a.Name))
			}
		}
		// Always remove the backup once the operation is resolved.
		_ = os.Remove(backupComposeFile)
	}()

	// Ensure the new YAML has name and x-casaos injected before writing.
	// newComposeYAML may have come from GenerateYAMLFromComposeApp (now fixed)
	// or directly from the HTTP request body. Parse to extract name and extensions
	// so reinjectNameAndExtensions can guarantee completeness.
	//
	// If the newComposeYAML already has name: and extensions (e.g. raw YAML from
	// request), reinjectNameAndExtensions is a no-op for those keys.
	newApp, parseErr := NewComposeAppFromYAML(newComposeYAML, true, true)
	if parseErr == nil && newApp != nil {
		newComposeYAML = reinjectNameAndExtensions(newComposeYAML, newApp.Name, newApp.Extensions)
	}

	// Atomic write: temp file + rename.
	tmpCompose := currentComposeFile + ".new"
	if err := os.WriteFile(tmpCompose, newComposeYAML, 0o600); err != nil {
		return fmt.Errorf("failed to write new compose file: %w", err)
	}
	if err := os.Rename(tmpCompose, currentComposeFile); err != nil {
		_ = os.Remove(tmpCompose)
		return fmt.Errorf("failed to atomically replace compose file: %w", err)
	}

	newComposeApp, err := LoadComposeAppFromConfigFile(a.Name, currentComposeFile)
	if err != nil {
		return err
	}

	if err := newComposeApp.Pull(ctx); err != nil {
		return err
	}

	go PublishEventWrapper(ctx, common.EventTypeContainerStartBegin, nil)

	defer PublishEventWrapper(ctx, common.EventTypeContainerStartEnd, nil)

	err = newComposeApp.UpWithCheckRequire(ctx, composeService)
	if err == nil {
		success = true
	}
	return err
}

func (a *ComposeApp) Create(ctx context.Context, options api.CreateOptions, service api.Service) error {
	a.injectEnvVariableToComposeApp()
	return service.Create(ctx, (*codegen.ComposeApp)(a), api.CreateOptions{})
}

func (a *ComposeApp) PullAndInstall(ctx context.Context) error {
	composeService, dockerClient, err := apiService()
	if err != nil {
		return err
	}
	defer dockerClient.Close()

	// pull
	if err := a.Pull(ctx); err != nil {
		return err
	}

	// created tracks whether Create() succeeded so the deferred rollback knows
	// whether it needs to tear down containers on Start() failure.
	created := false

	// create
	if err := func() error {
		go PublishEventWrapper(ctx, common.EventTypeContainerCreateBegin, nil)

		defer PublishEventWrapper(ctx, common.EventTypeContainerCreateEnd, nil)

		for i, app := range a.Services {
			// prepare source path for volumes if not exist
			for _, volume := range app.Volumes {
				if _, ok := a.Volumes[volume.Source]; ok {
					// this is a internal volume, so skip.
					continue
				}

				path := volume.Source
				if err := file.IsNotExistMkDir(path); err != nil {
					go PublishEventWrapper(ctx, common.EventTypeContainerCreateError, map[string]string{
						common.PropertyTypeMessage.Name: err.Error(),
					})
					return err
				}
			}

			// check if each required device exists
			deviceMapFiltered := []string{}
			for _, deviceMap := range app.Devices {
				devicePath := strings.SplitN(deviceMap, ":", 2)[0]
				if file.CheckNotExist(devicePath) {
					logger.Info("device not found", zap.String("device", devicePath))
					continue
				}
				deviceMapFiltered = append(deviceMapFiltered, deviceMap)
			}
			a.Services[i].Devices = deviceMapFiltered
		}

		if err := a.Create(ctx, api.CreateOptions{}, composeService); err != nil {
			go PublishEventWrapper(ctx, common.EventTypeContainerCreateError, map[string]string{
				common.PropertyTypeMessage.Name: err.Error(),
			})
			return err
		}

		created = true
		return nil
	}(); err != nil {
		return err
	}

	go PublishEventWrapper(ctx, common.EventTypeContainerStartBegin, nil)

	defer PublishEventWrapper(ctx, common.EventTypeContainerStartEnd, nil)

	if err := composeService.Start(ctx, a.Name, api.StartOptions{
		CascadeStop: true,
		Wait:        true,
	}); err != nil {
		go PublishEventWrapper(ctx, common.EventTypeContainerStartError, map[string]string{
			common.PropertyTypeMessage.Name: err.Error(),
		})

		// Rollback: tear down the created-but-not-started containers so we do
		// not leave orphaned "created" containers that confuse future installs
		// and block port/volume re-use. Use a fresh background context because
		// the install ctx may have been cancelled (e.g. HTTP request closed).
		if created {
			cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cleanCancel()
			if downErr := composeService.Down(cleanCtx, a.Name, api.DownOptions{
				RemoveOrphans: true,
				Images:        "local",
				Volumes:       false,
			}); downErr != nil {
				logger.Error("[INSTALL] rollback after Start() failure: Down() also failed",
					zap.String("app", a.Name), zap.Error(downErr))
			} else {
				logger.Info("[INSTALL] rollback after Start() failure: containers removed",
					zap.String("app", a.Name))
			}
		}

		return err
	}

	return nil
}

func (a *ComposeApp) Uninstall(ctx context.Context, deleteConfigFolder bool) error {
	composeService, dockerClient, err := apiService()
	if err != nil {
		return err
	}
	defer dockerClient.Close()

	// stop
	if err := func() error {
		go PublishEventWrapper(ctx, common.EventTypeContainerStopBegin, nil)

		defer PublishEventWrapper(ctx, common.EventTypeContainerStopEnd, nil)

		if err := composeService.Stop(ctx, a.Name, api.StopOptions{}); err != nil {
			go PublishEventWrapper(ctx, common.EventTypeContainerStopError, map[string]string{
				common.PropertyTypeMessage.Name: err.Error(),
			})

			return err
		}

		return nil
	}(); err != nil {
		return err
	}

	// remove
	go PublishEventWrapper(ctx, common.EventTypeContainerRemoveBegin, nil)

	defer PublishEventWrapper(ctx, common.EventTypeContainerRemoveEnd, nil)

	if err := composeService.Down(ctx, a.Name, api.DownOptions{
		RemoveOrphans: true,
		Images:        "all",
		Volumes:       true,
	}); err != nil {
		go PublishEventWrapper(ctx, common.EventTypeImageRemoveError, map[string]string{
			common.PropertyTypeMessage.Name: err.Error(),
		})

		return err
	}

	// Remove working directory (compose file, metadata.json, .install-lock, .bak, etc.)
	// If RMDir fails, the compose file survives and the app re-appears in List()
	// after the next boot. Log the error but do not fail the uninstall — the
	// Docker project is already gone which is the critical part.
	if err := file.RMDir(a.WorkingDir); err != nil {
		logger.Error("[UNINSTALL] failed to remove working directory — orphaned compose file may cause ghost app on dashboard",
			zap.Error(err), zap.String("path", a.WorkingDir))
		go PublishEventWrapper(ctx, common.EventTypeImageRemoveError, map[string]string{
			common.PropertyTypeMessage.Name: err.Error(),
		})
		// Best-effort: remove just the compose file so Docker Compose cannot reload it.
		for _, composeFile := range a.ComposeFiles {
			if rmErr := os.Remove(composeFile); rmErr == nil {
				logger.Info("[UNINSTALL] removed compose file to prevent ghost app", zap.String("path", composeFile))
			}
		}
	}

	if !deleteConfigFolder {
		return nil
	}

	for _, app := range a.Services {
		for _, volume := range app.Volumes {
			if strings.Contains(volume.Source, a.Name) {
				path := filepath.Join(strings.Split(volume.Source, a.Name)[0], a.Name)
				if err := file.RMDir(path); err != nil {
					logger.Error("failed to remove compose app config folder", zap.Error(err), zap.String("path", path))

					go PublishEventWrapper(ctx, common.EventTypeImageRemoveError, map[string]string{
						common.PropertyTypeMessage.Name: err.Error(),
					})
				}
			}
		}
	}

	return nil
}

func (a *ComposeApp) Apply(ctx context.Context, newComposeYAML []byte) error {
	// compare new ComposeApp with current ComposeApp
	if getNameFrom(newComposeYAML) != a.Name {
		return ErrComposeAppNotMatch
	}

	newComposeApp, err := NewComposeAppFromYAML(newComposeYAML, true, true)
	if err != nil {
		return err
	}

	if len(a.ComposeFiles) <= 0 {
		return ErrComposeFileNotFound
	}

	if len(a.ComposeFiles) > 1 {
		logger.Info("warning: multiple compose files found, only the first one will be used", zap.String("compose files", strings.Join(a.ComposeFiles, ",")))
	}

	// prepare for message bus events
	eventProperties := common.PropertiesFromContext(ctx)
	eventProperties[common.PropertyTypeAppName.Name] = a.Name

	// prepare for message bus events
	if err := newComposeApp.UpdateEventPropertiesFromStoreInfo(eventProperties); err != nil {
		logger.Info("failed to update event properties from store info", zap.Error(err), zap.String("name", a.Name))
	}

	go func(ctx context.Context) {
		go PublishEventWrapper(ctx, common.EventTypeAppApplyChangesBegin, nil)

		defer PublishEventWrapper(ctx, common.EventTypeAppApplyChangesEnd, nil)

		if err := a.PullAndApply(ctx, newComposeYAML); err != nil {
			go PublishEventWrapper(ctx, common.EventTypeAppApplyChangesError, map[string]string{
				common.PropertyTypeMessage.Name: err.Error(),
			})

			logger.Error("failed to apply changes to compose app", zap.Error(err), zap.String("name", a.Name))
		}
	}(ctx)

	return nil
}

func (a *ComposeApp) SetStatus(ctx context.Context, status codegen.RequestComposeAppStatus) error {
	service, dockerClient, err := apiService()
	if err != nil {
		return err
	}
	defer dockerClient.Close()

	eventProperties := common.PropertiesFromContext(ctx)
	eventProperties[common.PropertyTypeAppName.Name] = a.Name

	switch status {
	case codegen.RequestComposeAppStatusStart:
		go func(ctx context.Context) {
			go PublishEventWrapper(ctx, common.EventTypeAppStartBegin, nil)

			defer PublishEventWrapper(ctx, common.EventTypeAppStartEnd, nil)

			// to make sure the container is stopped
			// timeout is 20s
			for index := 0; index < 10; index++ {
				containerSummarys, err := service.Ps(ctx, a.Name, api.PsOptions{
					All: true,
				})
				if err != nil {
					logger.Error("failed to get compose app info", zap.Error(err), zap.String("name", a.Name))
				}
				isContainerExited := true
				for _, containerSummary := range containerSummarys {
					// to make sure every service of the container is stopped
					// I think "exited" can be replace by constant value.
					isContainerExited = isContainerExited && (containerSummary.State == "exited")
				}
				if isContainerExited {
					break
				}
				time.Sleep(2 * time.Second)
			}

			if err := service.Start(ctx, a.Name, api.StartOptions{
				CascadeStop: true,
				Wait:        true,
			}); err != nil {
				go PublishEventWrapper(ctx, common.EventTypeAppStartError, map[string]string{
					common.PropertyTypeMessage.Name: err.Error(),
				})

				logger.Error("failed to start compose app", zap.Error(err), zap.String("name", a.Name))
			}
		}(ctx)
	case codegen.RequestComposeAppStatusStop:
		go func(ctx context.Context) {
			go PublishEventWrapper(ctx, common.EventTypeAppStopBegin, nil)

			defer PublishEventWrapper(ctx, common.EventTypeAppStopEnd, nil)

			if err := service.Stop(ctx, a.Name, api.StopOptions{}); err != nil {
				go PublishEventWrapper(ctx, common.EventTypeAppStopError, map[string]string{
					common.PropertyTypeMessage.Name: err.Error(),
				})

				logger.Error("failed to stop compose app", zap.Error(err), zap.String("name", a.Name))
			}
		}(ctx)
	case codegen.RequestComposeAppStatusRestart:
		go func(ctx context.Context) {
			go PublishEventWrapper(ctx, common.EventTypeAppRestartBegin, nil)

			defer PublishEventWrapper(ctx, common.EventTypeAppRestartEnd, nil)

			if err := service.Restart(ctx, a.Name, api.RestartOptions{}); err != nil {
				go PublishEventWrapper(ctx, common.EventTypeAppRestartError, map[string]string{
					common.PropertyTypeMessage.Name: err.Error(),
				})

				logger.Error("failed to restart compose app", zap.Error(err), zap.String("name", a.Name))
			}
		}(ctx)
	default:
		return ErrInvalidComposeAppStatus
	}

	return nil
}

func (a *ComposeApp) Logs(ctx context.Context, lines int) ([]byte, error) {
	service, dockerClient, err := apiService()
	if err != nil {
		return nil, err
	}
	defer dockerClient.Close()

	var buf bytes.Buffer

	consumer := formatter.NewLogConsumer(ctx, &buf, &buf, false, true, false)

	if err := service.Logs(ctx, a.Name, consumer, api.LogOptions{
		Project:  (*codegen.ComposeApp)(a),
		Services: lo.Map(a.Services, func(s types.ServiceConfig, i int) string { return s.Name }),
		Follow:   false,
		Tail:     lo.If(lines < 0, "all").Else(strconv.Itoa(lines)),
	}); err != nil {
		return nil, err
	}

	return buf.Bytes(), nil
}

func (a *ComposeApp) GetPortsInUse() (*codegen.ComposeAppValidationErrorsPortsInUse, error) {
	tcpPorts, udpPorts, err := port.ListPortsInUse()
	if err != nil {
		return nil, err
	}

	allPortsInUse := lo.Union(tcpPorts, udpPorts)

	tcpPortInUse := []string{}
	udpPortInUse := []string{}

	for _, s := range a.Services {
		for _, p := range s.Ports {
			if lo.ContainsBy(allPortsInUse, func(portInUse int) bool { return strconv.Itoa(portInUse) == p.Published }) {
				switch strings.ToLower(p.Protocol) {
				case "tcp":
					tcpPortInUse = append(tcpPortInUse, p.Published)
				case "udp":
					udpPortInUse = append(udpPortInUse, p.Published)
				}
			}
		}
	}

	if len(tcpPortInUse) == 0 && len(udpPortInUse) == 0 {
		return nil, nil
	}

	portsInUse := struct {
		TCP *codegen.PortList "json:\"TCP,omitempty\""
		UDP *codegen.PortList "json:\"UDP,omitempty\""
	}{TCP: &tcpPortInUse, UDP: &udpPortInUse}

	return &codegen.ComposeAppValidationErrorsPortsInUse{PortsInUse: &portsInUse}, nil
}

// Try to update AppIcon and AppTitle in given event properties from store info
func (a *ComposeApp) UpdateEventPropertiesFromStoreInfo(eventProperties map[string]string) error {
	if eventProperties == nil {
		return fmt.Errorf("event properties is nil")
	}

	storeInfo, err := a.StoreInfo(false)
	if err != nil {
		return err
	}

	eventProperties[common.PropertyTypeAppIcon.Name] = storeInfo.Icon

	if storeInfo.Title == nil {
		return fmt.Errorf("compose app title not found in store info")
	}

	titles, err := json.Marshal(storeInfo.Title)
	if err != nil {
		return err
	}

	eventProperties[common.PropertyTypeAppTitle.Name] = string(titles)

	return nil
}

func (a *ComposeApp) HealthCheck() (bool, error) {
	storeInfo, err := a.StoreInfo(false)
	if err != nil {
		return false, err
	}

	scheme := "http"
	if storeInfo.Scheme != nil && *storeInfo.Scheme != "" {
		scheme = string(*storeInfo.Scheme)
	}

	hostname := common.Localhost
	if storeInfo.Hostname != nil && *storeInfo.Hostname != "" {
		hostname = *storeInfo.Hostname
	}

	url := fmt.Sprintf(
		"%s://%s:%s/%s",
		scheme,
		hostname,
		storeInfo.PortMap,
		strings.TrimLeft(storeInfo.Index, "/"),
	)

	logger.Info("checking compose app health at the specified web port...", zap.String("name", a.Name), zap.Any("url", url))

	client := resty.New()
	client.SetTimeout(30 * time.Second)
	client.SetHeader("Accept", "text/html")
	// ignore ssl error
	client.SetTLSClientConfig(&tls.Config{InsecureSkipVerify: true})
	response, err := client.R().Get(url)
	if err != nil {
		logger.Error("failed to check container health", zap.Error(err), zap.String("name", a.Name))
		return false, err
	}
	if response.StatusCode() == http.StatusOK || response.StatusCode() == http.StatusUnauthorized {
		return true, nil
	}

	logger.Error("compose app health check failed at the specified web port", zap.Any("name", a.Name), zap.Any("url", url), zap.String("status", fmt.Sprint(response.StatusCode())))
	return false, nil
}

func LoadComposeAppFromConfigFile(appID string, configFile string) (*ComposeApp, error) {
	options := composeCmd.ProjectOptions{
		ProjectDir:  filepath.Dir(configFile),
		ProjectName: appID,
	}

	env := []string{fmt.Sprintf("%s=%s", "AppID", appID)}
	for k, v := range baseInterpolationMap() {
		env = append(env, fmt.Sprintf("%s=%s", k, v))
	}

	// load project
	project, err := options.ToProject(
		nil,
		nil,
		cli.WithWorkingDirectory(options.ProjectDir), // this has to be the first option, otherwise it will assume the dir where this program is running is the working directory.

		cli.WithOsEnv,
		cli.WithDotEnv,
		cli.WithEnv(env),
		cli.WithConfigFileEnv,
		cli.WithDefaultConfigPath,
		cli.WithEnvFiles(options.EnvFiles...),
		cli.WithName(options.ProjectName),
	)

	return (*ComposeApp)(project), err
}

var gpuCache *([]external.GPUInfo) = nil

func removeRuntime(a *ComposeApp) {
	if config.RemoveRuntimeIfNoNvidiaGPUFlag {

		// if gpuCache is nil, it means it is first time fetching gpu info
		if gpuCache == nil {
			value, err := external.GPUInfoList()
			if err != nil {
				gpuCache = &([]external.GPUInfo{})
			} else {
				gpuCache = &value
			}

			// without nvidia-smi 	// no gpu or first time fetching gpu info failed
		}
		if len(*gpuCache) == 0 {
			for i := range a.Services {
				a.Services[i].Runtime = ""
			}
		}
	}
}

// sanitizeComposeName converts a human-readable string into a valid Docker Compose
// project name: lowercase, non-[a-z0-9_] runs replaced by a single hyphen, leading
// and trailing hyphens stripped, capped at 63 characters. Returns "" when no valid
// characters remain.
func sanitizeComposeName(title string) string {
	s := strings.ToLower(strings.TrimSpace(title))
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '_':
			out = append(out, c)
		default:
			if len(out) > 0 && out[len(out)-1] != '-' {
				out = append(out, '-')
			}
		}
	}
	// Strip trailing hyphen left by the loop
	for len(out) > 0 && out[len(out)-1] == '-' {
		out = out[:len(out)-1]
	}
	result := string(out)
	if len(result) > 63 {
		result = strings.TrimRight(result[:63], "-")
	}
	return result
}

// inferNameFromYAML attempts to derive a valid compose project name from YAML that
// lacks a top-level name: field. Checks in order:
//  1. x-6dainas / x-casaos extension title (custom, en_us, en)
//  2. First service container_name
//  3. First service key
//
// Returns "" when no suitable name can be found.
func inferNameFromYAML(composeYAML []byte) string {
	var doc map[string]interface{}
	if err := yaml.Unmarshal(composeYAML, &doc); err != nil || doc == nil {
		return ""
	}

	for _, extKey := range []string{
		common.ComposeExtensionNameXCasaOS,
		common.ComposeExtensionNameXCasaOSLegacy,
	} {
		ext, ok := doc[extKey].(map[string]interface{})
		if !ok {
			continue
		}
		titleMap, ok := ext["title"].(map[string]interface{})
		if !ok {
			continue
		}
		for _, lang := range []string{"custom", "en_us", "en"} {
			if t, ok := titleMap[lang].(string); ok {
				if s := sanitizeComposeName(t); s != "" {
					return s
				}
			}
		}
	}

	svcs, ok := doc["services"].(map[string]interface{})
	if !ok {
		return ""
	}
	for svcName, svcRaw := range svcs {
		if svc, ok := svcRaw.(map[string]interface{}); ok {
			if cn, ok := svc["container_name"].(string); ok {
				if s := sanitizeComposeName(cn); s != "" {
					return s
				}
			}
		}
		if s := sanitizeComposeName(svcName); s != "" {
			return s
		}
	}
	return ""
}

// injectNameIntoYAML sets the top-level name: key in compose YAML.
// Used to heal nameless YAML before it is parsed by compose-go.
func injectNameIntoYAML(composeYAML []byte, name string) []byte {
	var doc map[string]interface{}
	if err := yaml.Unmarshal(composeYAML, &doc); err != nil || doc == nil {
		return composeYAML
	}
	doc["name"] = name
	out, err := yaml.Marshal(doc)
	if err != nil {
		return composeYAML
	}
	return out
}

func NewComposeAppFromYAML(yaml []byte, skipInterpolation, skipValidation bool) (*ComposeApp, error) {
	// If name: is absent or empty, attempt to infer one from extension title or
	// service name before allocating any resources. This handles:
	//   - Manual GUI installs (frontend form fills title but may omit name:)
	//   - Imported CasaOS appstore compose files (may predate the name: requirement)
	//   - Recovered compose files reconstructed by the runtime reconciliation engine
	// If no name can be inferred, reject early so the install fails cleanly.
	if getNameFrom(yaml) == "" {
		if inferred := inferNameFromYAML(yaml); inferred != "" {
			yaml = injectNameIntoYAML(yaml, inferred)
			logger.Info("[INSTALL] auto-inferred missing compose name", zap.String("inferred", inferred))
		} else {
			return nil, ErrComposeAppNameMissing
		}
	}

	tmpWorkingDir, err := os.MkdirTemp("", "6dainas-compose-app-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmpWorkingDir)

	// the WEBUI_PORT interpolate will tiger twice. In `pulished` and `port-map`.
	// So we need to promise multiple WEBUI_PORT interpolate is a same value.
	port, _ := port.GetAvailablePort("tcp")

	project, err := loader.Load(
		types.ConfigDetails{
			ConfigFiles: []types.ConfigFile{
				{
					Content: []byte(yaml),
				},
			},
			Environment: map[string]string{},

			// need to set a working dir because loader/normalize.go from github.com/compose-spec/compose-go makes
			// wrong assumption that the working dir is the same as the dir where this program is launched.
			WorkingDir: tmpWorkingDir,
		},
		func(o *loader.Options) {
			o.SkipInterpolation = skipInterpolation
			o.SkipValidation = skipValidation

			o.Interpolate.LookupValue = func(key string) (string, bool) {
				switch key {
				case "WEBUI_PORT":
					fmt.Printf("WEBUI_PORT is not specified, using %d\n", port)
					return strconv.Itoa(port), true
				}

				for k := range baseInterpolationMap() {
					if k == key {
						// example:  TZ => $TZ
						// we didn't want to interpolate base interpolation value.
						// they should be interpolated in LoadComposeAppFromConfig
						return fmt.Sprintf("$%s", k), true
					}
				}
				// the function may can to replace the above code.
				value, ok := os.LookupEnv(key)
				if ok {
					return value, true
				} else {
					return fmt.Sprintf("$%s", key), true
				}
			}

			// Name presence was validated at function entry; this branch is unreachable.
			// Kept as a safety net: if compose-go strips the name during loading,
			// the install will fail at validateAppName() in Install() rather than
			// silently creating a container with an autogenerated project name.
			if getNameFrom(yaml) == "" {
				logger.Error("[INSTALL] compose app name unexpectedly missing after pre-check — rejecting")
				o.SetProjectName("invalid-unnamed-app", false)
			}
		},
	)
	if err != nil {
		return nil, err
	}

	composeApp := (*ComposeApp)(project)

	if composeApp.Extensions == nil {
		composeApp.Extensions = map[string]interface{}{}
	}

	storeInfo, err := composeApp.StoreInfo(false)

	if err != nil || storeInfo == nil || storeInfo.Title == nil {
		logger.Info("compose app does not have store info with title set, re-using app name as title", zap.String("app", composeApp.Name))
		composeApp.SetTitle(composeApp.Name, common.DefaultLanguage)
	}

	removeRuntime(composeApp)

	// pass icon information to v1 label for backward compatibility, because we are
	// still using `func getContainerStats()` from `container.go` to get container stats
	// (we are being lazy to upgrade that v1 API to v2 - please help if you can :D)
	if err == nil && storeInfo != nil && storeInfo.Icon != "" {
		for i := range composeApp.Services {
			if composeApp.Services[i].Labels == nil {
				composeApp.Services[i].Labels = map[string]string{}
			}
			composeApp.Services[i].Labels[v1.V1LabelIcon] = storeInfo.Icon
		}
	}

	return composeApp, nil
}

func getNameFrom(composeYAML []byte) string {
	// Strip Windows CRLF so trailing \r doesn't silently corrupt the slug
	// (e.g. "adguard-home\r" would pass the non-empty check but become an
	// invalid Docker project name and survive until container creation fails).
	cleaned := bytes.ReplaceAll(composeYAML, []byte("\r\n"), []byte("\n"))
	cleaned = bytes.ReplaceAll(cleaned, []byte("\r"), []byte("\n"))

	var baseStructure struct {
		Name string `yaml:"name"`
	}

	if err := yaml.Unmarshal(cleaned, &baseStructure); err != nil {
		return ""
	}

	return strings.TrimSpace(baseStructure.Name)
}

func (a *ComposeApp) SetUncontrolled(uncontrolled bool) error {
	extensionKey := common.ComposeExtensionNameXCasaOS
	xCasaos := a.Extensions[extensionKey]
	if xCasaos == nil {
		extensionKey = common.ComposeExtensionNameXCasaOSLegacy
		xCasaos = a.Extensions[extensionKey]
	}
	xCasaosMap, ok := xCasaos.(map[string]interface{})
	if !ok {
		logger.Error("failed to get map compose app extensions", zap.String("composeAppID", a.Name))
		return ErrComposeExtensionNameXCasaOSNotFound
	}
	xCasaosMap[common.ComposeExtensionPropertyNameIsUncontrolled] = uncontrolled
	a.Extensions[extensionKey] = xCasaosMap
	return nil
}
