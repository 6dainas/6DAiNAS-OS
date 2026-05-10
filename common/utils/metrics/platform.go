// Package metrics — PlatformMetrics: named runtime counters for 6DAiNAS-OS (Sprint.32)
//
// Provides a singleton of pre-named Prometheus counters and gauges for the
// key runtime dimensions that must be monitored across all services:
//
//   - WebSocket: connections, disconnections, reconnects, upgrade failures
//   - SQLite: busy errors, write queue depth, checkpoint events
//   - Service restarts: per-service restart counter
//   - Dead-letter queue: events moved to DLQ
//   - Replay: events replayed on reconnect
//   - Auth: refresh requests, refresh failures
//
// Usage:
//
//	metrics.Platform.WSConnections.Inc()
//	metrics.Platform.SQLiteBusy.Inc()
//	metrics.Platform.ServiceRestart("message-bus")
package metrics

import (
	"strings"
	"sync"
)

// platformMetrics holds all named runtime counters and gauges.
type platformMetrics struct {
	// ── WebSocket ────────────────────────────────────────────────────────────
	WSConnectionsTotal    *Counter // total WebSocket connections accepted
	WSDisconnectionsTotal *Counter // total WebSocket disconnections (clean + unclean)
	WSReconnectsTotal     *Counter // total client reconnect attempts (after backoff)
	WSUpgradeFailures     *Counter // HTTP→WebSocket upgrade failures
	WSActiveSubscribers   *Gauge   // current live subscriber count

	// ── SQLite ───────────────────────────────────────────────────────────────
	SQLiteBusyTotal       *Counter // SQLITE_BUSY / busy_timeout hit count
	SQLiteWriteQueueDepth *Gauge   // current write queue pending tasks
	SQLiteCheckpoints     *Counter // WAL checkpoints triggered
	SQLiteIntegrityErrors *Counter // PRAGMA integrity_check failures

	// ── Dead-letter queue ────────────────────────────────────────────────────
	DLQEventsTotal   *Counter // events moved to DLQ (exceeded max retries)
	DLQCurrentDepth  *Gauge   // current DLQ entry count

	// ── Replay ───────────────────────────────────────────────────────────────
	ReplayEventsTotal *Counter // events replayed on subscriber reconnect
	ReplayGapsTotal   *Counter // sequence gaps detected during replay

	// ── Auth ─────────────────────────────────────────────────────────────────
	AuthRefreshTotal   *Counter // token refresh attempts
	AuthRefreshFailed  *Counter // token refresh failures (→ forced logout)
	AuthSessionExpired *Counter // sessions expired (stale cookie / reinstall)

	// ── Service restarts (per-service counters created on demand) ────────────
	restartMu sync.Mutex
	restarts  map[string]*Counter
}

// Platform is the package-level singleton for all platform metrics.
// Each service that imports this package shares the same counters and they
// all appear together at the /metrics endpoint (via metrics.Default).
var Platform = newPlatformMetrics()

func newPlatformMetrics() *platformMetrics {
	p := &platformMetrics{
		restarts: make(map[string]*Counter),
	}

	// WebSocket
	p.WSConnectionsTotal    = Default.Counter("dainas_ws_connections_total",    "Total WebSocket connections accepted")
	p.WSDisconnectionsTotal = Default.Counter("dainas_ws_disconnections_total",  "Total WebSocket disconnections")
	p.WSReconnectsTotal     = Default.Counter("dainas_ws_reconnects_total",      "Total WebSocket reconnect attempts after backoff")
	p.WSUpgradeFailures     = Default.Counter("dainas_ws_upgrade_failures_total","HTTP→WebSocket upgrade failures")
	p.WSActiveSubscribers   = Default.Gauge(  "dainas_ws_active_subscribers",    "Current live WebSocket subscriber count")

	// SQLite
	p.SQLiteBusyTotal       = Default.Counter("dainas_sqlite_busy_total",        "SQLITE_BUSY / busy_timeout hit count")
	p.SQLiteWriteQueueDepth = Default.Gauge(  "dainas_sqlite_write_queue_depth", "SQLite write-queue pending task depth")
	p.SQLiteCheckpoints     = Default.Counter("dainas_sqlite_checkpoints_total", "WAL checkpoint events triggered")
	p.SQLiteIntegrityErrors = Default.Counter("dainas_sqlite_integrity_errors_total","integrity_check failures")

	// Dead-letter queue
	p.DLQEventsTotal  = Default.Counter("dainas_dlq_events_total", "Events moved to dead-letter queue (max retries exceeded)")
	p.DLQCurrentDepth = Default.Gauge(  "dainas_dlq_current_depth","Current dead-letter queue entry count")

	// Replay
	p.ReplayEventsTotal = Default.Counter("dainas_replay_events_total","Events replayed on subscriber reconnect")
	p.ReplayGapsTotal   = Default.Counter("dainas_replay_gaps_total",  "Sequence gaps detected during event replay")

	// Auth
	p.AuthRefreshTotal   = Default.Counter("dainas_auth_refresh_total",   "Token refresh attempts")
	p.AuthRefreshFailed  = Default.Counter("dainas_auth_refresh_failed_total","Token refresh failures")
	p.AuthSessionExpired = Default.Counter("dainas_auth_session_expired_total","Sessions expired (stale cookie or reinstall)")

	return p
}

// ServiceRestart returns the per-service restart counter, creating it on first
// use. Call this instead of keeping a local counter so all restarts appear in
// the /metrics output with a consistent naming scheme.
//
//	metrics.Platform.ServiceRestart("message-bus").Inc()
//
// NOTE: The Counter() API does not support labels; per-service counters are
// implemented as distinct metric names using the service name as a suffix.
// This matches Prometheus exposition format (no label embedding in metric names).
func (p *platformMetrics) ServiceRestart(serviceName string) *Counter {
	p.restartMu.Lock()
	defer p.restartMu.Unlock()

	if c, ok := p.restarts[serviceName]; ok {
		return c
	}
	// Use a distinct metric name per service. The name must match the Prometheus
	// naming regex [a-zA-Z_:][a-zA-Z0-9_:]* — replace hyphens with underscores.
	safeName := strings.ReplaceAll(serviceName, "-", "_")
	c := Default.Counter(
		"dainas_service_restarts_total_"+safeName,
		"Total systemctl restarts triggered for "+serviceName,
	)
	p.restarts[serviceName] = c
	return c
}
