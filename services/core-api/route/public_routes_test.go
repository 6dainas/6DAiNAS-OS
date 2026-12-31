package route

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// These answered anyone on the network (#40).
func TestSystemInfoNeedsASession(t *testing.T) {
	testSigningKey(t)
	router := InitV1Router()
	for path, want := range map[string]int{
		"/v1/sys/debug":           http.StatusUnauthorized,
		"/v1/sys/version":         http.StatusUnauthorized,
		"/v1/sys/version/check":   http.StatusUnauthorized,
		"/v1/sys/version/current": http.StatusUnauthorized,
		"/ping":                   http.StatusOK,
	} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != want {
			t.Errorf("%s: status %d, want %d", path, rec.Code, want)
		}
	}
}
