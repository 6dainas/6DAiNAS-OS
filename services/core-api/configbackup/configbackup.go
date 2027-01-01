// Package configbackup is the API side of the configuration backups (#199).
//
// scripts/backup.sh does the work, as root and outside this service, because
// a restore stops every 6DAiNAS service, this one included. The script runs
// every night from 6dainas-backup.timer. This package edits its settings,
// starts it on request, reads the state files it leaves, lists the archives,
// and raises the alert when a backup failed.
package configbackup

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"github.com/moby/sys/mountinfo"
)

// Limits and defaults; the script has the same default for Keep.
const (
	DefaultKeep = 7
	MaxKeep     = 365

	diskFolder   = "6dainas-os-backups"
	uploadedName = "6dainas-os-uploaded.tar.gz"
)

// Jobs, as Overview.Running and the state files name them.
const (
	jobBackup  = "backup"
	jobRestore = "restore"
)

// Results of a job.
const (
	ResultRunning = "running"
	ResultOK      = "ok"
	ResultFailed  = "failed"
)

var (
	ErrBusy        = errors.New("a backup or restore is already running")
	ErrNotFound    = errors.New("this backup does not exist")
	ErrDestination = errors.New("the destination is not a connected disk of this NAS")
	ErrKeep        = fmt.Errorf("the number of backups to keep must be between 1 and %d", MaxKeep)
	ErrNotABackup  = errors.New("the file is not a .tar.gz archive")

	archiveName = regexp.MustCompile(`^6dainas-os-(backup-[0-9]{8}_[0-9]{6}|uploaded)\.tar\.gz$`)
)

// Settings of the nightly backup.
type Settings struct {
	Enabled bool `json:"enabled"`
	// Keep is how many backups stay; older ones are deleted.
	Keep int `json:"keep"`
	// Destination is the mount point of another disk, or "" for the system disk.
	Destination string `json:"destination"`
}

// Disk is a place backups can go to, next to the system disk.
type Disk struct {
	Path      string `json:"path"`
	Available uint64 `json:"available"`
}

// Backup is one archive.
type Backup struct {
	// ID is "system/<file>" or "disk/<file>".
	ID        string `json:"id"`
	Name      string `json:"name"`
	CreatedAt int64  `json:"created_at"`
	Size      int64  `json:"size"`
	Uploaded  bool   `json:"uploaded"`
	OnDisk    bool   `json:"on_disk"`
}

// State is how the last backup or restore went. Times are Unix seconds, 0
// when there is none.
type State struct {
	Result      string `json:"result"`
	StartedAt   int64  `json:"started_at"`
	FinishedAt  int64  `json:"finished_at"`
	LastSuccess int64  `json:"last_success"`
	Message     string `json:"message"`
}

// Overview is everything the settings card shows.
type Overview struct {
	Settings    Settings `json:"settings"`
	Disks       []Disk   `json:"disks"`
	Backups     []Backup `json:"backups"`
	Running     string   `json:"running"`
	LastBackup  State    `json:"last_backup"`
	LastRestore State    `json:"last_restore"`
}

// Manager implements the API. Use New; the fields are seams for tests.
type Manager struct {
	dir          string // archives on the system disk, state files, lock
	settingsFile string
	script       string
	mounts       func() ([]*mountinfo.Info, error)
	run          func(name string, args ...string) ([]byte, error)
	startWait    time.Duration

	mu sync.Mutex // settings, uploads and starts
}

// New returns a Manager for this NAS.
func New() *Manager {
	return &Manager{
		dir:          platform.BackupDir(),
		settingsFile: filepath.Join(platform.ConfigDir(), "backup.conf"),
		script:       filepath.Join(platform.ShareDir(), "backup", "backup.sh"),
		mounts:       func() ([]*mountinfo.Info, error) { return mountinfo.GetMounts(nil) },
		run:          func(name string, args ...string) ([]byte, error) { return exec.Command(name, args...).CombinedOutput() },
		startWait:    5 * time.Second,
	}
}

// Overview reads the current state of everything.
func (m *Manager) Overview() (Overview, error) {
	settings := m.settings()
	backups, err := m.list(settings)
	if err != nil {
		return Overview{}, err
	}
	out := Overview{
		Settings:    settings,
		Disks:       m.disks(),
		Backups:     backups,
		LastBackup:  m.state(jobBackup),
		LastRestore: m.state(jobRestore),
	}
	if out.LastRestore.Result == ResultRunning {
		out.Running = jobRestore
	} else if out.LastBackup.Result == ResultRunning {
		out.Running = jobBackup
	}
	return out, nil
}

// ── settings ─────────────────────────────────────────────────────────────────

func (m *Manager) settings() Settings {
	values := readKeyValues(m.settingsFile)
	s := Settings{Enabled: values["ENABLED"] != "false", Keep: DefaultKeep, Destination: values["DESTINATION"]}
	if keep, err := strconv.Atoi(values["KEEP"]); err == nil && keep >= 1 && keep <= MaxKeep {
		s.Keep = keep
	}
	return s
}

// SaveSettings checks and stores the settings.
func (m *Manager) SaveSettings(s Settings) error {
	if s.Keep < 1 || s.Keep > MaxKeep {
		return ErrKeep
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	// A disk that is unplugged now may stay the destination, so that the
	// other settings can still be changed.
	if s.Destination != "" && s.Destination != m.settings().Destination &&
		!slices.ContainsFunc(m.disks(), func(d Disk) bool { return d.Path == s.Destination }) {
		return ErrDestination
	}
	data := fmt.Sprintf("# Configuration backups, set in Settings > System. Read by backup.sh.\nENABLED=%t\nKEEP=%d\nDESTINATION=%s\n",
		s.Enabled, s.Keep, s.Destination)
	return platform.WriteFileAtomic(m.settingsFile, []byte(data), 0o644)
}

// disks lists the mounted data disks other than the system disk. Network
// shares are left out: asking a dead one for its free space blocks.
func (m *Manager) disks() []Disk {
	disks := []Disk{}
	mounts, err := m.mounts()
	if err != nil {
		return disks
	}
	var root *mountinfo.Info
	for _, mount := range mounts {
		if mount.Mountpoint == "/" {
			root = mount
		}
	}
	for _, mount := range mounts {
		p := mount.Mountpoint
		if p != "/DATA" && !strings.HasPrefix(p, "/DATA/") && !strings.HasPrefix(p, "/mnt/") && !strings.HasPrefix(p, "/media/") {
			continue
		}
		if !strings.HasPrefix(mount.Source, "/dev/") && mount.FSType != "fuse.mergerfs" {
			continue
		}
		// The path becomes a line of the settings file.
		if strings.ContainsFunc(p, func(r rune) bool { return r < 0x20 || r == 0x7f }) {
			continue
		}
		if slices.Contains(strings.Split(mount.Options, ","), "ro") ||
			(root != nil && root.Major == mount.Major && root.Minor == mount.Minor) ||
			slices.ContainsFunc(disks, func(d Disk) bool { return d.Path == p }) {
			continue
		}
		disk := Disk{Path: p}
		var fsStat syscall.Statfs_t
		if syscall.Statfs(p, &fsStat) == nil {
			disk.Available = fsStat.Bavail * uint64(fsStat.Bsize) //nolint:unconvert // Bsize differs per platform
		}
		disks = append(disks, disk)
	}
	return disks
}

// ── archives ─────────────────────────────────────────────────────────────────

// diskDir is the folder on the destination disk, or "" when there is none or
// the disk is not connected.
func (m *Manager) diskDir(s Settings) string {
	if s.Destination == "" || !slices.ContainsFunc(m.disks(), func(d Disk) bool { return d.Path == s.Destination }) {
		return ""
	}
	dir := filepath.Join(s.Destination, diskFolder)
	if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
		return ""
	}
	return dir
}

func (m *Manager) list(s Settings) ([]Backup, error) {
	backups := []Backup{}
	for _, place := range []struct{ prefix, dir string }{{"system", m.dir}, {"disk", m.diskDir(s)}} {
		if place.dir == "" {
			continue
		}
		entries, err := os.ReadDir(place.dir)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			info, err := entry.Info()
			if err != nil || !info.Mode().IsRegular() || !archiveName.MatchString(entry.Name()) {
				continue
			}
			backups = append(backups, Backup{
				ID:        place.prefix + "/" + entry.Name(),
				Name:      entry.Name(),
				CreatedAt: info.ModTime().Unix(),
				Size:      info.Size(),
				Uploaded:  entry.Name() == uploadedName,
				OnDisk:    place.prefix == "disk",
			})
		}
	}
	slices.SortStableFunc(backups, func(a, b Backup) int {
		return cmp.Or(cmp.Compare(b.CreatedAt, a.CreatedAt), cmp.Compare(b.Name, a.Name))
	})
	return backups, nil
}

// Archive returns the path of the backup with this id.
func (m *Manager) Archive(id string) (string, error) {
	place, name, ok := strings.Cut(id, "/")
	if !ok || !archiveName.MatchString(name) {
		return "", ErrNotFound
	}
	dir := ""
	switch place {
	case "system":
		dir = m.dir
	case "disk":
		dir = m.diskDir(m.settings())
	}
	if dir == "" {
		return "", ErrNotFound
	}
	path := filepath.Join(dir, name)
	if info, err := os.Lstat(path); err != nil || !info.Mode().IsRegular() {
		return "", ErrNotFound
	}
	return path, nil
}

// Upload stores an archive from another NAS, replacing the last uploaded one.
// What is inside is checked by the restore.
func (m *Manager) Upload(src io.Reader) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := os.MkdirAll(m.dir, 0o700); err != nil {
		return err
	}
	magic := make([]byte, 2)
	if _, err := io.ReadFull(src, magic); err != nil || !bytes.Equal(magic, []byte{0x1f, 0x8b}) {
		return ErrNotABackup
	}
	// A restore may be reading the old file; it keeps its own copy open.
	return platform.WriteFileAtomicFunc(filepath.Join(m.dir, uploadedName), 0o600, func(w io.Writer) error {
		_, err := io.Copy(w, io.MultiReader(bytes.NewReader(magic), src))
		return err
	})
}

// ── jobs ─────────────────────────────────────────────────────────────────────

// StartBackup starts a backup now, also when the nightly ones are off.
func (m *Manager) StartBackup() error {
	return m.start(jobBackup, "6DAiNAS-OS configuration backup", "backup")
}

// StartRestore starts restoring the backup with this id.
func (m *Manager) StartRestore(id string) error {
	path, err := m.Archive(id)
	if err != nil {
		return err
	}
	return m.start(jobRestore, "6DAiNAS-OS configuration restore", "restore", "--yes", path)
}

// start runs the script in a unit of its own, which survives the restart of
// this service, and returns once the script has taken over.
func (m *Manager) start(job, description string, args ...string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.locked() {
		return ErrBusy
	}
	if info, err := os.Stat(m.script); err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("the backup script %s is missing", m.script)
	}
	before := m.state(job).StartedAt
	unit := "6dainas-" + job + "-now"
	output, err := m.run("systemd-run", append([]string{
		"--unit=" + unit, "--description=" + description, "--collect", "--no-block", "--property=Type=exec",
		"/bin/bash", m.script,
	}, args...)...)
	if err != nil {
		if strings.Contains(string(output), "already") {
			return ErrBusy
		}
		return fmt.Errorf("start the %s: %w (%s)", job, err, strings.TrimSpace(string(output)))
	}
	// Until the script has written its state, the UI would see the last run.
	for deadline := time.Now().Add(m.startWait); time.Now().Before(deadline) && m.state(job).StartedAt == before; {
		time.Sleep(100 * time.Millisecond)
	}
	return nil
}

// locked reports whether the script is running: it holds the lock.
func (m *Manager) locked() bool {
	f, err := os.Open(filepath.Join(m.dir, ".lock"))
	if err != nil {
		return false
	}
	defer f.Close()
	// Closing f releases the lock again. The script waits for 10 s, so it
	// never fails because of this check.
	return errors.Is(syscall.Flock(int(f.Fd()), syscall.LOCK_SH|syscall.LOCK_NB), syscall.EWOULDBLOCK)
}

func (m *Manager) state(job string) State {
	s := m.readState(job)
	if s.Result != ResultRunning || m.locked() {
		return s
	}
	// Either it finished between the two checks, or it was cut off.
	if s = m.readState(job); s.Result == ResultRunning {
		s.Result = ResultFailed
		s.FinishedAt = s.StartedAt
		s.Message = "It was interrupted, for example by a power cut."
	}
	return s
}

func (m *Manager) readState(job string) State {
	values := readKeyValues(filepath.Join(m.dir, ".last-"+job))
	number := func(key string) int64 {
		n, _ := strconv.ParseInt(values[key], 10, 64)
		return n
	}
	return State{
		Result:      values["RESULT"],
		StartedAt:   number("STARTED"),
		FinishedAt:  number("FINISHED"),
		LastSuccess: number("LAST_SUCCESS"),
		Message:     values["MESSAGE"],
	}
}

// readKeyValues reads KEY=value lines; a missing file has none.
func readKeyValues(path string) map[string]string {
	values := map[string]string{}
	data, err := os.ReadFile(path)
	if err != nil {
		return values
	}
	for _, line := range strings.Split(string(data), "\n") {
		if key, value, ok := strings.Cut(line, "="); ok && !strings.HasPrefix(line, "#") {
			values[key] = value
		}
	}
	return values
}
