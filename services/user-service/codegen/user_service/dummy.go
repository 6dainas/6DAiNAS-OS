package user_service

import (
	"github.com/getkin/kin-openapi/openapi3"
	"github.com/labstack/echo/v4"
)

// EventUuid is the type used as the UUID path parameter for event routes.
type EventUuid string

func (e EventUuid) String() string { return string(e) }

// GetEventsParams holds optional query parameters for the GetEvents endpoint.
type GetEventsParams struct{}

// Serial is an alias for string used as the serial path parameter.
type Serial = string

// ServerInterface must be implemented by the v2 route handler.
type ServerInterface interface {
	DeleteEvent(ctx echo.Context, params EventUuid) error
	GetEvents(ctx echo.Context, params GetEventsParams) error
	DeleteEventBySerial(ctx echo.Context, serial Serial) error
}

// GetSwagger returns a minimal OpenAPI spec used for request validation.
func GetSwagger() (*openapi3.T, error) {
	return &openapi3.T{
		Servers: openapi3.Servers{
			{URL: "/v2/user"},
		},
	}, nil
}

// RegisterHandlersWithBaseURL wires the ServerInterface methods to Echo routes.
func RegisterHandlersWithBaseURL(e *echo.Echo, si ServerInterface, baseURL string) {
	e.DELETE(baseURL+"/events/:uuid", func(c echo.Context) error {
		return si.DeleteEvent(c, EventUuid(c.Param("uuid")))
	})
	e.GET(baseURL+"/events", func(c echo.Context) error {
		return si.GetEvents(c, GetEventsParams{})
	})
	e.DELETE(baseURL+"/events/serial/:serial", func(c echo.Context) error {
		return si.DeleteEventBySerial(c, c.Param("serial"))
	})
}
