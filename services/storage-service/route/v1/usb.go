package v1

import (
	"errors"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"github.com/IceWhaleTech/CasaOS-Common/model"
	"github.com/IceWhaleTech/CasaOS-Common/utils/common_err"
	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	model1 "github.com/IceWhaleTech/CasaOS-LocalStorage/model"
	"github.com/IceWhaleTech/CasaOS-LocalStorage/pkg/config"
	"github.com/IceWhaleTech/CasaOS-LocalStorage/service"
	"github.com/labstack/echo/v4"
	"go.uber.org/zap"
)

const messagePathSysUSB = "sys_usb"

// @Summary Turn off usb auto-mount
// @Produce  application/json
// @Accept application/json
// @Tags sys
// @Security ApiKeyAuth
// @Success 200 {string} string "ok"
// @Router /sys/usb/off [put]
func PutSystemUSBAutoMount(ctx echo.Context) error {
	js := make(map[string]string)
	if err := ctx.Bind(&js); err != nil {
		return ctx.JSON(http.StatusBadRequest, model.Result{Success: common_err.INVALID_PARAMS, Message: err.Error()})
	}

	status := js["state"]
	if status == "on" {
		service.MyService.USB().UpdateUSBAutoMount("True")
		service.MyService.USB().ExecUSBAutoMountShell("True")
	} else {
		service.MyService.USB().UpdateUSBAutoMount("False")
		service.MyService.USB().ExecUSBAutoMountShell("False")
	}

	go func() {
		message := map[string]interface{}{
			"data": service.MyService.Disk().GetUSBDriveStatusList(),
		}

		if err := service.MyService.Notify().SendNotify(messagePathSysUSB, message); err != nil {
			logger.Error("failed to send notify", zap.Any("message", message), zap.Error(err))
		}
	}()

	return ctx.JSON(common_err.SUCCESS,
		model.Result{
			Success: common_err.SUCCESS,
			Message: common_err.GetMsg(common_err.SUCCESS),
		})
}

// @Summary Turn off usb auto-mount
// @Produce  application/json
// @Accept application/json
// @Tags sys
// @Security ApiKeyAuth
// @Success 200 {string} string "ok"
// @Router /sys/usb [get]
func GetSystemUSBAutoMount(ctx echo.Context) error {
	state := "True"
	if strings.ToLower(config.ServerInfo.USBAutoMount) != "true" {
		state = "False"
	}

	go func() {
		message := map[string]interface{}{
			"data": service.MyService.Disk().GetUSBDriveStatusList(),
		}

		if err := service.MyService.Notify().SendNotify(messagePathSysUSB, message); err != nil {
			logger.Error("failed to send notify", zap.Any("message", message), zap.Error(err))
		}
	}()

	return ctx.JSON(common_err.SUCCESS,
		model.Result{
			Success: common_err.SUCCESS,
			Message: common_err.GetMsg(common_err.SUCCESS),
			Data:    state,
		})
}

func GetDisksUSBList(ctx echo.Context) error {
	list := service.MyService.Disk().LSBLK(false)
	data := []model1.USBDriveStatus{}
	for _, v := range list {
		if v.Tran == "usb" {
			temp := model1.USBDriveStatus{}
			temp.Model = v.Model
			temp.Path = v.Path
			temp.Name = v.Label
			if temp.Name == "" {
				temp.Name = v.Name
			}
			temp.Size = v.Size
			children := []model1.USBChildren{}
			// A drive without partitions carries the file system itself.
			for _, child := range append([]model1.LSBLKModel{v}, v.Children...) {
				if len(child.MountPoint) > 0 {
					tempChildren := model1.USBChildren{}
					tempChildren.MountPoint = child.MountPoint
					tempChildren.Size, _ = strconv.ParseUint(child.FSSize.String(), 10, 64)
					tempChildren.Avail, _ = strconv.ParseUint(child.FSAvail.String(), 10, 64)
					tempChildren.Name = child.Label
					if len(tempChildren.Name) == 0 {
						tempChildren.Name = filepath.Base(child.MountPoint)
					}
					children = append(children, tempChildren)
					temp.Avail += tempChildren.Avail
				}
			}

			temp.Children = children
			data = append(data, temp)
		}
	}
	return ctx.JSON(common_err.SUCCESS, model.Result{Success: common_err.SUCCESS, Message: common_err.GetMsg(common_err.SUCCESS), Data: data})
}

// DeleteDiskUSB ejects a USB drive: it unmounts every file system on it and
// powers it down, so that it can be unplugged (#221). The drive is named by
// "path" (/dev/sdb) or by the "mount_point" of one of its file systems.
func DeleteDiskUSB(ctx echo.Context) error {
	js := make(map[string]string)
	if err := ctx.Bind(&js); err != nil {
		return ctx.JSON(http.StatusBadRequest, model.Result{Success: common_err.INVALID_PARAMS, Message: common_err.GetMsg(common_err.INVALID_PARAMS), Data: err.Error()})
	}
	path := js["path"]
	if path == "" && js["mount_point"] != "" {
		path = usbDiskMountedAt(service.MyService.Disk().LSBLK(false), js["mount_point"])
	}
	if path == "" {
		return ctx.JSON(http.StatusBadRequest, model.Result{Success: common_err.INVALID_PARAMS, Message: service.ErrNotUSBDrive.Error()})
	}

	platform.SetAuditTarget(ctx.Request(), path)

	unlock, ok := diskLocks.tryLock(path)
	if !ok {
		return ctx.JSON(http.StatusConflict, model.Result{Success: common_err.DISK_BUSYING, Message: common_err.GetMsg(common_err.DISK_BUSYING)})
	}
	defer unlock()

	err := service.MyService.Disk().EjectUSB(path)
	// Also after a failure: some of its file systems may be unmounted by now.
	service.MyService.Disk().RemoveLSBLKCache()
	switch {
	case err == nil:
		return ctx.JSON(common_err.SUCCESS, model.Result{Success: common_err.SUCCESS, Message: common_err.GetMsg(common_err.SUCCESS), Data: path})
	case errors.Is(err, service.ErrNotUSBDrive):
		return ctx.JSON(http.StatusBadRequest, model.Result{Success: common_err.INVALID_PARAMS, Message: err.Error()})
	case errors.Is(err, service.ErrUSBDriveBusy), errors.Is(err, service.ErrUSBDriveInPool), errors.Is(err, service.ErrUSBDriveOfSystem):
		return ctx.JSON(http.StatusConflict, model.Result{Success: common_err.DISK_BUSYING, Message: err.Error()})
	default:
		logger.Error("failed to eject USB drive", zap.Error(err), zap.String("path", path))
		return ctx.JSON(http.StatusInternalServerError, model.Result{Success: common_err.SERVICE_ERROR, Message: err.Error()})
	}
}

// usbDiskMountedAt returns the path of the USB disk that has a file system
// mounted at mountPoint, or "".
func usbDiskMountedAt(disks []model1.LSBLKModel, mountPoint string) string {
	for _, disk := range disks {
		if disk.Tran != "usb" {
			continue
		}
		if service.WalkDisk(disk, 5, func(blk model1.LSBLKModel) bool { return blk.MountPoint == mountPoint }) != nil {
			return disk.Path
		}
	}
	return ""
}
