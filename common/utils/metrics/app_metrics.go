// Domain-specific metrics for app-management and gateway services.
//
// All metric names use the dainas_* prefix to avoid collisions with
// node_exporter / cAdvisor / runtime metrics. Helper functions are package-
// level singletons so the same metric is referenced from any subsystem.

package metrics

import (
	"sync"
	"time"
)

// ── App management metrics ──────────────────────────────────────────────────

var (
	appOnce         sync.Once
	appInstall      *CounterVec
	appPullDur      *HistogramVec
	registryOps     *CounterVec
	registryOpsDur  *HistogramVec
	stuckInstalls   *GaugeVec
	appstoreApps    *GaugeVec
	registryApps    *GaugeVec
)

// initAppMetrics is invoked the first time any app-metric helper is called.
func initAppMetrics() {
	appInstall = Default.NewCounterVec("dainas_app_install_total",
		"Total app install attempts by status",
		[]string{"status"}) // status = started|success|failure|cancelled

	appPullDur = Default.NewHistogramVec("dainas_app_pull_duration_seconds",
		"Container image pull duration in seconds",
		[]string{"image"}, []float64{1, 5, 10, 30, 60, 120, 300, 600, 1200, 1800})

	registryOps = Default.NewCounterVec("dainas_registry_ops_total",
		"Runtime registry operations by op and status",
		[]string{"op", "status"})

	registryOpsDur = Default.NewHistogramVec("dainas_registry_ops_duration_seconds",
		"Runtime registry op latency in seconds",
		[]string{"op"}, []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5})

	stuckInstalls = Default.NewGaugeVec("dainas_app_stuck_installs",
		"Apps stuck in installing state past deadline",
		[]string{}) // single dimension

	appstoreApps = Default.NewGaugeVec("dainas_appstore_apps_total",
		"Total apps available in the catalog",
		[]string{}) // single dimension

	registryApps = Default.NewGaugeVec("dainas_registry_apps_total",
		"Total apps in the runtime registry",
		[]string{})
}

// AppInstall increments the install counter for the given status.
// status should be one of: "started", "success", "failure", "cancelled".
func AppInstall(status string) {
	appOnce.Do(initAppMetrics)
	appInstall.WithLabelValues(status).Inc()
}

// AppPullDuration observes the duration of an image pull.
func AppPullDuration(image string, d time.Duration) {
	appOnce.Do(initAppMetrics)
	appPullDur.WithLabelValues(image).Observe(d.Seconds())
}

// RegistryOp records a registry operation. status = "ok" | "error".
func RegistryOp(op, status string, d time.Duration) {
	appOnce.Do(initAppMetrics)
	registryOps.WithLabelValues(op, status).Inc()
	registryOpsDur.WithLabelValues(op).Observe(d.Seconds())
}

// SetStuckInstalls updates the stuck-install gauge.
func SetStuckInstalls(n float64) {
	appOnce.Do(initAppMetrics)
	stuckInstalls.WithLabelValues().Set(n)
}

// SetAppstoreApps updates the appstore catalog size gauge.
func SetAppstoreApps(n float64) {
	appOnce.Do(initAppMetrics)
	appstoreApps.WithLabelValues().Set(n)
}

// SetRegistryApps updates the runtime-registry size gauge.
func SetRegistryApps(n float64) {
	appOnce.Do(initAppMetrics)
	registryApps.WithLabelValues().Set(n)
}

// ── Gateway metrics ─────────────────────────────────────────────────────────

var (
	gatewayOnce      sync.Once
	gatewayRequests  *CounterVec
	gatewayWS        *GaugeVec
	gatewayUpstream  *HistogramVec
)

func initGatewayMetrics() {
	gatewayRequests = Default.NewCounterVec("dainas_gateway_requests_total",
		"Gateway requests by route, method and status",
		[]string{"route", "method", "status"})

	gatewayWS = Default.NewGaugeVec("dainas_gateway_ws_connections",
		"Active WebSocket connections through the gateway",
		[]string{})

	gatewayUpstream = Default.NewHistogramVec("dainas_gateway_upstream_latency_seconds",
		"Gateway upstream proxy latency by service",
		[]string{"service"}, nil)
}

// GatewayRequest increments the gateway request counter.
func GatewayRequest(route, method, status string) {
	gatewayOnce.Do(initGatewayMetrics)
	gatewayRequests.WithLabelValues(route, method, status).Inc()
}

// GatewayWSInc increments the websocket gauge.
func GatewayWSInc() {
	gatewayOnce.Do(initGatewayMetrics)
	gatewayWS.WithLabelValues().Inc()
}

// GatewayWSDec decrements the websocket gauge.
func GatewayWSDec() {
	gatewayOnce.Do(initGatewayMetrics)
	gatewayWS.WithLabelValues().Dec()
}

// GatewayUpstreamLatency observes upstream proxy latency.
func GatewayUpstreamLatency(service string, d time.Duration) {
	gatewayOnce.Do(initGatewayMetrics)
	gatewayUpstream.WithLabelValues(service).Observe(d.Seconds())
}
