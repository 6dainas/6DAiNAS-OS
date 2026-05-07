// Package v1 — GET /v1/system/runtime/live: real-time runtime observability (v1.6.0 Sprint.26)
//
// Returns a single JSON document describing the current runtime state of the
// 6DAiNAS-OS platform — event bus queue depth, WebSocket subscribers, replay
// cursor, dedup cache size, and rclone health — without requiring a full
// deep-health probe.
//
// Response shape:
//
//	{
//	  "event_bus": {
//	    "queue_depth": 12,
//	    "dispatched_total": 48291,
//	    "duplicate_events_rejected": 0,
//	    "dedup_cache_size": 1204,
//	    "replay_queue_depth": 0,
//	    "replay_last_duration_ms": 3
//	  },
//	  "websocket": {
//	    "active_subscribers": 4,
//	    "stale_removed_total": 1
//	  },
//	  "storage": {
//	    "rclone": "healthy"
//	  },
//	  "sampled_at_ms": 1746637200000
//	}
package v1

import (
	"net/http"
	"time"

	"github.com/iampmpksamy/6dainas-os/services/main/pkg/rclone"
	"github.com/labstack/echo/v4"
)

// RuntimeLiveMetrics is populated by the services that hold the live counters.
// Handlers write to this singleton; the live endpoint reads from it.
var RuntimeLiveMetrics = &runtimeLiveSnapshot{}

type runtimeLiveSnapshot struct {
	// Event bus
	QueueDepth               int   `json:"-"`
	DispatchedTotal          int64 `json:"-"`
	DuplicateEventsRejected  int64 `json:"-"`
	DedupCacheSize           int64 `json:"-"`
	ReplayQueueDepth         int64 `json:"-"`
	ReplayLastDurationMs     int64 `json:"-"`
	// WebSocket
	ActiveSubscribers   int64 `json:"-"`
	StaleRemovedTotal   int64 `json:"-"`
}

// GetRuntimeLive handles GET /v1/system/runtime/live.
func GetRuntimeLive(c echo.Context) error {
	snap := RuntimeLiveMetrics
	rcloneState := rclone.GlobalHealth.State().String()

	type eventBusSection struct {
		QueueDepth              int   `json:"queue_depth"`
		DispatchedTotal         int64 `json:"dispatched_total"`
		DuplicateEventsRejected int64 `json:"duplicate_events_rejected"`
		DedupCacheSize          int64 `json:"dedup_cache_size"`
		ReplayQueueDepth        int64 `json:"replay_queue_depth"`
		ReplayLastDurationMs    int64 `json:"replay_last_duration_ms"`
	}

	type wsSection struct {
		ActiveSubscribers int64 `json:"active_subscribers"`
		StaleRemovedTotal int64 `json:"stale_removed_total"`
	}

	type storageSection struct {
		Rclone string `json:"rclone"`
	}

	type response struct {
		EventBus    eventBusSection `json:"event_bus"`
		WebSocket   wsSection       `json:"websocket"`
		Storage     storageSection  `json:"storage"`
		SampledAtMs int64           `json:"sampled_at_ms"`
	}

	return c.JSON(http.StatusOK, response{
		EventBus: eventBusSection{
			QueueDepth:              snap.QueueDepth,
			DispatchedTotal:         snap.DispatchedTotal,
			DuplicateEventsRejected: snap.DuplicateEventsRejected,
			DedupCacheSize:          snap.DedupCacheSize,
			ReplayQueueDepth:        snap.ReplayQueueDepth,
			ReplayLastDurationMs:    snap.ReplayLastDurationMs,
		},
		WebSocket: wsSection{
			ActiveSubscribers: snap.ActiveSubscribers,
			StaleRemovedTotal: snap.StaleRemovedTotal,
		},
		Storage: storageSection{
			Rclone: rcloneState,
		},
		SampledAtMs: time.Now().UnixMilli(),
	})
}
