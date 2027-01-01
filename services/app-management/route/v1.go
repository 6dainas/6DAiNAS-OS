package route

import (
	"crypto/ecdsa"
	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	echojwt "github.com/labstack/echo-jwt/v4"
	"net/http"
	"strconv"

	"github.com/IceWhaleTech/CasaOS-AppManagement/pkg/config"
	v1 "github.com/IceWhaleTech/CasaOS-AppManagement/route/v1"
	"github.com/IceWhaleTech/CasaOS-Common/external"
	"github.com/IceWhaleTech/CasaOS-Common/utils/jwt"
	"github.com/labstack/echo/v4"
	echo_middleware "github.com/labstack/echo/v4/middleware"
)

const (
	V1APIPath = "/v1/app_management"
	V1DocPath = "/v1doc" + V1APIPath
)

func InitV1Router() http.Handler {
	e := echo.New()
	e.IPExtractor = platform.ClientIP
	// No CORS middleware: browsers reach this API only through the gateway,
	// which serves the UI from the same origin and refuses other origins (#19).

	e.Use(echo_middleware.Gzip())
	e.Use(echo_middleware.Recover())
	// Path only: query strings never reach the logs (#18).
	e.Use(echo_middleware.LoggerWithConfig(echo_middleware.LoggerConfig{Format: platform.AccessLogFormat}))

	v1Group := e.Group("/v1")

	v1Group.Use(echojwt.WithConfig(echojwt.Config{
		Skipper: func(c echo.Context) bool {
			return platform.IsTrustedServiceRequest(c.Request().Header.Get(platform.ServiceTokenHeader), c.RealIP())
		},
		ParseTokenFunc: func(c echo.Context, token string) (interface{}, error) {
			valid, claims, err := jwt.Validate(token, func() (*ecdsa.PublicKey, error) { return external.GetPublicKey(config.CommonInfo.RuntimePath) })
			if err != nil || !valid {
				return nil, echo.ErrUnauthorized
			}
			// Access tokens (or the session cookie's token on the routes
			// that accept it) only, and not revoked (#18).
			if platform.CheckToken(claims.Issuer, platform.ExpectedIssuer(c.Get(platform.TokenSourceKey)), claims.ID, claims.RegisteredClaims.ID) != nil {
				return nil, echo.ErrUnauthorized
			}

			c.Request().Header.Set("user_id", strconv.Itoa(claims.ID))

			return claims, nil
		},
		TokenLookupFuncs: []echo_middleware.ValuesExtractor{
			func(c echo.Context) ([]string, error) {
				if h := c.Request().Header.Get(echo.HeaderAuthorization); h != "" {
					return []string{h}, nil
				}
				// The container terminal is a websocket: session cookie.
				if tok := platform.BrowserCookieToken(c.Request()); tok != "" {
					c.Set(platform.TokenSourceKey, platform.IssuerBrowser)
					return []string{tok}, nil
				}
				return []string{""}, nil
			},
		},
	}))
	// Then the account's role (#17).
	v1Group.Use(requireRole(trustedServiceRequest))
	{
		v1ContainerGroup := v1Group.Group("/container")
		v1ContainerGroup.Use()
		{

			// v1ContainerGroup.GET("", v1.MyAppList) ///my/list
			v1ContainerGroup.GET("/usage", v1.AppUsageList)
			v1ContainerGroup.GET("/:id", v1.ContainerUpdateInfo)   ///update/:id/info
			v1ContainerGroup.GET("/:id/compose", v1.ToComposeYAML) // /app/setting/:id
			// v1ContainerGroup.GET("/:id/logs", v1.ContainerLog)        // /app/logs/:id
			v1ContainerGroup.GET("/networks", v1.GetDockerNetworks)    // /app/install/config
			v1ContainerGroup.PUT("/archive/:id", v1.ArchiveContainer)  // /container/archive/:id
			v1ContainerGroup.POST("/:id/convert", v1.ConvertContainer) // single container to Compose app (#224)

			// v1ContainerGroup.GET("/:id/state", v1.GetContainerState) // app/state/:id ?state=install_progress
			// there are problems, temporarily do not deal with
			v1ContainerGroup.GET("/:id/terminal", v1.DockerTerminal) // app/terminal/:id
			// v1ContainerGroup.POST("", v1.InstallApp)                 // app/install

			v1ContainerGroup.PUT("/:id", v1.UpdateSetting) ///update/:id/setting

			// v1ContainerGroup.PUT("/:id/state", v1.ChangAppState) // /app/state/:id
			v1ContainerGroup.DELETE("/:id", v1.UninstallApp) // app/uninstall/:id

			// v1ContainerGroup.GET("/info", v1.GetDockerDaemonConfiguration)
			// v1ContainerGroup.PUT("/info", v1.PutDockerDaemonConfiguration)
		}
	}

	// Who changed what goes into the audit log (#200).
	return platform.AuditHandler(e)
}

func InitV1DocRouter(docHTML string, docYAML string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == V1DocPath {
			if _, err := w.Write([]byte(docHTML)); err != nil {
				w.WriteHeader(http.StatusInternalServerError)
			}
			return
		}

		if r.URL.Path == V1DocPath+"/openapi_v1.yaml" {
			if _, err := w.Write([]byte(docYAML)); err != nil {
				w.WriteHeader(http.StatusInternalServerError)
			}
		}
	})
}
