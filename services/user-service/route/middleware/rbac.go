package middleware

import (
	"net/http"
	"strings"
	"time"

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

// AuditLog logs structured audit fields after every request in the users group:
// user_id, role, IP, method, path, status, duration, X-Request-ID, and error.
func AuditLog() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			start := time.Now()
			handlerErr := next(c)

			status := c.Response().Status
			result := "success"
			if status >= 400 {
				result = "failure"
			}

			fields := []zap.Field{
				zap.String("user_id", c.Request().Header.Get("user_id")),
				zap.String("role", c.Request().Header.Get("user_role")),
				zap.String("ip", c.RealIP()),
				zap.String("method", c.Request().Method),
				zap.String("path", c.Request().URL.Path),
				zap.Int("status", status),
				zap.String("result", result),
				zap.Duration("duration", time.Since(start)),
				zap.String("request_id", c.Request().Header.Get("X-Request-ID")),
			}
			if handlerErr != nil {
				fields = append(fields, zap.String("error", handlerErr.Error()))
			}

			logger.Info("audit", fields...)
			return handlerErr
		}
	}
}
