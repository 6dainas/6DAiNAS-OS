package service

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"github.com/IceWhaleTech/CasaOS-AppManagement/common"
	"github.com/IceWhaleTech/CasaOS-AppManagement/pkg/config"
	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"go.uber.org/zap"
)

// Apps after a restore (#199).
//
// A configuration backup holds the compose files of the apps, not their
// containers. Restored on a new NAS, the files are there but Docker knows
// none of the apps, so the UI shows none either. scripts/backup.sh names the
// restored apps in .restored; at the next start every one without containers
// is installed from its compose file. An app that fails, for example because
// an image can't be downloaded, stays in the file for the next start.

const (
	restoredAppsFile = ".restored"
	restoreAttempts  = 3
)

// restoreRetryDelay is the pause between attempts. A variable for the tests.
var restoreRetryDelay = 30 * time.Second

func restoredAppsPath() string {
	return filepath.Join(config.AppInfo.AppsPath, restoredAppsFile)
}

func readRestoredApps() []string {
	data, err := os.ReadFile(restoredAppsPath())
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			logger.Error("failed to read the list of restored apps", zap.Error(err))
		}
		return nil
	}
	apps := []string{}
	for _, name := range strings.Split(string(data), "\n") {
		// The names become paths below the apps folder.
		if name == "" || name != filepath.Base(name) || strings.HasPrefix(name, ".") {
			continue
		}
		apps = append(apps, name)
	}
	return apps
}

func writeRestoredApps(apps []string) {
	var err error
	if len(apps) == 0 {
		if err = os.Remove(restoredAppsPath()); errors.Is(err, fs.ErrNotExist) {
			err = nil
		}
	} else {
		err = platform.WriteFileAtomic(restoredAppsPath(), []byte(strings.Join(apps, "\n")+"\n"), 0o600)
	}
	if err != nil {
		logger.Error("failed to save the list of restored apps", zap.Error(err))
	}
}

// InstallRestoredApps starts the work in the background, if there is any.
func (s *ComposeService) InstallRestoredApps(ctx context.Context) {
	apps := readRestoredApps()
	if len(apps) == 0 {
		writeRestoredApps(nil)
		return
	}
	platform.Go(ctx, "install restored apps", func(ctx context.Context) {
		writeRestoredApps(installRestoredApps(ctx, apps, s.installedNames, s.installRestoredApp))
	})
}

// installRestoredApps returns the apps that are still not installed.
func installRestoredApps(
	ctx context.Context,
	apps []string,
	installed func(context.Context) (map[string]bool, error),
	install func(context.Context, string) error,
) []string {
	for attempt := 1; ; attempt++ {
		// Docker may still be starting.
		present, err := installed(ctx)
		if err != nil {
			logger.Error("failed to list the apps before installing the restored ones", zap.Error(err))
		} else {
			failed := []string{}
			for _, name := range apps {
				if present[name] {
					continue
				}
				if ctx.Err() != nil {
					failed = append(failed, name)
					continue
				}
				logger.Info("installing a restored app", zap.String("name", name))
				if err := install(ctx, name); errors.Is(err, fs.ErrNotExist) {
					logger.Info("a restored app has no compose file any more", zap.String("name", name))
				} else if err != nil {
					logger.Error("failed to install a restored app", zap.String("name", name), zap.Int("attempt", attempt), zap.Error(err))
					failed = append(failed, name)
				}
			}
			apps = failed
		}
		if len(apps) == 0 || attempt == restoreAttempts {
			return apps
		}
		select {
		case <-ctx.Done():
			return apps
		case <-time.After(restoreRetryDelay):
		}
	}
}

func (s *ComposeService) installedNames(ctx context.Context) (map[string]bool, error) {
	list, err := s.List(ctx)
	if err != nil {
		return nil, err
	}
	names := make(map[string]bool, len(list))
	for name := range list {
		names[name] = true
	}
	return names, nil
}

func (s *ComposeService) installRestoredApp(ctx context.Context, name string) error {
	// The user may have installed it from the store in the meantime.
	if _, loaded := s.installationInProgress.LoadOrStore(name, true); loaded {
		return nil
	}
	defer s.installationInProgress.Delete(name)

	composeFile := filepath.Join(config.AppInfo.AppsPath, name, common.ComposeYAMLFileName)
	if _, err := os.Stat(composeFile); err != nil {
		return err
	}
	composeApp, err := LoadComposeAppFromConfigFile(name, composeFile)
	if err != nil {
		return err
	}

	eventProperties := map[string]string{common.PropertyTypeAppName.Name: name}
	if err := composeApp.UpdateEventPropertiesFromStoreInfo(eventProperties); err != nil {
		logger.Info("failed to update event properties from store info", zap.Error(err), zap.String("name", name))
	}
	ctx = common.WithProperties(ctx, eventProperties)

	go PublishEventWrapper(ctx, common.EventTypeAppInstallBegin, nil)
	defer PublishEventWrapper(ctx, common.EventTypeAppInstallEnd, nil)

	if err := composeApp.PullAndInstall(ctx); err != nil {
		go PublishEventWrapper(ctx, common.EventTypeAppInstallError, map[string]string{
			common.PropertyTypeMessage.Name: err.Error(),
		})
		// Not wrapped: a missing device or image must not look like a
		// missing compose file.
		return errors.New(err.Error())
	}
	return nil
}
