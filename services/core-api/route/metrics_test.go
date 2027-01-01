package route

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The settings hand out the token, so they need a signed-in admin (#198).
func TestMetricsSettingsNeedASession(t *testing.T) {
	testSigningKey(t)
	router := InitV1Router()
	for _, request := range []string{"GET /v1/sys/metrics", "PUT /v1/sys/metrics", "POST /v1/sys/metrics/token"} {
		method, path, _ := strings.Cut(request, " ")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s: status %d", request, rec.Code)
		}
	}
}
