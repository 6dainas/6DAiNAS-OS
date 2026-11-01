package service_test

import (
	"context"
	"os"
	"testing"

	"github.com/IceWhaleTech/CasaOS-AppManagement/common"
	"github.com/IceWhaleTech/CasaOS-AppManagement/pkg/config"
	"github.com/IceWhaleTech/CasaOS-AppManagement/service"
	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"gotest.tools/v3/assert"
)

// Only https URLs of .zip archives can be registered as app stores (#14):
// the old downloader also fetched git, hg, s3 and file URLs.
func TestRegisterAppStoreRejectsNonHTTPSZipURLs(t *testing.T) {
	logger.LogInitConsoleOnly()

	file, err := os.CreateTemp("", "app-management.conf")
	assert.NilError(t, err)
	defer os.Remove(file.Name())
	config.InitSetup(file.Name(), "")
	config.AppInfo.AppStorePath = t.TempDir()

	management := service.NewAppStoreManagement()
	ctx := common.WithProperties(context.Background(), map[string]string{})

	for _, bad := range []string{
		"http://example.com/store.zip",
		"git::https://github.com/owner/store.git",
		"file:///etc",
		"s3::https://s3.amazonaws.com/bucket/store.zip",
		"https://example.com/store.tar.gz",
		"https://user:pass@example.com/store.zip",
	} {
		_, err := service.AppStoreByURL(bad)
		assert.ErrorIs(t, err, service.ErrInvalidAppStoreURL, bad)
		assert.ErrorIs(t, management.RegisterAppStoreSync(ctx, bad), service.ErrInvalidAppStoreURL, bad)
		assert.ErrorIs(t, management.RegisterAppStore(ctx, bad), service.ErrInvalidAppStoreURL, bad)
	}
	assert.Equal(t, len(config.ServerInfo.AppStoreList), 0)

	_, err = service.AppStoreByURL("https://github.com/owner/store/archive/refs/heads/main.zip")
	assert.NilError(t, err)
}
