package route

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	commonjwt "github.com/IceWhaleTech/CasaOS-Common/utils/jwt"
)

func TestCopilotRequiresJWTForLoopbackRequests(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/v1/copilot/status", nil)
	request.RemoteAddr = "127.0.0.1:41234"
	request.Header.Set("user_id", "1")
	recorder := httptest.NewRecorder()
	InitV1Router().ServeHTTP(recorder, request)
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("loopback request without JWT returned %d: %s", recorder.Code, recorder.Body.String())
	}
	var payload struct {
		Message string `json:"message"`
		Error   struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil || payload.Message == "" || payload.Error.Code != "unauthorized" {
		t.Fatalf("unexpected auth error: %s (%v)", recorder.Body.String(), err)
	}
}

func TestCopilotAcceptsAccessTokenAndRejectsRefreshToken(t *testing.T) {
	// Share the package's test key: core-api caches the first public key it
	// fetches, so a second key pair here would break other tests.
	privateKey := testSigningKey(t)
	isolateTokenState(t)

	accessToken, err := commonjwt.GenerateToken("tester", privateKey, 42, "casaos", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	refreshToken, err := commonjwt.GenerateToken("tester", privateKey, 42, "refresh", time.Hour)
	if err != nil {
		t.Fatal(err)
	}

	handler := InitV1Router()
	for _, test := range []struct {
		name  string
		token string
		want  int
	}{
		{name: "access", token: accessToken, want: http.StatusOK},
		{name: "refresh", token: refreshToken, want: http.StatusUnauthorized},
	} {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/v1/copilot/status", nil)
			request.RemoteAddr = "127.0.0.1:41234"
			request.Header.Set("Authorization", test.token)
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, request)
			if recorder.Code != test.want {
				t.Fatalf("got %d, want %d: %s", recorder.Code, test.want, recorder.Body.String())
			}
		})
	}
}
