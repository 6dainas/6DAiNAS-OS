// Package rclone — RcloneHealth: self-healing rclone RC daemon (v1.6.0 Sprint.26)
//
// Polls the rclone RC API on 127.0.0.1:5572 every 15 s.
// On probe failure, a circuit breaker counts strikes.
// At 3 consecutive failures the circuit opens and systemctl restart is triggered.
// After a successful restart, the circuit resets (half-open → closed).
//
// Usage:
//
//	h := rclone.NewRcloneHealth()
//	go h.Start(ctx)
//	// Check health state in /v1/system/runtime/live:
//	status := rclone.GlobalHealth.State()
package rclone

import (
	"context"
	"fmt"
	"net/http"
	"os/exec"
	"sync/atomic"
	"time"

	"github.com/iampmpksamy/6dainas-os/common/utils/logger"
	"go.uber.org/zap"
)

const (
	rcloneRC          = "http://127.0.0.1:5572/rc/noop"
	probeInterval     = 15 * time.Second
	probeTimeout      = 3 * time.Second
	strikeThreshold   = 3
	backoffBase       = 5 * time.Second
	backoffMax        = 5 * time.Minute
	rcloneServiceName = "6dainas-rclone"
)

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
var GlobalHealth = &RcloneHealth{}

// RcloneHealth probes and self-heals the rclone RC daemon.
type RcloneHealth struct {
	state    atomic.Int32 // HealthState
	strikes  atomic.Int32
	restarts atomic.Int64

	client *http.Client
}

// NewRcloneHealth creates a configured health monitor.
func NewRcloneHealth() *RcloneHealth {
	h := &RcloneHealth{
		client: &http.Client{Timeout: probeTimeout},
	}
	GlobalHealth = h
	return h
}

// State returns the current observed health state.
func (h *RcloneHealth) State() HealthState {
	return HealthState(h.state.Load())
}

// Restarts returns the cumulative number of restart attempts.
func (h *RcloneHealth) Restarts() int64 { return h.restarts.Load() }

// Start runs the probe loop until ctx is cancelled.
func (h *RcloneHealth) Start(ctx context.Context) {
	logger.Info("rclone health monitor started")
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
				backoff = backoffBase // reset on recovery
			} else {
				h.onFailure(ctx, &backoff)
			}
		}
	}
}

func (h *RcloneHealth) probe() bool {
	req, err := http.NewRequest(http.MethodPost, rcloneRC, nil)
	if err != nil {
		return false
	}
	resp, err := h.client.Do(req)
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == http.StatusOK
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
	logger.Warn("rclone RC probe failed", zap.Int32("strikes", strikes))

	if strikes < strikeThreshold {
		h.state.Store(int32(StateDegraded))
		return
	}

	// Circuit open: attempt restart.
	h.state.Store(int32(StateUnhealthy))
	h.strikes.Store(0) // reset so next probe cycle starts fresh

	restartCount := h.restarts.Add(1)
	logger.Error("rclone RC unhealthy — triggering restart",
		zap.Int64("restart_count", restartCount),
		zap.Duration("backoff", *backoff),
	)

	go h.restartWithBackoff(ctx, *backoff)

	// Increase backoff for next failure cycle (exponential, capped).
	*backoff = min(*backoff*2, backoffMax)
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

func min(a, b time.Duration) time.Duration {
	if a < b {
		return a
	}
	return b
}
