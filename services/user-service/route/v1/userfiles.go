package v1

// Per-user files (#17): settings (<key>.json), images and the avatar live
// in <UserDataPath>/<user id>/. Names come from requests, and the avatar
// path is stored in the database, so every path is checked to stay inside
// that folder, symlinks included.

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"github.com/IceWhaleTech/CasaOS-UserService/pkg/config"
	"github.com/IceWhaleTech/CasaOS-UserService/pkg/utils/file"
)

var (
	errInvalidUserFileName = errors.New("invalid name")
	errNotRegularFile      = errors.New("not a regular file")
)

// userKeyRE matches setting and image keys: the UI uses names like
// "app_order", "widgets_config" and "wallpaper".
var (
	userKeyRE   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)
	imageExtRE  = regexp.MustCompile(`^\.[A-Za-z0-9]{1,8}$`)
	usernameMax = 64
)

func userDir(id int) string {
	return filepath.Join(config.AppInfo.UserDataPath, strconv.Itoa(id))
}

// userFile returns <user dir>/<key><suffix> if key is a plain name and the
// result stays in the user's folder.
func userFile(id int, key, suffix string) (string, error) {
	if !userKeyRE.MatchString(key) {
		return "", errInvalidUserFileName
	}
	return platform.ResolveWithin(filepath.Join(userDir(id), key+suffix), []string{userDir(id)})
}

// imageSuffix returns the extension of an uploaded image's file name, if
// it is an image type.
func imageSuffix(fileName string) (string, error) {
	if _, err := file.GetImageExtByName(fileName); err != nil {
		return "", err
	}
	ext := filepath.Ext(fileName)
	if !imageExtRE.MatchString(ext) {
		return "", errInvalidUserFileName
	}
	return ext, nil
}

// avatarPath returns the stored avatar path if it is inside the user's
// folder, or "" (use the default avatar).
func avatarPath(id int, stored string) string {
	if stored == "" {
		return ""
	}
	p, err := platform.ResolveWithin(stored, []string{userDir(id)})
	if err != nil || p == userDir(id) || !file.Exists(p) {
		return ""
	}
	return p
}

// openUserImage opens the image that path, from an image URL, names in the
// user's own folder (#39). Symlinks are refused rather than resolved: the
// file is opened without following one, and what is served is the opened
// file, so it can't be swapped after the check.
//
// URLs are saved in the user's settings (the wallpaper), so one that names
// the user's folder directly under the data directory, where it used to be,
// finds the same file at its current place.
func openUserImage(id int, path string) (*os.File, os.FileInfo, error) {
	if !filepath.IsAbs(path) || strings.ContainsRune(path, 0) {
		return nil, nil, errInvalidUserFileName
	}
	path = filepath.Clean(path)
	dir := userDir(id)
	if parent := filepath.Dir(path); parent != filepath.Clean(dir) && parent != filepath.Join(platform.DataDir(), strconv.Itoa(id)) {
		return nil, nil, platform.ErrOutsideFileRoots
	}
	name := filepath.Base(path)
	if _, err := imageSuffix(name); err != nil {
		return nil, nil, err
	}

	if info, err := os.Lstat(dir); err != nil {
		return nil, nil, err
	} else if !info.IsDir() {
		return nil, nil, errNotRegularFile
	}
	// O_NONBLOCK: opening a named pipe must not hang.
	f, err := os.OpenFile(filepath.Join(dir, name), os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, nil, err
	}
	info, err := f.Stat()
	if err == nil && !info.Mode().IsRegular() {
		err = errNotRegularFile
	}
	if err != nil {
		f.Close()
		return nil, nil, err
	}
	return f, info, nil
}
