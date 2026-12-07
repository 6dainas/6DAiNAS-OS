package service

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestValidateMountArgs(t *testing.T) {
	tests := []struct {
		name       string
		device     string
		mountPoint string
		wantErr    bool
	}{
		{"sata partition", "/dev/sdb1", "/media/Storage_sdb1", false},
		{"nvme partition", "/dev/nvme0n1p1", "/media/Data", false},
		{"device mapper", "/dev/mapper/vg-data", "/mnt/vg", false},
		{"data dir", "/dev/sdc1", "/DATA/Disk2", false},
		{"existing name with spaces", "/dev/sdb1", "/media/Storage_sdb1_My Disk", false},
		{"shell syntax in device", "/dev/sdb1;reboot", "/media/x", true},
		{"device outside /dev", "/etc/passwd", "/media/x", true},
		{"device traversal", "/dev/../etc/shadow", "/media/x", true},
		{"mount over /etc", "/dev/sdb1", "/etc", true},
		{"traversal out of /media", "/dev/sdb1", "/media/../etc/cron.d", true},
		{"mount root itself", "/dev/sdb1", "/media", true},
		{"relative mount point", "/dev/sdb1", "media/x", true},
		{"newline in mount point", "/dev/sdb1", "/media/x\ny", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateMountArgs(tt.device, tt.mountPoint)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ValidateMountArgs(%q, %q) error = %v, wantErr %v", tt.device, tt.mountPoint, err, tt.wantErr)
			}
		})
	}
}

// helperScript is the real mount helper shipped with storage-service.
func helperScript(t *testing.T) string {
	t.Helper()
	_, thisFile, _, _ := runtime.Caller(0)
	p := filepath.Join(filepath.Dir(thisFile), "..", "build", "sysroot", "usr", "share", "6dainas-os", "shell", "local-storage-helper.sh")
	if _, err := os.Stat(p); err != nil {
		t.Fatal(err)
	}
	return p
}

func writeExecutable(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte("#!/bin/bash\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
}

// TestDoMountNeverExecutesLabelsOrPaths runs the real do_mount with fake
// lsblk/blkid/mount commands. blkid reports a volume label containing shell
// syntax and the mount point contains a command substitution; neither may run.
func TestDoMountNeverExecutesLabelsOrPaths(t *testing.T) {
	tmp := t.TempDir()
	bin := filepath.Join(tmp, "bin")
	if err := os.Mkdir(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	pwnedByLabel := filepath.Join(tmp, "PWNED_BY_LABEL")
	pwnedByPath := filepath.Join(tmp, "PWNED_BY_PATH")
	mountLog := filepath.Join(tmp, "mount.log")

	writeExecutable(t, filepath.Join(bin, "lsblk"), "exit 0")
	writeExecutable(t, filepath.Join(bin, "blkid"), `if [ "$3" = "-s" ] && [ "$4" = "TYPE" ]; then echo ext4; exit 0; fi
echo 'ID_FS_LABEL=x$(touch `+pwnedByLabel+`)'
echo 'ID_FS_TYPE=ext4'`)
	writeExecutable(t, filepath.Join(bin, "mount"), `printf '%s\n' "$@" > `+mountLog)

	device := "/dev/sdz1"
	mountPoint := filepath.Join(tmp, "media", "disk$(touch "+pwnedByPath+")")

	cmd := mountCommand(helperScript(t), device, mountPoint)
	cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("do_mount failed: %v\n%s", err, out)
	}

	for _, f := range []string{pwnedByLabel, pwnedByPath} {
		if _, err := os.Stat(f); err == nil {
			t.Fatalf("injected command ran and created %s", f)
		}
	}

	got, err := os.ReadFile(mountLog)
	if err != nil {
		t.Fatalf("mount was not called: %v\n%s", err, out)
	}
	args := strings.Split(strings.TrimSpace(string(got)), "\n")
	if len(args) != 4 || args[0] != "-o" || args[1] != "noatime" || args[2] != device || args[3] != mountPoint {
		t.Fatalf("mount received unexpected arguments: %q", args)
	}
}
