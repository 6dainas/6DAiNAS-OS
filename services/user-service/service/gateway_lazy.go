package service

import (
	"github.com/IceWhaleTech/CasaOS-Common/external"
	"github.com/IceWhaleTech/CasaOS-Common/model"
)

// lazyGateway implements external.ManagementService by looking the gateway
// up on every call. external.NewManagementService, called once at startup,
// waited only 10 seconds for the gateway (the service then panicked) and
// kept the first address even after the gateway restarted on a new port
// (#34). Route registration itself runs in main through
// platform.KeepRegistered.
type lazyGateway struct {
	runtimePath string
}

func (g lazyGateway) CreateRoute(route *model.Route) error {
	m, err := external.NewManagementService(g.runtimePath)
	if err != nil {
		return err
	}
	return m.CreateRoute(route)
}

func (g lazyGateway) ChangePort(request *model.ChangePortRequest) error {
	m, err := external.NewManagementService(g.runtimePath)
	if err != nil {
		return err
	}
	return m.ChangePort(request)
}

func (g lazyGateway) GetPort() (error, string) {
	m, err := external.NewManagementService(g.runtimePath)
	if err != nil {
		return err, ""
	}
	return m.GetPort()
}
