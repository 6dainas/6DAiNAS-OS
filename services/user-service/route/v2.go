package route

import (
	"crypto/ecdsa"
	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	echojwt "github.com/labstack/echo-jwt/v4"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/IceWhaleTech/CasaOS-Common/utils/jwt"
	codegen "github.com/IceWhaleTech/CasaOS-UserService/codegen/user_service"
	v1 "github.com/IceWhaleTech/CasaOS-UserService/route/v1"
	v2 "github.com/IceWhaleTech/CasaOS-UserService/route/v2"
	"github.com/IceWhaleTech/CasaOS-UserService/service"
	"github.com/deepmap/oapi-codegen/pkg/middleware"
	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/labstack/echo/v4"
	echo_middleware "github.com/labstack/echo/v4/middleware"
)

var (
	_swagger *openapi3.T

	V2APIPath string
	V2DocPath string
)

func init() {
	swagger, err := codegen.GetSwagger()
	if err != nil {
		panic(err)
	}

	_swagger = swagger

	u, err := url.Parse(_swagger.Servers[0].URL)
	if err != nil {
		panic(err)
	}

	V2APIPath = strings.TrimRight(u.Path, "/")
	V2DocPath = "/doc" + V2APIPath
}

func InitV2Router() http.Handler {
	UserService := v2.NewUserService()

	e := echo.New()
	e.IPExtractor = platform.ClientIP

	// No CORS middleware: browsers reach this API only through the gateway,
	// which serves the UI from the same origin and refuses other origins (#19).

	e.Use(echo_middleware.Gzip())

	e.Use(echo_middleware.LoggerWithConfig(echo_middleware.LoggerConfig{Format: platform.AccessLogFormat}))

	e.Use(echojwt.WithConfig(echojwt.Config{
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
			if platform.CheckToken(claims.Issuer, platform.IssuerAccess, claims.ID, claims.RegisteredClaims.ID) != nil {
				return nil, echo.ErrUnauthorized
			}

			c.Request().Header.Set("user_id", strconv.Itoa(claims.ID))

			return claims, nil
		},
		TokenLookupFuncs: []echo_middleware.ValuesExtractor{
			func(c echo.Context) ([]string, error) {
				return []string{c.Request().Header.Get(echo.HeaderAuthorization)}, nil
			},
		},
	}))

	// The stored events tell what happens on the NAS, and deleting one hides
	// it from everyone: admins only, as in the other services (#122).
	e.Use(v1.RequireAdmin)

	e.Use(middleware.OapiRequestValidatorWithOptions(_swagger, &middleware.Options{Options: openapi3filter.Options{AuthenticationFunc: openapi3filter.NoopAuthenticationFunc}}))

	codegen.RegisterHandlersWithBaseURL(e, UserService, V2APIPath)

	// Who changed what goes into the audit log (#200).
	return platform.AuditHandler(e)
}

func InitV2DocRouter(docHTML string, docYAML string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == V2DocPath {
			if _, err := w.Write([]byte(docHTML)); err != nil {
				w.WriteHeader(http.StatusInternalServerError)
			}
			return
		}

		if r.URL.Path == V2DocPath+"/openapi.yaml" {
			if _, err := w.Write([]byte(docYAML)); err != nil {
				w.WriteHeader(http.StatusInternalServerError)
			}
		}
	})
}
