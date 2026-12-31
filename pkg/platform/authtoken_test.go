package platform

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

// isolateRevocations points the revocation file at a fresh data folder.
func isolateRevocations(t *testing.T) {
	t.Helper()
	t.Setenv(EnvDataDir, t.TempDir())
	revMu.Lock()
	revCheckedAt = time.Time{}
	revMu.Unlock()
}

func TestCheckTokenRequiresTheRightType(t *testing.T) {
	isolateRevocations(t)
	jti := TokenID(0, "s1")
	cases := []struct {
		issuer, want string
		ok           bool
	}{
		{IssuerAccess, IssuerAccess, true},
		{IssuerRefresh, IssuerAccess, false}, // a 7-day refresh token on an API route
		{IssuerBrowser, IssuerAccess, false}, // the cookie's token in a header
		{IssuerAccess, IssuerBrowser, false}, // an access token in the cookie
		{IssuerBrowser, IssuerBrowser, true},
		{IssuerRefresh, IssuerRefresh, true},
		{"", IssuerAccess, false},
	}
	for _, c := range cases {
		err := CheckToken(c.issuer, c.want, 1, jti)
		if (err == nil) != c.ok {
			t.Errorf("issuer %q for %q: err = %v", c.issuer, c.want, err)
		}
	}
}

func TestLogoutRevokesOnlyThatSession(t *testing.T) {
	isolateRevocations(t)
	a, b := TokenID(TokenVersion(1), "session-a"), TokenID(TokenVersion(1), "session-b")
	if err := RevokeSession("session-a", time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := CheckToken(IssuerAccess, IssuerAccess, 1, a); !errors.Is(err, ErrTokenRevoked) {
		t.Errorf("logged-out session: err = %v", err)
	}
	if err := CheckToken(IssuerRefresh, IssuerRefresh, 1, a); !errors.Is(err, ErrTokenRevoked) {
		t.Errorf("logged-out session's refresh token: err = %v", err)
	}
	if err := CheckToken(IssuerAccess, IssuerAccess, 1, b); err != nil {
		t.Errorf("other session: err = %v", err)
	}
}

func TestRevokingAUserRevokesAllTheirTokens(t *testing.T) {
	isolateRevocations(t)
	old := TokenID(TokenVersion(1), "s")
	legacy := "" // tokens issued before #18 carry no jti
	other := TokenID(TokenVersion(2), "s2")
	v, err := RevokeUserTokens(1)
	if err != nil || v != 1 {
		t.Fatalf("RevokeUserTokens = %d, %v", v, err)
	}
	for _, jti := range []string{old, legacy} {
		if err := CheckToken(IssuerAccess, IssuerAccess, 1, jti); !errors.Is(err, ErrTokenRevoked) {
			t.Errorf("jti %q after revocation: err = %v", jti, err)
		}
	}
	if err := CheckToken(IssuerAccess, IssuerAccess, 1, TokenID(TokenVersion(1), "s")); err != nil {
		t.Errorf("token issued after the revocation: err = %v", err)
	}
	if err := CheckToken(IssuerAccess, IssuerAccess, 2, other); err != nil {
		t.Errorf("another user's token: err = %v", err)
	}
	if err := CheckToken(IssuerAccess, IssuerAccess, 1, "x.s"); err == nil {
		t.Error("malformed jti accepted")
	}
}

// The user service writes the file; every other service must notice
// within about a second.
func TestRevocationWrittenByAnotherProcessIsSeen(t *testing.T) {
	isolateRevocations(t)
	jti := TokenID(0, "s")
	if err := CheckToken(IssuerAccess, IssuerAccess, 7, jti); err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(revocationState{Users: map[string]int64{"7": 1}, Sessions: map[string]int64{}})
	if err := os.MkdirAll(DataDir()+"/auth", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(TokenRevocationFile(), data, 0o600); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for CheckToken(IssuerAccess, IssuerAccess, 7, jti) == nil {
		if time.Now().After(deadline) {
			t.Fatal("revocation written by another process not seen")
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func TestRevocationFileIsPrivate(t *testing.T) {
	isolateRevocations(t)
	if err := RevokeSession("s", time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(TokenRevocationFile())
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v, want 0600", info.Mode().Perm())
	}
}

func TestBrowserCookieOnlyOnAllowListedRoutes(t *testing.T) {
	allowed := []struct{ method, path string }{
		{"GET", "/v3/file"},
		{"GET", "/v1/batch"},
		{"GET", "/v1/image"},
		{"GET", "/v1/users/avatar"},
		{"GET", "/v1/users/image"},
		{"GET", "/doc/v2/casaos"},
		{"GET", "/v1doc/v1/app_management"},
		{"GET", "/v1/sys/wsssh"},
		{"GET", "/v1/file/ws"},
		{"GET", "/v2/casaos/health/logs"},
		{"GET", "/v1/container/abc123/terminal"},
		{"GET", "/v2/message_bus/event/casaos"},
		{"GET", "/v2/message_bus/socket.io/"},
		{"POST", "/v2/message_bus/socket.io/"},
	}
	refused := []struct{ method, path string }{
		{"DELETE", "/v1/batch"},     // delete files
		{"POST", "/v1/batch/task"},  // copy/move
		{"PUT", "/v1/file"},         // write
		{"GET", "/v1/file/content"}, // read through the JSON API
		{"GET", "/v1/users/current"},
		{"DELETE", "/v1/users/current/image"},
		{"GET", "/v1/users/name"},
		{"GET", "/doc/"},
		{"PUT", "/v1/sys/state/off"},
		{"GET", "/v1/container/terminal"},
		{"GET", "/v1/container//terminal"},
		{"GET", "/v2/message_bus/event/"},
		{"POST", "/v2/message_bus/event/x/y"},
		{"GET", "/v3/filex"},
	}
	for _, r := range allowed {
		if !BrowserCookieAllowed(r.method, r.path) {
			t.Errorf("%s %s refused", r.method, r.path)
		}
	}
	for _, r := range refused {
		if BrowserCookieAllowed(r.method, r.path) {
			t.Errorf("%s %s allowed", r.method, r.path)
		}
	}

	req := httptest.NewRequest("DELETE", "/v1/batch", nil)
	req.AddCookie(&http.Cookie{Name: BrowserCookieName, Value: "t"})
	if BrowserCookieToken(req) != "" {
		t.Error("cookie returned for a route that doesn't accept it")
	}
}

func TestBrowserCookieAttributes(t *testing.T) {
	c := NewBrowserCookie("t", time.Hour, true)
	if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteStrictMode || c.Path != "/" || c.MaxAge != 3600 {
		t.Fatalf("cookie = %+v", c)
	}
	if ClearBrowserCookie(false).MaxAge >= 0 {
		t.Fatal("clearing cookie doesn't expire it")
	}
}

func TestAccessLogFormatHasNoQueryString(t *testing.T) {
	if strings.Contains(AccessLogFormat, "${uri}") || !strings.Contains(AccessLogFormat, "${path}") {
		t.Fatal("access log must log ${path}, not ${uri}")
	}
}
