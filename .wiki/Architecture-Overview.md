# Architecture Overview

> **Version:** v2.0.0 | **Sprints:** 27 | **Services:** 7

---

## System Architecture

```
┌─────────────────────────────────────────────────────────────────────────┐
│                         6DAiNAS-OS v2.0.0                               │
│                                                                         │
│  ┌────────────────────────────────────────────────────────────────┐    │
│  │                     FRONTEND (Vue 2.7 / Vue 3)                 │    │
│  │  useRuntime composable ←─────── GET /v1/system/runtime-obs.   │    │
│  │  useWebSocket composable ←────── WS /v1/message-bus/subscribe │    │
│  │  useEventStream composable ←──── WS (per-source, seq dedup)   │    │
│  │  Vuex store (MERGE_HARDWARE_INFO with _seq stale guard)        │    │
│  └───────────────────────────┬────────────────────────────────────┘    │
│                              │ HTTP / WebSocket                         │
│  ┌───────────────────────────▼────────────────────────────────────┐    │
│  │                 GATEWAY (port 80 / 8080)                        │    │
│  │  Echo reverse proxy · Static SPA · Caddy TLS · CSP headers     │    │
│  └──────┬────────┬────────┬────────┬────────┬────────┬────────────┘    │
│         │        │        │        │        │        │                  │
│    main  │  msg-bus│  user  │ app-mgmt│ storage│ job-eng│              │
│   :8080  │  :8082  │  :8081 │  :8083  │  :8084 │  :8085 │              │
│         │        │        │        │        │        │                  │
│  ┌──────▼────────▼────────▼────────▼────────▼────────▼────────────┐   │
│  │                      RUNTIME KERNEL                              │   │
│  │   Booting → Ready → Degraded → Unhealthy → Quarantined          │   │
│  │   IsolationDomains: Core | Storage | App | AI                   │   │
│  │   Topological startup order · KernelGeneration counter          │   │
│  └──────────────────────────┬───────────────────────────────────────┘  │
│                             │                                            │
│  ┌──────────────────────────┼───────────────────────────────────────┐  │
│  │                    PLATFORM LAYER                                  │  │
│  │                                                                    │  │
│  │  ┌──────────────┐  ┌──────────────┐  ┌──────────────────────┐   │  │
│  │  │ Event Engine  │  │  Consensus   │  │   Storage Graph      │   │  │
│  │  │     V3        │  │  Authority   │  │  (udev real-time)    │   │  │
│  │  │ 6 SQLite tabs │  │ per-key vers │  │ device add/remove    │   │  │
│  │  │ ACK replay    │  │ stale reject │  │ mount state tracking │   │  │
│  │  │ dead-letter   │  │ conflict ev  │  │ mergerfs + rclone    │   │  │
│  │  └──────┬───────┘  └──────┬───────┘  └──────────────────────┘   │  │
│  │         │                 │                                        │  │
│  │  ┌──────▼─────────────────▼────────────────────────────────────┐ │  │
│  │  │              SQLite Survival Engine                           │ │  │
│  │  │  ApplyWAL · WriteQueue · CheckIntegrity · Snapshot · Chkpt  │ │  │
│  │  └───────────────────────────────────────────────────────────── ┘ │  │
│  │                                                                    │  │
│  │  ┌────────────┐  ┌───────────────┐  ┌───────────────────────┐   │  │
│  │  │  Cluster   │  │   RBAC V3     │  │   AI Telemetry        │   │  │
│  │  │ Foundation │  │ PolicyRule    │  │ EMA + z-score         │   │  │
│  │  │ machine-id │  │ AuditSink     │  │ 5 anomaly kinds       │   │  │
│  │  │ PeerReg    │  │ wildcard      │  │ AnomalySink callbacks │   │  │
│  │  └────────────┘  └───────────────┘  └───────────────────────┘   │  │
│  └────────────────────────────────────────────────────────────────────┘  │
└─────────────────────────────────────────────────────────────────────────┘
```

---

## Service Map

### 1. Gateway (`services/gateway/`) — Port 80 / 8080

The **ingress layer** for all traffic. Responsibilities:
- Reverse-proxy all service APIs
- Serve the Vue SPA (`/usr/share/6dainas/www`)
- Health and readiness probes (`/health`, `/ready`, `/ping`)
- Rate limiting, CSP headers, X-Request-ID propagation
- Optional Caddy integration for TLS termination

**Key implementation:** Echo framework with custom middleware chain. Gateway starts first in systemd `Wants=` dependency order; all other services wait for it.

---

### 2. Main Service (`services/main/`) — Port 8080

The **system API hub**. Owns:
- Storage monitoring (ring buffer, RAID, gopsutil)
- Storage Runtime Graph (udev → StorageGraph)
- Rclone self-healing daemon (3-strike circuit breaker)
- OTA trigger and status endpoints
- Observability V2 endpoint
- Network status, app store proxy, node identity
- Deep health (10-domain, HTTP 200/206/503)

---

### 3. Message Bus (`services/message-bus/`) — Port 8082

The **event backbone**. Owns:
- WebSocket event fan-out (subscribe, publish, heartbeat)
- Event Engine V3 (6-table durable SQLite store)
- DedupCache (10-min sliding window, 100k-event storm tested)
- OwnershipRegistry (idempotent reconnect)
- PriorityDispatcher (CRITICAL / NORMAL / BACKGROUND)
- ACK replay and cursor persistence

---

### 4. User Service (`services/user-service/`) — Port 8081

**Auth and identity**. Owns:
- JWT generation and cookie auth
- bcrypt password hashing
- User init (first-time setup), register, login
- Onboarding flow (Google Form integration)
- RBAC role assignment

---

### 5. App Management (`services/app-management/`) — Port 8083

**Container lifecycle**. Owns:
- Docker container list, install, update, uninstall
- App store catalogue (local + Cloudflare Worker)
- Docker daemon health probe (unix socket)
- Job delegation to job-engine

---

### 6. Local Storage (`services/local-storage/`) — Port 8084

**Disk and filesystem APIs**. Owns:
- Block device enumeration (lsblk tree)
- Partition details, RAID status (/proc/mdstat)
- Storage statistics (df, exclude list)
- Event type registration for disk events

---

### 7. Job Engine (`services/job-engine/`) — Port 8085

**Async job queue**. Owns:
- SQLite-backed persistent job store
- 4-worker pool with cooperative cancellation
- 8 job types: app.install/update/uninstall, docker.pull, ota.update, storage.scan, backup.restore, storage.mount
- Crash recovery (running → pending on restart)
- REST API: GET/POST /v1/jobs, cancel, logs

---

## Data Flow: WebSocket Event

```
1. System event occurs (e.g., disk plugged in)
2. StorageGraph.Update() called with new StorageNode
3. GraphEvent emitted to registered handlers
4. Handler calls message-bus Publish(event)
5. Publish() stamps UUID = NewEventID() if empty
6. DedupCache.IsDuplicate() gate — if seen in 10min, drop
7. PriorityDispatcher.Submit(PriorityCritical, event)
8. Dispatcher fan-out → all active subscribers' channels
9. EventEngineV3.Append() persists event to SQLite
10. WebSocket sends JSON frame to browser
11. useEventStream composable receives event
12. Sequence high-water mark check — stale? drop
13. Vuex MERGE_HARDWARE_INFO — _seq guard
14. Vue reactive update → UI re-renders
```

---

## Go Module Structure

```
go.work (root workspace)
├── common/go.mod             → github.com/iampmpksamy/6dainas-os/common
│   ├── runtime-kernel/       → package runtimekernel
│   ├── runtime-consensus/    → package runtimeconsensus
│   ├── runtime-db/           → package runtimedb  (driver-agnostic)
│   ├── runtime-cluster/      → package runtimecluster
│   ├── runtime-security/     → package runtimesecurity
│   └── utils/...
├── services/gateway/go.mod
├── services/main/go.mod
├── services/message-bus/go.mod  (imports glebarez/sqlite)
├── services/user-service/go.mod
├── services/app-management/go.mod
├── services/local-storage/go.mod
└── services/job-engine/go.mod
```

**Critical design:** `common/go.mod` has **no SQLite driver import**. The `runtime-db` package is driver-agnostic — it accepts `*sql.DB` from the caller. This keeps the common module pure Go with zero CGO dependencies. Each service imports its chosen driver independently.

---

## Deployment Architecture

```
Raspberry Pi / x86 Server / ARM Board
├── systemd
│   ├── 6dainas-gateway.service     (Wants: network.target)
│   ├── 6dainas-main.service        (After: gateway)
│   ├── 6dainas-message-bus.service (After: gateway)
│   ├── 6dainas-user-service.service
│   ├── 6dainas-app-management.service
│   ├── 6dainas-local-storage.service
│   └── 6dainas-job-engine.service
│
├── /usr/bin/6dainas-*              (static ELF binaries)
├── /usr/share/6dainas/www/         (Vue SPA)
├── /etc/6dainas/                   (config files)
├── /var/lib/6dainas/               (SQLite databases, state)
│   └── db/
│       ├── message-bus-offsets.db  (ACK replay cursors)
│       └── event-engine-v3.db      (durable event store)
└── /var/log/6dainas/               (structured logs)
```

All services run under a dedicated `6dainas` system user with hardened systemd sandboxing:
- `ProtectSystem=strict`
- `PrivateTmp=true`
- `NoNewPrivileges=true`
- `SystemCallFilter=@system-service`
- `MemoryMax=512M`, `CPUQuota=80%`
