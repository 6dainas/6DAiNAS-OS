package v1

import (
	"strings"

	"github.com/IceWhaleTech/CasaOS-Common/utils/common_err"
	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"github.com/IceWhaleTech/CasaOS/drivers/dropbox"
	"github.com/IceWhaleTech/CasaOS/drivers/google_drive"
	"github.com/IceWhaleTech/CasaOS/drivers/onedrive"
	"github.com/IceWhaleTech/CasaOS/model"
	"github.com/IceWhaleTech/CasaOS/pkg/oauthstate"
	"github.com/labstack/echo/v4"
	"go.uber.org/zap"
)

// Recover types: the driver names used in /v1/recover/<type>/<state>.
const (
	recoverGoogleDrive = "GoogleDrive"
	recoverDropbox     = "Dropbox"
	recoverOnedrive    = "Onedrive"
)

// withOAuthState adds state to the callback address inside an auth URL's
// state parameter. The OAuth relay redirects to "<state parameter>/?code=…",
// so "…%2Fv1%2Frecover%2FGoogleDrive" becomes
// "…%2Fv1%2Frecover%2FGoogleDrive%2F<state>" and the callback receives the
// state as a path segment (#21).
func withOAuthState(authURL, recoverType, state string) (string, bool) {
	marker := "%2Fv1%2Frecover%2F" + recoverType
	i := strings.Index(authURL, marker)
	if i < 0 {
		return "", false
	}
	end := i + len(marker)
	if end < len(authURL) && authURL[end] != '&' {
		return "", false
	}
	return authURL[:end] + "%2F" + state + authURL[end:], true
}

func ListDriverInfo(ctx echo.Context) error {
	userID := ctx.Request().Header.Get("user_id")
	authURL := func(base, recoverType string) string {
		state, err := oauthstate.Default.Issue(recoverType, userID)
		if err != nil {
			logger.Error("failed to issue OAuth state", zap.Error(err))
			return ""
		}
		u, ok := withOAuthState(base, recoverType, state)
		if !ok {
			logger.Error("auth URL has no callback to bind the OAuth state to", zap.String("driver", recoverType))
			return ""
		}
		return u
	}

	list := []model.Drive{}

	// Only providers this build can sign in to. Without our own app
	// credentials and relay the link leads to a provider error page (#21).
	if google_drive.Configured() {
		google := google_drive.GetConfig()
		list = append(list, model.Drive{
			Name:    "Google Drive",
			Icon:    google.Icon,
			AuthUrl: authURL(google.AuthUrl, recoverGoogleDrive),
		})
	}
	if dropbox.Configured() {
		dp := dropbox.GetConfig()
		list = append(list, model.Drive{
			Name:    "Dropbox",
			Icon:    dp.Icon,
			AuthUrl: authURL(dp.AuthUrl, recoverDropbox),
		})
	}
	if onedrive.Configured() {
		od := onedrive.GetConfig()
		list = append(list, model.Drive{
			Name:    "OneDrive",
			Icon:    od.Icon,
			AuthUrl: authURL(od.AuthUrl, recoverOnedrive),
		})
	}
	return ctx.JSON(common_err.SUCCESS, model.Result{Success: common_err.SUCCESS, Message: common_err.GetMsg(common_err.SUCCESS), Data: list})
}
