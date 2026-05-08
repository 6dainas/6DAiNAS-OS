package route

// storage_write.go — POST/PUT/DELETE /storage write operations.
//
// These handlers implement the disk management endpoints called by
// StorageManagerPanel.vue. All operations are validated against strict
// regex allowlists before any shell commands are executed.

import (
	"bufio"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/labstack/echo/v4"
)

// devPathRE restricts device paths to kernel block device names.
// Matches /dev/sda, /dev/sdb1, /dev/nvme0n1, /dev/vda, etc.
var devPathRE = regexp.MustCompile(`^/dev/[a-zA-Z0-9]+$`)

// mountNameRE restricts mount-point base names (used for /mnt/<name>).
var mountNameRE = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)

// mountPathRE restricts full mount-point paths to /mnt/* only.
var mountPathRE = regexp.MustCompile(`^/mnt/[a-zA-Z0-9_/-]{1,200}$`)

// validateDev returns an error string if path is not a safe device path.
func validateDev(path string) string {
	if !devPathRE.MatchString(path) {
		return "invalid device path — must match /dev/[a-zA-Z0-9]+"
	}
	return ""
}

// validateMount returns an error string if mountPoint is not under /mnt/.
func validateMount(mountPoint string) string {
	clean := filepath.Clean(mountPoint)
	if !mountPathRE.MatchString(clean) {
		return "mount point must be under /mnt/"
	}
	return ""
}

// isMounted checks if mountPoint appears in /proc/mounts.
func isMounted(mountPoint string) bool {
	f, err := os.Open("/proc/mounts")
	if err != nil {
		return false
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) >= 2 && fields[1] == mountPoint {
			return true
		}
	}
	return false
}

// runCmd executes a command with a timeout and returns combined output + error.
func runCmd(timeout time.Duration, name string, args ...string) (string, error) {
	out, err := runWithTimeout(timeout, name, args...)
	return strings.TrimSpace(string(out)), err
}

// findFirstPartition returns the first child partition of a whole disk,
// e.g. /dev/sda1 for /dev/sda. Returns path itself if it already looks like
// a partition (has a trailing digit).
func findFirstPartition(path string) string {
	base := filepath.Base(path)
	// nvme devices: /dev/nvme0n1 → /dev/nvme0n1p1
	if strings.Contains(base, "nvme") {
		return path + "p1"
	}
	// traditional: /dev/sda → /dev/sda1
	return path + "1"
}

// --------------------------------------------------------------------------
// POST /storage — add/mount a disk partition
//
// Body: { "path": "/dev/sdb", "name": "my-storage", "format": true }
//
// If format=true: wipe + GPT partition table + ext4 format.
// Always: mkdir /mnt/<name> + mount.
// --------------------------------------------------------------------------

func PostAddStorage(c echo.Context) error {
	var body struct {
		Path   string `json:"path"`
		Name   string `json:"name"`
		Format bool   `json:"format"`
	}
	if err := c.Bind(&body); err != nil {
		return errResult(c, http.StatusBadRequest, "invalid request body")
	}
	if msg := validateDev(body.Path); msg != "" {
		return errResult(c, http.StatusBadRequest, msg)
	}
	if !mountNameRE.MatchString(body.Name) {
		return errResult(c, http.StatusBadRequest, "invalid mount name — use only letters, digits, _ or -")
	}

	mountPoint := "/mnt/" + body.Name

	if body.Format {
		// Unmount anything currently on this disk
		if out, err := runCmd(30*time.Second, "umount", "-l", body.Path); err != nil {
			// not fatal — disk might not be mounted
			_ = out
		}

		// Wipe existing partition signatures
		if _, err := runCmd(30*time.Second, "wipefs", "-a", body.Path); err != nil {
			return errResult(c, http.StatusInternalServerError, "wipefs failed: "+err.Error())
		}

		// Create GPT table + single partition
		if _, err := runCmd(60*time.Second,
			"parted", "-s", body.Path,
			"mklabel", "gpt",
			"mkpart", "primary", "ext4", "0%", "100%",
		); err != nil {
			return errResult(c, http.StatusInternalServerError, "parted failed: "+err.Error())
		}

		// Give kernel time to register the new partition
		time.Sleep(2 * time.Second)
		// Inform kernel of partition table changes
		exec.Command("partprobe", body.Path).Run() //nolint:errcheck

		// Determine partition device (sda→sda1, nvme0n1→nvme0n1p1)
		partDev := findFirstPartition(body.Path)

		// Format as ext4
		if _, err := runCmd(120*time.Second, "mkfs.ext4", "-F", partDev); err != nil {
			return errResult(c, http.StatusInternalServerError, "mkfs.ext4 failed: "+err.Error())
		}

		body.Path = partDev
	}

	// Create mount directory
	if err := os.MkdirAll(mountPoint, 0o755); err != nil {
		return errResult(c, http.StatusInternalServerError, fmt.Sprintf("mkdir %s failed: %v", mountPoint, err))
	}

	// Mount the partition
	if _, err := runCmd(30*time.Second, "mount", body.Path, mountPoint); err != nil {
		return errResult(c, http.StatusInternalServerError, "mount failed: "+err.Error())
	}

	return ok(c, map[string]string{
		"path":        body.Path,
		"mount_point": mountPoint,
	})
}

// --------------------------------------------------------------------------
// PUT /storage — reformat an existing mounted partition
//
// Body: { "path": "/dev/sdb1", "volume": "/mnt/DATA" }
// --------------------------------------------------------------------------

func PutFormatStorage(c echo.Context) error {
	var body struct {
		Path   string `json:"path"`
		Volume string `json:"volume"`
	}
	if err := c.Bind(&body); err != nil {
		return errResult(c, http.StatusBadRequest, "invalid request body")
	}
	if msg := validateDev(body.Path); msg != "" {
		return errResult(c, http.StatusBadRequest, msg)
	}
	if msg := validateMount(body.Volume); msg != "" {
		return errResult(c, http.StatusBadRequest, msg)
	}

	// Unmount if currently mounted
	if isMounted(body.Volume) {
		if _, err := runCmd(30*time.Second, "umount", "-l", body.Volume); err != nil {
			return errResult(c, http.StatusInternalServerError, "umount failed: "+err.Error())
		}
	}

	// Format
	if _, err := runCmd(120*time.Second, "mkfs.ext4", "-F", body.Path); err != nil {
		return errResult(c, http.StatusInternalServerError, "mkfs.ext4 failed: "+err.Error())
	}

	// Remount at same location
	if err := os.MkdirAll(body.Volume, 0o755); err != nil {
		return errResult(c, http.StatusInternalServerError, "mkdir failed: "+err.Error())
	}
	if _, err := runCmd(30*time.Second, "mount", body.Path, body.Volume); err != nil {
		return errResult(c, http.StatusInternalServerError, "remount failed: "+err.Error())
	}

	return ok(c, map[string]string{
		"path":        body.Path,
		"mount_point": body.Volume,
	})
}

// --------------------------------------------------------------------------
// DELETE /storage — unmount and remove a partition's mount point
//
// Body: { "path": "/dev/sdb1", "volume": "/mnt/DATA" }
// --------------------------------------------------------------------------

func DeleteStorage(c echo.Context) error {
	var body struct {
		Path   string `json:"path"`
		Volume string `json:"volume"`
	}
	if err := c.Bind(&body); err != nil {
		return errResult(c, http.StatusBadRequest, "invalid request body")
	}
	if body.Volume == "" || body.Path == "" {
		return errResult(c, http.StatusBadRequest, "path and volume are required")
	}
	if msg := validateDev(body.Path); msg != "" {
		return errResult(c, http.StatusBadRequest, msg)
	}
	if msg := validateMount(body.Volume); msg != "" {
		return errResult(c, http.StatusBadRequest, msg)
	}

	// Unmount
	if isMounted(body.Volume) {
		if _, err := runCmd(30*time.Second, "umount", "-l", body.Volume); err != nil {
			return errResult(c, http.StatusInternalServerError, "umount failed: "+err.Error())
		}
	}

	// Remove mount directory if it's now empty
	if entries, err := os.ReadDir(body.Volume); err == nil && len(entries) == 0 {
		os.Remove(body.Volume) //nolint:errcheck
	}

	return ok(c, map[string]string{
		"path":        body.Path,
		"mount_point": body.Volume,
	})
}
