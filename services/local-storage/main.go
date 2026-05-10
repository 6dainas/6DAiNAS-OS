// 6DAiNAS-OS Local Storage Service
//
// Manages physical storage (disks, partitions, RAID) and publishes storage
// events to the message bus. This service replaces CasaOS-LocalStorage.
//
// Startup sequence:
//  1. Register event types with message bus (MUST happen before user-service connects)
//  2. Connect to gateway via management URL retry loop
//  3. Start Echo HTTP server on a random localhost port
//  4. Register API routes with gateway
//  5. Write address file to /run/6dainas/local-storage.address
//  6. sd_notify(READY=1)
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/coreos/go-systemd/daemon"
	"github.com/iampmpksamy/6dainas-os/common/external"
	"github.com/iampmpksamy/6dainas-os/common/model"
	"github.com/iampmpksamy/6dainas-os/common/utils/logger"
	"github.com/iampmpksamy/6dainas-os/common/utils/metrics"
	"github.com/iampmpksamy/6dainas-os/services/local-storage/common"
	"github.com/iampmpksamy/6dainas-os/services/local-storage/pkg/config"
	"github.com/iampmpksamy/6dainas-os/services/local-storage/route"
	"github.com/labstack/echo/v4"
	echo_middleware "github.com/labstack/echo/v4/middleware"
	"go.uber.org/zap"
)

// version is overwritten at build time by -ldflags "-X main.version=..."
var version = "dev"

const localhost = "127.0.0.1"

func main() {
	runtimePathFlag := flag.String("r", config.GetRuntimePath(), "runtime path")
	versionFlag := flag.Bool("v", false, "print version and exit")
	flag.Parse()

	if *versionFlag {
		fmt.Println(version)
		return
	}

	runtimePath := *runtimePathFlag

	logger.LogInit(config.LogPath, "local-storage", ".log")
	logger.Info("6DAiNAS-OS local-storage service starting",
		zap.String("version", version),
		zap.String("runtime_path", runtimePath),
	)

	// ── Step 1: Register event types with message bus ───────────────────────────
	// This MUST happen before user-service connects via websocket.
	// Retry for up to 60 seconds — message bus may still be starting.
	// The message-bus also seeds these on its own startup (seedBuiltinEventTypes),
	// so this registration ensures idempotency and handles the case where
	// local-storage starts before the seed completes.
	registerEventTypes(runtimePath)

	// ── Step 2: Connect to gateway ─────────────────────────────────────────────
	gateway, err := external.NewManagementServiceWithRetry(runtimePath, 60*time.Second)
	if err != nil {
		logger.Error("cannot connect to gateway — routes will not be registered with gateway",
			zap.Error(err))
	}

	// ── Step 3: HTTP server ────────────────────────────────────────────────────
	e := echo.New()
	e.HideBanner = true
	e.Use(echo_middleware.Recover())
	e.Use(echo_middleware.CORS())
	// Prometheus instrumentation — additive, no behaviour change.
	e.Use(echo.WrapMiddleware(metrics.Default.InstrumentHandler("local_storage")))
	e.Use(echo.WrapMiddleware(metrics.Default.PanicAndInFlight("local_storage")))
	metrics.Default.RegisterBuildInfo("local_storage", version, "private build")

	// Prometheus metrics — restrict via network ACL in production.
	e.GET("/metrics", echo.WrapHandler(metrics.Default.Handler()))

	// Liveness probe
	e.GET("/ping", func(c echo.Context) error {
		return c.JSON(http.StatusOK, map[string]string{
			"status":  "ok",
			"service": "local-storage",
			"version": version,
		})
	})

	// ── V1 Storage APIs ──────────────────────────────────────────────────────────

	// Block device list (top-level disks)
	e.GET("/v1/local-storage/disks", route.GetDisks)

	// Single disk detail — :name is validated against [a-zA-Z0-9]+ inside handler
	e.GET("/v1/local-storage/disks/:name", route.GetDiskDetail)

	// Partition layout (full tree including children)
	e.GET("/v1/local-storage/partitions", route.GetPartitions)

	// Mounted filesystem list
	e.GET("/v1/local-storage/mounts", route.GetMounts)

	// Software RAID status via /proc/mdstat
	e.GET("/v1/local-storage/raid", route.GetRAIDStatus)

	// Per-mount usage statistics (df-based)
	e.GET("/v1/local-storage/stats", route.GetStorageStats)

	// Storage tooling health check
	e.GET("/v1/local-storage/health", route.GetStorageHealth)

	// ── Compatibility routes (legacy CasaOS UI paths) ───────────────────────────

	// GET/POST/PUT/DELETE /storage — partition layout + write operations
	e.GET("/storage", route.GetStorageList)
	e.POST("/storage", route.PostAddStorage)
	e.PUT("/storage", route.PutFormatStorage)
	e.DELETE("/storage", route.DeleteStorage)

	// GET/DELETE /disks — disk list + umount
	e.GET("/disks", route.GetDiskListCompat)
	e.DELETE("/disks", route.GetDiskUmount)

	// GET/DELETE /disks/usb — USB device list + umount
	e.GET("/disks/usb", route.GetUsbList)
	e.DELETE("/disks/usb", route.GetUsbUmount)

	// ── Versioned aliases for compat routes ─────────────────────────────────────
	// The UI's testVisionNum() prepends /v1 to paths that don't start with /v2+,
	// so GET /disks becomes GET /v1/disks. Register /v1 variants so the gateway
	// can route them to this service.

	e.GET("/v1/storage", route.GetStorageList)
	e.POST("/v1/storage", route.PostAddStorage)
	e.PUT("/v1/storage", route.PutFormatStorage)
	e.DELETE("/v1/storage", route.DeleteStorage)
	e.GET("/v1/disks", route.GetDiskListCompat)
	e.DELETE("/v1/disks", route.GetDiskUmount)
	e.GET("/v1/disks/usb", route.GetUsbList)
	e.DELETE("/v1/disks/usb", route.GetUsbUmount)

	// ── V2 local_storage routes (mergerfs / merge storage UI) ──────────────────

	// GET/POST/PUT/DELETE /v2/local_storage/mount — mergerfs mount management
	e.GET("/v2/local_storage/mount", route.GetMergerfsMount)
	e.POST("/v2/local_storage/mount", route.PostMergerfsMount)
	e.PUT("/v2/local_storage/mount", route.PutMergerfsMount)
	e.DELETE("/v2/local_storage/mount", route.DeleteMergerfsMount)

	// GET/POST /v2/local_storage/merge/init — mergerfs initialization
	e.GET("/v2/local_storage/merge/init", route.GetMergeInit)
	e.POST("/v2/local_storage/merge/init", route.PostMergeInit)

	// GET/POST /v2/local_storage/merge — mergerfs info
	e.GET("/v2/local_storage/merge", route.GetMergeInfo)
	e.POST("/v2/local_storage/merge", route.PostMergeInfo)

	// ── Bind to a random localhost port ────────────────────────────────────────
	listener, err := net.Listen("tcp", net.JoinHostPort(localhost, "0"))
	if err != nil {
		logger.Error("failed to start listener", zap.Error(err))
		os.Exit(1)
	}

	listenAddr := "http://" + listener.Addr().String()
	logger.Info("local-storage service listening", zap.String("addr", listenAddr))

	// ── Step 4: Register routes with gateway ────────────────────────────────────
	if gateway != nil {
		for _, p := range []string{
			"/v1/local-storage",
			"/v2/local_storage",
			"/storage",
			"/disks",
			"/v1/storage",
			"/v1/disks",
		} {
			if rerr := gateway.CreateRoute(&model.Route{
				Path:   p,
				Target: listenAddr,
			}); rerr != nil {
				logger.Error("failed to register route with gateway",
					zap.String("path", p), zap.Error(rerr))
			} else {
				logger.Info("registered route with gateway", zap.String("path", p))
			}
		}
	}

	// ── Step 5: Write address file ─────────────────────────────────────────────
	addrFile := filepath.Join(runtimePath, "local-storage.address")
	if werr := os.WriteFile(addrFile, []byte(listenAddr), 0o600); werr != nil {
		logger.Error("failed to write address file", zap.Error(werr))
	}

	// ── Step 6: Notify systemd ─────────────────────────────────────────────────
	if supported, nerr := daemon.SdNotify(false, daemon.SdNotifyReady); nerr != nil {
		logger.Error("systemd notify failed", zap.Error(nerr))
	} else if supported {
		logger.Info("notified systemd: READY=1")
	}

	// ── Graceful shutdown ──────────────────────────────────────────────────────
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	srv := &http.Server{
		Handler:           e,
		ReadHeaderTimeout: 10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	// Serve in background goroutine so we can block on signal channel
	serveErr := make(chan error, 1)
	go func() {
		if err := srv.Serve(listener); err != nil && err != http.ErrServerClosed {
			serveErr <- err
		}
	}()

	select {
	case sig := <-quit:
		logger.Info("received signal — shutting down", zap.String("signal", sig.String()))
	case err := <-serveErr:
		logger.Error("HTTP server error — shutting down", zap.Error(err))
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		logger.Error("shutdown error", zap.Error(err))
	}

	// Clean up address file
	_ = os.Remove(addrFile)
	logger.Info("local-storage service stopped")
}

// ── Event type registration ────────────────────────────────────────────────

// eventTypePayload mirrors the message-bus API POST body for /v2/message_bus/event_type.
type eventTypePayload struct {
	SourceID         string        `json:"sourceID"`
	Name             string        `json:"name"`
	PropertyTypeList []interface{} `json:"propertyTypeList"`
}

// registerEventTypes performs REAL HTTP POST requests to register local-storage
// event types with the message bus.
//
// Without registration, the message-bus returns HTTP 400 "event types not found"
// when user-service tries to subscribe via websocket to the "local-storage" source.
//
// Strategy:
//  1. Wait for message-bus.address file (retries every 2s, up to 60s)
//  2. Build the event type payload for all AllEventNames
//  3. POST to /v2/message_bus/event_type — retry up to 5 times on failure
//
// The message-bus JWT middleware skips auth for 127.0.0.1, so no token needed.
func registerEventTypes(runtimePath string) {
	// Wait for message-bus address file
	var messageBusURL string
	deadline := time.Now().Add(60 * time.Second)

	for time.Now().Before(deadline) {
		data, err := os.ReadFile(filepath.Join(runtimePath, "message-bus.address"))
		if err == nil && len(bytes.TrimSpace(data)) > 0 {
			messageBusURL = strings.TrimSpace(string(data))
			break
		}
		logger.Info("waiting for message-bus.address file...", zap.String("runtime_path", runtimePath))
		time.Sleep(2 * time.Second)
	}

	if messageBusURL == "" {
		logger.Error("message bus address not found after 60s — event types not registered",
			zap.String("runtime_path", runtimePath))
		return
	}

	// Build payload
	payload := make([]eventTypePayload, 0, len(common.AllEventNames))
	for _, name := range common.AllEventNames {
		payload = append(payload, eventTypePayload{
			SourceID:         common.SourceID,
			Name:             name,
			PropertyTypeList: []interface{}{},
		})
	}

	body, err := json.Marshal(payload)
	if err != nil {
		logger.Error("failed to marshal event type payload", zap.Error(err))
		return
	}

	url := messageBusURL + "/v2/message_bus/event_type"
	client := &http.Client{Timeout: 10 * time.Second}

	for attempt := 1; attempt <= 5; attempt++ {
		resp, err := client.Post(url, "application/json", bytes.NewReader(body))
		if err != nil {
			logger.Error("failed to POST event types to message bus",
				zap.Int("attempt", attempt), zap.Error(err))
			time.Sleep(3 * time.Second)
			continue
		}
		resp.Body.Close()

		if resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusCreated {
			logger.Info("local-storage event types registered with message bus",
				zap.Int("count", len(payload)),
				zap.String("url", url))
			return
		}

		logger.Error("message bus returned unexpected status when registering event types",
			zap.Int("status", resp.StatusCode),
			zap.Int("attempt", attempt))
		time.Sleep(3 * time.Second)
	}

	logger.Error("failed to register event types after 5 attempts — websocket subscriptions may fail")
}
