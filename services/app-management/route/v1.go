package route

import (
	"context"
	"crypto/ecdsa"
	"net/http"
	"strconv"

	"github.com/iampmpksamy/6dainas-os/services/app-management/pkg/config"
	v1 "github.com/iampmpksamy/6dainas-os/services/app-management/route/v1"
	"github.com/iampmpksamy/6dainas-os/common/external"
	"github.com/iampmpksamy/6dainas-os/common/utils/jwt"
	"github.com/iampmpksamy/6dainas-os/common/utils/metrics"
	dainas_middleware "github.com/iampmpksamy/6dainas-os/common/utils/middleware"
	dockerClient "github.com/docker/docker/client"
	"github.com/labstack/echo/v4"
	echo_middleware "github.com/labstack/echo/v4/middleware"
)

const (
	V1APIPath = "/v1/app_management"
	V1DocPath = "/v1doc" + V1APIPath
)

func InitV1Router() http.Handler {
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
	e.Use(echo_middleware.Recover())
	e.Use(echo_middleware.Logger())
	e.Use(dainas_middleware.RequestID())
	e.Use(echo.WrapMiddleware(metrics.Default.InstrumentHandler("app_management")))

	// Prometheus metrics and health probes — no auth, no JWT
	e.GET("/metrics", echo.WrapHandler(metrics.Default.Handler()))
	dainas_middleware.RegisterHealthRoutes(e,
		dainas_middleware.NewReadinessCheck("docker", func() error {
			// lightweight ping — just initialise the client and ping the daemon
			cli, err := dockerClient.NewClientWithOpts(dockerClient.FromEnv, dockerClient.WithAPIVersionNegotiation())
			if err != nil {
				return err
			}
			defer cli.Close()
			_, err = cli.Ping(context.Background())
			return err
		}),
	)

	v1Group := e.Group("/v1")

	v1Group.Use(echo_middleware.JWTWithConfig(echo_middleware.JWTConfig{
		Skipper: func(c echo.Context) bool {
			return c.RealIP() == "::1" || c.RealIP() == "127.0.0.1"
		},
		ParseTokenFunc: func(token string, c echo.Context) (interface{}, error) {
			valid, claims, err := jwt.Validate(token, func() (*ecdsa.PublicKey, error) { return external.GetPublicKey(config.CommonInfo.RuntimePath) })
			if err != nil || !valid {
				return nil, echo.ErrUnauthorized
			}

			c.Request().Header.Set("user_id", strconv.Itoa(claims.ID))

			return claims, nil
		},
		TokenLookupFuncs: []echo_middleware.ValuesExtractor{
			func(c echo.Context) ([]string, error) {
				if ck, err := c.Cookie("6dainas_access_token"); err == nil && ck.Value != "" {
					return []string{ck.Value}, nil
				}
				if h := c.Request().Header.Get(echo.HeaderAuthorization); h != "" {
					return []string{h}, nil
				}
				if t := c.QueryParam("token"); t != "" {
					return []string{t}, nil
				}
				return []string{""}, nil
			},
		},
	}))
	{
		v1ContainerGroup := v1Group.Group("/container")
		v1ContainerGroup.Use()
		{
			v1ContainerGroup.GET("", v1.MyAppList)                     // GET /v1/container — full container list
			v1ContainerGroup.POST("", v1.InstallApp)                   // POST /v1/container — install (v1)
			v1ContainerGroup.GET("/usage", v1.AppUsageList)            // GET /v1/container/usage
			v1ContainerGroup.GET("/networks", v1.GetDockerNetworks)    // GET /v1/container/networks
			v1ContainerGroup.GET("/info", v1.GetDockerDaemonConfiguration) // GET /v1/container/info
			v1ContainerGroup.PUT("/info", v1.PutDockerDaemonConfiguration) // PUT /v1/container/info
			v1ContainerGroup.PUT("/archive/:id", v1.ArchiveContainer)  // PUT /v1/container/archive/:id
			v1ContainerGroup.GET("/:id", v1.ContainerUpdateInfo)       // GET /v1/container/:id
			v1ContainerGroup.PUT("/:id", v1.UpdateSetting)             // PUT /v1/container/:id
			v1ContainerGroup.DELETE("/:id", v1.UninstallApp)           // DELETE /v1/container/:id
			v1ContainerGroup.GET("/:id/state", v1.GetContainerState)   // GET /v1/container/:id/state
			v1ContainerGroup.PUT("/:id/state", v1.ChangAppState)       // PUT /v1/container/:id/state
			v1ContainerGroup.GET("/:id/logs", v1.ContainerLog)         // GET /v1/container/:id/logs
			v1ContainerGroup.GET("/:id/compose", v1.ToComposeYAML)     // GET /v1/container/:id/compose
			v1ContainerGroup.GET("/:id/terminal", v1.DockerTerminal)   // GET /v1/container/:id/terminal (WS)
		}
	}

	return e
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
