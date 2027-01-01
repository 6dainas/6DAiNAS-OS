package route

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"github.com/labstack/echo/v4"
)

// TestAuditedRoutesExist checks that every request of this service that the
// audit log lists (#200) has a route here, and leaves one entry when it is
// refused.
func TestAuditedRoutesExist(t *testing.T) {
	t.Setenv(platform.EnvDataDir, t.TempDir())
	t.Setenv(platform.EnvRuntimeDir, t.TempDir())
	checked := 0
	for _, prefix := range []string{"/v1/storage", "/v1/disks", "/v1/usb", "/v2/local_storage"} {
		router := v1Or2(prefix)
		for _, audited := range platform.AuditedRoutes() {
			method, path := audited[0], audited[1]
			if path != prefix && !strings.HasPrefix(path, prefix+"/") {
				continue
			}
			checked++
			if !hasRoute(router.Unwrap().(*echo.Echo), method, path) {
				t.Errorf("no route for %s %s", method, path)
			}
			before, _, _ := platform.ReadAudit(platform.AuditQuery{Limit: 1000})
			req := httptest.NewRequest(method, strings.ReplaceAll(path, "*", "x"), strings.NewReader("{}"))
			req.Header.Set("Content-Type", "application/json")
			router.ServeHTTP(httptest.NewRecorder(), req)
			after, _, err := platform.ReadAudit(platform.AuditQuery{Limit: 1000})
			if err != nil || len(after) != len(before)+1 || after[0].Result != platform.AuditRefused {
				t.Errorf("%s %s: %d new entries, %v", method, path, len(after)-len(before), err)
			}
		}
	}
	if checked != 11 {
		t.Errorf("checked %d routes, want 11", checked)
	}
}

func v1Or2(prefix string) platform.AuditedHandler {
	var h http.Handler
	if h = InitV1Router(); strings.HasPrefix(prefix, "/v2") {
		h = InitV2Router()
	}
	return h.(platform.AuditedHandler)
}

func hasRoute(e *echo.Echo, method, path string) bool {
	want := strings.Split(path, "/")
	for _, route := range e.Routes() {
		got := strings.Split(route.Path, "/")
		match := route.Method == method && len(got) == len(want)
		for i := 0; match && i < len(got); i++ {
			match = got[i] == want[i] || strings.HasPrefix(got[i], ":")
		}
		if match {
			return true
		}
	}
	return false
}
