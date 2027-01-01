package route

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"github.com/IceWhaleTech/CasaOS-Common/utils/jwt"
	"github.com/labstack/echo/v4"
)

// status sends an authenticated GET and returns the status code. A handler
// that panics (services aren't set up in these tests) got past
// authentication, and counts as 500.
func status(router http.Handler, path, authorization string, cookie *http.Cookie) (code int) {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	defer func() {
		if recover() != nil {
			code = http.StatusInternalServerError
		}
	}()
	router.ServeHTTP(rec, req)
	return rec.Code
}

// A refresh token (7 days) used to be accepted wherever an access token
// (3 hours) was (#18).
func TestCoreAPIRefusesRefreshTokens(t *testing.T) {
	key := testSigningKey(t)
	isolateTokenState(t)
	router := InitV1Router()
	refresh, _ := jwt.GetRefreshToken("admin", key, 1)
	access, _ := jwt.GetAccessToken("admin", key, 1)

	// Any authenticated answer will do; 401 means the token was refused.
	const path = "/v1/folder?path=%2Fetc"
	if code := status(router, path, refresh, nil); code != http.StatusUnauthorized {
		t.Errorf("refresh token on /v1: status %d, want 401", code)
	}
	if code := status(router, path, access, nil); code == http.StatusUnauthorized {
		t.Errorf("access token on /v1: status %d", code)
	}
	v2 := InitV2Router()
	if code := status(v2, V2APIPath+"/health/services", refresh, nil); code != http.StatusUnauthorized {
		t.Errorf("refresh token on /v2: status %d, want 401", code)
	}
}

// Tokens in query strings were written to the access log, which
// /v1/sys/logs serves (#18).
func TestCoreAPIAccessLogLeavesOutQueryStrings(t *testing.T) {
	for name, h := range map[string]http.Handler{"v1": InitV1Router(), "v2": InitV2Router()} {
		e, ok := h.(platform.AuditedHandler).Unwrap().(*echo.Echo)
		if !ok {
			t.Fatalf("%s router is not *echo.Echo", name)
		}
		var buf bytes.Buffer
		e.Logger.SetOutput(&buf)
		status(e, "/ping?token=SECRET-TOKEN-IN-URL&password=SECRET-SSH-PASSWORD", "", nil)
		if !strings.Contains(buf.String(), "/ping") {
			t.Fatalf("%s: nothing logged: %q", name, buf.String())
		}
		if strings.Contains(buf.String(), "SECRET") {
			t.Errorf("%s access log contains the query string: %s", name, buf.String())
		}
	}
}

// /v3/file took the access token from `?token=` (#18).
func TestV3FileTakesNoTokenFromTheURL(t *testing.T) {
	key := testSigningKey(t)
	isolateTokenState(t)
	root := t.TempDir()
	useRouteDataRoot(t, root)
	file := filepath.Join(root, "movie.txt")
	_ = os.WriteFile(file, []byte("ok"), 0o644)
	access, _ := jwt.GetAccessToken("admin", key, 1)
	refresh, _ := jwt.GetRefreshToken("admin", key, 1)
	handler := InitFile()

	if code := status(handler, "/v3/file?token="+url.QueryEscape(access)+"&path="+url.QueryEscape(file), "", nil); code != http.StatusUnauthorized {
		t.Errorf("token in the URL: status %d, want 401", code)
	}
	if code := status(handler, "/v3/file?path="+url.QueryEscape(file), refresh, nil); code != http.StatusUnauthorized {
		t.Errorf("refresh token: status %d, want 401", code)
	}
	if code := status(handler, "/v3/file?path="+url.QueryEscape(file), access, nil); code != http.StatusOK {
		t.Errorf("access token in the header: status %d", code)
	}
}
