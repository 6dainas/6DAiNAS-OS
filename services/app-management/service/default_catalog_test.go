package service_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/IceWhaleTech/CasaOS-AppManagement/service"
	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"gotest.tools/v3/assert"
)

// The release ships data/app-store-catalog as the default app store (#14).
// Every app in it must load.
func TestProjectCatalogLoads(t *testing.T) {
	logger.LogInitConsoleOnly()

	storeRoot := filepath.Join("..", "..", "..", "data", "app-store-catalog")
	entries, err := os.ReadDir(filepath.Join(storeRoot, "Apps"))
	assert.NilError(t, err)

	apps := 0
	for _, e := range entries {
		if e.IsDir() {
			apps++
		}
	}

	catalog, err := service.BuildCatalog(storeRoot)
	assert.NilError(t, err)
	assert.Equal(t, len(catalog), apps, "apps that failed to load are logged above")
	assert.Assert(t, len(service.LoadCategoryMap(storeRoot)) > 0)
}
