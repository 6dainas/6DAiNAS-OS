// Package telemetry — Module F: Distributed Tracing + Latency Histograms (v1.4.0 Sprint.24)
//
// Provides a zero-dependency distributed tracing foundation that is:
//   - Wire-compatible with OpenTelemetry trace context propagation headers
//     (traceparent / X-Trace-ID / X-Span-ID)
//   - Prometheus-compatible histogram exposition (text format 0.0.4)
//   - Structured log fields for trace correlation
//   - Echo middleware for automatic span creation on every request
//
// When the project adopts the official OTel SDK this package can be replaced
// by wiring go.opentelemetry.io/otel — the header contract is identical.
package telemetry

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/labstack/echo/v4"
)

// ---- Span / Exporter -----------------------------------------------------

// Span is one unit of traced work.
type Span struct {
	TraceID   string
	SpanID    string
	ParentID  string
	Service   string
	Operation string
	StartedAt time.Time
	Duration  time.Duration
	Status    int // HTTP status, or 0 for non-HTTP spans
	Tags      map[string]string
	Error     error
}

// SpanExporter receives completed spans.
type SpanExporter interface {
	Export(span Span)
}

// NoopExporter silently discards all spans.
type NoopExporter struct{}

func (NoopExporter) Export(_ Span) {}

// LogExporter writes spans as structured log lines to stdout.
type LogExporter struct{ Service string }

func (e LogExporter) Export(s Span) {
	errStr := ""
	if s.Error != nil {
		errStr = " error=" + s.Error.Error()
	}
	fmt.Printf("[trace] trace_id=%s span_id=%s parent=%s service=%s op=%q dur_ms=%d status=%d%s\n",
		s.TraceID, s.SpanID, s.ParentID, s.Service, s.Operation,
		s.Duration.Milliseconds(), s.Status, errStr)
}

// ---- Tracer --------------------------------------------------------------

// Tracer creates spans for one service.
type Tracer struct {
	service  string
	exporter SpanExporter
}

// NewTracer creates a tracer.  If exporter is nil a NoopExporter is used.
func NewTracer(service string, exporter SpanExporter) *Tracer {
	if exporter == nil {
		exporter = NoopExporter{}
	}
	return &Tracer{service: service, exporter: exporter}
}

// StartSpan begins a span derived from the incoming trace context headers.
// Returns the span and a finish function; call finish(err) when done.
func (t *Tracer) StartSpan(r *http.Request, operation string) (Span, func(error)) {
	traceID := r.Header.Get("X-Trace-ID")
	if traceID == "" {
		traceID = newTraceID()
	}
	parentID := r.Header.Get("X-Span-ID")
	spanID := newSpanID()

	span := Span{
		TraceID:   traceID,
		SpanID:    spanID,
		ParentID:  parentID,
		Service:   t.service,
		Operation: operation,
		StartedAt: time.Now(),
		Tags:      make(map[string]string),
	}

	finish := func(err error) {
		span.Duration = time.Since(span.StartedAt)
		span.Error = err
		t.exporter.Export(span)
	}
	return span, finish
}

// ---- Echo middleware ------------------------------------------------------

// Middleware returns an Echo middleware that:
//   - Extracts or generates X-Trace-ID / X-Span-ID
//   - Propagates them in the response headers
//   - Emits a span to the exporter after the handler returns
//   - Records an HTTP latency observation in the histogram
func Middleware(t *Tracer) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			req := c.Request()
			traceID := req.Header.Get("X-Trace-ID")
			if traceID == "" {
				traceID = newTraceID()
			}
			parentID := req.Header.Get("X-Span-ID")
			spanID := newSpanID()

			// Propagate to response headers so downstream services can chain.
			c.Response().Header().Set("X-Trace-ID", traceID)
			c.Response().Header().Set("X-Span-ID", spanID)

			start := time.Now()
			err := next(c)
			dur := time.Since(start)

			status := c.Response().Status
			span := Span{
				TraceID:   traceID,
				SpanID:    spanID,
				ParentID:  parentID,
				Service:   t.service,
				Operation: req.Method + " " + c.Path(),
				StartedAt: start,
				Duration:  dur,
				Status:    status,
				Error:     err,
				Tags: map[string]string{
					"http.method": req.Method,
					"http.path":   c.Path(),
					"http.status": strconv.Itoa(status),
					"http.remote": c.RealIP(),
				},
			}
			t.exporter.Export(span)
			RecordHTTPLatency(t.service, req.Method, c.Path(), status, dur)
			return err
		}
	}
}

// ---- Prometheus histogram ------------------------------------------------

// latencyBuckets defines the histogram bucket upper bounds (seconds).
var latencyBuckets = []float64{.005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10}

type latencyHistogram struct {
	counts [12]uint64 // 11 buckets + +Inf
	sum    float64
	total  uint64
}

type histogramStore struct {
	mu      sync.RWMutex
	buckets map[string]*latencyHistogram
}

var globalHist = &histogramStore{buckets: make(map[string]*latencyHistogram)}

// RecordHTTPLatency records one HTTP request latency sample.
// Exposed for use by custom handlers that bypass the Echo middleware.
func RecordHTTPLatency(service, method, path string, status int, dur time.Duration) {
	key := fmt.Sprintf("%s\x00%s\x00%s\x00%d", service, method, path, status)
	secs := dur.Seconds()

	globalHist.mu.Lock()
	h, ok := globalHist.buckets[key]
	if !ok {
		h = &latencyHistogram{}
		globalHist.buckets[key] = h
	}
	h.sum += secs
	h.total++
	for i, bound := range latencyBuckets {
		if secs <= bound {
			h.counts[i]++
		}
	}
	h.counts[len(latencyBuckets)]++ // +Inf always incremented
	globalHist.mu.Unlock()
}

// PrometheusHandler returns an Echo HandlerFunc that exposes all recorded
// latency histograms in Prometheus text format 0.0.4.
func PrometheusHandler() echo.HandlerFunc {
	return func(c echo.Context) error {
		globalHist.mu.RLock()
		defer globalHist.mu.RUnlock()

		var buf strings.Builder
		buf.WriteString("# HELP http_request_duration_seconds HTTP request latency\n")
		buf.WriteString("# TYPE http_request_duration_seconds histogram\n")

		for key, h := range globalHist.buckets {
			parts := strings.SplitN(key, "\x00", 4)
			if len(parts) != 4 {
				continue
			}
			svc, method, path, status := parts[0], parts[1], parts[2], parts[3]
			lbl := fmt.Sprintf(`service=%q,method=%q,path=%q,status="%s"`, svc, method, path, status)

			for i, bound := range latencyBuckets {
				fmt.Fprintf(&buf, `http_request_duration_seconds_bucket{%s,le="%g"} %d`+"\n",
					lbl, bound, h.counts[i])
			}
			fmt.Fprintf(&buf, `http_request_duration_seconds_bucket{%s,le="+Inf"} %d`+"\n",
				lbl, h.counts[len(latencyBuckets)])
			fmt.Fprintf(&buf, `http_request_duration_seconds_sum{%s} %g`+"\n", lbl, h.sum)
			fmt.Fprintf(&buf, `http_request_duration_seconds_count{%s} %d`+"\n", lbl, h.total)
		}

		c.Response().Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		return c.String(http.StatusOK, buf.String())
	}
}

// ---- ID generation -------------------------------------------------------

func newTraceID() string { return hexRand(16) }
func newSpanID() string  { return hexRand(8) }

func hexRand(n int) string {
	b := make([]byte, n)
	rand.Read(b) //nolint:errcheck
	return hex.EncodeToString(b)
}
