package codegen

import (
	"github.com/getkin/kin-openapi/openapi3"
	"github.com/labstack/echo/v4"
)

// --- Response types ---

type ResponseInternalServerError struct {
	Message *string `json:"message,omitempty"`
}

type BaseResponse struct {
	Message *string `json:"message,omitempty"`
}

// --- Health types ---

type HealthServices struct {
	Running    *[]string `json:"running,omitempty"`
	NotRunning *[]string `json:"not_running,omitempty"`
}

type GetHealthServicesOK struct {
	Data *HealthServices `json:"data,omitempty"`
}

type HealthPorts struct {
	TCP *[]int `json:"tcp,omitempty"`
	UDP *[]int `json:"udp,omitempty"`
}

type GetHealthPortsOK struct {
	Data *HealthPorts `json:"data,omitempty"`
}

// --- ZeroTier types ---

type GetZTInfoOK struct {
	Id     *string `json:"id,omitempty"`
	Name   *string `json:"name,omitempty"`
	Status *string `json:"status,omitempty"`
}

// --- File upload types ---

type CheckUploadChunkParams struct{}

// --- ServerInterface ---

// ServerInterface must be implemented by the v2 route handler (CasaOS struct).
type ServerInterface interface {
	GetFileTest(ctx echo.Context) error
	CheckUploadChunk(ctx echo.Context, params CheckUploadChunkParams) error
	PostUploadFile(ctx echo.Context) error
	GetHealthServices(ctx echo.Context) error
	GetHealthPorts(ctx echo.Context) error
	GetHealthlogs(ctx echo.Context) error
	SetZerotierNetworkStatus(ctx echo.Context, networkId string) error
	GetZerotierInfo(ctx echo.Context) error
}

// GetSwagger returns a minimal OpenAPI spec for request validation.
func GetSwagger() (*openapi3.T, error) {
	return &openapi3.T{
		Servers: openapi3.Servers{
			{URL: "/v2/6dainas"},
		},
	}, nil
}

// RegisterHandlersWithBaseURL wires ServerInterface methods to Echo routes.
func RegisterHandlersWithBaseURL(e *echo.Echo, si ServerInterface, baseURL string) {
	e.GET(baseURL+"/file/test", si.GetFileTest)
	e.GET(baseURL+"/file/upload", func(c echo.Context) error {
		return si.CheckUploadChunk(c, CheckUploadChunkParams{})
	})
	e.POST(baseURL+"/file/upload", si.PostUploadFile)
	e.GET(baseURL+"/health/services", si.GetHealthServices)
	e.GET(baseURL+"/health/ports", si.GetHealthPorts)
	e.GET(baseURL+"/health/logs", si.GetHealthlogs)
	e.PUT(baseURL+"/zerotier/network/:networkId", func(c echo.Context) error {
		return si.SetZerotierNetworkStatus(c, c.Param("networkId"))
	})
	e.GET(baseURL+"/zerotier", si.GetZerotierInfo)
}
