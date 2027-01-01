//go:generate bash -c "mkdir -p codegen && go run github.com/deepmap/oapi-codegen/cmd/oapi-codegen@v1.12.4 -generate types,server,spec -package codegen api/local_storage/openapi.yaml > codegen/local_storage_api.go"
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
	"runtime"
	"strings"
	"time"

	util_http "github.com/IceWhaleTech/CasaOS-Common/utils/http"
	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"github.com/IceWhaleTech/CasaOS-LocalStorage/codegen/message_bus"
	"github.com/IceWhaleTech/CasaOS-LocalStorage/common"
	"github.com/IceWhaleTech/CasaOS-LocalStorage/pkg/cache"
	"github.com/IceWhaleTech/CasaOS-LocalStorage/pkg/config"
	"github.com/IceWhaleTech/CasaOS-LocalStorage/pkg/sqlite"
	"github.com/IceWhaleTech/CasaOS-LocalStorage/pkg/utils/merge"
	"github.com/IceWhaleTech/CasaOS-LocalStorage/route"
	"github.com/IceWhaleTech/CasaOS-LocalStorage/service"
	"github.com/coreos/go-systemd/daemon"
	"github.com/robfig/cron/v3"
	"github.com/samber/lo"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

const localhost = "127.0.0.1"

var (
	commit = "private build"
	date   = "private build"

	//go:embed api/index.html
	_docHTML string

	//go:embed api/local_storage/openapi.yaml
	_docYAML string

	//go:embed build/sysroot/etc/6dainas-os/local-storage.conf.sample
	_confSample string
)

func init() {

	configFlag := flag.String("c", "", "config address")
	dbFlag := flag.String("db", "", "db path")

	versionFlag := flag.Bool("v", false, "version")
	initFlag := flag.Bool("init", false, "init local-storage config")

	flag.Parse()

	if *versionFlag {
		fmt.Printf("v%s\n", common.Version)
		os.Exit(0)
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
		*dbFlag = config.AppInfo.DBPath
	}

	sqliteDB := sqlite.GetGlobalDB(*dbFlag)

	service.MyService = service.NewService(sqliteDB)
	service.Cache = cache.Init()
	if initFlag != nil && *initFlag {
		service.MyService.Disk().CheckSerialDiskMount()
		// The pool must be there before Docker starts the apps that use it.
		if strings.ToLower(config.ServerInfo.EnableMergerFS) == "true" && merge.IsMergerFSInstalled() {
			service.MyService.LocalStorage().CheckMergeMount()
		}
		os.Exit(0)
		return
	}
	if strings.ToLower(config.ServerInfo.EnableMergerFS) == "true" {
		if !merge.IsMergerFSInstalled() {
			config.ServerInfo.EnableMergerFS = "false"
			logger.Info("mergerfs is disabled")
		}
	}

	if strings.ToLower(config.ServerInfo.EnableMergerFS) == "true" {
		if !service.MyService.Disk().EnsureDefaultMergePoint() {
			config.ServerInfo.EnableMergerFS = "false"
			logger.Info("mergerfs is disabled")
		}
	}

	if strings.ToLower(config.ServerInfo.EnableMergerFS) == "true" {
		// Before ensureDefaultDirectories, which would fill an unmounted /DATA.
		service.MyService.LocalStorage().CheckMergeMount()
	}

	checkToken2_11()
	if service.MyService.LocalStorage().PoolsMounted() {
		go ensureDefaultDirectories()
	} else {
		logger.Error("a storage pool is not mounted, so the default directories are not created")
	}
	//service.MyService.Disk().EnsureDefaultMergePoint()

}

func checkToken2_11() {
	deviceTree, err := service.MyService.USB().GetDeviceTree()
	if err != nil {
		panic(err)
	}

	if service.MyService.USB().GetSysInfo().KernelArch == "aarch64" && strings.ToLower(config.ServerInfo.USBAutoMount) != "true" && strings.Contains(deviceTree, "Raspberry Pi") {
		service.MyService.USB().UpdateUSBAutoMount("False")
		service.MyService.USB().ExecUSBAutoMountShell("False")
	}
}

func ensureDefaultDirectories() {
	sysType := runtime.GOOS
	var dirArray []string
	if sysType == "linux" {
		dirArray = []string{"/DATA/AppData", "/DATA/Documents", "/DATA/Downloads", "/DATA/Gallery", "/DATA/Media/Movies", "/DATA/Media/TV Shows", "/DATA/Media/Music"}
	}

	if sysType == "windows" {
		dirArray = []string{"C:\\CasaOS\\DATA\\AppData", "C:\\CasaOS\\DATA\\Documents", "C:\\CasaOS\\DATA\\Downloads", "C:\\CasaOS\\DATA\\Gallery", "C:\\CasaOS\\DATA\\Media/Movies", "C:\\CasaOS\\DATA\\Media\\TV Shows", "C:\\CasaOS\\DATA\\Media\\Music"}
	}

	if sysType == "darwin" {
		dirArray = []string{"./CasaOS/DATA/AppData", "./CasaOS/DATA/Documents", "./CasaOS/DATA/Downloads", "./CasaOS/DATA/Gallery", "./CasaOS/DATA/Media/Movies", "./CasaOS/DATA/Media/TV Shows", "./CasaOS/DATA/Media/Music"}
	}

	for _, v := range dirArray {
		if err := platform.EnsureUserDir(v); err != nil {
			logger.Error("ensureDefaultDirectories", zap.Error(err))
		}
	}
}

func main() {
	// Cancelled on SIGTERM/SIGINT (#33): stops the uevent monitor and starts
	// the graceful shutdown below.
	ctx, stop := platform.SignalContext()
	defer stop()

	go monitorUEvent(ctx)

	go sendStorageStats()
	go service.DiskHealth.Run(ctx)
	go service.PoolHealth.Run(ctx)

	crontab := cron.New(cron.WithSeconds())
	if _, err := crontab.AddFunc("@every 5s", sendStorageStats); err != nil {
		logger.Error("crontab add func error", zap.Error(err))
	}

	crontab.Start()
	defer crontab.Stop()

	listener, err := net.Listen("tcp", net.JoinHostPort(localhost, "0"))
	if err != nil {
		panic(err)
	}

	// Tells the dev scripts and health checks where this service listens, as
	// the other services do.
	urlFilePath := filepath.Join(config.CommonInfo.RuntimePath, "local-storage.url")
	if err := os.WriteFile(urlFilePath, []byte("http://"+listener.Addr().String()), 0o644); err != nil {
		logger.Error("error when creating address file", zap.Error(err), zap.String("filepath", urlFilePath))
	}

	// register at gateway
	apiPaths := []string{
		"/v1/usb",
		"/v1/disks",
		"/v1/storage",
		route.V2APIPath,
		route.V2DocPath,
	}
	// Registered in the background, retrying with backoff for as long as the
	// service runs and again whenever the gateway or the message bus restarts
	// on a new address (#34).
	platform.RegistrationLogger = logRegistration
	go platform.KeepRegistered(ctx, "gateway routes", filepath.Join(config.CommonInfo.RuntimePath, external.ManagementURLFilename),
		func(ctx context.Context, gatewayAddress string) error {
			return platform.RegisterGatewayRoutes(ctx, gatewayAddress, "http://"+listener.Addr().String(), apiPaths...)
		})
	go platform.KeepRegistered(ctx, "message bus event types", filepath.Join(config.CommonInfo.RuntimePath, external.MessageBusAddressFilename), RegMsg)
	go service.MyService.Disk().InitCheck()
	v1Router := route.InitV1Router()
	v2Router := route.InitV2Router()
	v2DocRouter := route.InitV2DocRouter(_docHTML, _docYAML)

	mux := &util_http.HandlerMultiplexer{
		HandlerMap: map[string]http.Handler{
			"v1":  v1Router,
			"v2":  v2Router,
			"doc": v2DocRouter,
		},
	}

	if supported, err := daemon.SdNotify(false, daemon.SdNotifyReady); err != nil {
		logger.Error("Failed to notify systemd that local storage service is ready", zap.Error(err))
	} else if supported {
		logger.Info("Notified systemd that local storage service is ready")
	} else {
		logger.Info("This process is not running as a systemd service.")
	}

	logger.Info("LocalStorage service is listening...", zap.Any("address", listener.Addr().String()))

	server := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	if err := platform.ServeUntilShutdown(ctx, platform.ShutdownTimeout, platform.Listener{Server: server, Listener: listener}); err != nil {
		logger.Error("LocalStorage service stopped with an error", zap.Error(err))
		os.Exit(1)
	}
	logger.Info("LocalStorage service stopped")
}

// RegMsg registers this service's event types at the message bus. It is
// called by platform.KeepRegistered, which retries it until it succeeds and
// again whenever the bus restarts (#34).
func RegMsg(ctx context.Context, _ string) error {
	var events []message_bus.EventType
	events = append(events, message_bus.EventType{Name: common.ServiceName + ":merge_status", SourceID: common.ServiceName, PropertyTypeList: []message_bus.PropertyType{}})
	events = append(events, message_bus.EventType{Name: common.ServiceName + ":storage_status", SourceID: common.ServiceName, PropertyTypeList: []message_bus.PropertyType{}})
	events = append(events, message_bus.EventType{Name: service.DiskHealthEvent, SourceID: common.ServiceName, PropertyTypeList: []message_bus.PropertyType{}})
	events = append(events, message_bus.EventType{Name: service.PoolHealthEvent, SourceID: common.ServiceName, PropertyTypeList: []message_bus.PropertyType{}})
	for _, eventTypesByAction := range common.EventTypes {
		events = append(events, lo.Values(eventTypesByAction)...)
	}

	response, err := service.MyService.MessageBus().RegisterEventTypesWithResponse(ctx, events)
	if err != nil {
		return err
	}
	if response.StatusCode() != http.StatusOK {
		return fmt.Errorf("message bus answered %s: %s", response.Status(), response.Body)
	}
	return nil
}

// logRegistration routes platform.KeepRegistered's progress to the service log.
func logRegistration(msg string, err error) {
	if err != nil {
		logger.Error(msg, zap.Error(err))
		return
	}
	logger.Info(msg)
}
