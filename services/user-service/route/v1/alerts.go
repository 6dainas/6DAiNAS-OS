package v1

import (
	"errors"
	"net/http"

	"github.com/IceWhaleTech/CasaOS-Common/utils/common_err"
	"github.com/IceWhaleTech/CasaOS-UserService/model"
	"github.com/IceWhaleTech/CasaOS-UserService/service/alerts"
	"github.com/labstack/echo/v4"
)

// Alerts sends alerts by webhook and email (#197). Set by main before the
// router starts.
var Alerts *alerts.Notifier

type alertSettingsView struct {
	alerts.Settings
	// The password itself is never returned.
	EmailPasswordSet bool                             `json:"email_password_set"`
	Status           map[alerts.Channel]alerts.Status `json:"status"`
}

func alertSettings(ctx echo.Context) error {
	settings, passwordSet := Alerts.Settings()
	return ctx.JSON(http.StatusOK, model.Result{
		Success: common_err.SUCCESS,
		Message: common_err.GetMsg(common_err.SUCCESS),
		Data:    alertSettingsView{Settings: settings, EmailPasswordSet: passwordSet, Status: Alerts.Status()},
	})
}

// GetAlertSettings returns where alerts are sent and how that went last.
func GetAlertSettings(ctx echo.Context) error { return alertSettings(ctx) }

// PutAlertSettings replaces the settings. An empty email password keeps the
// saved one.
func PutAlertSettings(ctx echo.Context) error {
	var settings alerts.Settings
	if err := ctx.Bind(&settings); err != nil {
		return alertError(ctx, http.StatusBadRequest, errors.New(common_err.GetMsg(common_err.INVALID_PARAMS)))
	}
	if err := Alerts.Update(settings); errors.Is(err, alerts.ErrNotSaved) {
		return alertError(ctx, http.StatusInternalServerError, err)
	} else if err != nil {
		return alertError(ctx, http.StatusBadRequest, err)
	}
	return alertSettings(ctx)
}

// PostAlertTest sends a test message through one channel, using the saved
// settings, and answers once it is delivered or has failed.
func PostAlertTest(ctx echo.Context) error {
	channel := alerts.Channel(ctx.Param("channel"))
	if channel != alerts.ChannelWebhook && channel != alerts.ChannelEmail {
		return alertError(ctx, http.StatusNotFound, errors.New("unknown channel"))
	}
	if err := Alerts.SendTest(ctx.Request().Context(), channel); err != nil {
		return alertError(ctx, http.StatusUnprocessableEntity, err)
	}
	return alertSettings(ctx)
}

func alertError(ctx echo.Context, status int, err error) error {
	return ctx.JSON(status, model.Result{Success: status, Message: err.Error()})
}
