// Package bootorchestrator provides deterministic startup coordination for
// 6DAiNAS-OS services.  It encodes the full dependency graph, probes each
// service for readiness (HTTP ping via its .url file), enforces ordered boot
// with exponential back-off, and writes /run/6dainas/runtime_boot_state.json
// so external tooling (ops scripts, release-gate.sh, deep-health endpoint)
// can observe boot progress without parsing service logs.
//
// Dependency order (strict):
//
//	gateway → message-bus → local-storage → user-service → app-management → main → job-engine
package bootorchestrator

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

// ServiceState is the per-service boot status.
type ServiceState string

const (
	StateUnknown  ServiceState = "unknown"
	StatePending  ServiceState = "pending"
	StateProbing  ServiceState = "probing"
	StateReady    ServiceState = "ready"
	StateDegraded ServiceState = "degraded"  // optional service failed
	StateFailed   ServiceState = "failed"    // critical service failed
	StateSkipped  ServiceState = "skipped"   // url file absent — dev mode
)

// ServiceDescriptor declares one service's role in the boot graph.
type ServiceDescriptor struct {
	Name        string   // logical name, e.g. "gateway"
	URLFile     string   // basename of the .url file in RuntimePath, e.g. "gateway"
	DependsOn   []string // names of services that must be ready first
	Critical    bool     // critical = boot halts if this service cannot become ready
	MaxWait     time.Duration
	PingPath    string // HTTP sub-path to probe, default "/ping"
}

// ServiceStatus is the observable runtime state for one service.
type ServiceStatus struct {
	State      ServiceState `json:"state"`
	ReadyAt    *time.Time   `json:"ready_at,omitempty"`
	LastError  string       `json:"last_error,omitempty"`
	Retries    int          `json:"retries"`
}

// BootState is the full boot snapshot written to runtime_boot_state.json.
type BootState struct {
	StartedAt     time.Time                 `json:"started_at"`
	CompletedAt   *time.Time                `json:"completed_at,omitempty"`
	OverallHealth string                    `json:"overall_health"` // booting | healthy | degraded | failed
	Services      map[string]*ServiceStatus `json:"services"`
	mu            sync.Mutex
}

// DefaultGraph returns the canonical 6DAiNAS-OS service dependency graph.
func DefaultGraph() []*ServiceDescriptor {
	return []*ServiceDescriptor{
		{
			Name:      "gateway",
			URLFile:   "gateway",
			DependsOn: nil,
			Critical:  true,
			MaxWait:   30 * time.Second,
			PingPath:  "/ping",
		},
		{
			Name:      "message-bus",
			URLFile:   "message-bus",
			DependsOn: []string{"gateway"},
			Critical:  false,
			MaxWait:   20 * time.Second,
			PingPath:  "/ping",
		},
		{
			Name:      "local-storage",
			URLFile:   "local-storage",
			DependsOn: []string{"gateway", "message-bus"},
			Critical:  false,
			MaxWait:   20 * time.Second,
			PingPath:  "/ping",
		},
		{
			Name:      "user-service",
			URLFile:   "user-service",
			DependsOn: []string{"gateway"},
			Critical:  false,
			MaxWait:   20 * time.Second,
			PingPath:  "/ping",
		},
		{
			Name:      "app-management",
			URLFile:   "app-management",
			DependsOn: []string{"gateway", "message-bus"},
			Critical:  false,
			MaxWait:   20 * time.Second,
			PingPath:  "/ping",
		},
		{
			Name:      "main",
			URLFile:   "",   // self — always considered ready if this code runs
			DependsOn: []string{"gateway", "user-service"},
			Critical:  true,
			MaxWait:   0,
			PingPath:  "/ping",
		},
		{
			Name:      "job-engine",
			URLFile:   "job-engine",
			DependsOn: []string{"gateway", "main"},
			Critical:  false,
			MaxWait:   20 * time.Second,
			PingPath:  "/ping",
		},
	}
}

// Orchestrator coordinates the boot sequence.
type Orchestrator struct {
	runtimePath string
	stateFile   string
	graph       []*ServiceDescriptor
	state       *BootState
	httpClient  *http.Client
}

// New creates an Orchestrator with the canonical dependency graph.
// runtimePath is the directory containing *.url files (e.g. /run/6dainas).
func New(runtimePath string) *Orchestrator {
	return &Orchestrator{
		runtimePath: runtimePath,
		stateFile:   runtimePath + "/runtime_boot_state.json",
		graph:       DefaultGraph(),
		state: &BootState{
			StartedAt: time.Now(),
			Services:  make(map[string]*ServiceStatus),
		},
		httpClient: &http.Client{Timeout: 2 * time.Second},
	}
}

// WaitForDependencies blocks until all services in the dependency graph that
// have a non-empty URLFile are reachable (or their MaxWait is exceeded).
// Services with an empty URLFile (i.e. "main" — self) are marked ready
// immediately.  The caller receives a nil error only when all critical
// dependencies are satisfied.
func (o *Orchestrator) WaitForDependencies(ctx context.Context) error {
	o.logf("boot orchestrator: starting dependency resolution")
	o.persist()

	// Build a ready-set so we can detect dependency satisfaction.
	ready := make(map[string]bool)

	for _, svc := range o.graph {
		o.setState(svc.Name, StateUnknown, "")
	}

	for _, svc := range o.graph {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("context cancelled during boot: %w", err)
		}

		// Wait for this service's own dependencies first.
		for _, dep := range svc.DependsOn {
			if !ready[dep] {
				// This should not happen if the graph is ordered, but guard anyway.
				o.logf("boot: %s waiting for dependency %s (not yet ready)", svc.Name, dep)
			}
		}

		if svc.URLFile == "" {
			// Self: mark ready immediately.
			o.setState(svc.Name, StateReady, "")
			ready[svc.Name] = true
			o.persist()
			continue
		}

		o.setState(svc.Name, StatePending, "")
		if err := o.probeWithBackoff(ctx, svc); err != nil {
			if svc.Critical {
				o.setState(svc.Name, StateFailed, err.Error())
				o.persist()
				return fmt.Errorf("critical service %q failed to become ready: %w", svc.Name, err)
			}
			o.setState(svc.Name, StateDegraded, err.Error())
			o.logf("boot: optional service %q degraded: %v", svc.Name, err)
		} else {
			o.setState(svc.Name, StateReady, "")
			ready[svc.Name] = true
		}
		o.persist()
	}

	// Mark completion.
	now := time.Now()
	o.state.mu.Lock()
	o.state.CompletedAt = &now
	o.state.mu.Unlock()
	o.computeOverallHealth()
	o.persist()
	o.logf("boot orchestrator: dependency resolution complete — %s", o.state.OverallHealth)
	return nil
}

// GetState returns a snapshot of the current boot state (thread-safe).
func (o *Orchestrator) GetState() BootState {
	o.state.mu.Lock()
	defer o.state.mu.Unlock()
	snap := BootState{
		StartedAt:     o.state.StartedAt,
		CompletedAt:   o.state.CompletedAt,
		OverallHealth: o.state.OverallHealth,
		Services:      make(map[string]*ServiceStatus, len(o.state.Services)),
	}
	for k, v := range o.state.Services {
		copy := *v
		snap.Services[k] = &copy
	}
	return snap
}

// ─── internals ───────────────────────────────────────────────────────────────

func (o *Orchestrator) setState(name string, state ServiceState, errMsg string) {
	o.state.mu.Lock()
	defer o.state.mu.Unlock()
	s, ok := o.state.Services[name]
	if !ok {
		s = &ServiceStatus{}
		o.state.Services[name] = s
	}
	s.State = state
	s.LastError = errMsg
	if state == StateReady {
		now := time.Now()
		s.ReadyAt = &now
	}
}

func (o *Orchestrator) probeWithBackoff(ctx context.Context, svc *ServiceDescriptor) error {
	o.setState(svc.Name, StateProbing, "")

	deadline := time.Now().Add(svc.MaxWait)
	backoff := 500 * time.Millisecond

	for attempt := 0; ; attempt++ {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("timeout after %s (%d attempts)", svc.MaxWait, attempt)
		}

		addr, err := o.readURLFile(svc.URLFile)
		if err != nil {
			// URL file not yet written — service hasn't started.
			o.state.mu.Lock()
			if ss := o.state.Services[svc.Name]; ss != nil {
				ss.Retries = attempt
				ss.LastError = "url file not found"
			}
			o.state.mu.Unlock()
		} else {
			pingPath := svc.PingPath
			if pingPath == "" {
				pingPath = "/ping"
			}
			if o.httpProbe(addr + pingPath) {
				o.state.mu.Lock()
				if ss := o.state.Services[svc.Name]; ss != nil {
					ss.Retries = attempt
				}
				o.state.mu.Unlock()
				return nil
			}
			o.state.mu.Lock()
			if ss := o.state.Services[svc.Name]; ss != nil {
				ss.Retries = attempt
				ss.LastError = "ping failed"
			}
			o.state.mu.Unlock()
		}

		// Exponential back-off capped at 5s.
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(backoff):
		}
		backoff *= 2
		if backoff > 5*time.Second {
			backoff = 5 * time.Second
		}
	}
}

func (o *Orchestrator) readURLFile(basename string) (string, error) {
	path := fmt.Sprintf("%s/%s.url", o.runtimePath, basename)
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	addr := strings.TrimSpace(string(b))
	if addr == "" {
		return "", fmt.Errorf("url file %s is empty", path)
	}
	return addr, nil
}

func (o *Orchestrator) httpProbe(url string) bool {
	resp, err := o.httpClient.Get(url)
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode < 500
}

func (o *Orchestrator) computeOverallHealth() {
	o.state.mu.Lock()
	defer o.state.mu.Unlock()
	for _, ss := range o.state.Services {
		if ss.State == StateFailed {
			o.state.OverallHealth = "failed"
			return
		}
	}
	for _, ss := range o.state.Services {
		if ss.State == StateDegraded {
			o.state.OverallHealth = "degraded"
			return
		}
	}
	for _, ss := range o.state.Services {
		if ss.State == StatePending || ss.State == StateProbing || ss.State == StateUnknown {
			o.state.OverallHealth = "booting"
			return
		}
	}
	o.state.OverallHealth = "healthy"
}

func (o *Orchestrator) persist() {
	o.state.mu.Lock()
	snap := map[string]interface{}{
		"started_at":     o.state.StartedAt,
		"completed_at":   o.state.CompletedAt,
		"overall_health": o.state.OverallHealth,
		"services":       o.state.Services,
	}
	o.state.mu.Unlock()

	b, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return
	}
	// Best-effort write; if /run/6dainas doesn't exist yet, silently ignore.
	_ = os.WriteFile(o.stateFile, b, 0o644)
}

func (o *Orchestrator) logf(format string, args ...interface{}) {
	fmt.Printf("[bootorchestrator] "+format+"\n", args...)
}
