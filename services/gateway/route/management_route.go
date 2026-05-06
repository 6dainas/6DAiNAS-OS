package route

import (
	"crypto/ecdsa"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/iampmpksamy/6dainas-os/common/external"
	"github.com/iampmpksamy/6dainas-os/common/model"
	"github.com/iampmpksamy/6dainas-os/common/utils/common_err"
	"github.com/iampmpksamy/6dainas-os/common/utils/jwt"
	metrics "github.com/iampmpksamy/6dainas-os/common/utils/metrics"
	dainas_middleware "github.com/iampmpksamy/6dainas-os/common/utils/middleware"
	"github.com/iampmpksamy/6dainas-os/services/gateway/service"
	"github.com/labstack/echo/v4"
	echo_middleware "github.com/labstack/echo/v4/middleware"
	"golang.org/x/time/rate"
)

// ── Phase 3: per-IP rate limiter for the management API ───────────────────────
// Limit: 30 req/s per IP (stricter than static assets).
var mgmtLimiters sync.Map

func init() {
	// Hourly cleanup of stale limiter entries to bound memory growth.
	go func() {
		for range time.NewTicker(time.Hour).C {
			mgmtLimiters.Range(func(k, _ interface{}) bool {
				mgmtLimiters.Delete(k)
				return true
			})
		}
	}()
}

func getMgmtLimiter(ip string) *rate.Limiter {
	if l, ok := mgmtLimiters.Load(ip); ok {
		return l.(*rate.Limiter)
	}
	lim := rate.NewLimiter(rate.Every(time.Second/30), 60) // 30 req/s, burst 60
	mgmtLimiters.Store(ip, lim)
	return lim
}

type ManagementRoute struct {
	management *service.Management
}

func NewManagementRoute(management *service.Management) *ManagementRoute {
	return &ManagementRoute{
		management: management,
	}
}

func (m *ManagementRoute) GetRoute() http.Handler {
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
	e.Use(echo.WrapMiddleware(metrics.Default.InstrumentHandler("gateway")))

	// Phase 3: per-IP rate limiting for management API
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			if !getMgmtLimiter(c.RealIP()).Allow() {
				return c.JSON(http.StatusTooManyRequests, model.Result{
					Success: common_err.CLIENT_ERROR,
					Message: "rate limit exceeded",
				})
			}
			return next(c)
		}
	})

	e.GET("/ping", func(ctx echo.Context) error {
		return ctx.JSON(http.StatusOK, echo.Map{
			"message": "pong from management service",
		})
	})

	dainas_middleware.RegisterHealthRoutes(e)

	m.buildV1Group(e)

	return e
}

func (m *ManagementRoute) buildV1Group(e *echo.Echo) {
	v1Group := e.Group("/v1")

	v1Group.Use()
	{
		m.buildV1RouteGroup(v1Group)
	}
}

// gatewayRoutes is a gauge tracking registered reverse-proxy routes.
var gatewayRoutes = metrics.Default.Gauge("dainas_gateway_routes_total", "Total registered reverse-proxy routes")

func (m *ManagementRoute) buildV1RouteGroup(v1Group *echo.Group) {
	// Prometheus metrics — no auth, restrict via network ACL in production
	v1Group.GET("/metrics", echo.WrapHandler(metrics.Default.Handler()))

	v1GatewayGroup := v1Group.Group("/gateway")

	v1GatewayGroup.Use()
	{
		v1GatewayGroup.GET("/routes", func(ctx echo.Context) error {
			routes := m.management.GetRoutes()
			gatewayRoutes.Set(float64(len(routes)))
			return ctx.JSON(http.StatusOK, routes)
		})

		v1GatewayGroup.POST("/routes",
			func(ctx echo.Context) error {
				var route *model.Route
				err := ctx.Bind(&route)
				if err != nil {
					return ctx.JSON(http.StatusBadRequest, model.Result{
						Success: common_err.CLIENT_ERROR,
						Message: err.Error(),
					})
				}

				if err := m.management.CreateRoute(route); err != nil {
					return ctx.JSON(http.StatusInternalServerError, model.Result{
						Success: common_err.SERVICE_ERROR,
						Message: err.Error(),
					})
				}

				return ctx.NoContent(http.StatusCreated)
			},
			echo_middleware.JWTWithConfig(echo_middleware.JWTConfig{
				Skipper: func(c echo.Context) bool {
					return c.RealIP() == "::1" || c.RealIP() == "127.0.0.1"
					// return true
				},
				ParseTokenFunc: func(token string, c echo.Context) (interface{}, error) {
					valid, claims, err := jwt.Validate(token, func() (*ecdsa.PublicKey, error) { return external.GetPublicKey(m.management.State.GetRuntimePath()) })
					if err != nil || !valid {
						return nil, echo.ErrUnauthorized
					}
					c.Request().Header.Set("user_id", strconv.Itoa(claims.ID))

					return claims, nil
				},
				TokenLookupFuncs: []echo_middleware.ValuesExtractor{
					func(c echo.Context) ([]string, error) {
						if len(c.Request().Header.Get(echo.HeaderAuthorization)) > 0 {
							return []string{c.Request().Header.Get(echo.HeaderAuthorization)}, nil
						}
						return []string{c.QueryParam("token")}, nil
					},
				},
			}))

		v1GatewayGroup.GET("/port", func(ctx echo.Context) error {
			return ctx.JSON(http.StatusOK, model.Result{
				Success: common_err.SUCCESS,
				Message: common_err.GetMsg(common_err.SUCCESS),
				Data:    m.management.GetGatewayPort(),
			})
		})

		v1GatewayGroup.PUT("/port",
			func(ctx echo.Context) error {
				var request *model.ChangePortRequest

				if err := ctx.Bind(&request); err != nil {
					return ctx.JSON(http.StatusBadRequest, model.Result{
						Success: common_err.CLIENT_ERROR,
						Message: err.Error(),
					})
				}

				if err := m.management.SetGatewayPort(request.Port); err != nil {
					return ctx.JSON(http.StatusInternalServerError, model.Result{
						Success: common_err.SERVICE_ERROR,
						Message: err.Error(),
					})
				}

				return ctx.JSON(http.StatusOK, model.Result{
					Success: common_err.SUCCESS,
					Message: common_err.GetMsg(common_err.SUCCESS),
				})
			},
			echo_middleware.JWTWithConfig(echo_middleware.JWTConfig{
				Skipper: func(c echo.Context) bool {
					return c.RealIP() == "::1" || c.RealIP() == "127.0.0.1"
					// return true
				},
				ParseTokenFunc: func(token string, c echo.Context) (interface{}, error) {
					valid, claims, err := jwt.Validate(token, func() (*ecdsa.PublicKey, error) { return external.GetPublicKey(m.management.State.GetRuntimePath()) })
					if err != nil || !valid {
						return nil, echo.ErrUnauthorized
					}
					c.Request().Header.Set("user_id", strconv.Itoa(claims.ID))

					return claims, nil
				},
				TokenLookupFuncs: []echo_middleware.ValuesExtractor{
					func(c echo.Context) ([]string, error) {
						if len(c.Request().Header.Get(echo.HeaderAuthorization)) > 0 {
							return []string{c.Request().Header.Get(echo.HeaderAuthorization)}, nil
						}
						return []string{c.QueryParam("token")}, nil
					},
				},
			}))
	}
}
