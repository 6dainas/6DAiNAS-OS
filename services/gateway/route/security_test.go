package route

import (
	"bufio"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/IceWhaleTech/CasaOS-Common/model"
	"github.com/IceWhaleTech/CasaOS-Gateway/service"
)

// newTestGateway starts a gateway in front of upstream, routed at /v1 and /.
func newTestGateway(t *testing.T, upstream http.Handler, allowedOrigins ...string) *httptest.Server {
	t.Helper()
	backend := httptest.NewServer(upstream)
	t.Cleanup(backend.Close)

	state := service.NewState()
	if err := state.SetRuntimePath(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	management := service.NewManagementService(state)
	for _, p := range []string{"/v1", "/"} {
		if err := management.CreateRoute(&model.Route{Path: p, Target: backend.URL}); err != nil {
			t.Fatal(err)
		}
	}

	g := &GatewayRoute{management: management, allowedOrigins: allowedOrigins}
	gateway := httptest.NewServer(g.GetRoute())
	t.Cleanup(gateway.Close)
	return gateway
}

// A service that, like echo with AllowOrigins: []string{}, answers every
// origin with a wildcard and tries to set its own framing policy.
func permissiveUpstream(hits *int32) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(hits, 1)
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("X-Frame-Options", "ALLOWALL")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		_, _ = io.WriteString(w, `{"ok":true}`)
	})
}

func TestGatewayRefusesCrossOriginRequests(t *testing.T) {
	var hits int32
	gateway := newTestGateway(t, permissiveUpstream(&hits), "https://nas.example.com")
	self := gateway.URL // http://127.0.0.1:port

	cases := []struct {
		name          string
		method        string
		origin        string
		forwardedHost string
		upgrade       bool
		want          int
	}{
		{"no Origin (curl, navigation, same-origin GET)", "GET", "", "", false, http.StatusOK},
		{"same origin", "POST", self, "", false, http.StatusOK},
		{"same origin, different case", "POST", strings.ToUpper(self), "", false, http.StatusOK},
		{"configured origin", "POST", "https://nas.example.com", "", false, http.StatusOK},
		{"reverse proxy reporting X-Forwarded-Host", "POST", "https://files.example.org", "files.example.org", false, http.StatusOK},
		{"other website, simple POST (CSRF)", "POST", "https://evil.example", "", false, http.StatusForbidden},
		{"other website, CORS read", "GET", "https://evil.example", "", false, http.StatusForbidden},
		{"other website, preflight", "OPTIONS", "https://evil.example", "", false, http.StatusForbidden},
		{"other website, websocket handshake", "GET", "https://evil.example", "", true, http.StatusForbidden},
		{"other port on this host (an app)", "POST", "http://127.0.0.1:1", "", false, http.StatusForbidden},
		{"sandboxed frame or file:// page", "POST", "null", "", false, http.StatusForbidden},
		{"non-web scheme", "POST", "chrome-extension://abc", "", false, http.StatusForbidden},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			before := atomic.LoadInt32(&hits)
			req, _ := http.NewRequest(c.method, gateway.URL+"/v1/users/register", strings.NewReader("{}"))
			if c.origin != "" {
				req.Header.Set("Origin", c.origin)
			}
			if c.forwardedHost != "" {
				req.Header.Set("X-Forwarded-Host", c.forwardedHost)
			}
			if c.upgrade {
				req.Header.Set("Connection", "Upgrade")
				req.Header.Set("Upgrade", "websocket")
			}
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			res.Body.Close()
			if res.StatusCode != c.want {
				t.Fatalf("status = %d, want %d", res.StatusCode, c.want)
			}
			reached := atomic.LoadInt32(&hits) > before
			if reached != (c.want == http.StatusOK) {
				t.Fatalf("request reached the service = %v", reached)
			}
			if c.want == http.StatusForbidden && res.Header.Get("Access-Control-Allow-Origin") != "" {
				t.Fatalf("refused response still allows origin %q", res.Header.Get("Access-Control-Allow-Origin"))
			}
		})
	}
}

func TestGatewaySetsSecurityHeadersOnEveryResponse(t *testing.T) {
	var hits int32
	gateway := newTestGateway(t, permissiveUpstream(&hits))

	cases := map[string]struct {
		path   string
		origin string
	}{
		"UI page":           {"/", ""},
		"API response":      {"/v1/sys/version", ""},
		"gateway ping":      {"/ping", ""},
		"refused (foreign)": {"/v1/sys/version", "https://evil.example"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			req, _ := http.NewRequest("GET", gateway.URL+c.path, nil)
			if c.origin != "" {
				req.Header.Set("Origin", c.origin)
			}
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			res.Body.Close()

			csp := res.Header.Get("Content-Security-Policy")
			for _, directive := range []string{"frame-ancestors 'self'", "object-src 'none'", "base-uri 'self'", "default-src 'self'"} {
				if !strings.Contains(csp, directive) {
					t.Errorf("CSP %q lacks %q", csp, directive)
				}
			}
			if strings.Contains(csp, "script-src 'self' 'unsafe-inline'") {
				t.Errorf("CSP allows inline scripts: %q", csp)
			}
			for header, want := range map[string]string{
				"X-Frame-Options":        "SAMEORIGIN",
				"X-Content-Type-Options": "nosniff",
				"Referrer-Policy":        "no-referrer",
			} {
				if got := res.Header.Values(header); len(got) != 1 || got[0] != want {
					t.Errorf("%s = %q, want exactly [%q]", header, got, want)
				}
			}
		})
	}
}

// A service may tighten the policy for a page it serves itself.
func TestGatewayKeepsAServiceOwnCSP(t *testing.T) {
	gateway := newTestGateway(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'none'")
		_, _ = io.WriteString(w, "ok")
	}))
	res, err := http.Get(gateway.URL + "/v1/recover/x")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if got := res.Header.Values("Content-Security-Policy"); len(got) != 1 || got[0] != "default-src 'none'" {
		t.Fatalf("CSP = %q", got)
	}
	if got := res.Header.Get("X-Frame-Options"); got != "SAMEORIGIN" {
		t.Fatalf("X-Frame-Options = %q", got)
	}
}

// The header wrapper must not break websocket proxying, which needs to
// hijack the client connection.
func TestGatewayStillProxiesWebsocketUpgrades(t *testing.T) {
	upstream := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
			http.Error(w, "upgrade required", http.StatusUpgradeRequired)
			return
		}
		conn, brw, err := http.NewResponseController(w).Hijack()
		if err != nil {
			t.Errorf("upstream hijack: %v", err)
			return
		}
		defer conn.Close()
		_, _ = brw.WriteString("HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n\r\nhello")
		_ = brw.Flush()
	})
	gateway := newTestGateway(t, upstream)

	conn, err := net.Dial("tcp", strings.TrimPrefix(gateway.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	host := strings.TrimPrefix(gateway.URL, "http://")
	_, _ = io.WriteString(conn, "GET /v1/ws HTTP/1.1\r\nHost: "+host+"\r\nOrigin: "+gateway.URL+
		"\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n\r\n")

	br := bufio.NewReader(conn)
	res, err := http.ReadResponse(br, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusSwitchingProtocols {
		t.Fatalf("status = %d, want 101", res.StatusCode)
	}
	payload := make([]byte, 5)
	if _, err := io.ReadFull(br, payload); err != nil || string(payload) != "hello" {
		t.Fatalf("payload = %q, %v", payload, err)
	}
}

func TestParseAllowedOrigins(t *testing.T) {
	got := parseAllowedOrigins(" https://nas.example.com/, http://10.0.0.2:8080 ftp://x  not-a-url")
	want := []string{"https://nas.example.com", "http://10.0.0.2:8080"}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("parseAllowedOrigins = %q, want %q", got, want)
	}
}
