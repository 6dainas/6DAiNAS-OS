// Package v1 — GET /v1/system/runtime-observability: observability stack V2 (v2.0.0 Sprint.27)
//
// Aggregates distributed tracing, replay latency, hydration profiling,
// WebSocket latency, mutation audit counters, and anomaly metrics into a
// single structured response.
//
// Response shape:
//
//	{
//	  "tracing": { "active_traces": 4, "avg_latency_ms": 12 },
//	  "replay": { "queue_depth": 0, "last_duration_ms": 3, "missing_events": 0 },
//	  "websocket": { "active_connections": 4, "p99_latency_ms": 45 },
//	  "hydration": { "avg_ms": 8, "stale_rejections": 2 },
//	  "mutations": { "total": 1284, "rejected_stale": 12 },
//	  "anomalies": { "duplicate_events": 0, "gap_events": 3 },
//	  "kernel": { "generation": 7, "services": { ... } },
//	  "sampled_at_ms": 1746637200000
//	}
package v1

import (
	"net/http"
	"sync/atomic"
	"time"

	"github.com/labstack/echo/v4"
)

// ObservabilityMetrics is the global registry for V2 observability counters.
// Each subsystem writes its metrics here; the endpoint reads from it.
var ObservabilityMetrics = &observabilitySnapshot{}

type observabilitySnapshot struct {
	// Tracing
	ActiveTraces    atomic.Int64
	TotalSpans      atomic.Int64
	AvgLatencyMs    atomic.Int64

	// Replay
	ReplayQueueDepth    atomic.Int64
	ReplayLastDurMs     atomic.Int64
	ReplayMissingEvents atomic.Int64

	// WebSocket
	WSConnections  atomic.Int64
	WSP99LatencyMs atomic.Int64

	// Hydration
	HydrationAvgMs     atomic.Int64
	StaleRejections    atomic.Int64

	// Mutations
	MutationTotal      atomic.Int64
	MutationRejected   atomic.Int64

	// Anomalies
	DuplicateEvents atomic.Int64
	GapEvents       atomic.Int64

	// Kernel generation (set by kernel OnLifecycle)
	KernelGeneration atomic.Uint64
}

// GetRuntimeObservability handles GET /v1/system/runtime-observability.
func GetRuntimeObservability(c echo.Context) error {
	m := ObservabilityMetrics

	type tracingSection struct {
		ActiveTraces int64 `json:"active_traces"`
		TotalSpans   int64 `json:"total_spans"`
		AvgLatencyMs int64 `json:"avg_latency_ms"`
	}
	type replaySection struct {
		QueueDepth     int64 `json:"queue_depth"`
		LastDurationMs int64 `json:"last_duration_ms"`
		MissingEvents  int64 `json:"missing_events"`
	}
	type wsSection struct {
		ActiveConnections int64 `json:"active_connections"`
		P99LatencyMs      int64 `json:"p99_latency_ms"`
	}
	type hydrationSection struct {
		AvgMs          int64 `json:"avg_ms"`
		StaleRejections int64 `json:"stale_rejections"`
	}
	type mutationSection struct {
		Total         int64 `json:"total"`
		RejectedStale int64 `json:"rejected_stale"`
	}
	type anomalySection struct {
		DuplicateEvents int64 `json:"duplicate_events"`
		GapEvents       int64 `json:"gap_events"`
	}
	type kernelSection struct {
		Generation uint64 `json:"generation"`
	}
	type response struct {
		Tracing    tracingSection   `json:"tracing"`
		Replay     replaySection    `json:"replay"`
		WebSocket  wsSection        `json:"websocket"`
		Hydration  hydrationSection `json:"hydration"`
		Mutations  mutationSection  `json:"mutations"`
		Anomalies  anomalySection   `json:"anomalies"`
		Kernel     kernelSection    `json:"kernel"`
		SampledAt  int64            `json:"sampled_at_ms"`
	}

	return c.JSON(http.StatusOK, response{
		Tracing: tracingSection{
			ActiveTraces: m.ActiveTraces.Load(),
			TotalSpans:   m.TotalSpans.Load(),
			AvgLatencyMs: m.AvgLatencyMs.Load(),
		},
		Replay: replaySection{
			QueueDepth:     m.ReplayQueueDepth.Load(),
			LastDurationMs: m.ReplayLastDurMs.Load(),
			MissingEvents:  m.ReplayMissingEvents.Load(),
		},
		WebSocket: wsSection{
			ActiveConnections: m.WSConnections.Load(),
			P99LatencyMs:      m.WSP99LatencyMs.Load(),
		},
		Hydration: hydrationSection{
			AvgMs:          m.HydrationAvgMs.Load(),
			StaleRejections: m.StaleRejections.Load(),
		},
		Mutations: mutationSection{
			Total:         m.MutationTotal.Load(),
			RejectedStale: m.MutationRejected.Load(),
		},
		Anomalies: anomalySection{
			DuplicateEvents: m.DuplicateEvents.Load(),
			GapEvents:       m.GapEvents.Load(),
		},
		Kernel: kernelSection{
			Generation: m.KernelGeneration.Load(),
		},
		SampledAt: time.Now().UnixMilli(),
	})
}
