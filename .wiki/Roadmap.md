# Roadmap

---

## v2.1 — Interface & Observability (Sprint.28–30)

**Theme:** Polish and production monitoring integrations.

### Frontend
- [ ] Full Vue 3 migration — replace all Options API components with Composition API
- [ ] Pinia store migration (replaces Vuex)
- [ ] Mobile-responsive redesign pass (better touch targets, swipe gestures)
- [ ] Dark/light theme toggle persisted to backend

### Observability
- [ ] OpenTelemetry SDK adoption — replace custom `otel.go` with `go.opentelemetry.io/otel`
- [ ] Prometheus remote write to Grafana Cloud / self-hosted Grafana
- [ ] Alertmanager webhook integration (Slack, Discord, WhatsApp)
- [ ] AI Telemetry: anomaly history dashboard (last 7 days)

### Storage
- [ ] Btrfs snapshot integration (list, create, restore via btrfs-tools)
- [ ] S3-compatible endpoint for apps (MinIO integration)
- [ ] Disk SMART monitoring (smartmontools via StorageGraph)

### Security
- [ ] LDAP / Active Directory authentication provider
- [ ] API key management (machine-to-machine auth)
- [ ] 2FA (TOTP — Google Authenticator compatible)

---

## v2.2 — App Ecosystem (Sprint.31–33)

**Theme:** Expand the app management experience.

- [ ] Federated AppStore with full Ed25519 verification in production (apps.6dainas.cloud live)
- [ ] One-click app updates with progress tracking via job-engine
- [ ] App health monitoring (per-container CPU/mem/net in dashboard)
- [ ] Compose v2 support (multi-container apps)
- [ ] App backup/restore (volume snapshots)
- [ ] Community app submissions via GitHub PR to manifest

---

## v3.0 — Cluster Mode (Sprint.34+)

**Theme:** Multi-node distributed NAS. The cluster stubs wired in v2.0 become real.

### Cluster Coordination
- [ ] Raft consensus implementation in `ConsensusAuthority`
  - Leader election
  - Log replication
  - Quorum enforcement (requires ≥ 3 nodes for full HA)
- [ ] Gossip peer discovery in `PeerRegistry`
  - mDNS / SSDP for LAN discovery
  - Static peer list for remote clusters

### Distributed Event Propagation
- [ ] `Federation.PropagateEvent` over gRPC (replacing the no-op stub)
- [ ] Multi-node message-bus federation (events replicated across nodes)
- [ ] Per-node event cursor synchronisation

### Distributed Storage
- [ ] Multi-node StorageGraph federation (topology merged from all peers)
- [ ] Cross-node mergerfs pool management
- [ ] Distributed job scheduling (round-robin + affinity policies)

### High Availability
- [ ] Active-active gateway with shared load balancing
- [ ] Automatic failover when leader node goes down
- [ ] Read-only follower mode for degraded nodes
- [ ] Rolling upgrade across cluster nodes (one at a time, health-gated)

### Cluster UI
- [ ] Node map view (topology, health per node)
- [ ] Cross-node storage pool management
- [ ] Unified log aggregation

---

## Long-Term Vision

6DAiNAS-OS aims to be the **Linux of NAS operating systems** — open, composable, and powerful enough to run from a Raspberry Pi to a rack of servers.

```
v1.x → Stable, self-healing single-node NAS (✅ Done)
v2.x → Runtime-coordinated platform with full observability (✅ v2.0 done)
v3.x → Multi-node cluster with raft consensus (planned)
v4.x → Cloud-hybrid: local + cloud storage unified (vision)
```

**The bet:** Local-first, privacy-preserving, self-hosted infrastructure is the future. Cloud costs are rising. Data sovereignty is a growing concern. 6DAiNAS-OS is built for that world.

---

## Contributing to the Roadmap

If you're interested in contributing to any roadmap item:

1. Open an issue on GitHub
2. Join the WhatsApp Dev Community
3. Fork → implement → submit PR with tests passing (`tests/runtime-lab/run_all.sh`)

All roadmap items have architectural stubs or design notes in `docs/ENTERPRISE_ARCHITECTURE.md`.
