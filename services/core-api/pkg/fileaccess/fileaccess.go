// Package fileaccess applies the data-folder policy (#16) to paths that
// come from API requests. The file APIs run as root, so every path a caller
// names must resolve, symlinks included, to a folder in Roots.
package fileaccess

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"github.com/IceWhaleTech/CasaOS/model"
	"github.com/IceWhaleTech/CasaOS/pkg/utils/common_err"
	"github.com/labstack/echo/v4"
	"github.com/moby/sys/mountinfo"
)

// MaxRequestBody limits request bodies on the core APIs. Uploads come in
// chunks of 1-2 MiB and text edits are small.
const MaxRequestBody = "64M"

// Roots returns the folders the file APIs may use. A variable so tests can
// point it at a temporary folder.
var Roots = platform.FileRoots

// Path resolves p for reading or writing its content or listing it.
func Path(p string) (string, error) { return platform.ResolveWithin(p, Roots()) }

// Entry resolves p for an operation on the entry itself (delete, rename,
// move): its parent is resolved, a final symlink is kept as is, and a root
// can't be named.
func Entry(p string) (string, error) { return platform.ResolveEntryWithin(p, Roots()) }

// Paths resolves every path in ps with Path.
func Paths(ps []string) ([]string, error) {
	out := make([]string, 0, len(ps))
	for _, p := range ps {
		r, err := Path(p)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, nil
}

// IsAncestorOfRoot reports whether dir contains a root, like "/" for /DATA.
func IsAncestorOfRoot(dir string) bool { return platform.IsAncestorOfRoot(dir, Roots()) }

// Refuse answers a request whose path failed Path or Entry.
func Refuse(ctx echo.Context, err error) error {
	status := http.StatusForbidden
	if errors.Is(err, platform.ErrInvalidPath) {
		status = http.StatusBadRequest
	}
	return ctx.JSON(status, model.Result{Success: common_err.INSUFFICIENT_PERMISSIONS, Message: err.Error()})
}

// HasMountBelow reports whether a filesystem is mounted strictly inside
// dir. Deleting or moving dir would then recurse into that disk or share.
func HasMountBelow(dir string) bool {
	dir = filepath.Clean(dir)
	mounts, err := mountinfo.GetMounts(mountinfo.PrefixFilter(dir))
	if err != nil {
		// Can't tell: assume the worst.
		return true
	}
	for _, m := range mounts {
		if m.Mountpoint != dir && strings.HasPrefix(m.Mountpoint, dir+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

// IsRegularFile reports whether p is a regular file and not a symlink.
func IsRegularFile(p string) bool {
	info, err := os.Lstat(p)
	return err == nil && info.Mode().IsRegular()
}
