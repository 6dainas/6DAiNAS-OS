// Package storage — Storage Runtime Graph: event-driven storage topology (v2.0.0 Sprint.27)
//
// Replaces polling-only storage monitoring with an event-driven graph that tracks:
//   - Block devices and their partition trees
//   - Mount point state (mounted/unmounted/error)
//   - SMART health per device
//   - mergerfs pool membership
//   - rclone remote health
//   - IO throughput metrics
//
// The graph is updated via udev monitor (Linux kernel device events) and periodic
// reconciliation every 30s for drives that don't generate udev events.
package storage

import (
	"bufio"
	"context"
	"fmt"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/iampmpksamy/6dainas-os/common/utils/logger"
	"go.uber.org/zap"
)

// DeviceState represents the current health of a block device.
type DeviceState string

const (
	DevicePresent   DeviceState = "present"
	DeviceRemoved   DeviceState = "removed"
	DeviceFailed    DeviceState = "failed"
	DeviceDegraded  DeviceState = "degraded"
)

// MountState represents the state of a mount point.
type MountState string

const (
	MountMounted    MountState = "mounted"
	MountUnmounted  MountState = "unmounted"
	MountError      MountState = "error"
)

// StorageNode is a vertex in the storage graph (device, pool, or remote).
type StorageNode struct {
	ID          string       // e.g. "/dev/sda", "mergerfs:/mnt/pool", "rclone:gdrive"
	Type        string       // "disk" | "partition" | "pool" | "remote"
	State       DeviceState
	MountState  MountState
	MountPoint  string
	SizeBytes   uint64
	UsedBytes   uint64
	LastUpdated int64 // unix-ms
	Metadata    map[string]string
}

// GraphEvent is emitted when the storage topology changes.
type GraphEvent struct {
	Type    string // "device:added" | "device:removed" | "mount:changed" | "health:changed"
	NodeID  string
	Before  *StorageNode
	After   *StorageNode
	Timestamp int64
}

// GraphEventHandler receives storage graph events.
type GraphEventHandler func(GraphEvent)

// StorageGraph is the runtime storage topology engine.
// It is safe for concurrent use.
type StorageGraph struct {
	mu    sync.RWMutex
	nodes map[string]*StorageNode

	handlers []GraphEventHandler

	// Metrics
	totalEvents   atomic.Int64
	udevEventsSeen atomic.Int64
}

// NewStorageGraph creates an empty storage graph.
func NewStorageGraph() *StorageGraph {
	return &StorageGraph{
		nodes: make(map[string]*StorageNode),
	}
}

// OnEvent registers a handler for graph change events.
func (g *StorageGraph) OnEvent(fn GraphEventHandler) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.handlers = append(g.handlers, fn)
}

// Update upserts a node into the graph. If the node state changed, emits a GraphEvent.
func (g *StorageGraph) Update(node StorageNode) {
	node.LastUpdated = time.Now().UnixMilli()

	g.mu.Lock()
	before := g.nodes[node.ID]
	cp := node
	g.nodes[node.ID] = &cp
	handlers := g.handlers
	g.mu.Unlock()

	if stateChanged(before, &cp) {
		ev := GraphEvent{
			NodeID:    node.ID,
			Before:    before,
			After:     &cp,
			Timestamp: node.LastUpdated,
		}
		ev.Type = classifyChange(before, &cp)
		g.totalEvents.Add(1)
		for _, fn := range handlers {
			fn(ev)
		}
	}
}

// Remove marks a device as removed.
func (g *StorageGraph) Remove(nodeID string) {
	g.mu.Lock()
	node, ok := g.nodes[nodeID]
	g.mu.Unlock()

	if !ok {
		return
	}

	after := *node
	after.State = DeviceRemoved
	after.LastUpdated = time.Now().UnixMilli()

	g.mu.Lock()
	g.nodes[nodeID] = &after
	handlers := g.handlers
	g.mu.Unlock()

	for _, fn := range handlers {
		fn(GraphEvent{Type: "device:removed", NodeID: nodeID, Before: node, After: &after, Timestamp: after.LastUpdated})
	}
}

// Get returns the current state of a node (nil if not found).
func (g *StorageGraph) Get(nodeID string) *StorageNode {
	g.mu.RLock()
	defer g.mu.RUnlock()
	n := g.nodes[nodeID]
	if n == nil {
		return nil
	}
	cp := *n
	return &cp
}

// Snapshot returns all nodes as a slice.
func (g *StorageGraph) Snapshot() []StorageNode {
	g.mu.RLock()
	defer g.mu.RUnlock()
	out := make([]StorageNode, 0, len(g.nodes))
	for _, n := range g.nodes {
		out = append(out, *n)
	}
	return out
}

// StartUdevMonitor watches kernel device events via `udevadm monitor`.
// Graph events are emitted for each device change.
// Stops when ctx is cancelled.
func (g *StorageGraph) StartUdevMonitor(ctx context.Context) {
	go g.runUdevMonitor(ctx)
}

func (g *StorageGraph) runUdevMonitor(ctx context.Context) {
	for {
		if err := g.udevLoop(ctx); err != nil {
			if ctx.Err() != nil {
				return // clean shutdown
			}
			logger.Warn("storage: udev monitor restarting", zap.Error(err))
			select {
			case <-ctx.Done():
				return
			case <-time.After(5 * time.Second):
			}
		}
	}
}

func (g *StorageGraph) udevLoop(ctx context.Context) error {
	cmd := exec.CommandContext(ctx, "udevadm", "monitor", "--udev", "--subsystem-match=block")
	out, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("udev stdout: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("udev start: %w", err)
	}
	defer cmd.Wait() //nolint:errcheck

	scanner := bufio.NewScanner(out)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.Contains(line, "block") {
			g.udevEventsSeen.Add(1)
			g.handleUdevLine(line)
		}
	}
	return scanner.Err()
}

func (g *StorageGraph) handleUdevLine(line string) {
	// Parse "UDEV  [123.456] add      /devices/.../block/sda (block)"
	parts := strings.Fields(line)
	if len(parts) < 4 {
		return
	}
	action := parts[2] // "add", "remove", "change"
	devicePath := parts[3]

	// Normalise to /dev/<name>
	if idx := strings.LastIndex(devicePath, "/"); idx >= 0 {
		deviceName := devicePath[idx+1:]
		devPath := "/dev/" + deviceName

		switch action {
		case "add":
			g.Update(StorageNode{
				ID:    devPath,
				Type:  "disk",
				State: DevicePresent,
			})
			logger.Info("storage: device added", zap.String("dev", devPath))

		case "remove":
			g.Remove(devPath)
			logger.Info("storage: device removed", zap.String("dev", devPath))

		case "change":
			g.Update(StorageNode{
				ID:    devPath,
				Type:  "disk",
				State: DeviceDegraded,
			})
			logger.Info("storage: device change event", zap.String("dev", devPath))
		}
	}
}

func stateChanged(before, after *StorageNode) bool {
	if before == nil {
		return true
	}
	return before.State != after.State || before.MountState != after.MountState
}

func classifyChange(before, after *StorageNode) string {
	if before == nil {
		return "device:added"
	}
	if after.State == DeviceRemoved {
		return "device:removed"
	}
	if before.MountState != after.MountState {
		return "mount:changed"
	}
	return "health:changed"
}
