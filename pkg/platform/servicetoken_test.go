package platform

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// isolate points the runtime and config directories at fresh temp dirs and
// clears the package caches.
func isolate(t *testing.T) (runtimeDir, configDir string) {
	t.Helper()
	runtimeDir, configDir = t.TempDir(), t.TempDir()
	t.Setenv(EnvRuntimeDir, runtimeDir)
	t.Setenv(EnvConfigDir, configDir)
	storeToken("")
	tokenLoadedAt = tokenLoadedAt.AddDate(-1, 0, 0)
	portsMu.Lock()
	cachedPorts = nil
	portsMu.Unlock()
	return runtimeDir, configDir
}

func TestServiceTokenIsCreatedOncePrivatelyAndShared(t *testing.T) {
	isolate(t)

	var wg sync.WaitGroup
	tokens := make([]string, 16)
	for i := range tokens {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			tok, err := LoadOrCreateServiceToken()
			if err != nil {
				t.Error(err)
			}
			tokens[i] = tok
		}(i)
	}
	wg.Wait()

	for _, tok := range tokens {
		if tok != tokens[0] || len(tok) != 64 {
			t.Fatalf("services disagree on the token: %q vs %q", tok, tokens[0])
		}
	}
	info, err := os.Stat(ServiceTokenFile())
	if err != nil {
		t.Fatal(err)
	}
	// Root and the 6dainas group (the non-root services, #24); nobody else.
	if info.Mode().Perm() != 0o640 {
		t.Fatalf("token file mode = %v, want 0640", info.Mode().Perm())
	}
	if leftovers, _ := filepath.Glob(filepath.Join(RuntimeDir(), ".service-token-*")); len(leftovers) != 0 {
		t.Fatalf("temporary files left behind: %v", leftovers)
	}
}

func TestIsTrustedServiceRequest(t *testing.T) {
	isolate(t)
	tok, err := LoadOrCreateServiceToken()
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name   string
		header string
		realIP string
		want   bool
	}{
		{"service on loopback with token", tok, "127.0.0.1", true},
		{"service on IPv6 loopback with token", tok, "::1", true},
		{"loopback without token (host-network app, local process)", "", "127.0.0.1", false},
		{"loopback with wrong token", "0000000000000000000000000000000000000000000000000000000000000000", "127.0.0.1", false},
		{"LAN client that somehow has the token", tok, "192.168.1.50", false},
		{"unparseable address", tok, "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsTrustedServiceRequest(tt.header, tt.realIP); got != tt.want {
				t.Fatalf("IsTrustedServiceRequest = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestTokenRegeneratedWhileRunning(t *testing.T) {
	isolate(t)
	old, _ := LoadOrCreateServiceToken()
	if err := os.Remove(ServiceTokenFile()); err != nil {
		t.Fatal(err)
	}
	storeToken("")
	tokenLoadedAt = tokenLoadedAt.AddDate(-1, 0, 0)
	fresh, err := LoadOrCreateServiceToken()
	if err != nil || fresh == old {
		t.Fatalf("expected a new token, got %q (err %v)", fresh, err)
	}
	storeToken(old) // this process still holds the old one
	tokenLoadedAt = tokenLoadedAt.AddDate(-1, 0, 0)
	if !IsTrustedServiceRequest(fresh, "127.0.0.1") {
		t.Fatal("a service using the regenerated token should be accepted after reload")
	}
}

func TestTransportOnlySendsTokenToServicePorts(t *testing.T) {
	runtimeDir, configDir := isolate(t)
	tok, _ := LoadOrCreateServiceToken()

	var mu sync.Mutex
	seen := map[string]string{}
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen[r.Host] = r.Header.Get(ServiceTokenHeader)
		mu.Unlock()
	})
	service := httptest.NewServer(handler)  // a 6DAiNAS service (address file below)
	routed := httptest.NewServer(handler)   // a service known only from routes.json
	gateway := httptest.NewServer(handler)  // the public gateway port (gateway.ini)
	stranger := httptest.NewServer(handler) // some other program on localhost
	for _, s := range []*httptest.Server{service, routed, gateway, stranger} {
		defer s.Close()
	}
	port := func(s *httptest.Server) string { u, _ := url.Parse(s.URL); return u.Port() }

	if err := os.WriteFile(filepath.Join(runtimeDir, "message-bus.url"), []byte(service.URL), 0o644); err != nil {
		t.Fatal(err)
	}
	routes := fmt.Sprintf(`{"/v2/app_management":%q}`, routed.URL)
	if err := os.WriteFile(filepath.Join(runtimeDir, "routes.json"), []byte(routes), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(configDir, "gateway.ini"), []byte("[common]\nruntimepath=/x\n\n[gateway]\nport="+port(gateway)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	client := &http.Client{Transport: &serviceTokenTransport{base: http.DefaultTransport}}
	for _, s := range []*httptest.Server{service, routed, gateway, stranger} {
		resp, err := client.Get(s.URL + "/probe")
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
	}

	host := func(s *httptest.Server) string { u, _ := url.Parse(s.URL); return u.Host }
	for name, s := range map[string]*httptest.Server{"address-file service": service, "routes.json service": routed, "gateway": gateway} {
		if seen[host(s)] != tok {
			t.Errorf("%s did not receive the service token", name)
		}
	}
	if seen[host(stranger)] != "" {
		t.Error("an unrelated program on localhost received the service token")
	}
	if IsServiceAddress(&url.URL{Scheme: "http", Host: "192.168.1.20:" + port(service)}) {
		t.Error("a LAN address must never count as a service address")
	}
}
