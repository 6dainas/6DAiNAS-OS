package service

import (
	"github.com/IceWhaleTech/CasaOS-Common/utils/port"
	"github.com/IceWhaleTech/CasaOS-Common/utils/systemctl"
)

type HealthService interface {
	Services() (map[bool]*[]string, error)
	Ports() ([]int, []int, error)
}

// CoreServiceUnits are the six daemons every 6DAiNAS-OS install runs. They
// are listed by name rather than matched by a pattern: "6dainas*" would also
// match one-shot setup units (6dainas-local-storage-first) and optional ones
// (6dainas-ollama), which are not running by design and would show up as
// failures.
var CoreServiceUnits = []string{
	"6dainas.service",
	"6dainas-gateway.service",
	"6dainas-message-bus.service",
	"6dainas-user-service.service",
	"6dainas-local-storage.service",
	"6dainas-app-management.service",
}

// isServiceRunning asks systemd over D-Bus; tests replace it.
var isServiceRunning = systemctl.IsServiceRunning

type service struct{}

// Services reports each core unit as running (true) or not running (false).
// A unit systemd cannot answer for (missing, D-Bus error) counts as not
// running, so a broken service is never hidden.
func (s *service) Services() (map[bool]*[]string, error) {
	running := []string{}
	notRunning := []string{}

	for _, name := range CoreServiceUnits {
		if ok, err := isServiceRunning(name); err == nil && ok {
			running = append(running, name)
		} else {
			notRunning = append(notRunning, name)
		}
	}

	return map[bool]*[]string{
		true:  &running,
		false: &notRunning,
	}, nil
}

func (s *service) Ports() ([]int, []int, error) {
	return port.ListPortsInUse()
}

func NewHealthService() HealthService {
	return &service{}
}
