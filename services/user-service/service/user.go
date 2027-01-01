/*
 * @Author: LinkLeong link@icewhale.com
 * @Date: 2022-03-18 11:40:55
 * @LastEditors: LinkLeong
 * @LastEditTime: 2022-07-12 10:05:37
 * @Description:
 * @Website: https://www.casaos.io
 * Copyright (c) 2022 by icewhale, All Rights Reserved.
 */
package service

import (
	"crypto/ecdsa"
	"fmt"
	"io"
	"mime/multipart"
	"os"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"github.com/IceWhaleTech/CasaOS-Common/utils/jwt"
	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"github.com/IceWhaleTech/CasaOS-UserService/service/model"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

type UserService interface {
	UpLoadFile(file multipart.File, name string) error
	CreateUser(m model.UserDBModel) (model.UserDBModel, error)
	GetUserCount() (userCount int64)
	GetOwnerCount() (ownerCount int64)
	UpdateUser(m model.UserDBModel) error
	UpdateUserPassword(m model.UserDBModel) error
	GetUserInfoById(id string) (m model.UserDBModel)
	GetUserAllInfoById(id string) (m model.UserDBModel)
	GetUserAllInfoByName(userName string) (m model.UserDBModel)
	DeleteUserById(id string) error
	DeleteAllUser() error
	GetUserInfoByUserName(userName string) (m model.UserDBModel)
	GetAllUserName() (list []model.UserDBModel)

	SyncRoles() error

	AccountAdmin

	GetKeyPair() (*ecdsa.PrivateKey, *ecdsa.PublicKey)
}

type userService struct {
	privateKey *ecdsa.PrivateKey // keep this private - NEVER expose it!!!
	publicKey  *ecdsa.PublicKey

	db *gorm.DB
}

func (u *userService) DeleteAllUser() error {
	defer u.SyncRoles()
	return u.db.Where("1=1").Delete(&model.UserDBModel{}).Error
}

func (u *userService) DeleteUserById(id string) error {
	defer u.SyncRoles()
	return u.db.Where("id= ?", id).Delete(&model.UserDBModel{}).Error
}

// SyncRoles writes every account's role to the file the other services
// check (platform.Authorize, #17). It runs at start and after every change
// to the accounts. If it fails, the other services keep the roles they last
// read, so it is logged loudly.
func (u *userService) SyncRoles() error {
	var users []model.UserDBModel
	if err := u.db.Select("id", "role", "username", "status").Find(&users).Error; err != nil {
		logger.Error("failed to read account roles", zap.Error(err))
		return err
	}
	roles, names := make(map[int]string, len(users)), make(map[int]string, len(users))
	for _, user := range users {
		names[user.Id] = user.Username
		// A suspended account has no role, so every service refuses it.
		if user.Status != model.StatusSuspended {
			roles[user.Id] = user.Role
		}
	}
	if err := platform.SetAccounts(roles, names); err != nil {
		logger.Error("failed to write account roles; other services will refuse new accounts or keep old roles", zap.Error(err))
		return err
	}
	return nil
}

func (u *userService) GetAllUserName() (list []model.UserDBModel) {
	u.db.Select("username").Find(&list)
	return
}

func (u *userService) CreateUser(m model.UserDBModel) (model.UserDBModel, error) {
	m, err := u.insertUser(m)
	u.SyncRoles()
	return m, err
}

// insertUser adds an account. Its id is higher than any used before: the id
// of a deleted account would come with that account's files.
func (u *userService) insertUser(m model.UserDBModel) (model.UserDBModel, error) {
	var highest int
	if err := u.db.Model(&model.UserDBModel{}).Select("COALESCE(MAX(id), 0)").Scan(&highest).Error; err != nil {
		return m, err
	}
	m.Id = max(highest, platform.HighestRevokedUser()) + 1
	return m, u.db.Create(&m).Error
}

func (u *userService) GetUserCount() (userCount int64) {
	u.db.Find(&model.UserDBModel{}).Count(&userCount)
	return
}

// GetOwnerCount returns the number of owners that can sign in.
func (u *userService) GetOwnerCount() (ownerCount int64) {
	u.db.Model(&model.UserDBModel{}).Where("role = ? AND status <> ?", platform.RoleOwner, model.StatusSuspended).Count(&ownerCount)
	return
}

// UpdateUser saves the profile fields. The role and status are left alone:
// m may have been read before an admin changed them (see SetAccess).
func (u *userService) UpdateUser(m model.UserDBModel) error {
	defer u.SyncRoles()
	return u.db.Model(&m).Omit("password", "role", "status").Updates(&m).Error
}

// UpdateUserPassword stores a new password hash. It fails if the write fails
// or if no account with m.Id exists, so callers never report a password
// change that did not happen (#53).
func (u *userService) UpdateUserPassword(m model.UserDBModel) error {
	result := u.db.Model(&m).Update("password", m.Password)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return fmt.Errorf("update password: no user with id %d", m.Id)
	}
	return nil
}

func (u *userService) GetUserAllInfoById(id string) (m model.UserDBModel) {
	u.db.Where("id= ?", id).First(&m)
	return
}

func (u *userService) GetUserAllInfoByName(userName string) (m model.UserDBModel) {
	u.db.Where("username= ?", userName).First(&m)
	return
}

func (u *userService) GetUserInfoById(id string) (m model.UserDBModel) {
	u.db.Select("username", "id", "role", "nickname", "description", "avatar", "email", "status").Where("id= ?", id).First(&m)
	return
}

func (u *userService) GetUserInfoByUserName(userName string) (m model.UserDBModel) {
	u.db.Select("username", "id", "role", "nickname", "description", "avatar", "email", "status").Where("username= ?", userName).First(&m)
	return
}

// 上传文件
func (c *userService) UpLoadFile(file multipart.File, url string) error {
	out, _ := os.OpenFile(url, os.O_WRONLY|os.O_TRUNC|os.O_CREATE, 0o644)
	defer out.Close()
	io.Copy(out, file)
	return nil
}

func (u *userService) GetKeyPair() (*ecdsa.PrivateKey, *ecdsa.PublicKey) {
	return u.privateKey, u.publicKey
}

// 获取用户Service
func NewUserService(db *gorm.DB) UserService {
	// DO NOT store private key anywhere - keep it in memory ONLY!!!
	privateKey, publicKey, err := jwt.GenerateKeyPair()
	if err != nil {
		logger.Error("failed to generate key pair for JWT", zap.Error(err))
		return nil
	}

	u := &userService{
		privateKey: privateKey,
		publicKey:  publicKey,
		db:         db,
	}
	// The other services refuse every account until its role is on file.
	u.SyncRoles()
	return u
}
