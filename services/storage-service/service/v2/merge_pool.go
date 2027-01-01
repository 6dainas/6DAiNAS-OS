package v2

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"

	file "github.com/IceWhaleTech/CasaOS-Common/utils/commonfile"
	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"github.com/IceWhaleTech/CasaOS-LocalStorage/codegen"
	"github.com/IceWhaleTech/CasaOS-LocalStorage/pkg/mergerfs"
	"github.com/IceWhaleTech/CasaOS-LocalStorage/pkg/mount"
	model2 "github.com/IceWhaleTech/CasaOS-LocalStorage/service/model"
	fs2 "github.com/IceWhaleTech/CasaOS-LocalStorage/service/v2/fs"
	"go.uber.org/zap"
)

// InitPool turns mountPoint (/DATA) into a mergerfs pool (#201). What is in
// it moves to filesDir on the same file system, which becomes the pool's
// first branch, so every file keeps its path under mountPoint. If any step
// fails, the files are moved back and mountPoint is as it was.
func (s *LocalStorageService) InitPool(mountPoint, filesDir string) (err error) {
	if existing, err := s.GetFirstMergeFromDB(mountPoint); err != nil {
		return err
	} else if existing != nil {
		return ErrMergeMountPointAlreadyExists
	}

	// os.Remove takes an empty directory only, so it can never lose files.
	if err := os.Remove(filesDir); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%s must be empty before %s can become a pool: %w", filesDir, mountPoint, err)
	}
	if err := os.MkdirAll(filepath.Dir(filesDir), 0o755); err != nil {
		return err
	}

	moved := false
	if _, statErr := os.Lstat(mountPoint); statErr == nil {
		switch err := os.Rename(mountPoint, filesDir); {
		case errors.Is(err, syscall.EXDEV), errors.Is(err, syscall.EBUSY):
			return fmt.Errorf("%s is on a drive of its own, or in use, so it cannot become a pool: %w", mountPoint, err)
		case err != nil:
			return err
		}
		moved = true
	} else if !errors.Is(statErr, fs.ErrNotExist) {
		return statErr
	}

	defer func() {
		if err == nil {
			return
		}
		if undoErr := undoInitPool(mountPoint, filesDir, moved); undoErr != nil {
			logger.Error("failed to move the files back after the pool could not be created", zap.Error(undoErr), zap.String("files", filesDir))
			err = fmt.Errorf("%w; the files of %s are in %s and could not be moved back: %v", err, mountPoint, filesDir, undoErr)
		}
	}()

	merge := &model2.Merge{FSType: fs2.MergerFSFullName, MountPoint: mountPoint, SourceBasePath: &filesDir}
	if err := s.CreateMerge(merge); err != nil {
		return err
	}
	return s.CreateMergeInDB(merge)
}

func undoInitPool(mountPoint, filesDir string, moved bool) error {
	if mergerfs.IsMounted(mountPoint) {
		if err := mount.UmountByMountPoint(mountPoint); err != nil {
			return err
		}
	}
	if err := os.Remove(mountPoint); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if !moved {
		return nil
	}
	return os.Rename(filesDir, mountPoint)
}

// PoolsMounted reports whether every pool in the database is mounted.
func (s *LocalStorageService) PoolsMounted() bool {
	merges, err := s.GetMergeAllFromDB(nil)
	if err != nil {
		logger.Error("failed to get merge list from database", zap.Error(err))
		return false
	}
	for i := range merges {
		mounts, err := s.GetMounts(codegen.GetMountsParams{MountPoint: &merges[i].MountPoint, Type: &merges[i].FSType})
		if err != nil || len(mounts) == 0 {
			return false
		}
	}
	return true
}

// clearStaleMount detaches a pool whose mergerfs process is gone. Every access
// to it fails with ENOTCONN until it is unmounted and mounted again. It
// reports whether it detached something.
func clearStaleMount(mountPoint string) bool {
	// Not os.Stat: the kernel can answer that from its cache for a while.
	if _, err := mergerfs.GetSource(mountPoint); !errors.Is(err, syscall.ENOTCONN) {
		return false
	}
	logger.Error("the pool's mergerfs process is gone, mounting it again", zap.String("mount point", mountPoint))
	if err := syscall.Unmount(mountPoint, syscall.MNT_DETACH); err != nil {
		logger.Error("failed to detach the stale pool", zap.Error(err), zap.String("mount point", mountPoint))
		return false
	}
	return true
}

// removeEmptyDirs clears directories that hold no files out of an unmounted
// pool's mount point. Docker or this service creates such directories when the
// pool was missing for a while, and they would block mounting it for good.
// Files, and anything on another file system, are never touched.
func removeEmptyDirs(mountPoint string) {
	root, err := os.Lstat(mountPoint)
	if err != nil || !root.IsDir() {
		return
	}
	var dirs []string
	_ = filepath.WalkDir(mountPoint, func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() || path == mountPoint {
			return nil
		}
		info, err := d.Info()
		if err != nil || !sameDevice(root, info) {
			return filepath.SkipDir
		}
		dirs = append(dirs, path)
		return nil
	})
	for i := len(dirs) - 1; i >= 0; i-- { // children before their parents
		_ = os.Remove(dirs[i]) // fails on a directory that is not empty
	}
}

func sameDevice(a, b fs.FileInfo) bool {
	x, okX := a.Sys().(*syscall.Stat_t)
	y, okY := b.Sys().(*syscall.Stat_t)
	return okX && okY && x.Dev == y.Dev
}

// mountExistingPool mounts a pool from the database that is not mounted.
func (s *LocalStorageService) mountExistingPool(merge *model2.Merge) error {
	if empty, err := file.IsDirEmpty(merge.MountPoint); err == nil && !empty {
		removeEmptyDirs(merge.MountPoint)
	}
	return s.CreateMerge(merge)
}
