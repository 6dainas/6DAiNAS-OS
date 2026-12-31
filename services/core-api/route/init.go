/*
 * @Author: LinkLeong link@icewhale.org
 * @Date: 2022-11-15 15:51:44
 * @LastEditors: LinkLeong
 * @LastEditTime: 2022-11-15 15:55:16
 * @FilePath: /CasaOS/route/init.go
 * @Description:
 * @Website: https://www.casaos.io
 * Copyright (c) 2022 by icewhale, All Rights Reserved.
 */
package route

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	file1 "github.com/IceWhaleTech/CasaOS-Common/utils/commonfile"
	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"github.com/IceWhaleTech/CasaOS/common"
	"github.com/IceWhaleTech/CasaOS/model"
	"github.com/IceWhaleTech/CasaOS/pkg/config"
	"github.com/IceWhaleTech/CasaOS/pkg/samba"
	"github.com/IceWhaleTech/CasaOS/pkg/utils/encryption"
	"github.com/IceWhaleTech/CasaOS/pkg/utils/file"
	v1 "github.com/IceWhaleTech/CasaOS/route/v1"
	"github.com/IceWhaleTech/CasaOS/service"
	"go.uber.org/zap"
)

func InitFunction() {
	// Upgrade shares created before authenticated shares existed (#2).
	go service.MyService.Shares().MigrateSambaConfig()
	go InitNetworkMount()
	go InitInfo()
	//go InitZerotier()
}

func InitInfo() {
	mb := model.BaseInfo{}
	if file.Exists(config.AppInfo.DBPath + "/baseinfo.conf") {
		err := json.Unmarshal(file.ReadFullFile(config.AppInfo.DBPath+"/baseinfo.conf"), &mb)
		if err != nil {
			logger.Error("baseinfo.conf", zap.String("error", err.Error()))
		}
	}
	if file.Exists("/etc/CHANNEL") {
		channel := file.ReadFullFile("/etc/CHANNEL")
		mb.Channel = string(channel)
	}
	mac, err := service.MyService.System().GetMacAddress()
	if err != nil {
		logger.Error("GetMacAddress", zap.String("error", err.Error()))
	}
	mb.Hash = encryption.GetMD5ByStr(mac)
	mb.Version = common.VERSION
	osRelease, _ := file1.ReadOSRelease()

	mb.DriveModel = osRelease["MODEL"]
	if len(mb.DriveModel) == 0 {
		// Try hostname as device name
		if h, err := os.Hostname(); err == nil && len(h) > 0 {
			mb.DriveModel = h
		} else {
			mb.DriveModel = "6DAiNAS"
		}
	}
	os.Remove(config.AppInfo.DBPath + "/baseinfo.conf")
	by, err := json.Marshal(mb)
	if err != nil {
		logger.Error("init info err", zap.Any("err", err))
		return
	}
	file.WriteToFullPath(by, config.AppInfo.DBPath+"/baseinfo.conf", 0o666)
}

func InitNetworkMount() {
	time.Sleep(time.Second * 10)
	connections := service.MyService.Connections().GetConnectionsList()
	for _, v := range connections {
		connection := service.MyService.Connections().GetConnectionByID(fmt.Sprint(v.ID))
		// Connections saved before hosts were checked (#22) are skipped:
		// /mnt/<host> could point anywhere.
		baseHostPath, err := samba.HostDir(connection.Host)
		if err != nil {
			logger.Error("skipping SMB connection with an invalid host", append(service.ConnectionLogFields(connection), zap.Error(err))...)
			continue
		}
		directories, err := samba.GetSambaSharesList(connection.Host, connection.Port, connection.Username, connection.Password)
		if err != nil {
			if err := service.MyService.Connections().DeleteConnection(fmt.Sprint(connection.ID)); err != nil {
				logger.Error("failed to delete SMB connection", append(service.ConnectionLogFields(connection), zap.Error(err))...)
			}
			logger.Error("mount samba err", append(service.ConnectionLogFields(connection), zap.Error(err))...)
			continue
		}

		// Unmount what is left from the last boot. Directories are removed
		// only when empty, never recursively: a share that failed to
		// unmount must not have its remote files deleted.
		if entries, err := os.ReadDir(baseHostPath); err == nil {
			for _, entry := range entries {
				mountPoint := filepath.Join(baseHostPath, entry.Name())
				if err := service.MyService.Connections().UnmountSmaba(mountPoint); err != nil && service.IsMounted(mountPoint) {
					logger.Error("failed to unmount SMB share", zap.String("path", mountPoint), zap.Error(err))
				}
				_ = os.Remove(mountPoint)
			}
		}

		if err := file.IsNotExistMkDir(baseHostPath); err != nil {
			logger.Error("failed to create SMB host directory", zap.String("path", baseHostPath), zap.Error(err))
			continue
		}
		mounted := service.MyService.Connections().MountShares(connection, directories)
		connection.Directories = strings.Join(mounted, ",")
		if err := service.MyService.Connections().UpdateConnection(&connection); err != nil {
			logger.Error("failed to save SMB connection", append(service.ConnectionLogFields(connection), zap.Error(err))...)
		}
	}
	err := service.MyService.Storage().CheckAndMountAll()
	if err != nil {
		logger.Error("mount storage err", zap.Any("err", err))
	}
}
func InitZerotier() {
	v1.CheckNetwork()
}
