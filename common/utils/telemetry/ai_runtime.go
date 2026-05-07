// Package telemetry — AI Telemetry Engine: anomaly detection + pattern inference (v2.0.0 Sprint.27)
//
// Analyses runtime metric streams to detect anomalies without external ML dependencies.
// Uses exponential moving average (EMA) + z-score outlier detection.
//
// Anomaly types detected:
//   - Latency spike: avg_latency deviates > 3σ from EMA
//   - Replay storm: replay queue depth > 500 events
//   - Connection drop: active WebSocket connections drops > 50% in one cycle
//   - Gap burst: > 10 gap events in one sampling window
//   - Dead-letter accumulation: dead-lettered events increase > 100 per cycle
//
// Pattern engine runs every 30s and emits AnomalyEvent via registered sinks.
package telemetry

import (
	"fmt"
	"math"
	"sync"
	"sync/atomic"
	"time"

	"github.com/iampmpksamy/6dainas-os/common/utils/logger"
	"go.uber.org/zap"
)

const (
	emaAlpha        = 0.2  // EMA smoothing factor
	zScoreThreshold = 3.0  // standard deviations for outlier detection
	patternInterval = 30 * time.Second
)

// AnomalyKind categorises a detected anomaly.
type AnomalyKind string

const (
	AnomalyLatencySpike     AnomalyKind = "latency_spike"
	AnomalyReplayStorm      AnomalyKind = "replay_storm"
	AnomalyConnectionDrop   AnomalyKind = "connection_drop"
	AnomalyGapBurst         AnomalyKind = "gap_burst"
	AnomalyDeadLetterAccum  AnomalyKind = "dead_letter_accum"
)

// AnomalyEvent is emitted when an anomaly is detected.
type AnomalyEvent struct {
	Kind      AnomalyKind
	Value     float64
	Threshold float64
	Message   string
	DetectedAt int64 // unix-ms
}

// AnomalySink receives anomaly events.
type AnomalySink func(AnomalyEvent)

// AIRuntimeSnapshot is the input sample for one analysis cycle.
type AIRuntimeSnapshot struct {
	AvgLatencyMs       float64
	ReplayQueueDepth   float64
	WSConnections      float64
	GapEvents          float64
	DeadLetterTotal    float64
}

// AITelemetryEngine detects runtime anomalies using EMA + z-score.
type AITelemetryEngine struct {
	mu    sync.Mutex
	sinks []AnomalySink

	// EMA state per metric
	emaLatency      emaState
	emaDead         emaState
	prevConnections float64

	totalAnomalies atomic.Int64
}

type emaState struct {
	avg float64
	m2  float64 // variance accumulator (Welford's)
	n   int64
}

func (e *emaState) update(x float64) {
	if e.n == 0 {
		e.avg = x
		e.m2 = 0
	} else {
		// EMA for mean
		delta := x - e.avg
		e.avg = e.avg + emaAlpha*delta
		// Welford for variance
		e.m2 = (1-emaAlpha)*e.m2 + emaAlpha*delta*delta
	}
	e.n++
}

func (e *emaState) stddev() float64 {
	if e.n < 5 {
		return 0 // not enough samples
	}
	return math.Sqrt(e.m2)
}

func (e *emaState) zScore(x float64) float64 {
	sd := e.stddev()
	if sd == 0 {
		return 0
	}
	return math.Abs(x-e.avg) / sd
}

// NewAITelemetryEngine creates a ready-to-use anomaly detector.
func NewAITelemetryEngine() *AITelemetryEngine {
	return &AITelemetryEngine{}
}

// OnAnomaly registers a sink that receives every detected anomaly.
func (e *AITelemetryEngine) OnAnomaly(fn AnomalySink) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.sinks = append(e.sinks, fn)
}

// Analyse processes one snapshot and emits any detected anomalies.
func (e *AITelemetryEngine) Analyse(snap AIRuntimeSnapshot) {
	e.mu.Lock()
	defer e.mu.Unlock()

	now := time.Now().UnixMilli()

	// --- Latency spike ---
	e.emaLatency.update(snap.AvgLatencyMs)
	if z := e.emaLatency.zScore(snap.AvgLatencyMs); z > zScoreThreshold {
		e.emit(AnomalyEvent{
			Kind:       AnomalyLatencySpike,
			Value:      snap.AvgLatencyMs,
			Threshold:  e.emaLatency.avg + zScoreThreshold*e.emaLatency.stddev(),
			Message:    fmt.Sprintf("latency %.1fms is %.1fσ above EMA", snap.AvgLatencyMs, z),
			DetectedAt: now,
		})
	}

	// --- Replay storm ---
	if snap.ReplayQueueDepth > 500 {
		e.emit(AnomalyEvent{
			Kind:       AnomalyReplayStorm,
			Value:      snap.ReplayQueueDepth,
			Threshold:  500,
			Message:    fmt.Sprintf("replay queue depth %.0f exceeds storm threshold", snap.ReplayQueueDepth),
			DetectedAt: now,
		})
	}

	// --- Connection drop (>50% decrease) ---
	if e.prevConnections > 0 && snap.WSConnections < e.prevConnections*0.5 {
		e.emit(AnomalyEvent{
			Kind:       AnomalyConnectionDrop,
			Value:      snap.WSConnections,
			Threshold:  e.prevConnections * 0.5,
			Message:    fmt.Sprintf("WS connections dropped from %.0f to %.0f", e.prevConnections, snap.WSConnections),
			DetectedAt: now,
		})
	}
	e.prevConnections = snap.WSConnections

	// --- Gap burst ---
	if snap.GapEvents > 10 {
		e.emit(AnomalyEvent{
			Kind:       AnomalyGapBurst,
			Value:      snap.GapEvents,
			Threshold:  10,
			Message:    fmt.Sprintf("%.0f gap events detected in sampling window", snap.GapEvents),
			DetectedAt: now,
		})
	}

	// --- Dead-letter accumulation ---
	e.emaDead.update(snap.DeadLetterTotal)
	if e.emaDead.n > 1 {
		delta := snap.DeadLetterTotal - (e.emaDead.avg - emaAlpha*(snap.DeadLetterTotal-e.emaDead.avg))
		if delta > 100 {
			e.emit(AnomalyEvent{
				Kind:       AnomalyDeadLetterAccum,
				Value:      delta,
				Threshold:  100,
				Message:    fmt.Sprintf("%.0f dead-letter events accumulated this cycle", delta),
				DetectedAt: now,
			})
		}
	}
}

func (e *AITelemetryEngine) emit(ev AnomalyEvent) {
	e.totalAnomalies.Add(1)
	logger.Warn("ai_telemetry: anomaly detected",
		zap.String("kind", string(ev.Kind)),
		zap.Float64("value", ev.Value),
		zap.String("message", ev.Message),
	)
	for _, fn := range e.sinks {
		fn(ev)
	}
}

// TotalAnomalies returns the cumulative anomaly count since start.
func (e *AITelemetryEngine) TotalAnomalies() int64 {
	return e.totalAnomalies.Load()
}

// Start runs the analysis loop, polling the provided sampler every 30s until ctx is cancelled.
func (e *AITelemetryEngine) Start(sampler func() AIRuntimeSnapshot) func() {
	stop := make(chan struct{})
	go func() {
		ticker := time.NewTicker(patternInterval)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				e.Analyse(sampler())
			}
		}
	}()
	return func() { close(stop) }
}
