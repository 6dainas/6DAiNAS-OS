package route

import (
	"crypto/ecdsa"
	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	echojwt "github.com/labstack/echo-jwt/v4"
	"net/http"
	"strconv"

	"github.com/IceWhaleTech/CasaOS-Common/external"
	"github.com/IceWhaleTech/CasaOS-Common/utils/jwt"
	"github.com/IceWhaleTech/CasaOS/common"
	"github.com/IceWhaleTech/CasaOS/configbackup"
	"github.com/IceWhaleTech/CasaOS/pkg/config"
	"github.com/IceWhaleTech/CasaOS/pkg/fileaccess"
	v1 "github.com/IceWhaleTech/CasaOS/route/v1"
	"github.com/labstack/echo/v4"
	echo_middleware "github.com/labstack/echo/v4/middleware"
)

func InitV1Router() http.Handler {
	e := echo.New()
	e.IPExtractor = platform.ClientIP

	// No CORS middleware: browsers reach this API only through the gateway,
	// which serves the UI from the same origin and refuses other origins (#19).
	e.Use(echo_middleware.BodyLimit(fileaccess.MaxRequestBody))
	e.Use(echo_middleware.Gzip())
	e.Use(echo_middleware.Recover())
	// Path only: query strings never reach the logs (#18).
	e.Use(echo_middleware.LoggerWithConfig(echo_middleware.LoggerConfig{Format: platform.AccessLogFormat}))

	e.GET("/ping", func(ctx echo.Context) error {
		return ctx.String(200, "pong")
	})
	// Cloud-drive OAuth callback. The provider's redirect can't carry the
	// user's token, so it stays outside the JWT group, but it only accepts
	// a one-time state issued to a logged-in user by GET /v1/driver (#21).
	// Requests without a state get an error page.
	e.GET("/v1/recover/:type", v1.GetRecoverStorage)
	e.GET("/v1/recover/:type/", v1.GetRecoverStorage)
	e.GET("/v1/recover/:type/:state", v1.GetRecoverStorage)
	e.GET("/v1/recover/:type/:state/", v1.GetRecoverStorage)
	v1Group := e.Group("/v1")
	//	e.Any("/v1/test", v1.CheckNetwork)
	v1Group.Use(echojwt.WithConfig(echojwt.Config{
		Skipper: func(c echo.Context) bool {
			return platform.IsTrustedServiceRequest(c.Request().Header.Get(platform.ServiceTokenHeader), c.RealIP())
		},
		ParseTokenFunc: func(c echo.Context, token string) (interface{}, error) {
			valid, claims, err := jwt.Validate(token, func() (*ecdsa.PublicKey, error) { return external.GetPublicKey(config.CommonInfo.RuntimePath) })
			if err != nil || !valid {
				return nil, echo.ErrUnauthorized
			}
			// Access tokens (or the session cookie's token on the routes
			// that accept it) only, and not revoked (#18).
			if platform.CheckToken(claims.Issuer, platform.ExpectedIssuer(c.Get(platform.TokenSourceKey)), claims.ID, claims.RegisteredClaims.ID) != nil {
				return nil, echo.ErrUnauthorized
			}

			c.Request().Header.Set("user_id", strconv.Itoa(claims.ID))

			return claims, nil
		},
		TokenLookupFuncs: []echo_middleware.ValuesExtractor{
			func(ctx echo.Context) ([]string, error) {
				if h := ctx.Request().Header.Get(echo.HeaderAuthorization); h != "" {
					return []string{h}, nil
				}
				// Downloads, thumbnails and the terminal/drop websockets
				// can't send a header: they use the session cookie.
				if tok := platform.BrowserCookieToken(ctx.Request()); tok != "" {
					ctx.Set(platform.TokenSourceKey, platform.IssuerBrowser)
					return []string{tok}, nil
				}
				return []string{""}, nil
			},
		},
	}))
	// Then the account's role (#17).
	v1Group.Use(requireRole(trustedServiceRequest))
	{

		v1SysGroup := v1Group.Group("/sys")
		v1SysGroup.Use()
		{
			v1SysGroup.GET("/version", v1.GetSystemCheckVersion) // version/check
			// These three told anyone on the network the OS, disks and
			// version, and could be used to fill the notification list (#40).
			v1SysGroup.GET("/version/check", v1.GetSystemCheckVersion)
			v1SysGroup.GET("/version/current", func(ctx echo.Context) error {
				return ctx.String(http.StatusOK, common.VERSION)
			})
			v1SysGroup.GET("/debug", v1.GetSystemConfigDebug)

			v1SysGroup.POST("/update", v1.SystemUpdate)

			v1SysGroup.GET("/hardware", v1.GetSystemHardwareInfo) // hardware/info

			v1SysGroup.GET("/wsssh", v1.WsSsh)
			v1SysGroup.POST("/ssh-login", v1.PostSshLogin)
			// v1SysGroup.GET("/config", v1.GetSystemConfig) //delete
			// v1SysGroup.POST("/config", v1.PostSetSystemConfig)
			v1SysGroup.GET("/logs", v1.GetCasaOSErrorLogs) // error/logs
			// v1SysGroup.GET("/widget/config", v1.GetWidgetConfig)//delete
			// v1SysGroup.POST("/widget/config", v1.PostSetWidgetConfig)//delete

			v1SysGroup.POST("/stop", v1.PostKillCasaOS)

			v1SysGroup.GET("/utilization", v1.GetSystemUtilization)
			// v1SysGroup.GET("/cpu", v1.GetSystemCupInfo)
			// v1SysGroup.GET("/mem", v1.GetSystemMemInfo)
			// v1SysGroup.GET("/disk", v1.GetSystemDiskInfo)
			// v1SysGroup.GET("/network", v1.GetSystemNetInfo)

			v1SysGroup.GET("/server-info", nil)
			v1SysGroup.PUT("/server-info", nil)
			// v1SysGroup.GET("/port", v1.GetCasaOSPort)
			// v1SysGroup.PUT("/port", v1.PutCasaOSPort)
			v1SysGroup.GET("/proxy", v1.GetSystemProxy)
			v1SysGroup.PUT("/state/:state", v1.PutSystemState)
			v1SysGroup.GET("/entry", v1.GetSystemEntry)
			// Settings of /metrics, which has its own token (#198).
			v1SysGroup.GET("/metrics", v1.GetMetricsSettings)
			v1SysGroup.PUT("/metrics", v1.PutMetricsSettings)
			v1SysGroup.POST("/metrics/token", v1.PostMetricsToken)
		}
		v1PortGroup := v1Group.Group("/port")
		v1PortGroup.Use()
		{
			v1PortGroup.GET("/", v1.GetPort)              // app/port
			v1PortGroup.GET("/state/:port", v1.PortCheck) // app/check/:port
		}
		v1FileGroup := v1Group.Group("/file")
		v1FileGroup.Use()
		{
			v1FileGroup.GET("", v1.GetDownloadSingleFile) // download/:path
			v1FileGroup.POST("", v1.PostCreateFile)
			v1FileGroup.PUT("", v1.PutFileContent)
			v1FileGroup.PUT("/name", v1.RenamePath)
			// file/rename
			v1FileGroup.GET("/content", v1.GetFilerContent) // file/read

			// File uploads need to be handled separately, and will not be modified here
			// v1FileGroup.POST("/upload", v1.PostFileUpload)
			v1FileGroup.POST("/upload", v1.PostFileUpload)
			v1FileGroup.GET("/upload", v1.GetFileUpload)
			// v1FileGroup.GET("/download", v1.UserFileDownloadCommonService)
			v1FileGroup.GET("/ws", v1.ConnectWebSocket)
			v1FileGroup.GET("/peers", v1.GetPeers)
		}
		v1FileManagerGroup := v1Group.Group("/file-manager")
		v1FileManagerGroup.Use()
		{
			v1FileManagerGroup.GET("", v1.GetFileManagerList)
			v1FileManagerGroup.POST("/folder", v1.PostFileManagerFolder)
			v1FileManagerGroup.PUT("/name", v1.PutFileManagerName)
			v1FileManagerGroup.POST("/operate", v1.PostFileManagerOperate)
			v1FileManagerGroup.POST("/permanent-delete", v1.PostFileManagerPermanentDelete)
			v1FileManagerGroup.POST("/upload", v1.PostFileManagerUpload)
			v1FileManagerGroup.GET("/download", v1.GetFileManagerDownload)
			v1FileManagerGroup.GET("/content", v1.GetFileManagerContent)
			v1FileManagerGroup.PUT("/content", v1.PutFileManagerContent)
		}
		v1CloudGroup := v1Group.Group("/cloud")
		v1CloudGroup.Use()
		{
			v1CloudGroup.GET("", v1.ListStorages)
			v1CloudGroup.DELETE("", v1.UmountStorage)
		}
		v1DriverGroup := v1Group.Group("/driver")
		v1DriverGroup.Use()
		{
			v1DriverGroup.GET("", v1.ListDriverInfo)
		}

		v1FolderGroup := v1Group.Group("/folder")
		v1FolderGroup.Use()
		{
			v1FolderGroup.PUT("/name", v1.RenamePath)
			v1FolderGroup.GET("", v1.DirPath)   ///file/dirpath
			v1FolderGroup.POST("", v1.MkdirAll) ///file/mkdir
			v1FolderGroup.GET("/size", v1.GetSize)
			v1FolderGroup.GET("/count", v1.GetFileCount)
		}
		v1BatchGroup := v1Group.Group("/batch")
		v1BatchGroup.Use()
		{

			v1BatchGroup.DELETE("", v1.DeleteFile) // file/delete
			v1BatchGroup.DELETE("/:id/task", v1.DeleteOperateFileOrDir)
			v1BatchGroup.POST("/task", v1.PostOperateFileOrDir) // file/operate
			v1BatchGroup.GET("", v1.GetDownloadFile)
		}
		v1ImageGroup := v1Group.Group("/image")
		v1ImageGroup.Use()
		{
			v1ImageGroup.GET("", v1.GetFileImage)
		}
		v1SambaGroup := v1Group.Group("/samba")
		v1SambaGroup.Use()
		{
			v1ConnectionsGroup := v1SambaGroup.Group("/connections")
			v1ConnectionsGroup.Use()
			{
				v1ConnectionsGroup.GET("", v1.GetSambaConnectionsList)
				v1ConnectionsGroup.POST("", v1.PostSambaConnectionsCreate)
				v1ConnectionsGroup.POST("/:id/connect", v1.PostSambaConnectionsConnect)
				v1ConnectionsGroup.DELETE("/:id", v1.DeleteSambaConnections)
			}
			v1SambaGroup.GET("/credentials", v1.GetSambaCredentials)
			v1SambaGroup.PUT("/credentials", v1.PutSambaCredentials)
			v1SambaGroup.GET("/recycle-bin", v1.GetRecycleBin)
			v1SambaGroup.PUT("/recycle-bin", v1.PutRecycleBinSettings)
			v1SambaGroup.POST("/recycle-bin/restore", v1.PostRecycleBinRestore)
			v1SambaGroup.POST("/recycle-bin/delete", v1.PostRecycleBinDelete)
			v1SharesGroup := v1SambaGroup.Group("/shares")
			v1SharesGroup.Use()
			{
				v1SharesGroup.GET("", v1.GetSambaSharesList)
				v1SharesGroup.POST("", v1.PostSambaSharesCreate)
				v1SharesGroup.DELETE("/:id", v1.DeleteSambaShares)
				v1SharesGroup.GET("/status", v1.GetSambaStatus)
			}
		}
		v1NotifyGroup := v1Group.Group("/notify")
		v1NotifyGroup.Use()
		{
			v1NotifyGroup.POST("/:path", v1.PostNotifyMessage)
			// merge to system
			v1NotifyGroup.POST("/system_status", v1.PostSystemStatusNotify)
		}

		// /v1/other/search fetched any URL a caller named and returned
		// the body (#23). Nothing used it, so it was removed.
		v1SecurityGroup := v1Group.Group("/security")
		{
			v1SecurityGroup.GET("/attack-map", v1.GetSecurityAttackMap)
		}
		// Configuration backups (#199).
		v1.RegisterConfigBackup(v1Group.Group("/backup"), configbackup.New())

		v1ZerotierGroup := v1Group.Group("/zt")
		v1ZerotierGroup.Use()
		{
			v1ZerotierGroup.Any("/*url", v1.ZerotierProxy)
		}
	}

	// Copilot is deliberately registered outside the legacy /v1 group. Legacy
	// routes trust loopback gateway traffic; Copilot always validates a JWT and
	// derives identity from typed claims, including for loopback requests.
	v1CopilotGroup := e.Group("/v1/copilot")
	v1CopilotGroup.Use(copilotJWTMiddleware(), requireRole(nil))
	{
		v1CopilotGroup.GET("/status", v1.GetCopilotStatus)
		v1CopilotGroup.POST("/chat", v1.PostCopilotChat)
	}

	// Who changed what goes into the audit log (#200).
	return platform.AuditHandler(e)
}

func copilotJWTMiddleware() echo.MiddlewareFunc {
	return echojwt.WithConfig(echojwt.Config{
		ParseTokenFunc: func(_ echo.Context, token string) (interface{}, error) {
			valid, claims, err := jwt.Validate(token, func() (*ecdsa.PublicKey, error) {
				return external.GetPublicKey(config.CommonInfo.RuntimePath)
			})
			if err != nil || !valid || claims == nil || claims.ID <= 0 {
				return nil, echo.ErrUnauthorized
			}
			// Header access tokens only, and not revoked (#18).
			if platform.CheckToken(claims.Issuer, platform.IssuerAccess, claims.ID, claims.RegisteredClaims.ID) != nil {
				return nil, echo.ErrUnauthorized
			}
			return claims, nil
		},
		TokenLookupFuncs: []echo_middleware.ValuesExtractor{
			func(ctx echo.Context) ([]string, error) {
				return []string{ctx.Request().Header.Get(echo.HeaderAuthorization)}, nil
			},
		},
		ErrorHandler: func(ctx echo.Context, _ error) error {
			ctx.Response().Header().Set(echo.HeaderCacheControl, "private, no-store")
			ctx.Response().Header().Set(echo.HeaderXContentTypeOptions, "nosniff")
			return ctx.JSON(http.StatusUnauthorized, map[string]any{
				"message": "Authentication is required.",
				"error":   map[string]string{"code": "unauthorized"},
			})
		},
	})
}
