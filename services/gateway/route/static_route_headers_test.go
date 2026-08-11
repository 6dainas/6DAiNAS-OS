package route

import (
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v4"
)

func TestSetBrandAssetHeadersManifest(t *testing.T) {
	e := echo.New()
	req := httptest.NewRequest("GET", "/site.webmanifest?v=brand", nil)
	rec := httptest.NewRecorder()
	ctx := e.NewContext(req, rec)

	setBrandAssetHeaders(ctx)

	if got := rec.Header().Get(echo.HeaderContentType); got != "application/manifest+json; charset=utf-8" {
		t.Fatalf("Content-Type = %q", got)
	}
	if got := rec.Header().Get(echo.HeaderCacheControl); got != "no-cache, must-revalidate" {
		t.Fatalf("Cache-Control = %q", got)
	}
}

func TestSetBrandAssetHeadersFavicon(t *testing.T) {
	e := echo.New()
	req := httptest.NewRequest("GET", "/img/icon/favicon-32x32.png?v=brand", nil)
	rec := httptest.NewRecorder()
	ctx := e.NewContext(req, rec)

	setBrandAssetHeaders(ctx)

	if got := rec.Header().Get(echo.HeaderCacheControl); got != "no-cache, must-revalidate" {
		t.Fatalf("Cache-Control = %q", got)
	}
	if got := rec.Header().Get(echo.HeaderContentType); got != "" {
		t.Fatalf("middleware should leave PNG Content-Type to the file server, got %q", got)
	}
}

func TestSetBrandAssetHeadersHashedBundle(t *testing.T) {
	e := echo.New()
	req := httptest.NewRequest("GET", "/js/app.deadbeef.js", nil)
	rec := httptest.NewRecorder()
	ctx := e.NewContext(req, rec)

	setBrandAssetHeaders(ctx)

	if got := rec.Header().Get(echo.HeaderCacheControl); got != "" {
		t.Fatalf("middleware should not override bundle caching, got %q", got)
	}
}
