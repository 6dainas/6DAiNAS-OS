package route

import (
	"testing"

	"github.com/labstack/echo/v4"
)

// /v1/other/search fetched any URL a caller named (#23); it must stay gone.
func TestSearchProxyRouteIsRemoved(t *testing.T) {
	e, ok := InitV1Router().(*echo.Echo)
	if !ok {
		t.Fatal("InitV1Router no longer returns *echo.Echo")
	}
	for _, r := range e.Routes() {
		if r.Path == "/v1/other/search" {
			t.Fatalf("%s %s is still registered", r.Method, r.Path)
		}
	}
}
