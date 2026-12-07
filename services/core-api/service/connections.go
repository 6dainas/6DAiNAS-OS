/*
 * @Author: LinkLeong link@icewhale.org
 * @Date: 2022-07-26 18:13:22
 * @LastEditors: LinkLeong
 * @LastEditTime: 2022-08-04 20:10:31
 * @FilePath: /CasaOS/service/connections.go
 * @Description:
 * @Website: https://www.casaos.io
 * Copyright (c) 2022 by icewhale, All Rights Reserved.
 */
package service

import (
	"fmt"
	"strconv"

	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"github.com/IceWhaleTech/CasaOS/pkg/samba"
	"github.com/IceWhaleTech/CasaOS/pkg/utils/file"
	"github.com/IceWhaleTech/CasaOS/service/model"
	model2 "github.com/IceWhaleTech/CasaOS/service/model"
	"github.com/moby/sys/mount"
	"go.uber.org/zap"
	"golang.org/x/sys/unix"
	"gorm.io/gorm"
)

type ConnectionsService interface {
	GetConnectionsList() (connections []model2.ConnectionsDBModel)
	GetConnectionByHost(host string) (connections []model2.ConnectionsDBModel)
	GetConnectionByID(id string) (connections model2.ConnectionsDBModel)
	CreateConnection(connection *model2.ConnectionsDBModel) error
	DeleteConnection(id string) error
	UpdateConnection(connection *model2.ConnectionsDBModel) error
	MountSmaba(username, host, directory, port, mountPoint, password string) error
	MountShares(connection model2.ConnectionsDBModel, shares []string) []string
	UnmountSmaba(mountPoint string) error
}

type connectionsStruct struct {
	db *gorm.DB
}

func (s *connectionsStruct) GetConnectionByHost(host string) (connections []model2.ConnectionsDBModel) {
	s.db.Select("username,host,status,id").Where("host = ?", host).Find(&connections)
	return
}

func (s *connectionsStruct) GetConnectionByID(id string) (connections model2.ConnectionsDBModel) {
	s.db.Select("username,password,host,status,id,directories,mount_point,port").Where("id = ?", id).First(&connections)
	return
}

func (s *connectionsStruct) GetConnectionsList() (connections []model2.ConnectionsDBModel) {
	s.db.Select("username,host,port,status,id,mount_point").Find(&connections)
	return
}

func (s *connectionsStruct) CreateConnection(connection *model2.ConnectionsDBModel) error {
	return s.db.Create(connection).Error
}

func (s *connectionsStruct) UpdateConnection(connection *model2.ConnectionsDBModel) error {
	return s.db.Save(connection).Error
}

func (s *connectionsStruct) DeleteConnection(id string) error {
	return s.db.Where("id= ?", id).Delete(&model.ConnectionsDBModel{}).Error
}

// MountSmaba mounts //host/directory at mountPoint, which must be the path
// samba.ShareMountPoint returns for host and directory.
func (s *connectionsStruct) MountSmaba(username, host, directory, port, mountPoint, password string) error {
	want, err := samba.ShareMountPoint(host, directory)
	if err != nil {
		return err
	}
	if mountPoint != want {
		return fmt.Errorf("refusing to mount //%s/%s outside %s", host, directory, want)
	}
	options, err := samba.MountOptions(username, password)
	if err != nil {
		return err
	}
	return unix.Mount(
		fmt.Sprintf("//%s/%s", host, directory),
		mountPoint,
		"cifs",
		unix.MS_NOATIME|unix.MS_NODEV|unix.MS_NOSUID,
		options,
	)
}

// ConnectionLogFields describes a connection for the logs, which anyone with
// a token can read through /v1/sys/logs. The password is never included.
func ConnectionLogFields(connection model2.ConnectionsDBModel) []zap.Field {
	return []zap.Field{
		zap.Uint("connection_id", connection.ID),
		zap.String("host", connection.Host),
		zap.String("port", connection.Port),
		zap.String("username", connection.Username),
	}
}

// MountShares mounts every share of connection whose name is safe at
// /mnt/<host>/<share>, and returns the names of those shares. Share names
// come from the remote server, so unsafe ones are skipped and logged.
// Credentials are never logged.
func (s *connectionsStruct) MountShares(connection model2.ConnectionsDBModel, shares []string) []string {
	valid := []string{}
	for _, share := range shares {
		mountPoint, err := samba.ShareMountPoint(connection.Host, share)
		if err != nil {
			logger.Error("skipping SMB share with an unsafe name",
				zap.String("host", connection.Host), zap.String("share", strconv.Quote(share)), zap.Error(err))
			continue
		}
		valid = append(valid, share)
		if err := file.IsNotExistMkDir(mountPoint); err != nil {
			logger.Error("failed to create SMB mount point", zap.String("path", mountPoint), zap.Error(err))
			continue
		}
		if err := s.MountSmaba(connection.Username, connection.Host, share, connection.Port, mountPoint, connection.Password); err != nil {
			logger.Error("failed to mount SMB share",
				zap.String("host", connection.Host), zap.String("share", share), zap.Error(err))
		}
	}
	return valid
}

func (s *connectionsStruct) UnmountSmaba(mountPoint string) error {
	return mount.Unmount(mountPoint)
}

func NewConnectionsService(db *gorm.DB) ConnectionsService {
	return &connectionsStruct{db: db}
}
