// Module D: Native Storage Runtime Monitor (v1.4.0 Sprint.24)
//
// A background goroutine that:
//   - Samples disk usage every 10 minutes via gopsutil
//   - Maintains a 24-hour ring of snapshots (144 entries @ 10 min)
//   - Fires registered callbacks when usage crosses StorageThreshold (80%)
//   - Reads /proc/mdstat to detect RAID degradation
//   - Exposes GET /v1/system/storage-monitor (no auth — internal health)
package v1

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/labstack/echo/v4"
	"github.com/shirou/gopsutil/v3/disk"
)

// StorageThreshold is the disk usage percentage that triggers an alert callback.
const StorageThreshold = 80.0

// storageSnapshot captures disk state at one point in time.
type storageSnapshot struct {
	At          time.Time `json:"at"`
	TotalBytes  uint64    `json:"total_bytes"`
	UsedBytes   uint64    `json:"used_bytes"`
	FreeBytes   uint64    `json:"free_bytes"`
	UsedPercent float64   `json:"used_pct"`
	Health      string    `json:"health"`   // healthy | warning | critical | unknown
	RAIDStatus  string    `json:"raid"`     // none | active | degraded | unavailable
}

// StorageMonitor is a background storage observer.
type StorageMonitor struct {
	mu       sync.RWMutex
	ring     []storageSnapshot // fixed-size ring (144 entries = 24 h @ 10 min)
	ringHead int
	ringFull bool
	latest   *storageSnapshot
	interval time.Duration
	alerts   []func(storageSnapshot)
}

// global singleton — started once in service main.
var globalStorageMonitor = &StorageMonitor{
	interval: 10 * time.Minute,
	ring:     make([]storageSnapshot, 144),
}

// GetStorageMonitor returns the process-scoped singleton.
func GetStorageMonitor() *StorageMonitor { return globalStorageMonitor }

// OnAlert registers a callback that fires when disk usage exceeds StorageThreshold.
func (m *StorageMonitor) OnAlert(fn func(storageSnapshot)) {
	m.mu.Lock()
	m.alerts = append(m.alerts, fn)
	m.mu.Unlock()
}

// Run starts the monitoring loop.  Call once at service startup:
//
//	go GetStorageMonitor().Run(ctx)
func (m *StorageMonitor) Run(ctx context.Context) {
	m.poll() // immediate first sample
	ticker := time.NewTicker(m.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			m.poll()
		}
	}
}

func (m *StorageMonitor) poll() {
	snap := m.sample()

	m.mu.Lock()
	m.ring[m.ringHead] = snap
	m.ringHead = (m.ringHead + 1) % len(m.ring)
	if m.ringHead == 0 {
		m.ringFull = true
	}
	m.latest = &snap
	cbs := make([]func(storageSnapshot), len(m.alerts))
	copy(cbs, m.alerts)
	m.mu.Unlock()

	if snap.UsedPercent > StorageThreshold {
		for _, cb := range cbs {
			cb(snap)
		}
	}
}

func (m *StorageMonitor) sample() storageSnapshot {
	snap := storageSnapshot{At: time.Now().UTC(), Health: "unknown", RAIDStatus: "unavailable"}

	usage, err := disk.Usage("/")
	if err == nil && usage != nil {
		snap.TotalBytes = usage.Total
		snap.UsedBytes = usage.Used
		snap.FreeBytes = usage.Free
		snap.UsedPercent = usage.UsedPercent
		switch {
		case snap.UsedPercent > 95:
			snap.Health = "critical"
		case snap.UsedPercent > StorageThreshold:
			snap.Health = "warning"
		default:
			snap.Health = "healthy"
		}
	}

	snap.RAIDStatus = sampleRAIDStatus()
	return snap
}

// sampleRAIDStatus reads /proc/mdstat and returns a summary string.
func sampleRAIDStatus() string {
	data, err := os.ReadFile("/proc/mdstat")
	if err != nil {
		return "unavailable"
	}
	content := string(data)
	if strings.Contains(content, "Personalities : \n") && strings.Contains(content, "unused devices: <none>") {
		return "none"
	}
	if strings.Contains(content, "_") { // underscore in bitmap = degraded drive
		return "degraded"
	}
	if strings.Contains(content, "md") {
		return "active"
	}
	return "none"
}

// Latest returns the most recent snapshot, or nil if no sample taken yet.
func (m *StorageMonitor) Latest() *storageSnapshot {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.latest == nil {
		return nil
	}
	cp := *m.latest
	return &cp
}

// History returns the last n snapshots in chronological order.
// n is clamped to [1, 144].
func (m *StorageMonitor) History(n int) []storageSnapshot {
	if n <= 0 {
		n = 12
	}
	if n > len(m.ring) {
		n = len(m.ring)
	}

	m.mu.RLock()
	defer m.mu.RUnlock()

	count := m.ringHead
	if m.ringFull {
		count = len(m.ring)
	}
	if n > count {
		n = count
	}
	out := make([]storageSnapshot, n)
	for i := 0; i < n; i++ {
		idx := (m.ringHead - n + i + len(m.ring)) % len(m.ring)
		out[i] = m.ring[idx]
	}
	return out
}

// GetStorageMonitorHandler serves GET /v1/system/storage-monitor.
func GetStorageMonitorHandler(c echo.Context) error {
	mon := GetStorageMonitor()
	latest := mon.Latest()
	history := mon.History(12) // last 2 h

	var latestData interface{}
	if latest != nil {
		latestData = latest
	}

	return c.JSON(http.StatusOK, map[string]interface{}{
		"success": 0,
		"message": "ok",
		"data": map[string]interface{}{
			"latest":            latestData,
			"history_2h":        history,
			"threshold_pct":     StorageThreshold,
			"monitor_interval":  fmt.Sprintf("%.0fm", globalStorageMonitor.interval.Minutes()),
			"ring_capacity":     len(globalStorageMonitor.ring),
		},
	})
}
