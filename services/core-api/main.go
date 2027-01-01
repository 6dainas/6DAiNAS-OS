//go:generate bash -c "mkdir -p codegen && go run github.com/deepmap/oapi-codegen/cmd/oapi-codegen@v1.12.4 -generate types,server,spec -package codegen api/casaos/openapi.yaml > codegen/casaos_api.go"
//go:generate bash -c "mkdir -p codegen/message_bus && go run github.com/deepmap/oapi-codegen/cmd/oapi-codegen@v1.12.4 -generate types,client -package message_bus ../message-bus/api/message_bus/openapi.yaml > codegen/message_bus/api.go"
package main

import (
	"context"
	_ "embed"
	"flag"
	"fmt"
	"github.com/IceWhaleTech/CasaOS-Common/external"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"github.com/IceWhaleTech/CasaOS-Common/model"
	"github.com/IceWhaleTech/CasaOS-Common/utils/command"
	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"

	util_http "github.com/IceWhaleTech/CasaOS-Common/utils/http"

	"github.com/IceWhaleTech/CasaOS/common"
	"github.com/IceWhaleTech/CasaOS/copilot"
	"github.com/IceWhaleTech/CasaOS/metrics"
	"github.com/IceWhaleTech/CasaOS/pkg/cache"
	"github.com/IceWhaleTech/CasaOS/pkg/config"
	"github.com/IceWhaleTech/CasaOS/pkg/sqlite"
	"github.com/IceWhaleTech/CasaOS/pkg/utils/file"
	"github.com/IceWhaleTech/CasaOS/route"
	routev1 "github.com/IceWhaleTech/CasaOS/route/v1"
	"github.com/IceWhaleTech/CasaOS/securitytelemetry"
	"github.com/IceWhaleTech/CasaOS/service"
	"github.com/coreos/go-systemd/daemon"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	"github.com/robfig/cron/v3"
	"gorm.io/gorm"
)

const LOCALHOST = "127.0.0.1"

var sqliteDB *gorm.DB
var attackTelemetry *securitytelemetry.Service
var copilotService *copilot.Service

var (
	commit = "private build"
	date   = "private build"

	//go:embed api/index.html
	_docHTML string

	//go:embed api/casaos/openapi.yaml
	_docYAML string

	//go:embed build/sysroot/etc/6dainas-os/casaos.conf.sample
	_confSample string

	configFlag  = flag.String("c", "", "config address")
	dbFlag      = flag.String("db", "", "db path")
	versionFlag = flag.Bool("v", false, "version")
)

func init() {
	flag.Parse()
	if *versionFlag {
		fmt.Println("v" + common.VERSION)
		return
	}

	println("git commit:", commit)
	println("build date:", date)

	config.InitSetup(*configFlag, _confSample)

	logger.LogInitWithWriterSyncers(zapcore.AddSync(os.Stdout), zapcore.AddSync(platform.LogFile(config.AppInfo.LogPath, config.AppInfo.LogSaveName, config.AppInfo.LogFileExt)))

	// Service-to-service authentication (#4): load or create the per-boot
	// service token and send it on this service's own calls to other local
	// services. Loopback requests without it are treated like any other.
	if _, err := platform.LoadOrCreateServiceToken(); err != nil {
		logger.Error("failed to load the service token; calls to other services will be rejected", zap.Error(err))
	}
	platform.InstallServiceTokenTransport()
	if len(*dbFlag) == 0 {
		*dbFlag = config.AppInfo.DBPath + "/db"
	}

	// A database that cannot be opened or migrated stops the service
	// instead of running on a half-migrated schema (#53).
	var dbErr error
	if sqliteDB, dbErr = sqlite.GetDb(*dbFlag); dbErr != nil {
		logger.Error("failed to open the casaOS database", zap.Error(dbErr))
		fmt.Fprintln(os.Stderr, "failed to open the casaOS database:", dbErr)
		os.Exit(1)
	}
	// gredis.GetRedisConn(config.RedisInfo),

	service.MyService = service.NewService(sqliteDB, config.CommonInfo.RuntimePath)

	service.Cache = cache.Init()

	var telemetryErr error
	attackTelemetry, telemetryErr = securitytelemetry.New(config.SecurityInfo)
	if telemetryErr != nil {
		logger.Error("security telemetry initialization failed", zap.Error(telemetryErr))
		attackTelemetry = securitytelemetry.NewUnavailable(config.SecurityInfo, telemetryErr)
	}
	routev1.SetSecurityTelemetry(attackTelemetry)

	var copilotErr error
	copilotService, copilotErr = copilot.New(config.CopilotInfo)
	if copilotErr != nil {
		logger.Error("copilot initialization failed", zap.Error(copilotErr))
		copilotService = copilot.NewUnavailable(config.CopilotInfo, copilotErr)
	}
	routev1.SetCopilotService(copilotService)

	service.GetCPUThermalZone()

	route.InitFunction()

	//service.MyService.System().GenreateSystemEntry()
	///
	//service.MountLists = make(map[string]*mountlib.MountPoint)
	//configfile.Install()
}

// @title casaOS API
// @version 1.0.0
// @contact.name lauren.pan
// @contact.url https://www.zimaboard.com
// @contact.email lauren.pan@icewhale.org
// @description casaOS v1版本api
// @host 192.168.2.217:8089
// @securityDefinitions.apikey ApiKeyAuth
// @in header
// @name Authorization
// @BasePath /v1
func main() {
	if *versionFlag {
		return
	}

	// Cancelled on SIGTERM/SIGINT (#33).
	ctx, stop := platform.SignalContext()
	defer stop()

	if err := attackTelemetry.Start(ctx); err != nil {
		logger.Error("security telemetry start failed", zap.Error(err))
	}
	defer func() {
		if err := attackTelemetry.Close(); err != nil {
			logger.Error("security telemetry shutdown failed", zap.Error(err))
		}
	}()
	defer copilotService.CloseIdleConnections()
	v1Router := route.InitV1Router()

	v2Router := route.InitV2Router()
	v2DocRouter := route.InitV2DocRouter(_docHTML, _docYAML)
	v3File := route.InitFile()
	mux := &util_http.HandlerMultiplexer{
		HandlerMap: map[string]http.Handler{
			"v1":  v1Router,
			"v2":  v2Router,
			"v3":  v3File,
			"doc": v2DocRouter,

			"metrics": routev1.MetricsHandler(),
		},
	}

	crontab := cron.New(cron.WithSeconds())
	if _, err := crontab.AddFunc("@every 5s", route.SendAllHardwareStatusBySocket); err != nil {
		logger.Error("add crontab error", zap.Error(err))
	}
	if _, err := crontab.AddFunc("@every 1h", service.PurgeRecycleBin); err != nil {
		logger.Error("add crontab error", zap.Error(err))
	}

	crontab.Start()
	defer crontab.Stop()

	listener, err := net.Listen("tcp", net.JoinHostPort(LOCALHOST, "0"))
	if err != nil {
		panic(err)
	}
	routers := []string{
		"/v1/sys",
		"/v1/backup",
		"/v1/port",
		"/v1/file",
		"/v1/file-manager",
		"/v1/security",
		"/v1/copilot",
		"/v1/folder",
		"/v1/batch",
		"/v1/image",
		"/v1/samba",
		"/v1/notify",
		"/v1/driver",
		"/v1/cloud",
		"/v1/recover",
		"/v1/other",
		"/v1/zt",
		"/v1/test",
		route.V2APIPath,
		route.V2DocPath,
		route.V3FilePath,
		metrics.Path,
	}
	// Registered in the background, retrying with backoff for as long as the
	// service runs and again whenever the gateway or the message bus restarts
	// on a new address (#34).
	platform.RegistrationLogger = logRegistration
	go platform.KeepRegistered(ctx, "gateway routes", filepath.Join(config.CommonInfo.RuntimePath, external.ManagementURLFilename),
		func(ctx context.Context, gatewayAddress string) error {
			return platform.RegisterGatewayRoutes(ctx, gatewayAddress, "http://"+listener.Addr().String(), routers...)
		})

	// register at message bus
	go platform.KeepRegistered(ctx, "message bus event types", filepath.Join(config.CommonInfo.RuntimePath, external.MessageBusAddressFilename),
		func(ctx context.Context, _ string) error {
			response, err := service.MyService.MessageBus().RegisterEventTypesWithResponse(ctx, common.EventTypes)
			if err != nil {
				return err
			}
			if response.StatusCode() != http.StatusOK {
				return fmt.Errorf("message bus answered %s: %s", response.Status(), response.Body)
			}
			return nil
		})

	// Alerts when a configuration backup failed (#199).
	go service.WatchConfigBackups(ctx)

	go func() {
		time.Sleep(time.Second * 2)
		// v0.3.6
		if config.ServerInfo.HttpPort != "" {
			changePort := model.ChangePortRequest{}
			changePort.Port = config.ServerInfo.HttpPort
			err := service.MyService.Gateway().ChangePort(&changePort)
			if err == nil {
				config.Cfg.Section("server").Key("HttpPort").SetValue("")
				if err := platform.WriteToFileAtomic(config.SystemConfigInfo.ConfigPath, 0o644, config.Cfg); err != nil {
					logger.Error("error when saving the config after moving the port to the gateway", zap.Error(err))
				}
			}
		}
	}()

	urlFilePath := filepath.Join(config.CommonInfo.RuntimePath, "casaos.url")
	if err := file.CreateFileAndWriteContent(urlFilePath, "http://"+listener.Addr().String()); err != nil {
		logger.Error("error when creating address file", zap.Error(err),
			zap.Any("address", listener.Addr().String()),
			zap.Any("filepath", urlFilePath),
		)
	}

	// run any script that needs to be executed
	scriptDirectory := filepath.Join(platform.ConfigDir(), "start.d")
	command.ExecuteScripts(scriptDirectory)

	if supported, err := daemon.SdNotify(false, daemon.SdNotifyReady); err != nil {
		logger.Error("Failed to notify systemd that casaos main service is ready", zap.Any("error", err))
	} else if supported {
		logger.Info("Notified systemd that casaos main service is ready")
	} else {
		logger.Info("This process is not running as a systemd service.")
	}
	// http.HandleFunc("/v1/file/test", func(w http.ResponseWriter, r *http.Request) {

	// 	//http.ServeFile(w, r, r.URL.Path[1:])
	// 	http.ServeFile(w, r, "/DATA/test.img")
	// })
	// go http.ListenAndServe(":8081", nil)

	s := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second, // fix G112: Potential slowloris attack (see https://github.com/securego/gosec)
	}

	logger.Info("CasaOS main service is listening...", zap.Any("address", listener.Addr().String()))
	// defer service.MyService.Storage().UnmountAllStorage()
	// not using http.serve() to fix G114: Use of net/http serve function that has no support for setting timeouts (see https://github.com/securego/gosec)
	if err := platform.ServeUntilShutdown(ctx, platform.ShutdownTimeout, platform.Listener{Server: s, Listener: listener}); err != nil {
		logger.Error("CasaOS main service stopped with an error", zap.Error(err))
		os.Exit(1)
	}
	// Let app installs, updates and file copies started by requests finish
	// before the process exits (#33).
	if cancelled, abandoned := platform.WaitForJobs(platform.JobsTimeout, platform.JobsGrace); len(cancelled) > 0 {
		logger.Error("background jobs did not finish in time and were cancelled", zap.Strings("cancelled", cancelled), zap.Strings("still_running", abandoned))
	}
	logger.Info("CasaOS main service stopped")
}

// logRegistration routes platform.KeepRegistered's progress to the service log.
func logRegistration(msg string, err error) {
	if err != nil {
		logger.Error(msg, zap.Error(err))
		return
	}
	logger.Info(msg)
}
