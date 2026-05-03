package v1

import (
	"net/http"
	"strconv"

	"github.com/iampmpksamy/6dainas-os/common/utils/common_err"
	"github.com/iampmpksamy/6dainas-os/services/user-service/model"
	"github.com/iampmpksamy/6dainas-os/services/user-service/service"
	model2 "github.com/iampmpksamy/6dainas-os/services/user-service/service/model"
	"github.com/labstack/echo/v4"
)

// PostUserOnboarding saves onboarding data and marks the user as onboarded.
func PostUserOnboarding(ctx echo.Context) error {
	userIDStr := ctx.Request().Header.Get("user_id")
	userID, err := strconv.Atoi(userIDStr)
	if err != nil || userID == 0 {
		return ctx.JSON(http.StatusUnauthorized,
			model.Result{Success: common_err.VERIFICATION_FAILURE, Message: common_err.GetMsg(common_err.VERIFICATION_FAILURE)})
	}

	var req struct {
		Name       string `json:"name"`
		Email      string `json:"email"`
		Profession string `json:"profession"`
		Experience string `json:"experience"`
		Source     string `json:"source"`
		Usage      string `json:"usage"`
		Payment    string `json:"payment"`
		Feature    string `json:"feature"`
	}
	if err := ctx.Bind(&req); err != nil {
		return ctx.JSON(http.StatusBadRequest,
			model.Result{Success: common_err.INVALID_PARAMS, Message: common_err.GetMsg(common_err.INVALID_PARAMS)})
	}
	if len(req.Name) == 0 || len(req.Email) == 0 {
		return ctx.JSON(http.StatusBadRequest,
			model.Result{Success: common_err.INVALID_PARAMS, Message: "name and email are required"})
	}

	onboarding := model2.OnboardingDBModel{
		UserID:     userID,
		Name:       req.Name,
		Email:      req.Email,
		Profession: req.Profession,
		Experience: req.Experience,
		Source:     req.Source,
		Usage:      req.Usage,
		Payment:    req.Payment,
		Feature:    req.Feature,
	}
	service.MyService.User().SaveOnboarding(onboarding)
	service.MyService.User().SetOnboardingCompleted(userID)

	return ctx.JSON(http.StatusOK,
		model.Result{Success: common_err.SUCCESS, Message: common_err.GetMsg(common_err.SUCCESS)})
}
