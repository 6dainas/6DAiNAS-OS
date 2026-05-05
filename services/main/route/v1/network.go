package v1

import (
	"net/http"

	"github.com/iampmpksamy/6dainas-os/services/main/model"
	"github.com/iampmpksamy/6dainas-os/services/main/pkg/utils/common_err"
	"github.com/iampmpksamy/6dainas-os/services/main/service"
	"github.com/labstack/echo/v4"
)

func GetNetworkStatus(ctx echo.Context) error {
	var rx, tx uint64
	for _, iface := range service.MyService.System().GetNetInfo() {
		rx += iface.BytesRecv
		tx += iface.BytesSent
	}
	data := map[string]interface{}{
		"rx": rx,
		"tx": tx,
	}
	return ctx.JSON(http.StatusOK, model.Result{Success: common_err.SUCCESS, Message: common_err.GetMsg(common_err.SUCCESS), Data: data})
}
