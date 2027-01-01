//go:generate bash -c "mkdir -p codegen && go run github.com/deepmap/oapi-codegen/cmd/oapi-codegen@v1.12.4 -generate types,server,spec -package codegen api/app_management/openapi.yaml > codegen/app_management_api.go"
//go:generate bash -c "mkdir -p codegen/message_bus && go run github.com/deepmap/oapi-codegen/cmd/oapi-codegen@v1.12.4 -generate types,client -package message_bus ../message-bus/api/message_bus/openapi.yaml > codegen/message_bus/api.go"

package main

import (
	"context"
	_ "embed"
	"flag"
	"fmt"
	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"github.com/IceWhaleTech/CasaOS-Common/external"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/IceWhaleTech/CasaOS-AppManagement/common"
	"github.com/IceWhaleTech/CasaOS-AppManagement/pkg/config"
	"github.com/IceWhaleTech/CasaOS-AppManagement/route"
	"github.com/IceWhaleTech/CasaOS-AppManagement/service"
	file "github.com/IceWhaleTech/CasaOS-Common/utils/commonfile"
	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"github.com/coreos/go-systemd/daemon"
	"github.com/robfig/cron/v3"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	util_http "github.com/IceWhaleTech/CasaOS-Common/utils/http"
)

var (
	commit = "private build"
	date   = "private build"

	//go:embed api/index.html
	_docHTML string

	//go:embed api/index_v1.html
	_docHTMLV1 string

	//go:embed api/app_management/openapi.yaml
	_docYAML string

	//go:embed api/app_management/openapi_v1.yaml
	_docYAMLV1 string

	//go:embed build/sysroot/etc/6dainas-os/app-management.conf.sample
	_confSample string
)

func main() {
	// Cancelled on SIGTERM/SIGINT (#33).
	ctx, stop := platform.SignalContext()
	defer stop()

	// parse arguments and intialize
	{
		configFlag := flag.String("c", "", "config file path")
		versionFlag := flag.Bool("v", false, "version")
		removeRuntimeIfNoNvidiaGPUFlag := flag.Bool("removeRuntimeIfNoNvidiaGPU", false, "remove runtime with nvidia gpu")

		flag.Parse()

		if *versionFlag {
			fmt.Printf("v%s\n", common.AppManagementVersion)
			os.Exit(0)
		}

		println("git commit:", commit)
		println("build date:", date)

		config.InitSetup(*configFlag, _confSample)
		config.InitGlobal()

		logger.LogInitWithWriterSyncers(zapcore.AddSync(os.Stdout), zapcore.AddSync(platform.LogFile(config.AppInfo.LogPath, config.AppInfo.LogSaveName, config.AppInfo.LogFileExt)))

		// Service-to-service authentication (#4): load or create the per-boot
		// service token and send it on this service's own calls to other local
		// services. Loopback requests without it are treated like any other.
		if _, err := platform.LoadOrCreateServiceToken(); err != nil {
			logger.Error("failed to load the service token; calls to other services will be rejected", zap.Error(err))
		}
		platform.InstallServiceTokenTransport()

		// Compose projects created world-writable by older releases (#39).
		if err := platform.TightenStateSubdirs(config.AppInfo.AppsPath, nil); err != nil {
			logger.Error("failed to tighten the permissions of the app folders", zap.Error(err))
		}

		service.MyService = service.NewService(config.CommonInfo.RuntimePath)

		config.RemoveRuntimeIfNoNvidiaGPUFlag = *removeRuntimeIfNoNvidiaGPUFlag
	}

	// setup cron
	{
		crontab := cron.New(cron.WithSeconds())

		// schedule async v2job to get v2 appstore list
		go func() {
			// run once at startup
			if err := service.MyService.AppStoreManagement().UpdateCatalog(); err != nil {
				logger.Error("error when updating AppStore catalog at startup", zap.Error(err))
			}
		}()

		if _, err := crontab.AddFunc("@every 10m", func() {
			if err := service.MyService.AppStoreManagement().UpdateCatalog(); err != nil {
				logger.Error("error when updating AppStore catalog", zap.Error(err))
			}
		}); err != nil {
			panic(err)
		}

		crontab.Start()
		defer crontab.Stop()

	}

	// register at message bus
	// Registered in the background, retrying with backoff for as long as the
	// service runs and again whenever the gateway or the message bus restarts
	// on a new address (#34).
	platform.RegistrationLogger = logRegistration
	interruptedInstalls := service.TakeInterruptedInstalls()
	var reportInterrupted sync.Once
	go platform.KeepRegistered(ctx, "message bus event types", filepath.Join(config.CommonInfo.RuntimePath, external.MessageBusAddressFilename),
		func(ctx context.Context, _ string) error {
			response, err := service.MyService.MessageBus().RegisterEventTypesWithResponse(ctx, common.EventTypes)
			if err != nil {
				return err
			}
			if response.StatusCode() != http.StatusOK {
				return fmt.Errorf("message bus answered %s: %s", response.Status(), response.Body)
			}
			// Only now does the message bus know the event this sends.
			reportInterrupted.Do(func() {
				service.ReportInterruptedInstalls(ctx, interruptedInstalls)
				service.MyService.Compose().InstallRestoredApps(ctx)
			})
			return nil
		})

	// setup listener
	listener, err := net.Listen("tcp", net.JoinHostPort(common.Localhost, "0"))
	if err != nil {
		panic(err)
	}

	urlFilePath := filepath.Join(config.CommonInfo.RuntimePath, "app-management.url")
	if err := file.CreateFileAndWriteContent(urlFilePath, "http://"+listener.Addr().String()); err != nil {
		logger.Error("error when creating address file", zap.Error(err),
			zap.Any("address", listener.Addr().String()),
			zap.Any("filepath", urlFilePath),
		)
	}

	// initialize routers and register at gateway
	{
		apiPaths := []string{
			"/v1/apps",
			"/v1/container",
			"/v1/app-categories",
			route.V1DocPath,
			route.V2APIPath,
			route.V2DocPath,
		}

		go platform.KeepRegistered(ctx, "gateway routes", filepath.Join(config.CommonInfo.RuntimePath, external.ManagementURLFilename),
			func(ctx context.Context, gatewayAddress string) error {
				return platform.RegisterGatewayRoutes(ctx, gatewayAddress, "http://"+listener.Addr().String(), apiPaths...)
			})
	}

	v1Router := route.InitV1Router()
	v2Router := route.InitV2Router()
	v1DocRouter := route.InitV1DocRouter(_docHTMLV1, _docYAMLV1)
	v2DocRouter := route.InitV2DocRouter(_docHTML, _docYAML)

	mux := &util_http.HandlerMultiplexer{
		HandlerMap: map[string]http.Handler{
			"v1":    v1Router,
			"v2":    v2Router,
			"v1doc": v1DocRouter,
			"doc":   v2DocRouter,
		},
	}

	// notify systemd that we are ready
	{
		if supported, err := daemon.SdNotify(false, daemon.SdNotifyReady); err != nil {
			logger.Error("Failed to notify systemd that casaos main service is ready", zap.Any("error", err))
		} else if supported {
			logger.Info("Notified systemd that casaos main service is ready")
		} else {
			logger.Info("This process is not running as a systemd service.")
		}

		logger.Info("App management service is listening...", zap.Any("address", listener.Addr().String()))
	}

	s := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second, // fix G112: Potential slowloris attack (see https://github.com/securego/gosec)
	}

	// not using http.serve() to fix G114: Use of net/http serve function that has no support for setting timeouts (see https://github.com/securego/gosec)
	if err := platform.ServeUntilShutdown(ctx, platform.ShutdownTimeout, platform.Listener{Server: s, Listener: listener}); err != nil {
		logger.Error("App management service stopped with an error", zap.Error(err))
		os.Exit(1)
	}
	// Let app installs, updates and file copies started by requests finish
	// before the process exits (#33).
	if cancelled, abandoned := platform.WaitForJobs(platform.JobsTimeout, platform.JobsGrace); len(cancelled) > 0 {
		logger.Error("background jobs did not finish in time and were cancelled", zap.Strings("cancelled", cancelled), zap.Strings("still_running", abandoned))
	}
	logger.Info("App management service stopped")
}

// logRegistration routes platform.KeepRegistered's progress to the service log.
func logRegistration(msg string, err error) {
	if err != nil {
		logger.Error(msg, zap.Error(err))
		return
	}
	logger.Info(msg)
}
