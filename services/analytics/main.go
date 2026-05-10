package main

import (
	"fmt"
	"net"
	"os"

	"github.com/iampmpksamy/6dainas-os/common/utils/metrics"
	"github.com/iampmpksamy/6dainas-os/services/analytics/route"
	"github.com/iampmpksamy/6dainas-os/services/analytics/service"
	"github.com/labstack/echo/v4"
)

// version and commit are overwritten at build time by -ldflags "-X main.version=... -X main.commit=...".
var (
	version = "dev"
	commit  = "unknown"
)

func main() {
	dbPath := os.Getenv("ANALYTICS_DB")
	if dbPath == "" {
		dbPath = "/var/lib/6dainas-analytics/analytics.db"
	}
	service.InitDB(dbPath)

	port := os.Getenv("ANALYTICS_PORT")
	if port == "" {
		port = "7000"
	}

	e := echo.New()
	e.HideBanner = true
	// Prometheus instrumentation — must be registered BEFORE route.Setup so it
	// wraps user-defined routes.
	e.Use(echo.WrapMiddleware(metrics.Default.InstrumentHandler("analytics")))
	e.Use(echo.WrapMiddleware(metrics.Default.PanicAndInFlight("analytics")))
	metrics.Default.RegisterBuildInfo("analytics", version, commit)
	// Bind /metrics to loopback-only. Prometheus scrapes this from the same host
	// via file_sd discovery. Exposing to external interfaces leaks internal topology.
	e.GET("/metrics", echo.WrapHandler(metrics.Default.Handler()))
	route.Setup(e)

	// Bind to loopback only — analytics is an internal service reached via gateway.
	listenAddr := net.JoinHostPort("127.0.0.1", port)
	addr := fmt.Sprintf("%s", listenAddr)
	if err := e.Start(addr); err != nil {
		e.Logger.Fatal(err)
	}
}
