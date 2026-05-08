package route

// v2_mergerfs.go — /v2/local_storage/... mergerfs management.
//
// Implements real mergerfs CLI integration for the 6DAiNAS-OS UI endpoints
// called from MergeStorages.vue and StorageManagerPanel.vue.
//
// Requires mergerfs >= 2.33 installed at /usr/bin/mergerfs.
// All operations degrade gracefully when mergerfs is not present.

import (
	"bufio"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/labstack/echo/v4"
)

const (
	// defaultMergePoint is the standard mergerfs merge mount used by the UI.
	defaultMergePoint = "/mnt/merge"
	// mergerfsOptions are the default mount options for new mergerfs mounts.
	mergerfsOptions = "defaults,allow_other,use_ino,cache.files=off,dropcacheonclose=true,category.create=mfs"
)

// MergerfsMount represents a mergerfs mount entry.
type MergerfsMount struct {
	MountPoint        string   `json:"mount_point"`
	SourceVolumeUUIDs []string `json:"source_volume_uuids"`
	Sources           []string `json:"sources"`
	Mode              string   `json:"mode"`
}

// mergerfsAvailable returns true if the mergerfs binary is in PATH.
func mergerfsAvailable() bool {
	_, err := exec.LookPath("mergerfs")
	return err == nil
}

// parseMergerfsFromMounts reads /proc/mounts and returns all mergerfs entries.
func parseMergerfsFromMounts() ([]MergerfsMount, error) {
	f, err := os.Open("/proc/mounts")
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var mounts []MergerfsMount
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		// Format: source mountpoint fstype options dump pass
		if len(fields) < 4 || fields[2] != "fuse.mergerfs" {
			continue
		}
		sources := strings.Split(fields[0], ":")
		mounts = append(mounts, MergerfsMount{
			MountPoint:        fields[1],
			Sources:           sources,
			SourceVolumeUUIDs: []string{},
			Mode:              "fuse.mergerfs",
		})
	}
	if mounts == nil {
		mounts = []MergerfsMount{}
	}
	return mounts, scanner.Err()
}

// GET /v2/local_storage/mount — list mergerfs mounts
func GetMergerfsMount(c echo.Context) error {
	mounts, err := parseMergerfsFromMounts()
	if err != nil {
		return ok(c, []MergerfsMount{})
	}
	return ok(c, mounts)
}

// POST /v2/local_storage/mount — create a mergerfs mount
//
// Body: { "mount_point": "/mnt/merge", "sources": ["/mnt/disk1", "/mnt/disk2"] }
func PostMergerfsMount(c echo.Context) error {
	if !mergerfsAvailable() {
		return errResult(c, http.StatusServiceUnavailable, "mergerfs is not installed")
	}

	var body struct {
		MountPoint string   `json:"mount_point"`
		Sources    []string `json:"sources"`
	}
	if err := c.Bind(&body); err != nil {
		return errResult(c, http.StatusBadRequest, "invalid request body")
	}
	if body.MountPoint == "" || len(body.Sources) == 0 {
		return errResult(c, http.StatusBadRequest, "mount_point and sources are required")
	}
	if msg := validateMount(body.MountPoint); msg != "" {
		return errResult(c, http.StatusBadRequest, msg)
	}
	for _, src := range body.Sources {
		if msg := validateMount(src); msg != "" {
			return errResult(c, http.StatusBadRequest, fmt.Sprintf("invalid source %q: %s", src, msg))
		}
	}

	if err := os.MkdirAll(body.MountPoint, 0o755); err != nil {
		return errResult(c, http.StatusInternalServerError, "mkdir failed: "+err.Error())
	}

	srcArg := strings.Join(body.Sources, ":")
	if _, err := runWithTimeout(30*time.Second, "mergerfs", srcArg, body.MountPoint, "-o", mergerfsOptions); err != nil {
		return errResult(c, http.StatusInternalServerError, "mergerfs mount failed: "+err.Error())
	}

	return ok(c, MergerfsMount{
		MountPoint: body.MountPoint,
		Sources:    body.Sources,
		Mode:       "fuse.mergerfs",
	})
}

// PUT /v2/local_storage/mount — update (remount) a mergerfs mount
//
// Body: { "mount_point": "/mnt/merge", "sources": ["/mnt/disk1", "/mnt/disk2", "/mnt/disk3"] }
func PutMergerfsMount(c echo.Context) error {
	if !mergerfsAvailable() {
		return errResult(c, http.StatusServiceUnavailable, "mergerfs is not installed")
	}

	var body struct {
		MountPoint string   `json:"mount_point"`
		Sources    []string `json:"sources"`
	}
	if err := c.Bind(&body); err != nil {
		return errResult(c, http.StatusBadRequest, "invalid request body")
	}
	if body.MountPoint == "" || len(body.Sources) == 0 {
		return errResult(c, http.StatusBadRequest, "mount_point and sources are required")
	}
	if msg := validateMount(body.MountPoint); msg != "" {
		return errResult(c, http.StatusBadRequest, msg)
	}

	// Unmount existing
	exec.Command("umount", "-l", body.MountPoint).Run() //nolint:errcheck
	time.Sleep(500 * time.Millisecond)

	srcArg := strings.Join(body.Sources, ":")
	if _, err := runWithTimeout(30*time.Second, "mergerfs", srcArg, body.MountPoint, "-o", mergerfsOptions); err != nil {
		return errResult(c, http.StatusInternalServerError, "mergerfs remount failed: "+err.Error())
	}

	return ok(c, MergerfsMount{
		MountPoint: body.MountPoint,
		Sources:    body.Sources,
		Mode:       "fuse.mergerfs",
	})
}

// DELETE /v2/local_storage/mount — unmount a mergerfs mount
//
// Body: { "mount_point": "/mnt/merge" }
func DeleteMergerfsMount(c echo.Context) error {
	var body struct {
		MountPoint string `json:"mount_point"`
	}
	if err := c.Bind(&body); err != nil {
		return errResult(c, http.StatusBadRequest, "invalid request body")
	}
	if body.MountPoint == "" {
		return errResult(c, http.StatusBadRequest, "mount_point is required")
	}
	if msg := validateMount(body.MountPoint); msg != "" {
		return errResult(c, http.StatusBadRequest, msg)
	}

	if out, err := runWithTimeout(30*time.Second, "umount", "-l", body.MountPoint); err != nil {
		return errResult(c, http.StatusInternalServerError,
			fmt.Sprintf("umount failed: %v — %s", err, strings.TrimSpace(string(out))))
	}

	return ok(c, nil)
}

// MergeInitStatus is the response for GET /v2/local_storage/merge/init.
type MergeInitStatus struct {
	Initialized bool   `json:"initialized"`
	MountPoint  string `json:"mount_point"`
	Sources     []string `json:"sources"`
}

// GET /v2/local_storage/merge/init — check if the default mergerfs merge is set up
func GetMergeInit(c echo.Context) error {
	mounts, _ := parseMergerfsFromMounts()
	for _, m := range mounts {
		if m.MountPoint == defaultMergePoint {
			return ok(c, MergeInitStatus{
				Initialized: true,
				MountPoint:  defaultMergePoint,
				Sources:     m.Sources,
			})
		}
	}
	return ok(c, MergeInitStatus{
		Initialized: false,
		MountPoint:  defaultMergePoint,
		Sources:     []string{},
	})
}

// POST /v2/local_storage/merge/init — initialize the default mergerfs merge point
//
// Body: { "sources": ["/mnt/disk1", "/mnt/disk2"] }
func PostMergeInit(c echo.Context) error {
	if !mergerfsAvailable() {
		return errResult(c, http.StatusServiceUnavailable, "mergerfs is not installed")
	}

	var body struct {
		Sources []string `json:"sources"`
	}
	if err := c.Bind(&body); err != nil {
		return errResult(c, http.StatusBadRequest, "invalid request body")
	}
	if len(body.Sources) == 0 {
		return errResult(c, http.StatusBadRequest, "sources are required")
	}
	for _, src := range body.Sources {
		if msg := validateMount(src); msg != "" {
			return errResult(c, http.StatusBadRequest, fmt.Sprintf("invalid source %q: %s", src, msg))
		}
	}

	if err := os.MkdirAll(defaultMergePoint, 0o755); err != nil {
		return errResult(c, http.StatusInternalServerError, "mkdir failed: "+err.Error())
	}

	// Unmount if already mounted
	exec.Command("umount", "-l", defaultMergePoint).Run() //nolint:errcheck
	time.Sleep(500 * time.Millisecond)

	srcArg := strings.Join(body.Sources, ":")
	if _, err := runWithTimeout(30*time.Second, "mergerfs", srcArg, defaultMergePoint, "-o", mergerfsOptions); err != nil {
		return errResult(c, http.StatusInternalServerError, "mergerfs init failed: "+err.Error())
	}

	// Persist to /etc/fstab so it survives reboots
	_ = persistMergerfsToFstab(body.Sources, defaultMergePoint)

	return ok(c, MergeInitStatus{
		Initialized: true,
		MountPoint:  defaultMergePoint,
		Sources:     body.Sources,
	})
}

// persistMergerfsToFstab adds or updates the mergerfs fstab entry.
// Existing 6DAiNAS mergerfs entry (marked with comment) is replaced.
func persistMergerfsToFstab(sources []string, mountPoint string) error {
	const marker = "# 6DAiNAS-OS mergerfs"
	fstabPath := "/etc/fstab"

	data, err := os.ReadFile(fstabPath)
	if err != nil {
		return err
	}

	// Remove old 6DAiNAS mergerfs lines
	var filtered []string
	lines := strings.Split(string(data), "\n")
	skip := false
	for _, line := range lines {
		if strings.HasPrefix(line, marker) {
			skip = true
			continue
		}
		if skip && strings.HasPrefix(line, strings.Join(sources[:1], ":")) {
			skip = false
			continue
		}
		skip = false
		filtered = append(filtered, line)
	}

	// Append new entry
	entry := fmt.Sprintf("%s\n%s %s fuse.mergerfs %s 0 0\n",
		marker,
		strings.Join(sources, ":"),
		mountPoint,
		mergerfsOptions,
	)
	result := strings.Join(filtered, "\n")
	if !strings.HasSuffix(result, "\n") {
		result += "\n"
	}
	result += entry

	return os.WriteFile(fstabPath, []byte(result), 0o644)
}

// GET /v2/local_storage/merge — get current mergerfs merge info
func GetMergeInfo(c echo.Context) error {
	mounts, err := parseMergerfsFromMounts()
	if err != nil {
		return ok(c, []MergerfsMount{})
	}
	return ok(c, mounts)
}

// POST /v2/local_storage/merge — update mergerfs by adding a new source
//
// Body: { "mount_point": "/mnt/merge", "source": "/mnt/disk3" }
func PostMergeInfo(c echo.Context) error {
	if !mergerfsAvailable() {
		return errResult(c, http.StatusServiceUnavailable, "mergerfs is not installed")
	}

	var body struct {
		MountPoint string `json:"mount_point"`
		Source     string `json:"source"`
	}
	if err := c.Bind(&body); err != nil {
		return errResult(c, http.StatusBadRequest, "invalid request body")
	}
	if body.MountPoint == "" || body.Source == "" {
		return errResult(c, http.StatusBadRequest, "mount_point and source are required")
	}
	if msg := validateMount(body.MountPoint); msg != "" {
		return errResult(c, http.StatusBadRequest, msg)
	}
	if msg := validateMount(body.Source); msg != "" {
		return errResult(c, http.StatusBadRequest, msg)
	}

	// Use mergerfs xattr interface to add a branch at runtime (no remount needed)
	// mergerfs supports ctl file at <mountpoint>/.mergerfs
	ctlPath := filepath.Join(body.MountPoint, ".mergerfs")
	xattrCmd := exec.Command("attr", "-s", "user.mergerfs.branches",
		"-V", "+"+body.Source, ctlPath)
	if err := xattrCmd.Run(); err != nil {
		// Fallback: read current sources from /proc/mounts and remount
		mounts, _ := parseMergerfsFromMounts()
		var currentSources []string
		for _, m := range mounts {
			if m.MountPoint == body.MountPoint {
				currentSources = m.Sources
				break
			}
		}
		currentSources = append(currentSources, body.Source)

		exec.Command("umount", "-l", body.MountPoint).Run() //nolint:errcheck
		time.Sleep(500 * time.Millisecond)

		srcArg := strings.Join(currentSources, ":")
		if _, err := runWithTimeout(30*time.Second, "mergerfs", srcArg, body.MountPoint, "-o", mergerfsOptions); err != nil {
			return errResult(c, http.StatusInternalServerError, "mergerfs update failed: "+err.Error())
		}
	}

	return ok(c, nil)
}
