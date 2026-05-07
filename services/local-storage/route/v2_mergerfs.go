package route

// v2_mergerfs.go — /v2/local_storage/... mergerfs compatibility stubs.
//
// The 6DAiNAS-OS UI calls these endpoints from MergeStorages.vue, FilePanel.vue,
// and StorageManagerPanel.vue. Full mergerfs integration is a future sprint item.
// These stubs return safe empty responses so the UI doesn't crash.

import (
	"github.com/labstack/echo/v4"
)

// MergerfsMount represents a mergerfs mount entry.
type MergerfsMount struct {
	MountPoint        string   `json:"mount_point"`
	SourceVolumeUUIDs []string `json:"source_volume_uuids"`
	Mode              string   `json:"mode"`
}

// GET /v2/local_storage/mount — list mergerfs mounts
func GetMergerfsMount(c echo.Context) error {
	return ok(c, []MergerfsMount{})
}

// POST /v2/local_storage/mount — create mergerfs mount
func PostMergerfsMount(c echo.Context) error {
	return ok(c, nil)
}

// PUT /v2/local_storage/mount — update mergerfs mount
func PutMergerfsMount(c echo.Context) error {
	return ok(c, nil)
}

// DELETE /v2/local_storage/mount — remove mergerfs mount
func DeleteMergerfsMount(c echo.Context) error {
	return ok(c, nil)
}

// MergeInitStatus is the response for GET /v2/local_storage/merge/init.
type MergeInitStatus struct {
	Initialized bool   `json:"initialized"`
	MountPoint  string `json:"mount_point"`
}

// GET /v2/local_storage/merge/init — mergerfs init status
func GetMergeInit(c echo.Context) error {
	return ok(c, MergeInitStatus{Initialized: false, MountPoint: ""})
}

// POST /v2/local_storage/merge/init — initialize mergerfs
func PostMergeInit(c echo.Context) error {
	return ok(c, MergeInitStatus{Initialized: false, MountPoint: ""})
}

// GET /v2/local_storage/merge — get mergerfs info
func GetMergeInfo(c echo.Context) error {
	return ok(c, []MergerfsMount{})
}

// POST /v2/local_storage/merge — update mergerfs info
func PostMergeInfo(c echo.Context) error {
	return ok(c, nil)
}
