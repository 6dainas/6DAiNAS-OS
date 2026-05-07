// Package rclone — RcloneHealth: version-aware self-healing RC daemon monitor (v2.4.2)
//
// Probes the rclone RC API on 127.0.0.1:5572 every 15s.
//
// Version-aware probe chain:
//   - POST /core/version — available in ALL rclone RC builds (preferred)
//   - POST /rc/noop      — available in some rclone builds (fallback)
//
// Failure semantics:
//   - Connection error (ECONNREFUSED / timeout) → daemon is DOWN → accumulate strike
//   - Any HTTP response (200, 404, 405, …)      → daemon is UP   → clear strikes
//
// This distinction is critical: rclone v1.60.x-DEV returns 404 for /rc/noop but the
// daemon IS running. Treating 404 as a failure causes an infinite restart storm.
//
// After 3 consecutive connection failures the circuit opens and systemctl restart is
// triggered with exponential back-off (5s → 10s → 20s … ≤ 5m).
//
// Usage:
//
//	h := rclone.NewRcloneHealth()
//	go h.Start(ctx)              // run in background, cancelled by ctx
//	status := h.State().String() // "healthy" | "degraded" | "unhealthy"
package rclone

import (
	"context"
	"fmt"
	"net/http"
	"os/exec"
	"sync"
	"sync/atomic"
	"time"

	"github.com/iampmpksamy/6dainas-os/common/utils/logger"
	"go.uber.org/zap"
)

const (
	rcloneRCBase      = "http://127.0.0.1:5572"
	probeInterval     = 15 * time.Second
	probeTimeout      = 3 * time.Second
	strikeThreshold   = 3
	backoffBase       = 5 * time.Second
	backoffMax        = 5 * time.Minute
	rcloneServiceName = "6dainas-rclone"
)

// rcProbeEndpoints are tried in order on each probe cycle.
// Any HTTP response (even non-200) means the daemon is alive.
// Only a connection-level error counts as a probe failure.
var rcProbeEndpoints = []string{
	"/core/version", // available in all rclone RC builds
	"/rc/noop",      // available in select rclone builds
}

// HealthState represents the observed state of the rclone daemon.
type HealthState int32

const (
	StateHealthy   HealthState = 0
	StateDegraded  HealthState = 1
	StateUnhealthy HealthState = 2
)

func (s HealthState) String() string {
	switch s {
	case StateHealthy:
		return "healthy"
	case StateDegraded:
		return "degraded"
	default:
		return "unhealthy"
	}
}

// GlobalHealth is the singleton readable by observability handlers.
// It is safe to read State() from multiple goroutines without calling Start().
var GlobalHealth = &RcloneHealth{}

// RcloneHealth probes and self-heals the rclone RC daemon.
type RcloneHealth struct {
	state    atomic.Int32 // HealthState
	strikes  atomic.Int32
	restarts atomic.Int64

	client           *http.Client
	mu               sync.Mutex
	detectedEndpoint string // cached after first successful HTTP connection
}

// NewRcloneHealth creates a configured health monitor and registers it as GlobalHealth.
func NewRcloneHealth() *RcloneHealth {
	h := &RcloneHealth{
		client: &http.Client{Timeout: probeTimeout},
	}
	GlobalHealth = h
	return h
}

// State returns the current observed health state (safe for concurrent reads).
func (h *RcloneHealth) State() HealthState {
	return HealthState(h.state.Load())
}

// Restarts returns the cumulative number of restart attempts.
func (h *RcloneHealth) Restarts() int64 { return h.restarts.Load() }

// Start runs the probe loop until ctx is cancelled. Call as a goroutine.
func (h *RcloneHealth) Start(ctx context.Context) {
	logger.Info("rclone health monitor started", zap.String("addr", rcloneRCBase))
	backoff := backoffBase

	ticker := time.NewTicker(probeInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			logger.Info("rclone health monitor stopped")
			return
		case <-ticker.C:
			if h.probe() {
				h.onSuccess()
				backoff = backoffBase
			} else {
				h.onFailure(ctx, &backoff)
			}
		}
	}
}

// probe returns true if the rclone RC daemon is reachable at all.
//
// It tries each endpoint in rcProbeEndpoints and returns true on the first HTTP
// response — regardless of status code. A connection error (refused/timeout) on
// ALL endpoints returns false (daemon is down).
//
// The last working endpoint is cached so subsequent probes skip the discovery loop.
func (h *RcloneHealth) probe() bool {
	h.mu.Lock()
	cached := h.detectedEndpoint
	h.mu.Unlock()

	// Fast path: use the previously detected endpoint.
	if cached != "" {
		if h.tryEndpoint(cached) {
			return true
		}
		// Cached endpoint failed — invalidate and fall through to full scan.
		h.mu.Lock()
		h.detectedEndpoint = ""
		h.mu.Unlock()
		logger.Warn("rclone RC cached endpoint no longer reachable — re-probing",
			zap.String("endpoint", cached))
	}

	// Discovery: walk all known endpoints.
	for _, ep := range rcProbeEndpoints {
		if h.tryEndpoint(ep) {
			h.mu.Lock()
			h.detectedEndpoint = ep
			h.mu.Unlock()
			logger.Info("rclone RC endpoint detected", zap.String("endpoint", ep))
			return true
		}
	}
	return false
}

// tryEndpoint sends a POST to rcloneRCBase+endpoint.
// Returns true if ANY HTTP response is received (daemon alive).
// Returns false only on network/connection error (daemon down).
func (h *RcloneHealth) tryEndpoint(endpoint string) bool {
	req, err := http.NewRequest(http.MethodPost, rcloneRCBase+endpoint, nil)
	if err != nil {
		return false
	}
	resp, err := h.client.Do(req)
	if err != nil {
		return false // connection refused or timeout — daemon not running
	}
	resp.Body.Close()
	return true // any HTTP response (200, 404, 405, …) — daemon is alive
}

func (h *RcloneHealth) onSuccess() {
	strikes := h.strikes.Swap(0)
	if strikes > 0 {
		logger.Info("rclone RC recovered", zap.Int32("previous_strikes", strikes))
	}
	h.state.Store(int32(StateHealthy))
}

func (h *RcloneHealth) onFailure(ctx context.Context, backoff *time.Duration) {
	strikes := h.strikes.Add(1)
	logger.Warn("rclone RC probe failed (connection-level)",
		zap.Int32("strikes", strikes),
		zap.Int32("threshold", strikeThreshold),
	)

	if strikes < strikeThreshold {
		h.state.Store(int32(StateDegraded))
		return
	}

	// Circuit open: all probe endpoints are connection-failing.
	h.state.Store(int32(StateUnhealthy))
	h.strikes.Store(0) // reset so next probe cycle starts fresh

	restartCount := h.restarts.Add(1)
	logger.Error("rclone RC daemon unreachable — triggering systemctl restart",
		zap.Int64("restart_count", restartCount),
		zap.Duration("backoff", *backoff),
	)

	go h.restartWithBackoff(ctx, *backoff)

	// Exponential back-off for next failure cycle (capped at backoffMax).
	*backoff = minDuration(*backoff*2, backoffMax)
}

func (h *RcloneHealth) restartWithBackoff(ctx context.Context, delay time.Duration) {
	select {
	case <-ctx.Done():
		return
	case <-time.After(delay):
	}

	cmd := exec.CommandContext(ctx, "systemctl", "restart", rcloneServiceName)
	out, err := cmd.CombinedOutput()
	if err != nil {
		logger.Error("rclone restart failed",
			zap.Error(err),
			zap.String("output", string(out)),
		)
	} else {
		logger.Info("rclone restart triggered", zap.String("output", fmt.Sprintf("%s", out)))
	}
}

func minDuration(a, b time.Duration) time.Duration {
	if a < b {
		return a
	}
	return b
}
