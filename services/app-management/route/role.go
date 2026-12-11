package route

import (
	"net/http"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"github.com/IceWhaleTech/CasaOS-Common/utils/jwt"
	"github.com/labstack/echo/v4"
)

// requireRole checks the signed-in account's role (#17). It runs after the
// JWT middleware, which has verified the token. A request without claims
// passes only if skip, the same function as the JWT middleware's Skipper,
// says it came from a trusted 6DAiNAS service.
func requireRole(skip func(echo.Context) bool) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			claims, ok := c.Get("user").(*jwt.Claims)
			if !ok || claims == nil {
				if skip != nil && skip(c) {
					return next(c)
				}
				return c.JSON(http.StatusUnauthorized, map[string]string{"message": "Authentication is required."})
			}
			if platform.Authorize(claims.ID, c.Request().Method, c.Request().URL.Path) != nil {
				return c.JSON(http.StatusForbidden, map[string]string{"message": "This account's role does not allow this."})
			}
			return next(c)
		}
	}
}

// trustedServiceRequest is the JWT middleware's Skipper: another 6DAiNAS
// service presenting the per-boot service token.
func trustedServiceRequest(c echo.Context) bool {
	return platform.IsTrustedServiceRequest(c.Request().Header.Get(platform.ServiceTokenHeader), c.RealIP())
}
