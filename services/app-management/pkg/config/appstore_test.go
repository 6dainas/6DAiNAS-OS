package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/IceWhaleTech/CasaOS-AppManagement/model"
	"gotest.tools/v3/assert"
)

const userStore = "https://example.com/my-own-store/archive/main.zip"

func loadConfig(t *testing.T, path string) {
	t.Helper()
	// InitSetup maps onto package globals; start from a clean slate so a key
	// missing from the file does not keep a value from an earlier load.
	ServerInfo = &model.ServerModel{AppStoreList: []string{}}
	InitSetup(path, "")
}

func writeConfig(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "app-management.conf")
	assert.NilError(t, os.WriteFile(path, []byte(content), 0o600))
	return path
}

func TestLegacyDefaultStoresAreRemovedOnce(t *testing.T) {
	path := writeConfig(t, `[app]
AppStorePath = /var/lib/6dainas-os/appstore

[server]
appstore = https://cdn.jsdelivr.net/gh/IceWhaleTech/CasaOS-AppStore@gh-pages/store/main.zip
appstore = `+userStore+`
appstore = https://github.com/bigbeartechworld/big-bear-casaos/archive/refs/heads/master.zip
`)
	loadConfig(t, path)
	assert.DeepEqual(t, ServerInfo.AppStoreList, []string{userStore})
	assert.Assert(t, ServerInfo.LegacyAppStoresRemoved)

	// The change is persisted, and a reload keeps it.
	saved, err := os.ReadFile(path)
	assert.NilError(t, err)
	assert.Assert(t, !strings.Contains(string(saved), "jsdelivr"), string(saved))
	assert.Assert(t, !strings.Contains(string(saved), "bigbear"), string(saved))
	assert.Assert(t, strings.Contains(string(saved), userStore), string(saved))
	loadConfig(t, path)
	assert.DeepEqual(t, ServerInfo.AppStoreList, []string{userStore})

	// A legacy store the user adds back later is kept: the removal ran once.
	ServerInfo.AppStoreList = append(ServerInfo.AppStoreList, legacyDefaultAppStores[2])
	assert.NilError(t, SaveSetup())
	loadConfig(t, path)
	assert.DeepEqual(t, ServerInfo.AppStoreList, []string{userStore, legacyDefaultAppStores[2]})
}

func TestUpdateShRewrittenStoreIsRemoved(t *testing.T) {
	// update.sh used to replace the whole list with this one URL.
	path := writeConfig(t, "[server]\nappstore = https://github.com/IceWhaleTech/_appstore/archive/refs/heads/main.zip\n")
	loadConfig(t, path)
	assert.Equal(t, len(ServerInfo.AppStoreList), 0)

	// An empty list must stay empty after a save and reload, not become [""].
	loadConfig(t, path)
	assert.Equal(t, len(ServerInfo.AppStoreList), 0, "%q", ServerInfo.AppStoreList)
}

func TestFreshConfigFromSampleHasNoStores(t *testing.T) {
	sample, err := os.ReadFile("../../build/sysroot/etc/6dainas-os/app-management.conf.sample")
	assert.NilError(t, err)
	assert.Assert(t, !strings.Contains(string(sample), "\nappstore"), "sample config lists a remote store")
	path := writeConfig(t, string(sample))
	loadConfig(t, path)
	assert.Equal(t, len(ServerInfo.AppStoreList), 0, "%q", ServerInfo.AppStoreList)
	assert.Assert(t, ServerInfo.LegacyAppStoresRemoved)
}
