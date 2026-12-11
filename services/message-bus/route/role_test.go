package route

import (
	"crypto/ecdsa"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"github.com/IceWhaleTech/CasaOS-Common/external"
	"github.com/IceWhaleTech/CasaOS-Common/utils/jwt"
	"github.com/IceWhaleTech/CasaOS-MessageBus/codegen"
	"github.com/IceWhaleTech/CasaOS-MessageBus/config"
	"github.com/IceWhaleTech/CasaOS-MessageBus/service"
	"github.com/labstack/echo/v4"
)

// TestRequireRoleUnit checks the middleware on its own: admins pass, other
// roles and accounts with no role get 403, trusted services pass, and a
// request with neither claims nor trust gets 401.
func TestRequireRoleUnit(t *testing.T) {
	t.Setenv(platform.EnvDataDir, t.TempDir())
	if err := platform.SetUserRoles(map[int]string{1: platform.RoleAdmin, 2: platform.RoleUser}); err != nil {
		t.Fatal(err)
	}
	trusted := func(c echo.Context) bool { return c.Request().Header.Get("X-Test-Trusted") == "yes" }
	e := echo.New()
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			if id := c.Request().Header.Get("X-Test-User"); id != "" {
				n, _ := strconv.Atoi(id)
				c.Set("user", &jwt.Claims{ID: n})
			}
			return next(c)
		}
	})
	e.Use(requireRole(trusted))
	e.Any("/*", func(c echo.Context) error { return c.String(http.StatusOK, "ok") })

	for _, tc := range []struct {
		name, user, trusted string
		want                int
	}{
		{"admin", "1", "", http.StatusOK},
		{"user role", "2", "", http.StatusForbidden},
		{"no role on file", "3", "", http.StatusForbidden},
		{"user role, even with the trusted header", "2", "yes", http.StatusForbidden},
		{"trusted service", "", "yes", http.StatusOK},
		{"no claims, not trusted", "", "", http.StatusUnauthorized},
	} {
		req := httptest.NewRequest(http.MethodPost, "/anything", nil)
		if tc.user != "" {
			req.Header.Set("X-Test-User", tc.user)
		}
		if tc.trusted != "" {
			req.Header.Set("X-Test-Trusted", tc.trusted)
		}
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Errorf("%s: status %d, want %d", tc.name, rec.Code, tc.want)
		}
	}
}

var (
	roleKeyOnce sync.Once
	roleKey     *ecdsa.PrivateKey
	roleKeyErr  error
)

// roleSigningKey makes the service trust a fresh key pair, served as the
// user service's JWKS, and returns the private key to sign test tokens with.
func roleSigningKey(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	roleKeyOnce.Do(func() {
		priv, pub, err := jwt.GenerateKeyPair()
		if err != nil {
			roleKeyErr = err
			return
		}
		jwks, err := jwt.GenerateJwksJSON(pub)
		if err != nil {
			roleKeyErr = err
			return
		}
		server := httptest.NewServer(jwt.JWKSHandler(jwks)) // lives as long as the test binary
		dir, err := os.MkdirTemp("", "role-test-runtime-")
		if err != nil {
			roleKeyErr = err
			return
		}
		if err := os.WriteFile(filepath.Join(dir, external.UserServiceAddressFilename), []byte(server.URL), 0o600); err != nil {
			roleKeyErr = err
			return
		}
		config.CommonInfo.RuntimePath = dir
		roleKey = priv
	})
	if roleKeyErr != nil {
		t.Fatal(roleKeyErr)
	}
	return roleKey
}

// TestRoutersCheckTheRole sends real tokens through the service's routers:
// an admin gets past authentication and the role check, any other account
// is refused with 403 (#17).
func TestRoutersCheckTheRole(t *testing.T) {
	const roleRefusal = "role does not allow this"
	key := roleSigningKey(t)
	t.Setenv(platform.EnvDataDir, t.TempDir())
	if err := platform.SetUserRoles(map[int]string{1: platform.RoleAdmin, 2: platform.RoleUser}); err != nil {
		t.Fatal(err)
	}
	token := func(id int) string {
		tok, err := jwt.GetAccessToken("u"+strconv.Itoa(id), key, id)
		if err != nil {
			t.Fatal(err)
		}
		return tok
	}
	admin, user, noRole := token(1), token(2), token(3)

	swagger, err := codegen.GetSwagger()
	if err != nil {
		t.Fatal(err)
	}
	api, err := NewAPIRouter(swagger, &service.Services{})
	if err != nil {
		t.Fatal(err)
	}
	routers := []struct {
		path string
		h    http.Handler
	}{
		{"/v2/message_bus/role-check-probe", api},
	}
	for _, r := range routers {
		send := func(tok string) (int, string) {
			req := httptest.NewRequest(http.MethodGet, r.path, nil)
			req.RemoteAddr = "192.0.2.10:40000"
			req.Header.Set("Authorization", tok)
			rec := httptest.NewRecorder()
			r.h.ServeHTTP(rec, req)
			return rec.Code, rec.Body.String()
		}
		// The admin may still be refused by the route itself (a probe path
		// is unknown, a file path is outside the data folders), but never
		// by authentication or the role check.
		if code, body := send(admin); code == http.StatusUnauthorized || strings.Contains(body, roleRefusal) {
			t.Errorf("%s as admin: status %d: %s", r.path, code, body)
		}
		for name, tok := range map[string]string{"a non-admin": user, "an account with no role": noRole} {
			if code, body := send(tok); code != http.StatusForbidden || !strings.Contains(body, roleRefusal) {
				t.Errorf("%s as %s: status %d: %s, want the role refusal", r.path, name, code, body)
			}
		}
	}
}
