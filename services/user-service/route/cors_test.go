package route

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// The user service must not let other websites read its responses: with
// `AllowOrigins: []string{}` echo answered every origin with
// `Access-Control-Allow-Origin: *` (#19).
func TestUserRouterDoesNotAllowOtherOrigins(t *testing.T) {
	router := InitRouter()
	for _, r := range []struct{ method, path string }{
		{http.MethodOptions, "/v1/users/login"},
		{http.MethodOptions, "/v1/users/register"},
		{http.MethodOptions, "/v1/users/current"},
	} {
		req := httptest.NewRequest(r.method, r.path, nil)
		req.Header.Set("Origin", "https://evil.example")
		req.Header.Set("Access-Control-Request-Method", http.MethodPost)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
			t.Errorf("%s %s: Access-Control-Allow-Origin = %q", r.method, r.path, got)
		}
	}
}
