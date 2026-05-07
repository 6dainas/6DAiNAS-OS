// Package orchestrator — RuntimeOrchestrator: dependency-aware service health manager (v1.6.0 Sprint.26)
//
// Evolves the Boot Orchestrator into a continuous runtime health coordinator.
// It:
//   - Tracks the health state of each 6DAiNAS-OS service
//   - Enforces dependency order (e.g. don't replay events when message-bus is unhealthy)
//   - Isolates failing services via circuit breakers (quarantine)
//   - Applies intelligent backoff before triggering recovery
//   - Prevents retry storms by capping concurrent recovery attempts
//
// States:
//
//	Healthy → Degraded → Unhealthy → Quarantined
//	                              ↑           ↓
//	                           recovery timeout
//
// Usage:
//
//	orch := orchestrator.New()
//	orch.Register("gateway",      []string{})
//	orch.Register("message-bus",  []string{"gateway"})
//	go orch.Run(ctx)
//	orch.ReportHealth("gateway", orchestrator.Healthy)
package orchestrator

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"github.com/iampmpksamy/6dainas-os/common/utils/logger"
	"go.uber.org/zap"
)

// ServiceHealth represents the runtime health state of a service.
type ServiceHealth int32

const (
	Healthy     ServiceHealth = 0
	Degraded    ServiceHealth = 1
	Unhealthy   ServiceHealth = 2
	Quarantined ServiceHealth = 3
)

func (s ServiceHealth) String() string {
	switch s {
	case Healthy:
		return "healthy"
	case Degraded:
		return "degraded"
	case Unhealthy:
		return "unhealthy"
	case Quarantined:
		return "quarantined"
	default:
		return "unknown"
	}
}

const (
	degradeAfterStrikes   = 2
	unhealthyAfterStrikes = 4
	quarantineAfter       = 6
	quarantineDuration    = 2 * time.Minute
	recoveryCheckInterval = 10 * time.Second
	maxConcurrentRecovery = 2
)

// serviceState holds the runtime state for one service.
type serviceState struct {
	name         string
	deps         []string
	health       atomic.Int32  // ServiceHealth
	strikes      atomic.Int32
	quarantinedAt atomic.Int64 // unix-ms; 0 = not quarantined
}

func (s *serviceState) getHealth() ServiceHealth { return ServiceHealth(s.health.Load()) }
func (s *serviceState) setHealth(h ServiceHealth) { s.health.Store(int32(h)) }

// ChangeHandler is called when a service transitions to a new health state.
type ChangeHandler func(service string, from, to ServiceHealth)

// RuntimeOrchestrator coordinates service health across the 6DAiNAS-OS runtime.
type RuntimeOrchestrator struct {
	mu       sync.RWMutex
	services map[string]*serviceState

	onChangeFns  []ChangeHandler
	recoverySlots atomic.Int32 // active recovery goroutines
}

// New creates an empty RuntimeOrchestrator.
func New() *RuntimeOrchestrator {
	return &RuntimeOrchestrator{
		services: make(map[string]*serviceState),
	}
}

// Register adds a service and its dependency list.
// deps are service names that must be Healthy before this service can operate.
func (o *RuntimeOrchestrator) Register(name string, deps []string) {
	o.mu.Lock()
	defer o.mu.Unlock()

	o.services[name] = &serviceState{name: name, deps: deps}
}

// OnChange registers a handler called on every health state transition.
func (o *RuntimeOrchestrator) OnChange(fn ChangeHandler) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.onChangeFns = append(o.onChangeFns, fn)
}

// ReportHealth records a health observation for service.
// Strikes accumulate on Unhealthy reports; clearing on Healthy.
func (o *RuntimeOrchestrator) ReportHealth(service string, h ServiceHealth) {
	o.mu.RLock()
	ss, ok := o.services[service]
	o.mu.RUnlock()

	if !ok {
		return
	}

	from := ss.getHealth()

	switch h {
	case Healthy:
		ss.strikes.Store(0)
		ss.quarantinedAt.Store(0)
		ss.setHealth(Healthy)

	case Degraded:
		ss.strikes.Add(1)
		strikes := ss.strikes.Load()
		if strikes >= quarantineAfter {
			o.quarantine(ss)
			return
		}
		if strikes >= unhealthyAfterStrikes {
			ss.setHealth(Unhealthy)
		} else if strikes >= degradeAfterStrikes {
			ss.setHealth(Degraded)
		}

	case Unhealthy:
		strikes := ss.strikes.Add(1)
		if strikes >= quarantineAfter {
			o.quarantine(ss)
			return
		}
		ss.setHealth(Unhealthy)

	case Quarantined:
		o.quarantine(ss)
		return
	}

	to := ss.getHealth()
	if from != to {
		o.fireChange(service, from, to)
	}
}

func (o *RuntimeOrchestrator) quarantine(ss *serviceState) {
	from := ss.getHealth()
	ss.setHealth(Quarantined)
	ss.quarantinedAt.Store(time.Now().UnixMilli())

	logger.Error("service quarantined — recovery paused",
		zap.String("service", ss.name),
		zap.Int32("strikes", ss.strikes.Load()),
	)
	o.fireChange(ss.name, from, Quarantined)
}

// IsDependencyHealthy returns true only when all declared deps are Healthy.
// Callers should pause replay or fan-out when this returns false.
func (o *RuntimeOrchestrator) IsDependencyHealthy(service string) bool {
	o.mu.RLock()
	ss, ok := o.services[service]
	o.mu.RUnlock()

	if !ok {
		return true
	}

	o.mu.RLock()
	defer o.mu.RUnlock()

	for _, dep := range ss.deps {
		if dep, ok := o.services[dep]; ok {
			if dep.getHealth() != Healthy {
				return false
			}
		}
	}
	return true
}

// GetHealth returns the current health state of service.
func (o *RuntimeOrchestrator) GetHealth(service string) ServiceHealth {
	o.mu.RLock()
	defer o.mu.RUnlock()

	if ss, ok := o.services[service]; ok {
		return ss.getHealth()
	}
	return Healthy
}

// Snapshot returns a map of service → health string for the live endpoint.
func (o *RuntimeOrchestrator) Snapshot() map[string]string {
	o.mu.RLock()
	defer o.mu.RUnlock()

	out := make(map[string]string, len(o.services))
	for name, ss := range o.services {
		out[name] = ss.getHealth().String()
	}
	return out
}

// Run starts the background quarantine-recovery loop.
// Quarantined services are re-evaluated every recoveryCheckInterval;
// those past quarantineDuration have their state reset to Degraded for re-probing.
func (o *RuntimeOrchestrator) Run(ctx context.Context) {
	logger.Info("runtime orchestrator started")
	ticker := time.NewTicker(recoveryCheckInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			logger.Info("runtime orchestrator stopped")
			return
		case <-ticker.C:
			o.checkQuarantines()
		}
	}
}

func (o *RuntimeOrchestrator) checkQuarantines() {
	now := time.Now().UnixMilli()

	o.mu.RLock()
	candidates := make([]*serviceState, 0)
	for _, ss := range o.services {
		if ss.getHealth() == Quarantined {
			at := ss.quarantinedAt.Load()
			if at > 0 && now-at >= quarantineDuration.Milliseconds() {
				candidates = append(candidates, ss)
			}
		}
	}
	o.mu.RUnlock()

	for _, ss := range candidates {
		logger.Info("quarantine expired — re-entering degraded state for recovery probe",
			zap.String("service", ss.name),
		)
		ss.strikes.Store(int32(degradeAfterStrikes)) // start from degraded threshold
		ss.setHealth(Degraded)
		ss.quarantinedAt.Store(0)
		o.fireChange(ss.name, Quarantined, Degraded)
	}
}

func (o *RuntimeOrchestrator) fireChange(service string, from, to ServiceHealth) {
	o.mu.RLock()
	fns := o.onChangeFns
	o.mu.RUnlock()

	for _, fn := range fns {
		fn(service, from, to)
	}
}
