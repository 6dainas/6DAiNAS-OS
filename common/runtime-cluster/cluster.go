// Package runtimecluster — Cluster Foundation: quorum-ready architecture hooks (v2.0.0 Sprint.27)
//
// Prepares 6DAiNAS-OS for future distributed runtime clustering WITHOUT implementing
// full clustering. Key design principles:
//
//   - Every node has a stable, globally unique identity (machine-ID based)
//   - Event IDs embed a node prefix for cluster-safe uniqueness
//   - Health broadcasts carry NodeID for future federation merging
//   - All APIs are cluster-forward (accept NodeID in request context)
//   - Quorum hooks are registered but not enforced until v3.0
//
// Usage:
//
//	node := runtimecluster.LocalNode()
//	// node.ID is stable across reboots
//	// node.Region, node.Role are set from /etc/6dainas/node.conf
package runtimecluster

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/iampmpksamy/6dainas-os/common/utils/logger"
	"go.uber.org/zap"
)

// NodeRole describes how the node participates in a future cluster.
type NodeRole string

const (
	RoleStandalone NodeRole = "standalone" // current: single-node
	RoleLeader     NodeRole = "leader"     // future: raft leader
	RoleFollower   NodeRole = "follower"   // future: raft follower
	RoleCandidate  NodeRole = "candidate"  // future: raft election
)

// NodeInfo describes this runtime node.
type NodeInfo struct {
	ID        string   // stable UUID derived from /etc/machine-id
	Hostname  string
	Region    string   // optional; from node config
	Role      NodeRole // defaults to standalone until cluster is formed
	StartedAt int64    // unix-ms
	Version   string   // platform version
}

var (
	once      sync.Once
	localNode *NodeInfo
)

// LocalNode returns the stable identity for this runtime node.
// The ID is derived from /etc/machine-id (SHA-256 prefix → 16 hex chars).
func LocalNode() *NodeInfo {
	once.Do(func() {
		id := deriveNodeID()
		hostname, _ := os.Hostname()
		localNode = &NodeInfo{
			ID:        id,
			Hostname:  hostname,
			Region:    os.Getenv("DAINAS_REGION"),
			Role:      RoleStandalone,
			StartedAt: time.Now().UnixMilli(),
			Version:   os.Getenv("DAINAS_VERSION"),
		}
		logger.Info("cluster: node identity initialised",
			zap.String("node_id", id),
			zap.String("hostname", hostname),
			zap.String("role", string(RoleStandalone)),
		)
	})
	return localNode
}

func deriveNodeID() string {
	data, err := os.ReadFile("/etc/machine-id")
	if err != nil || len(strings.TrimSpace(string(data))) == 0 {
		// Fallback: hostname-based ID (less stable but usable).
		hostname, _ := os.Hostname()
		data = []byte(hostname)
	}
	h := sha256.Sum256([]byte(strings.TrimSpace(string(data))))
	return hex.EncodeToString(h[:8]) // 16-char hex node ID
}

// ClusterSafeEventID generates an event ID that embeds the node prefix,
// making it globally unique across a future multi-node cluster.
// Format: <node_id_8>-<timestamp_13hex>-<nano_8hex>
func ClusterSafeEventID(nodeID string) string {
	prefix := nodeID
	if len(prefix) > 8 {
		prefix = prefix[:8]
	}
	return fmt.Sprintf("%s-%013x-%08x", prefix, time.Now().UnixMilli(), time.Now().UnixNano()&0xFFFFFFFF)
}

// PeerRegistry is the future distributed peer registry (stub for v2.0).
// In standalone mode, only the local node is registered.
// In cluster mode (v3.0+), peers self-register via gossip.
type PeerRegistry struct {
	mu    sync.RWMutex
	peers map[string]*NodeInfo

	// Quorum hooks (no-op in standalone)
	quorumSize  atomic.Int32
	hasQuorum   atomic.Bool
}

// NewPeerRegistry creates a standalone peer registry containing only the local node.
func NewPeerRegistry() *PeerRegistry {
	r := &PeerRegistry{
		peers: make(map[string]*NodeInfo),
	}
	node := LocalNode()
	r.peers[node.ID] = node
	r.quorumSize.Store(1)
	r.hasQuorum.Store(true) // standalone always has quorum
	return r
}

// Peers returns all known nodes.
func (r *PeerRegistry) Peers() []*NodeInfo {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]*NodeInfo, 0, len(r.peers))
	for _, p := range r.peers {
		out = append(out, p)
	}
	return out
}

// HasQuorum returns true when enough peers are known for consensus.
// In standalone mode this is always true.
func (r *PeerRegistry) HasQuorum() bool { return r.hasQuorum.Load() }

// RegisterPeer adds a remote node (used in future cluster gossip).
func (r *PeerRegistry) RegisterPeer(node *NodeInfo) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.peers[node.ID] = node
	logger.Info("cluster: peer registered", zap.String("node_id", node.ID), zap.String("hostname", node.Hostname))
}

// RemovePeer removes a peer (used when a node fails or leaves).
func (r *PeerRegistry) RemovePeer(nodeID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.peers, nodeID)
}

// Federation is a stub for future cross-node event propagation (v3.0+).
// In v2.0, it simply logs federation hooks without forwarding.
type Federation struct {
	local *NodeInfo
}

// NewFederation creates a Federation stub for the local node.
func NewFederation() *Federation {
	return &Federation{local: LocalNode()}
}

// PropagateEvent is called when an event should be forwarded to remote nodes.
// In standalone mode this is a no-op. In cluster mode (v3.0+) it will
// send the event to all peers via gRPC or NATS.
func (f *Federation) PropagateEvent(eventType string, payload []byte) {
	logger.Info("cluster: federation hook (standalone — not forwarded)",
		zap.String("event_type", eventType),
		zap.Int("payload_bytes", len(payload)),
	)
}
