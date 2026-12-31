package service

import (
	"path/filepath"
	"testing"

	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"github.com/IceWhaleTech/CasaOS-LocalStorage/pkg/sqlite"
	model2 "github.com/IceWhaleTech/CasaOS-LocalStorage/service/model"
	"gotest.tools/v3/assert"
)

func newTestDiskService(t *testing.T) DiskService {
	t.Helper()
	logger.LogInitConsoleOnly()
	db := sqlite.GetDBByFile(filepath.Join(t.TempDir(), "local-storage.db"))
	t.Cleanup(func() {
		if c, err := db.DB(); err == nil {
			_ = c.Close()
		}
	})
	return NewDiskService(db)
}

// The database decides which disks are mounted again after a restart, and
// where. A disk must stay one row, however often it is mounted.
func TestMountPointsInTheDatabase(t *testing.T) {
	d := newTestDiskService(t)
	assert.ErrorIs(t, d.SaveMountPointToDB(model2.Volume{MountPoint: "/mnt/x"}), ErrVolumeWithEmptyUUID)

	assert.NilError(t, d.SaveMountPointToDB(model2.Volume{UUID: "aaaa", MountPoint: "/mnt/a"}))
	assert.NilError(t, d.SaveMountPointToDB(model2.Volume{UUID: "bbbb", MountPoint: "/mnt/b"}))
	assert.NilError(t, d.SaveMountPointToDB(model2.Volume{UUID: "aaaa", MountPoint: "/mnt/a2"}))
	assert.NilError(t, d.UpdateMountPointInDB(model2.Volume{UUID: "bbbb", MountPoint: "/mnt/b2"}))
	assert.NilError(t, d.UpdateMountPointInDB(model2.Volume{UUID: "cccc", MountPoint: "/mnt/c"})) // unknown: no new row
	assert.Assert(t, d.UpdateMountPointInDB(model2.Volume{MountPoint: "/mnt/all"}) != nil, "an empty UUID must not change every disk")

	volumes, err := d.GetSerialAllFromDB()
	assert.NilError(t, err)
	got := map[string]string{}
	for _, v := range volumes {
		got[v.UUID] = v.MountPoint
	}
	assert.Equal(t, len(volumes), 2)
	assert.DeepEqual(t, got, map[string]string{"aaaa": "/mnt/a2", "bbbb": "/mnt/b2"})
}

func TestPersistentType(t *testing.T) {
	d := newTestDiskService(t)
	assert.NilError(t, d.SaveMountPointToDB(model2.Volume{UUID: "aaaa", MountPoint: "/mnt/a"}))
	assert.Equal(t, d.GetPersistentTypeByUUID("aaaa"), PersistentTypeCasaOS)
	assert.Equal(t, d.GetPersistentTypeByUUID("0000-not-a-disk"), PersistentTypeNone)
	// A disk without a file system has no UUID. It matched any known disk.
	assert.Equal(t, d.GetPersistentTypeByUUID(""), PersistentTypeNone)
}
