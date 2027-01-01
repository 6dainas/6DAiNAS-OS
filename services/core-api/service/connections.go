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
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"github.com/IceWhaleTech/CasaOS/pkg/samba"
	"github.com/IceWhaleTech/CasaOS/pkg/utils/file"
	"github.com/IceWhaleTech/CasaOS/service/model"
	model2 "github.com/IceWhaleTech/CasaOS/service/model"
	"github.com/moby/sys/mountinfo"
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
	Connect(connection *model2.ConnectionsDBModel) error
	Disconnect(host string) error
	MountedShares(host string) []string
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
	ip, err := resolveHost(host)
	if err != nil {
		return err
	}
	options, err := samba.MountData(username, password, ip, port)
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

// resolveHost looks host up the way the share list did, IPv4 first.
func resolveHost(host string) (net.IP, error) {
	if ip := net.ParseIP(host); ip != nil {
		return ip, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ips, err := net.DefaultResolver.LookupIP(ctx, "ip", host)
	if err != nil {
		return nil, errors.Join(samba.ErrUnreachable, err)
	}
	for _, ip := range ips {
		if ip.To4() != nil {
			return ip, nil
		}
	}
	return ips[0], nil
}

// Connect mounts every share of connection that its account can open at
// /mnt/<host>/<share>, and records their names in connection.Directories.
// Share names come from the remote server, so unsafe ones are skipped and
// logged. Credentials are never logged.
func (s *connectionsStruct) Connect(connection *model2.ConnectionsDBModel) error {
	host := connection.Host
	baseHostPath, err := samba.HostDir(host)
	if err != nil {
		return err
	}
	shares, err := samba.GetSambaSharesList(host, connection.Port, connection.Username, connection.Password)
	if err != nil {
		return err
	}
	// What is left from before, also from before a restart of this service.
	if err := s.Disconnect(host); err != nil {
		return err
	}

	mounted := []string{}
	for _, share := range shares {
		mountPoint, err := samba.ShareMountPoint(host, share)
		if err != nil {
			logger.Info("skipping SMB share by its name",
				zap.String("host", host), zap.String("share", strconv.Quote(share)), zap.Error(err))
			continue
		}
		if err := file.IsNotExistMkDir(mountPoint); err != nil {
			logger.Error("failed to create SMB mount point", zap.String("path", mountPoint), zap.Error(err))
			continue
		}
		if err := s.MountSmaba(connection.Username, host, share, connection.Port, mountPoint, connection.Password); err != nil {
			logger.Error("failed to mount SMB share",
				zap.String("host", host), zap.String("share", share), zap.Error(err))
			_ = os.Remove(mountPoint)
			continue
		}
		mounted = append(mounted, share)
	}
	connection.MountPoint = baseHostPath
	connection.Directories = strings.Join(mounted, ",")
	if len(mounted) == 0 {
		_ = os.Remove(baseHostPath)
		return samba.ErrNoShares
	}
	return nil
}

// MountedShares returns the shares of host that are mounted now. It only
// reads the mount table: looking at the folders would hang while the other
// computer is off.
func (s *connectionsStruct) MountedShares(host string) []string {
	names := []string{}
	base, err := samba.HostDir(host)
	if err != nil {
		return names
	}
	mounts, err := mountinfo.GetMounts(nil)
	if err != nil {
		logger.Error("failed to read the mount table", zap.Error(err))
		return names
	}
	seen := map[string]bool{}
	for _, m := range mounts {
		if m.FSType != "cifs" && m.FSType != "smb3" {
			continue // a disk someone mounted there
		}
		if name := filepath.Base(m.Mountpoint); filepath.Dir(m.Mountpoint) == base && !seen[name] {
			seen[name] = true
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}

// Disconnect unmounts every share of host. It never asks the other computer,
// so it also works when that one is off or gone. The unmount is lazy: a file
// that is open stays usable until it is closed.
func (s *connectionsStruct) Disconnect(host string) error {
	base, err := samba.HostDir(host)
	if err != nil {
		return err
	}
	for _, share := range s.MountedShares(host) {
		mountPoint := filepath.Join(base, share)
		for mounted := true; mounted; {
			if err := unix.Unmount(mountPoint, unix.MNT_DETACH|unix.UMOUNT_NOFOLLOW); err != nil {
				return fmt.Errorf("failed to unmount %s: %w", mountPoint, err)
			}
			// A share can be mounted twice on the same folder.
			mounted, _ = mountinfo.Mounted(mountPoint)
		}
	}
	// Never recursive: only folders that are empty are removed.
	if entries, err := os.ReadDir(base); err == nil {
		for _, entry := range entries {
			_ = os.Remove(filepath.Join(base, entry.Name()))
		}
	}
	_ = os.Remove(base)
	return nil
}

func NewConnectionsService(db *gorm.DB) ConnectionsService {
	return &connectionsStruct{db: db}
}
