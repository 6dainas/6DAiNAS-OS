package platform

// Atomic file replacement (#32).
//
// Config files and /etc/fstab used to be rewritten in place (os.Create,
// ini's SaveTo, viper's WriteConfig), so a power cut, a full disk or a
// concurrent reader could see an empty or half-written file. An empty
// service config makes the service panic in a restart loop at boot; a
// damaged /etc/fstab drops the host into emergency mode.

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
)

// WriteFileAtomic replaces the file at path with data. Readers, and the file
// left behind after a crash, see either the complete old contents or the
// complete new contents, never an empty or partial file.
//
// When path already exists its permission bits and owner are kept and perm
// is ignored; otherwise the file is created with perm (not reduced by the
// umask). If path is a symlink, its target is replaced and the link is kept.
func WriteFileAtomic(path string, data []byte, perm os.FileMode) error {
	return WriteFileAtomicFunc(path, perm, func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	})
}

// WriteToFileAtomic atomically replaces path with the output of src, for
// example an *ini.File. It is the drop-in replacement for ini's SaveTo,
// which truncates the file in place.
func WriteToFileAtomic(path string, perm os.FileMode, src io.WriterTo) error {
	return WriteFileAtomicFunc(path, perm, func(w io.Writer) error {
		_, err := src.WriteTo(w)
		return err
	})
}

// WriteFileAtomicFunc is WriteFileAtomic for content produced by write, for
// example an ini.File's WriteTo. If write returns an error the original file
// is left untouched.
//
// The steps are: write a temporary file in the same directory, fsync it,
// rename it over path, then fsync the directory so the rename itself
// survives a power cut.
func WriteFileAtomicFunc(path string, perm os.FileMode, write func(w io.Writer) error) (err error) {
	target, err := resolveTarget(path)
	if err != nil {
		return err
	}
	dir, base := filepath.Split(target)
	if dir == "" {
		dir = "."
	}

	mode := perm.Perm()
	owner := fileOwner{}
	if fi, statErr := os.Stat(target); statErr == nil {
		if !fi.Mode().IsRegular() {
			return fmt.Errorf("atomic write %s: not a regular file", target)
		}
		mode = fi.Mode().Perm()
		owner = ownerOf(fi)
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return statErr
	}

	tmp, err := os.CreateTemp(dir, "."+base+".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() {
		if err != nil {
			tmp.Close()
			os.Remove(tmpName)
		}
	}()

	if err = tmp.Chmod(mode); err != nil {
		return err
	}
	if err = owner.applyTo(tmp); err != nil {
		return fmt.Errorf("atomic write %s: keep owner: %w", target, err)
	}
	if err = write(tmp); err != nil {
		return err
	}
	if err = tmp.Sync(); err != nil {
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	if err = os.Rename(tmpName, target); err != nil {
		return err
	}
	return syncDir(dir)
}

// resolveTarget follows a symlink at path so the link itself is preserved.
// A dangling or missing path is returned unchanged.
func resolveTarget(path string) (string, error) {
	fi, err := os.Lstat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return path, nil
		}
		return "", err
	}
	if fi.Mode()&os.ModeSymlink == 0 {
		return path, nil
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return path, nil
		}
		return "", err
	}
	return resolved, nil
}

// syncDir fsyncs a directory so a rename in it is durable. Filesystems that
// can't sync directories report EINVAL; that is not an error here.
func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	if err := d.Sync(); err != nil && !errors.Is(err, syscall.EINVAL) && !errors.Is(err, syscall.ENOTSUP) {
		return fmt.Errorf("sync directory %s: %w", dir, err)
	}
	return nil
}
