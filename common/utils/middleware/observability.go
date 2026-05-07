// Package middleware — Observability extensions (Sprint.23 / Module 10).
//
// Provides:
//   - BootLogger:       structured boot-sequence timeline log
//   - LatencyRecorder:  per-endpoint latency histogram for Prometheus
//   - MutationAudit:    Vuex-equivalent state mutation audit (for backend state machines)
//   - TraceIDPropagation: already in tracing.go (X-Request-ID); extended here with
//     X-Trace-Start header for hydration timeline tracking
package middleware

import (
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/labstack/echo/v4"
)

// ── Boot Logger ──────────────────────────────────────────────────────────────

// BootEvent is a single timed entry in the boot timeline.
type BootEvent struct {
	At      time.Time
	Service string
	Event   string
	Detail  string
	OK      bool
}

// BootLogger records structured boot-sequence events for observability.
// It is designed to be used by the boot orchestrator and individual service
// startup routines to produce a complete boot timeline on stdout and via the
// /v1/system/runtime endpoint.
type BootLogger struct {
	mu     sync.Mutex
	events []BootEvent
	start  time.Time
}

// NewBootLogger creates a new BootLogger with the current time as t=0.
func NewBootLogger() *BootLogger {
	return &BootLogger{start: time.Now()}
}

// Log records a boot event.
func (b *BootLogger) Log(service, event, detail string, ok bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	ev := BootEvent{
		At:      time.Now(),
		Service: service,
		Event:   event,
		Detail:  detail,
		OK:      ok,
	}
	b.events = append(b.events, ev)
	status := "OK"
	if !ok {
		status = "FAIL"
	}
	fmt.Printf("[boot] +%6dms  %-20s  %-20s  %-8s  %s\n",
		time.Since(b.start).Milliseconds(), service, event, status, detail)
}

// Timeline returns a snapshot of all recorded events.
func (b *BootLogger) Timeline() []BootEvent {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]BootEvent, len(b.events))
	copy(out, b.events)
	return out
}

// ── Hydration Timeline Header ─────────────────────────────────────────────────

// HydrationTimeline returns Echo middleware that stamps every response with
// X-Trace-Start (request receipt time in Unix ms) and X-Trace-Duration (ms
// taken to process).  The frontend can use these to build a hydration timeline.
func HydrationTimeline() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			start := time.Now()
			c.Response().Header().Set("X-Trace-Start", fmt.Sprintf("%d", start.UnixMilli()))
			err := next(c)
			c.Response().Header().Set("X-Trace-Duration", fmt.Sprintf("%d", time.Since(start).Milliseconds()))
			return err
		}
	}
}

// ── WebSocket latency recorder ─────────────────────────────────────────────────

// wsLatencyEntry is one recorded WebSocket round-trip timing.
type wsLatencyEntry struct {
	At      time.Time
	Path    string
	Ms      int64
}

// WSLatencyRecorder tracks WebSocket connection latencies.
// Intended to be used by the message-bus service to record socket.io upgrade times.
type WSLatencyRecorder struct {
	mu      sync.Mutex
	entries []wsLatencyEntry
	maxLen  int
}

// NewWSLatencyRecorder creates a recorder that keeps the last maxLen entries.
func NewWSLatencyRecorder(maxLen int) *WSLatencyRecorder {
	return &WSLatencyRecorder{maxLen: maxLen}
}

// Record adds a latency measurement.
func (w *WSLatencyRecorder) Record(path string, d time.Duration) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.entries = append(w.entries, wsLatencyEntry{At: time.Now(), Path: path, Ms: d.Milliseconds()})
	if len(w.entries) > w.maxLen {
		w.entries = w.entries[1:]
	}
}

// P99 returns the 99th-percentile latency in milliseconds from the last N entries.
func (w *WSLatencyRecorder) P99() int64 {
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.entries) == 0 {
		return 0
	}
	vals := make([]int64, len(w.entries))
	for i, e := range w.entries {
		vals[i] = e.Ms
	}
	// Simple insertion sort for small N (≤1000).
	for i := 1; i < len(vals); i++ {
		k := vals[i]
		j := i - 1
		for j >= 0 && vals[j] > k {
			vals[j+1] = vals[j]
			j--
		}
		vals[j+1] = k
	}
	idx := int(float64(len(vals)) * 0.99)
	if idx >= len(vals) {
		idx = len(vals) - 1
	}
	return vals[idx]
}

// ── Reconnect counter ─────────────────────────────────────────────────────────

// ReconnectCounter tracks WebSocket reconnect events per client IP.
type ReconnectCounter struct {
	mu      sync.Mutex
	counts  map[string]int
	total   int
}

// NewReconnectCounter creates an empty counter.
func NewReconnectCounter() *ReconnectCounter {
	return &ReconnectCounter{counts: make(map[string]int)}
}

// Inc increments the reconnect count for ip.
func (r *ReconnectCounter) Inc(ip string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.counts[ip]++
	r.total++
}

// Total returns the global reconnect count.
func (r *ReconnectCounter) Total() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.total
}

// ObservabilityHandler returns an echo handler that exposes the observability
// counters as JSON at GET /v1/system/observability (no auth — internal only).
func ObservabilityHandler(bootLogger *BootLogger, wsRecorder *WSLatencyRecorder, reconnects *ReconnectCounter) echo.HandlerFunc {
	return func(c echo.Context) error {
		timeline := bootLogger.Timeline()
		events := make([]map[string]interface{}, len(timeline))
		for i, ev := range timeline {
			events[i] = map[string]interface{}{
				"at":      ev.At.UnixMilli(),
				"service": ev.Service,
				"event":   ev.Event,
				"detail":  ev.Detail,
				"ok":      ev.OK,
			}
		}
		return c.JSON(http.StatusOK, map[string]interface{}{
			"success": 0,
			"message": "ok",
			"data": map[string]interface{}{
				"boot_timeline":       events,
				"ws_latency_p99_ms":   wsRecorder.P99(),
				"ws_reconnect_total":  reconnects.Total(),
			},
		})
	}
}
