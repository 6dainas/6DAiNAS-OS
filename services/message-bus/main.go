//go:generate bash -c "mkdir -p codegen && go run github.com/deepmap/oapi-codegen/cmd/oapi-codegen@v1.12.4 -generate types,server,spec -package codegen api/message_bus/openapi.yaml > codegen/message_bus_api.go"

package main

import (
	"context"
	_ "embed"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/iampmpksamy/6dainas-os/common/external"
	"github.com/iampmpksamy/6dainas-os/common/model"
	"github.com/iampmpksamy/6dainas-os/common/utils/file"
	util_http "github.com/iampmpksamy/6dainas-os/common/utils/http"
	"github.com/iampmpksamy/6dainas-os/common/utils/logger"
	"github.com/iampmpksamy/6dainas-os/services/message-bus/codegen"
	"github.com/iampmpksamy/6dainas-os/services/message-bus/common"
	"github.com/iampmpksamy/6dainas-os/services/message-bus/config"
	"github.com/iampmpksamy/6dainas-os/services/message-bus/repository"
	"github.com/iampmpksamy/6dainas-os/services/message-bus/route"
	"github.com/iampmpksamy/6dainas-os/services/message-bus/service"
	"github.com/coreos/go-systemd/daemon"
	"go.uber.org/zap"
)

const localhost = "127.0.0.1"

var (
	commit = "private build"
	date   = "private build"

	//go:embed api/index.html
	_docHTML string

	//go:embed api/message_bus/openapi.yaml
	_docYAML string

	//go:embed build/sysroot/etc/6dainas/message-bus.conf.sample
	_confSample string

	unixSocketPath = "/tmp/message-bus.sock"
)

func main() {
	// arguments
	configFlag := flag.String("c", "", "config file path")
	versionFlag := flag.Bool("v", false, "version")

	flag.Parse()

	if *versionFlag {
		fmt.Printf("v%s\n", common.MessageBusVersion)
		os.Exit(0)
	}

	println("git commit:", commit)
	println("build date:", date)

	// initialization
	config.InitSetup(*configFlag, _confSample)

	logger.LogInit(config.AppInfo.LogPath, config.AppInfo.LogSaveName, config.AppInfo.LogFileExt)

	// repository
	if err := file.IsNotExistMkDir(config.CommonInfo.RuntimePath); err != nil {
		panic(err)
	}

	// Ephemeral DB (event/action type registry): placed in StateDirectory so it
	// survives service restarts but is writable under ProtectSystem=strict.
	// DO NOT use RuntimePath (/run/6dainas) — that is tmpfs owned by gateway.
	databaseFilePath := filepath.Join(config.AppInfo.DBPath, "db", "message-bus-events.db")
	persistDatabaseFilePath := filepath.Join(config.AppInfo.DBPath, "db", "message-bus.db")
	repository, err := repository.NewDatabaseRepository(databaseFilePath, persistDatabaseFilePath)
	if err != nil {
		panic(err)
	}
	defer repository.Close()

	// service
	ackDBBasePath := filepath.Join(config.AppInfo.DBPath, "db")
	services := service.NewServices(&repository, ackDBBasePath)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	services.Start(&ctx)
	go services.YSKService.Start(true)

	// route
	swagger, err := codegen.GetSwagger()
	if err != nil {
		panic(err)
	}

	apiRouter, err := route.NewAPIRouter(swagger, &services)
	if err != nil {
		panic(err)
	}

	docRouter, err := route.NewDocRouter(swagger, _docHTML, _docYAML)
	if err != nil {
		panic(err)
	}

	mux := &util_http.HandlerMultiplexer{
		HandlerMap: map[string]http.Handler{
			"v2":  apiRouter,
			"doc": docRouter,
		},
	}

	// http listener
	listener, err := net.Listen("tcp", net.JoinHostPort(localhost, "0"))
	if err != nil {
		panic(err)
	}

	// remove unix socket file. don't need check whether it exists or not
	os.Remove(unixSocketPath)
	// socket listener
	socketListener, err := net.Listen("unix", unixSocketPath)
	if err != nil {
		panic(err)
	}

	// register at gateway
	u, err := url.Parse(swagger.Servers[0].URL)
	if err != nil {
		panic(err)
	}

	apiPath := strings.TrimRight(u.Path, "/")
	apiPaths := []string{apiPath, "/doc" + apiPath}

	gatewayManagement, err := external.NewManagementServiceWithRetry(config.CommonInfo.RuntimePath, 30*time.Second)
	if err != nil {
		panic(err)
	}

	for _, apiPath := range apiPaths {
		err = gatewayManagement.CreateRoute(&model.Route{
			Path:   apiPath,
			Target: "http://" + listener.Addr().String(),
		})

		if err != nil {
			panic(err)
		}
	}

	// write address file
	addressFilePath, err := writeAddressFile(config.CommonInfo.RuntimePath, external.MessageBusAddressFilename, "http://"+listener.Addr().String())
	if err != nil {
		panic(err)
	}

	// notify systemd
	if supported, err := daemon.SdNotify(false, daemon.SdNotifyReady); err != nil {
		logger.Error("Failed to notify systemd that message bus service is ready", zap.Error(err))
	} else if supported {
		logger.Info("Notified systemd that message bus service is ready")
	} else {
		logger.Info("This process is not running as a systemd service.")
	}

	// start http server
	logger.Info("MessageBus service is listening...", zap.Any("address", listener.Addr().String()), zap.String("filepath", addressFilePath))

	server := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       90 * time.Second,
	}

	socketServer := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       90 * time.Second,
	}

	httpServerErrChan := make(chan error, 1)
	socketServerErrChan := make(chan error, 1)

	go func() {
		if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			httpServerErrChan <- err
		}
	}()

	go func() {
		if err := socketServer.Serve(socketListener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			socketServerErrChan <- err
		}
	}()

	// Block until SIGTERM/SIGINT or an unexpected server error.
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	select {
	case sig := <-quit:
		logger.Info("signal received — shutting down message-bus", zap.String("signal", sig.String()))
	case err := <-httpServerErrChan:
		logger.Error("HTTP server stopped unexpectedly", zap.Error(err))
	case err := <-socketServerErrChan:
		logger.Error("Socket server stopped unexpectedly", zap.Error(err))
	}

	// Cancel service context to stop heartbeat / event-dispatch goroutines.
	cancel()

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer shutdownCancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		logger.Error("HTTP server shutdown error", zap.Error(err))
	}
	if err := socketServer.Shutdown(shutdownCtx); err != nil {
		logger.Error("Socket server shutdown error", zap.Error(err))
	}

	_ = os.Remove(addressFilePath)
	logger.Info("message-bus service stopped cleanly")
}

func writeAddressFile(runtimePath string, filename string, address string) (string, error) {
	err := os.MkdirAll(runtimePath, 0o755)
	if err != nil {
		return "", err
	}

	filepath := filepath.Join(runtimePath, filename)
	return filepath, os.WriteFile(filepath, []byte(address), 0o600)
}
