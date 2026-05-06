package route

import (
	"bufio"
	"encoding/json"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/labstack/echo/v4"
)

// diskNameRE restricts disk names to safe characters (sda, nvme0n1, vda, etc.).
// This prevents command injection via the :name URL parameter.
var diskNameRE = regexp.MustCompile(`^[a-zA-Z0-9]+$`)

// --------------------------------------------------------------------------
// GET /v1/local-storage/disks/:name
// --------------------------------------------------------------------------

// DiskDetail holds detailed block device info for a single disk.
type DiskDetail struct {
	Device      string            `json:"device"`
	BlockDevice json.RawMessage   `json:"block_device,omitempty"`
	Error       string            `json:"error,omitempty"`
}

// GetDiskDetail returns full lsblk detail for a single disk specified by :name.
// The name is validated against a strict allowlist regex before use.
func GetDiskDetail(c echo.Context) error {
	name := c.Param("name")
	if !diskNameRE.MatchString(name) {
		return errResult(c, http.StatusBadRequest, "invalid disk name")
	}

	device := "/dev/" + name
	out, err := runWithTimeout(10*time.Second,
		"lsblk", "-J", "-b",
		"-o", "NAME,SIZE,TYPE,MODEL,SERIAL,MOUNTPOINT,FSTYPE,LABEL,UUID,ROTA,TRAN,VENDOR,STATE,SCHED",
		device,
	)
	if err != nil {
		return ok(c, DiskDetail{Device: device, Error: "device not found or lsblk unavailable"})
	}

	var root lsblkRoot
	if err := json.Unmarshal(out, &root); err != nil || len(root.BlockDevices) == 0 {
		return ok(c, DiskDetail{Device: device, Error: "failed to parse lsblk output"})
	}

	return ok(c, DiskDetail{Device: device, BlockDevice: root.BlockDevices[0]})
}

// --------------------------------------------------------------------------
// GET /v1/local-storage/partitions
// --------------------------------------------------------------------------

// PartitionInfo holds per-partition information from lsblk.
type PartitionInfo struct {
	Name       string `json:"name"`
	Size       string `json:"size"`
	Type       string `json:"type"`
	FSType     string `json:"fstype"`
	Label      string `json:"label"`
	UUID       string `json:"uuid"`
	MountPoint string `json:"mountpoint"`
	Parent     string `json:"pkname"`
}

// lsblkPartRoot is the top-level lsblk -J structure when using --pairs is avoided.
type lsblkPartRoot struct {
	BlockDevices []json.RawMessage `json:"blockdevices"`
}

// GetPartitions returns all partition-type block devices across all disks.
func GetPartitions(c echo.Context) error {
	out, err := runWithTimeout(10*time.Second,
		"lsblk", "-J", "-b",
		"-o", "NAME,SIZE,TYPE,FSTYPE,LABEL,UUID,MOUNTPOINT,PKNAME",
	)
	if err != nil {
		return ok(c, []interface{}{})
	}

	// lsblk -J returns a tree; flatten by re-parsing raw JSON
	var raw struct {
		BlockDevices []json.RawMessage `json:"blockdevices"`
	}
	if err := json.Unmarshal(out, &raw); err != nil {
		return ok(c, []interface{}{})
	}

	return ok(c, raw.BlockDevices)
}

// --------------------------------------------------------------------------
// GET /v1/local-storage/raid
// --------------------------------------------------------------------------

// RAIDStatus holds parsed /proc/mdstat output.
type RAIDStatus struct {
	Available bool            `json:"available"`
	Arrays    []RAIDArrayInfo `json:"arrays"`
	Raw       string          `json:"raw,omitempty"`
}

// RAIDArrayInfo describes a single MD RAID array.
type RAIDArrayInfo struct {
	Name   string `json:"name"`
	State  string `json:"state"`
	Level  string `json:"level"`
	Active int    `json:"active_members"`
	Total  int    `json:"total_members"`
	Status string `json:"status_line"`
}

// GetRAIDStatus reads /proc/mdstat and returns parsed RAID array status.
// Returns available=false with an empty array list when no RAID is configured.
func GetRAIDStatus(c echo.Context) error {
	data, err := os.ReadFile("/proc/mdstat")
	if err != nil {
		return ok(c, RAIDStatus{Available: false, Arrays: []RAIDArrayInfo{}})
	}

	raw := string(data)
	arrays := parseMdstat(raw)

	return ok(c, RAIDStatus{
		Available: true,
		Arrays:    arrays,
		Raw:       raw,
	})
}

// parseMdstat extracts array info from /proc/mdstat content.
// Format example:
//
//	md0 : active raid1 sdb1[1] sda1[0]
//	      1953381440 blocks super 1.2 [2/2] [UU]
func parseMdstat(content string) []RAIDArrayInfo {
	var arrays []RAIDArrayInfo
	lines := strings.Split(content, "\n")

	for i, line := range lines {
		line = strings.TrimSpace(line)
		if !strings.Contains(line, " : active") && !strings.Contains(line, " : inactive") {
			continue
		}

		parts := strings.Fields(line)
		if len(parts) < 3 {
			continue
		}

		info := RAIDArrayInfo{
			Name:  parts[0],
			State: parts[2],
		}

		// Extract RAID level (raid0, raid1, raid5, etc.)
		for _, p := range parts[3:] {
			if strings.HasPrefix(p, "raid") || p == "linear" || p == "multipath" {
				info.Level = p
				break
			}
		}

		// Count members in format: sdXN[N]
		memberRE := regexp.MustCompile(`\w+\[\d+\]`)
		members := memberRE.FindAllString(line, -1)
		info.Total = len(members)
		info.Active = len(members) // refined below

		// Next line has [A/T] [UU..] status
		if i+1 < len(lines) {
			statusLine := strings.TrimSpace(lines[i+1])
			info.Status = statusLine

			// Parse [A/T] — e.g. [2/2] or [3/4]
			atRE := regexp.MustCompile(`\[(\d+)/(\d+)\]`)
			if m := atRE.FindStringSubmatch(statusLine); len(m) == 3 {
				_, _ = m[1], m[2]
				// Count U (up) vs _ (degraded) in the [UU_] bitmask
				bitmaskRE := regexp.MustCompile(`\[([U_]+)\]`)
				if bm := bitmaskRE.FindStringSubmatch(statusLine); len(bm) == 2 {
					info.Active = strings.Count(bm[1], "U")
					info.Total = len(bm[1])
				}
			}
		}

		arrays = append(arrays, info)
	}

	if arrays == nil {
		arrays = []RAIDArrayInfo{}
	}
	return arrays
}

// --------------------------------------------------------------------------
// GET /v1/local-storage/stats
// --------------------------------------------------------------------------

// MountStat holds per-mount usage statistics from df.
type MountStat struct {
	Source    string `json:"source"`
	Target    string `json:"target"`
	FSType    string `json:"fstype"`
	Size      string `json:"size"`
	Used      string `json:"used"`
	Available string `json:"available"`
	UsePercent string `json:"use_percent"`
}

// GetStorageStats returns per-mount usage statistics via df.
// Excludes pseudo-filesystems (tmpfs, devtmpfs, overlay, etc.) to keep
// output relevant to real storage.
func GetStorageStats(c echo.Context) error {
	out, err := runWithTimeout(10*time.Second,
		"df", "-h", "--output=source,target,fstype,size,used,avail,pcent",
		"-x", "tmpfs", "-x", "devtmpfs", "-x", "overlay",
		"-x", "squashfs", "-x", "efivarfs", "-x", "proc",
	)
	if err != nil {
		return ok(c, []MountStat{})
	}

	stats := parseDfOutput(string(out))
	return ok(c, stats)
}

// parseDfOutput parses df -h --output=source,target,fstype,size,used,avail,pcent output.
func parseDfOutput(output string) []MountStat {
	var stats []MountStat
	scanner := bufio.NewScanner(strings.NewReader(output))
	firstLine := true

	for scanner.Scan() {
		line := scanner.Text()
		if firstLine {
			firstLine = false
			continue // skip header
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		fields := strings.Fields(line)
		if len(fields) < 7 {
			continue
		}

		stats = append(stats, MountStat{
			Source:     fields[0],
			Target:     fields[1],
			FSType:     fields[2],
			Size:       fields[3],
			Used:       fields[4],
			Available:  fields[5],
			UsePercent: fields[6],
		})
	}

	if stats == nil {
		stats = []MountStat{}
	}
	return stats
}
