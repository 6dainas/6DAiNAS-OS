package route

import (
	"context"
	"encoding/json"
	"net/http"
	"os/exec"
	"strings"
	"time"

	"github.com/labstack/echo/v4"
)

// result is the standard API envelope used across all 6DAiNAS-OS services.
// success=0 means OK (matches the convention used in user-service and app-management).
type result struct {
	Success int         `json:"success"`
	Message string      `json:"message"`
	Data    interface{} `json:"data"`
}

func ok(c echo.Context, data interface{}) error {
	return c.JSON(http.StatusOK, result{Success: 0, Message: "ok", Data: data})
}

func errResult(c echo.Context, code int, msg string) error {
	return c.JSON(code, result{Success: -1, Message: msg, Data: nil})
}

// runWithTimeout executes cmd with a deadline and returns stdout.
// Returns an empty byte slice on failure rather than propagating the error,
// so callers can return an empty-but-valid JSON response instead of HTTP 500.
func runWithTimeout(timeout time.Duration, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	return exec.CommandContext(ctx, name, args...).Output()
}

// --------------------------------------------------------------------------
// GET /v1/local-storage/disks
// --------------------------------------------------------------------------

// lsblkRoot is the top-level structure returned by lsblk -J.
type lsblkRoot struct {
	BlockDevices []json.RawMessage `json:"blockdevices"`
}

// GetDisks returns a list of top-level block devices (disks only, no partitions).
// Uses lsblk -J so the output is already structured JSON — we parse and re-wrap
// it in the standard Result envelope.
func GetDisks(c echo.Context) error {
	out, err := runWithTimeout(10*time.Second,
		"lsblk", "-J", "-b",
		"-o", "NAME,SIZE,TYPE,MODEL,SERIAL,MOUNTPOINT,ROTA,TRAN,VENDOR",
		"--nodeps",
	)
	if err != nil {
		// lsblk not available (container / minimal image) — return empty list
		return ok(c, []interface{}{})
	}

	var root lsblkRoot
	if err := json.Unmarshal(out, &root); err != nil {
		return ok(c, []interface{}{})
	}

	if root.BlockDevices == nil {
		return ok(c, []json.RawMessage{})
	}
	return ok(c, root.BlockDevices)
}

// --------------------------------------------------------------------------
// GET /v1/local-storage/mounts
// --------------------------------------------------------------------------

// findmntRoot is the top-level structure returned by findmnt -J.
type findmntRoot struct {
	FileSystems []json.RawMessage `json:"filesystems"`
}

// GetMounts returns a list of mounted filesystems via findmnt.
func GetMounts(c echo.Context) error {
	out, err := runWithTimeout(10*time.Second,
		"findmnt", "-J",
		"-o", "TARGET,SOURCE,FSTYPE,SIZE,AVAIL,USE%,OPTIONS",
	)
	if err != nil {
		return ok(c, []interface{}{})
	}

	var root findmntRoot
	if err := json.Unmarshal(out, &root); err != nil {
		return ok(c, []interface{}{})
	}

	if root.FileSystems == nil {
		return ok(c, []json.RawMessage{})
	}
	return ok(c, root.FileSystems)
}

// --------------------------------------------------------------------------
// GET /v1/local-storage/health
// --------------------------------------------------------------------------

// StorageHealth is the payload returned by GetStorageHealth.
type StorageHealth struct {
	LsblkAvailable   bool     `json:"lsblk_available"`
	FindmntAvailable bool     `json:"findmnt_available"`
	DfLines          []string `json:"df_lines"`
}

// GetStorageHealth returns a lightweight health summary of storage tooling.
func GetStorageHealth(c echo.Context) error {
	_, lsblkErr := exec.LookPath("lsblk")
	_, findmntErr := exec.LookPath("findmnt")

	out, _ := runWithTimeout(5*time.Second,
		"df", "-h", "--output=source,size,avail,pcent,target",
	)

	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) == 1 && lines[0] == "" {
		lines = nil
	}

	return ok(c, StorageHealth{
		LsblkAvailable:   lsblkErr == nil,
		FindmntAvailable: findmntErr == nil,
		DfLines:          lines,
	})
}
