package route

import (
	"github.com/iampmpksamy/6dainas-os/services/message-bus/codegen"
	"github.com/iampmpksamy/6dainas-os/services/message-bus/service"
	jsoniter "github.com/json-iterator/go"
)

type APIRoute struct {
	services *service.Services
}

var json = jsoniter.ConfigCompatibleWithStandardLibrary

func NewAPIRoute(services *service.Services) codegen.ServerInterface {
	return &APIRoute{
		services: services,
	}
}
