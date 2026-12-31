package service

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/IceWhaleTech/CasaOS-AppManagement/pkg/config"
	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"gotest.tools/v3/assert"
)

func useAppsPath(t *testing.T) {
	t.Helper()
	logger.LogInitConsoleOnly()
	old := config.AppInfo.AppsPath
	config.AppInfo.AppsPath = t.TempDir()
	t.Cleanup(func() { config.AppInfo.AppsPath = old })
}

// #54: an install cut off by a crash is still known at the next start.
func TestInterruptedInstallsAreReportedOnce(t *testing.T) {
	useAppsPath(t)
	assert.Equal(t, len(TakeInterruptedInstalls()), 0)

	recordInstall("jellyfin")
	recordInstall("immich")
	recordInstall("immich")
	forgetInstall("jellyfin") // finished

	assert.DeepEqual(t, TakeInterruptedInstalls(), []string{"immich"})
	assert.Equal(t, len(TakeInterruptedInstalls()), 0)
}

func TestInstallJournalIgnoresADamagedFile(t *testing.T) {
	useAppsPath(t)
	assert.NilError(t, os.WriteFile(filepath.Join(config.AppInfo.AppsPath, ".installing.json"), []byte("{"), 0o600))
	recordInstall("immich")
	assert.DeepEqual(t, TakeInterruptedInstalls(), []string{"immich"})
}

// An app without an environment section must still get the global settings.
func TestGlobalSettingsReachEveryApp(t *testing.T) {
	useAppsPath(t)
	old := config.AppManagementGlobalEnvFilePath
	config.AppManagementGlobalEnvFilePath = filepath.Join(t.TempDir(), "env")
	t.Cleanup(func() {
		_ = config.DeleteGlobal("API_KEY")
		config.AppManagementGlobalEnvFilePath = old
	})
	assert.NilError(t, config.SetGlobal("API_KEY", "global"))

	app, err := NewComposeAppFromYAML([]byte(`name: demo
services:
  bare:
    image: nginx
  own:
    image: nginx
    environment:
      API_KEY: mine
`), true, false)
	assert.NilError(t, err)
	app.injectEnvVariableToComposeApp()
	got := map[string]string{}
	for _, s := range app.Services {
		got[s.Name] = *s.Environment["API_KEY"]
	}
	assert.DeepEqual(t, got, map[string]string{"bare": "global", "own": "mine"})
}
