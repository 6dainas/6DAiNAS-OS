package platform

// Directory modes (#39). Services used to create their state directories and
// then chmod them to 0777, so any local user could replace user.db or an
// app's compose file, or plant a symlink for a service to follow.

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

const (
	// StateDirMode is for directories only the services use: databases,
	// per-user files, compose projects.
	StateDirMode fs.FileMode = 0o750
	// SharedDirMode is for directories other accounts may look into, such
	// as mount points and folders holding the user's files.
	SharedDirMode fs.FileMode = 0o755
)

// EnsureDir creates dir with mode perm (less the umask) if it is missing.
// Missing parents are created with SharedDirMode. A directory that exists
// already keeps its mode.
func EnsureDir(dir string, perm fs.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(dir), SharedDirMode); err != nil {
		return err
	}
	return os.MkdirAll(dir, perm)
}

// EnsureStateDir creates dir with StateDirMode. If an older release left it
// writable by group or others, that is taken away.
func EnsureStateDir(dir string) error {
	if err := EnsureDir(dir, StateDirMode); err != nil {
		return err
	}
	return TightenDir(dir)
}

// TightenDir removes group and other write permission from dir. Sticky
// directories, which are shared on purpose, are left alone, and so is
// anything that is not a directory: a symlink is never followed.
func TightenDir(dir string) error {
	before, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !before.IsDir() || before.Mode()&fs.ModeSticky != 0 || before.Mode().Perm()&0o022 == 0 {
		return nil
	}
	// Changed through an open handle that is checked to be the same
	// directory, so it can't be swapped for a link in between.
	f, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if !os.SameFile(before, info) {
		return errors.New("directory changed while its permissions were being fixed: " + dir)
	}
	return f.Chmod(info.Mode() &^ 0o022)
}

// TightenStateSubdirs runs TightenDir on parent's direct subdirectories that
// match accepts (nil: all of them). Services call it at start for state
// directories created by older releases. It carries on after a failure and
// returns every error.
func TightenStateSubdirs(parent string, match func(name string) bool) error {
	entries, err := os.ReadDir(parent)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var errs []error
	for _, entry := range entries {
		if entry.IsDir() && (match == nil || match(entry.Name())) {
			errs = append(errs, TightenDir(filepath.Join(parent, entry.Name())))
		}
	}
	return errors.Join(errs...)
}

// EnsureUserDir creates a folder for the user's own content if it is missing:
// the shared folders under /DATA and the folders apps mount. These stay
// world-writable on purpose. Apps run under many different user ids, often not
// root, and could not write their data or downloads otherwise. Never use it
// for a service's own state.
func EnsureUserDir(dir string) error {
	if _, err := os.Stat(dir); !errors.Is(err, fs.ErrNotExist) {
		return nil // it exists, or whatever uses it next reports the error
	}
	if err := EnsureDir(dir, SharedDirMode); err != nil {
		return err
	}
	return os.Chmod(dir, 0o777)
}
