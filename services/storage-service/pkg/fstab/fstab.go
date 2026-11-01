package fstab

import (
	"bufio"
	"errors"
	"os"
	"strconv"
	"strings"
	"sync"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
)

const (
	PassDoNotCheck      = 0
	PassCheckDuringBoot = 1
	PassCheckAfterBoot  = 2

	DefaultPath = "/etc/fstab"
)

var (
	_fstab     *FStab
	_fstabOnce sync.Once

	ErrInvalidFSTabEntry                     = errors.New("invalid fstab entry")
	ErrDifferentFSTabEntryWithSameMountPoint = errors.New("a different fstab entry with the same mount point already exists")
)

type (
	Entry struct {
		// The device name, label, UUID, or other means of specifying the partition or data source this entry refers to.
		Source string

		// Where the contents of the device may be accessed after mounting
		MountPoint string

		// The type of file system to be mounted.
		FSType string

		// Options describing various other aspects of the file system, such as whether it is automatically mounted at boot, which users may mount or access it, whether it may be written to or only read from, its size, and so forth; the special option defaults refers to a pre-determined set of options depending on the file system type.
		Options string

		// A number indicating whether and how often the file system should be backed up by the dump program; a zero indicates the file system will never be automatically backed up.
		Dump int

		// A number indicating the order in which the fsck program will check the devices for errors at boot time
		Pass int
	}

	// FStab edits an fstab file. Changes are serialized and written
	// atomically (#32): a crash or a full disk leaves either the old or the
	// new file, never an empty or half-written /etc/fstab.
	FStab struct {
		mu   sync.Mutex
		path string
	}
)

func (e *Entry) String() string {
	return e.Source + "\t" + e.MountPoint + "\t" + e.FSType + "\t" + e.Options + "\t" + strconv.Itoa(e.Dump) + "\t" + strconv.Itoa(e.Pass)
}

func (f *FStab) Add(e Entry, replace bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	lines, err := readLines(f.path)
	if err != nil {
		return err
	}

	entry, err := entryByMountPoint(lines, e.MountPoint)
	if err != nil {
		return err
	}

	if entry != nil {
		if !replace &&
			(entry.Source != e.Source ||
				entry.FSType != e.FSType ||
				entry.Options != e.Options ||
				entry.Dump != e.Dump ||
				entry.Pass != e.Pass) {
			return ErrDifferentFSTabEntryWithSameMountPoint
		}

		lines = withoutMountPoint(lines, e.MountPoint, false)
	}

	lines = append(lines, e.String()+"\t# Added by the CasaOS")
	return f.replace(lines)
}

func (f *FStab) RemoveByMountPoint(mountpoint string, comment bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	lines, err := readLines(f.path)
	if err != nil {
		return err
	}

	return f.replace(withoutMountPoint(lines, mountpoint, comment))
}

// replace backs up the current file to <path>.casaos.bak and then
// atomically replaces it with lines. Must be called with f.mu held.
func (f *FStab) replace(lines []string) error {
	current, err := os.ReadFile(f.path)
	if err != nil {
		return err
	}
	if err := platform.WriteFileAtomic(f.path+".casaos.bak", current, 0o644); err != nil {
		return err
	}

	var b strings.Builder
	for _, line := range lines {
		b.WriteString(line)
		b.WriteByte('\n')
	}
	return platform.WriteFileAtomic(f.path, []byte(b.String()), 0o644)
}

// withoutMountPoint drops (or comments out) the entries for mountpoint.
func withoutMountPoint(lines []string, mountpoint string, comment bool) []string {
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		entry, _ := parseEntry(line)
		if entry != nil && entry.MountPoint == mountpoint {
			if comment {
				out = append(out, "#"+line)
			}
			continue
		}
		out = append(out, line)
	}
	return out
}

func entryByMountPoint(lines []string, mountpoint string) (*Entry, error) {
	for _, line := range lines {
		entry, err := parseEntry(line)
		if err != nil {
			return nil, err
		}
		if entry != nil && entry.MountPoint == mountpoint {
			return entry, nil
		}
	}
	return nil, nil
}

func readLines(path string) ([]string, error) {
	var lines []string
	err := foreachLine(path, func(line string) error {
		lines = append(lines, line)
		return nil
	})
	return lines, err
}

func (f *FStab) GetEntries() ([]*Entry, error) {
	entries := []*Entry{}

	if err := foreachLine(f.path, func(line string) error {
		entry, err := parseEntry(line)
		if err != nil {
			return err
		}
		if entry != nil {
			entries = append(entries, entry)
		}
		return nil
	}); err != nil {
		return nil, err
	}

	return entries, nil
}

func (f *FStab) GetEntryByMountPoint(mountpoint string) (*Entry, error) {
	entries, err := f.GetEntries()
	if err != nil {
		return nil, err
	}

	for _, entry := range entries {
		if entry.MountPoint == mountpoint {
			return entry, nil
		}
	}

	return nil, nil
}

func (f *FStab) GetEntryBySource(source string) (*Entry, error) {
	entries, err := f.GetEntries()
	if err != nil {
		return nil, err
	}

	for _, entry := range entries {
		if entry.Source == source {
			return entry, nil
		}
	}

	return nil, nil
}

func Get() *FStab {
	_fstabOnce.Do(func() {
		_fstab = &FStab{
			path: DefaultPath,
		}
	})

	return _fstab
}

func parseEntry(line string) (*Entry, error) {
	line = strings.TrimSpace(line)
	if line == "" || strings.HasPrefix(line, "#") {
		return nil, nil
	}

	fields := strings.Fields(line)
	if len(fields) < 4 {
		return nil, nil
	}

	entry := Entry{
		Dump: 0,
		Pass: PassDoNotCheck,
	}

	entry.Source = fields[0]
	entry.MountPoint = fields[1]
	entry.FSType = fields[2]
	entry.Options = fields[3]

	if len(fields) > 4 {
		dump, err := strconv.Atoi(fields[4])
		if err != nil {
			return nil, ErrInvalidFSTabEntry
		}
		entry.Dump = dump
	}

	if len(fields) > 5 {
		pass, err := strconv.Atoi(fields[5])
		if err != nil {
			return nil, ErrInvalidFSTabEntry
		}
		entry.Pass = pass
	}

	return &entry, nil
}

func foreachLine(path string, handle func(line string) error) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	scanner.Split(bufio.ScanLines)

	for scanner.Scan() {
		line := scanner.Text()
		if err := handle(line); err != nil {
			return err
		}
	}

	return scanner.Err()
}
