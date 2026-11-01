package route

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// No core-api router may tell a browser that another website can read its
// responses: `AllowOrigins: []string{}` made echo answer every origin with
// `Access-Control-Allow-Origin: *` (#19).
func TestRoutersDoNotAllowOtherOrigins(t *testing.T) {
	routers := map[string]http.Handler{
		"v1": InitV1Router(),
		"v2": InitV2Router(),
	}
	requests := []struct {
		method, path string
	}{
		{http.MethodGet, "/ping"},
		{http.MethodGet, "/v1/sys/version/current"},
		{http.MethodOptions, "/v1/sys/state/off"},
		{http.MethodOptions, V2APIPath + "/health/services"},
	}
	for name, router := range routers {
		for _, r := range requests {
			req := httptest.NewRequest(r.method, r.path, nil)
			req.Header.Set("Origin", "https://evil.example")
			req.Header.Set("Access-Control-Request-Method", http.MethodPut)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
				t.Errorf("%s %s %s: Access-Control-Allow-Origin = %q", name, r.method, r.path, got)
			}
		}
	}
}
