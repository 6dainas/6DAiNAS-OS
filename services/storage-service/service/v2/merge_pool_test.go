package v2

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"github.com/IceWhaleTech/CasaOS-LocalStorage/pkg/sqlite"
	"github.com/IceWhaleTech/CasaOS-LocalStorage/service/v2/wrapper"
	"gotest.tools/v3/assert"
)

func init() { logger.LogInitConsoleOnly() }

func write(t *testing.T, path, content string) {
	t.Helper()
	assert.NilError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	assert.NilError(t, os.WriteFile(path, []byte(content), 0o644))
}

func TestInitPoolMovesTheFilesBackWhenItFails(t *testing.T) {
	t.Setenv("PATH", t.TempDir()) // no mount command, so the pool cannot be mounted
	root := t.TempDir()
	data, files := filepath.Join(root, "DATA"), filepath.Join(root, "lib", "files")
	write(t, filepath.Join(data, "Documents", "a.txt"), "hello")

	s := NewLocalStorageService(sqlite.GetDBByFile(filepath.Join(root, "test.db")), wrapper.NewMountInfo())
	assert.Assert(t, s.InitPool(data, files) != nil)

	content, err := os.ReadFile(filepath.Join(data, "Documents", "a.txt"))
	assert.NilError(t, err)
	assert.Equal(t, string(content), "hello")
	_, err = os.Stat(files)
	assert.Assert(t, os.IsNotExist(err))
	merges, err := s.GetMergeAllFromDB(nil)
	assert.NilError(t, err)
	assert.Equal(t, len(merges), 0)
}

func TestInitPoolNeverReplacesFilesOfAnEarlierPool(t *testing.T) {
	root := t.TempDir()
	data, files := filepath.Join(root, "DATA"), filepath.Join(root, "files")
	write(t, filepath.Join(data, "new.txt"), "new")
	write(t, filepath.Join(files, "old.txt"), "old")

	s := NewLocalStorageService(sqlite.GetDBByFile(filepath.Join(root, "test.db")), wrapper.NewMountInfo())
	assert.ErrorContains(t, s.InitPool(data, files), "must be empty")

	for _, path := range []string{filepath.Join(data, "new.txt"), filepath.Join(files, "old.txt")} {
		_, err := os.Stat(path)
		assert.NilError(t, err)
	}
}

func TestRemoveEmptyDirsKeepsFiles(t *testing.T) {
	root := t.TempDir()
	assert.NilError(t, os.MkdirAll(filepath.Join(root, "Media", "Movies"), 0o755))
	write(t, filepath.Join(root, "AppData", "app", "db"), "x")
	assert.NilError(t, os.MkdirAll(filepath.Join(root, "AppData", "empty"), 0o755))

	removeEmptyDirs(root)

	_, err := os.Stat(filepath.Join(root, "AppData", "app", "db"))
	assert.NilError(t, err)
	for _, gone := range []string{"Media", "AppData/empty"} {
		_, err := os.Stat(filepath.Join(root, gone))
		assert.Assert(t, os.IsNotExist(err), gone)
	}
}
