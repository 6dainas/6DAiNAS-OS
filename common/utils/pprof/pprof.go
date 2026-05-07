// Package pprof registers Go runtime profiling endpoints on an Echo instance.
// All endpoints are restricted to loopback addresses — they must NEVER be
// exposed through the gateway (gateway skips /debug/ by design).
//
// Available profiles after registration:
//
//	GET /debug/pprof/                 — index
//	GET /debug/pprof/heap             — heap snapshot
//	GET /debug/pprof/goroutine        — goroutine dump
//	GET /debug/pprof/allocs           — allocation profile
//	GET /debug/pprof/block            — blocking profile
//	GET /debug/pprof/mutex            — mutex contention
//	GET /debug/pprof/profile?seconds= — CPU profile
//	GET /debug/pprof/trace?seconds=   — execution trace
//	GET /debug/pprof/cmdline          — process cmdline
//	GET /debug/pprof/symbol           — symbol lookup
package pprof

import (
	"net/http"
	_ "net/http/pprof" // registers /debug/pprof handlers on http.DefaultServeMux
	"strings"

	"github.com/labstack/echo/v4"
)

// RegisterPprofRoutes mounts /debug/pprof/* on e, restricted to loopback.
// Call this before registering auth middleware — pprof requires no token.
func RegisterPprofRoutes(e *echo.Echo) {
	e.Any("/debug/pprof/*", pprofHandler, loopbackOnly)
	e.Any("/debug/pprof", pprofHandler, loopbackOnly)
}

// pprofHandler bridges Echo to net/http/pprof via the default mux.
func pprofHandler(c echo.Context) error {
	http.DefaultServeMux.ServeHTTP(c.Response().Writer, c.Request())
	return nil
}

// loopbackOnly is an Echo middleware that rejects non-loopback callers.
func loopbackOnly(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		ip := c.RealIP()
		if ip == "127.0.0.1" || ip == "::1" || strings.HasPrefix(ip, "127.") {
			return next(c)
		}
		return c.JSON(http.StatusForbidden, echo.Map{
			"error": "pprof only available from loopback",
		})
	}
}
