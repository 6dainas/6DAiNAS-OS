package main

import (
	"context"
	_ "embed"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"github.com/IceWhaleTech/CasaOS-Common/external"
	"github.com/IceWhaleTech/CasaOS-Common/model"
	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"github.com/coreos/go-systemd/daemon"

	"github.com/IceWhaleTech/CasaOS-Gateway/common"
	"github.com/IceWhaleTech/CasaOS-Gateway/pkg"
	"github.com/IceWhaleTech/CasaOS-Gateway/route"
	"github.com/IceWhaleTech/CasaOS-Gateway/service"
	"go.uber.org/fx"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

const localhost = "127.0.0.1"

var (
	commit = "private build"
	date   = "private build"

	_state   *service.State
	_gateway *http.Server
	_https   *service.HTTPS

	_managementServiceReady = make(chan struct{})
	_gatewayServiceReady    = make(chan struct{})

	//go:embed build/sysroot/etc/6dainas-os/gateway.ini.sample
	_confSample string
)

func init() {
	versionFlag := flag.Bool("v", false, "version")
	wwwPathFlag := flag.String("w", platform.WWWDir(), "www path")
	flag.Parse()

	if *versionFlag {
		fmt.Printf("v%s\n", common.Version)
		os.Exit(0)
	}

	println("git commit:", commit)
	println("build date:", date)

	_state = service.NewState()

	// create default config file if not exist. Written atomically (#32): a
	// crash mid-write must not leave an empty config behind.
	ConfigFilePath := filepath.Join(platform.ConfigDir(), common.GatewayName+"."+common.GatewayConfigType)
	if _, err := os.Stat(ConfigFilePath); os.IsNotExist(err) {
		fmt.Println("config file not exist, create it")
		if err := platform.WriteFileAtomic(ConfigFilePath, []byte(_confSample), 0o644); err != nil {
			panic(err)
		}
	}

	config, err := common.LoadConfig()
	if err != nil {
		panic(err)
	}

	logger.LogInitWithWriterSyncers(zapcore.AddSync(os.Stdout), zapcore.AddSync(platform.LogFile(config.GetString(common.ConfigKeyLogPath), config.GetString(common.ConfigKeyLogSaveName), config.GetString(common.ConfigKeyLogFileExt))))

	runtimePath := config.GetString(common.ConfigKeyRuntimePath)
	if err := _state.SetRuntimePath(runtimePath); err != nil {
		logger.Error("Failed to set runtime path", zap.Any("error", err), zap.Any(common.ConfigKeyRuntimePath, runtimePath))
		panic(err)
	}

	gatewayPort := config.GetString(common.ConfigKeyGatewayPort)
	if err := _state.SetGatewayPort(gatewayPort); err != nil {
		logger.Error("Failed to set gateway port", zap.Any("error", err), zap.Any(common.ConfigKeyGatewayPort, gatewayPort))
		panic(err)
	}

	if err := _state.SetWWWPath(*wwwPathFlag); err != nil {
		logger.Error("Failed to set www path", zap.Any("error", err), zap.String("wwwpath", *wwwPathFlag))
		panic(err)
	}

	if err := checkPrequisites(_state); err != nil {
		logger.Error("Failed to check prequisites", zap.Any("error", err))
		panic(err)
	}

	_state.OnGatewayPortChange(func(port string) error {
		config.Set(common.ConfigKeyGatewayPort, port)
		return common.WriteConfigAtomic(config)
	})

	// A mistake in the HTTPS settings must not take the web UI away, which
	// is where the owner would notice it: it is logged and HTTP stays (#36).
	settings, err := service.LoadHTTPSSettings(config)
	if err == nil && settings.Enabled {
		_https, err = service.NewHTTPS(settings, common.TLSDir(config))
	}
	if err != nil {
		logger.Error("HTTPS is off: the settings in gateway.ini can't be used", zap.Error(err))
	}
}

func main() {
	// The gateway validates the service token on its management API (#4).
	// It must NOT install platform.InstallServiceTokenTransport: it proxies
	// untrusted client requests to local services via http.DefaultTransport.
	if _, err := platform.LoadOrCreateServiceToken(); err != nil {
		logger.Error("failed to load the service token", zap.Error(err))
	}

	pidFilename, err := writePidFile(_state.GetRuntimePath())
	if err != nil {
		logger.Error("Failed to write pid file to runtime path", zap.Any("error", err), zap.Any("runtimePath", _state.GetRuntimePath()))
		panic(err)
	}

	defer cleanupFiles(
		_state.GetRuntimePath(),
		pidFilename, external.ManagementURLFilename, external.StaticURLFilename,
	)

	// Cancelled on SIGTERM/SIGINT (#33).
	ctx, stop := platform.SignalContext()
	defer stop()

	go func() {
		<-_managementServiceReady
		<-_gatewayServiceReady

		if supported, err := daemon.SdNotify(false, daemon.SdNotifyReady); err != nil {
			logger.Error("Failed to notify systemd that gateway is ready", zap.Any("error", err))
		} else if supported {
			logger.Info("Notified systemd that gateway is ready")
		} else {
			logger.Info("This process is not running as a systemd service.")
		}
	}()

	app := fx.New(
		fx.Provide(func() *service.State { return _state }),
		fx.Provide(service.NewManagementService),
		fx.Provide(route.NewManagementRoute),
		fx.Provide(route.NewGatewayRoute),
		fx.Provide(route.NewStaticRoute),
		fx.Invoke(run),
	)

	startErr := app.Start(ctx)
	if startErr != nil && !errors.Is(startErr, context.Canceled) {
		logger.Error("Failed to start gateway", zap.Any("error", startErr))
	} else {
		<-ctx.Done()
	}

	// Stop every server (management, gateway, static web) and let in-flight
	// requests finish within platform.ShutdownTimeout (#33).
	logger.Info("Stopping gateway...")
	stopCtx, cancel := context.WithTimeout(context.Background(), platform.ShutdownTimeout)
	defer cancel()
	if err := app.Stop(stopCtx); err != nil {
		logger.Error("Error when stopping gateway", zap.Any("error", err))
	}

	if startErr != nil && !errors.Is(startErr, context.Canceled) {
		cleanupFiles(_state.GetRuntimePath(), pidFilename, external.ManagementURLFilename, external.StaticURLFilename)
		os.Exit(1)
	}
	logger.Info("Gateway stopped")
}

// serveInBackground serves srv on listener. Serve errors other than a
// requested shutdown are fatal, as before.
func serveInBackground(name string, srv *http.Server, listener net.Listener) {
	go func() {
		if err := srv.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error(name+" server error", zap.Any("error", err))
			os.Exit(1)
		}
	}()
}

func run(
	lifecycle fx.Lifecycle,
	management *service.Management,
	managementRoute *route.ManagementRoute,
	gatewayRoute *route.GatewayRoute,
	staticRoute *route.StaticRoute,
) {
	// management server
	var managementServer *http.Server
	lifecycle.Append(
		fx.Hook{
			OnStart: func(context.Context) error {
				listener, err := net.Listen("tcp", net.JoinHostPort(localhost, "0"))
				if err != nil {
					return err
				}

				managementServer = &http.Server{
					Handler:           managementRoute.GetRoute(),
					ReadHeaderTimeout: 5 * time.Second,
				}

				urlFilePath, err := writeAddressFile(_state.GetRuntimePath(), external.ManagementURLFilename, "http://"+listener.Addr().String())
				if err != nil {
					return err
				}

				logger.Info("Management service is listening...",
					zap.Any("address", listener.Addr().String()),
					zap.Any("filepath", urlFilePath),
				)
				serveInBackground("management", managementServer, listener)

				if err := management.CreateRoute(&model.Route{
					Path:   "/v1/gateway/port",
					Target: "http://" + listener.Addr().String(),
				}); err != nil {
					return err
				}

				_managementServiceReady <- struct{}{}

				return nil
			},
			OnStop: func(ctx context.Context) error {
				if managementServer == nil {
					return nil
				}
				return managementServer.Shutdown(ctx)
			},
		},
	)

	// gateway service
	lifecycle.Append(
		fx.Hook{
			OnStart: func(ctx context.Context) error {
				var route http.Handler = gatewayRoute.GetRoute()
				if _https != nil {
					if err := _https.Start(route); err != nil {
						logger.Error("HTTPS is off: it could not be started", zap.Error(err))
					} else {
						logger.Info("HTTPS is on", zap.String("address", _https.Addr()))
						route = _https.RedirectHTTP(route)
					}
				}

				if _state.GetGatewayPort() == "" {
					// check if a port is available starting from port 80/8080
					portsToCheck := []int{}
					for i := 80; i < 90; i++ {
						portsToCheck = append(portsToCheck, i)
					}

					for i := 8080; i < 8090; i++ {
						portsToCheck = append(portsToCheck, i)
					}

					port := ""
					for _, p := range portsToCheck {
						port = fmt.Sprintf("%d", p)
						logger.Info("Checking if port is available...", zap.Any("port", port))
						if listener, err := net.Listen("tcp", net.JoinHostPort("", port)); err == nil {
							if err = listener.Close(); err != nil {
								logger.Error("Failed to close listener", zap.Any("error", err), zap.Any("port", port))
								continue
							}
							break
						}
					}

					if port == "" {
						return errors.New("No port available for gateway to use")
					}

					if err := _state.SetGatewayPort(port); err != nil {
						return err
					}
				}

				_state.OnGatewayPortChange(func(port string) error {
					return reloadGateway(port, route)
				})

				if err := reloadGateway(_state.GetGatewayPort(), route); err != nil {
					return err
				}

				_gatewayServiceReady <- struct{}{}

				return nil
			},
			OnStop: func(ctx context.Context) error {
				var errs []error
				if _https != nil {
					errs = append(errs, _https.Shutdown(ctx))
				}
				if _gateway != nil {
					errs = append(errs, _gateway.Shutdown(ctx))
				}
				return errors.Join(errs...)
			},
		})

	// static web
	var staticServer *http.Server
	lifecycle.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			listener, err := net.Listen("tcp", net.JoinHostPort(localhost, "0"))
			if err != nil {
				return err
			}

			staticServer = &http.Server{
				Handler:           staticRoute.GetRoute(),
				ReadHeaderTimeout: 5 * time.Second,
			}

			target := "http://" + listener.Addr().String()

			urlFilePath, err := writeAddressFile(_state.GetRuntimePath(), external.StaticURLFilename, target)
			if err != nil {
				return err
			}

			if err := management.CreateRoute(&model.Route{
				Path:   "/",
				Target: target,
			}); err != nil {
				return err
			}

			logger.Info(
				"Static web service is listening...",
				zap.Any("address", listener.Addr().String()),
				zap.Any("filepath", urlFilePath),
			)
			// Serve in the background so OnStart returns and OnStop can
			// shut the server down; it used to block here forever.
			serveInBackground("static web", staticServer, listener)
			return nil
		},
		OnStop: func(ctx context.Context) error {
			if staticServer == nil {
				return nil
			}
			return staticServer.Shutdown(ctx)
		},
	})
}

func reloadGateway(port string, route http.Handler) error {
	listener, err := net.Listen("tcp", net.JoinHostPort("", port))
	if err != nil {
		return err
	}

	addr := listener.Addr().String()

	if _gateway != nil && _gateway.Addr == addr {
		logger.Info("Port is the same as current running gateway - no change is required")
		return nil
	}

	// start new gateway
	gatewayNew := &http.Server{
		Addr:              addr,
		Handler:           route,
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		err := gatewayNew.Serve(listener)
		if err != nil {
			if errors.Is(err, http.ErrServerClosed) {
				logger.Info("A gateway is stopped", zap.Any("address", gatewayNew.Addr))
				return
			}
			logger.Error("Error when serving a gateway", zap.Any("error", err), zap.Any("address", gatewayNew.Addr))
		}
	}()

	// test if gateway is running
	url := "http://" + addr + "/ping"
	if err := pkg.CheckURLWithRetry(url, 10, time.Second, 5*time.Second, func(retriesLeft uint) {
		logger.Info("Checking if service at URL is running...", zap.Any("url", url), zap.Any("retry", retriesLeft))
	}); err != nil {
		return err
	}

	logger.Info("New gateway is listening...", zap.Any("address", gatewayNew.Addr))

	// stop old gateway
	if _gateway != nil {
		gatewayOld := _gateway
		go func() {
			logger.Info("Stopping previous gateway in 1 seconds...", zap.Any("address", gatewayOld.Addr))
			time.Sleep(time.Second) // so that any request to the old gateway gets a response
			if err := platform.ShutdownServers(platform.ShutdownTimeout, gatewayOld); err != nil {
				logger.Error("Error when stopping previous gateway", zap.Any("error", err), zap.Any("address", gatewayOld.Addr))
			}
		}()
	}

	_gateway = gatewayNew

	return nil
}

func writePidFile(runtimePath string) (string, error) {
	filename := "gateway.pid"
	filepath := filepath.Join(runtimePath, filename)
	return filename, os.WriteFile(filepath, []byte(fmt.Sprintf("%d", os.Getpid())), 0o640)
}

func writeAddressFile(runtimePath string, filename string, address string) (string, error) {
	err := os.MkdirAll(runtimePath, 0o755)
	if err != nil {
		return "", err
	}

	filepath := filepath.Join(runtimePath, filename)
	// Group-readable: every service reads the others' addresses to know
	// where the service token may be sent (#24).
	return filepath, os.WriteFile(filepath, []byte(address), 0o640)
}

func cleanupFiles(runtimePath string, filenames ...string) {
	for _, filename := range filenames {
		err := os.Remove(filepath.Join(runtimePath, filename))
		if err != nil {
			logger.Error("Failed to cleanup file", zap.Any("error", err), zap.Any("filename", filename))
		}
	}
}

func checkPrequisites(state *service.State) error {
	path := state.GetRuntimePath()

	err := os.MkdirAll(path, 0o755)
	if err != nil {
		return fmt.Errorf("please ensure the owner of this service has write permission to that path %s", path)
	}

	return nil
}
