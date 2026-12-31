package service

import (
	"path/filepath"
	"strconv"
	"strings"

	"github.com/IceWhaleTech/CasaOS-UserService/service/model"
	"gorm.io/gorm"
)

// MoveUserFilePaths rewrites stored avatar paths that still point into a
// per-user folder at its old place, <oldRoot>/<id>/..., to the same file
// under <newRoot>/<id>/. The user service now runs as its own user and keeps
// those folders in a directory it owns (#24); prepare-service-user.sh moved
// the folders themselves before the service started. Paths that point
// anywhere else are left alone. It returns how many users were updated.
func MoveUserFilePaths(db *gorm.DB, oldRoot, newRoot string) (int, error) {
	oldRoot, newRoot = filepath.Clean(oldRoot), filepath.Clean(newRoot)
	if oldRoot == newRoot {
		return 0, nil
	}
	var users []model.UserDBModel
	if err := db.Select("id", "avatar").Where("avatar LIKE ?", oldRoot+"/%").Find(&users).Error; err != nil {
		return 0, err
	}
	moved := 0
	for _, user := range users {
		id := strconv.Itoa(user.Id)
		rest, ok := strings.CutPrefix(user.Avatar, oldRoot+"/"+id+"/")
		if !ok || rest == "" {
			continue
		}
		newPath := filepath.Join(newRoot, id, rest)
		if err := db.Model(&model.UserDBModel{}).Where("id = ?", user.Id).Update("avatar", newPath).Error; err != nil {
			return moved, err
		}
		moved++
	}
	return moved, nil
}
