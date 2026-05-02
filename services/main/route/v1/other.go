package v1

import (
	"net/http"
	"fmt"

	"github.com/iampmpksamy/6dainas-os/services/main/model"
	"github.com/iampmpksamy/6dainas-os/services/main/pkg/utils/common_err"
	"github.com/iampmpksamy/6dainas-os/services/main/service"
	"github.com/labstack/echo/v4"
)

func GetSearchResult(ctx echo.Context) error {
	json := make(map[string]string)
	ctx.Bind(&json)
	url := json["url"]

	if url == "" {
		return ctx.JSON(common_err.CLIENT_ERROR, model.Result{Success: common_err.INVALID_PARAMS, Message: common_err.GetMsg(common_err.INVALID_PARAMS), Data: "key is empty"})
	}
	// data, err := service.MyService.Other().Search(key)
	data, err := service.MyService.Other().AgentSearch(url)
	if err != nil {
		fmt.Println(err)
		return ctx.JSON(common_err.SERVICE_ERROR, model.Result{Success: common_err.SERVICE_ERROR, Message: common_err.GetMsg(common_err.SERVICE_ERROR), Data: err.Error()})
	}

	return ctx.JSON(http.StatusOK, model.Result{Success: common_err.SUCCESS, Message: common_err.GetMsg(common_err.SUCCESS), Data: data})
}
