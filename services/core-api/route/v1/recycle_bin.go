package v1

import (
	"errors"
	"net/http"

	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"github.com/IceWhaleTech/CasaOS/model"
	"github.com/IceWhaleTech/CasaOS/pkg/recyclebin"
	"github.com/IceWhaleTech/CasaOS/pkg/sambashare"
	"github.com/IceWhaleTech/CasaOS/pkg/utils/common_err"
	"github.com/IceWhaleTech/CasaOS/service"
	"github.com/labstack/echo/v4"
	"go.uber.org/zap"
)

// recycleBinLimit is the most files one answer lists or one request names.
const recycleBinLimit = 1000

type recycleBinListing struct {
	recyclebin.Listing
	// Available is false when Samba's recycle module is missing, so nothing
	// new reaches the bin.
	Available bool `json:"available"`
	// Incomplete is true when a shared folder's bin couldn't be read.
	Incomplete bool `json:"incomplete"`
}

type recycleBinRequest struct {
	Items []recyclebin.Ref `json:"items"`
	// All and Confirmation are for deleting only.
	All          bool   `json:"all"`
	Confirmation string `json:"confirmation"`
}

func recycleBinOK(ctx echo.Context, data any) error {
	return ctx.JSON(http.StatusOK, model.Result{Success: common_err.SUCCESS, Message: common_err.GetMsg(common_err.SUCCESS), Data: data})
}

// GetRecycleBin lists the files deleted over the network from shared folders,
// last deleted first.
func GetRecycleBin(ctx echo.Context) error {
	listing, err := service.RecycleBin().List(recycleBinLimit)
	if err != nil {
		logger.Error("failed to read part of the recycle bin", zap.Error(err))
	}
	return recycleBinOK(ctx, recycleBinListing{Listing: listing, Available: sambashare.RecycleAvailable(), Incomplete: err != nil})
}

// PutRecycleBinSettings sets how many days deleted files are kept; 0 keeps
// them until the bin is emptied.
func PutRecycleBinSettings(ctx echo.Context) error {
	request := struct {
		RetentionDays *int `json:"retention_days"`
	}{}
	if err := ctx.Bind(&request); err != nil || request.RetentionDays == nil {
		return fileManagerError(ctx, http.StatusBadRequest, recyclebin.ErrBadRetention)
	}
	if err := service.RecycleBin().SetRetention(*request.RetentionDays); err != nil {
		if errors.Is(err, recyclebin.ErrBadRetention) {
			return fileManagerError(ctx, http.StatusBadRequest, err)
		}
		return fileManagerError(ctx, http.StatusInternalServerError, err)
	}
	return recycleBinOK(ctx, nil)
}

// PostRecycleBinRestore moves files back to where they were deleted. The
// answer has one result per file: some can fail while others are restored.
func PostRecycleBinRestore(ctx echo.Context) error {
	request := recycleBinRequest{}
	if err := ctx.Bind(&request); err != nil || len(request.Items) == 0 || len(request.Items) > recycleBinLimit {
		return fileManagerError(ctx, http.StatusBadRequest, errors.New("invalid restore request"))
	}
	results, err := service.RecycleBin().Restore(request.Items)
	if err != nil {
		return fileManagerError(ctx, http.StatusInternalServerError, err)
	}
	return recycleBinOK(ctx, results)
}

// PostRecycleBinDelete removes the named files, or with "all" every file, from
// the bin for good.
func PostRecycleBinDelete(ctx echo.Context) error {
	request := recycleBinRequest{}
	if err := ctx.Bind(&request); err != nil || request.Confirmation != fileManagerDeletePhrase ||
		request.All == (len(request.Items) > 0) || len(request.Items) > recycleBinLimit {
		return fileManagerError(ctx, http.StatusBadRequest, errors.New("permanent deletion requires the exact confirmation phrase"))
	}
	if request.All {
		removed, err := service.RecycleBin().Empty()
		if err != nil {
			logger.Error("failed to empty the recycle bin", zap.Int("removed", removed), zap.Error(err))
			return fileManagerError(ctx, http.StatusInternalServerError, errors.New("some files could not be deleted"))
		}
		return recycleBinOK(ctx, []recyclebin.Result{})
	}
	results, err := service.RecycleBin().Delete(request.Items)
	if err != nil {
		return fileManagerError(ctx, http.StatusInternalServerError, err)
	}
	return recycleBinOK(ctx, results)
}
