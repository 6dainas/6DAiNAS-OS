/*
 * @Author: LinkLeong link@icewhale.com
 * @Date: 2022-07-26 11:08:48
 * @LastEditors: LinkLeong
 * @LastEditTime: 2022-08-17 18:25:42
 * @FilePath: /CasaOS/route/v1/samba.go
 * @Description:
 * @Website: https://www.casaos.io
 * Copyright (c) 2022 by icewhale, All Rights Reserved.
 */
package v1

import (
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"github.com/IceWhaleTech/CasaOS-Common/utils/systemctl"
	"github.com/labstack/echo/v4"
	"go.uber.org/zap"

	"github.com/IceWhaleTech/CasaOS/model"
	"github.com/IceWhaleTech/CasaOS/pkg/samba"
	"github.com/IceWhaleTech/CasaOS/pkg/sambashare"
	"github.com/IceWhaleTech/CasaOS/pkg/utils/common_err"
	"github.com/IceWhaleTech/CasaOS/pkg/utils/file"
	"github.com/IceWhaleTech/CasaOS/service"
	model2 "github.com/IceWhaleTech/CasaOS/service/model"
)

// service

func GetSambaStatus(ctx echo.Context) error {
	if status, err := systemctl.IsServiceRunning("smbd"); err != nil || !status {
		return ctx.JSON(http.StatusInternalServerError, model.Result{
			Success: common_err.SERVICE_NOT_RUNNING,
			Message: common_err.GetMsg(common_err.SERVICE_NOT_RUNNING),
		})
	}

	needInit := true
	if file.Exists("/etc/samba/smb.conf") {
		str := file.ReadLine(1, "/etc/samba/smb.conf")
		if strings.Contains(str, "# Copyright (c) 2021-2022 CasaOS Inc. All rights reserved.") {
			needInit = false
		}
	}
	data := make(map[string]string, 1)
	data["need_init"] = fmt.Sprintf("%v", needInit)
	return ctx.JSON(common_err.SUCCESS, model.Result{Success: common_err.SUCCESS, Message: common_err.GetMsg(common_err.SUCCESS), Data: data})
}

func GetSambaSharesList(ctx echo.Context) error {
	shares := service.MyService.Shares().GetSharesList()
	shareList := []model.Shares{}
	for _, v := range shares {
		shareList = append(shareList, model.Shares{
			Anonymous: v.Anonymous,
			Path:      v.Path,
			ID:        v.ID,
		})
	}
	return ctx.JSON(common_err.SUCCESS, model.Result{Success: common_err.SUCCESS, Message: common_err.GetMsg(common_err.SUCCESS), Data: shareList})
}

func PostSambaSharesCreate(ctx echo.Context) error {
	shares := []model.Shares{}
	ctx.Bind(&shares)
	for i, v := range shares {
		if v.Path == "" {
			return ctx.JSON(common_err.CLIENT_ERROR, model.Result{Success: common_err.INSUFFICIENT_PERMISSIONS, Message: common_err.GetMsg(common_err.INSUFFICIENT_PERMISSIONS)})
		}
		if !file.Exists(v.Path) {
			return ctx.JSON(common_err.SERVICE_ERROR, model.Result{Success: common_err.DIR_NOT_EXISTS, Message: common_err.GetMsg(common_err.DIR_NOT_EXISTS)})
		}
		cleaned, err := sambashare.ValidatePath(v.Path)
		if err != nil {
			return ctx.JSON(common_err.CLIENT_ERROR, model.Result{Success: common_err.INVALID_PARAMS, Message: err.Error()})
		}
		shares[i].Path = cleaned
		if len(service.MyService.Shares().GetSharesByPath(cleaned)) > 0 {
			return ctx.JSON(common_err.CLIENT_ERROR, model.Result{Success: common_err.SHARE_ALREADY_EXISTS, Message: common_err.GetMsg(common_err.SHARE_ALREADY_EXISTS)})
		}
		if len(service.MyService.Shares().GetSharesByName(filepath.Base(cleaned))) > 0 {
			return ctx.JSON(common_err.CLIENT_ERROR, model.Result{Success: common_err.SHARE_NAME_ALREADY_EXISTS, Message: common_err.GetMsg(common_err.SHARE_NAME_ALREADY_EXISTS)})
		}
	}
	for _, v := range shares {
		// Shares are restricted to the share account (see pkg/sambashare);
		// folder permissions are left as they are.
		shareDBModel := model2.SharesDBModel{}
		shareDBModel.Anonymous = false
		shareDBModel.Path = v.Path
		shareDBModel.Name = filepath.Base(v.Path)
		if err := service.MyService.Shares().CreateShare(shareDBModel); err != nil {
			logger.Error("failed to save samba share", zap.Error(err), zap.String("path", v.Path))
			return ctx.JSON(common_err.SERVICE_ERROR, model.Result{Success: common_err.SERVICE_ERROR, Message: common_err.GetMsg(common_err.SERVICE_ERROR), Data: err.Error()})
		}
	}

	return ctx.JSON(common_err.SUCCESS, model.Result{Success: common_err.SUCCESS, Message: common_err.GetMsg(common_err.SUCCESS), Data: shares})
}

// GetSambaCredentials returns the account to use when connecting to shares.
func GetSambaCredentials(ctx echo.Context) error {
	creds, err := service.MyService.Shares().SambaCredentials()
	if err != nil {
		return ctx.JSON(common_err.SERVICE_ERROR, model.Result{Success: common_err.SERVICE_ERROR, Message: err.Error()})
	}
	return ctx.JSON(common_err.SUCCESS, model.Result{Success: common_err.SUCCESS, Message: common_err.GetMsg(common_err.SUCCESS), Data: creds})
}

// PutSambaCredentials sets the share account password. An empty password
// generates a new random one.
func PutSambaCredentials(ctx echo.Context) error {
	body := struct {
		Password string `json:"password"`
	}{}
	if err := ctx.Bind(&body); err != nil {
		return ctx.JSON(common_err.CLIENT_ERROR, model.Result{Success: common_err.INVALID_PARAMS, Message: common_err.GetMsg(common_err.INVALID_PARAMS)})
	}
	creds, err := service.MyService.Shares().SetSambaPassword(body.Password)
	if err != nil {
		if errors.Is(err, sambashare.ErrBadPassword) {
			return ctx.JSON(common_err.CLIENT_ERROR, model.Result{Success: common_err.INVALID_PARAMS, Message: err.Error()})
		}
		return ctx.JSON(common_err.SERVICE_ERROR, model.Result{Success: common_err.SERVICE_ERROR, Message: err.Error()})
	}
	return ctx.JSON(common_err.SUCCESS, model.Result{Success: common_err.SUCCESS, Message: common_err.GetMsg(common_err.SUCCESS), Data: creds})
}

func DeleteSambaShares(ctx echo.Context) error {
	id := ctx.Param("id")
	if id == "" {
		return ctx.JSON(common_err.CLIENT_ERROR, model.Result{Success: common_err.INSUFFICIENT_PERMISSIONS, Message: common_err.GetMsg(common_err.INSUFFICIENT_PERMISSIONS)})
	}
	for _, share := range service.MyService.Shares().GetSharesList() {
		if strconv.Itoa(int(share.ID)) == id {
			platform.SetAuditTarget(ctx.Request(), share.Path)
		}
	}
	if err := service.MyService.Shares().DeleteShare(id); err != nil {
		logger.Error("failed to delete samba share", zap.Error(err), zap.String("id", id))
		return ctx.JSON(common_err.SERVICE_ERROR, model.Result{Success: common_err.SERVICE_ERROR, Message: common_err.GetMsg(common_err.SERVICE_ERROR), Data: err.Error()})
	}
	return ctx.JSON(common_err.SUCCESS, model.Result{Success: common_err.SUCCESS, Message: common_err.GetMsg(common_err.SUCCESS), Data: id})
}

// client
func GetSambaConnectionsList(ctx echo.Context) error {
	connections := service.MyService.Connections().GetConnectionsList()
	connectionList := []model.Connections{}
	for _, v := range connections {
		connectionList = append(connectionList, model.Connections{
			ID:         v.ID,
			Username:   v.Username,
			Port:       v.Port,
			Host:       v.Host,
			MountPoint: v.MountPoint,
			Shares:     service.MyService.Connections().MountedShares(v.Host),
		})
	}
	return ctx.JSON(common_err.SUCCESS, model.Result{Success: common_err.SUCCESS, Message: common_err.GetMsg(common_err.SUCCESS), Data: connectionList})
}

func PostSambaConnectionsCreate(ctx echo.Context) error {
	connection := model.Connections{}
	ctx.Bind(&connection)
	if connection.Port == "" {
		connection.Port = "445"
	}
	if connection.Username == "" || connection.Host == "" {
		return ctx.JSON(common_err.CLIENT_ERROR, model.Result{Success: common_err.CHARACTER_LIMIT, Message: common_err.GetMsg(common_err.CHARACTER_LIMIT)})
	}

	connection.Host = strings.Split(connection.Host, "/")[0]
	// The host becomes /mnt/<host> and the shares /mnt/<host>/<share>, all
	// mounted as root and again at every boot, so reject anything that
	// could point elsewhere (#22).
	if _, err := samba.HostDir(connection.Host); err != nil {
		return ctx.JSON(common_err.CLIENT_ERROR, model.Result{Success: common_err.INVALID_PARAMS, Message: err.Error()})
	}
	if err := samba.ValidatePort(connection.Port); err != nil {
		return ctx.JSON(common_err.CLIENT_ERROR, model.Result{Success: common_err.INVALID_PARAMS, Message: err.Error()})
	}
	if _, err := samba.MountOptions(connection.Username, connection.Password); err != nil {
		return ctx.JSON(common_err.CLIENT_ERROR, model.Result{Success: common_err.INVALID_PARAMS, Message: err.Error()})
	}
	ConnectionsMu.Lock()
	defer ConnectionsMu.Unlock()
	// check is exists
	connections := service.MyService.Connections().GetConnectionByHost(connection.Host)
	if len(connections) > 0 {
		return ctx.JSON(common_err.SERVICE_ERROR, model.Result{Success: common_err.Record_ALREADY_EXIST, Message: common_err.GetMsg(common_err.Record_ALREADY_EXIST), Data: common_err.GetMsg(common_err.Record_ALREADY_EXIST)})
	}
	connectionDBModel := model2.ConnectionsDBModel{
		Username: connection.Username,
		Password: connection.Password,
		Host:     connection.Host,
		Port:     connection.Port,
	}
	if err := service.MyService.Connections().Connect(&connectionDBModel); err != nil {
		return connectionFailed(ctx, connectionDBModel, err)
	}

	if err := service.MyService.Connections().CreateConnection(&connectionDBModel); err != nil {
		logger.Error("failed to save samba connection", zap.Error(err))
		_ = service.MyService.Connections().Disconnect(connection.Host)
		return ctx.JSON(common_err.SERVICE_ERROR, model.Result{Success: common_err.SERVICE_ERROR, Message: common_err.GetMsg(common_err.SERVICE_ERROR), Data: err.Error()})
	}

	return ctx.JSON(common_err.SUCCESS, model.Result{Success: common_err.SUCCESS, Message: common_err.GetMsg(common_err.SUCCESS), Data: connectionResult(connectionDBModel)})
}

// ConnectionsMu keeps two requests, or a request and the start of the NAS, from
// mounting and unmounting the same shares at the same time.
var ConnectionsMu sync.Mutex

// connectionResult is a connection as the interface gets it: no password.
func connectionResult(connection model2.ConnectionsDBModel) model.Connections {
	return model.Connections{
		ID:         connection.ID,
		Username:   connection.Username,
		Host:       connection.Host,
		Port:       connection.Port,
		MountPoint: connection.MountPoint,
		Shares:     service.MyService.Connections().MountedShares(connection.Host),
	}
}

func connectionFailed(ctx echo.Context, connection model2.ConnectionsDBModel, err error) error {
	logger.Error("failed to connect to SMB shares", append(service.ConnectionLogFields(connection), zap.Error(err))...)
	return ctx.JSON(http.StatusBadGateway, model.Result{Success: common_err.SERVICE_ERROR, Message: samba.Explanation(err)})
}

// PostSambaConnectionsConnect mounts the shares of a saved connection again,
// for example after the other computer was off when the NAS started.
func PostSambaConnectionsConnect(ctx echo.Context) error {
	ConnectionsMu.Lock()
	defer ConnectionsMu.Unlock()
	connection := service.MyService.Connections().GetConnectionByID(ctx.Param("id"))
	platform.SetAuditTarget(ctx.Request(), connection.Host)
	if connection.ID == 0 {
		return ctx.JSON(common_err.CLIENT_ERROR, model.Result{Success: common_err.Record_NOT_EXIST, Message: common_err.GetMsg(common_err.Record_NOT_EXIST)})
	}
	if err := service.MyService.Connections().Connect(&connection); err != nil {
		return connectionFailed(ctx, connection, err)
	}
	if err := service.MyService.Connections().UpdateConnection(&connection); err != nil {
		logger.Error("failed to save samba connection", append(service.ConnectionLogFields(connection), zap.Error(err))...)
	}
	return ctx.JSON(common_err.SUCCESS, model.Result{Success: common_err.SUCCESS, Message: common_err.GetMsg(common_err.SUCCESS), Data: connectionResult(connection)})
}

func DeleteSambaConnections(ctx echo.Context) error {
	ConnectionsMu.Lock()
	defer ConnectionsMu.Unlock()
	id := ctx.Param("id")
	connection := service.MyService.Connections().GetConnectionByID(id)
	platform.SetAuditTarget(ctx.Request(), connection.Host)
	if connection.Username == "" {
		return ctx.JSON(common_err.CLIENT_ERROR, model.Result{Success: common_err.Record_NOT_EXIST, Message: common_err.GetMsg(common_err.Record_NOT_EXIST)})
	}
	// A connection saved before host names were checked (#22) can't be
	// unmounted safely; just forget it.
	if _, err := samba.HostDir(connection.Host); err == nil {
		if err := service.MyService.Connections().Disconnect(connection.Host); err != nil {
			logger.Error("failed to unmount SMB shares", append(service.ConnectionLogFields(connection), zap.Error(err))...)
			return ctx.JSON(common_err.SERVICE_ERROR, model.Result{Success: common_err.SERVICE_ERROR, Message: common_err.GetMsg(common_err.SERVICE_ERROR), Data: err.Error()})
		}
	}
	if err := service.MyService.Connections().DeleteConnection(id); err != nil {
		logger.Error("failed to delete samba connection", zap.Error(err), zap.String("id", id))
		return ctx.JSON(common_err.SERVICE_ERROR, model.Result{Success: common_err.SERVICE_ERROR, Message: common_err.GetMsg(common_err.SERVICE_ERROR), Data: err.Error()})
	}
	return ctx.JSON(common_err.SUCCESS, model.Result{Success: common_err.SUCCESS, Message: common_err.GetMsg(common_err.SUCCESS), Data: id})
}
