package v2

import (
	"net/http"

	"github.com/iampmpksamy/6dainas-os/services/app-management/codegen"
	"github.com/iampmpksamy/6dainas-os/services/app-management/pkg/docker"
	"github.com/iampmpksamy/6dainas-os/common/utils"
	"github.com/labstack/echo/v4"
)

func (a *AppManagement) Info(ctx echo.Context) error {
	architecture, err := docker.CurrentArchitecture()
	if err != nil {
		return ctx.JSON(http.StatusInternalServerError, codegen.ResponseInternalServerError{
			Message: utils.Ptr(err.Error()),
		})
	}

	return ctx.JSON(http.StatusOK, codegen.InfoOK{
		Architecture: utils.Ptr(architecture),
	})
}
