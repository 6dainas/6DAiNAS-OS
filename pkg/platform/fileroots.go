package platform

// Confining file access to data folders (#16).
//
// The file manager APIs run as root. They used to read, write, serve and
// delete any absolute path a caller named, so one leaked token meant
// reading /etc/shadow or writing /etc/cron.d. Every path from a request is
// now resolved, symlinks included, and must lie inside one of FileRoots().

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// EnvFileRoots adds folders to FileRoots: a colon-separated list of
// absolute paths, e.g. "/srv/data:/home/media". System folders are ignored.
const EnvFileRoots = "SIXDAINAS_FILE_ROOTS"

// defaultFileRoots hold user data: the data folder, and where disks,
// network shares and cloud drives are mounted.
var defaultFileRoots = []string{"/DATA", "/mnt", "/media"}

// systemDirs may never be added as file roots, nor contain one.
var systemDirs = []string{
	"/bin", "/boot", "/dev", "/etc", "/lib", "/lib32", "/lib64", "/libx32",
	"/proc", "/root", "/run", "/sbin", "/snap", "/sys", "/tmp", "/usr", "/var",
}

var (
	// ErrOutsideFileRoots is returned for paths outside every file root.
	ErrOutsideFileRoots = errors.New("path is outside the data folders")
	// ErrInvalidPath is returned for empty, relative or malformed paths.
	ErrInvalidPath = errors.New("invalid path")
)

// FileRoots returns the folders the file APIs may use.
func FileRoots() []string {
	roots := append([]string{}, defaultFileRoots...)
	for _, extra := range strings.Split(os.Getenv(EnvFileRoots), ":") {
		extra = strings.TrimSpace(extra)
		if extra == "" || !filepath.IsAbs(extra) {
			continue
		}
		extra = filepath.Clean(extra)
		if extra == "/" || IsSystemPath(extra) {
			continue
		}
		roots = append(roots, extra)
	}
	return roots
}

// IsSystemPath reports whether p is, or is inside, a system folder.
func IsSystemPath(p string) bool {
	for _, dir := range systemDirs {
		if within(p, dir) {
			return true
		}
	}
	return false
}

// ResolveWithin returns p with every symlink resolved, if the result lies
// inside one of roots (a root itself counts). Use it for operations on a
// file's content or a folder's listing. A path that doesn't exist yet is
// resolved through its closest existing parent, so it can be created.
func ResolveWithin(p string, roots []string) (string, error) {
	cleaned, err := cleanAbs(p)
	if err != nil {
		return "", err
	}
	resolved, err := resolveExisting(cleaned)
	if err != nil {
		return "", outsideOr(err, cleaned, roots)
	}
	if !insideAny(resolved, roots, true) {
		return "", ErrOutsideFileRoots
	}
	return resolved, nil
}

// ResolveEntryWithin is ResolveWithin for operations on the directory
// entry itself (delete, rename, move): the parent is resolved, the last
// element is kept, so a symlink is acted on rather than its target. The
// entry may not be a root, nor a parent of one.
func ResolveEntryWithin(p string, roots []string) (string, error) {
	cleaned, err := cleanAbs(p)
	if err != nil {
		return "", err
	}
	if cleaned == "/" {
		return "", ErrOutsideFileRoots
	}
	parent, err := resolveExisting(filepath.Dir(cleaned))
	if err != nil {
		return "", outsideOr(err, cleaned, roots)
	}
	entry := filepath.Join(parent, filepath.Base(cleaned))
	if !insideAny(entry, roots, false) {
		return "", ErrOutsideFileRoots
	}
	return entry, nil
}

// IsAncestorOfRoot reports whether dir is a parent of one of roots, such as
// "/" for "/DATA". Listing such a folder is limited to the way to the
// roots.
func IsAncestorOfRoot(dir string, roots []string) bool {
	cleaned, err := cleanAbs(dir)
	if err != nil {
		return false
	}
	for _, root := range roots {
		root = filepath.Clean(root)
		if root != cleaned && within(root, cleaned) {
			return true
		}
	}
	return false
}

func cleanAbs(p string) (string, error) {
	if p == "" || !filepath.IsAbs(p) || strings.ContainsRune(p, 0) {
		return "", ErrInvalidPath
	}
	return filepath.Clean(p), nil
}

// outsideOr reports err, from resolving cleaned, as ErrOutsideFileRoots
// when the path couldn't be read and lies outside every root anyway, such
// as /root/.ssh/... when the service doesn't run as root. Callers then
// answer "outside the data folders" instead of an I/O error.
func outsideOr(err error, cleaned string, roots []string) error {
	if errors.Is(err, fs.ErrPermission) && !insideAny(cleaned, roots, true) {
		return ErrOutsideFileRoots
	}
	return err
}

// resolveExisting resolves symlinks in the longest existing prefix of the
// clean absolute path p and appends the rest, which doesn't exist and so
// contains no symlinks.
func resolveExisting(p string) (string, error) {
	rest := []string{}
	current := p
	for {
		resolved, err := filepath.EvalSymlinks(current)
		if err == nil {
			for i := len(rest) - 1; i >= 0; i-- {
				resolved = filepath.Join(resolved, rest[i])
			}
			return resolved, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
		parent := filepath.Dir(current)
		if parent == current {
			return "", err
		}
		rest = append(rest, filepath.Base(current))
		current = parent
	}
}

// insideAny reports whether p (already resolved) is inside one of roots.
// Roots are compared both as configured and with their own symlinks
// resolved, so /DATA may itself be a link to a disk, but not to a system
// folder.
func insideAny(p string, roots []string, allowRoot bool) bool {
	for _, root := range roots {
		root = filepath.Clean(root)
		if root == "/" {
			continue
		}
		candidates := []string{root}
		if resolved, err := filepath.EvalSymlinks(root); err == nil && resolved != root && resolved != "/" && !IsSystemPath(resolved) {
			candidates = append(candidates, resolved)
		}
		for _, r := range candidates {
			if within(p, r) && (allowRoot || p != r) {
				return true
			}
		}
	}
	return false
}

// within reports whether p is base or inside it. Both must be clean.
func within(p, base string) bool {
	rel, err := filepath.Rel(base, p)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}
