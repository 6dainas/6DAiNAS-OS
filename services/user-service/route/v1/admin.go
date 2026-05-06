package v1

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/iampmpksamy/6dainas-os/common/utils/common_err"
	"github.com/iampmpksamy/6dainas-os/services/user-service/model"
	"github.com/iampmpksamy/6dainas-os/services/user-service/pkg/config"
	"github.com/iampmpksamy/6dainas-os/services/user-service/pkg/utils/encryption"
	"github.com/iampmpksamy/6dainas-os/services/user-service/pkg/utils/file"
	model2 "github.com/iampmpksamy/6dainas-os/services/user-service/service/model"
	"github.com/iampmpksamy/6dainas-os/services/user-service/service"
	"github.com/labstack/echo/v4"
)

var validRoles = map[string]bool{"ADMIN": true, "USER": true, "VIEWER": true}

// PostAdminCreateUser creates a new user. ADMIN only.
func PostAdminCreateUser(ctx echo.Context) error {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Role     string `json:"role"`
	}
	if err := ctx.Bind(&req); err != nil {
		return ctx.JSON(http.StatusBadRequest,
			model.Result{Success: common_err.INVALID_PARAMS, Message: common_err.GetMsg(common_err.INVALID_PARAMS)})
	}

	if len(req.Username) == 0 || len(req.Password) == 0 {
		return ctx.JSON(http.StatusBadRequest,
			model.Result{Success: common_err.INVALID_PARAMS, Message: common_err.GetMsg(common_err.INVALID_PARAMS)})
	}
	if len(req.Password) < 6 {
		return ctx.JSON(http.StatusBadRequest,
			model.Result{Success: common_err.PWD_IS_TOO_SIMPLE, Message: common_err.GetMsg(common_err.PWD_IS_TOO_SIMPLE)})
	}

	role := strings.ToUpper(req.Role)
	if role == "" {
		role = "USER"
	}
	if !validRoles[role] {
		return ctx.JSON(http.StatusBadRequest,
			model.Result{Success: common_err.INVALID_PARAMS, Message: "role must be ADMIN, USER, or VIEWER"})
	}

	existing := service.MyService.User().GetUserInfoByUserName(req.Username)
	if existing.Id > 0 {
		return ctx.JSON(http.StatusConflict,
			model.Result{Success: common_err.USER_EXIST, Message: common_err.GetMsg(common_err.USER_EXIST)})
	}

	hashedPwd, err := encryption.HashPassword(req.Password)
	if err != nil {
		return ctx.JSON(http.StatusInternalServerError,
			model.Result{Success: common_err.SERVICE_ERROR, Message: "failed to hash password"})
	}
	user := model2.UserDBModel{
		Username: req.Username,
		Password: hashedPwd,
		Role:     role,
	}
	created := service.MyService.User().CreateUser(user)
	if created.Id == 0 {
		return ctx.JSON(http.StatusInternalServerError,
			model.Result{Success: common_err.SERVICE_ERROR, Message: common_err.GetMsg(common_err.SERVICE_ERROR)})
	}
	file.MkDir(config.AppInfo.UserDataPath + "/" + strconv.Itoa(created.Id))
	created.Password = ""
	return ctx.JSON(http.StatusOK,
		model.Result{Success: common_err.SUCCESS, Message: common_err.GetMsg(common_err.SUCCESS), Data: created})
}
