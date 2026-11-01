package v1

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
)

func init() {
	logger.LogInitConsoleOnly()
}

func TestValidateProxyURL(t *testing.T) {
	allowed := []string{
		"https://os-blog.6dainas.cloud/feed/tag/dashboard/?key=abc",
		"https://OS-BLOG.6dainas.cloud/feed",
		"https://os-blog.6dainas.cloud:443/feed",
	}
	refused := []string{
		"http://os-blog.6dainas.cloud/feed",             // not https
		"https://os-blog.6dainas.cloud:8443/feed",       // other port
		"https://os-blog.6dainas.cloud.evil.example/",   // suffix trick
		"https://evil.example/os-blog.6dainas.cloud",    // path trick
		"https://user:pw@os-blog.6dainas.cloud/feed",    // credentials
		"https://evil.example#@os-blog.6dainas.cloud/",  // fragment trick
		"https:os-blog.6dainas.cloud",                   // opaque
		"//os-blog.6dainas.cloud/feed",                  // no scheme
		"", "not a url", "ftp://os-blog.6dainas.cloud/", // junk
	}
	for _, raw := range allowed {
		if _, err := validateProxyURL(raw); err != nil {
			t.Errorf("%q refused: %v", raw, err)
		}
	}
	for _, raw := range refused {
		if _, err := validateProxyURL(raw); err == nil {
			t.Errorf("%q allowed", raw)
		}
	}
}

// useProxyTarget points the proxy at a local TLS test server, standing in
// for the news feed host.
func useProxyTarget(t *testing.T, server *httptest.Server, client *http.Client) string {
	t.Helper()
	u, _ := url.Parse(server.URL)
	oldHosts, oldClient := proxyAllowedHosts, proxyHTTPClient
	proxyAllowedHosts = []string{u.Host}
	if client != nil {
		proxyHTTPClient = client
	}
	t.Cleanup(func() { proxyAllowedHosts, proxyHTTPClient = oldHosts, oldClient })
	return server.URL
}

func TestSystemProxyFetchesTheFeedAsPlainText(t *testing.T) {
	feed := `<?xml version="1.0"?><rss><channel><item><title>Hi</title></item></channel></rss>`
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(feed))
	}))
	defer server.Close()
	client := server.Client()
	client.CheckRedirect = checkProxyRedirect
	base := useProxyTarget(t, server, client)

	rec := callSystemProxy(t, base+"/feed/tag/dashboard/")
	if rec.Code != http.StatusOK || rec.Body.String() != feed {
		t.Fatalf("status %d body %q", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/plain; charset=utf-8" {
		t.Fatalf("Content-Type = %q, remote content must not be served as HTML", ct)
	}
}

func TestSystemProxyDoesNotFollowRedirectsOffTheAllowList(t *testing.T) {
	var internalHits int32
	internal := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&internalHits, 1)
	}))
	defer internal.Close()
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, internal.URL+"/secret", http.StatusFound)
	}))
	defer server.Close()
	client := server.Client()
	client.CheckRedirect = checkProxyRedirect
	base := useProxyTarget(t, server, client)

	rec := callSystemProxy(t, base+"/feed")
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want 502", rec.Code)
	}
	if atomic.LoadInt32(&internalHits) != 0 {
		t.Fatal("redirect to an internal address was followed")
	}
}

// Even an allowed name is refused when it resolves to a local address
// (DNS rebinding): the check runs on the dialled IP.
func TestSystemProxyRefusesAllowedNameThatResolvesLocally(t *testing.T) {
	var hits int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
	}))
	defer server.Close()
	u, _ := url.Parse(server.URL)
	oldHosts := proxyAllowedHosts
	proxyAllowedHosts = []string{"localhost:" + u.Port()}
	t.Cleanup(func() { proxyAllowedHosts = oldHosts })

	rec := callSystemProxy(t, "https://localhost:"+u.Port()+"/feed")
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want 502", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "127.0.0.1") || atomic.LoadInt32(&hits) != 0 {
		t.Fatalf("request reached the local server or leaked details: %q", rec.Body.String())
	}
}

func TestSystemProxyLimitsResponseSize(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(strings.Repeat("a", proxyMaxBodyBytes+1)))
	}))
	defer server.Close()
	base := useProxyTarget(t, server, server.Client())

	if rec := callSystemProxy(t, base+"/big"); rec.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want 502", rec.Code)
	}
}
