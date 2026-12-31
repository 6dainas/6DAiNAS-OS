//go:generate bash -c "mkdir -p codegen && go run github.com/deepmap/oapi-codegen/cmd/oapi-codegen@v1.12.4 -generate types,server,spec -package codegen api/message_bus/openapi.yaml > codegen/message_bus_api.go"

package main

import (
	"context"
	_ "embed"
	"flag"
	"fmt"
	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/IceWhaleTech/CasaOS-Common/external"
	file "github.com/IceWhaleTech/CasaOS-Common/utils/commonfile"
	util_http "github.com/IceWhaleTech/CasaOS-Common/utils/http"
	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"github.com/IceWhaleTech/CasaOS-MessageBus/codegen"
	"github.com/IceWhaleTech/CasaOS-MessageBus/common"
	"github.com/IceWhaleTech/CasaOS-MessageBus/config"
	"github.com/IceWhaleTech/CasaOS-MessageBus/repository"
	"github.com/IceWhaleTech/CasaOS-MessageBus/route"
	"github.com/IceWhaleTech/CasaOS-MessageBus/service"
	"github.com/coreos/go-systemd/daemon"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

const localhost = "127.0.0.1"

var (
	commit = "private build"
	date   = "private build"

	//go:embed api/index.html
	_docHTML string

	//go:embed api/message_bus/openapi.yaml
	_docYAML string

	//go:embed build/sysroot/etc/6dainas-os/message-bus.conf.sample
	_confSample string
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

	logger.LogInitWithWriterSyncers(zapcore.AddSync(os.Stdout), zapcore.AddSync(platform.LogFile(config.AppInfo.LogPath, config.AppInfo.LogSaveName, config.AppInfo.LogFileExt)))

	// Service-to-service authentication (#4): load or create the per-boot
	// service token and send it on this service's own calls to other local
	// services. Loopback requests without it are treated like any other.
	if _, err := platform.LoadOrCreateServiceToken(); err != nil {
		logger.Error("failed to load the service token; calls to other services will be rejected", zap.Error(err))
	}
	platform.InstallServiceTokenTransport()

	// repository
	if err := file.IsNotExistMkDir(config.CommonInfo.RuntimePath); err != nil {
		panic(err)
	}

	databaseFilePath := filepath.Join(config.CommonInfo.RuntimePath, "message-bus.db")
	// Its own directory, which its user owns (#24); prepare-service-user.sh
	// moves the database here from <DBPath>/db.
	persistDatabaseFilePath := filepath.Join(config.AppInfo.DBPath, "message-bus", "message-bus.db")
	repository, err := repository.NewDatabaseRepository(databaseFilePath, persistDatabaseFilePath)
	if err != nil {
		panic(err)
	}
	defer repository.Close()

	// service
	services := service.NewServices(&repository)

	// Cancelled on SIGTERM/SIGINT (#33): stops the bus workers and starts
	// the graceful shutdown below.
	ctx, stop := platform.SignalContext()
	defer stop()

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

	// socket listener. Connections on it are trusted, so it lives in the
	// root-owned runtime directory with mode 0660 instead of the fixed,
	// squattable /tmp/message-bus.sock (#24).
	unixSocketPath := filepath.Join(config.CommonInfo.RuntimePath, platform.MessageBusSocketName)
	socketListener, err := platform.ListenUnixSocket(unixSocketPath, 0o660)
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

	// Registered in the background, retrying with backoff for as long as the
	// service runs and again whenever the gateway or the message bus restarts
	// on a new address (#34).
	platform.RegistrationLogger = logRegistration
	go platform.KeepRegistered(ctx, "gateway routes", filepath.Join(config.CommonInfo.RuntimePath, external.ManagementURLFilename),
		func(ctx context.Context, gatewayAddress string) error {
			return platform.RegisterGatewayRoutes(ctx, gatewayAddress, "http://"+listener.Addr().String(), apiPaths...)
		})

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
	}

	socketServer := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		// Only connections accepted on the unix socket carry this marker; the
		// auth skipper trusts it instead of the client-supplied Host header.
		ConnContext: route.WithUnixSocket,
	}

	// Serve both listeners until SIGTERM, then let in-flight requests finish
	// (bounded) before the deferred repository.Close runs (#33).
	if err := platform.ServeUntilShutdown(ctx, platform.ShutdownTimeout,
		platform.Listener{Server: server, Listener: listener},
		platform.Listener{Server: socketServer, Listener: socketListener},
	); err != nil {
		logger.Error("MessageBus service stopped with an error", zap.Error(err))
		repository.Close()
		os.Exit(1)
	}
	logger.Info("MessageBus service stopped")
}

func writeAddressFile(runtimePath string, filename string, address string) (string, error) {
	err := os.MkdirAll(runtimePath, 0o755)
	if err != nil {
		return "", err
	}

	filepath := filepath.Join(runtimePath, filename)
	// Group-readable: every service reads the others' addresses (#24).
	return filepath, os.WriteFile(filepath, []byte(address), 0o640)
}

// logRegistration routes platform.KeepRegistered's progress to the service log.
func logRegistration(msg string, err error) {
	if err != nil {
		logger.Error(msg, zap.Error(err))
		return
	}
	logger.Info(msg)
}
