package route

import (
	"context"
	"crypto/ecdsa"
	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	echojwt "github.com/labstack/echo-jwt/v4"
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
	e.IPExtractor = platform.ClientIP

	// No CORS middleware: browsers reach this API only through the gateway,
	// which serves the UI from the same origin and refuses other origins (#19).

	e.Use(echo_middleware.Gzip())
	e.Use(echo_middleware.Recover())
	e.Use(echo_middleware.LoggerWithConfig(echo_middleware.LoggerConfig{Format: accessLogFormat}))

	e.Use(echojwt.WithConfig(echojwt.Config{
		Skipper: authSkipper,
		ParseTokenFunc: func(c echo.Context, token string) (interface{}, error) {
			valid, claims, err := jwt.Validate(token, func() (*ecdsa.PublicKey, error) { return external.GetPublicKey(config.CommonInfo.RuntimePath) })
			if err != nil || !valid {
				return nil, echo.ErrUnauthorized
			}
			// Access tokens (or the session cookie's token on websocket and
			// socket.io requests) only, and not revoked (#18).
			if platform.CheckToken(claims.Issuer, platform.ExpectedIssuer(c.Get(platform.TokenSourceKey)), claims.ID, claims.RegisteredClaims.ID) != nil {
				return nil, echo.ErrUnauthorized
			}

			c.Request().Header.Set("user_id", strconv.Itoa(claims.ID))

			return claims, nil
		},
		TokenLookupFuncs: []echo_middleware.ValuesExtractor{tokenLookup},
	}))
	// Then the account's role (#17).
	e.Use(requireRole(authSkipper))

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

// accessLogFormat logs `${path}` instead of `${uri}`, so query strings are
// never written to the logs. Shared by every service (#18).
const accessLogFormat = platform.AccessLogFormat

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

// tokenLookup reads the access token from the Authorization header.
// Browsers cannot set headers on websocket connections, so the event
// websocket and socket.io authenticate with the HttpOnly session cookie
// instead. They used to pass the access token in a `token` query
// parameter, which put it in URLs (#18).
func tokenLookup(c echo.Context) ([]string, error) {
	if token := c.Request().Header.Get(echo.HeaderAuthorization); token != "" {
		return []string{token}, nil
	}

	if token := platform.BrowserCookieToken(c.Request()); token != "" {
		c.Set(platform.TokenSourceKey, platform.IssuerBrowser)
		return []string{token}, nil
	}

	return []string{""}, nil
}
