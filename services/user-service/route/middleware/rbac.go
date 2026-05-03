package middleware

import (
	"net/http"
	"strings"

	"github.com/iampmpksamy/6dainas-os/common/utils/logger"
	"github.com/iampmpksamy/6dainas-os/services/user-service/model"
	"github.com/iampmpksamy/6dainas-os/services/user-service/service"
	"github.com/labstack/echo/v4"
	"go.uber.org/zap"
)

// RequireRole returns middleware that allows only users with one of the given roles.
// Must run after the JWT middleware (which sets the "user_id" header).
func RequireRole(roles ...string) echo.MiddlewareFunc {
	allowed := make(map[string]bool, len(roles))
	for _, r := range roles {
		allowed[strings.ToUpper(r)] = true
	}
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			userID := c.Request().Header.Get("user_id")
			if userID == "" {
				return c.JSON(http.StatusUnauthorized,
					model.Result{Success: 401, Message: "unauthorized"})
			}
			role := strings.ToUpper(service.MyService.User().GetUserRoleByID(userID))
			if !allowed[role] {
				return c.JSON(http.StatusForbidden,
					model.Result{Success: 403, Message: "forbidden: insufficient role"})
			}
			c.Request().Header.Set("user_role", role)
			return next(c)
		}
	}
}

// AuditLog logs user_id, role, endpoint, and response status after each request.
func AuditLog() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			err := next(c)
			logger.Info("audit",
				zap.String("user_id", c.Request().Header.Get("user_id")),
				zap.String("role", c.Request().Header.Get("user_role")),
				zap.String("endpoint", c.Request().URL.Path),
				zap.String("method", c.Request().Method),
				zap.Int("status", c.Response().Status),
			)
			return err
		}
	}
}
