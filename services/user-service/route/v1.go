package route

import (
	"crypto/ecdsa"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/iampmpksamy/6dainas-os/common/utils/jwt"
	"github.com/iampmpksamy/6dainas-os/common/utils/logger"
	"github.com/iampmpksamy/6dainas-os/common/utils/metrics"
	dainas_middleware "github.com/iampmpksamy/6dainas-os/common/utils/middleware"
	rbac "github.com/iampmpksamy/6dainas-os/services/user-service/route/middleware"
	v1 "github.com/iampmpksamy/6dainas-os/services/user-service/route/v1"
	"github.com/iampmpksamy/6dainas-os/services/user-service/pkg/sqlite"
	"github.com/iampmpksamy/6dainas-os/services/user-service/service"
	"github.com/labstack/echo/v4"
	echo_middleware "github.com/labstack/echo/v4/middleware"
	"go.uber.org/zap"
)

// ── Phase 2: CSRF token helpers (double-submit cookie pattern) ────────────────

func generateCSRFToken() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 36)
	}
	return base64.URLEncoding.EncodeToString(b)
}

// csrfExempt returns true for endpoints that must not require a CSRF token
// (pre-auth endpoints where no session cookie exists yet).
func csrfExempt(path string) bool {
	for _, p := range []string{
		"/v1/users/login",
		"/v1/users/register",
		"/v1/users/init",
		"/v1/users/refresh",
		"/v1/users/logout",
		"/v1/users/status",
		"/v1/users/name",
	} {
		if strings.HasPrefix(path, p) {
			return true
		}
	}
	return false
}

// csrfMiddleware implements the double-submit cookie pattern:
//  1. Ensures a JS-readable CSRF cookie is always present.
//  2. For state-changing requests (POST/PUT/DELETE/PATCH) that carry an auth
//     cookie, it requires the X-CSRF-Token header to match the cookie value.
//     Requests authenticated solely via Authorization header are exempt because
//     arbitrary headers cannot be forged via cross-site form submission.
func csrfMiddleware() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			// Ensure the JS-readable CSRF cookie is present; generate if missing.
			csrfToken := ""
			if ck, err := c.Cookie(v1.CookieCSRF); err == nil && ck.Value != "" {
				csrfToken = ck.Value
			} else {
				csrfToken = generateCSRFToken()
				c.SetCookie(&http.Cookie{
					Name:     v1.CookieCSRF,
					Value:    csrfToken,
					HttpOnly: false, // must be readable by JS
					SameSite: http.SameSiteLaxMode,
					Path:     "/",
					MaxAge:   24 * 60 * 60,
				})
			}

			// Enforce CSRF only on state-changing requests authenticated by cookie.
			method := c.Request().Method
			if method == http.MethodPost || method == http.MethodPut ||
				method == http.MethodDelete || method == http.MethodPatch {

				_, hasCookieAuth := c.Cookie(v1.CookieAccessToken)
				if hasCookieAuth == nil && !csrfExempt(c.Request().URL.Path) {
					header := c.Request().Header.Get("X-CSRF-Token")
					if header == "" || header != csrfToken {
						return c.JSON(http.StatusForbidden, map[string]interface{}{
							"success": http.StatusForbidden,
							"message": "CSRF token invalid or missing",
						})
					}
				}
			}

			return next(c)
		}
	}
}

func InitRouter() http.Handler {
	e := echo.New()

	e.Use((echo_middleware.CORSWithConfig(echo_middleware.CORSConfig{
		AllowOrigins:     []string{"*"},
		AllowMethods:     []string{echo.POST, echo.GET, echo.OPTIONS, echo.PUT, echo.DELETE},
		AllowHeaders:     []string{echo.HeaderAuthorization, echo.HeaderContentLength, echo.HeaderXCSRFToken, echo.HeaderContentType, echo.HeaderAccessControlAllowOrigin, echo.HeaderAccessControlAllowHeaders, echo.HeaderAccessControlAllowMethods, echo.HeaderConnection, echo.HeaderOrigin, echo.HeaderXRequestedWith},
		ExposeHeaders:    []string{echo.HeaderContentLength, echo.HeaderAccessControlAllowOrigin, echo.HeaderAccessControlAllowHeaders},
		MaxAge:           172800,
		AllowCredentials: false,
	})))

	e.Use(echo_middleware.Gzip())
	e.Use(dainas_middleware.RequestID())
	e.Use(echo.WrapMiddleware(metrics.Default.InstrumentHandler("user_service")))

	e.Use(echo_middleware.Logger())

	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			c.Response().Header().Set("X-Frame-Options", "DENY")
			c.Response().Header().Set("X-Content-Type-Options", "nosniff")
			c.Response().Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
			c.Response().Header().Set("X-XSS-Protection", "1; mode=block")
			return next(c)
		}
	})

	// Phase 2: CSRF protection (double-submit cookie, runs after security headers)
	e.Use(csrfMiddleware())

	// Prometheus metrics — no auth, restrict via network ACL in production
	e.GET("/metrics", echo.WrapHandler(metrics.Default.Handler()))

	// Health and readiness endpoints
	dainas_middleware.RegisterHealthRoutes(e,
		dainas_middleware.NewReadinessCheck("sqlite", func() error {
			gdb := sqlite.GetDb("") // returns cached singleton; "" is a no-op if already initialized
			if gdb == nil {
				return fmt.Errorf("database not initialized")
			}
			sqlDB, err := gdb.DB()
			if err != nil {
				return err
			}
			return sqlDB.Ping()
		}),
	)

	e.POST("/v1/users/register", v1.PostUserRegister)
	e.POST("/v1/users/login", v1.PostUserLogin)
	e.POST("/v1/users/init", v1.PostUserInit)    // first-time setup: no auth, no key, returns JWT
	e.POST("/v1/users/refresh", v1.PostUserRefreshToken)
	e.POST("/v1/users/logout", v1.PostUserLogout) // Phase 1: cookie logout
	// No short-term modifications
	e.GET("/v1/users/image", v1.GetUserImage)

	e.GET("/v1/users/status", v1.GetUserStatus) // init/check
	e.GET("/v1/users/name", v1.GetUserAllUsername) // unauthenticated — login UI needs this to show the username on the welcome screen

	v1Group := e.Group("/v1")

	v1UsersGroup := v1Group.Group("/users")
	v1UsersGroup.Use(echo_middleware.JWTWithConfig(echo_middleware.JWTConfig{
		ParseTokenFunc: func(token string, c echo.Context) (interface{}, error) {
			valid, claims, err := jwt.Validate(
				token,
				func() (*ecdsa.PublicKey, error) {
					_, publicKey := service.MyService.User().GetKeyPair()
					return publicKey, nil
				})
			if err != nil || !valid {
				return nil, echo.ErrUnauthorized
			}

			c.Request().Header.Set("user_id", strconv.Itoa(claims.ID))

			return claims, nil
		},
		TokenLookupFuncs: []echo_middleware.ValuesExtractor{
			func(c echo.Context) ([]string, error) {
				// 1. httpOnly cookie — primary source for browser sessions
				if ck, err := c.Cookie(v1.CookieAccessToken); err == nil && ck.Value != "" {
					return []string{ck.Value}, nil
				}
				// 2. Authorization header — API clients, mobile apps
				if h := c.Request().Header.Get(echo.HeaderAuthorization); h != "" {
					logger.Info("jwt: token from Authorization header (not cookie)",
						zap.String("path", c.Request().URL.Path))
					return []string{h}, nil
				}
				// 3. ?token= query param — WebSocket upgrade fallback
				if t := c.QueryParam("token"); t != "" {
					logger.Info("jwt: token from ?token= query param",
						zap.String("path", c.Request().URL.Path))
					return []string{t}, nil
				}
				// No token found — JWT middleware will return 401
				logger.Info("jwt: no token in cookie/header/query — 401 will follow",
					zap.String("path", c.Request().URL.Path),
					zap.String("ip", c.RealIP()),
					zap.String("cookie_header", c.Request().Header.Get("Cookie")),
				)
				return []string{""}, nil
			},
		},
	}))
	{
		v1UsersGroup.Use(rbac.AuditLog())
		v1UsersGroup.GET("/current", v1.GetUserInfo)
		v1UsersGroup.PUT("/current", v1.PutUserInfo)
		v1UsersGroup.PUT("/current/password", v1.PutUserPassword)

		v1UsersGroup.GET("/current/custom/:key", v1.GetUserCustomConf)
		v1UsersGroup.POST("/current/custom/:key", v1.PostUserCustomConf)
		v1UsersGroup.DELETE("/current/custom/:key", v1.DeleteUserCustomConf)

		v1UsersGroup.POST("/current/image/:key", v1.PostUserUploadImage)
		v1UsersGroup.PUT("/current/image/:key", v1.PutUserImage)
		v1UsersGroup.DELETE("/current/image", v1.DeleteUserImage)

		v1UsersGroup.PUT("/avatar", v1.PutUserAvatar)
		v1UsersGroup.GET("/avatar", v1.GetUserAvatar)

		// onboarding — any authenticated user
		v1UsersGroup.POST("/onboarding", v1.PostUserOnboarding)

		// admin-only: create user
		v1UsersGroup.POST("", v1.PostAdminCreateUser, rbac.RequireRole("ADMIN"))

		v1UsersGroup.DELETE("/:id", v1.DeleteUser, rbac.RequireRole("ADMIN"))
		v1UsersGroup.GET("/:username", v1.GetUserInfoByUsername)
		v1UsersGroup.DELETE("", v1.DeleteUserAll, rbac.RequireRole("ADMIN"))
	}

	return e
}
