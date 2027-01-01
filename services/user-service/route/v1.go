package route

import (
	"crypto/ecdsa"
	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	echojwt "github.com/labstack/echo-jwt/v4"
	"net/http"
	"strconv"

	"github.com/IceWhaleTech/CasaOS-Common/utils/jwt"
	v1 "github.com/IceWhaleTech/CasaOS-UserService/route/v1"
	"github.com/IceWhaleTech/CasaOS-UserService/service"
	"github.com/labstack/echo/v4"
	echo_middleware "github.com/labstack/echo/v4/middleware"
)

func InitRouter() http.Handler {
	e := echo.New()
	e.IPExtractor = platform.ClientIP

	// No CORS middleware: browsers reach this API only through the gateway,
	// which serves the UI from the same origin and refuses other origins (#19).

	e.Use(echo_middleware.Gzip())

	// Path only: query strings never reach the logs (#18).
	e.Use(echo_middleware.LoggerWithConfig(echo_middleware.LoggerConfig{Format: platform.AccessLogFormat}))

	e.POST("/v1/users/register", v1.PostUserRegister)
	e.POST("/v1/users/login", v1.PostUserLogin)
	e.POST("/v1/users/refresh", v1.PostUserRefreshToken)
	e.GET("/v1/users/status", v1.GetUserStatus) // init/check

	v1Group := e.Group("/v1")

	v1UsersGroup := v1Group.Group("/users")
	v1UsersGroup.Use(echojwt.WithConfig(echojwt.Config{
		Skipper: func(c echo.Context) bool {
			return platform.IsTrustedServiceRequest(c.Request().Header.Get(platform.ServiceTokenHeader), c.RealIP())
		},
		ParseTokenFunc: func(c echo.Context, token string) (interface{}, error) {
			valid, claims, err := jwt.Validate(
				token,
				func() (*ecdsa.PublicKey, error) {
					_, publicKey := service.MyService.User().GetKeyPair()
					return publicKey, nil
				})
			if err != nil || !valid {
				return nil, echo.ErrUnauthorized
			}
			// Access tokens only (refresh tokens used to work here too),
			// and not revoked (#18).
			if platform.CheckToken(claims.Issuer, platform.ExpectedIssuer(c.Get(platform.TokenSourceKey)), claims.ID, claims.RegisteredClaims.ID) != nil {
				return nil, echo.ErrUnauthorized
			}

			c.Request().Header.Set("user_id", strconv.Itoa(claims.ID))
			_, session := platform.ParseTokenID(claims.RegisteredClaims.ID)
			service.Sessions.Seen(session, c.RealIP())

			return claims, nil
		},
		TokenLookupFuncs: []echo_middleware.ValuesExtractor{
			func(c echo.Context) ([]string, error) {
				if h := c.Request().Header.Get(echo.HeaderAuthorization); h != "" {
					return []string{h}, nil
				}
				// The avatar is an <img>: it uses the session cookie.
				if tok := platform.BrowserCookieToken(c.Request()); tok != "" {
					c.Set(platform.TokenSourceKey, platform.IssuerBrowser)
					return []string{tok}, nil
				}
				return []string{""}, nil
			},
		},
	}))
	{
		v1UsersGroup.Use()
		v1UsersGroup.POST("/logout", v1.PostUserLogout)
		v1UsersGroup.POST("/current/session", v1.PostUserSession)
		v1UsersGroup.GET("/current", v1.GetUserInfo)
		v1UsersGroup.PUT("/current", v1.PutUserInfo)
		v1UsersGroup.PUT("/current/password", v1.PutUserPassword)

		v1UsersGroup.GET("/current/custom/:key", v1.GetUserCustomConf)
		v1UsersGroup.POST("/current/custom/:key", v1.PostUserCustomConf)
		v1UsersGroup.DELETE("/current/custom/:key", v1.DeleteUserCustomConf)

		v1UsersGroup.POST("/current/image/:key", v1.PostUserUploadImage)
		v1UsersGroup.PUT("/current/image/:key", v1.PutUserImage)
		// v1UserGroup.POST("/file/image/:key", v1.PostUserFileImage)
		v1UsersGroup.DELETE("/current/image", v1.DeleteUserImage)
		// Images are <img> and CSS URLs: they use the session cookie.
		v1UsersGroup.GET("/image", v1.GetUserImage)

		v1UsersGroup.PUT("/avatar", v1.PutUserAvatar)
		v1UsersGroup.GET("/avatar", v1.GetUserAvatar)

		// Managing accounts needs the owner or admin role (#17). DELETE /v1/users,
		// which removed every account and reopened first-run setup to
		// anyone on the network, is gone; nothing used it.
		v1UsersGroup.GET("/name", v1.GetUserAllUsername, v1.RequireAdmin) // all/name
		v1UsersGroup.DELETE("/:id", v1.DeleteUser, v1.RequireAdmin)

		// Alerts by webhook and email (#197).
		alertsGroup := v1UsersGroup.Group("/alerts", v1.RequireAdmin, echo_middleware.BodyLimit("64K"))
		alertsGroup.GET("/settings", v1.GetAlertSettings)
		alertsGroup.PUT("/settings", v1.PutAlertSettings)
		alertsGroup.POST("/test/:channel", v1.PostAlertTest)

		v1UsersGroup.GET("/:username", v1.GetUserInfoByUsername)
	}

	// Who changed what goes into the audit log (#200).
	return platform.AuditHandler(e)
}
