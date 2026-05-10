// Labelled metric vectors (CounterVec, HistogramVec, GaugeVec) layered on top
// of the registry's external-collector hook.  Each vector keeps its own
// concurrency-safe map keyed by the label-tuple and emits Prometheus
// text-format output during Registry.Gather().
//
// Naming: vector names follow Prometheus conventions (snake_case, no labels in
// the name).  Label values are escaped per Prometheus text-format spec.

package metrics

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
)

// ── helpers ──────────────────────────────────────────────────────────────────

// labelKey produces a canonical key from label values.  The key uses ASCII
// unit-separator (0x1f) so it never collides with a real label value.
func labelKey(values []string) string {
	return strings.Join(values, "\x1f")
}

// escapeLabelValue performs the Prometheus text-format escape sequence for
// label values: backslash, double-quote, and newline.
func escapeLabelValue(v string) string {
	if !strings.ContainsAny(v, `\"`+"\n") {
		return v
	}
	var sb strings.Builder
	sb.Grow(len(v) + 4)
	for _, c := range v {
		switch c {
		case '\\':
			sb.WriteString(`\\`)
		case '"':
			sb.WriteString(`\"`)
		case '\n':
			sb.WriteString(`\n`)
		default:
			sb.WriteRune(c)
		}
	}
	return sb.String()
}

// renderLabels renders {k="v",k2="v2"} or "" if no labels.
func renderLabels(names, values []string) string {
	if len(names) == 0 {
		return ""
	}
	parts := make([]string, 0, len(names))
	for i, n := range names {
		parts = append(parts, fmt.Sprintf(`%s="%s"`, n, escapeLabelValue(values[i])))
	}
	return "{" + strings.Join(parts, ",") + "}"
}

// ── CounterVec ───────────────────────────────────────────────────────────────

// CounterVec is a counter that supports labels.
type CounterVec struct {
	name   string
	help   string
	labels []string
	mu     sync.RWMutex
	values map[string]*int64 // labelKey -> atomic counter value
	keys   map[string][]string // labelKey -> label values (preserves order)
}

// NewCounterVec creates a labelled counter and registers it on r.
func (r *Registry) NewCounterVec(name, help string, labelNames []string) *CounterVec {
	cv := &CounterVec{
		name:   name,
		help:   help,
		labels: append([]string(nil), labelNames...),
		values: make(map[string]*int64),
		keys:   make(map[string][]string),
	}
	r.RegisterCollector(cv.collect)
	return cv
}

// WithLabelValues returns the counter for the given label tuple, creating it
// if absent.  Panics if the number of values does not match the registered
// label set.
func (c *CounterVec) WithLabelValues(values ...string) *CounterVecChild {
	if len(values) != len(c.labels) {
		panic(fmt.Sprintf("metrics: CounterVec %s expects %d labels, got %d", c.name, len(c.labels), len(values)))
	}
	key := labelKey(values)

	c.mu.RLock()
	v, ok := c.values[key]
	c.mu.RUnlock()
	if ok {
		return &CounterVecChild{ref: v}
	}

	c.mu.Lock()
	if v, ok = c.values[key]; !ok {
		var zero int64
		v = &zero
		c.values[key] = v
		c.keys[key] = append([]string(nil), values...)
	}
	c.mu.Unlock()
	return &CounterVecChild{ref: v}
}

// CounterVecChild is a handle to a single label combination of a CounterVec.
type CounterVecChild struct{ ref *int64 }

func (c *CounterVecChild) Inc()         { atomic.AddInt64(c.ref, 1) }
func (c *CounterVecChild) Add(n int64)  { atomic.AddInt64(c.ref, n) }
func (c *CounterVecChild) Value() int64 { return atomic.LoadInt64(c.ref) }

func (c *CounterVec) collect() string {
	c.mu.RLock()
	defer c.mu.RUnlock()

	if len(c.values) == 0 {
		return ""
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "# HELP %s %s\n# TYPE %s counter\n", c.name, c.help, c.name)

	keys := make([]string, 0, len(c.values))
	for k := range c.values {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Fprintf(&sb, "%s%s %d\n",
			c.name, renderLabels(c.labels, c.keys[k]), atomic.LoadInt64(c.values[k]))
	}
	return sb.String()
}

// ── GaugeVec ─────────────────────────────────────────────────────────────────

// GaugeVec is a gauge that supports labels.
type GaugeVec struct {
	name   string
	help   string
	labels []string
	mu     sync.RWMutex
	values map[string]*gaugeRef
	keys   map[string][]string
}

type gaugeRef struct {
	mu sync.Mutex
	v  float64
}

// NewGaugeVec creates a labelled gauge and registers it on r.
func (r *Registry) NewGaugeVec(name, help string, labelNames []string) *GaugeVec {
	g := &GaugeVec{
		name:   name,
		help:   help,
		labels: append([]string(nil), labelNames...),
		values: make(map[string]*gaugeRef),
		keys:   make(map[string][]string),
	}
	r.RegisterCollector(g.collect)
	return g
}

// WithLabelValues returns the gauge handle for the given label tuple.
func (g *GaugeVec) WithLabelValues(values ...string) *GaugeVecChild {
	if len(values) != len(g.labels) {
		panic(fmt.Sprintf("metrics: GaugeVec %s expects %d labels, got %d", g.name, len(g.labels), len(values)))
	}
	key := labelKey(values)

	g.mu.RLock()
	r, ok := g.values[key]
	g.mu.RUnlock()
	if ok {
		return &GaugeVecChild{ref: r}
	}

	g.mu.Lock()
	if r, ok = g.values[key]; !ok {
		r = &gaugeRef{}
		g.values[key] = r
		g.keys[key] = append([]string(nil), values...)
	}
	g.mu.Unlock()
	return &GaugeVecChild{ref: r}
}

// GaugeVecChild is a handle to a single label combination of a GaugeVec.
type GaugeVecChild struct{ ref *gaugeRef }

func (c *GaugeVecChild) Set(v float64) {
	c.ref.mu.Lock()
	c.ref.v = v
	c.ref.mu.Unlock()
}
func (c *GaugeVecChild) Inc()         { c.Add(1) }
func (c *GaugeVecChild) Dec()         { c.Add(-1) }
func (c *GaugeVecChild) Add(v float64) {
	c.ref.mu.Lock()
	c.ref.v += v
	c.ref.mu.Unlock()
}
func (c *GaugeVecChild) Value() float64 {
	c.ref.mu.Lock()
	defer c.ref.mu.Unlock()
	return c.ref.v
}

func (g *GaugeVec) collect() string {
	g.mu.RLock()
	defer g.mu.RUnlock()

	if len(g.values) == 0 {
		return ""
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "# HELP %s %s\n# TYPE %s gauge\n", g.name, g.help, g.name)

	keys := make([]string, 0, len(g.values))
	for k := range g.values {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		ref := g.values[k]
		ref.mu.Lock()
		v := ref.v
		ref.mu.Unlock()
		fmt.Fprintf(&sb, "%s%s %g\n",
			g.name, renderLabels(g.labels, g.keys[k]), v)
	}
	return sb.String()
}

// ── HistogramVec ─────────────────────────────────────────────────────────────

// HistogramVec is a histogram that supports labels.
type HistogramVec struct {
	name    string
	help    string
	labels  []string
	buckets []float64
	mu      sync.RWMutex
	series  map[string]*histSeries
	keys    map[string][]string
}

type histSeries struct {
	bucketCounts []int64 // atomic, parallel to buckets slice
	count        int64   // atomic
	sumMu        sync.Mutex
	sum          float64
}

// NewHistogramVec creates a labelled histogram and registers it on r.
// Pass nil for buckets to use DefaultBuckets.
func (r *Registry) NewHistogramVec(name, help string, labelNames []string, buckets []float64) *HistogramVec {
	if len(buckets) == 0 {
		buckets = DefaultBuckets
	}
	h := &HistogramVec{
		name:    name,
		help:    help,
		labels:  append([]string(nil), labelNames...),
		buckets: append([]float64(nil), buckets...),
		series:  make(map[string]*histSeries),
		keys:    make(map[string][]string),
	}
	r.RegisterCollector(h.collect)
	return h
}

// WithLabelValues returns the histogram handle for the given label tuple.
func (h *HistogramVec) WithLabelValues(values ...string) *HistogramVecChild {
	if len(values) != len(h.labels) {
		panic(fmt.Sprintf("metrics: HistogramVec %s expects %d labels, got %d", h.name, len(h.labels), len(values)))
	}
	key := labelKey(values)

	h.mu.RLock()
	s, ok := h.series[key]
	h.mu.RUnlock()
	if ok {
		return &HistogramVecChild{ref: s, buckets: h.buckets}
	}

	h.mu.Lock()
	if s, ok = h.series[key]; !ok {
		s = &histSeries{bucketCounts: make([]int64, len(h.buckets))}
		h.series[key] = s
		h.keys[key] = append([]string(nil), values...)
	}
	h.mu.Unlock()
	return &HistogramVecChild{ref: s, buckets: h.buckets}
}

// HistogramVecChild is a handle to a single label combination of a
// HistogramVec.
type HistogramVecChild struct {
	ref     *histSeries
	buckets []float64
}

// Observe records one observation in the series.
func (c *HistogramVecChild) Observe(v float64) {
	atomic.AddInt64(&c.ref.count, 1)
	c.ref.sumMu.Lock()
	c.ref.sum += v
	c.ref.sumMu.Unlock()
	for i, upper := range c.buckets {
		if v <= upper {
			atomic.AddInt64(&c.ref.bucketCounts[i], 1)
		}
	}
}

func (h *HistogramVec) collect() string {
	h.mu.RLock()
	defer h.mu.RUnlock()

	if len(h.series) == 0 {
		return ""
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "# HELP %s %s\n# TYPE %s histogram\n", h.name, h.help, h.name)

	keys := make([]string, 0, len(h.series))
	for k := range h.series {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	for _, k := range keys {
		s := h.series[k]
		labelVals := h.keys[k]

		// Each bucket already stores count of observations with value <= upper,
		// which is the cumulative form Prometheus expects. Emit directly without
		// re-summing (re-summing would multi-count observations across buckets).
		for i, upper := range h.buckets {
			cnt := atomic.LoadInt64(&s.bucketCounts[i])
			leLabels := append(append([]string(nil), labelVals...), fmt.Sprintf("%g", upper))
			leNames := append(append([]string(nil), h.labels...), "le")
			fmt.Fprintf(&sb, "%s_bucket%s %d\n", h.name,
				renderLabels(leNames, leLabels), cnt)
		}
		// +Inf bucket.
		infLabels := append(append([]string(nil), labelVals...), "+Inf")
		infNames := append(append([]string(nil), h.labels...), "le")
		total := atomic.LoadInt64(&s.count)
		fmt.Fprintf(&sb, "%s_bucket%s %d\n", h.name,
			renderLabels(infNames, infLabels), total)

		s.sumMu.Lock()
		sum := s.sum
		s.sumMu.Unlock()

		fmt.Fprintf(&sb, "%s_sum%s %g\n", h.name, renderLabels(h.labels, labelVals), sum)
		fmt.Fprintf(&sb, "%s_count%s %d\n", h.name, renderLabels(h.labels, labelVals), total)
	}
	return sb.String()
}
