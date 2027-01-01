package configbackup

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/moby/sys/mountinfo"
)

// testManager has a system disk, and a data disk mounted on a folder that
// passes for /mnt/data.
func testManager(t *testing.T) *Manager {
	t.Helper()
	root := t.TempDir()
	m := &Manager{
		dir:          filepath.Join(root, "backups"),
		settingsFile: filepath.Join(root, "backup.conf"),
		script:       filepath.Join(root, "backup.sh"),
		mounts: func() ([]*mountinfo.Info, error) {
			return []*mountinfo.Info{
				{Mountpoint: "/", Source: "/dev/sda1", Major: 8, Minor: 1},
				{Mountpoint: "/mnt/data", Source: "/dev/sdb1", Major: 8, Minor: 17, Options: "rw,relatime"},
				{Mountpoint: "/mnt/readonly", Source: "/dev/sdc1", Major: 8, Minor: 33, Options: "ro"},
				{Mountpoint: "/mnt/bind", Source: "/dev/sda1", Major: 8, Minor: 1, Options: "rw"},
				{Mountpoint: "/mnt/host/share", Source: "//host/share", FSType: "cifs", Options: "rw"},
				{Mountpoint: "/mnt/a\nKEEP=1", Source: "/dev/sdd1", Major: 8, Minor: 49, Options: "rw"},
				{Mountpoint: "/DATA", Source: "a:b", FSType: "fuse.mergerfs", Minor: 50, Options: "rw"},
				{Mountpoint: "/boot", Source: "/dev/sda2", Major: 8, Minor: 2, Options: "rw"},
			}, nil
		},
		run:       func(string, ...string) ([]byte, error) { return nil, nil },
		startWait: 50 * time.Millisecond,
	}
	for path, data := range map[string]string{m.script: "#!/bin/bash\n"} {
		write(t, path, data)
	}
	if err := os.Mkdir(m.dir, 0o700); err != nil {
		t.Fatal(err)
	}
	return m
}

func write(t *testing.T, path, data string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

func lock(t *testing.T, m *Manager) func() {
	t.Helper()
	f, err := os.Create(filepath.Join(m.dir, ".lock"))
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	return func() { f.Close() }
}

func TestSettings(t *testing.T) {
	m := testManager(t)
	if got := m.settings(); got != (Settings{Enabled: true, Keep: DefaultKeep}) {
		t.Fatalf("defaults: %+v", got)
	}
	want := Settings{Enabled: false, Keep: 3, Destination: "/mnt/data"}
	if err := m.SaveSettings(want); err != nil {
		t.Fatal(err)
	}
	if got := m.settings(); got != want {
		t.Fatalf("saved %+v, read %+v", want, got)
	}
	for destination, wantErr := range map[string]error{
		"/mnt/gone": ErrDestination, "/mnt/readonly": ErrDestination, "/mnt/bind": ErrDestination, "/boot": ErrDestination,
		"/mnt/host/share": ErrDestination, "/mnt/a\nKEEP=1": ErrDestination, "/DATA": nil, "": nil,
	} {
		if err := m.SaveSettings(Settings{Keep: 3, Destination: destination}); !errors.Is(err, wantErr) {
			t.Errorf("destination %q: %v, want %v", destination, err, wantErr)
		}
	}
	for _, keep := range []int{0, -1, MaxKeep + 1} {
		if err := m.SaveSettings(Settings{Keep: keep}); !errors.Is(err, ErrKeep) {
			t.Errorf("keep %d: %v", keep, err)
		}
	}

	// The other settings can change while the chosen disk is unplugged.
	write(t, m.settingsFile, "DESTINATION=/mnt/unplugged\nKEEP=junk\n")
	if err := m.SaveSettings(Settings{Enabled: true, Keep: 9, Destination: "/mnt/unplugged"}); err != nil {
		t.Error(err)
	}
}

func TestListAndArchive(t *testing.T) {
	m := testManager(t)
	good := "6dainas-os-backup-20270101_033000.tar.gz"
	write(t, filepath.Join(m.dir, good), "x")
	write(t, filepath.Join(m.dir, good+".partial"), "x")
	write(t, filepath.Join(m.dir, ".last-backup"), "RESULT=ok\n")
	link := "6dainas-os-backup-20270102_033000.tar.gz"
	if err := os.Symlink("/etc/shadow", filepath.Join(m.dir, link)); err != nil {
		t.Fatal(err)
	}
	overview, err := m.Overview()
	if err != nil {
		t.Fatal(err)
	}
	if len(overview.Backups) != 1 || overview.Backups[0].ID != "system/"+good {
		t.Fatalf("backups: %+v", overview.Backups)
	}
	if path, err := m.Archive("system/" + good); err != nil || path != filepath.Join(m.dir, good) {
		t.Errorf("Archive: %q, %v", path, err)
	}
	for _, id := range []string{"", good, "system/../backup.conf", "system/.last-backup", "system/" + link, "disk/" + good, "system/x/" + good} {
		if _, err := m.Archive(id); !errors.Is(err, ErrNotFound) {
			t.Errorf("Archive(%q): %v", id, err)
		}
	}
}

func TestUpload(t *testing.T) {
	m := testManager(t)
	for _, bad := range []string{"", "x", "PK\x03\x04 a zip file"} {
		if err := m.Upload(strings.NewReader(bad)); !errors.Is(err, ErrNotABackup) {
			t.Errorf("Upload(%q): %v", bad, err)
		}
	}
	if err := m.Upload(strings.NewReader("\x1f\x8bdata")); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(m.dir, uploadedName))
	if err != nil || string(data) != "\x1f\x8bdata" {
		t.Errorf("stored %q, %v", data, err)
	}
	if list, _ := m.list(Settings{}); len(list) != 1 || !list[0].Uploaded {
		t.Errorf("list: %+v", list)
	}
}

func TestStart(t *testing.T) {
	m := testManager(t)
	archive := "6dainas-os-backup-20270101_033000.tar.gz"
	write(t, filepath.Join(m.dir, archive), "x")
	var ran []string
	m.run = func(name string, args ...string) ([]byte, error) {
		ran = append([]string{name}, args...)
		return nil, nil
	}
	if err := m.StartRestore("system/" + archive); err != nil {
		t.Fatal(err)
	}
	command := strings.Join(ran, " ")
	if !strings.HasPrefix(command, "systemd-run --unit=6dainas-restore-now ") ||
		!strings.HasSuffix(command, m.script+" restore --yes "+filepath.Join(m.dir, archive)) {
		t.Errorf("ran %s", command)
	}
	if err := m.StartRestore("system/none"); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown backup: %v", err)
	}

	m.run = func(string, ...string) ([]byte, error) {
		return []byte("Unit 6dainas-backup-now.service was already loaded"), errors.New("exit status 1")
	}
	if err := m.StartBackup(); !errors.Is(err, ErrBusy) {
		t.Errorf("unit exists: %v", err)
	}
	unlock := lock(t, m)
	defer unlock()
	m.run = func(string, ...string) ([]byte, error) { t.Error("started during another job"); return nil, nil }
	if err := m.StartBackup(); !errors.Is(err, ErrBusy) {
		t.Errorf("locked: %v", err)
	}
}

func TestRunningAndInterrupted(t *testing.T) {
	m := testManager(t)
	write(t, filepath.Join(m.dir, ".last-backup"), "RESULT=running\nSTARTED=100\nFINISHED=\nLAST_SUCCESS=50\nMESSAGE=\n")
	unlock := lock(t, m)
	if overview, _ := m.Overview(); overview.Running != jobBackup {
		t.Errorf("running: %+v", overview)
	}
	unlock()
	overview, _ := m.Overview()
	if overview.Running != "" || overview.LastBackup.Result != ResultFailed || overview.LastBackup.LastSuccess != 50 {
		t.Errorf("after a power cut: %+v", overview)
	}
}

func TestAlerts(t *testing.T) {
	m := testManager(t)
	var events []map[string]string
	var busDown error
	check := func() {
		t.Helper()
		err := m.checkAlert(context.Background(), func(_ context.Context, event map[string]string) error {
			if busDown == nil {
				events = append(events, event)
			}
			return busDown
		})
		if !errors.Is(err, busDown) {
			t.Fatal(err)
		}
	}
	state := func(result, started string) {
		write(t, filepath.Join(m.dir, ".last-backup"), "RESULT="+result+"\nSTARTED="+started+"\nMESSAGE=The disk is full.\n")
	}
	expect := func(step string, severities ...string) {
		t.Helper()
		got := []string{}
		for _, event := range events {
			if event["id"] != alertID || event["title"] == "" || event["message"] == "" {
				t.Errorf("%s: incomplete event %v", step, event)
			}
			got = append(got, event["severity"])
		}
		if strings.Join(got, " ") != strings.Join(severities, " ") {
			t.Errorf("%s: %v, want %v", step, got, severities)
		}
		events = nil
	}

	check()
	expect("no backup yet")
	state(ResultOK, "1")
	check()
	expect("first good backup")
	state(ResultFailed, "2")
	busDown = errors.New("message bus is down")
	check()
	busDown = nil
	check()
	check()
	expect("failure, sent once the bus is back", severityCritical)
	state(ResultFailed, "3")
	check()
	expect("next failure", severityCritical)
	state(ResultOK, "4")
	check()
	check()
	expect("good again", severityResolved)
}

func TestWatchStopsWithItsContext(t *testing.T) {
	m := testManager(t)
	write(t, filepath.Join(m.dir, ".last-backup"), "RESULT=failed\nSTARTED=1\nMESSAGE=x\n")
	ctx, cancel := context.WithCancel(context.Background())
	failures := 0
	m.Watch(ctx, time.Millisecond, func(context.Context, map[string]string) error { return errors.New("down") }, func(error) {
		if failures++; failures == 2 {
			cancel()
		}
	})
	if failures != 2 {
		t.Errorf("%d failures", failures)
	}
}
