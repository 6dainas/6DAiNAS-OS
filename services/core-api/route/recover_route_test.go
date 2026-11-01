package route

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
)

// The OAuth callback is reachable without a token, so on its own it must
// refuse requests that don't carry a state issued to a logged-in user:
// a LAN attacker or a CSRF link must not get the NAS to mount their cloud
// drive (#21).
func TestRecoverCallbackRefusesRequestsWithoutAValidState(t *testing.T) {
	logger.LogInitConsoleOnly()
	router := InitV1Router()
	for _, path := range []string{
		"/v1/recover/GoogleDrive?code=attacker-code",
		"/v1/recover/Dropbox/?code=attacker-code",
		"/v1/recover/Onedrive/0123456789abcdef0123456789abcdef/?code=attacker-code",
	} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusForbidden {
			t.Errorf("%s: status = %d, want 403", path, rec.Code)
		}
	}
}
