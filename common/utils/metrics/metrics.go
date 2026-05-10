// Package metrics provides a lightweight Prometheus text-format metrics
// registry built entirely from the Go standard library.
//
// It implements the Prometheus exposition format (text/plain; version=0.0.4)
// so any Prometheus server or compatible scraper can ingest the /metrics
// endpoint without modifications.
//
// Design: zero external dependencies, thread-safe, supports Counter, Gauge,
// and Histogram instrument types.  Histograms use fixed buckets compatible
// with the default prometheus/client_golang histogram buckets.
package metrics

import (
	"bufio"
	"fmt"
	"math"
	"net"
	"net/http"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// ── Registry ──────────────────────────────────────────────────────────────────

// Registry is a collection of metrics that can be serialized to Prometheus
// text format.  The default registry is used by package-level helpers.
type Registry struct {
	mu          sync.RWMutex
	counters    map[string]*counter
	gauges      map[string]*gauge
	histograms  map[string]*histogram
	collectors  []func() string // external collectors that emit raw exposition text
	startTime   time.Time
}

// Default is the package-level registry used by all service-level helpers.
var Default = NewRegistry()

// NewRegistry creates an empty Registry pre-seeded with Go runtime metrics.
func NewRegistry() *Registry {
	r := &Registry{
		counters:   make(map[string]*counter),
		gauges:     make(map[string]*gauge),
		histograms: make(map[string]*histogram),
		startTime:  time.Now(),
	}
	return r
}

// RegisterCollector adds an external collector that returns a chunk of
// Prometheus text-format output every Gather() call. Used by labelled vectors
// (CounterVec, HistogramVec, GaugeVec) that cannot be expressed by the
// label-less Counter/Gauge/Histogram primitives.
//
// Collector callbacks must be safe to invoke concurrently and should produce
// a self-contained block ending in a newline.
func (r *Registry) RegisterCollector(fn func() string) {
	r.mu.Lock()
	r.collectors = append(r.collectors, fn)
	r.mu.Unlock()
}

// ── Counter ───────────────────────────────────────────────────────────────────

type counter struct {
	help  string
	value int64 // atomic
}

// Counter returns (creating if absent) a named counter.
func (r *Registry) Counter(name, help string) *Counter {
	r.mu.Lock()
	defer r.mu.Unlock()
	c, ok := r.counters[name]
	if !ok {
		c = &counter{help: help}
		r.counters[name] = c
	}
	return &Counter{c: c}
}

// Counter is a handle to a named counter in the registry.
type Counter struct{ c *counter }

// Inc increments the counter by 1.
func (c *Counter) Inc() { atomic.AddInt64(&c.c.value, 1) }

// Add increments the counter by n (n must be ≥ 0).
func (c *Counter) Add(n int64) { atomic.AddInt64(&c.c.value, n) }

// Value returns the current counter value.
func (c *Counter) Value() int64 { return atomic.LoadInt64(&c.c.value) }

// ── Gauge ────────────────────────────────────────────────────────────────────

type gaugeVal struct {
	mu    sync.Mutex
	value float64
}

type gauge struct {
	help string
	v    gaugeVal
}

// Gauge returns (creating if absent) a named gauge.
func (r *Registry) Gauge(name, help string) *Gauge {
	r.mu.Lock()
	defer r.mu.Unlock()
	g, ok := r.gauges[name]
	if !ok {
		g = &gauge{help: help}
		r.gauges[name] = g
	}
	return &Gauge{g: g}
}

// Gauge is a handle to a named gauge in the registry.
type Gauge struct{ g *gauge }

func (g *Gauge) Set(v float64) {
	g.g.v.mu.Lock()
	g.g.v.value = v
	g.g.v.mu.Unlock()
}
func (g *Gauge) Inc() { g.Add(1) }
func (g *Gauge) Dec() { g.Add(-1) }
func (g *Gauge) Add(v float64) {
	g.g.v.mu.Lock()
	g.g.v.value += v
	g.g.v.mu.Unlock()
}
func (g *Gauge) Value() float64 {
	g.g.v.mu.Lock()
	defer g.g.v.mu.Unlock()
	return g.g.v.value
}

// ── Histogram ────────────────────────────────────────────────────────────────

// DefaultBuckets mirrors the default prometheus/client_golang histogram buckets.
var DefaultBuckets = []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10}

type histBucket struct {
	upper float64
	count int64 // atomic
}

type histogram struct {
	help    string
	buckets []*histBucket
	sum     float64
	sumMu   sync.Mutex
	count   int64 // atomic
}

// Histogram returns (creating if absent) a named histogram with the given buckets.
// Pass nil to use DefaultBuckets.
func (r *Registry) Histogram(name, help string, buckets []float64) *Histogram {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.histograms[name]; !ok {
		if len(buckets) == 0 {
			buckets = DefaultBuckets
		}
		bs := make([]*histBucket, len(buckets))
		for i, b := range buckets {
			bs[i] = &histBucket{upper: b}
		}
		r.histograms[name] = &histogram{help: help, buckets: bs}
	}
	return &Histogram{h: r.histograms[name]}
}

// Histogram is a handle to a named histogram in the registry.
type Histogram struct{ h *histogram }

// Observe records one observation (value in seconds for latency histograms).
func (h *Histogram) Observe(v float64) {
	atomic.AddInt64(&h.h.count, 1)
	h.h.sumMu.Lock()
	h.h.sum += v
	h.h.sumMu.Unlock()
	for _, b := range h.h.buckets {
		if v <= b.upper {
			atomic.AddInt64(&b.count, 1)
		}
	}
}

// ObserveDuration records the elapsed time since start.
func (h *Histogram) ObserveDuration(start time.Time) {
	h.Observe(time.Since(start).Seconds())
}

// ── Serialisation ─────────────────────────────────────────────────────────────

// Gather collects all registered metrics plus Go runtime stats and returns
// a complete Prometheus text-format string.
func (r *Registry) Gather() string {
	var sb strings.Builder

	// ── process_start_time ───────────────────────────────────────────────────
	fmt.Fprintf(&sb,
		"# HELP process_start_time_seconds Start time of the process since unix epoch\n"+
			"# TYPE process_start_time_seconds gauge\n"+
			"process_start_time_seconds %.3f\n",
		float64(r.startTime.UnixNano())/1e9,
	)
	// ── uptime ───────────────────────────────────────────────────────────────
	fmt.Fprintf(&sb,
		"# HELP dainas_uptime_seconds Process uptime in seconds\n"+
			"# TYPE dainas_uptime_seconds gauge\n"+
			"dainas_uptime_seconds %.2f\n",
		time.Since(r.startTime).Seconds(),
	)

	// ── Go runtime ───────────────────────────────────────────────────────────
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	type rg struct{ name, help string; val interface{} }
	runtimeGauges := []rg{
		{"go_goroutines", "Number of running goroutines", runtime.NumGoroutine()},
		{"go_threads", "Number of OS threads", func() int { n, _ := runtime.ThreadCreateProfile(nil); return n }()},
		{"go_cpu_count", "Number of logical CPUs", runtime.NumCPU()},
		{"go_memstats_alloc_bytes", "Allocated heap bytes in use", mem.Alloc},
		{"go_memstats_sys_bytes", "Total bytes from system", mem.Sys},
		{"go_memstats_heap_inuse_bytes", "Heap bytes in use", mem.HeapInuse},
		{"go_memstats_heap_objects", "Number of live heap objects", mem.HeapObjects},
		{"go_memstats_stack_inuse_bytes", "Stack bytes in use", mem.StackInuse},
		{"go_gc_duration_last_ms", "Last GC pause in milliseconds", float64(mem.PauseNs[(mem.NumGC+255)%256]) / 1e6},
	}
	for _, g := range runtimeGauges {
		fmt.Fprintf(&sb, "# HELP %s %s\n# TYPE %s gauge\n%s %v\n",
			g.name, g.help, g.name, g.name, g.val)
	}
	runtimeCounters := []rg{
		{"go_memstats_total_alloc_bytes_total", "Cumulative bytes allocated", mem.TotalAlloc},
		{"go_memstats_mallocs_total", "Total mallocs", mem.Mallocs},
		{"go_memstats_frees_total", "Total frees", mem.Frees},
		{"go_gc_cycles_total", "Completed GC cycles", mem.NumGC},
	}
	for _, c := range runtimeCounters {
		fmt.Fprintf(&sb, "# HELP %s %s\n# TYPE %s counter\n%s %v\n",
			c.name, c.help, c.name, c.name, c.val)
	}

	// ── Registered counters ───────────────────────────────────────────────────
	r.mu.RLock()
	cNames := make([]string, 0, len(r.counters))
	for n := range r.counters { cNames = append(cNames, n) }
	sort.Strings(cNames)
	for _, n := range cNames {
		c := r.counters[n]
		fmt.Fprintf(&sb, "# HELP %s %s\n# TYPE %s counter\n%s %d\n",
			n, c.help, n, n, atomic.LoadInt64(&c.value))
	}

	// ── Registered gauges ─────────────────────────────────────────────────────
	gNames := make([]string, 0, len(r.gauges))
	for n := range r.gauges { gNames = append(gNames, n) }
	sort.Strings(gNames)
	for _, n := range gNames {
		g := r.gauges[n]
		g.v.mu.Lock()
		v := g.v.value
		g.v.mu.Unlock()
		fmt.Fprintf(&sb, "# HELP %s %s\n# TYPE %s gauge\n%s %g\n",
			n, g.help, n, n, v)
	}

	// ── Registered histograms ─────────────────────────────────────────────────
	hNames := make([]string, 0, len(r.histograms))
	for n := range r.histograms { hNames = append(hNames, n) }
	sort.Strings(hNames)
	for _, n := range hNames {
		h := r.histograms[n]
		fmt.Fprintf(&sb, "# HELP %s %s\n# TYPE %s histogram\n", n, h.help, n)
		// Each bucket already holds the cumulative count (Observe increments every
		// bucket where v <= upper), so emit directly without re-summing. Re-summing
		// would double-count because Observe already produces cumulative values.
		for _, b := range h.buckets {
			cnt := atomic.LoadInt64(&b.count)
			upper := b.upper
			var upperStr string
			if upper == math.Inf(1) {
				upperStr = "+Inf"
			} else {
				upperStr = fmt.Sprintf("%g", upper)
			}
			fmt.Fprintf(&sb, "%s_bucket{le=\"%s\"} %d\n", n, upperStr, cnt)
		}
		fmt.Fprintf(&sb, "%s_bucket{le=\"+Inf\"} %d\n", n, atomic.LoadInt64(&h.count))
		h.sumMu.Lock()
		sum := h.sum
		h.sumMu.Unlock()
		fmt.Fprintf(&sb, "%s_sum %g\n%s_count %d\n", n, sum, n, atomic.LoadInt64(&h.count))
	}

	// ── External collectors (labelled vectors) ───────────────────────────────
	collectors := append([]func() string(nil), r.collectors...)
	r.mu.RUnlock()
	for _, fn := range collectors {
		sb.WriteString(fn())
	}

	return sb.String()
}

// ── HTTP handler ──────────────────────────────────────────────────────────────

// Handler returns an http.HandlerFunc that serves metrics in Prometheus text format.
func (r *Registry) Handler() http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		fmt.Fprint(w, r.Gather())
	}
}

// ── Convenience middleware ────────────────────────────────────────────────────

// HTTPMiddlewareFunc is a standard http.Handler middleware type for use with
// net/http-compatible routers.  Records request count, duration histogram, and
// error counter for each request handled by next.
type HTTPMiddlewareFunc func(http.Handler) http.Handler

// InstrumentHandler returns a middleware that records HTTP metrics into r.
// Labels are by service name to distinguish metrics across services.
func (r *Registry) InstrumentHandler(service string) HTTPMiddlewareFunc {
	reqTotal  := r.Counter(service+"_http_requests_total", "Total HTTP requests processed by "+service)
	reqErrors := r.Counter(service+"_http_errors_total", "Total HTTP 5xx responses from "+service)
	reqDur    := r.Histogram(service+"_http_request_duration_seconds",
		"HTTP request latency distribution for "+service, nil)

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			start := time.Now()
			rw := &responseWriter{ResponseWriter: w, status: 200}
			next.ServeHTTP(rw, req)
			reqTotal.Inc()
			reqDur.ObserveDuration(start)
			if rw.status >= 500 {
				reqErrors.Inc()
			}
		})
	}
}

type responseWriter struct {
	http.ResponseWriter
	status int
}

func (rw *responseWriter) WriteHeader(status int) {
	rw.status = status
	rw.ResponseWriter.WriteHeader(status)
}

// Hijack delegates to the underlying ResponseWriter so that WebSocket upgrades
// work correctly when this middleware wraps the connection.
func (rw *responseWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	if hj, ok := rw.ResponseWriter.(http.Hijacker); ok {
		return hj.Hijack()
	}
	return nil, nil, fmt.Errorf("%w", http.ErrNotSupported)
}

// Unwrap exposes the inner ResponseWriter so that http.ResponseController can
// traverse the wrapper chain (Go 1.20+ net/http convention).
func (rw *responseWriter) Unwrap() http.ResponseWriter {
	return rw.ResponseWriter
}
