// Package runtimekernel — Runtime Kernel: lifecycle authority engine (v2.0.0 Sprint.27)
//
// The Runtime Kernel is the central authority for 6DAiNAS-OS runtime lifecycle.
// It manages service boot order, degraded-mode orchestration, failure isolation,
// and deterministic shutdown — replacing ad-hoc health polling scattered across services.
//
// Architecture:
//
//	[Services]
//	     ↓ Register / ReportHealth
//	[RuntimeKernel]
//	     ↓ owns
//	[DependencyGraph + Scheduler + Reconciler]
//	     ↓ drives
//	[StateAuthority + Lifecycle Policies]
//
// Usage:
//
//	k := runtimekernel.New()
//	k.RegisterService("gateway",     []string{})
//	k.RegisterService("message-bus", []string{"gateway"})
//	go k.Run(ctx)
package runtimekernel

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/iampmpksamy/6dainas-os/common/utils/logger"
	"go.uber.org/zap"
)

// ServiceState represents the kernel's view of a service's lifecycle.
type ServiceState int32

const (
	StateBooting    ServiceState = 0
	StateReady      ServiceState = 1
	StateDegraded   ServiceState = 2
	StateUnhealthy  ServiceState = 3
	StateQuarantined ServiceState = 4
	StateShutdown   ServiceState = 5
)

func (s ServiceState) String() string {
	return [...]string{"booting", "ready", "degraded", "unhealthy", "quarantined", "shutdown"}[s]
}

// LifecycleEvent is emitted on every state transition.
type LifecycleEvent struct {
	Service   string
	From, To  ServiceState
	Timestamp int64
}

// LifecycleHandler is called on each transition.
type LifecycleHandler func(LifecycleEvent)

// IsolationDomain groups services into failure blast-radius zones.
// A fault in one domain does not quarantine services in other domains.
type IsolationDomain string

const (
	DomainCore    IsolationDomain = "core"    // gateway, message-bus, user-service
	DomainStorage IsolationDomain = "storage" // local-storage, rclone, mergerfs
	DomainApp     IsolationDomain = "app"     // app-management, job-engine
	DomainAI      IsolationDomain = "ai"      // ai-runtime
)

// serviceNode holds kernel state for a single service.
type serviceNode struct {
	name   string
	deps   []string
	domain IsolationDomain

	state      atomic.Int32
	strikes    atomic.Int32
	bootedAt   atomic.Int64 // unix-ms
	failedAt   atomic.Int64 // unix-ms; 0 = not failed
}

func (n *serviceNode) getState() ServiceState  { return ServiceState(n.state.Load()) }
func (n *serviceNode) setState(s ServiceState) { n.state.Store(int32(s)) }

// RuntimeKernel is the central lifecycle authority.
// It is safe for concurrent use.
type RuntimeKernel struct {
	mu       sync.RWMutex
	services map[string]*serviceNode

	handlers []LifecycleHandler

	// Kernel-level health metrics
	bootCompleteAt atomic.Int64 // unix-ms when all core services are ready
	generation     atomic.Uint64

	reconcileTick  time.Duration
	quarantineTime time.Duration
}

// KernelConfig tunes kernel behaviour.
type KernelConfig struct {
	ReconcileInterval time.Duration // default 10s
	QuarantineDuration time.Duration // default 2m
	StrikesForDegraded int32         // default 2
	StrikesForUnhealthy int32        // default 4
	StrikesForQuarantine int32       // default 6
}

var defaultConfig = KernelConfig{
	ReconcileInterval:    10 * time.Second,
	QuarantineDuration:   2 * time.Minute,
	StrikesForDegraded:   2,
	StrikesForUnhealthy:  4,
	StrikesForQuarantine: 6,
}

// New creates a RuntimeKernel with default configuration.
func New() *RuntimeKernel {
	return NewWithConfig(defaultConfig)
}

// NewWithConfig creates a RuntimeKernel with custom configuration.
func NewWithConfig(cfg KernelConfig) *RuntimeKernel {
	return &RuntimeKernel{
		services:       make(map[string]*serviceNode),
		reconcileTick:  cfg.ReconcileInterval,
		quarantineTime: cfg.QuarantineDuration,
	}
}

// RegisterService adds a service to the kernel's dependency graph.
// deps are service names that must be StateReady before this service boots.
// domain controls failure blast-radius isolation.
func (k *RuntimeKernel) RegisterService(name string, deps []string, domain IsolationDomain) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.services[name] = &serviceNode{name: name, deps: deps, domain: domain}
	logger.Info("kernel: service registered", zap.String("service", name), zap.Strings("deps", deps), zap.String("domain", string(domain)))
}

// OnLifecycle registers a handler for lifecycle events (called on every state transition).
func (k *RuntimeKernel) OnLifecycle(fn LifecycleHandler) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.handlers = append(k.handlers, fn)
}

// ReportHealth is the primary inbound signal from service health probes.
// healthy=true clears strikes; healthy=false accumulates strikes and may trigger state transitions.
func (k *RuntimeKernel) ReportHealth(service string, healthy bool) {
	k.mu.RLock()
	node, ok := k.services[service]
	k.mu.RUnlock()
	if !ok {
		return
	}

	from := node.getState()

	if healthy {
		node.strikes.Store(0)
		node.failedAt.Store(0)
		if from != StateReady && from != StateBooting && from != StateShutdown {
			node.setState(StateReady)
			k.generation.Add(1)
			k.fireLifecycle(LifecycleEvent{Service: service, From: from, To: StateReady, Timestamp: time.Now().UnixMilli()})
			logger.Info("kernel: service recovered", zap.String("service", service), zap.String("from", from.String()))
		}
		return
	}

	strikes := node.strikes.Add(1)
	node.failedAt.Store(time.Now().UnixMilli())

	var next ServiceState
	switch {
	case strikes >= 6:
		next = StateQuarantined
	case strikes >= 4:
		next = StateUnhealthy
	case strikes >= 2:
		next = StateDegraded
	default:
		return // first strike: no state change yet
	}

	if from == next {
		return
	}

	node.setState(next)
	k.generation.Add(1)
	k.fireLifecycle(LifecycleEvent{Service: service, From: from, To: next, Timestamp: time.Now().UnixMilli()})
	logger.Warn("kernel: service state changed",
		zap.String("service", service),
		zap.String("from", from.String()),
		zap.String("to", next.String()),
		zap.Int32("strikes", strikes),
	)
}

// MarkReady signals that a service has completed boot and is ready.
func (k *RuntimeKernel) MarkReady(service string) {
	k.mu.RLock()
	node, ok := k.services[service]
	k.mu.RUnlock()
	if !ok {
		return
	}

	from := node.getState()
	node.setState(StateReady)
	node.strikes.Store(0)
	node.bootedAt.Store(time.Now().UnixMilli())
	k.generation.Add(1)

	k.fireLifecycle(LifecycleEvent{Service: service, From: from, To: StateReady, Timestamp: time.Now().UnixMilli()})
	logger.Info("kernel: service marked ready", zap.String("service", service))

	// Check if all core services are now ready.
	k.checkBootComplete()
}

// MarkShutdown signals clean service shutdown.
func (k *RuntimeKernel) MarkShutdown(service string) {
	k.mu.RLock()
	node, ok := k.services[service]
	k.mu.RUnlock()
	if !ok {
		return
	}

	from := node.getState()
	node.setState(StateShutdown)
	k.generation.Add(1)
	k.fireLifecycle(LifecycleEvent{Service: service, From: from, To: StateShutdown, Timestamp: time.Now().UnixMilli()})
}

// IsDependencyReady returns true when all declared deps for service are StateReady.
// Callers should pause operations (replay, fan-out) when this returns false.
func (k *RuntimeKernel) IsDependencyReady(service string) bool {
	k.mu.RLock()
	defer k.mu.RUnlock()

	node, ok := k.services[service]
	if !ok {
		return true
	}
	for _, dep := range node.deps {
		if d, ok := k.services[dep]; ok {
			if d.getState() != StateReady {
				return false
			}
		}
	}
	return true
}

// GetState returns the current lifecycle state of service.
func (k *RuntimeKernel) GetState(service string) ServiceState {
	k.mu.RLock()
	defer k.mu.RUnlock()
	if node, ok := k.services[service]; ok {
		return node.getState()
	}
	return StateBooting
}

// Snapshot returns a state map for all services (for observability endpoints).
func (k *RuntimeKernel) Snapshot() map[string]string {
	k.mu.RLock()
	defer k.mu.RUnlock()
	out := make(map[string]string, len(k.services))
	for name, node := range k.services {
		out[name] = node.getState().String()
	}
	return out
}

// Generation returns the monotonic state generation counter.
// Changes indicate a topology transition occurred.
func (k *RuntimeKernel) Generation() uint64 { return k.generation.Load() }

// BootCompletedAt returns the unix-ms when all core services became ready (0 if not yet).
func (k *RuntimeKernel) BootCompletedAt() int64 { return k.bootCompleteAt.Load() }

// StartupOrder returns services in dependency-topological order.
// Services with no deps appear first; dependants appear after their deps.
func (k *RuntimeKernel) StartupOrder() ([]string, error) {
	k.mu.RLock()
	defer k.mu.RUnlock()
	return topoSort(k.services)
}

// Run starts the kernel reconciliation loop. Blocks until ctx is cancelled.
func (k *RuntimeKernel) Run(ctx context.Context) {
	logger.Info("runtime kernel started", zap.Duration("reconcile_interval", k.reconcileTick))
	ticker := time.NewTicker(k.reconcileTick)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			logger.Info("runtime kernel stopped")
			return
		case <-ticker.C:
			k.reconcile()
		}
	}
}

func (k *RuntimeKernel) reconcile() {
	now := time.Now().UnixMilli()
	k.mu.RLock()
	defer k.mu.RUnlock()

	for _, node := range k.services {
		if node.getState() != StateQuarantined {
			continue
		}
		failedAt := node.failedAt.Load()
		if failedAt > 0 && now-failedAt >= k.quarantineTime.Milliseconds() {
			from := node.getState()
			node.setState(StateDegraded)
			node.strikes.Store(2) // start from degraded threshold
			node.failedAt.Store(0)
			k.generation.Add(1)
			k.fireLifecycle(LifecycleEvent{Service: node.name, From: from, To: StateDegraded, Timestamp: now})
			logger.Info("kernel: quarantine expired — degraded for re-probe", zap.String("service", node.name))
		}
	}
}

func (k *RuntimeKernel) checkBootComplete() {
	if k.bootCompleteAt.Load() > 0 {
		return // already complete
	}
	for _, node := range k.services {
		if node.domain == DomainCore && node.getState() != StateReady {
			return
		}
	}
	k.bootCompleteAt.Store(time.Now().UnixMilli())
	logger.Info("kernel: all core services ready — boot complete",
		zap.Int64("boot_completed_at_ms", k.bootCompleteAt.Load()),
	)
}

func (k *RuntimeKernel) fireLifecycle(ev LifecycleEvent) {
	for _, fn := range k.handlers {
		fn(ev)
	}
}

// topoSort returns services in dependency-resolved startup order.
func topoSort(services map[string]*serviceNode) ([]string, error) {
	visited := make(map[string]bool)
	inStack := make(map[string]bool)
	var order []string

	var visit func(name string) error
	visit = func(name string) error {
		if inStack[name] {
			return fmt.Errorf("cycle detected involving service %q", name)
		}
		if visited[name] {
			return nil
		}
		inStack[name] = true
		node := services[name]
		if node != nil {
			for _, dep := range node.deps {
				if err := visit(dep); err != nil {
					return err
				}
			}
		}
		inStack[name] = false
		visited[name] = true
		order = append(order, name)
		return nil
	}

	for name := range services {
		if err := visit(name); err != nil {
			return nil, err
		}
	}
	return order, nil
}
