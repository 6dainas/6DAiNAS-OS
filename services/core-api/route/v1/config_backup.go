package v1

import (
	"errors"
	"net/http"
	"path/filepath"

	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"github.com/IceWhaleTech/CasaOS/configbackup"
	"github.com/IceWhaleTech/CasaOS/model"
	"github.com/IceWhaleTech/CasaOS/pkg/utils/common_err"
	"github.com/labstack/echo/v4"
	"go.uber.org/zap"
)

// RegisterConfigBackup adds the configuration backup API (#199) to a group
// that already checks the token and the role. An archive holds password
// hashes and app secrets, and a restore replaces the accounts: admins only.
func RegisterConfigBackup(group *echo.Group, backups *configbackup.Manager) {
	group.GET("", func(ctx echo.Context) error {
		overview, err := backups.Overview()
		if err != nil {
			return configBackupError(ctx, err)
		}
		return configBackupOK(ctx, http.StatusOK, overview)
	})
	group.POST("", func(ctx echo.Context) error {
		if err := backups.StartBackup(); err != nil {
			return configBackupError(ctx, err)
		}
		return configBackupOK(ctx, http.StatusAccepted, nil)
	})
	group.PUT("/settings", func(ctx echo.Context) error {
		var settings configbackup.Settings
		if err := ctx.Bind(&settings); err != nil {
			return configBackupFailed(ctx, http.StatusBadRequest, "The settings are not valid.")
		}
		if err := backups.SaveSettings(settings); err != nil {
			return configBackupError(ctx, err)
		}
		return configBackupOK(ctx, http.StatusOK, nil)
	})
	group.GET("/archive", func(ctx echo.Context) error {
		path, err := backups.Archive(ctx.QueryParam("id"))
		if err != nil {
			return configBackupError(ctx, err)
		}
		ctx.Response().Header().Set(echo.HeaderCacheControl, "private, no-store")
		ctx.Response().Header().Set(echo.HeaderContentType, "application/gzip")
		return ctx.Attachment(path, filepath.Base(path))
	})
	group.POST("/upload", func(ctx echo.Context) error {
		header, err := ctx.FormFile("file")
		if err != nil {
			return configBackupFailed(ctx, http.StatusBadRequest, "The request has no file.")
		}
		file, err := header.Open()
		if err != nil {
			return configBackupError(ctx, err)
		}
		defer file.Close()
		if err := backups.Upload(file); err != nil {
			return configBackupError(ctx, err)
		}
		return configBackupOK(ctx, http.StatusOK, nil)
	})
	group.POST("/restore", func(ctx echo.Context) error {
		var request struct {
			ID string `json:"id"`
		}
		if err := ctx.Bind(&request); err != nil {
			return configBackupFailed(ctx, http.StatusBadRequest, "The request is not valid.")
		}
		if err := backups.StartRestore(request.ID); err != nil {
			return configBackupError(ctx, err)
		}
		return configBackupOK(ctx, http.StatusAccepted, nil)
	})
}

func configBackupOK(ctx echo.Context, status int, data any) error {
	return ctx.JSON(status, model.Result{Success: common_err.SUCCESS, Message: common_err.GetMsg(common_err.SUCCESS), Data: data})
}

func configBackupFailed(ctx echo.Context, status int, message string) error {
	return ctx.JSON(status, model.Result{Success: status, Message: message})
}

func configBackupError(ctx echo.Context, err error) error {
	switch {
	case errors.Is(err, configbackup.ErrBusy):
		return configBackupFailed(ctx, http.StatusConflict, "A backup or restore is already running.")
	case errors.Is(err, configbackup.ErrNotFound):
		return configBackupFailed(ctx, http.StatusNotFound, "This backup does not exist any more.")
	case errors.Is(err, configbackup.ErrDestination):
		return configBackupFailed(ctx, http.StatusBadRequest, "That disk is not connected to this NAS.")
	case errors.Is(err, configbackup.ErrKeep):
		return configBackupFailed(ctx, http.StatusBadRequest, "Keep between 1 and 365 backups.")
	case errors.Is(err, configbackup.ErrNotABackup):
		return configBackupFailed(ctx, http.StatusBadRequest, "This file is not a backup. Choose a .tar.gz file that was downloaded from 6DAiNAS-OS.")
	}
	logger.Error("configuration backup request failed", zap.Error(err))
	return configBackupFailed(ctx, http.StatusInternalServerError, "The NAS could not do that. The core service log has the details.")
}
