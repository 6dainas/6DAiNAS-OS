package v1

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/labstack/echo/v4"
)

func callSystemProxy(t *testing.T, target string) *httptest.ResponseRecorder {
	t.Helper()
	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/v1/sys/proxy?url="+url.QueryEscape(target), nil)
	rec := httptest.NewRecorder()
	if err := GetSystemProxy(e.NewContext(req, rec)); err != nil {
		t.Fatalf("handler error: %v", err)
	}
	return rec
}

// /v1/sys/proxy must not fetch loopback, link-local, private or other
// hosts a caller picks (#23).
func TestSystemProxyRefusesInternalAndArbitraryURLs(t *testing.T) {
	var hits int32
	local := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		_, _ = w.Write([]byte("internal secret"))
	}))
	defer local.Close()

	targets := []string{
		local.URL + "/v1/users/current", // a 6DAiNAS service port on loopback
		strings.Replace(local.URL, "127.0.0.1", "localhost", 1),
		"http://169.254.169.254/latest/meta-data/iam/security-credentials/",
		"https://169.254.169.254/latest/meta-data/",
		"http://192.168.1.1/admin",
		"https://10.0.0.1/",
		"http://[::1]:8080/",
		"file:///etc/shadow",
		"https://example.com/",
	}
	for _, target := range targets {
		rec := callSystemProxy(t, target)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s: status = %d, want 400 (body %q)", target, rec.Code, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), "internal secret") {
			t.Errorf("%s: response leaked the internal page", target)
		}
	}
	if n := atomic.LoadInt32(&hits); n != 0 {
		t.Fatalf("internal server received %d requests", n)
	}
}
