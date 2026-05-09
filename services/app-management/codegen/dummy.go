package codegen

import (
	"encoding/json"
	"strconv"

	"github.com/compose-spec/compose-go/types"
	dockerapi "github.com/docker/compose/v2/pkg/api"
	"github.com/getkin/kin-openapi/openapi3"
	"github.com/labstack/echo/v4"
)

// --- Type aliases ---

type ComposeApp = types.Project
type ContainerSummary = dockerapi.ContainerSummary

type ComposeAppID = string
type StoreAppIDString = string
type AppStoreID = int
type ContainerID = string
type GlobalSettingKey = string
type PortList = []string

// --- Enum: Scheme ---

type Scheme string

const (
	Http  Scheme = "http"
	Https Scheme = "https"
)

// --- Enum: StoreAppAuthorType ---

type StoreAppAuthorType string

const (
	Unknown  StoreAppAuthorType = "unknown"
	Official StoreAppAuthorType = "official"
	ByCasaos StoreAppAuthorType = "bycasaos"
	Community StoreAppAuthorType = "community"
)

// --- Enum: RequestComposeAppStatus ---

type RequestComposeAppStatus string

const (
	RequestComposeAppStatusStart   RequestComposeAppStatus = "start"
	RequestComposeAppStatusStop    RequestComposeAppStatus = "stop"
	RequestComposeAppStatusRestart RequestComposeAppStatus = "restart"
)

// --- Enum: AppStatus ---

type AppStatus string

const (
	Idle     AppStatus = "idle"
	Updating AppStatus = "updating"
)

// --- Enum: AppType ---

type AppType string

const (
	V1app     AppType = "v1app"
	V2app     AppType = "v2app"
	Container AppType = "container"
	Appfile   AppType = "appfile"
)

// --- Store info types ---

type TipsStoreInfo struct {
	Custom *string `json:"custom,omitempty"`
}

type PortStoreInfo struct {
	Container   string            `json:"container"`
	Description map[string]string `json:"description,omitempty"`
}

type DeviceStoreInfo struct {
	Container   *string            `json:"container,omitempty"`
	Description *map[string]string `json:"description,omitempty"`
}

type VolumeStoreInfo struct {
	Container   string            `json:"container"`
	Description map[string]string `json:"description,omitempty"`
}

type EnvStoreInfo struct {
	Container   string            `json:"container"`
	Description map[string]string `json:"description,omitempty"`
}

type AppStoreInfo struct {
	Devices []DeviceStoreInfo `json:"devices,omitempty"`
	Envs    []EnvStoreInfo    `json:"envs,omitempty"`
	Image   string            `json:"image,omitempty"`
	Ports   []PortStoreInfo   `json:"ports,omitempty"`
	Volumes []VolumeStoreInfo `json:"volumes,omitempty"`
}

type ComposeAppStoreInfo struct {
	Apps           *map[string]AppStoreInfo `json:"apps,omitempty"`
	Architectures  *[]string                `json:"architectures,omitempty"`
	Author         string                   `json:"author,omitempty"`
	Category       string                   `json:"category,omitempty"`
	Description    map[string]string        `json:"description,omitempty"`
	Developer      string                   `json:"developer,omitempty"`
	Hostname       *string                  `json:"hostname,omitempty"`
	Icon           string                   `json:"icon,omitempty"`
	Index          string                   `json:"index,omitempty"`
	IsUncontrolled *bool                    `json:"isUncontrolled,omitempty"`
	Main           *string                  `json:"main,omitempty"`
	PortMap        string                   `json:"portMap,omitempty"`
	Scheme         *Scheme                  `json:"scheme,omitempty"`
	ScreenshotLink []string                 `json:"screenshot_link,omitempty"`
	StoreAppID     *string                  `json:"storeAppID,omitempty"`
	Tagline        map[string]string        `json:"tagline,omitempty"`
	Thumbnail      string                   `json:"thumbnail,omitempty"`
	Tips           TipsStoreInfo            `json:"tips,omitempty"`
	Title          map[string]string        `json:"title,omitempty"`
}

type ComposeAppWithStoreInfo struct {
	Compose         *ComposeApp          `json:"compose,omitempty"`
	IsUncontrolled  *bool                `json:"isUncontrolled,omitempty"`
	Status          *string              `json:"status,omitempty"`
	StoreInfo       *ComposeAppStoreInfo `json:"storeInfo,omitempty"`
	UpdateAvailable *bool                `json:"updateAvailable,omitempty"`
}

// --- AppStore metadata ---

type AppStoreMetadata struct {
	ID        *int    `json:"id,omitempty"`
	StoreRoot *string `json:"storeRoot,omitempty"`
	URL       *string `json:"url,omitempty"`
}

// --- Category ---

type CategoryInfo struct {
	Count       *int    `json:"count,omitempty"`
	Description *string `json:"description,omitempty"`
	Font        *string `json:"font,omitempty"`
	ID          *int    `json:"id,omitempty"`
	Name        *string `json:"name,omitempty"`
}

// --- Global setting ---

type GlobalSetting struct {
	Description *string `json:"description,omitempty"`
	Key         *string `json:"key,omitempty"`
	Value       string  `json:"value"`
}

// --- Compose app validation errors ---

type ComposeAppValidationErrorsPortsInUse struct {
	PortsInUse *struct {
		TCP *PortList `json:"TCP,omitempty"`
		UDP *PortList `json:"UDP,omitempty"`
	} `json:"portsInUse,omitempty"`
}

type ComposeAppValidationErrors struct {
	data *ComposeAppValidationErrorsPortsInUse
}

func (c *ComposeAppValidationErrors) FromComposeAppValidationErrorsPortsInUse(v ComposeAppValidationErrorsPortsInUse) error {
	c.data = &v
	return nil
}

func (c ComposeAppValidationErrors) MarshalJSON() ([]byte, error) {
	if c.data != nil {
		return json.Marshal(c.data)
	}
	return []byte("{}"), nil
}

// --- Web grid ---

type WebAppGridItem struct {
	AppType        AppType             `json:"app_type"`
	AuthorType     *StoreAppAuthorType `json:"author_type,omitempty"`
	Hostname       *string             `json:"hostname,omitempty"`
	Icon           *string             `json:"icon,omitempty"`
	Image          *string             `json:"image,omitempty"`
	Index          *string             `json:"index,omitempty"`
	IsUncontrolled *bool               `json:"is_uncontrolled,omitempty"`
	Name           *string             `json:"name,omitempty"`
	Port           *string             `json:"port,omitempty"`
	Scheme         *Scheme             `json:"scheme,omitempty"`
	Status         *string             `json:"status,omitempty"`
	StoreAppID     *string             `json:"store_app_id,omitempty"`
	Title          *map[string]string  `json:"title,omitempty"`
}

// --- Compose app containers ---

type ComposeAppContainers struct {
	Containers *map[string]ContainerSummary `json:"containers,omitempty"`
	Main       *string                      `json:"main,omitempty"`
}

// --- Compose app store info list ---

type ComposeAppStoreInfoLists struct {
	Installed *[]string                    `json:"installed,omitempty"`
	List      *map[string]ComposeAppStoreInfo `json:"list,omitempty"`
}

// --- Compose app store tag ---

type ComposeAppStoreTag struct {
	Tag string `json:"tag"`
}

// --- Upgradable app info ---

type UpgradableAppInfo struct {
	Icon       string    `json:"icon"`
	Status     AppStatus `json:"status"`
	StoreAppID *string   `json:"storeAppID,omitempty"`
	Title      string    `json:"title"`
	Version    string    `json:"version"`
}

// --- Response types ---

type ResponseInternalServerError struct {
	Message *string `json:"message,omitempty"`
}

type ResponseBadRequest struct {
	Message *string `json:"message,omitempty"`
}

type ResponseNotFound struct {
	Message *string `json:"message,omitempty"`
}

type ResponseConflict struct {
	Message *string `json:"message,omitempty"`
}

type ResponseServiceUnavailable struct {
	Message *string `json:"message,omitempty"`
}

type ResponseOK struct {
	Message *string `json:"message,omitempty"`
}

// --- OK response types ---

type ComposeAppListOK struct {
	Data *map[string]ComposeAppWithStoreInfo `json:"data,omitempty"`
}

type ComposeAppOK struct {
	Data    *ComposeAppWithStoreInfo `json:"data,omitempty"`
	Message *string                  `json:"message,omitempty"`
}

type ComposeAppInstallOK struct {
	Message *string `json:"message,omitempty"`
}

type ComposeAppUninstallOK struct {
	Message *string `json:"message,omitempty"`
}

type ComposeAppUpdateOK struct {
	Message *string `json:"message,omitempty"`
}

type ComposeAppUpdateSettingsOK struct {
	Message *string `json:"message,omitempty"`
}

type RequestComposeAppStatusOK struct {
	Message *string `json:"message,omitempty"`
}

type ComposeAppLogsOK struct {
	Data *string `json:"data,omitempty"`
}

type ComposeAppContainersOK struct {
	Data *ComposeAppContainers `json:"data,omitempty"`
}

type ComposeAppHealthCheckOK struct {
	Message *string `json:"message,omitempty"`
}

type ComposeAppBadRequest struct {
	Data    *ComposeAppValidationErrors `json:"data,omitempty"`
	Message *string                     `json:"message,omitempty"`
}

type AppStoreListOK struct {
	Data *[]AppStoreMetadata `json:"data,omitempty"`
}

type AppStoreRegisterOK struct {
	Message *string `json:"message,omitempty"`
}

type AppStoreUnregisterOK struct {
	Message *string `json:"message,omitempty"`
}

type ComposeAppStoreInfoListsOK struct {
	Data    *ComposeAppStoreInfoLists `json:"data,omitempty"`
	Message *string                   `json:"message,omitempty"`
}

type ComposeAppStoreInfoOK struct {
	Data *ComposeAppStoreInfo `json:"data,omitempty"`
}

type ComposeAppStoreTagOK struct {
	Data *ComposeAppStoreTag `json:"data,omitempty"`
}

type CategoryListOK struct {
	Data *[]CategoryInfo `json:"data,omitempty"`
}

type UpgradableAppListOK struct {
	Data *[]UpgradableAppInfo `json:"data,omitempty"`
}

type GlobalSettingsOK struct {
	Data *[]GlobalSetting `json:"data,omitempty"`
}

type GlobalSettingOK struct {
	Data *GlobalSetting `json:"data,omitempty"`
}

type ContainerHealthCheckOK struct {
	Message *string `json:"message,omitempty"`
}

type ContainerRecreateOK struct {
	Message *string `json:"message,omitempty"`
}

type PullImagesOK struct {
	Message *string `json:"message,omitempty"`
}

type InfoOK struct {
	Architecture *string `json:"architecture,omitempty"`
}

type GetWebAppGridOK struct {
	Data    *[]WebAppGridItem `json:"data,omitempty"`
	Message *string           `json:"message,omitempty"`
}

// --- Params types ---

type ApplyComposeAppSettingsParams struct {
	CheckPortConflict *bool `json:"checkPortConflict,omitempty"`
	DryRun            *bool `json:"dryRun,omitempty"`
}

type InstallComposeAppParams struct {
	CheckPortConflict *bool `json:"checkPortConflict,omitempty"`
	DryRun            *bool `json:"dryRun,omitempty"`
}

type UninstallComposeAppParams struct {
	DeleteConfigFolder *bool `json:"deleteConfigFolder,omitempty"`
}

type UpdateComposeAppParams struct {
	Force *bool `json:"force,omitempty"`
}

type ComposeAppLogsParams struct {
	Lines *int `json:"lines,omitempty"`
}

type RegisterAppStoreParams struct {
	Url *string `json:"url,omitempty"`
}

type RegisterAppStoreSyncParams struct {
	Url *string `json:"url,omitempty"`
}

type ComposeAppStoreInfoListParams struct {
	AuthorType *StoreAppAuthorType `json:"authorType,omitempty"`
	Category   *string             `json:"category,omitempty"`
	Recommend  *bool               `json:"recommend,omitempty"`
}

type RecreateContainerByIDParams struct {
	Force *bool `json:"force,omitempty"`
	Pull  *bool `json:"pull,omitempty"`
}

type PullImagesParams struct {
	ContainerIds *string `json:"containerIds,omitempty"`
}

type ConvertParams struct {
	Type *AppType `json:"type,omitempty"`
}

// --- ServerInterface ---

type ServerInterface interface {
	// compose app endpoints
	MyComposeAppList(ctx echo.Context) error
	MyComposeApp(ctx echo.Context, id ComposeAppID) error
	ApplyComposeAppSettings(ctx echo.Context, id ComposeAppID, params ApplyComposeAppSettingsParams) error
	InstallComposeApp(ctx echo.Context, params InstallComposeAppParams) error
	UninstallComposeApp(ctx echo.Context, id ComposeAppID, params UninstallComposeAppParams) error
	UpdateComposeApp(ctx echo.Context, id ComposeAppID, params UpdateComposeAppParams) error
	SetComposeAppStatus(ctx echo.Context, id ComposeAppID) error
	ComposeAppLogs(ctx echo.Context, id ComposeAppID, params ComposeAppLogsParams) error
	ComposeAppContainers(ctx echo.Context, id ComposeAppID) error
	CheckComposeAppHealthByID(ctx echo.Context, id ComposeAppID) error
	// appstore endpoints
	AppStoreList(ctx echo.Context) error
	RegisterAppStore(ctx echo.Context, params RegisterAppStoreParams) error
	RegisterAppStoreSync(ctx echo.Context, params RegisterAppStoreSyncParams) error
	UnregisterAppStore(ctx echo.Context, id AppStoreID) error
	ComposeAppStoreInfoList(ctx echo.Context, params ComposeAppStoreInfoListParams) error
	ComposeAppStoreInfo(ctx echo.Context, id StoreAppIDString) error
	ComposeAppMainStableTag(ctx echo.Context, id StoreAppIDString) error
	ComposeAppServiceStableTag(ctx echo.Context, id StoreAppIDString, serviceName string) error
	ComposeApp(ctx echo.Context, id StoreAppIDString) error
	CategoryList(ctx echo.Context) error
	UpgradableAppList(ctx echo.Context) error
	// global settings
	GetGlobalSettings(ctx echo.Context) error
	GetGlobalSetting(ctx echo.Context, key GlobalSettingKey) error
	UpdateGlobalSetting(ctx echo.Context, key GlobalSettingKey) error
	DeleteGlobalSetting(ctx echo.Context, key GlobalSettingKey) error
	// docker/container
	CheckContainerHealthByID(ctx echo.Context, id ContainerID) error
	RecreateContainerByID(ctx echo.Context, id ContainerID, params RecreateContainerByIDParams) error
	// image
	PullImages(ctx echo.Context, params PullImagesParams) error
	// info
	Info(ctx echo.Context) error
	// internal web
	GetAppGrid(ctx echo.Context) error
	// convert
	Convert(ctx echo.Context, params ConvertParams) error
}

// GetSwagger returns a minimal OpenAPI spec used only for server URL / route prefix.
func GetSwagger() (*openapi3.T, error) {
	return &openapi3.T{
		Servers: openapi3.Servers{
			{URL: "/v2/app_management"},
		},
	}, nil
}

// RegisterHandlersWithBaseURL wires ServerInterface methods to Echo routes.
func RegisterHandlersWithBaseURL(e *echo.Echo, si ServerInterface, baseURL string) {
	e.GET(baseURL+"/compose-apps", si.MyComposeAppList)
	e.GET(baseURL+"/compose-apps/:id", func(c echo.Context) error {
		return si.MyComposeApp(c, c.Param("id"))
	})
	e.PUT(baseURL+"/compose-apps/:id/settings", func(c echo.Context) error {
		return si.ApplyComposeAppSettings(c, c.Param("id"), ApplyComposeAppSettingsParams{})
	})
	e.POST(baseURL+"/compose-apps", func(c echo.Context) error {
		params := InstallComposeAppParams{}
		if v := c.QueryParam("check_port_conflict"); v != "" {
			if b, err := strconv.ParseBool(v); err == nil {
				params.CheckPortConflict = &b
			}
		}
		if v := c.QueryParam("dry_run"); v != "" {
			if b, err := strconv.ParseBool(v); err == nil {
				params.DryRun = &b
			}
		}
		return si.InstallComposeApp(c, params)
	})
	e.DELETE(baseURL+"/compose-apps/:id", func(c echo.Context) error {
		return si.UninstallComposeApp(c, c.Param("id"), UninstallComposeAppParams{})
	})
	e.PUT(baseURL+"/compose-apps/:id", func(c echo.Context) error {
		return si.UpdateComposeApp(c, c.Param("id"), UpdateComposeAppParams{})
	})
	e.PUT(baseURL+"/compose-apps/:id/status", func(c echo.Context) error {
		return si.SetComposeAppStatus(c, c.Param("id"))
	})
	e.GET(baseURL+"/compose-apps/:id/logs", func(c echo.Context) error {
		return si.ComposeAppLogs(c, c.Param("id"), ComposeAppLogsParams{})
	})
	e.GET(baseURL+"/compose-apps/:id/containers", func(c echo.Context) error {
		return si.ComposeAppContainers(c, c.Param("id"))
	})
	e.GET(baseURL+"/compose-apps/:id/health", func(c echo.Context) error {
		return si.CheckComposeAppHealthByID(c, c.Param("id"))
	})
	e.GET(baseURL+"/appstore/list", si.AppStoreList)
	e.POST(baseURL+"/appstore", func(c echo.Context) error {
		return si.RegisterAppStore(c, RegisterAppStoreParams{})
	})
	e.POST(baseURL+"/appstore/sync", func(c echo.Context) error {
		return si.RegisterAppStoreSync(c, RegisterAppStoreSyncParams{})
	})
	e.DELETE(baseURL+"/appstore/:id", func(c echo.Context) error {
		return si.UnregisterAppStore(c, 0)
	})
	e.GET(baseURL+"/appstore/apps", func(c echo.Context) error {
		return si.ComposeAppStoreInfoList(c, ComposeAppStoreInfoListParams{})
	})
	e.GET(baseURL+"/appstore/apps/:id", func(c echo.Context) error {
		return si.ComposeAppStoreInfo(c, c.Param("id"))
	})
	e.GET(baseURL+"/appstore/apps/:id/tag", func(c echo.Context) error {
		return si.ComposeAppMainStableTag(c, c.Param("id"))
	})
	e.GET(baseURL+"/appstore/apps/:id/services/:serviceName/tag", func(c echo.Context) error {
		return si.ComposeAppServiceStableTag(c, c.Param("id"), c.Param("serviceName"))
	})
	e.GET(baseURL+"/appstore/apps/:id/compose", func(c echo.Context) error {
		return si.ComposeApp(c, c.Param("id"))
	})
	e.GET(baseURL+"/appstore/categories", si.CategoryList)
	e.GET(baseURL+"/appstore/upgradable", si.UpgradableAppList)
	e.GET(baseURL+"/global/settings", si.GetGlobalSettings)
	e.GET(baseURL+"/global/settings/:key", func(c echo.Context) error {
		return si.GetGlobalSetting(c, c.Param("key"))
	})
	e.PUT(baseURL+"/global/settings/:key", func(c echo.Context) error {
		return si.UpdateGlobalSetting(c, c.Param("key"))
	})
	e.DELETE(baseURL+"/global/settings/:key", func(c echo.Context) error {
		return si.DeleteGlobalSetting(c, c.Param("key"))
	})
	e.GET(baseURL+"/containers/:id/health", func(c echo.Context) error {
		return si.CheckContainerHealthByID(c, c.Param("id"))
	})
	e.PUT(baseURL+"/containers/:id/recreate", func(c echo.Context) error {
		return si.RecreateContainerByID(c, c.Param("id"), RecreateContainerByIDParams{})
	})
	e.POST(baseURL+"/images/pull", func(c echo.Context) error {
		return si.PullImages(c, PullImagesParams{})
	})
	e.GET(baseURL+"/info", si.Info)
	e.GET(baseURL+"/web/appgrid", si.GetAppGrid)
}
