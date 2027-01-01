package service

// Ejecting a USB drive (#221).
//
// "You can unplug it now" has to be true. An unmount here is not enough for
// that: a container that was started while the drive was mounted keeps its
// own copy of the mount, and goes on writing to the drive after the NAS has
// unmounted it. So nothing is forced or detached lazily, and at the end the
// kernel is asked whether anybody still holds the drive.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"github.com/IceWhaleTech/CasaOS-LocalStorage/model"
	"github.com/moby/sys/mountinfo"
	"go.uber.org/zap"
)

var (
	ErrNotUSBDrive      = errors.New("this is not a USB drive that is plugged in")
	ErrUSBDriveBusy     = errors.New("the drive is in use: close its files and stop the apps and copies that use it, then try again")
	ErrUSBDriveInPool   = errors.New("the drive is part of a storage pool or RAID array: take it out of the pool first")
	ErrUSBDriveOfSystem = errors.New("the system runs from this drive, so it cannot be ejected")
)

// usbMountRoots are the folders a drive that can be unplugged is mounted under.
var usbMountRoots = append([]string{"/run/media"}, mountRoots...)

// umountNoFollow is UMOUNT_NOFOLLOW, which package syscall does not have.
const umountNoFollow = 0x8

// usbEjector holds what touches the machine, so that tests can replace it.
type usbEjector struct {
	sys     string // /sys
	mounts  func() ([]*mountinfo.Info, error)
	unmount func(mountPoint string) error
	// claimed reports whether any process or mount, in any container, still
	// holds the disk or one of its partitions.
	claimed func(device string) (bool, error)
	// wait is how long a file system may take to let go after its unmount.
	// ntfs-3g closes the drive a moment later.
	wait time.Duration
}

func newUSBEjector() usbEjector {
	return usbEjector{
		sys:     "/sys",
		mounts:  func() ([]*mountinfo.Info, error) { return mountinfo.GetMounts(nil) },
		unmount: func(mountPoint string) error { return syscall.Unmount(mountPoint, umountNoFollow) },
		claimed: deviceClaimed,
		wait:    5 * time.Second,
	}
}

// deviceClaimed opens the whole disk exclusively, which the kernel refuses
// while it or one of its partitions is mounted anywhere.
func deviceClaimed(device string) (bool, error) {
	fd, err := syscall.Open(device, syscall.O_RDONLY|syscall.O_EXCL|syscall.O_CLOEXEC, 0)
	if errors.Is(err, syscall.EBUSY) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	return false, syscall.Close(fd)
}

// EjectUSB unmounts every file system of the USB drive at path and powers the
// drive down.
func (d *diskService) EjectUSB(path string) error {
	if !devicePathPattern.MatchString(path) || strings.Contains(path, "..") {
		return ErrNotUSBDrive
	}
	pooled := map[string]bool{}
	merges, err := MyService.LocalStorage().GetMergeAllFromDB(nil)
	if err != nil {
		return err
	}
	for _, merge := range merges {
		for _, volume := range merge.SourceVolumes {
			if volume.UUID != "" {
				pooled[volume.UUID] = true
			}
		}
	}
	return newUSBEjector().eject(d.GetDiskInfo(path), pooled)
}

func (e usbEjector) eject(disk model.LSBLKModel, pooled map[string]bool) error {
	if disk.Type != "disk" || disk.Tran != "usb" {
		return ErrNotUSBDrive
	}
	devices := map[string]bool{}
	if err := e.collect(disk, pooled, devices); err != nil {
		return err
	}

	all, err := e.mounts()
	if err != nil {
		return err
	}
	mountPoints := []string{}
	for _, m := range all {
		if !devices[m.Source] {
			continue
		}
		if !underAny(m.Mountpoint, usbMountRoots) {
			return ErrUSBDriveOfSystem
		}
		mountPoints = append(mountPoints, m.Mountpoint)
	}

	// The last one mounted first: it can sit inside an earlier one.
	for i := len(mountPoints) - 1; i >= 0; i-- {
		if err := e.unmount(mountPoints[i]); err != nil {
			if errors.Is(err, syscall.EBUSY) {
				return ErrUSBDriveBusy
			}
			return fmt.Errorf("%s could not be unmounted: %w", mountPoints[i], err)
		}
		// Only ever removes an empty folder.
		_ = os.Remove(mountPoints[i])
	}

	for deadline := time.Now().Add(e.wait); ; time.Sleep(100 * time.Millisecond) {
		claimed, err := e.claimed(disk.Path)
		if err != nil {
			return fmt.Errorf("could not check that the drive is free: %w", err)
		}
		if !claimed {
			break
		}
		if time.Now().After(deadline) {
			return ErrUSBDriveBusy
		}
	}

	// Everything is written by now. Removing the device also makes the drive
	// empty its own cache and stop; a drive that can't do that is still safe
	// to unplug.
	remove := filepath.Join(e.sys, "block", filepath.Base(disk.Path), "device", "delete")
	if err := os.WriteFile(remove, []byte("1"), 0o200); err != nil {
		logger.Info("USB drive unmounted but not powered down", zap.String("path", disk.Path), zap.Error(err))
	}
	return nil
}

// collect adds blk and everything on it to devices, and fails when part of it
// belongs to a pool: unplugging that would break the pool.
func (e usbEjector) collect(blk model.LSBLKModel, pooled, devices map[string]bool) error {
	switch blk.FsType {
	case "linux_raid_member", "zfs_member", "LVM2_member":
		return ErrUSBDriveInPool
	case "btrfs":
		members, _ := filepath.Glob(filepath.Join(e.sys, "fs", "btrfs", blk.UUID, "devices", "*"))
		if len(members) > 1 {
			return ErrUSBDriveInPool
		}
	}
	if pooled[blk.UUID] {
		return ErrUSBDriveInPool
	}
	devices[blk.Path] = true
	for _, child := range blk.Children {
		if err := e.collect(child, pooled, devices); err != nil {
			return err
		}
	}
	return nil
}

func underAny(path string, roots []string) bool {
	for _, root := range roots {
		if strings.HasPrefix(path, root+"/") {
			return true
		}
	}
	return false
}
