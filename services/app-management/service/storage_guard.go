package service

import (
	"fmt"
	"os"
	"syscall"

	"github.com/iampmpksamy/6dainas-os/services/app-management/pkg/config"
	"github.com/iampmpksamy/6dainas-os/common/utils/logger"
	"go.uber.org/zap"
)

const (
	// Minimum free bytes required before a Docker image pull is allowed.
	// Docker base images typically range from 50 MB (alpine) to 1.5 GB (ubuntu with deps).
	// 2 GB provides a conservative floor that prevents mid-pull ENOSPC failures.
	minInstallFreeBytes = 2 * 1024 * 1024 * 1024 // 2 GiB

	// Minimum free inodes required. A typical Docker image creates thousands of
	// layer files; running out of inodes mid-install leaves orphaned layer directories.
	minInstallFreeInodes = 10_000

	// Reject new installs once overall disk utilisation reaches this percentage.
	// 95 % leaves 5 % headroom for journald, SQLite WAL files, and Docker layer cache.
	criticalDiskUsedPct = 95

	// Reject new installs once inode utilisation reaches this percentage.
	criticalInodeUsedPct = 90
)

// StorageQuotaError is returned by CheckPreInstallQuota when the system does not
// have enough disk space or inodes to safely proceed with an app installation.
type StorageQuotaError struct {
	Reason     string
	FreeMiB    uint64
	InodeFree  uint64
	DiskUsedPct int
	InodeUsedPct int
}

func (e *StorageQuotaError) Error() string { return e.Reason }

// CheckPreInstallQuota validates that the filesystem hosting the apps directory
// has sufficient free space and inode capacity before beginning a Docker image pull.
//
// It fails-open on stat errors (returns nil) so a missing /proc/statvfs on
// unusual environments never blocks legitimate installs.
func CheckPreInstallQuota() error {
	appsPath := config.AppInfo.AppsPath
	if appsPath == "" {
		appsPath = "/var/lib/6dainas/apps"
	}

	// Guarantee the target directory exists so Statfs has a real path to probe.
	if err := os.MkdirAll(appsPath, 0o750); err != nil {
		logger.Warn("[STORAGE_GUARD] cannot create apps path for quota check — skipping",
			zap.String("path", appsPath), zap.Error(err))
		return nil
	}

	var st syscall.Statfs_t
	if err := syscall.Statfs(appsPath, &st); err != nil {
		logger.Warn("[STORAGE_GUARD] statfs failed — allowing install to proceed",
			zap.String("path", appsPath), zap.Error(err))
		return nil // fail-open
	}

	blockSize   := uint64(st.Bsize)
	totalBytes  := st.Blocks * blockSize
	freeBytes   := st.Bavail * blockSize // available to non-root processes
	totalInodes := st.Files
	freeInodes  := st.Ffree

	diskUsedPct  := 0
	inodeUsedPct := 0
	if totalBytes > 0 {
		diskUsedPct = int(100 * (totalBytes - freeBytes) / totalBytes)
	}
	if totalInodes > 0 {
		inodeUsedPct = int(100 * (totalInodes - freeInodes) / totalInodes)
	}

	logger.Info("[STORAGE_GUARD] pre-install quota check",
		zap.String("path", appsPath),
		zap.Uint64("free_mib", freeBytes/1024/1024),
		zap.Int("disk_used_pct", diskUsedPct),
		zap.Uint64("free_inodes", freeInodes),
		zap.Int("inode_used_pct", inodeUsedPct),
	)

	if diskUsedPct >= criticalDiskUsedPct {
		return &StorageQuotaError{
			Reason: fmt.Sprintf(
				"disk space critical: %d%% used, only %d MiB free — install rejected to protect system stability",
				diskUsedPct, freeBytes/1024/1024,
			),
			FreeMiB: freeBytes / 1024 / 1024, DiskUsedPct: diskUsedPct,
			InodeFree: freeInodes, InodeUsedPct: inodeUsedPct,
		}
	}

	if freeBytes < minInstallFreeBytes {
		return &StorageQuotaError{
			Reason: fmt.Sprintf(
				"insufficient disk space: %d MiB available, minimum %d MiB required for Docker image pull",
				freeBytes/1024/1024, minInstallFreeBytes/1024/1024,
			),
			FreeMiB: freeBytes / 1024 / 1024, DiskUsedPct: diskUsedPct,
			InodeFree: freeInodes, InodeUsedPct: inodeUsedPct,
		}
	}

	if inodeUsedPct >= criticalInodeUsedPct {
		return &StorageQuotaError{
			Reason: fmt.Sprintf(
				"inode exhaustion: %d%% used, %d inodes free — install rejected",
				inodeUsedPct, freeInodes,
			),
			FreeMiB: freeBytes / 1024 / 1024, DiskUsedPct: diskUsedPct,
			InodeFree: freeInodes, InodeUsedPct: inodeUsedPct,
		}
	}

	if freeInodes < minInstallFreeInodes {
		return &StorageQuotaError{
			Reason: fmt.Sprintf(
				"too few inodes available: %d free, minimum %d required",
				freeInodes, minInstallFreeInodes,
			),
			FreeMiB: freeBytes / 1024 / 1024, DiskUsedPct: diskUsedPct,
			InodeFree: freeInodes, InodeUsedPct: inodeUsedPct,
		}
	}

	return nil
}
