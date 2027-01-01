// Package recyclebin lists, restores and clears files that were deleted over
// the network from a shared folder (#203).
//
// Samba's recycle module fills the bin: instead of removing a file it moves it
// to DirName inside the share, keeping its folder structure (see
// pkg/sambashare). This package is the other half. It runs as root on folders
// that apps can write to, so everything goes through os.Root, which never
// leaves the shared folder, whatever symlinks are in it.
package recyclebin

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"github.com/IceWhaleTech/CasaOS/pkg/sambashare"
)

// DirName is the bin's folder at the top of each shared folder. The name is
// our own so that clearing old files never touches a ".recycle" folder that
// another system left on the disk.
const DirName = sambashare.RecycleDir

const (
	// DefaultRetentionDays is how long deleted files are kept.
	DefaultRetentionDays = 30
	// MaxRetentionDays is the longest time that can be set; 0 keeps files
	// until the bin is emptied.
	MaxRetentionDays = 365

	// Samba creates the folders just before it moves a file into them, and
	// deletes the file for good if they are gone again by then. Empty folders
	// are therefore left alone until they are this old.
	emptyFolderAge = time.Hour
)

var (
	ErrUnknownFolder = errors.New("this folder has no recycle bin")
	ErrInvalidPath   = errors.New("invalid recycle bin path")
	ErrNotFound      = errors.New("the file is no longer in the recycle bin")
	ErrBlocked       = errors.New("a file now has the name of the folder it was in")
	ErrBadRetention  = fmt.Errorf("retention must be between 0 and %d days", MaxRetentionDays)
)

// Ref names one file in a bin.
type Ref struct {
	// Folder is the shared folder the file was deleted from.
	Folder string `json:"folder"`
	// Path is the file's path inside the bin, relative to it.
	Path string `json:"path"`
}

// Item is one deleted file.
type Item struct {
	Ref
	// Name is the file's original name.
	Name string `json:"name"`
	// Original is where the file was, and where a restore puts it.
	Original string    `json:"original"`
	Size     int64     `json:"size"`
	Modified time.Time `json:"modified"`
	Deleted  time.Time `json:"deleted"`
}

// Listing is the content of every bin, last deleted first.
type Listing struct {
	RetentionDays int    `json:"retention_days"`
	Total         int    `json:"total"`
	TotalSize     int64  `json:"total_size"`
	Items         []Item `json:"items"`
}

// Result says what happened to one file.
type Result struct {
	Ref
	// Restored is the file's new path; it differs from the original one when
	// that name was taken.
	Restored string `json:"restored,omitempty"`
	Error    string `json:"error,omitempty"`
}

type state struct {
	RetentionDays int `json:"retention_days"`
	// Folders that were shared at some point. Their bin stays visible, and is
	// still cleared, after sharing stops.
	Folders []string `json:"folders"`
}

// Bin works on the bins of all shared folders.
type Bin struct {
	// StateFile keeps the settings.
	StateFile string
	// Shares returns the folders that are shared now.
	Shares func() []string

	mu  sync.Mutex
	now func() time.Time
}

// New returns a Bin that keeps its settings in stateFile.
func New(stateFile string, shares func() []string) *Bin {
	return &Bin{StateFile: stateFile, Shares: shares, now: time.Now}
}

func (b *Bin) load() (state, error) {
	s := state{RetentionDays: DefaultRetentionDays}
	data, err := os.ReadFile(b.StateFile)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	// No falling back to the default: that could delete files the owner
	// asked to keep longer.
	if err := json.Unmarshal(data, &s); err != nil {
		return s, fmt.Errorf("recycle bin settings can't be read: %w", err)
	}
	if s.RetentionDays < 0 || s.RetentionDays > MaxRetentionDays {
		return s, fmt.Errorf("recycle bin settings can't be used: %w", ErrBadRetention)
	}
	return s, nil
}

func (b *Bin) save(s state) error {
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(b.StateFile), 0o700); err != nil {
		return err
	}
	return platform.WriteFileAtomic(b.StateFile, data, 0o600)
}

// SetRetention sets after how many days deleted files are removed; 0 keeps
// them until the bin is emptied.
func (b *Bin) SetRetention(days int) error {
	if days < 0 || days > MaxRetentionDays {
		return ErrBadRetention
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	s, err := b.load()
	if err != nil {
		return err
	}
	s.RetentionDays = days
	return b.save(s)
}

// Remember records folders that are being shared, so that their bin is not
// forgotten when sharing stops.
func (b *Bin) Remember(folders []string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	s, err := b.load()
	if err != nil {
		return err
	}
	before := len(s.Folders)
	for _, folder := range folders {
		if !slices.Contains(s.Folders, folder) {
			s.Folders = append(s.Folders, folder)
		}
	}
	if len(s.Folders) == before {
		return nil
	}
	return b.save(s)
}

// folders returns every folder that may have a bin.
func (b *Bin) folders(s state) []string {
	all := append(b.Shares(), s.Folders...)
	slices.Sort(all)
	return slices.Compact(all)
}

// open returns the shared folder and its bin. Both are nil without an error if
// there is no bin.
func open(folder string) (root, bin *os.Root, err error) {
	// The same check as for sharing: never a system folder.
	cleaned, err := sambashare.ValidatePath(folder)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	root, err = os.OpenRoot(cleaned)
	if err != nil {
		return nil, nil, err
	}
	info, err := root.Lstat(DirName)
	if err != nil || !info.IsDir() {
		root.Close()
		if err == nil || errors.Is(err, fs.ErrNotExist) {
			return nil, nil, nil
		}
		return nil, nil, err
	}
	bin, err = root.OpenRoot(DirName)
	if err != nil {
		root.Close()
		return nil, nil, err
	}
	return root, bin, nil
}

// deletedAt is when the file was put in the bin. Samba sets the access time
// then, and moving a file sets its change time on Linux file systems. Some
// file systems store only one of them properly, so the later one counts: at
// worst a file is kept longer.
func deletedAt(info fs.FileInfo) time.Time {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return info.ModTime()
	}
	accessed, changed := time.Unix(st.Atim.Unix()), time.Unix(st.Ctim.Unix())
	if accessed.After(changed) {
		return accessed
	}
	return changed
}

// Samba names a second deleted file with the same path "Copy #1 of name".
var versionPrefix = regexp.MustCompile(`^Copy #\d+ of (.+)$`)

func originalPath(p string) string {
	dir, name := path.Split(p)
	if m := versionPrefix.FindStringSubmatch(name); m != nil {
		name = m[1]
	}
	return dir + name
}

// walk calls fn for every file in the bin. Files that disappear meanwhile are
// skipped; symlinks are not followed.
func walk(bin *os.Root, fn func(p string, info fs.FileInfo)) error {
	return fs.WalkDir(bin.FS(), ".", func(p string, entry fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		if entry.IsDir() {
			return nil
		}
		if info, err := entry.Info(); err == nil {
			fn(p, info)
		}
		return nil
	})
}

// List returns the deleted files, last deleted first, at most limit of them.
// A bin that can't be read is left out and reported in the error, next to the
// listing of the others.
func (b *Bin) List(limit int) (Listing, error) {
	b.mu.Lock()
	s, err := b.load()
	b.mu.Unlock()
	listing := Listing{RetentionDays: s.RetentionDays, Items: []Item{}}
	if err != nil {
		return listing, err
	}
	var errs []error
	for _, folder := range b.folders(s) {
		root, bin, err := open(folder)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", folder, err))
			continue
		}
		if bin == nil {
			continue
		}
		err = walk(bin, func(p string, info fs.FileInfo) {
			original := originalPath(p)
			listing.Total++
			listing.TotalSize += info.Size()
			listing.Items = append(listing.Items, Item{
				Ref: Ref{Folder: folder, Path: p}, Name: path.Base(original), Original: filepath.Join(folder, original),
				Size: info.Size(), Modified: info.ModTime(), Deleted: deletedAt(info),
			})
		})
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", folder, err))
		}
		bin.Close()
		root.Close()
	}
	sort.SliceStable(listing.Items, func(i, j int) bool { return listing.Items[i].Deleted.After(listing.Items[j].Deleted) })
	if len(listing.Items) > limit {
		listing.Items = listing.Items[:limit]
	}
	return listing, errors.Join(errs...)
}

// each runs fn on every named file and collects the results.
func (b *Bin) each(refs []Ref, fn func(root, bin *os.Root, ref Ref) (string, error)) ([]Result, error) {
	b.mu.Lock()
	s, err := b.load()
	b.mu.Unlock()
	if err != nil {
		return nil, err
	}
	known := b.folders(s)
	results := make([]Result, 0, len(refs))
	for _, ref := range refs {
		restored, err := func() (string, error) {
			if !slices.Contains(known, ref.Folder) {
				return "", ErrUnknownFolder
			}
			if ref.Path == "." || !fs.ValidPath(ref.Path) {
				return "", ErrInvalidPath
			}
			root, bin, err := open(ref.Folder)
			if err != nil {
				return "", err
			}
			if bin == nil {
				return "", ErrNotFound
			}
			defer root.Close()
			defer bin.Close()
			info, err := bin.Lstat(ref.Path)
			if errors.Is(err, fs.ErrNotExist) {
				return "", ErrNotFound
			}
			if err != nil {
				return "", err
			}
			if info.IsDir() {
				return "", ErrInvalidPath
			}
			return fn(root, bin, ref)
		}()
		result := Result{Ref: ref, Restored: restored}
		if err != nil {
			result.Error = err.Error()
		}
		results = append(results, result)
	}
	return results, nil
}

// Restore moves files back to where they were. Nothing is overwritten: if the
// name is taken the file comes back as "name (2).ext".
func (b *Bin) Restore(refs []Ref) ([]Result, error) {
	return b.each(refs, func(root, _ *os.Root, ref Ref) (string, error) {
		original := originalPath(ref.Path)
		if err := makeFolders(root, path.Dir(original)); err != nil {
			return "", err
		}
		target, err := reserve(root, original)
		if err != nil {
			return "", err
		}
		if err := root.Rename(path.Join(DirName, ref.Path), target); err != nil {
			_ = root.Remove(target)
			return "", err
		}
		return filepath.Join(ref.Folder, target), nil
	})
}

// makeFolders creates dir and its parents where missing, with the mode Samba
// gives new folders in a share.
func makeFolders(root *os.Root, dir string) error {
	if dir == "." {
		return nil
	}
	if err := makeFolders(root, path.Dir(dir)); err != nil {
		return err
	}
	err := root.Mkdir(dir, 0o775)
	if errors.Is(err, fs.ErrExist) {
		if info, statErr := root.Stat(dir); statErr != nil || !info.IsDir() {
			return ErrBlocked
		}
		return nil
	}
	if err != nil {
		return err
	}
	return root.Chmod(dir, 0o775) // whatever the umask is
}

// reserve creates an empty file under a free name, so that nothing else can
// take the name before the restored file replaces it.
func reserve(root *os.Root, wanted string) (string, error) {
	ext := path.Ext(wanted)
	base := strings.TrimSuffix(wanted, ext)
	if path.Base(wanted) == ext { // ".bashrc" has no extension
		base, ext = wanted, ""
	}
	for i := 1; i <= 10000; i++ {
		name := wanted
		if i > 1 {
			name = fmt.Sprintf("%s (%d)%s", base, i, ext)
		}
		f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		return name, f.Close()
	}
	return "", fs.ErrExist
}

// Delete removes files from the bin for good.
func (b *Bin) Delete(refs []Ref) ([]Result, error) {
	return b.each(refs, func(_, bin *os.Root, ref Ref) (string, error) {
		return "", bin.Remove(ref.Path)
	})
}

// Empty removes everything from every bin for good and returns the number of
// files removed.
func (b *Bin) Empty() (int, error) {
	return b.clear(func(time.Time) bool { return true })
}

// Purge removes the files that were deleted longer ago than the retention
// time and returns their number.
func (b *Bin) Purge() (int, error) {
	b.mu.Lock()
	s, err := b.load()
	b.mu.Unlock()
	if err != nil {
		return 0, err
	}
	cutoff := b.now().AddDate(0, 0, -s.RetentionDays)
	return b.clear(func(deleted time.Time) bool { return s.RetentionDays > 0 && deleted.Before(cutoff) })
}

func (b *Bin) clear(expired func(deleted time.Time) bool) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	s, err := b.load()
	if err != nil {
		return 0, err
	}
	removed := 0
	var errs []error
	for _, folder := range b.folders(s) {
		root, bin, err := open(folder)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", folder, err))
			continue
		}
		if bin == nil {
			continue
		}
		var doomed []string
		if err := walk(bin, func(p string, info fs.FileInfo) {
			if expired(deletedAt(info)) {
				doomed = append(doomed, p)
			}
		}); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", folder, err))
		}
		for _, p := range doomed {
			if err := bin.Remove(p); err == nil {
				removed++
			} else if !errors.Is(err, fs.ErrNotExist) {
				errs = append(errs, fmt.Errorf("%s: %w", folder, err))
			}
		}
		b.removeEmptyFolders(bin)
		bin.Close()
		// Only succeeds when nothing is left in it; Samba makes it again.
		if info, err := root.Lstat(DirName); err == nil && b.stale(info) {
			_ = root.Remove(DirName)
		}
		root.Close()
	}
	return removed, errors.Join(errs...)
}

func (b *Bin) stale(info fs.FileInfo) bool {
	return b.now().Sub(info.ModTime()) > emptyFolderAge
}

func (b *Bin) removeEmptyFolders(bin *os.Root) {
	var dirs []string
	_ = fs.WalkDir(bin.FS(), ".", func(p string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.IsDir() || p == "." {
			return nil
		}
		if info, err := entry.Info(); err == nil && b.stale(info) {
			dirs = append(dirs, p)
		}
		return nil
	})
	// Deepest first. Remove refuses a folder that still has something in it.
	for _, dir := range slices.Backward(dirs) {
		_ = bin.Remove(dir)
	}
}
