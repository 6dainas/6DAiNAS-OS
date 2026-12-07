package v1

import (
	"net/http"
	"sync"

	"github.com/IceWhaleTech/CasaOS/securitytelemetry"
	"github.com/labstack/echo/v4"
)

var (
	securityTelemetryMu sync.RWMutex
	securityTelemetry   *securitytelemetry.Service
)

func SetSecurityTelemetry(service *securitytelemetry.Service) {
	securityTelemetryMu.Lock()
	securityTelemetry = service
	securityTelemetryMu.Unlock()
}

func GetSecurityAttackMap(ctx echo.Context) error {
	securityTelemetryMu.RLock()
	service := securityTelemetry
	securityTelemetryMu.RUnlock()
	if service == nil {
		return ctx.JSON(http.StatusServiceUnavailable, map[string]any{
			"error": map[string]string{"code": "telemetry_unavailable", "message": "Security telemetry is unavailable."},
		})
	}
	return service.AttackMapHandler(ctx)
}
