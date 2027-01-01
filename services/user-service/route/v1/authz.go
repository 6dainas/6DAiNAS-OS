package v1

// Authorization for the user API (#17).
//
// Every account used to be created as an admin and nothing checked roles:
// PUT /v1/users/current saved whatever id, role and avatar the body
// carried, DELETE /v1/users removed every account (putting the device back
// into first-run setup, which anyone on the network can complete), and
// any user could delete or look up any other.
//
// Model: the first account, created at setup, is the owner; the others come
// from invitations (#122, route/accounts.go). Managing other accounts needs
// the owner or admin role, a user can only change their own profile (and
// only the profile fields), and the last owner can't be deleted. Other
// 6DAiNAS services that call in with the service token are trusted.

import (
	"net/http"
	"strconv"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"github.com/IceWhaleTech/CasaOS-Common/utils/common_err"
	"github.com/IceWhaleTech/CasaOS-Common/utils/jwt"
	"github.com/IceWhaleTech/CasaOS-UserService/model"
	model2 "github.com/IceWhaleTech/CasaOS-UserService/service/model"
	"github.com/labstack/echo/v4"

	"github.com/IceWhaleTech/CasaOS-UserService/service"
)

// caller describes who made a request that passed the JWT middleware.
type caller struct {
	user    model2.UserDBModel // zero for a trusted service
	service bool               // a 6DAiNAS service with the service token
}

func (c caller) isAdmin() bool { return c.service || platform.IsAdminRole(c.user.Role) }

// currentCaller identifies the caller from the verified token claims (set
// by the JWT middleware), never from request headers or the body.
func currentCaller(ctx echo.Context) (caller, bool) {
	if claims, ok := ctx.Get("user").(*jwt.Claims); ok && claims != nil {
		user := service.MyService.User().GetUserInfoById(strconv.Itoa(claims.ID))
		if user.Id == 0 || user.Status == model2.StatusSuspended {
			return caller{}, false
		}
		return caller{user: user}, true
	}
	// No claims: the JWT middleware skipped the request, which it only
	// does for a local service presenting the service token.
	if platform.IsTrustedServiceRequest(ctx.Request().Header.Get(platform.ServiceTokenHeader), ctx.RealIP()) {
		return caller{service: true}, true
	}
	return caller{}, false
}

// SignedInUser returns the account that made the request; false for another
// service.
func SignedInUser(ctx echo.Context) (model2.UserDBModel, bool) {
	c, ok := currentCaller(ctx)
	return c.user, ok && !c.service
}

// RequireAdmin lets only owners and admins (and trusted services) through.
func RequireAdmin(next echo.HandlerFunc) echo.HandlerFunc {
	return func(ctx echo.Context) error {
		c, ok := currentCaller(ctx)
		if !ok {
			return ctx.JSON(http.StatusUnauthorized, model.Result{Success: common_err.VERIFICATION_FAILURE, Message: common_err.GetMsg(common_err.VERIFICATION_FAILURE)})
		}
		if !c.isAdmin() {
			return ctx.JSON(http.StatusForbidden, model.Result{Success: common_err.INSUFFICIENT_PERMISSIONS, Message: common_err.GetMsg(common_err.INSUFFICIENT_PERMISSIONS)})
		}
		return next(ctx)
	}
}

func forbidden(ctx echo.Context) error {
	return ctx.JSON(http.StatusForbidden, model.Result{Success: common_err.INSUFFICIENT_PERMISSIONS, Message: common_err.GetMsg(common_err.INSUFFICIENT_PERMISSIONS)})
}

// SessionID returns the session of the request's access token, "" if none.
func SessionID(ctx echo.Context) string {
	_, session := sessionOf(ctx)
	return session
}
