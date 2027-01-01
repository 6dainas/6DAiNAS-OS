//go:generate bash -c "mkdir -p codegen/user_service && go run github.com/deepmap/oapi-codegen/cmd/oapi-codegen@v1.12.4 -generate types,server,spec -package codegen api/user-service/openapi.yaml > codegen/user_service/user_service_api.go"
//go:generate bash -c "mkdir -p codegen/message_bus && go run github.com/deepmap/oapi-codegen/cmd/oapi-codegen@v1.12.4 -package message_bus ../message-bus/api/message_bus/openapi.yaml > codegen/message_bus/api.go"
package main

import (
	"context"
	_ "embed"
	"flag"
	"fmt"
	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/IceWhaleTech/CasaOS-Common/external"
	util_http "github.com/IceWhaleTech/CasaOS-Common/utils/http"
	"github.com/IceWhaleTech/CasaOS-Common/utils/jwt"
	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"github.com/IceWhaleTech/CasaOS-UserService/codegen/message_bus"
	"github.com/IceWhaleTech/CasaOS-UserService/common"
	"github.com/IceWhaleTech/CasaOS-UserService/pkg/config"
	"github.com/IceWhaleTech/CasaOS-UserService/pkg/sqlite"
	"github.com/IceWhaleTech/CasaOS-UserService/pkg/utils/encryption"
	"github.com/IceWhaleTech/CasaOS-UserService/pkg/utils/random"
	"github.com/IceWhaleTech/CasaOS-UserService/route"
	v1 "github.com/IceWhaleTech/CasaOS-UserService/route/v1"
	"github.com/IceWhaleTech/CasaOS-UserService/service"
	"github.com/IceWhaleTech/CasaOS-UserService/service/alerts"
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

	//go:embed api/user-service/openapi.yaml
	_docYAML string

	//go:embed build/sysroot/etc/6dainas-os/user-service.conf.sample
	_confSample string
)

func init() {
	configFlag := flag.String("c", "", "config address")
	dbFlag := flag.String("db", "", "db path")
	resetUserFlag := flag.Bool("ru", false, "reset user")
	userFlag := flag.String("user", "", "user name")
	versionFlag := flag.Bool("v", false, "version")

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

	// A database that cannot be opened or migrated stops the service:
	// running on a half-migrated schema would report writes that never
	// happened (#53).
	sqliteDB, err := sqlite.GetDb(*dbFlag)
	if err != nil {
		logger.Error("failed to open the user database", zap.Error(err))
		fmt.Fprintln(os.Stderr, "failed to open the user database:", err)
		os.Exit(1)
	}
	service.MyService = service.NewService(sqliteDB, config.CommonInfo.RuntimePath)

	// Per-user folders created world-writable by older releases (#39).
	if err := platform.TightenStateSubdirs(config.AppInfo.UserDataPath, isUserID); err != nil {
		logger.Error("failed to tighten the permissions of the user folders", zap.Error(err))
	}

	// Per-user folders moved from the data dir to the user service's own
	// directory (#24); point stored avatar paths at the new place.
	if moved, err := service.MoveUserFilePaths(sqliteDB, platform.DataDir(), config.AppInfo.UserDataPath); err != nil {
		logger.Error("failed to update avatar paths after moving the user folders", zap.Error(err))
	} else if moved > 0 {
		logger.Info("updated avatar paths after moving the user folders", zap.Int("users", moved))
	}

	// -ru is a one-shot command: it must exit here, before main() starts a
	// second user service that registers routes and rewrites the address
	// file of the running one (which breaks login).
	if *resetUserFlag {
		if userFlag == nil || len(*userFlag) == 0 {
			fmt.Println("user is empty")
			os.Exit(1)
		}

		userData := service.MyService.User().GetUserAllInfoByName(*userFlag)

		if userData.Id == 0 {
			fmt.Println("user not exist")
			os.Exit(1)
		}

		password := random.RandomString(16, false)
		passwordHash, err := encryption.HashPassword(password)
		if err != nil {
			panic(fmt.Errorf("hash reset password: %w", err))
		}
		userData.Password = passwordHash
		if err := service.MyService.User().UpdateUserPassword(userData); err != nil {
			fmt.Println("User reset failed:", err)
			os.Exit(1)
		}
		platform.RecordAudit(platform.AuditEntry{User: platform.AuditSystemUser, Action: "user.password", Target: userData.Username, Result: platform.AuditOK})
		fmt.Println("User reset successful")
		fmt.Println("UserName:" + userData.Username)
		fmt.Println("Password:" + password)
		os.Exit(0)
	}
}

func main() {
	// Cancelled on SIGTERM/SIGINT (#33).
	ctx, stop := platform.SignalContext()
	defer stop()

	// Alerts by webhook and email (#197).
	notifier, err := alerts.New(config.AppInfo.DBPath)
	if err != nil {
		logger.Error("failed to load the alert settings", zap.Error(err))
	}
	v1.Alerts = notifier
	go notifier.Run(ctx)

	v1Router := route.InitRouter()
	v2Router := route.InitV2Router()
	v2DocRouter := route.InitV2DocRouter(_docHTML, _docYAML)

	_, publicKey := service.MyService.User().GetKeyPair()

	jswkJSON, err := jwt.GenerateJwksJSON(publicKey)
	if err != nil {
		panic(err)
	}

	mux := &util_http.HandlerMultiplexer{
		HandlerMap: map[string]http.Handler{
			"v1":                                    v1Router,
			"v2":                                    route.WithAdminAPI(v2Router),
			"doc":                                   v2DocRouter,
			strings.SplitN(jwt.JWKSPath, "/", 2)[0]: jwt.JWKSHandler(jswkJSON),
		},
	}

	listener, err := net.Listen("tcp", net.JoinHostPort(localhost, "0"))
	if err != nil {
		panic(err)
	}

	apiPaths := []string{
		"/v1/users",
		route.V2APIPath,
		route.V2DocPath,
		"/" + jwt.JWKSPath,
	}
	apiPaths = append(apiPaths, route.AdminAPIPaths...)
	// Registered in the background, retrying with backoff for as long as the
	// service runs and again whenever the gateway or the message bus restarts
	// on a new address (#34).
	platform.RegistrationLogger = logRegistration
	go platform.KeepRegistered(ctx, "gateway routes", filepath.Join(config.CommonInfo.RuntimePath, external.ManagementURLFilename),
		func(ctx context.Context, gatewayAddress string) error {
			return platform.RegisterGatewayRoutes(ctx, gatewayAddress, "http://"+listener.Addr().String(), apiPaths...)
		})

	// write address file
	addressFilePath, err := writeAddressFile(config.CommonInfo.RuntimePath, external.UserServiceAddressFilename, "http://"+listener.Addr().String())
	if err != nil {
		panic(err)
	}

	if supported, err := daemon.SdNotify(false, daemon.SdNotifyReady); err != nil {
		logger.Error("Failed to notify systemd that user service is ready", zap.Any("error", err))
	} else if supported {
		logger.Info("Notified systemd that user service is ready")
	} else {
		logger.Info("This process is not running as a systemd service.")
	}
	go route.EventListen(ctx, notifier)
	go route.AlertListen(ctx, notifier)
	logger.Info("User service is listening...", zap.Any("address", listener.Addr().String()), zap.String("filepath", addressFilePath))

	var events []message_bus.EventType
	events = append(events, message_bus.EventType{Name: "zimaos:user:save_config", SourceID: common.SERVICENAME, PropertyTypeList: []message_bus.PropertyType{}})
	// register at message bus
	go platform.KeepRegistered(ctx, "message bus event types", filepath.Join(config.CommonInfo.RuntimePath, external.MessageBusAddressFilename),
		func(ctx context.Context, _ string) error {
			response, err := service.MyService.MessageBus().RegisterEventTypesWithResponse(ctx, events)
			if err != nil {
				return err
			}
			if response.StatusCode() != http.StatusOK {
				return fmt.Errorf("message bus answered %s: %s", response.Status(), response.Body)
			}
			return nil
		})

	s := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second, // fix G112: Potential slowloris attack (see https://github.com/securego/gosec)
	}

	// not using http.serve() to fix G114: Use of net/http serve function that has no support for setting timeouts (see https://github.com/securego/gosec)
	if err := platform.ServeUntilShutdown(ctx, platform.ShutdownTimeout, platform.Listener{Server: s, Listener: listener}); err != nil {
		logger.Error("user service stopped with an error", zap.Error(err))
		os.Exit(1)
	}
	logger.Info("user service stopped")
}

// isUserID reports whether name, a folder in the user data directory, is a
// user's folder: those are named after the numeric user id.
func isUserID(name string) bool {
	id, err := strconv.Atoi(name)
	return err == nil && id > 0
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
