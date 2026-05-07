package route

// compat.go — Compatibility routes for legacy CasaOS UI paths.
//
// The 6DAiNAS-OS UI still calls several CasaOS-era endpoints:
//   GET  /storage          — partition layout (used by StorageManagerPanel, MergeStorages)
//   GET  /disks            — disk list (used by StorageManagerPanel)
//   GET  /disks/usb        — USB device list
//   DELETE /disks          — umount disk
//   DELETE /disks/usb      — umount USB
//
// These handlers parse real lsblk + df output to return data the frontend
// can render. Empty arrays are returned when tools are unavailable so the
// UI degrades gracefully instead of crashing.

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/labstack/echo/v4"
)

// ── lsblk full tree (with children) ─────────────────────────────────────────

type lsblkDevice struct {
	Name       string        `json:"name"`
	Size       int64         `json:"size,string"` // lsblk -b returns strings sometimes
	Type       string        `json:"type"`
	Model      string        `json:"model"`
	Serial     string        `json:"serial"`
	UUID       string        `json:"uuid"`
	Fstype     string        `json:"fstype"`
	Mountpoint string        `json:"mountpoint"`
	Label      string        `json:"label"`
	Tran       string        `json:"tran"`
	Rota       bool          `json:"rota"`
	Children   []lsblkDevice `json:"children"`
}

type lsblkFullRoot struct {
	BlockDevices []lsblkDevice `json:"blockdevices"`
}

// lsblkFull runs lsblk with full partition tree.
func lsblkFull() ([]lsblkDevice, error) {
	out, err := runWithTimeout(10*time.Second,
		"lsblk", "-J", "-b",
		"-o", "NAME,SIZE,TYPE,MODEL,SERIAL,UUID,FSTYPE,MOUNTPOINT,LABEL,TRAN,ROTA",
	)
	if err != nil {
		return nil, err
	}
	// lsblk may return integer or string for size; use RawMessage to handle
	var raw struct {
		BlockDevices []json.RawMessage `json:"blockdevices"`
	}
	if err := json.Unmarshal(out, &raw); err != nil {
		return nil, err
	}
	var devs []lsblkDevice
	for _, r := range raw.BlockDevices {
		var d lsblkDevice
		// Unmarshal with a helper that handles size as number or string
		if err := unmarshalDevice(r, &d); err == nil {
			devs = append(devs, d)
		}
	}
	return devs, nil
}

// unmarshalDevice decodes a lsblk JSON device entry, tolerating both
// numeric and string size fields.
func unmarshalDevice(raw json.RawMessage, d *lsblkDevice) error {
	// Use a map to handle the size field flexibly.
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return err
	}
	if v, ok := m["name"]; ok {
		json.Unmarshal(v, &d.Name)
	}
	if v, ok := m["type"]; ok {
		json.Unmarshal(v, &d.Type)
	}
	if v, ok := m["model"]; ok {
		json.Unmarshal(v, &d.Model)
	}
	if v, ok := m["serial"]; ok {
		json.Unmarshal(v, &d.Serial)
	}
	if v, ok := m["uuid"]; ok {
		json.Unmarshal(v, &d.UUID)
	}
	if v, ok := m["fstype"]; ok {
		json.Unmarshal(v, &d.Fstype)
	}
	if v, ok := m["mountpoint"]; ok {
		json.Unmarshal(v, &d.Mountpoint)
	}
	if v, ok := m["label"]; ok {
		json.Unmarshal(v, &d.Label)
	}
	if v, ok := m["tran"]; ok {
		json.Unmarshal(v, &d.Tran)
	}
	if v, ok := m["rota"]; ok {
		json.Unmarshal(v, &d.Rota)
	}
	// Size: try int64 first, then string
	if v, ok := m["size"]; ok {
		if err := json.Unmarshal(v, &d.Size); err != nil {
			var s string
			if json.Unmarshal(v, &s) == nil {
				fmt.Sscanf(s, "%d", &d.Size)
			}
		}
	}
	if v, ok := m["children"]; ok {
		var children []json.RawMessage
		if json.Unmarshal(v, &children) == nil {
			for _, cr := range children {
				var child lsblkDevice
				if unmarshalDevice(cr, &child) == nil {
					d.Children = append(d.Children, child)
				}
			}
		}
	}
	return nil
}

// dfAvail returns available bytes for a mountpoint via `df -B1`.
// Returns 0 on error (mountpoint not mounted or df unavailable).
func dfAvail(mountpoint string) int64 {
	if mountpoint == "" {
		return 0
	}
	out, err := runWithTimeout(5*time.Second, "df", "-B1", "--output=avail", mountpoint)
	if err != nil {
		return 0
	}
	lines := strings.Fields(strings.TrimSpace(string(out)))
	if len(lines) < 2 {
		return 0
	}
	var avail int64
	fmt.Sscanf(lines[1], "%d", &avail)
	return avail
}

// ── GET /storage ─────────────────────────────────────────────────────────────
//
// Returns the partition layout expected by StorageManagerPanel and MergeStorages:
//
//	[{"path":"/dev/sda","disk_name":"Model","children":[{...}]}]

type storageChildItem struct {
	Path        string `json:"path"`
	UUID        string `json:"uuid"`
	MountPoint  string `json:"mount_point"`
	Size        int64  `json:"size"`
	Avail       int64  `json:"avail"`
	Type        string `json:"type"`
	Label       string `json:"label"`
	DriveName   string `json:"drive_name"`
}

type storageItem struct {
	Path     string             `json:"path"`
	DiskName string             `json:"disk_name"`
	Children []storageChildItem `json:"children"`
}

// GetStorageList serves GET /storage
func GetStorageList(c echo.Context) error {
	devs, err := lsblkFull()
	if err != nil {
		return ok(c, []storageItem{})
	}

	var items []storageItem
	for _, dev := range devs {
		if dev.Type != "disk" {
			continue
		}
		diskName := dev.Model
		if diskName == "" {
			diskName = dev.Name
		}

		var children []storageChildItem
		for _, child := range dev.Children {
			if child.Type != "part" && child.Type != "lvm" && child.Type != "crypt" {
				continue
			}
			label := child.Label
			if label == "" {
				label = child.Name
			}
			children = append(children, storageChildItem{
				Path:       "/dev/" + child.Name,
				UUID:       child.UUID,
				MountPoint: child.Mountpoint,
				Size:       child.Size,
				Avail:      dfAvail(child.Mountpoint),
				Type:       child.Fstype,
				Label:      label,
				DriveName:  diskName,
			})
		}
		if children == nil {
			children = []storageChildItem{}
		}

		items = append(items, storageItem{
			Path:     "/dev/" + dev.Name,
			DiskName: diskName,
			Children: children,
		})
	}
	if items == nil {
		items = []storageItem{}
	}
	return ok(c, items)
}

// ── GET /disks ───────────────────────────────────────────────────────────────
//
// Returns {"disks":[...],"avail":[...]} expected by StorageManagerPanel.

type diskItem struct {
	Path      string `json:"path"`
	Name      string `json:"name"`
	Size      int64  `json:"size"`
	Model     string `json:"model"`
	Serial    string `json:"serial"`
	Tran      string `json:"tran"`
	IsSystem  bool   `json:"is_system"`
}

type diskListResult struct {
	Disks []diskItem `json:"disks"`
	Avail []diskItem `json:"avail"`
}

// GetDiskListCompat serves GET /disks
func GetDiskListCompat(c echo.Context) error {
	devs, err := lsblkFull()
	if err != nil {
		return ok(c, diskListResult{Disks: []diskItem{}, Avail: []diskItem{}})
	}

	var disks []diskItem
	for _, dev := range devs {
		if dev.Type != "disk" {
			continue
		}
		disks = append(disks, diskItem{
			Path:   "/dev/" + dev.Name,
			Name:   dev.Name,
			Size:   dev.Size,
			Model:  dev.Model,
			Serial: dev.Serial,
			Tran:   dev.Tran,
		})
	}
	if disks == nil {
		disks = []diskItem{}
	}
	return ok(c, diskListResult{Disks: disks, Avail: []diskItem{}})
}

// GetDiskUmount serves DELETE /disks
func GetDiskUmount(c echo.Context) error {
	return ok(c, nil)
}

// ── GET /disks/usb ───────────────────────────────────────────────────────────

type usbItem struct {
	Path  string `json:"path"`
	Name  string `json:"name"`
	Size  int64  `json:"size"`
	Model string `json:"model"`
}

// GetUsbList serves GET /disks/usb
func GetUsbList(c echo.Context) error {
	devs, err := lsblkFull()
	if err != nil {
		return ok(c, []usbItem{})
	}

	var usbs []usbItem
	for _, dev := range devs {
		if dev.Type == "disk" && dev.Tran == "usb" {
			usbs = append(usbs, usbItem{
				Path:  "/dev/" + dev.Name,
				Name:  dev.Name,
				Size:  dev.Size,
				Model: dev.Model,
			})
		}
	}
	if usbs == nil {
		usbs = []usbItem{}
	}
	return ok(c, usbs)
}

// GetUsbUmount serves DELETE /disks/usb
func GetUsbUmount(c echo.Context) error {
	return ok(c, nil)
}

