package v1

import (
	"path/filepath"
	"strconv"
	"strings"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"github.com/IceWhaleTech/CasaOS/model"
	"github.com/IceWhaleTech/CasaOS/pkg/fileaccess"
	"github.com/IceWhaleTech/CasaOS/pkg/utils/file"
)

// readableSystemFiles are the only files outside the data folders that
// /v1/file/content returns (#16): the update log shown after an update and
// the device information the dashboard news feed is requested with.
func readableSystemFiles() []string {
	return []string{
		filepath.Join(platform.LogDir(), "upgrade.log"),
		filepath.Join(platform.DataDir(), "baseinfo.conf"),
	}
}

func isReadableSystemFile(p string) bool {
	if !filepath.IsAbs(p) {
		return false
	}
	p = filepath.Clean(p)
	for _, allowed := range readableSystemFiles() {
		// Must be the file itself, not a symlink put in its place.
		if p == allowed && fileaccess.IsRegularFile(p) {
			return true
		}
	}
	return false
}

// entriesTowardsRoots keeps the entries of a folder above the data folders
// that are a data folder or lead to one.
func entriesTowardsRoots(entries []model.Path) []model.Path {
	kept := []model.Path{}
	for _, e := range entries {
		if _, err := fileaccess.Path(e.Path); err == nil || fileaccess.IsAncestorOfRoot(e.Path) {
			kept = append(kept, e)
		}
	}
	return kept
}

// uploadPaths are the paths a v1 chunked upload writes to, all checked.
type uploadPaths struct {
	target  string // the uploaded file
	dir     string // its folder, when the upload is part of a folder ("" otherwise)
	tempDir string // where chunks are kept
	chunk   string // this chunk
}

// resolveUpload derives and checks every path a v1 upload touches: the
// target folder, the relative path inside it (folder uploads), the chunk
// folder and the chunk file. Each comes from the request.
func resolveUpload(path, relative, fileName, chunkNumber string, totalChunks int) (uploadPaths, error) {
	var up uploadPaths
	base, err := fileaccess.Path(path)
	if err != nil {
		return up, err
	}
	n, err := strconv.Atoi(chunkNumber)
	if relative == "" || fileName == "" || err != nil || n < 1 || strconv.Itoa(n) != chunkNumber {
		return up, platform.ErrInvalidPath
	}
	if up.target, err = fileaccess.Path(filepath.Join(base, relative)); err != nil {
		return up, err
	}
	if up.target == base {
		return up, platform.ErrInvalidPath
	}
	dirPath := ""
	if fileName != relative {
		dirPath = strings.TrimSuffix(relative, fileName)
		if up.dir, err = fileaccess.Path(filepath.Join(base, dirPath)); err != nil {
			return up, err
		}
	}
	hash := file.GetHashByContent([]byte(fileName))
	if up.tempDir, err = fileaccess.Path(filepath.Join(base, ".temp", hash+strconv.Itoa(totalChunks), dirPath)); err != nil {
		return up, err
	}
	up.chunk = filepath.Join(up.tempDir, chunkNumber)
	return up, nil
}

// devicePickerRoot is listed (names only) by the app installer, so users can
// pick devices such as /dev/dri to pass to a container.
const devicePickerRoot = "/dev"

func isDeviceListing(p string) bool {
	if !filepath.IsAbs(p) {
		return false
	}
	resolved, err := filepath.EvalSymlinks(filepath.Clean(p))
	if err != nil {
		return false
	}
	return resolved == devicePickerRoot || strings.HasPrefix(resolved, devicePickerRoot+"/")
}
