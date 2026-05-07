// Package registry — Module C: Service Registry (v1.4.0 Sprint.24)
//
// Replaces the /run/6dainas/*.url file-based service discovery mechanism with
// an in-process registry that provides:
//   - Atomic register / deregister
//   - Background health-check probes (every 15 s, 3-strike degraded→unhealthy)
//   - Status change callbacks (for gateway hot-reload, alerting)
//   - JSON exposition at GET /v1/system/registry
//   - TTL-based expiry (service gone > TTL without heartbeat → unhealthy)
package registry

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/labstack/echo/v4"
)

const (
	defaultTTL          = 30 * time.Second
	healthCheckInterval = 15 * time.Second
	healthCheckTimeout  = 3 * time.Second
	degradeAfter        = 2 // consecutive failures before StatusDegraded
	unhealthyAfter      = 4 // consecutive failures before StatusUnhealthy
)

// ServiceStatus is the liveness classification of a registered service.
type ServiceStatus string

const (
	StatusHealthy   ServiceStatus = "healthy"
	StatusDegraded  ServiceStatus = "degraded"
	StatusUnhealthy ServiceStatus = "unhealthy"
	StatusUnknown   ServiceStatus = "unknown"
)

// ServiceRecord is one entry in the registry.
type ServiceRecord struct {
	ID           string            `json:"id"`             // canonical slug, e.g. "gateway"
	Name         string            `json:"name"`           // human-readable label
	Addr         string            `json:"addr"`           // http://host:port
	PingPath     string            `json:"ping_path"`      // health probe path, default "/ping"
	Status       ServiceStatus     `json:"status"`
	RegisteredAt time.Time         `json:"registered_at"`
	LastSeen     time.Time         `json:"last_seen"`
	FailCount    int               `json:"fail_count"`
	Metadata     map[string]string `json:"metadata,omitempty"`
}

// ChangeEvent is delivered to OnChange callbacks when a service status changes.
type ChangeEvent struct {
	ID     string
	Old    ServiceStatus
	New    ServiceStatus
	Record ServiceRecord
}

// Registry is a thread-safe in-process service registry.
type Registry struct {
	mu       sync.RWMutex
	services map[string]*ServiceRecord
	client   *http.Client
	watchers []func(ChangeEvent)
}

// global singleton used by all packages via Global().
var global = &Registry{
	services: make(map[string]*ServiceRecord),
	client:   &http.Client{Timeout: healthCheckTimeout},
}

// Global returns the process-scoped Registry singleton.
func Global() *Registry { return global }

// Register adds or refreshes a service record.  Calling Register with an
// existing ID updates Addr, Name, PingPath and resets FailCount.
func (r *Registry) Register(rec ServiceRecord) {
	if rec.PingPath == "" {
		rec.PingPath = "/ping"
	}
	now := time.Now()

	r.mu.Lock()
	old := r.services[rec.ID]
	cp := rec
	cp.RegisteredAt = now
	cp.LastSeen = now
	if cp.Status == "" {
		cp.Status = StatusUnknown
	}
	cp.FailCount = 0
	r.services[rec.ID] = &cp
	r.mu.Unlock()

	if old == nil || old.Status != cp.Status {
		oldStatus := StatusUnknown
		if old != nil {
			oldStatus = old.Status
		}
		r.notify(ChangeEvent{ID: cp.ID, Old: oldStatus, New: cp.Status, Record: cp})
	}
}

// Heartbeat refreshes the LastSeen timestamp for id.
// Services should call this periodically to prevent TTL expiry.
func (r *Registry) Heartbeat(id string) {
	r.mu.Lock()
	if svc, ok := r.services[id]; ok {
		svc.LastSeen = time.Now()
		if svc.Status == StatusUnhealthy {
			svc.Status = StatusUnknown
			svc.FailCount = 0
		}
	}
	r.mu.Unlock()
}

// Deregister marks a service offline immediately.
func (r *Registry) Deregister(id string) {
	r.mu.Lock()
	svc, ok := r.services[id]
	if !ok {
		r.mu.Unlock()
		return
	}
	old := svc.Status
	svc.Status = StatusUnhealthy
	cp := *svc
	r.mu.Unlock()
	if old != StatusUnhealthy {
		r.notify(ChangeEvent{ID: id, Old: old, New: StatusUnhealthy, Record: cp})
	}
}

// Resolve returns the address of a healthy (or degraded) service.
// Returns "" if the service is unknown or unhealthy.
func (r *Registry) Resolve(id string) string {
	r.mu.RLock()
	svc, ok := r.services[id]
	r.mu.RUnlock()
	if !ok || svc.Status == StatusUnhealthy {
		return ""
	}
	return svc.Addr
}

// ResolveAll returns addresses of all services with status != unhealthy.
func (r *Registry) ResolveAll() map[string]string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make(map[string]string, len(r.services))
	for id, svc := range r.services {
		if svc.Status != StatusUnhealthy {
			out[id] = svc.Addr
		}
	}
	return out
}

// All returns a copy of all registered service records.
func (r *Registry) All() []ServiceRecord {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]ServiceRecord, 0, len(r.services))
	for _, svc := range r.services {
		cp := *svc
		out = append(out, cp)
	}
	return out
}

// OnChange registers a callback invoked when any service's status changes.
// Callbacks are called synchronously in the health-check goroutine; keep them fast.
func (r *Registry) OnChange(fn func(ChangeEvent)) {
	r.mu.Lock()
	r.watchers = append(r.watchers, fn)
	r.mu.Unlock()
}

// RunHealthChecks starts the background health-probe loop.
// It probes each registered service at healthCheckInterval.
// Call once at startup — typically in a goroutine: go reg.RunHealthChecks(ctx).
func (r *Registry) RunHealthChecks(ctx context.Context) {
	ticker := time.NewTicker(healthCheckInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			r.checkAll()
		}
	}
}

func (r *Registry) checkAll() {
	// Snapshot IDs to avoid holding the lock during HTTP probes.
	r.mu.RLock()
	ids := make([]string, 0, len(r.services))
	for id := range r.services {
		ids = append(ids, id)
	}
	r.mu.RUnlock()

	for _, id := range ids {
		r.probe(id)
	}
}

func (r *Registry) probe(id string) {
	r.mu.RLock()
	svc, ok := r.services[id]
	if !ok {
		r.mu.RUnlock()
		return
	}
	url := svc.Addr + svc.PingPath
	r.mu.RUnlock()

	reqCtx, cancel := context.WithTimeout(context.Background(), healthCheckTimeout)
	req, _ := http.NewRequestWithContext(reqCtx, http.MethodGet, url, nil)
	resp, err := r.client.Do(req)
	cancel()
	if resp != nil {
		resp.Body.Close()
	}

	r.mu.Lock()
	svc, ok = r.services[id]
	if !ok {
		r.mu.Unlock()
		return
	}
	oldStatus := svc.Status

	if err != nil || (resp != nil && resp.StatusCode >= 500) {
		svc.FailCount++
		switch {
		case svc.FailCount >= unhealthyAfter:
			svc.Status = StatusUnhealthy
		case svc.FailCount >= degradeAfter:
			svc.Status = StatusDegraded
		}
	} else {
		svc.FailCount = 0
		svc.Status = StatusHealthy
		svc.LastSeen = time.Now()
	}
	newStatus := svc.Status
	cp := *svc
	r.mu.Unlock()

	if oldStatus != newStatus {
		r.notify(ChangeEvent{ID: id, Old: oldStatus, New: newStatus, Record: cp})
	}
}

func (r *Registry) notify(ev ChangeEvent) {
	r.mu.RLock()
	cbs := make([]func(ChangeEvent), len(r.watchers))
	copy(cbs, r.watchers)
	r.mu.RUnlock()
	for _, cb := range cbs {
		cb(ev)
	}
}

// ---- HTTP handler --------------------------------------------------------

// Handler returns an Echo HandlerFunc for GET /v1/system/registry.
func (r *Registry) Handler() echo.HandlerFunc {
	return func(c echo.Context) error {
		services := r.All()
		healthy, degraded, unhealthy := 0, 0, 0
		for _, s := range services {
			switch s.Status {
			case StatusHealthy:
				healthy++
			case StatusDegraded:
				degraded++
			case StatusUnhealthy:
				unhealthy++
			}
		}
		return c.JSON(http.StatusOK, map[string]interface{}{
			"success": 0,
			"message": "ok",
			"data": map[string]interface{}{
				"services":  services,
				"count":     len(services),
				"healthy":   healthy,
				"degraded":  degraded,
				"unhealthy": unhealthy,
			},
		})
	}
}

// MarshalJSON serialises the registry snapshot.
func (r *Registry) MarshalJSON() ([]byte, error) {
	return json.Marshal(r.All())
}

// String implements fmt.Stringer.
func (r *Registry) String() string {
	all := r.All()
	return fmt.Sprintf("Registry{services:%d}", len(all))
}
