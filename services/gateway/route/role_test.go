package route

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"github.com/IceWhaleTech/CasaOS-Common/external"
	"github.com/IceWhaleTech/CasaOS-Common/utils/jwt"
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

// TestGatewaySettingsNeedTheAdminRole sends real tokens to the gateway's
// settings routes: only an admin gets past the role check (#17).
func TestGatewaySettingsNeedTheAdminRole(t *testing.T) {
	defer setup(t)(t)
	priv, pub, err := jwt.GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	jwks, err := jwt.GenerateJwksJSON(pub)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(jwt.JWKSHandler(jwks))
	defer server.Close()
	if err := os.WriteFile(filepath.Join(_state.GetRuntimePath(), external.UserServiceAddressFilename), []byte(server.URL), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(platform.EnvDataDir, t.TempDir())
	if err := platform.SetUserRoles(map[int]string{1: platform.RoleAdmin, 2: platform.RoleUser}); err != nil {
		t.Fatal(err)
	}
	token := func(id int) string {
		tok, err := jwt.GetAccessToken("u"+strconv.Itoa(id), priv, id)
		if err != nil {
			t.Fatal(err)
		}
		return tok
	}
	const roleRefusal = "role does not allow this"
	for _, r := range []struct{ method, path string }{
		{http.MethodPut, "/v1/gateway/port"},
		{http.MethodPost, "/v1/gateway/routes"},
	} {
		send := func(tok string) (int, string) {
			req := httptest.NewRequest(r.method, r.path, bytes.NewBufferString("not json"))
			req.RemoteAddr = "192.0.2.10:40000"
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", tok)
			rec := httptest.NewRecorder()
			_router.ServeHTTP(rec, req)
			return rec.Code, rec.Body.String()
		}
		if code, body := send(token(1)); code == http.StatusUnauthorized || strings.Contains(body, roleRefusal) {
			t.Errorf("%s %s as admin: status %d: %s", r.method, r.path, code, body)
		}
		for _, id := range []int{2, 3} {
			if code, body := send(token(id)); code != http.StatusForbidden || !strings.Contains(body, roleRefusal) {
				t.Errorf("%s %s as account %d: status %d: %s, want the role refusal", r.method, r.path, id, code, body)
			}
		}
	}
}
