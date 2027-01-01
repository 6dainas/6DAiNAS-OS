/*
 * @Author: LinkLeong link@icewhale.org
 * @Date: 2022-07-26 11:21:14
 * @LastEditors: LinkLeong
 * @LastEditTime: 2022-08-18 11:16:25
 * @FilePath: /CasaOS/service/shares.go
 * @Description:
 * @Website: https://www.casaos.io
 * Copyright (c) 2022 by icewhale, All Rights Reserved.
 */
package service

import (
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"github.com/IceWhaleTech/CasaOS-Common/utils/command"
	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"github.com/IceWhaleTech/CasaOS/pkg/config"
	"github.com/IceWhaleTech/CasaOS/pkg/sambashare"
	"github.com/IceWhaleTech/CasaOS/pkg/utils/file"
	"github.com/IceWhaleTech/CasaOS/service/model"
	model2 "github.com/IceWhaleTech/CasaOS/service/model"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

type SharesService interface {
	GetSharesList() (shares []model2.SharesDBModel)
	GetSharesByPath(path string) (shares []model2.SharesDBModel)
	GetSharesByName(name string) (shares []model2.SharesDBModel)
	CreateShare(share model2.SharesDBModel) error
	DeleteShare(id string) error
	UpdateConfigFile()
	InitSambaConfig()
	DeleteShareByPath(path string) error
	// SambaCredentials returns the account clients use to reach the shares,
	// creating it on first use.
	SambaCredentials() (sambashare.Credentials, error)
	// SetSambaPassword changes the share account password; an empty password
	// generates a random one.
	SetSambaPassword(password string) (sambashare.Credentials, error)
	// MigrateSambaConfig rewrites the Samba configuration at startup so
	// installs that predate authenticated shares are upgraded.
	MigrateSambaConfig()
}

type sharesStruct struct {
	db      *gorm.DB
	account *sambashare.Account
	mu      sync.Mutex
}

func sambaCredentialsFile() string {
	return filepath.Join(config.AppInfo.DBPath, "samba", "credentials.json")
}

func (s *sharesStruct) SambaCredentials() (sambashare.Credentials, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.account.Ensure()
}

func (s *sharesStruct) SetSambaPassword(password string) (sambashare.Credentials, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.account.SetPassword(password)
}

func (s *sharesStruct) MigrateSambaConfig() {
	shares := []model2.SharesDBModel{}
	s.db.Select("path").Find(&shares)
	if len(shares) == 0 {
		return
	}
	s.InitSambaConfig()
	s.UpdateConfigFile()
}

func (s *sharesStruct) DeleteShareByPath(path string) error {
	if err := s.db.Where("path LIKE ?", path+"%").Delete(&model.SharesDBModel{}).Error; err != nil {
		return err
	}
	s.UpdateConfigFile()
	return nil
}

func (s *sharesStruct) GetSharesByName(name string) (shares []model2.SharesDBModel) {
	s.db.Select("anonymous,path,id").Where("name = ?", name).Find(&shares)

	return
}

func (s *sharesStruct) GetSharesByPath(path string) (shares []model2.SharesDBModel) {
	s.db.Select("anonymous,path,id").Where("path = ?", path).Find(&shares)
	return
}

func (s *sharesStruct) GetSharesList() (shares []model2.SharesDBModel) {
	s.db.Select("anonymous,path,id").Find(&shares)
	return
}

func (s *sharesStruct) CreateShare(share model2.SharesDBModel) error {
	if err := s.db.Create(&share).Error; err != nil {
		return err
	}
	s.InitSambaConfig()
	s.UpdateConfigFile()
	return nil
}

func (s *sharesStruct) DeleteShare(id string) error {
	if err := s.db.Where("id= ?", id).Delete(&model.SharesDBModel{}).Error; err != nil {
		return err
	}
	s.UpdateConfigFile()
	return nil
}

func (s *sharesStruct) UpdateConfigFile() {
	s.mu.Lock()
	defer s.mu.Unlock()

	rows := []model2.SharesDBModel{}
	s.db.Select("anonymous,path").Find(&rows)
	shares := make([]sambashare.Share, 0, len(rows))
	for _, row := range rows {
		shares = append(shares, sambashare.Share{Path: row.Path})
	}

	recycle := sambashare.RecycleAvailable()
	if !recycle && len(shares) > 0 {
		logger.Error("samba's recycle module is not installed (package samba-vfs-modules): files deleted over the network can't be restored")
	}
	rememberRecycleBins(shares)
	configStr, skipped := sambashare.RenderConfig(shares, recycle)
	for _, share := range skipped {
		logger.Error("not sharing a folder whose path is no longer allowed", zap.String("path", share.Path))
	}

	if configStr != "" {
		// Every share is limited to the share account, so make sure it exists
		// before Samba starts enforcing it.
		if _, err := s.account.Ensure(); err != nil {
			logger.Error("failed to set up the samba share account", zap.Error(err))
		}
	}

	if err := file.WriteToPath([]byte(configStr), "/etc/samba", "smb.casa.conf"); err != nil {
		logger.Error("failed to write samba share config", zap.Error(err))
		return
	}
	// restart samba
	command.OnlyExec("source " + config.AppInfo.ShellPath + "/helper.sh ;RestartSMBD")
}

func (s *sharesStruct) InitSambaConfig() {
	if file.Exists("/etc/samba/smb.conf") {
		str := file.ReadLine(1, "/etc/samba/smb.conf")
		if strings.Contains(str, "# Copyright (c) 2021-2022 CasaOS Inc. All rights reserved.") {
			// Written by an earlier version: turn off guest fallback.
			if current, err := os.ReadFile("/etc/samba/smb.conf"); err == nil {
				if updated, changed := sambashare.HardenGlobalConfig(string(current)); changed {
					if err := platform.WriteFileAtomic("/etc/samba/smb.conf", []byte(updated), 0o644); err != nil {
						logger.Error("failed to disable samba guest access", zap.Error(err))
					}
				}
			}
			return
		}
		file.MoveFile("/etc/samba/smb.conf", "/etc/samba/smb.conf.bak")
		smbConf := ""
		smbConf += `# Copyright (c) 2021-2022 CasaOS Inc. All rights reserved.
#
#
#                          ______     _______
#                        (  __  \   (  ___  )
#                        | (  \  )  | (   ) |
#                        | |   ) |  | |   | |
#                        | |   | |  | |   | |
#                        | |   ) |  | |   | |
#                        | (__/  )  | (___) |
#                        (______/   (_______)
#
#                   _          _______   _________
#                  ( (    /|  (  ___  )  \__   __/
#                  |  \  ( |  | (   ) |     ) (
#                  |   \ | |  | |   | |     | |
#                  | (\ \) |  | |   | |     | |
#                  | | \   |  | |   | |     | |
#                  | )  \  |  | (___) |     | |
#                  |/    )_)  (_______)     )_(
#
#   _______    _______    ______    _________   _______
#  (       )  (  ___  )  (  __  \   \__   __/  (  ____ \  |\     /|
#  | () () |  | (   ) |  | (  \  )     ) (     | (    \/  ( \   / )
#  | || || |  | |   | |  | |   ) |     | |     | (__       \ (_) /
#  | |(_)| |  | |   | |  | |   | |     | |     |  __)       \   /
#  | |   | |  | |   | |  | |   ) |     | |     | (           ) (
#  | )   ( |  | (___) |  | (__/  )  ___) (___  | )           | |
#  |/     \|  (_______)  (______/   \_______/  |/            \_/
#
#
# IMPORTANT: CasaOS will not provide technical support for any issues
#            caused by unauthorized modification to the configuration.

[global]
## fruit settings
   min protocol = SMB2
   ea support = yes
## vfs objects = fruit streams_xattr
   fruit:metadata = stream
   fruit:model = Macmini
   fruit:veto_appledouble = no
   fruit:posix_rename = yes
   fruit:zero_file_id = yes
   fruit:wipe_intentionally_left_blank_rfork = yes
   fruit:delete_empty_adfiles = yes
   map to guest = never
   include=/etc/samba/smb.casa.conf`
		file.WriteToPath([]byte(smbConf), "/etc/samba", "smb.conf")
	}
}

func NewSharesService(db *gorm.DB) SharesService {
	return &sharesStruct{db: db, account: sambashare.NewAccount(sambaCredentialsFile())}
}
