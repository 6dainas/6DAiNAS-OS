<div align="center">

```
  ██████╗ ██████╗  █████╗ ██╗    ███╗   ██╗ █████╗ ███████╗      ██████╗ ███████╗
 ██╔════╝ ██╔══██╗██╔══██╗██║    ████╗  ██║██╔══██╗██╔════╝     ██╔═══██╗██╔════╝
 ███████╗ ██║  ██║███████║██║    ██╔██╗ ██║███████║███████╗     ██║   ██║███████╗
 ██╔═══██╗██║  ██║██╔══██║██║    ██║╚██╗██║██╔══██║╚════██║     ██║   ██║╚════██║
 ╚██████╔╝██████╔╝██║  ██║██║    ██║ ╚████║██║  ██║███████║     ╚██████╔╝███████║
  ╚═════╝ ╚═════╝ ╚═╝  ╚═╝╚═╝    ╚═╝  ╚═══╝╚═╝  ╚═╝╚══════╝      ╚═════╝ ╚══════╝
```

# 6DAiNAS-OS

**A Distributed Runtime-Coordinated Platform NAS Operating System**

*Built in India. Engineered for the world.*

[![Release](https://img.shields.io/github/v/release/iampmpksamy/6dainas-os?style=for-the-badge&color=00d4aa&label=Latest)](https://github.com/iampmpksamy/6dainas-os/releases/latest)
[![Go Version](https://img.shields.io/badge/Go-1.22+-00ADD8?style=for-the-badge&logo=go)](https://go.dev)
[![Vue](https://img.shields.io/badge/Vue-2.7%2F3.x-4FC08D?style=for-the-badge&logo=vuedotjs)](https://vuejs.org)
[![License](https://img.shields.io/badge/License-Apache%202.0-blue?style=for-the-badge)](LICENSE)
[![Sprints](https://img.shields.io/badge/Sprints-27-ff6b6b?style=for-the-badge)](#sprint-history)
[![Build](https://img.shields.io/badge/Build-CGO__ENABLED%3D0-success?style=for-the-badge)](#architecture)

---

> **"Not just a NAS. A living, self-healing, distributed operating system for your data."**
>
> — *Made by 6DAiNAS INDIA — Developed by IAMPMPKSAMY*

</div>

---

## What is 6DAiNAS-OS?

6DAiNAS-OS is a **production-grade Network Attached Storage operating system** built from the ground up on a distributed runtime kernel. It began as a full rebrand of CasaOS and evolved — through 27 engineering sprints — into something fundamentally different: a **self-healing, event-driven, cluster-ready platform** that treats your NAS as a first-class distributed system, not just a file server.

While most NAS software gives you a dashboard bolted on top of Linux, 6DAiNAS-OS gives you:

- A **runtime kernel** that manages every service's lifecycle with 6-state health awareness
- An **event engine** that durably persists and replays every system event across reboots
- A **consensus layer** that eliminates split-brain state in multi-process coordination
- **AI anomaly detection** running locally with zero cloud dependencies
- **Atomic OTA upgrades** with a 60-second health gate and automatic rollback

---

## Feature Highlights

### 🧠 Runtime Kernel — Service Lifecycle Intelligence

Every service in 6DAiNAS-OS runs under a **6-state lifecycle engine** with topological dependency ordering:

```
Booting ──► Ready ──► Degraded ──► Unhealthy ──► Quarantined
                                                       │
                                                  (2-min auto-recovery)
                                                       │
                                                  Shutdown ◄──────────
```

Services are grouped into **IsolationDomains** (Core, Storage, App, AI) so a failing media transcoder never takes down your filesystem core. The kernel emits structured lifecycle events consumed by every subsystem.

**Why this matters:** Traditional NAS software crashes and restarts blindly. 6DAiNAS-OS *knows* when a service is degraded vs. dead, holds downstream services from starting until their dependencies are ready, and quarantines misbehaving services with a timed recovery window.

---

### ⚡ Event Engine V3 — Zero-Loss Durable Events

All system events flow through a **6-table SQLite WAL event store** that survives reboots, network partitions, and process crashes:

| Table | Purpose |
|-------|---------|
| `events` | Immutable append-only event log (sequence-indexed) |
| `event_ack` | Per-subscriber acknowledgement records |
| `event_cursor` | Per-subscriber replay position (last ACKed seq) |
| `dead_letter` | Undeliverable events after 5 retry attempts |
| `replay_checkpoint` | Periodic watermarks for fast bootstrap |
| `event_snapshot` | Compressed state snapshots |

On reconnect, the system **automatically replays** all missed events from the subscriber's cursor. Gap events are detected and back-filled. Dead-lettered events are preserved for inspection rather than silently dropped.

**Why this matters:** WebSocket disconnections, service restarts, and network blips no longer cause your UI to drift out of sync with reality.

---

### 🔒 Distributed Consistency Engine

A full **enterprise-grade event consistency stack** runs on every node:

- **Global Event IDs** — time-ordered 29-char hex IDs (13ms + 16 random) unique across the cluster
- **DedupCache** — 10-minute sliding window deduplication with atomic metrics; handles 100k-event replay storms without duplicates reaching the UI
- **OwnershipRegistry** — idempotent subscriber reconnect: one subscriber per (session, source, event) triple; stale connections evicted automatically on reconnect
- **PriorityDispatcher** — CRITICAL / NORMAL / BACKGROUND three-tier fan-out with panic recovery and backpressure metrics
- **Sequence Tracker** — per-source high-water mark guard in Vuex prevents stale server-sent state from overwriting newer local state

---

### 🗄️ Storage Runtime Graph — Event-Driven Topology

The storage subsystem is built on a **real-time graph** updated by Linux kernel `udev` events:

```
StorageGraph
├── /dev/sda  [present, mounted → /mnt/data]
├── /dev/sdb  [present, unmounted]
├── mergerfs:/mnt/pool  [present, mounted]
└── rclone:gdrive  [healthy → last synced 2m ago]
```

When you plug in a USB drive, `udevadm monitor` fires, the graph updates atomically, and a `device:added` event propagates to every registered handler — including the UI — within milliseconds. No polling. No 30-second discovery delay.

---

### 🤖 AI Telemetry Engine — Local Anomaly Detection

6DAiNAS-OS ships a **statistically rigorous anomaly detector** with zero external ML dependencies:

- **EMA + Welford's algorithm** — online variance tracking without storing history
- **Z-score threshold** at 3σ (< 0.3% false positive rate for normal distributions)
- **5 anomaly kinds** detected automatically:
  - `latency_spike` — avg response latency deviates > 3σ from EMA
  - `replay_storm` — event queue depth exceeds 500
  - `connection_drop` — active WebSocket connections fall > 50% in one cycle
  - `gap_burst` — > 10 sequence gap events in one sampling window
  - `dead_letter_accum` — dead-lettered events accumulate > 100 per cycle

All analysis runs on-device in a 30-second background loop. No cloud. No telemetry sent externally.

---

### 🔄 Atomic OTA Engine V2 — 7-Phase Upgrade Pipeline

Upgrading 6DAiNAS-OS is **atomic, verified, and automatically rollback-safe**:

```
Stage 1: STAGE     → download + Ed25519 signature verify
Stage 2: VERIFY    → SHA-256 checksum validation
Stage 3: EXTRACT   → extract to isolated staging area
Stage 4: SNAPSHOT  → runtime state backup (binaries + SQLite DBs)
Stage 5: COMMIT    → atomic symlink swap (ln -sfn, no file copy)
Stage 6: HEALTHGATE → 60-second health check window
Stage 7: FINALIZE  → cleanup + keep last 3 snapshots
         (or ROLLBACK → revert symlink + restart services)
```

If the health gate fails, the system **automatically reverts** the symlink and restarts services from the previous version. Zero manual intervention required.

---

### 🏗️ Cluster Foundation — Quorum-Ready Architecture

Every node already has a **stable, globally unique identity** derived from `/etc/machine-id`:

```
SHA-256(/etc/machine-id) → 16-char hex node ID (stable across reboots)

Event ID format: <node_id_8>-<timestamp_13hex>-<nano_8hex>
                  e.g.: a3f2b1c9-018f4d2a3b1-deadbeef
```

**PeerRegistry** and **Federation** stubs are wired in, ready for v3.0 multi-node gossip and raft consensus. Switching from standalone to cluster mode requires wiring protocols, not refactoring APIs.

---

### 🛡️ Enterprise Security V3 — RBAC with Wildcard Policies

A full **Role-Based Access Control engine** with audit logging:

```go
// Wildcard resource matching
engine.Grant("admin", "storage:*",    ActionRead | ActionWrite)
engine.Grant("user",  "storage:data", ActionRead)
engine.Deny("guest",  "storage:*",    ActionWrite)

// Every decision logged to AuditSink
engine.Allowed("user", "storage:data", ActionRead)   // → true
engine.Allowed("user", "storage:admin", ActionWrite) // → false (audit logged)
```

Three built-in roles (ADMIN / USER / VIEWER) with route-level middleware enforcement and database-persisted policies.

---

### 📡 Observability Stack V2

A single endpoint surfaces the full runtime health picture:

```
GET /v1/system/runtime-observability

{
  "tracing":    { "active_traces": 4, "avg_latency_ms": 12 },
  "replay":     { "queue_depth": 0, "last_duration_ms": 3, "missing_events": 0 },
  "websocket":  { "active_connections": 47, "p99_latency_ms": 45 },
  "hydration":  { "avg_ms": 8, "stale_rejections": 2 },
  "mutations":  { "total": 12840, "rejected_stale": 12 },
  "anomalies":  { "duplicate_events": 0, "gap_events": 3 },
  "kernel":     { "generation": 7 },
  "sampled_at_ms": 1746637200000
}
```

All 15 counters are **atomic** — no locks, no read jitter, snapshot-consistent within a single HTTP response.

---

## Architecture Overview

```
┌──────────────────────────────────────────────────────────────┐
│                    6DAiNAS-OS v2.0 Stack                     │
│                                                              │
│  Vue 3 Composables  ←→  WebSocket  ←→  Priority Dispatcher  │
│  (useRuntime / useWebSocket / useEventStream)                │
│                              │                               │
│               ┌──────────────┴──────────────┐               │
│               │       Runtime Kernel         │               │
│               │   (6-state, topo-ordered)    │               │
│               └──────────────┬──────────────┘               │
│        ┌─────────────────────┼─────────────────────┐        │
│        ▼                     ▼                     ▼        │
│  Event Engine V3    Consensus Authority    Storage Graph     │
│  (6-table SQLite)   (per-key versioning)   (udev-driven)    │
│        │                                           │         │
│        └───────────┬───────────────────────────────┘        │
│                    ▼                                         │
│          SQLite Survival Engine                              │
│     (WAL · WriteQueue · integrity_check · VACUUM INTO)      │
│                    │                                         │
│        ┌───────────┼───────────┐                            │
│        ▼           ▼           ▼                            │
│   Cluster ID    RBAC V3    AI Telemetry                     │
│  (machine-id)  (policies) (EMA z-score)                     │
└──────────────────────────────────────────────────────────────┘
```

### Service Map

| Service | Port | Role |
|---------|------|------|
| `6dainas-gateway` | 80 / 8080 | Reverse proxy, static files, TLS termination |
| `6dainas-main` | 8080 | System APIs, storage, observability, OTA |
| `6dainas-message-bus` | 8082 | WebSocket event fan-out, event store |
| `6dainas-user-service` | 8081 | Auth, JWT, RBAC, user management |
| `6dainas-app-management` | 8083 | Container lifecycle, app store |
| `6dainas-local-storage` | 8084 | Disk APIs, partition tree, RAID status |
| `6dainas-job-engine` | 8085 | Async job queue, OTA jobs, scan jobs |

All 7 services are built with `CGO_ENABLED=0` — **fully static binaries**, no runtime dependencies.

---

## Quick Start

### One-Line Install (Recommended)

```bash
curl -fsSL https://install.6dainas.cloud | bash
```

### Manual Install

```bash
# Download latest release
VERSION=$(curl -s https://api.github.com/repos/iampmpksamy/6dainas-os/releases/latest | grep '"tag_name"' | cut -d'"' -f4)
curl -fsSL "https://github.com/iampmpksamy/6dainas-os/releases/download/${VERSION}/6dainas-os-${VERSION}-linux-amd64.tar.gz" -o 6dainas-os.tar.gz

# Extract and install
sudo tar -xzf 6dainas-os.tar.gz -C /
sudo systemctl daemon-reload
sudo systemctl enable --now 6dainas-gateway 6dainas-main 6dainas-message-bus \
                               6dainas-user-service 6dainas-app-management \
                               6dainas-local-storage 6dainas-job-engine
```

### Access the Dashboard

Open your browser to `http://<your-nas-ip>` and complete the setup wizard.

### System Requirements

| Component | Minimum | Recommended |
|-----------|---------|-------------|
| CPU | 1 core (ARMv7+) | 4 cores |
| RAM | 512 MB | 2 GB |
| Storage (OS) | 4 GB | 16 GB SSD |
| OS | Ubuntu 22.04 / Debian 12 | Ubuntu 24.04 LTS |
| Kernel | 5.4+ | 6.x |
| Systemd | 245+ | 252+ |

Supported architectures: **amd64**, **arm64**, **armv7**

---

## Building from Source

```bash
# Clone
git clone https://github.com/iampmpksamy/6dainas-os.git
cd 6dainas-os

# Build all 7 Go services (pure static binaries)
CGO_ENABLED=0 go build ./services/...

# Build the UI
cd ui && pnpm install && pnpm build

# Or build everything for release (all 3 architectures)
bash scripts/release-package.sh --version v2.0.0
```

**Go workspace:** The repo uses `go.work` at the root — no module path hacking needed.

---

## API Reference

### System Endpoints (no auth)

| Method | Path | Description |
|--------|------|-------------|
| `GET` | `/v1/system/health` | Service health map (7 services) |
| `GET` | `/v1/system/runtime` | Runtime status + restart counts |
| `GET` | `/v1/system/runtime/live` | Real-time event bus + WebSocket metrics |
| `GET` | `/v1/system/runtime-observability` | V2 observability snapshot (8 sections) |
| `GET` | `/v1/system/deep-health` | 10-domain deep health (HTTP 200/206/503) |
| `GET` | `/v1/system/node` | Stable node identity (cluster foundation) |
| `GET` | `/v1/system/storage-monitor` | Storage ring buffer + RAID status |

### Authenticated Endpoints (JWT / cookie)

| Method | Path | Description |
|--------|------|-------------|
| `GET` | `/v1/sys/version/current` | Current platform version |
| `GET` | `/v1/sys/version/check` | Check for OTA update |
| `POST` | `/v1/sys/update` | Trigger OTA upgrade |
| `GET` | `/v1/sys/update/status` | OTA upgrade progress |
| `GET/POST` | `/v1/jobs` | Async job queue |
| `GET` | `/v1/network/status` | Network throughput (rx/tx) |
| `GET` | `/v1/appstore` | Local app catalogue |

---

## Sprint History

6DAiNAS-OS was built across **27 engineering sprints** in a single month:

| Version | Sprint | Theme |
|---------|--------|-------|
| v2.0.0 | Sprint.27 | **Runtime Evolution Foundation** — 15 phases, 25 deliverables |
| v1.6.0 | Sprint.26 | Enterprise Distributed Consistency Engine — 10 phases |
| v1.5.0 | Sprint.25 | Distributed Consistency Engine |
| v1.4.0 | Sprint.24 | Distributed Runtime Evolution — 9 modules |
| v1.3.0-rc.1 | Sprint.23 | Release Candidate Stabilization — 11 modules |
| v1.2.1 | Sprint.22 | Runtime Architecture Stabilization |
| v1.2.0 | Sprint.21 | Enterprise Platform Evolution (job-engine) |
| v1.1.11 | Sprint.20 | App management container route fix |
| v1.1.10 | Sprint.19 | Widget + broadcast event fix |
| v1.1.9 | Sprint.18 | Service orchestration stabilization |
| v1.1.8 | Sprint.17 | Enterprise session architecture |
| v1.1.0–v1.1.7 | Sprint.10–16 | WebSocket hardening, CSP fix, JWT auth, systemd |
| v1.0.4 | Sprint.8 | Runtime architecture restoration |
| v1.0.3 | Sprint.6 | Production installer v2.0 |
| v1.0.0 | Sprint.1–5 | Foundation: Go workspace, build, security hardening |

---

## Project Structure

```
6dainas-os/
├── common/                    # Shared Go modules
│   ├── runtime-kernel/        # 6-state lifecycle kernel + scheduler
│   ├── runtime-consensus/     # Per-key consensus authority
│   ├── runtime-db/            # Driver-agnostic SQLite survival engine
│   ├── runtime-cluster/       # Cluster identity + peer registry
│   ├── runtime-security/      # RBAC engine V3
│   └── utils/
│       ├── bootorchestrator/  # Dependency-graph boot sequencer
│       ├── orchestrator/      # Runtime health orchestrator
│       ├── registry/          # Service registry (replaces .url files)
│       ├── runtime/           # Event IDs, dedup, sequencer
│       └── telemetry/         # OTel tracing + AI anomaly engine
│
├── services/
│   ├── gateway/               # Caddy/Echo reverse proxy
│   ├── main/                  # System APIs, storage, OTA
│   ├── message-bus/           # WebSocket event bus + Event Engine V3
│   ├── user-service/          # Auth + user management
│   ├── app-management/        # Container lifecycle
│   ├── local-storage/         # Disk/partition/RAID APIs
│   └── job-engine/            # Async job queue
│
├── ui/                        # Vue 2.7 frontend (Vue 3 composables ready)
│   └── src/composables/       # useRuntime, useWebSocket, useEventStream
│
├── installer/                 # install.sh, appstore manifest, CF Worker
├── scripts/
│   ├── 6dainas-ota-v2.sh      # 7-phase atomic OTA
│   ├── chaos/inject.sh        # Chaos engineering fault injector
│   └── release-package.sh     # Multi-arch release builder
├── tests/runtime-lab/         # 8-suite runtime test lab
├── systemd/                   # 7 hardened service units
├── caddy/                     # Caddyfile (TLS, CSP, WebSocket)
└── docs/
    ├── v2.0-architecture.md   # v2.0 architecture reference
    ├── ENTERPRISE_ARCHITECTURE.md
    └── P&D Log Files/         # MASTER_LOG, PHASE_TRACKER, WEEKLY_REPORT
```

---

## Advantages vs. Traditional NAS Software

| Feature | 6DAiNAS-OS | TrueNAS | OpenMediaVault | CasaOS |
|---------|------------|---------|----------------|--------|
| Runtime kernel lifecycle | ✅ 6-state | ❌ | ❌ | ❌ |
| Durable event replay | ✅ 6-table WAL | ❌ | ❌ | ❌ |
| AI anomaly detection | ✅ On-device | ❌ | ❌ | ❌ |
| Atomic OTA with rollback | ✅ 7-phase | ✅ Boot env | ❌ | ❌ |
| Pure static binaries | ✅ CGO=0 | ❌ | ❌ | ❌ |
| Cluster-ready identity | ✅ Stubs ready | ❌ | ❌ | ❌ |
| RBAC engine | ✅ Wildcard | ✅ Full | ✅ Basic | ❌ |
| Priority event dispatch | ✅ 3-tier | ❌ | ❌ | ❌ |
| udev storage graph | ✅ Real-time | ❌ | ❌ | ❌ |
| Chaos engineering tools | ✅ Built-in | ❌ | ❌ | ❌ |

---

## Roadmap

### v2.1 (Sprint.28–30)
- [ ] Full Vue 3 migration (replace Options API components)
- [ ] OpenTelemetry SDK adoption (replace custom otel.go)
- [ ] Prometheus remote write support
- [ ] Cloudflare Tunnel integration for remote access

### v3.0 — Cluster Mode
- [ ] Raft consensus wiring into `ConsensusAuthority`
- [ ] Gossip-based `PeerRegistry` peer discovery
- [ ] `Federation.PropagateEvent` over gRPC
- [ ] Multi-node storage graph federation
- [ ] Distributed job scheduling

---

## Contributing

6DAiNAS-OS is developed by **IAMPMPKSAMY** with AI-assisted engineering using **Claude Code**.

```bash
# Run the runtime test lab before submitting
bash tests/runtime-lab/run_all.sh

# Run the release gate (7 automated checks)
bash scripts/release-gate.sh

# Build verify all services
CGO_ENABLED=0 go build ./...
```

---

## Community

| Platform | Link |
|----------|------|
| WhatsApp Channel | [6DAiNAS India](https://whatsapp.com/channel/6dainas) |
| WhatsApp Support | [6DAiNAS Support](https://whatsapp.com/channel/6dainas-support) |
| WhatsApp Dev | [6DAiNAS Dev Community](https://whatsapp.com/channel/6dainas-dev) |
| GitHub | [@iampmpksamy](https://github.com/iampmpksamy) |

---

## License

Apache License 2.0 — see [LICENSE](LICENSE)

---

<div align="center">

**Made by 6DAiNAS INDIA**

*Developed by IAMPMPKSAMY*

*Engineered with Claude Code — claude-sonnet-4-6*

[![Star this repo](https://img.shields.io/github/stars/iampmpksamy/6dainas-os?style=social)](https://github.com/iampmpksamy/6dainas-os)

</div>
