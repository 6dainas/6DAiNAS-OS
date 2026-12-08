package service

// Regression tests for #54: app-store state and the install-in-progress flag
// are shared by concurrent API requests. Run with -race.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/IceWhaleTech/CasaOS-AppManagement/common"
	"github.com/IceWhaleTech/CasaOS-AppManagement/pkg/config"
	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"gotest.tools/v3/assert"
)

func TestAppStoreByURLConcurrent(t *testing.T) {
	const n = 50
	stores := make([]AppStore, n)

	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			// half the goroutines share one URL, the rest add new ones
			url := "https://example.com/shared.zip"
			if i%2 == 1 {
				url = fmt.Sprintf("https://example.com/race-%d.zip", i)
			}
			store, err := AppStoreByURL(url)
			if err != nil {
				t.Error(err)
				return
			}
			stores[i] = store
		}(i)
	}
	wg.Wait()

	for i := 2; i < n; i += 2 {
		assert.Assert(t, stores[i] == stores[0], "the same URL must map to one store")
	}
}

func TestAppStoreStateConcurrentAccess(t *testing.T) {
	logger.LogInitConsoleOnly()

	oldPath := config.AppInfo.AppStorePath
	config.AppInfo.AppStorePath = t.TempDir()
	t.Cleanup(func() { config.AppInfo.AppStorePath = oldPath })

	assert.NilError(t, os.MkdirAll(filepath.Join(config.AppInfo.AppStorePath, "default", common.AppsDirectoryName), 0o755))

	store := &appStore{url: "default"}

	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(3)
		go func() {
			defer wg.Done()
			_, _ = store.CategoryMap()
		}()
		go func() {
			defer wg.Done()
			_, _ = store.Catalog()
		}()
		go func() {
			defer wg.Done()
			_, _ = store.Recommend()
		}()
	}
	wg.Wait()
}

func useTempAppManagementConfig(t *testing.T) {
	t.Helper()
	logger.LogInitConsoleOnly()

	f, err := os.CreateTemp(t.TempDir(), "app-management.conf")
	assert.NilError(t, err)
	assert.NilError(t, f.Close())

	oldList := config.ServerInfo.AppStoreList
	config.InitSetup(f.Name(), "")
	config.ServerInfo.AppStoreList = []string{}
	// later tests load fresh configs that do not reset the list
	t.Cleanup(func() { config.ServerInfo.AppStoreList = oldList })
}

func TestAddAppStoreURLConcurrentNoDuplicates(t *testing.T) {
	useTempAppManagementConfig(t)

	const n = 20
	var (
		wg        sync.WaitGroup
		mu        sync.Mutex
		succeeded int
	)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := addAppStoreURL("https://example.com/store.zip")
			if err == nil {
				mu.Lock()
				succeeded++
				mu.Unlock()
				return
			}
			if !errors.Is(err, ErrAppStoreSourceExists) {
				t.Error(err)
			}
		}()
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = appStoreURLs()
		}()
	}
	wg.Wait()

	assert.Equal(t, succeeded, 1)
	assert.DeepEqual(t, appStoreURLs(), []string{"https://example.com/store.zip"})
}

func TestInstallRejectsAppAlreadyBeingInstalled(t *testing.T) {
	s := NewComposeService()
	s.installationInProgress.Store("busy-app", true)

	err := s.Install(context.Background(), &ComposeApp{Name: "busy-app"})
	assert.ErrorIs(t, err, ErrComposeAppInstalling)
	assert.Assert(t, s.IsInstalling("busy-app"), "a rejected install must not clear the running one")
}

func TestInstallReleasesClaimWhenItFailsEarly(t *testing.T) {
	logger.LogInitConsoleOnly()

	// AppsPath below a regular file, so the working directory cannot be made
	notADir := filepath.Join(t.TempDir(), "file")
	assert.NilError(t, os.WriteFile(notADir, nil, 0o600))

	oldPath := config.AppInfo.AppsPath
	config.AppInfo.AppsPath = filepath.Join(notADir, "apps")
	t.Cleanup(func() { config.AppInfo.AppsPath = oldPath })

	s := NewComposeService()

	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := s.Install(context.Background(), &ComposeApp{Name: "failing-app"})
			assert.Assert(t, err != nil)
		}()
	}
	wg.Wait()

	assert.Assert(t, !s.IsInstalling("failing-app"), "a failed install must release its claim")
}
