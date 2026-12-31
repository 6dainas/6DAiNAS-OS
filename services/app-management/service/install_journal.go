package service

import (
	"context"
	stdjson "encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"github.com/IceWhaleTech/CasaOS-AppManagement/common"
	"github.com/IceWhaleTech/CasaOS-AppManagement/pkg/config"
	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"go.uber.org/zap"
)

// The running app installs are also recorded on disk (#54). A normal stop
// waits for them (#33), but after a crash or power cut the app would just be
// missing, with nothing telling the user why. At the next start, whatever is
// still recorded was interrupted, and is reported as a failed install.

var installJournalMu sync.Mutex

func installJournalPath() string {
	return filepath.Join(config.AppInfo.AppsPath, ".installing.json")
}

func readInstallJournal() []string {
	data, err := os.ReadFile(installJournalPath())
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			logger.Error("failed to read the list of running installs", zap.Error(err))
		}
		return nil
	}
	var apps []string
	if err := stdjson.Unmarshal(data, &apps); err != nil {
		logger.Error("failed to read the list of running installs", zap.Error(err))
		return nil
	}
	return apps
}

// writeInstallJournal only logs a failure: an install must not fail because
// it could not be recorded.
func writeInstallJournal(apps []string) {
	var err error
	if len(apps) == 0 {
		if err = os.Remove(installJournalPath()); errors.Is(err, fs.ErrNotExist) {
			err = nil
		}
	} else {
		var data []byte
		if data, err = stdjson.Marshal(apps); err == nil {
			err = platform.WriteFileAtomic(installJournalPath(), data, 0o600)
		}
	}
	if err != nil {
		logger.Error("failed to save the list of running installs", zap.Error(err))
	}
}

func recordInstall(appName string) {
	installJournalMu.Lock()
	defer installJournalMu.Unlock()
	if apps := readInstallJournal(); !slices.Contains(apps, appName) {
		writeInstallJournal(append(apps, appName))
	}
}

func forgetInstall(appName string) {
	installJournalMu.Lock()
	defer installJournalMu.Unlock()
	writeInstallJournal(slices.DeleteFunc(readInstallJournal(), func(a string) bool { return a == appName }))
}

// TakeInterruptedInstalls returns the apps whose install the previous process
// did not finish, and clears the record. Call it before serving requests.
func TakeInterruptedInstalls() []string {
	installJournalMu.Lock()
	defer installJournalMu.Unlock()
	apps := readInstallJournal()
	writeInstallJournal(nil)
	return apps
}

// ReportInterruptedInstalls sends the event of a failed install for each app.
func ReportInterruptedInstalls(ctx context.Context, apps []string) {
	for _, appName := range apps {
		logger.Error("the install of an app was interrupted", zap.String("name", appName))
		PublishEventWrapper(ctx, common.EventTypeAppInstallError, map[string]string{
			common.PropertyTypeAppName.Name: appName,
			common.PropertyTypeMessage.Name: "The install was interrupted because the NAS or the app service stopped. Please install the app again.",
		})
	}
}
