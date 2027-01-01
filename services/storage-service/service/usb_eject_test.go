package service

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"syscall"
	"testing"

	"github.com/IceWhaleTech/CasaOS-LocalStorage/model"
	"github.com/moby/sys/mountinfo"
)

func usbStick() model.LSBLKModel {
	return model.LSBLKModel{
		Path: "/dev/sdb", Type: "disk", Tran: "usb",
		Children: []model.LSBLKModel{
			{Path: "/dev/sdb1", Type: "part", FsType: "vfat", UUID: "AAAA"},
			{Path: "/dev/sdb2", Type: "part", FsType: "ext4", UUID: "BBBB"},
		},
	}
}

// fakeEjector has two mounts on the stick and one on another disk.
func fakeEjector(t *testing.T, unmounted *[]string) usbEjector {
	t.Helper()
	sys := t.TempDir()
	if err := os.MkdirAll(filepath.Join(sys, "block", "sdb", "device"), 0o755); err != nil {
		t.Fatal(err)
	}
	return usbEjector{
		sys: sys,
		mounts: func() ([]*mountinfo.Info, error) {
			return []*mountinfo.Info{
				{Source: "/dev/sda1", Mountpoint: "/"},
				{Source: "/dev/sdb1", Mountpoint: "/media/devmon/STICK"},
				{Source: "/dev/sdb2", Mountpoint: "/media/devmon/STICK/inner"},
			}, nil
		},
		unmount: func(p string) error { *unmounted = append(*unmounted, p); return nil },
		claimed: func(string) (bool, error) { return false, nil },
	}
}

func poweredDown(e usbEjector) bool {
	_, err := os.Stat(filepath.Join(e.sys, "block", "sdb", "device", "delete"))
	return err == nil
}

func TestEjectUnmountsEveryPartitionThenPowersDown(t *testing.T) {
	var unmounted []string
	e := fakeEjector(t, &unmounted)
	if err := e.eject(usbStick(), nil); err != nil {
		t.Fatal(err)
	}
	if want := []string{"/media/devmon/STICK/inner", "/media/devmon/STICK"}; !reflect.DeepEqual(unmounted, want) {
		t.Errorf("unmounted %v, want %v", unmounted, want)
	}
	if !poweredDown(e) {
		t.Error("the drive was not powered down")
	}
}

func TestEjectReportsABusyDriveAndLeavesItOn(t *testing.T) {
	var unmounted []string
	busyMount := fakeEjector(t, &unmounted)
	busyMount.unmount = func(string) error { return syscall.EBUSY }

	// Unmounted here, but a container still has its own copy of the mount.
	heldElsewhere := fakeEjector(t, &unmounted)
	heldElsewhere.claimed = func(string) (bool, error) { return true, nil }

	for name, e := range map[string]usbEjector{"busy mount": busyMount, "held by a container": heldElsewhere} {
		if err := e.eject(usbStick(), nil); !errors.Is(err, ErrUSBDriveBusy) {
			t.Errorf("%s: got %v", name, err)
		}
		if poweredDown(e) {
			t.Errorf("%s: a drive in use was powered down", name)
		}
	}
}

func TestEjectRefusesOtherDrives(t *testing.T) {
	sata := usbStick()
	sata.Tran = "sata"
	partition := usbStick()
	partition.Type = "part"
	raid := usbStick()
	raid.Children[1].FsType = "linux_raid_member"

	cases := map[string]struct {
		disk   model.LSBLKModel
		pooled map[string]bool
		want   error
	}{
		"sata disk":        {sata, nil, ErrNotUSBDrive},
		"partition":        {partition, nil, ErrNotUSBDrive},
		"missing disk":     {model.LSBLKModel{}, nil, ErrNotUSBDrive},
		"raid member":      {raid, nil, ErrUSBDriveInPool},
		"in mergerfs pool": {usbStick(), map[string]bool{"BBBB": true}, ErrUSBDriveInPool},
	}
	for name, c := range cases {
		var unmounted []string
		e := fakeEjector(t, &unmounted)
		if err := e.eject(c.disk, c.pooled); !errors.Is(err, c.want) {
			t.Errorf("%s: got %v, want %v", name, err, c.want)
		}
		if len(unmounted) > 0 || poweredDown(e) {
			t.Errorf("%s: the drive was touched", name)
		}
	}

	// A NAS that boots from a USB drive.
	var unmounted []string
	e := fakeEjector(t, &unmounted)
	e.mounts = func() ([]*mountinfo.Info, error) {
		return []*mountinfo.Info{{Source: "/dev/sdb1", Mountpoint: "/media/x"}, {Source: "/dev/sdb2", Mountpoint: "/"}}, nil
	}
	if err := e.eject(usbStick(), nil); !errors.Is(err, ErrUSBDriveOfSystem) || len(unmounted) > 0 {
		t.Errorf("system drive: got %v, unmounted %v", err, unmounted)
	}
}
