package service

import (
	"errors"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

// devicePathPattern matches block device paths such as /dev/sda1,
// /dev/nvme0n1p1, /dev/mmcblk0p1 and /dev/mapper/vg-data.
var devicePathPattern = regexp.MustCompile(`^/dev/[A-Za-z0-9][A-Za-z0-9._:+-]*(/[A-Za-z0-9][A-Za-z0-9._:+-]*)*$`)

// mountRoots are the only directories storage may be mounted under.
var mountRoots = []string{"/media", "/mnt", "/DATA"}

var (
	ErrInvalidDevicePath = errors.New("invalid device path")
	ErrInvalidMountPoint = errors.New("mount point must be a folder under /media, /mnt or /DATA")
)

// ValidateMountArgs checks a device path and mount point before they are
// handed to the mount helper.
func ValidateMountArgs(device, mountPoint string) error {
	if !devicePathPattern.MatchString(device) || strings.Contains(device, "..") {
		return ErrInvalidDevicePath
	}

	if !filepath.IsAbs(mountPoint) || filepath.Clean(mountPoint) != mountPoint {
		return ErrInvalidMountPoint
	}
	for _, r := range mountPoint {
		if r < 0x20 || r == 0x7f {
			return ErrInvalidMountPoint
		}
	}
	for _, root := range mountRoots {
		if strings.HasPrefix(mountPoint, root+"/") {
			return nil
		}
	}
	return ErrInvalidMountPoint
}

// mountCommand runs the helper's do_mount with the device and mount point as
// separate arguments. The script text is constant; the values are never
// spliced into it, so nothing in them is interpreted by the shell.
func mountCommand(helperScript, device, mountPoint string) *exec.Cmd {
	return exec.Command("/bin/bash", "-c", `source "$0" && do_mount "$1" "$2"`, helperScript, device, mountPoint)
}
