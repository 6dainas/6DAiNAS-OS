package route

// APIs for the admin pages of UI 2.0. They have their own router because
// most live next to /v2/users, not under it. Every route needs the owner or
// admin role, except the two that someone with an invitation uses.

import (
	"crypto/ecdsa"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"github.com/IceWhaleTech/CasaOS-Common/utils/jwt"
	v1 "github.com/IceWhaleTech/CasaOS-UserService/route/v1"
	"github.com/IceWhaleTech/CasaOS-UserService/service"
	echojwt "github.com/labstack/echo-jwt/v4"
	"github.com/labstack/echo/v4"
	echo_middleware "github.com/labstack/echo/v4/middleware"
)

// AuditAPIPath serves the audit log (#200).
const AuditAPIPath = "/v2/audit"

const (
	defaultAuditPage = 50
	maxAuditPage     = 200
)

// AdminAPIPaths are the paths to register with the gateway. /v2/users is
// registered already.
var AdminAPIPaths = []string{AuditAPIPath, "/v2/invitations", "/v2/roles", "/v2/sessions"}

// accountPath matches the accounts below /v2/users, which also has the stored
// events of the OpenAPI router.
var accountPath = regexp.MustCompile(`^/v2/users(/[0-9]+(/.*)?)?$`)

func isAdminAPI(path string) bool {
	for _, p := range AdminAPIPaths {
		if path == p || strings.HasPrefix(path, p+"/") {
			return true
		}
	}
	return accountPath.MatchString(path)
}

// WithAdminAPI serves the admin APIs, and everything else with next.
func WithAdminAPI(next http.Handler) http.Handler {
	admin := InitAdminRouter()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isAdminAPI(r.URL.Path) {
			admin.ServeHTTP(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// InitAdminRouter returns the router of the admin APIs.
func InitAdminRouter() http.Handler {
	e := echo.New()
	e.IPExtractor = platform.ClientIP
	e.Use(echo_middleware.Gzip(), echo_middleware.BodyLimit("64K"))
	// Path only: query strings never reach the logs (#18).
	e.Use(echo_middleware.LoggerWithConfig(echo_middleware.LoggerConfig{Format: platform.AccessLogFormat}))
	e.Use(adminsOnly)

	// Reading is all there is: no API changes or deletes entries.
	e.GET(AuditAPIPath, getAuditLog)
	addAccountRoutes(e)

	return platform.AuditHandler(e)
}

// adminsOnly guards every request, unknown paths too, except the routes in
// openRoutes.
func adminsOnly(next echo.HandlerFunc) echo.HandlerFunc {
	guarded := accessTokenOnly()(v1.RequireAdmin(next))
	return func(ctx echo.Context) error {
		ctx.Response().Header().Set(echo.HeaderCacheControl, "private, no-store")
		// Path is the route that matched, not what the client sent.
		if ctx.Request().Method == http.MethodPost && slices.Contains(openRoutes, ctx.Path()) {
			return next(ctx)
		}
		return guarded(ctx)
	}
}

// accessTokenOnly accepts an access token in the Authorization header, or
// another 6DAiNAS service.
func accessTokenOnly() echo.MiddlewareFunc {
	return echojwt.WithConfig(echojwt.Config{
		Skipper: func(c echo.Context) bool {
			return platform.IsTrustedServiceRequest(c.Request().Header.Get(platform.ServiceTokenHeader), c.RealIP())
		},
		ParseTokenFunc: func(c echo.Context, token string) (interface{}, error) {
			valid, claims, err := jwt.Validate(token, func() (*ecdsa.PublicKey, error) {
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
	})
}

// getAuditLog returns a page of the audit log, newest first. Query: limit,
// before (the last id of the previous page), action (one, or a group such
// as "user."), user and result.
func getAuditLog(ctx echo.Context) error {
	limit := defaultAuditPage
	if s := ctx.QueryParam("limit"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > maxAuditPage {
			return ctx.JSON(http.StatusBadRequest, map[string]string{"message": "limit must be between 1 and " + strconv.Itoa(maxAuditPage)})
		}
		limit = n
	}
	entries, more, err := platform.ReadAudit(platform.AuditQuery{
		Action: ctx.QueryParam("action"),
		User:   ctx.QueryParam("user"),
		Result: ctx.QueryParam("result"),
		Before: ctx.QueryParam("before"),
		Limit:  limit,
	})
	if err != nil {
		ctx.Logger().Error(err)
		return ctx.JSON(http.StatusInternalServerError, map[string]string{"message": "The audit log could not be read."})
	}
	if entries == nil {
		entries = []platform.AuditEntry{}
	}
	return ctx.JSON(http.StatusOK, map[string]any{
		"data":           entries,
		"more":           more,
		"retention_days": int(platform.AuditRetention.Hours() / 24),
	})
}
