package main

import (
	"context"
	"flag"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/labstack/echo/v4"
	echo_middleware "github.com/labstack/echo/v4/middleware"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/coreos/go-systemd/daemon"
	dainas_logger "github.com/iampmpksamy/6dainas-os/common/utils/logger"
	dainas_middleware "github.com/iampmpksamy/6dainas-os/common/utils/middleware"
	dainas_pprof "github.com/iampmpksamy/6dainas-os/common/utils/pprof"
	"github.com/iampmpksamy/6dainas-os/common/utils/metrics"

	"github.com/iampmpksamy/6dainas-os/services/job-engine/route"
	"github.com/iampmpksamy/6dainas-os/services/job-engine/service"
)

const (
	localhost   = "127.0.0.1"
	serviceName = "job-engine"
)

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// ── CLI flags ────────────────────────────────────────────────────────────
	runtimePath := flag.String("runtime", "/run/6dainas", "runtime directory for .url files")
	dbPath := flag.String("db", "/var/lib/6dainas/job-engine.db", "SQLite database path")
	workers := flag.Int("workers", 4, "number of job worker goroutines")
	flag.Parse()

	// ── Logger ───────────────────────────────────────────────────────────────
	dainas_logger.LogInit("/var/log/6dainas", "job-engine", "log")

	dainas_logger.Info("6DAiNAS job-engine starting",
		zap.String("runtime", *runtimePath),
		zap.String("db", *dbPath),
		zap.Int("workers", *workers))

	// ── Database ─────────────────────────────────────────────────────────────
	if err := os.MkdirAll(filepath.Dir(*dbPath), 0o750); err != nil {
		dainas_logger.Fatal("failed to create db directory", zap.Error(err))
	}

	db, err := gorm.Open(sqlite.Open(*dbPath), &gorm.Config{
		Logger: logger.Discard,
	})
	if err != nil {
		dainas_logger.Fatal("failed to open sqlite database", zap.Error(err))
	}

	// SQLite survivability: WAL mode survives power-failure mid-transaction.
	// busy_timeout prevents SQLITE_BUSY when the worker pool and HTTP handler race.
	for _, pragma := range []string{
		"PRAGMA journal_mode=WAL",
		"PRAGMA synchronous=NORMAL",
		"PRAGMA busy_timeout=5000",
		"PRAGMA cache_size=-8000",
		"PRAGMA temp_store=MEMORY",
	} {
		if err := db.Exec(pragma).Error; err != nil {
			dainas_logger.Warn("SQLite pragma failed", zap.String("pragma", pragma), zap.Error(err))
		}
	}

	// ── Queue + Worker pool ──────────────────────────────────────────────────
	queue, err := service.NewQueue(db)
	if err != nil {
		dainas_logger.Fatal("failed to initialise job queue", zap.Error(err))
	}

	pool := service.NewWorkerPool(queue, *workers)

	// Register built-in handlers (extend here for each job type)
	registerBuiltinHandlers(pool)

	go pool.Start(ctx)

	// ── HTTP server ──────────────────────────────────────────────────────────
	e := echo.New()
	e.HideBanner = true
	e.Use(echo_middleware.Recover())
	e.Use(echo_middleware.Logger())
	e.Use(dainas_middleware.RequestID())
	e.Use(echo.WrapMiddleware(metrics.Default.InstrumentHandler(serviceName)))

	// Health + metrics — no auth
	e.GET("/ping", func(c echo.Context) error { return c.String(http.StatusOK, "pong") })
	e.GET("/metrics", echo.WrapHandler(metrics.Default.Handler()))
	dainas_middleware.RegisterHealthRoutes(e)
	dainas_pprof.RegisterPprofRoutes(e)

	// Job API routes
	h := route.NewHandler(queue)
	h.RegisterRoutes(e)

	// Random port on loopback (gateway-registered on startup)
	listener, err := net.Listen("tcp", net.JoinHostPort(localhost, "0"))
	if err != nil {
		dainas_logger.Fatal("failed to bind port", zap.Error(err))
	}

	// Write .url file so gateway and health checker can find us
	urlFile := filepath.Join(*runtimePath, "job-engine.url")
	addr := "http://" + listener.Addr().String()
	if err := os.WriteFile(urlFile, []byte(addr), 0o644); err != nil {
		dainas_logger.Error("failed to write url file", zap.Error(err))
	}
	dainas_logger.Info("job-engine listening", zap.String("addr", addr))

	// ── Systemd ready notification ───────────────────────────────────────────
	if supported, err := daemon.SdNotify(false, daemon.SdNotifyReady); err == nil && supported {
		dainas_logger.Info("notified systemd: ready")
	}

	// ── Graceful shutdown ────────────────────────────────────────────────────
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	srv := &http.Server{
		Handler:           e,
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		if err := srv.Serve(listener); err != nil && err != http.ErrServerClosed {
			dainas_logger.Error("server error", zap.Error(err))
		}
	}()

	<-quit
	dainas_logger.Info("job-engine shutting down")
	cancel() // stop workers

	shutCtx, shutCancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer shutCancel()
	_ = srv.Shutdown(shutCtx)
	_ = os.Remove(urlFile)
	dainas_logger.Info("job-engine stopped")
}

// registerBuiltinHandlers wires all job type handlers into the worker pool.
// Each real handler should be added here when the corresponding service client
// is wired in. Placeholder jobs log progress and complete immediately.
func registerBuiltinHandlers(_ *service.WorkerPool) {
	// TODO: wire real handlers once service clients are available:
	// pool.RegisterHandler(model.JobAppInstall, handlers.AppInstall(appMgmtClient))
	// pool.RegisterHandler(model.JobOTAUpdate, handlers.OTAUpdate(otaClient))
	// pool.RegisterHandler(model.JobStorageScan, handlers.StorageScan(storageClient))
	// pool.RegisterHandler(model.JobDockerPull, handlers.DockerPull(dockerClient))
}
