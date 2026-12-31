package service

import (
	"archive/zip"
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/IceWhaleTech/CasaOS-AppManagement/codegen"
	"github.com/IceWhaleTech/CasaOS-AppManagement/common"
	"github.com/IceWhaleTech/CasaOS-AppManagement/pkg/config"
	"github.com/IceWhaleTech/CasaOS-AppManagement/pkg/utils/downloadHelper"
	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"gotest.tools/v3/assert"
)

// storeArchive returns an app store archive as GitHub serves it, with one
// folder at the top.
func storeArchive(t *testing.T, apps map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	files := map[string]string{"store-main/" + common.CategoryListFileName: "[]"}
	for name, yaml := range apps {
		files["store-main/"+common.AppsDirectoryName+"/"+name+"/"+common.ComposeYAMLFileName] = yaml
	}
	for name, body := range files {
		f, err := w.Create(name)
		assert.NilError(t, err)
		_, err = f.Write([]byte(body))
		assert.NilError(t, err)
	}
	assert.NilError(t, w.Close())
	return buf.Bytes()
}

// fakeStore serves an archive over https on this machine, and counts the
// downloads. These tests used to fetch third-party stores (#56).
type fakeStore struct {
	url       string
	archive   []byte
	downloads int
}

func newFakeStore(t *testing.T, archive []byte) *fakeStore {
	t.Helper()
	logger.LogInitConsoleOnly()
	store := &fakeStore{archive: archive}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			store.downloads++
		}
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(store.archive))
	}))
	store.url = srv.URL + "/store.zip"

	oldHead, oldDownload, oldPath := headClient, downloadHelper.Client, config.AppInfo.AppStorePath
	headClient, downloadHelper.Client = srv.Client(), srv.Client()
	config.AppInfo.AppStorePath = t.TempDir()
	t.Cleanup(func() {
		headClient, downloadHelper.Client, config.AppInfo.AppStorePath = oldHead, oldDownload, oldPath
		srv.Close()
	})
	return store
}

func TestUpdateCatalogReadsEveryApp(t *testing.T) {
	remote := newFakeStore(t, storeArchive(t, map[string]string{"test1": common.SampleComposeAppYAML}))
	store, err := AppStoreByURL(remote.url)
	assert.NilError(t, err)
	assert.NilError(t, store.UpdateCatalog())

	catalog, err := store.Catalog()
	assert.NilError(t, err)
	assert.Equal(t, len(catalog), 1)
	for name, composeApp := range catalog {
		assert.Equal(t, name, composeApp.Name)
		for _, s := range composeApp.Services {
			assert.Equal(t, composeApp.App(s.Name).Name, s.Name)
		}
	}
}

func TestUpdateCatalogDownloadsOnlyChanges(t *testing.T) {
	remote := newFakeStore(t, storeArchive(t, map[string]string{"test1": common.SampleComposeAppYAML}))
	store, err := AppStoreByURL(remote.url)
	assert.NilError(t, err)

	assert.NilError(t, store.UpdateCatalog())
	assert.NilError(t, store.UpdateCatalog())
	assert.Equal(t, remote.downloads, 1)

	remote.archive = storeArchive(t, map[string]string{"test1": common.SampleComposeAppYAML, "test2": "name: test2\nservices:\n  test2:\n    image: nginx\n"})
	assert.NilError(t, store.UpdateCatalog())
	assert.Equal(t, remote.downloads, 2)
}

// A store that serves garbage must not take away the apps already listed.
func TestUpdateCatalogKeepsTheOldStoreWhenTheNewOneIsBroken(t *testing.T) {
	remote := newFakeStore(t, storeArchive(t, map[string]string{"test1": common.SampleComposeAppYAML}))
	store, err := AppStoreByURL(remote.url)
	assert.NilError(t, err)
	assert.NilError(t, store.UpdateCatalog())

	remote.archive = []byte("not a zip archive")
	assert.Assert(t, store.UpdateCatalog() != nil)

	catalog, err := store.Catalog()
	assert.NilError(t, err)
	assert.Equal(t, len(catalog), 1)
	workdir, err := store.WorkDir()
	assert.NilError(t, err)
	root, err := StoreRoot(workdir)
	assert.NilError(t, err)
	onDisk, err := BuildCatalog(root)
	assert.NilError(t, err)
	assert.Equal(t, len(onDisk), 1)
}

func TestRegisterAndUnregisterAppStore(t *testing.T) {
	remote := newFakeStore(t, storeArchive(t, map[string]string{"test1": common.SampleComposeAppYAML}))
	conf := filepath.Join(t.TempDir(), "app-management.conf")
	assert.NilError(t, os.WriteFile(conf, nil, 0o600))
	oldList, oldConf := config.ServerInfo.AppStoreList, config.ConfigFilePath
	config.ServerInfo.AppStoreList = []string{}
	t.Cleanup(func() { config.ServerInfo.AppStoreList, config.ConfigFilePath = oldList, oldConf })
	storePath := config.AppInfo.AppStorePath
	config.InitSetup(conf, "")
	config.AppInfo.AppStorePath = storePath

	management := NewAppStoreManagement()
	assert.Equal(t, len(management.AppStoreList()), 0)
	var registered, unregistered []string
	management.OnAppStoreRegister(func(url string) error { registered = append(registered, url); return nil })
	management.OnAppStoreUnregister(func(url string) error { unregistered = append(unregistered, url); return nil })

	ctx := common.WithProperties(context.Background(), map[string]string{})
	done := make(chan *codegen.AppStoreMetadata, 1)
	assert.NilError(t, management.RegisterAppStore(ctx, remote.url, func(m *codegen.AppStoreMetadata) { done <- m }))
	select {
	case m := <-done:
		assert.Equal(t, *m.URL, remote.url)
	case <-time.After(30 * time.Second):
		t.Fatal("the store was not registered") // the old test waited forever
	}
	assert.Equal(t, len(management.AppStoreList()), 1)
	assert.ErrorIs(t, management.RegisterAppStore(ctx, remote.url), ErrAppStoreSourceExists)

	assert.NilError(t, management.UnregisterAppStore(0))
	assert.Equal(t, len(management.AppStoreList()), 0)
	assert.DeepEqual(t, registered, []string{remote.url})
	assert.DeepEqual(t, unregistered, registered)
}
