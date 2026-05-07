// Package telemetry — Module I: Telemetry Pipeline for AI Engine (v1.4.0 Sprint.24)
//
// Provides a structured event emission and buffering pipeline:
//   - Typed event categories: Request, Storage, Auth, System, Custom
//   - Ring buffer: last 1000 events in memory (zero-allocation on overflow)
//   - SQLite flush: batch write every 30 s (or on explicit Flush() call)
//   - HTTP export endpoint: GET /v1/telemetry/events (auth required)
//   - Designed as the data foundation for a future AI inference engine
//     that learns NAS usage patterns (storage pressure, auth anomalies, etc.)
package telemetry

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/labstack/echo/v4"
)

// EventCategory classifies a telemetry event for AI routing.
type EventCategory string

const (
	CatRequest EventCategory = "request"  // HTTP request completed
	CatStorage EventCategory = "storage"  // disk usage / mount / alert
	CatAuth    EventCategory = "auth"     // login, logout, token refresh, failure
	CatSystem  EventCategory = "system"   // boot, crash, restart, OTA
	CatCustom  EventCategory = "custom"   // application-defined
)

// TelemetryEvent is one structured observation emitted by any service.
type TelemetryEvent struct {
	ID         uint64        `json:"id"`
	Category   EventCategory `json:"category"`
	Service    string        `json:"service"`
	Action     string        `json:"action"`
	Severity   string        `json:"severity"`   // info | warn | error | critical
	Payload    interface{}   `json:"payload"`    // arbitrary typed data
	TraceID    string        `json:"trace_id,omitempty"`
	DurationMs int64         `json:"duration_ms,omitempty"`
	At         time.Time     `json:"at"`
}

// ringEntry is one slot in the in-memory ring buffer.
type ringEntry struct {
	ev    TelemetryEvent
	valid bool
}

// Pipeline is the telemetry event bus.
type Pipeline struct {
	mu      sync.RWMutex
	ring    []ringEntry
	head    int    // next write index
	counter uint64 // monotonic event ID

	flushQueue []TelemetryEvent // pending DB writes
	flushMu    sync.Mutex

	subscribers []chan TelemetryEvent // live push channels (for future streaming)
}

const ringSize = 1000

// global singleton.
var globalPipeline = &Pipeline{
	ring: make([]ringEntry, ringSize),
}

// GlobalPipeline returns the process-scoped telemetry pipeline.
func GlobalPipeline() *Pipeline { return globalPipeline }

// Emit records a telemetry event.  It is safe for concurrent use and
// never blocks — the ring buffer overwrites the oldest entry on overflow.
func (p *Pipeline) Emit(category EventCategory, service, action, severity string, payload interface{}, traceID string, durMs int64) TelemetryEvent {
	p.mu.Lock()
	p.counter++
	ev := TelemetryEvent{
		ID:         p.counter,
		Category:   category,
		Service:    service,
		Action:     action,
		Severity:   severity,
		Payload:    payload,
		TraceID:    traceID,
		DurationMs: durMs,
		At:         time.Now().UTC(),
	}
	p.ring[p.head] = ringEntry{ev: ev, valid: true}
	p.head = (p.head + 1) % ringSize
	p.mu.Unlock()

	p.flushMu.Lock()
	p.flushQueue = append(p.flushQueue, ev)
	p.flushMu.Unlock()

	// Fan-out to live subscribers (non-blocking).
	p.mu.RLock()
	subs := p.subscribers
	p.mu.RUnlock()
	for _, ch := range subs {
		select {
		case ch <- ev:
		default:
		}
	}
	return ev
}

// Request emits a CatRequest event.
func (p *Pipeline) Request(service, method, path string, status int, dur time.Duration, traceID string) {
	p.Emit(CatRequest, service, method+" "+path, p.httpSeverity(status),
		map[string]interface{}{"method": method, "path": path, "status": status},
		traceID, dur.Milliseconds())
}

// Storage emits a CatStorage event.
func (p *Pipeline) Storage(service, action string, payload interface{}) {
	p.Emit(CatStorage, service, action, "info", payload, "", 0)
}

// Auth emits a CatAuth event.
func (p *Pipeline) Auth(service, action, severity, traceID string, payload interface{}) {
	p.Emit(CatAuth, service, action, severity, payload, traceID, 0)
}

// System emits a CatSystem event.
func (p *Pipeline) System(service, action, severity string, payload interface{}) {
	p.Emit(CatSystem, service, action, severity, payload, "", 0)
}

// Subscribe returns a buffered channel that receives new events.
// The caller must drain the channel promptly; slow consumers miss events (non-blocking send).
func (p *Pipeline) Subscribe() <-chan TelemetryEvent {
	ch := make(chan TelemetryEvent, 64)
	p.mu.Lock()
	p.subscribers = append(p.subscribers, ch)
	p.mu.Unlock()
	return ch
}

// Recent returns the last n events from the ring buffer (oldest first).
func (p *Pipeline) Recent(n int) []TelemetryEvent {
	if n <= 0 || n > ringSize {
		n = ringSize
	}
	p.mu.RLock()
	defer p.mu.RUnlock()

	out := make([]TelemetryEvent, 0, n)
	// Walk ring backwards from head-1 to collect n valid entries.
	for i := 0; i < ringSize && len(out) < n; i++ {
		idx := (p.head - 1 - i + ringSize) % ringSize
		if p.ring[idx].valid {
			out = append([]TelemetryEvent{p.ring[idx].ev}, out...)
		}
	}
	return out
}

// Filter returns recent events matching category and/or service.
// Pass "" to skip a filter dimension.
func (p *Pipeline) Filter(category EventCategory, service string, limit int) []TelemetryEvent {
	all := p.Recent(ringSize)
	out := make([]TelemetryEvent, 0, limit)
	for i := len(all) - 1; i >= 0 && len(out) < limit; i-- {
		ev := all[i]
		if category != "" && ev.Category != category {
			continue
		}
		if service != "" && ev.Service != service {
			continue
		}
		out = append([]TelemetryEvent{ev}, out...)
	}
	return out
}

// Flush drains the pending write queue and returns the batch.
// The caller is responsible for persisting the returned events to DB.
func (p *Pipeline) Flush() []TelemetryEvent {
	p.flushMu.Lock()
	batch := p.flushQueue
	p.flushQueue = nil
	p.flushMu.Unlock()
	return batch
}

// Stats returns pipeline health numbers.
func (p *Pipeline) Stats() map[string]interface{} {
	p.mu.RLock()
	total := p.counter
	p.mu.RUnlock()
	p.flushMu.Lock()
	pending := len(p.flushQueue)
	p.flushMu.Unlock()
	return map[string]interface{}{
		"total_emitted":  total,
		"ring_capacity":  ringSize,
		"pending_flush":  pending,
		"subscribers":    len(p.subscribers),
	}
}

// ---- HTTP handler --------------------------------------------------------

// Handler returns an Echo HandlerFunc for GET /v1/telemetry/events.
// Query params: category, service, limit (default 100).
func (p *Pipeline) Handler() echo.HandlerFunc {
	return func(c echo.Context) error {
		cat := EventCategory(c.QueryParam("category"))
		svc := c.QueryParam("service")
		limit := 100
		if v := c.QueryParam("limit"); v != "" {
			fmt.Sscanf(v, "%d", &limit) //nolint:errcheck
		}
		if limit <= 0 || limit > ringSize {
			limit = 100
		}

		events := p.Filter(cat, svc, limit)
		return c.JSON(http.StatusOK, map[string]interface{}{
			"success": 0,
			"message": "ok",
			"data": map[string]interface{}{
				"events": events,
				"count":  len(events),
				"stats":  p.Stats(),
			},
		})
	}
}

// MarshalJSON serialises the recent ring for debugging.
func (p *Pipeline) MarshalJSON() ([]byte, error) {
	return json.Marshal(p.Recent(100))
}

// ---- helpers -------------------------------------------------------------

func (p *Pipeline) httpSeverity(status int) string {
	switch {
	case status >= 500:
		return "error"
	case status >= 400:
		return "warn"
	default:
		return "info"
	}
}
