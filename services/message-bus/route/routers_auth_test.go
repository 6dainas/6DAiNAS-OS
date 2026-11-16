package route

import (
	"context"
	echojwt "github.com/labstack/echo-jwt/v4"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"github.com/labstack/echo/v4"
	echo_middleware "github.com/labstack/echo/v4/middleware"
)

const testGoodToken = "good-token"

// newAuthTestServer wires the production skipper and token lookup into echo's
// JWT middleware, with a stand-in token parser, in front of a trivial handler.
func newAuthTestServer() *echo.Echo {
	e := echo.New()
	e.Use(echojwt.WithConfig(echojwt.Config{
		Skipper: authSkipper,
		ParseTokenFunc: func(c echo.Context, token string) (interface{}, error) {
			if token != testGoodToken {
				return nil, echo.ErrUnauthorized
			}
			return "claims", nil
		},
		TokenLookupFuncs: []echo_middleware.ValuesExtractor{tokenLookup},
	}))
	ok := func(c echo.Context) error { return c.String(http.StatusOK, "ok") }
	e.GET("/v2/message_bus/event", ok)
	e.GET("/v2/message_bus/event/:source", ok)
	e.POST("/v2/message_bus/event/:source/:name", ok)
	e.GET("/v2/message_bus/socket.io/", ok)
	return e
}

func TestAuthRejectsSpoofedHeaders(t *testing.T) {
	e := newAuthTestServer()

	t.Setenv(platform.EnvRuntimeDir, t.TempDir())
	serviceToken, err := platform.LoadOrCreateServiceToken()
	if err != nil {
		t.Fatal(err)
	}
	fromLoopback := func(r *http.Request) *http.Request { r.RemoteAddr = "127.0.0.1:40000"; return r }

	tests := []struct {
		name   string
		method string
		target string
		modify func(r *http.Request) *http.Request
		want   int
	}{
		{
			name: "LAN request with spoofed Host: unix", method: http.MethodPost, target: "/v2/message_bus/event/x/y",
			modify: func(r *http.Request) *http.Request { r.Host = "unix"; return r },
			want:   http.StatusUnauthorized,
		},
		{
			name: "LAN websocket upgrade without token", method: http.MethodGet, target: "/v2/message_bus/event",
			modify: func(r *http.Request) *http.Request {
				r.Header.Set("Upgrade", "websocket")
				r.Header.Set("Connection", "Upgrade")
				return r
			},
			want: http.StatusUnauthorized,
		},
		{
			name: "query token is no longer accepted on websockets (#18)", method: http.MethodGet, target: "/v2/message_bus/event/casaos?token=" + testGoodToken,
			modify: func(r *http.Request) *http.Request { r.Header.Set("Upgrade", "websocket"); return r },
			want:   http.StatusUnauthorized,
		},
		{
			name: "query token is no longer accepted on socket.io (#18)", method: http.MethodGet, target: "/v2/message_bus/socket.io/?EIO=3&transport=polling&token=" + testGoodToken,
			modify: func(r *http.Request) *http.Request { return r },
			want:   http.StatusUnauthorized,
		},
		{
			name: "websocket with the session cookie (#18)", method: http.MethodGet, target: "/v2/message_bus/event/casaos",
			modify: func(r *http.Request) *http.Request {
				r.Header.Set("Upgrade", "websocket")
				r.AddCookie(&http.Cookie{Name: platform.BrowserCookieName, Value: testGoodToken})
				return r
			},
			want: http.StatusOK,
		},
		{
			name: "socket.io polling with the session cookie (#18)", method: http.MethodGet, target: "/v2/message_bus/socket.io/?EIO=3&transport=polling",
			modify: func(r *http.Request) *http.Request {
				r.AddCookie(&http.Cookie{Name: platform.BrowserCookieName, Value: testGoodToken})
				return r
			},
			want: http.StatusOK,
		},
		{
			name: "session cookie is not accepted on ordinary routes (#18)", method: http.MethodPost, target: "/v2/message_bus/event/x/y",
			modify: func(r *http.Request) *http.Request {
				r.AddCookie(&http.Cookie{Name: platform.BrowserCookieName, Value: testGoodToken})
				return r
			},
			want: http.StatusUnauthorized,
		},
		{
			name: "LAN request with Authorization header", method: http.MethodPost, target: "/v2/message_bus/event/x/y",
			modify: func(r *http.Request) *http.Request { r.Header.Set("Authorization", testGoodToken); return r },
			want:   http.StatusOK,
		},
		{
			name: "LAN request with wrong token", method: http.MethodPost, target: "/v2/message_bus/event/x/y",
			modify: func(r *http.Request) *http.Request { r.Header.Set("Authorization", "forged"); return r },
			want:   http.StatusUnauthorized,
		},
		{
			name: "loopback caller without service token (#4)", method: http.MethodPost, target: "/v2/message_bus/event/x/y",
			modify: fromLoopback,
			want:   http.StatusUnauthorized,
		},
		{
			name: "loopback caller with wrong service token (#4)", method: http.MethodPost, target: "/v2/message_bus/event/x/y",
			modify: func(r *http.Request) *http.Request {
				r.Header.Set(platform.ServiceTokenHeader, "not-the-token")
				return fromLoopback(r)
			},
			want: http.StatusUnauthorized,
		},
		{
			name: "local service with service token (#4)", method: http.MethodPost, target: "/v2/message_bus/event/x/y",
			modify: func(r *http.Request) *http.Request {
				r.Header.Set(platform.ServiceTokenHeader, serviceToken)
				return fromLoopback(r)
			},
			want: http.StatusOK,
		},
		{
			name: "LAN client with the service token is still rejected (#4)", method: http.MethodPost, target: "/v2/message_bus/event/x/y",
			modify: func(r *http.Request) *http.Request {
				r.Header.Set(platform.ServiceTokenHeader, serviceToken)
				return r
			},
			want: http.StatusUnauthorized,
		},
		{
			name: "connection accepted on the unix socket", method: http.MethodPost, target: "/v2/message_bus/event/x/y",
			modify: func(r *http.Request) *http.Request {
				return r.WithContext(WithUnixSocket(context.Background(), nil))
			},
			want: http.StatusOK,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, tt.target, nil)
			req.RemoteAddr = "192.168.1.50:51000"
			req = tt.modify(req)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)
			if rec.Code != tt.want {
				t.Fatalf("got status %d, want %d", rec.Code, tt.want)
			}
		})
	}
}

func TestAccessLogOmitsQueryString(t *testing.T) {
	if strings.Contains(accessLogFormat, "${uri}") {
		t.Fatal("access log format must not include ${uri}, which contains query-string tokens")
	}
	if !strings.Contains(accessLogFormat, "${path}") {
		t.Fatal("access log format should log ${path}")
	}
}
