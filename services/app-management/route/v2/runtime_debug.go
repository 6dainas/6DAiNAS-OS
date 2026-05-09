package v2

import (
	"context"
	"net/http"
	"time"

	"github.com/iampmpksamy/6dainas-os/services/app-management/service"
	"github.com/labstack/echo/v4"
)

// RuntimeDebugResponse is the payload returned by GET /runtime/debug.
type RuntimeDebugResponse struct {
	Timestamp   time.Time                         `json:"timestamp"`
	Registry    *service.RuntimeRegistryFile      `json:"registry"`
	LiveApps    []string                          `json:"live_apps"`    // app IDs visible to ComposeService.List()
	Orphans     []string                          `json:"orphans"`      // in registry but not in live list
	Missing     []string                          `json:"missing"`      // in live list but not in registry
}

// RuntimeDebugHandler handles GET /v2/app_management/runtime/debug.
// Returns the on-disk runtime registry alongside the live compose app list so
// operators can quickly diagnose divergence between what is installed and what
// Docker reports.
//
// Accessible from localhost without JWT (the JWT middleware skips 127.0.0.1).
func RuntimeDebugHandler(c echo.Context) error {
	ctx, cancel := context.WithTimeout(c.Request().Context(), 10*time.Second)
	defer cancel()

	reg, err := service.LoadRuntimeRegistry()
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
	}

	liveApps, err := service.MyService.Compose().List(ctx)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
	}

	liveIDs := make(map[string]struct{}, len(liveApps))
	for id := range liveApps {
		liveIDs[id] = struct{}{}
	}

	registryIDs := make(map[string]struct{}, len(reg.Apps))
	for id := range reg.Apps {
		registryIDs[id] = struct{}{}
	}

	var orphans, missing []string
	for id := range reg.Apps {
		if _, ok := liveIDs[id]; !ok {
			orphans = append(orphans, id)
		}
	}
	for id := range liveIDs {
		if _, ok := registryIDs[id]; !ok {
			missing = append(missing, id)
		}
	}

	liveList := make([]string, 0, len(liveIDs))
	for id := range liveIDs {
		liveList = append(liveList, id)
	}

	return c.JSON(http.StatusOK, RuntimeDebugResponse{
		Timestamp: time.Now().UTC(),
		Registry:  reg,
		LiveApps:  liveList,
		Orphans:   orphans,
		Missing:   missing,
	})
}
