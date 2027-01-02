package route

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/IceWhaleTech/CasaOS-Gateway/service"
	"github.com/labstack/echo/v4"
)

func TestSetStaticResponseHeadersManifest(t *testing.T) {
	e := echo.New()
	req := httptest.NewRequest("GET", "/site.webmanifest?v=brand", nil)
	rec := httptest.NewRecorder()
	ctx := e.NewContext(req, rec)

	setStaticResponseHeaders(ctx)

	if got := rec.Header().Get(echo.HeaderContentType); got != "application/manifest+json; charset=utf-8" {
		t.Fatalf("Content-Type = %q", got)
	}
	if got := rec.Header().Get(echo.HeaderCacheControl); got != "no-cache, must-revalidate" {
		t.Fatalf("Cache-Control = %q", got)
	}
	if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("X-Content-Type-Options = %q", got)
	}
}

func TestSetStaticResponseHeadersFavicon(t *testing.T) {
	e := echo.New()
	req := httptest.NewRequest("GET", "/img/icon/favicon-32x32.png?v=brand", nil)
	rec := httptest.NewRecorder()
	ctx := e.NewContext(req, rec)

	setStaticResponseHeaders(ctx)

	if got := rec.Header().Get(echo.HeaderCacheControl); got != "no-cache, must-revalidate" {
		t.Fatalf("Cache-Control = %q", got)
	}
	if got := rec.Header().Get(echo.HeaderContentType); got != "" {
		t.Fatalf("middleware should leave PNG Content-Type to the file server, got %q", got)
	}
}

func TestSetStaticResponseHeadersHashedBundle(t *testing.T) {
	e := echo.New()
	req := httptest.NewRequest("GET", "/js/app.deadbeef.js", nil)
	rec := httptest.NewRecorder()
	ctx := e.NewContext(req, rec)

	setStaticResponseHeaders(ctx)

	if got := rec.Header().Get(echo.HeaderCacheControl); got != "" {
		t.Fatalf("middleware should not override bundle caching, got %q", got)
	}
	if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("X-Content-Type-Options = %q", got)
	}
}

// UI 2.0 uses a hash router, so /ui-v2/#/apps never reaches the server. A page
// typed without the hash must still open, and a missing file must stay a 404.
func TestUIV2DeepLinks(t *testing.T) {
	www := t.TempDir()
	if err := os.MkdirAll(filepath.Join(www, "ui-v2", "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(www, "ui-v2", "index.html"), []byte("ui2"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := service.NewState()
	if err := state.SetWWWPath(www); err != nil {
		t.Fatal(err)
	}
	handler := NewStaticRoute(state).GetRoute()

	for _, tc := range []struct {
		target, location string
		code             int
	}{
		{"/ui-v2/", "", 200},
		{"/ui-v2", "/ui-v2/", 301},
		{"/ui-v2/apps", "/ui-v2/#/apps", 302},
		{"/ui-v2/apps/", "/ui-v2/#/apps", 302},
		{"/ui-v2/settings?tab=system", "/ui-v2/#/settings?tab=system", 302},
		{"/ui-v2//evil.example/x", "/ui-v2/#/evil.example/x", 302},
		{"/ui-v2/assets/index-old.js", "", 404},
		{"/no-such-page", "", 404},
	} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest("GET", tc.target, nil))
		if rec.Code != tc.code || rec.Header().Get("Location") != tc.location {
			t.Errorf("GET %s = %d %q, want %d %q", tc.target, rec.Code, rec.Header().Get("Location"), tc.code, tc.location)
		}
	}
}

// Files named after their content are kept by the browser; everything else,
// and a file that isn't there, is asked for again.
func TestStaticCachingAndGzip(t *testing.T) {
	www := t.TempDir()
	files := []string{
		"index.html", "app.e7b76534.js", "css/app.be8d3913.css", "css/custom.css", "fonts/icons.43f2dfd1.woff2",
		"img/wallpaper01.6ea0f284.jpg", "ui-v2/index.html", "ui-v2/assets/index-CcfVWgGS.js",
	}
	for _, name := range files {
		file := filepath.Join(www, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(strings.Repeat("content ", 200)), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	state := service.NewState()
	if err := state.SetWWWPath(www); err != nil {
		t.Fatal(err)
	}
	handler := NewStaticRoute(state).GetRoute()

	const keep = "public, max-age=31536000, immutable"
	const noStore = "no-cache, no-store, must-revalidate, proxy-revalidate, max-age=0"
	for _, tc := range []struct {
		path   string
		status int
		cache  string
		gzip   bool
	}{
		{"/app.e7b76534.js", 200, keep, true},
		{"/css/app.be8d3913.css", 200, keep, true},
		{"/fonts/icons.43f2dfd1.woff2", 200, keep, false},
		{"/img/wallpaper01.6ea0f284.jpg", 200, keep, false},
		{"/ui-v2/assets/index-CcfVWgGS.js", 200, keep, true},
		{"/css/custom.css", 200, "", true},
		{"/", 200, noStore, true},
		{"/ui-v2/", 200, noStore, true},
		{"/app.00000000.js", 404, "", false},
		{"/ui-v2/assets/index-AAAAAAAA.js", 404, "", false},
	} {
		req := httptest.NewRequest("GET", tc.path, nil)
		req.Header.Set("Accept-Encoding", "gzip")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != tc.status {
			t.Errorf("%s: status %d, want %d", tc.path, rec.Code, tc.status)
		}
		if got := rec.Header().Get("Cache-Control"); got != tc.cache {
			t.Errorf("%s: Cache-Control %q, want %q", tc.path, got, tc.cache)
		}
		if got := rec.Header().Get("Content-Encoding") == "gzip"; tc.status == 200 && got != tc.gzip {
			t.Errorf("%s: gzip %v, want %v", tc.path, got, tc.gzip)
		}
	}
}
