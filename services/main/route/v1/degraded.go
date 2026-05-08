// Package v1 — GET /v1/system/runtime/degraded: triage view of unhealthy services (Sprint.32)
//
// Returns only the services currently in a degraded or failed state, with
// actionable triage context. Frontend uses this to drive the RuntimeStatus
// degraded-mode banner — it polls every 30s and shows a warning when the
// list is non-empty.
//
// Response shape (HTTP 200 when all healthy, 206 when any degraded):
//
//	{
//	  "degraded_count": 2,
//	  "services": [
//	    {
//	      "name":          "rclone",
//	      "active_state":  "failed",
//	      "restart_count": 7,
//	      "critical":      false,
//	      "triage":        "cloud storage unavailable — mounts disabled"
//	    },
//	    ...
//	  ],
//	  "overall_health": "degraded",
//	  "sampled_at_ms":  1746637200000
//	}
package v1

import (
	"net/http"
	"strings"
	"time"

	"github.com/iampmpksamy/6dainas-os/services/main/pkg/utils/common_err"
	"github.com/iampmpksamy/6dainas-os/services/main/pkg/utils/httper"
	"github.com/labstack/echo/v4"
)

// degradedDescriptor adds human-readable triage hints to known services.
var degradedDescriptor = map[string]string{
	"rclone":         "cloud storage unavailable — mounts and cloud-sync disabled",
	"message-bus":    "event bus down — real-time updates paused; UI may show stale data",
	"gateway":        "API router failed — all API calls will fail (critical)",
	"user-service":   "auth service degraded — login/logout may fail",
	"local-storage":  "local storage service degraded — disk operations may fail",
	"app-management": "app store degraded — app install/update unavailable",
	"job-engine":     "background jobs paused — long-running tasks queued",
	"main":           "main service degraded — dashboard API may be unstable",
}

// DegradedServiceEntry describes one unhealthy service.
type DegradedServiceEntry struct {
	Name         string `json:"name"`
	ActiveState  string `json:"active_state"`
	RestartCount int    `json:"restart_count"`
	Critical     bool   `json:"critical"`
	Triage       string `json:"triage"`
}

// DegradedResponse is the body for GET /v1/system/runtime/degraded.
type DegradedResponse struct {
	DegradedCount int                    `json:"degraded_count"`
	Services      []DegradedServiceEntry `json:"services"`
	OverallHealth string                 `json:"overall_health"` // "healthy" | "degraded" | "critical"
	SampledAtMs   int64                  `json:"sampled_at_ms"`
}

// GetDegradedServices returns only the services that are degraded or failed.
// GET /v1/system/runtime/degraded  (no auth required — ops dashboards & UI banner)
func GetDegradedServices(c echo.Context) error {
	var degraded []DegradedServiceEntry
	hasCritical := false

	// Check managed services via systemd.
	for _, svc := range managedServices {
		restarts, activeState := querySystemd(svc.systemdUnit)
		// "unknown" = systemd can't find the unit (not installed / dev env).
		// Skip rather than surface as degraded — missing unit ≠ running failure.
		if activeState == "unknown" {
			continue
		}
		isAlive := activeState == "active" || activeState == "activating"
		isDegraded := !isAlive || activeState == "failed" || restarts > 5

		if !isDegraded {
			continue
		}

		name := strings.TrimSuffix(svc.systemdUnit, ".service")
		name = strings.TrimPrefix(name, "6dainas-")

		triage := degradedDescriptor[name]
		if triage == "" {
			triage = "service in state: " + activeState
		}

		entry := DegradedServiceEntry{
			Name:         name,
			ActiveState:  activeState,
			RestartCount: restarts,
			Critical:     svc.critical,
			Triage:       triage,
		}
		degraded = append(degraded, entry)
		if svc.critical {
			hasCritical = true
		}
	}

	// Check rclone (optional, non-systemd tracking).
	if !httper.IsRcloneAvailable() {
		degraded = append(degraded, DegradedServiceEntry{
			Name:        "rclone",
			ActiveState: "unreachable",
			Critical:    false,
			Triage:      degradedDescriptor["rclone"],
		})
	}

	overall := "healthy"
	switch {
	case hasCritical:
		overall = "critical"
	case len(degraded) > 0:
		overall = "degraded"
	}

	resp := DegradedResponse{
		DegradedCount: len(degraded),
		Services:      degraded,
		OverallHealth: overall,
		SampledAtMs:   time.Now().UnixMilli(),
	}
	if resp.Services == nil {
		resp.Services = []DegradedServiceEntry{} // never return null array
	}

	httpStatus := http.StatusOK
	if overall != "healthy" {
		httpStatus = http.StatusPartialContent
	}

	return c.JSON(httpStatus, map[string]interface{}{
		"success": common_err.SUCCESS,
		"message": overall,
		"data":    resp,
	})
}
