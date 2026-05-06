package route

import (
	"net/http"
	"os/exec"
	"strings"

	"github.com/labstack/echo/v4"
)

// DiskInfo represents basic disk information from lsblk.
type DiskInfo struct {
	Name   string `json:"name"`
	Size   string `json:"size"`
	Type   string `json:"type"`
	Model  string `json:"model"`
	Serial string `json:"serial"`
	Mount  string `json:"mountpoint,omitempty"`
}

// GetDisks returns a list of block devices via lsblk.
func GetDisks(c echo.Context) error {
	out, err := exec.Command("lsblk", "-J", "-o", "NAME,SIZE,TYPE,MODEL,SERIAL,MOUNTPOINT", "--nodeps").Output()
	if err != nil {
		// Return empty list on systems without lsblk
		return c.JSON(http.StatusOK, map[string]interface{}{
			"success": 0,
			"message": "ok",
			"data":    []DiskInfo{},
		})
	}
	return c.JSONBlob(http.StatusOK, out)
}

// GetMounts returns currently mounted filesystems.
func GetMounts(c echo.Context) error {
	out, err := exec.Command("findmnt", "-J", "-o", "TARGET,SOURCE,FSTYPE,SIZE,AVAIL,USE%").Output()
	if err != nil {
		out = []byte(`{"filesystems":[]}`)
	}
	return c.JSONBlob(http.StatusOK, out)
}

// GetStorageHealth returns a basic health summary.
func GetStorageHealth(c echo.Context) error {
	// Check if lsblk is available
	_, err := exec.LookPath("lsblk")
	lsblkOK := err == nil

	// Check df output
	out, _ := exec.Command("df", "-h", "--output=source,size,avail,pcent,target").Output()
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")

	return c.JSON(http.StatusOK, map[string]interface{}{
		"success": 0,
		"message": "ok",
		"data": map[string]interface{}{
			"lsblk_available": lsblkOK,
			"mounts":          lines,
		},
	})
}
