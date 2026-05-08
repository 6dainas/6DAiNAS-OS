package v1

import (
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/iampmpksamy/6dainas-os/services/main/pkg/config"
	"github.com/iampmpksamy/6dainas-os/services/main/pkg/utils/common_err"
	"github.com/iampmpksamy/6dainas-os/services/main/pkg/utils/httper"
	"github.com/labstack/echo/v4"
)

var runtimeStart = time.Now()

// serviceDescriptor describes one 6DAiNAS-OS service.
type serviceDescriptor struct {
	systemdUnit string // e.g. "6dainas-gateway.service"
	urlFile     string // basename in RuntimePath, e.g. "gateway"
	critical    bool   // true = total outage if down
}

var managedServices = []serviceDescriptor{
	{systemdUnit: "6dainas-gateway.service", urlFile: "gateway", critical: true},
	{systemdUnit: "6dainas-message-bus.service", urlFile: "message-bus", critical: false},
	{systemdUnit: "6dainas-user-service.service", urlFile: "user-service", critical: false},
	{systemdUnit: "6dainas-main.service", urlFile: "", critical: false}, // self
	{systemdUnit: "6dainas-local-storage.service", urlFile: "local-storage", critical: false},
	{systemdUnit: "6dainas-app-management.service", urlFile: "app-management", critical: false},
	// job-engine: not yet deployed — add back once systemd unit is installed and handlers are wired
}

// ServiceRuntimeStatus holds per-service runtime state.
type ServiceRuntimeStatus struct {
	Alive        bool   `json:"alive"`
	RestartCount int    `json:"restart_count"`
	ActiveState  string `json:"active_state"`  // active | inactive | failed | activating
	Degraded     bool   `json:"degraded"`
	Critical     bool   `json:"critical"`
}

// RuntimeStatusResponse is the full response body for GET /v1/system/runtime.
type RuntimeStatusResponse struct {
	Services        map[string]*ServiceRuntimeStatus `json:"services"`
	OverallHealth   string                           `json:"overall_health"` // healthy | degraded | critical
	DegradedList    []string                         `json:"degraded_services"`
	UptimeSeconds   int64                            `json:"uptime_seconds"`
	SchemaVersions  map[string]int                   `json:"schema_versions,omitempty"`
}

// GetRuntimeStatus returns a per-service health + restart map.
// GET /v1/system/runtime  (no auth required — used by ops dashboards)
func GetRuntimeStatus(ctx echo.Context) error {
	runtimePath := config.CommonInfo.RuntimePath
	httpClient := &http.Client{Timeout: 2 * time.Second}

	result := &RuntimeStatusResponse{
		Services:      make(map[string]*ServiceRuntimeStatus, len(managedServices)),
		UptimeSeconds: int64(time.Since(runtimeStart).Seconds()),
	}

	for _, svc := range managedServices {
		name := strings.TrimSuffix(svc.systemdUnit, ".service")
		name = strings.TrimPrefix(name, "6dainas-")

		status := &ServiceRuntimeStatus{
			Critical:    svc.critical,
			ActiveState: "unknown",
		}

		// 1. systemd restart count + active state
		restarts, activeState := querySystemd(svc.systemdUnit)
		status.RestartCount = restarts
		status.ActiveState = activeState

		// 2. Liveness check via HTTP ping
		if svc.urlFile == "" {
			// self — if this handler runs, we're alive
			status.Alive = true
		} else {
			status.Alive = httpPing(httpClient, runtimePath, svc.urlFile)
		}

		// 3. Determine degraded — "unknown" means systemd can't find the unit
		//    (not installed / dev env); treat as not-monitored, never degraded.
		if activeState == "unknown" {
			status.Degraded = false
		} else {
			status.Degraded = !status.Alive || activeState == "failed" || restarts > 5
		}

		result.Services[name] = status
	}

	// Also check rclone and docker as non-service resources
	result.Services["rclone"] = &ServiceRuntimeStatus{
		Alive:       httper.IsRcloneAvailable(),
		ActiveState: func() string { if httper.IsRcloneAvailable() { return "active" }; return "inactive" }(),
		Degraded:    !httper.IsRcloneAvailable(),
	}

	// Overall health classification
	var degradedNames []string
	hasCritical := false
	for name, svc := range result.Services {
		if svc.Degraded {
			degradedNames = append(degradedNames, name)
			if svc.Critical {
				hasCritical = true
			}
		}
	}
	result.DegradedList = degradedNames

	switch {
	case hasCritical:
		result.OverallHealth = "critical"
	case len(degradedNames) > 0:
		result.OverallHealth = "degraded"
	default:
		result.OverallHealth = "healthy"
	}

	httpStatus := http.StatusOK
	if result.OverallHealth != "healthy" {
		httpStatus = http.StatusPartialContent
	}

	return ctx.JSON(httpStatus, map[string]interface{}{
		"success": common_err.SUCCESS,
		"message": result.OverallHealth,
		"data":    result,
	})
}

// GetNodeIdentity returns this node's stable identity.
// GET /v1/system/node
func GetNodeIdentity(ctx echo.Context) error {
	nodeID := getOrCreateNodeID()
	hostname, _ := os.Hostname()

	return ctx.JSON(http.StatusOK, map[string]interface{}{
		"success": common_err.SUCCESS,
		"message": "ok",
		"data": map[string]interface{}{
			"node_id":      nodeID,
			"hostname":     hostname,
			"version":      "1.2.0",
			"uptime_s":     int64(time.Since(runtimeStart).Seconds()),
		},
	})
}

// ─── helpers ─────────────────────────────────────────────────────────────────

// querySystemd returns (NRestarts, ActiveState) for a systemd unit.
// Returns (0, "unknown") if systemd is unavailable (e.g. dev environment).
func querySystemd(unit string) (int, string) {
	out, err := exec.Command(
		"systemctl", "show", unit,
		"--property=NRestarts,ActiveState",
		"--no-pager",
	).Output()
	if err != nil {
		return 0, "unknown"
	}

	restarts := 0
	activeState := "unknown"
	for _, line := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(line, "NRestarts=") {
			if n, err := strconv.Atoi(strings.TrimPrefix(line, "NRestarts=")); err == nil {
				restarts = n
			}
		}
		if strings.HasPrefix(line, "ActiveState=") {
			activeState = strings.TrimPrefix(line, "ActiveState=")
		}
	}
	return restarts, activeState
}

// httpPing probes a service's /ping endpoint via its URL file.
func httpPing(client *http.Client, runtimePath, urlFile string) bool {
	addrFile := fmt.Sprintf("%s/%s.url", runtimePath, urlFile)
	content, err := os.ReadFile(addrFile)
	if err != nil || len(strings.TrimSpace(string(content))) == 0 {
		return false
	}
	addr := strings.TrimSpace(string(content))
	resp, err := client.Get(addr + "/ping")
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode < 500
}

// getOrCreateNodeID returns a stable node UUID from /etc/6dainas/node.id,
// creating it on first call.
func getOrCreateNodeID() string {
	const nodeIDFile = "/etc/6dainas/node.id"
	if b, err := os.ReadFile(nodeIDFile); err == nil && len(b) > 0 {
		return strings.TrimSpace(string(b))
	}
	// Generate a stable ID from hostname + machine-id
	machineID, _ := os.ReadFile("/etc/machine-id")
	hostname, _ := os.Hostname()
	raw := strings.TrimSpace(string(machineID)) + hostname
	h := fmt.Sprintf("%x", raw)
	if len(h) >= 32 {
		nodeID := fmt.Sprintf("%s-%s-%s-%s-%s",
			h[0:8], h[8:12], h[12:16], h[16:20], h[20:32])
		_ = os.WriteFile(nodeIDFile, []byte(nodeID+"\n"), 0o644)
		return nodeID
	}
	return "node-unknown"
}
