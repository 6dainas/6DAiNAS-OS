package v1

// Per-user files (#17): settings (<key>.json), images and the avatar live
// in <UserDataPath>/<user id>/. Names come from requests, and the avatar
// path is stored in the database, so every path is checked to stay inside
// that folder, symlinks included.

import (
	"errors"
	"path/filepath"
	"regexp"
	"strconv"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"github.com/IceWhaleTech/CasaOS-UserService/pkg/config"
	"github.com/IceWhaleTech/CasaOS-UserService/pkg/utils/file"
)

var errInvalidUserFileName = errors.New("invalid name")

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

// sharedImagePath returns path if it is an image file inside the folder
// that holds every user's files; used by the unauthenticated image URL.
func sharedImagePath(path string) (string, error) {
	p, err := platform.ResolveWithin(path, []string{config.AppInfo.UserDataPath})
	if err != nil {
		return "", err
	}
	if _, err := imageSuffix(p); err != nil {
		return "", err
	}
	return p, nil
}
