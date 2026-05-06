// 6DAiNAS-OS Local Storage Service
//
// Manages physical storage (disks, partitions, RAID) and publishes storage
// events to the message bus. This service replaces CasaOS-LocalStorage.
//
// Startup sequence:
//  1. Read management.url from /run/6dainas/ → connect to gateway
//  2. Read message-bus.address → register event types so user-service websocket works
//  3. Register API routes with gateway
//  4. Start HTTP server
//  5. sd_notify(READY=1)
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/coreos/go-systemd/daemon"
	"github.com/iampmpksamy/6dainas-os/common/external"
	"github.com/iampmpksamy/6dainas-os/common/model"
	"github.com/iampmpksamy/6dainas-os/common/utils/logger"
	"github.com/iampmpksamy/6dainas-os/services/local-storage/common"
	"github.com/iampmpksamy/6dainas-os/services/local-storage/pkg/config"
	"github.com/iampmpksamy/6dainas-os/services/local-storage/route"
	"github.com/labstack/echo/v4"
	echo_middleware "github.com/labstack/echo/v4/middleware"
	"go.uber.org/zap"
)

const localhost = "127.0.0.1"

func main() {
	runtimePathFlag := flag.String("r", config.GetRuntimePath(), "runtime path")
	versionFlag := flag.Bool("v", false, "version")
	flag.Parse()

	if *versionFlag {
		fmt.Println("v1.0.0")
		return
	}

	runtimePath := *runtimePathFlag

	logger.LogInit(config.LogPath, "local-storage", ".log")
	logger.Info("6DAiNAS-OS local-storage service starting", zap.String("runtime_path", runtimePath))

	// ── Register event types with message bus ───────────────────────────────────
	// This MUST happen before user-service connects via websocket.
	// Retry for up to 60 seconds — message bus may still be starting.
	registerEventTypes(runtimePath)

	// ── Connect to gateway ─────────────────────────────────────────────────────
	gateway, err := external.NewManagementServiceWithRetry(runtimePath, 60*time.Second)
	if err != nil {
		logger.Error("cannot connect to gateway — local-storage API routes will not be registered", zap.Error(err))
	}

	// ── HTTP server ────────────────────────────────────────────────────────────
	e := echo.New()
	e.HideBanner = true
	e.Use(echo_middleware.Recover())
	e.Use(echo_middleware.CORS())

	// Health probe
	e.GET("/ping", func(c echo.Context) error {
		return c.JSON(http.StatusOK, map[string]string{"status": "ok", "service": "local-storage"})
	})

	// Storage APIs
	e.GET("/v1/local-storage/disks", route.GetDisks)
	e.GET("/v1/local-storage/mounts", route.GetMounts)
	e.GET("/v1/local-storage/health", route.GetStorageHealth)

	listener, err := net.Listen("tcp", net.JoinHostPort(localhost, "0"))
	if err != nil {
		logger.Error("failed to start listener", zap.Error(err))
		os.Exit(1)
	}

	// ── Register routes with gateway ────────────────────────────────────────────
	if gateway != nil {
		apiPaths := []string{"/v1/local-storage"}
		for _, p := range apiPaths {
			if rerr := gateway.CreateRoute(&model.Route{Path: p, Target: "http://" + listener.Addr().String()}); rerr != nil {
				logger.Error("failed to register route with gateway", zap.String("path", p), zap.Error(rerr))
			} else {
				logger.Info("registered route with gateway", zap.String("path", p))
			}
		}
	}

	// ── Write address file ─────────────────────────────────────────────────────
	addrFile := filepath.Join(runtimePath, "local-storage.address")
	if werr := os.WriteFile(addrFile, []byte("http://"+listener.Addr().String()), 0o600); werr != nil {
		logger.Error("failed to write address file", zap.Error(werr))
	}

	// ── Notify systemd ─────────────────────────────────────────────────────────
	if supported, nerr := daemon.SdNotify(false, daemon.SdNotifyReady); nerr != nil {
		logger.Error("systemd notify failed", zap.Error(nerr))
	} else if supported {
		logger.Info("notified systemd: READY=1")
	}

	logger.Info("local-storage service listening", zap.String("addr", listener.Addr().String()))

	srv := &http.Server{
		Handler:           e,
		ReadHeaderTimeout: 5 * time.Second,
	}
	if serr := srv.Serve(listener); serr != nil {
		logger.Error("HTTP server error", zap.Error(serr))
		os.Exit(1)
	}
}

// eventTypePayload mirrors the message-bus API POST body for /v2/message_bus/event_type.
type eventTypePayload struct {
	SourceID         string        `json:"sourceID"`
	Name             string        `json:"name"`
	PropertyTypeList []interface{} `json:"propertyTypeList"`
}

// registerEventTypes POSTs local-storage event types to the message bus API.
// Without this, user-service's websocket subscription to "local-storage" returns HTTP 400.
func registerEventTypes(runtimePath string) {
	var messageBusURL string
	deadline := time.Now().Add(60 * time.Second)

	for time.Now().Before(deadline) {
		data, err := os.ReadFile(filepath.Join(runtimePath, "message-bus.address"))
		if err == nil && len(data) > 0 {
			messageBusURL = string(data)
			break
		}
		time.Sleep(2 * time.Second)
	}

	if messageBusURL == "" {
		logger.Error("message bus address not found — event types not registered", zap.String("runtime_path", runtimePath))
		return
	}

	payload := make([]eventTypePayload, 0, len(common.AllEventNames))
	for _, name := range common.AllEventNames {
		payload = append(payload, eventTypePayload{
			SourceID:         common.SourceID,
			Name:             name,
			PropertyTypeList: []interface{}{},
		})
	}

	body, _ := json.Marshal(payload)
	url := messageBusURL + "/v2/message_bus/event_type"

	client := &http.Client{Timeout: 10 * time.Second}

	for i := 0; i < 5; i++ {
		resp, err := client.Post(url, "application/json", bytes.NewReader(body))
		if err != nil {
			logger.Error("failed to register event types with message bus", zap.Error(err), zap.Int("attempt", i+1))
			time.Sleep(3 * time.Second)
			continue
		}
		resp.Body.Close()
		if resp.StatusCode == http.StatusOK {
			logger.Info("local-storage event types registered with message bus",
				zap.Int("count", len(payload)))
			return
		}
		logger.Error("message bus returned unexpected status",
			zap.Int("status", resp.StatusCode), zap.Int("attempt", i+1))
		time.Sleep(3 * time.Second)
	}
}
