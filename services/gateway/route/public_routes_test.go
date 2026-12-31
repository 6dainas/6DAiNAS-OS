package route

import (
	"crypto/ecdsa"
	"crypto/tls"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"github.com/IceWhaleTech/CasaOS-Common/external"
	"github.com/IceWhaleTech/CasaOS-Common/model"
	"github.com/IceWhaleTech/CasaOS-Common/utils/jwt"
	"github.com/IceWhaleTech/CasaOS-Gateway/service"
)

// testKey signs every token in this package's tests: the gateway keeps the
// user service's public key for a few seconds, so tests can't each use their
// own.
var testKey = sync.OnceValues(jwtKeyPair)

type keyPair struct {
	private *ecdsa.PrivateKey
	jwks    []byte
}

func jwtKeyPair() (keyPair, error) {
	priv, pub, err := jwt.GenerateKeyPair()
	if err != nil {
		return keyPair{}, err
	}
	jwks, err := jwt.GenerateJwksJSON(pub)
	return keyPair{priv, jwks}, err
}

// serveTestKey stands in for the user service: it serves the public key and
// writes its address to the runtime directory.
func serveTestKey(t *testing.T, runtimePath string) *ecdsa.PrivateKey {
	t.Helper()
	pair, err := testKey()
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(jwt.JWKSHandler(pair.jwks))
	t.Cleanup(server.Close)
	if err := os.WriteFile(filepath.Join(runtimePath, external.UserServiceAddressFilename), []byte(server.URL), 0o600); err != nil {
		t.Fatal(err)
	}
	return pair.private
}

// securedGateway is a gateway with every core service registered. It returns
// an admin's and a regular user's access token, a function that stops one
// service, and one that reads a header of the last request a service got.
func securedGateway(t *testing.T) (gateway *GatewayRoute, admin, user string, stop func(), seen func(header string) string) {
	t.Helper()
	runtime := t.TempDir()
	t.Setenv(platform.EnvRuntimeDir, runtime)
	t.Setenv(platform.EnvDataDir, t.TempDir())
	t.Setenv(platform.EnvConfigDir, t.TempDir())

	priv := serveTestKey(t, runtime)
	if err := platform.SetUserRoles(map[int]string{1: platform.RoleAdmin, 2: platform.RoleUser}); err != nil {
		t.Fatal(err)
	}
	admin, _ = jwt.GetAccessToken("admin", priv, 1)
	user, _ = jwt.GetAccessToken("user", priv, 2)

	// The health check asks several services at once, so requests overlap.
	var mu sync.Mutex
	var last http.Header
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		last = r.Header.Clone()
	}))
	seen = func(header string) string {
		mu.Lock()
		defer mu.Unlock()
		return last.Get(header)
	}
	t.Cleanup(backend.Close)
	other := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(other.Close)

	state := service.NewState()
	_ = state.SetRuntimePath(runtime)
	management := service.NewManagementService(state)
	for path, target := range map[string]string{
		"/v2/casaos": backend.URL, "/doc/v2/casaos": backend.URL, "/v1/sys": backend.URL,
		"/v2/message_bus": backend.URL, "/v2/users": backend.URL, "/v2/app_management": backend.URL,
		"/v2/local_storage": other.URL,
	} {
		if err := management.CreateRoute(&model.Route{Path: path, Target: target}); err != nil {
			t.Fatal(err)
		}
	}
	gateway = NewGatewayRoute(management)
	return gateway, admin, user, other.Close, seen
}

func ask(g *GatewayRoute, path, token string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, path, nil)
	r.RemoteAddr = "192.0.2.10:40000"
	if token != "" {
		r.Header.Set("Authorization", token)
	}
	rec := httptest.NewRecorder()
	g.GetRoute().ServeHTTP(rec, r)
	return rec
}

func TestHealthzAndDocs(t *testing.T) {
	gateway, admin, user, stop, seen := securedGateway(t)

	for name, c := range map[string]struct {
		token string
		want  int
	}{"anonymous": {"", http.StatusUnauthorized}, "user": {user, http.StatusUnauthorized}, "admin": {admin, http.StatusOK}} {
		if rec := ask(gateway, "/doc/v2/casaos", c.token); rec.Code != c.want {
			t.Errorf("API reference as %s: %d, want %d", name, rec.Code, c.want)
		}
	}

	if rec := ask(gateway, "/healthz", ""); rec.Code != http.StatusOK || rec.Body.String() != "{\"status\":\"ok\"}\n" {
		t.Errorf("healthy: %d %s", rec.Code, rec.Body)
	}
	stop()
	gateway.health = service.NewHealth(gateway.management) // drop the cached result
	if rec := ask(gateway, "/healthz", ""); rec.Code != http.StatusServiceUnavailable || rec.Body.String() != "{\"status\":\"degraded\"}\n" {
		t.Errorf("one service down: %d %s", rec.Code, rec.Body)
	}
	var body struct{ Services map[string]string }
	if err := json.Unmarshal(ask(gateway, "/healthz", admin).Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Services) != 6 || body.Services["local-storage"] != "down" || body.Services["core-api"] != "ok" || body.Services["gateway"] != "ok" {
		t.Errorf("services for an admin: %v", body.Services)
	}

	// Over HTTPS the services learn about it, and HSTS only if asked for.
	r := httptest.NewRequest(http.MethodGet, "/v1/sys/x", nil)
	r.TLS = &tls.ConnectionState{}
	rec := httptest.NewRecorder()
	gateway.GetRoute().ServeHTTP(rec, r)
	if seen("X-Forwarded-Proto") != "https" || rec.Header().Get("Strict-Transport-Security") != "" {
		t.Errorf("X-Forwarded-Proto %q, HSTS %q", seen("X-Forwarded-Proto"), rec.Header().Get("Strict-Transport-Security"))
	}
	gateway.hsts = true
	rec = httptest.NewRecorder()
	gateway.GetRoute().ServeHTTP(rec, r)
	if rec.Header().Get("Strict-Transport-Security") == "" {
		t.Error("no HSTS header although it is on")
	}
}
