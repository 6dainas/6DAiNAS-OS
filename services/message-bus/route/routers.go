package route

import (
	"context"
	"crypto/ecdsa"
	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/IceWhaleTech/CasaOS-Common/external"
	"github.com/IceWhaleTech/CasaOS-Common/utils/jwt"
	"github.com/IceWhaleTech/CasaOS-MessageBus/codegen"
	"github.com/IceWhaleTech/CasaOS-MessageBus/config"
	"github.com/IceWhaleTech/CasaOS-MessageBus/service"
	"github.com/deepmap/oapi-codegen/pkg/middleware"
	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/labstack/echo/v4"
	echo_middleware "github.com/labstack/echo/v4/middleware"
)

func NewAPIRouter(swagger *openapi3.T, services *service.Services) (http.Handler, error) {
	apiRoute := NewAPIRoute(services)

	e := echo.New()

	e.Use((echo_middleware.CORSWithConfig(echo_middleware.CORSConfig{
		AllowOrigins:     []string{}, // APIs are served through the same-origin gateway.
		AllowMethods:     []string{echo.POST, echo.GET, echo.OPTIONS, echo.PUT, echo.DELETE},
		AllowHeaders:     []string{echo.HeaderAuthorization, echo.HeaderContentLength, echo.HeaderXCSRFToken, echo.HeaderContentType, echo.HeaderAccessControlAllowOrigin, echo.HeaderAccessControlAllowHeaders, echo.HeaderAccessControlAllowMethods, echo.HeaderConnection, echo.HeaderOrigin, echo.HeaderXRequestedWith},
		ExposeHeaders:    []string{echo.HeaderContentLength, echo.HeaderAccessControlAllowOrigin, echo.HeaderAccessControlAllowHeaders},
		MaxAge:           172800,
		AllowCredentials: false,
	})))

	e.Use(echo_middleware.Gzip())
	e.Use(echo_middleware.Recover())
	e.Use(echo_middleware.LoggerWithConfig(echo_middleware.LoggerConfig{Format: accessLogFormat}))

	e.Use(echo_middleware.JWTWithConfig(echo_middleware.JWTConfig{
		Skipper: authSkipper,
		ParseTokenFunc: func(token string, c echo.Context) (interface{}, error) {
			valid, claims, err := jwt.Validate(token, func() (*ecdsa.PublicKey, error) { return external.GetPublicKey(config.CommonInfo.RuntimePath) })
			if err != nil || !valid {
				return nil, echo.ErrUnauthorized
			}

			c.Request().Header.Set("user_id", strconv.Itoa(claims.ID))

			return claims, nil
		},
		TokenLookupFuncs: []echo_middleware.ValuesExtractor{tokenLookup},
	}))

	e.Use(middleware.OapiRequestValidatorWithOptions(swagger, &middleware.Options{Options: openapi3filter.Options{AuthenticationFunc: openapi3filter.NoopAuthenticationFunc}}))

	apiPath, err := getAPIPath(getSwaggerURL(swagger))
	if err != nil {
		return nil, err
	}

	codegen.RegisterHandlersWithBaseURL(e, apiRoute, apiPath)

	return e, nil
}

func NewDocRouter(swagger *openapi3.T, docHTML string, docYAML string) (http.Handler, error) {
	apiPath, err := getAPIPath(getSwaggerURL(swagger))
	if err != nil {
		return nil, err
	}

	docPath := "/doc" + apiPath

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == docPath {
			if _, err := w.Write([]byte(docHTML)); err != nil {
				w.WriteHeader(http.StatusInternalServerError)
			}
			return
		}

		if r.URL.Path == docPath+"/openapi.yaml" {
			if _, err := w.Write([]byte(docYAML)); err != nil {
				w.WriteHeader(http.StatusInternalServerError)
			}
		}
	}), nil
}

func getSwaggerURL(swagger *openapi3.T) string {
	return swagger.Servers[0].URL
}

func getAPIPath(swaggerURL string) (string, error) {
	u, err := url.Parse(swaggerURL)
	if err != nil {
		return "", err
	}

	return strings.TrimRight(u.Path, "/"), nil
}

// accessLogFormat is echo's default JSON access log with `${path}` instead of
// `${uri}`, so tokens passed in query strings are never written to the logs.
const accessLogFormat = `{"time":"${time_rfc3339_nano}","id":"${id}","remote_ip":"${remote_ip}",` +
	`"host":"${host}","method":"${method}","path":"${path}","user_agent":"${user_agent}",` +
	`"status":${status},"error":"${error}","latency":${latency},"latency_human":"${latency_human}"` +
	`,"bytes_in":${bytes_in},"bytes_out":${bytes_out}}` + "\n"

type unixSocketContextKey struct{}

// WithUnixSocket marks a connection as having arrived on the local unix
// socket. Use it as http.Server.ConnContext for the socket listener only.
func WithUnixSocket(ctx context.Context, _ net.Conn) context.Context {
	return context.WithValue(ctx, unixSocketContextKey{}, true)
}

func isUnixSocket(ctx context.Context) bool {
	v, _ := ctx.Value(unixSocketContextKey{}).(bool)
	return v
}

// authSkipper decides which requests may skip JWT validation. It must only
// rely on facts the client cannot forge: the listener a connection arrived
// on, or the peer address. Request headers such as Host or Upgrade are
// client-controlled and are deliberately not consulted.
func authSkipper(c echo.Context) bool {
	if isUnixSocket(c.Request().Context()) {
		return true
	}

	// Other 6DAiNAS-OS services and the CLI prove themselves with the
	// per-boot service token; being on 127.0.0.1 alone is not enough (#4).
	return platform.IsTrustedServiceRequest(c.Request().Header.Get(platform.ServiceTokenHeader), c.RealIP())
}

// tokenLookup reads the access token from the Authorization header. Browsers
// cannot set headers on websocket connections, so websocket upgrades and
// socket.io requests may pass it as a `token` query parameter instead.
func tokenLookup(c echo.Context) ([]string, error) {
	if token := c.Request().Header.Get(echo.HeaderAuthorization); token != "" {
		return []string{token}, nil
	}

	if acceptsQueryToken(c.Request()) {
		if token := c.QueryParam("token"); token != "" {
			return []string{token}, nil
		}
	}

	return []string{""}, nil
}

func acceptsQueryToken(r *http.Request) bool {
	if strings.EqualFold(r.Header.Get(echo.HeaderUpgrade), "websocket") {
		return true
	}

	return strings.Contains(r.URL.Path, "/socket.io")
}
