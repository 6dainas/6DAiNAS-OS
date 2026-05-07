# 6DAiNAS-OS — Enterprise Platform Architecture

> Version: 1.2.0  
> Date: 2026-05-07  
> Status: Approved Blueprint  
> Author: Principal Distributed Systems Architect

---

## 1. System Overview

6DAiNAS-OS transitions from a rebranded prototype into a fault-tolerant, observable,
cluster-ready NAS operating system. The architecture is designed around three axioms:

1. **No single service failure must freeze the UI.**
2. **Every async operation must be recoverable after restart.**
3. **The platform must remain observable at all times.**

---

## 2. Service Topology (v1.2.0)

```
                         ┌─────────────────────────────────────┐
                         │           6dainas-gateway            │
                         │    :80/:443 — reverse proxy + auth   │
                         │    /runtime/status aggregator        │
                         └──────────────┬──────────────────────┘
                                        │
           ┌────────────────────────────┼────────────────────────────┐
           │                            │                            │
    ┌──────▼──────┐            ┌────────▼───────┐           ┌───────▼──────┐
    │ 6dainas-main │            │ 6dainas-message│           │ 6dainas-user │
    │  (core API)  │            │      -bus      │           │   -service   │
    └──────┬───────┘            └────────┬───────┘           └──────────────┘
           │                            │ pub/sub
    ┌──────▼──────┐            ┌────────▼───────┐
    │  6dainas-   │            │ 6dainas-app-   │
    │  local-     │            │  management    │
    │  storage    │            └────────┬───────┘
    └─────────────┘                     │ docker socket
                                ┌───────▼────────┐
                                │  6dainas-job-  │
                                │    engine      │  ← NEW v1.2.0
                                └────────────────┘
```

---

## 3. Dependency Graph

```
STARTUP ORDER (dependency-resolved):

Level 0 (no deps):    6dainas-message-bus
Level 1 (needs mb):   6dainas-user-service, 6dainas-gateway
Level 2 (needs gw):   6dainas-main, 6dainas-local-storage
Level 3 (needs all):  6dainas-app-management, 6dainas-job-engine

SHUTDOWN ORDER: reverse of startup
```

### Dependency Matrix

| Service           | Needs Gateway | Needs Message Bus | Needs Docker | Needs Storage |
|-------------------|:-------------:|:-----------------:|:------------:|:-------------:|
| message-bus       | —             | —                 | —            | —             |
| user-service      | ✓             | ✓                 | —            | —             |
| gateway           | —             | ✓                 | —            | —             |
| main              | ✓             | ✓                 | —            | —             |
| local-storage     | ✓             | ✓                 | —            | —             |
| app-management    | ✓             | ✓                 | ✓            | —             |
| job-engine        | ✓             | ✓                 | ✓            | ✓             |

---

## 4. Runtime Orchestration (Phase 1)

### 4.1 Runtime Status Endpoint

`GET /v1/system/runtime` (services/main) returns:

```json
{
  "services": {
    "gateway":        { "alive": true,  "restart_count": 0, "degraded": false },
    "message-bus":    { "alive": true,  "restart_count": 1, "degraded": false },
    "user-service":   { "alive": true,  "restart_count": 0, "degraded": false },
    "main":           { "alive": true,  "restart_count": 0, "degraded": false },
    "local-storage":  { "alive": false, "restart_count": 3, "degraded": true  },
    "app-management": { "alive": true,  "restart_count": 0, "degraded": false },
    "job-engine":     { "alive": true,  "restart_count": 0, "degraded": false }
  },
  "overall_health": "degraded",
  "degraded_services": ["local-storage"],
  "uptime_seconds": 3600
}
```

### 4.2 Restart Backoff Strategy (systemd)

```ini
[Unit]
StartLimitIntervalSec=300
StartLimitBurst=5

[Service]
Restart=on-failure
RestartSec=5
RestartSteps=5           # Go 1.22+ / systemd 254+
RestartMaxDelaySec=60
```

Backoff sequence: 5s → 10s → 20s → 40s → 60s (capped)

### 4.3 Degraded Mode

When a non-critical service fails:
- Gateway continues routing to healthy services
- `/runtime/status` marks the service as degraded
- Frontend degrades gracefully (skeleton UI, not spinner)
- Message bus publishes `6dainas:service:degraded` event
- Recovery is automatic via systemd restart

Critical services (gateway failure = full outage): gateway only.
All others support degraded operation.

---

## 5. Event Bus V2 Architecture (Phase 2)

### 5.1 Current Limitations
- No ACK: events fire and forget
- No replay: missed events are lost
- No dead-letter: failed deliveries vanish
- No deduplication: duplicate events can corrupt state

### 5.2 V2 Design

```
Producer → [Dedup Filter] → [Event Ring Buffer (SQLite)] → [Fan-out]
                                                                │
                                        ┌───────────────────────┤
                                        │                       │
                                  [Subscriber A]         [Subscriber B]
                                  [ACK channel]          [ACK channel]
                                        │
                              [Dead-letter queue]  ← unACKed after 30s
```

### 5.3 Schema

```sql
CREATE TABLE events (
    id          TEXT PRIMARY KEY,
    source_id   TEXT NOT NULL,
    event_type  TEXT NOT NULL,
    payload     TEXT NOT NULL,         -- JSON
    seq         INTEGER NOT NULL,      -- monotonic, per source
    created_at  INTEGER NOT NULL,      -- Unix ms
    expires_at  INTEGER,               -- NULL = permanent
    checksum    TEXT NOT NULL          -- SHA256(source_id+event_type+payload)
);

CREATE TABLE event_acks (
    event_id        TEXT NOT NULL,
    subscriber_id   TEXT NOT NULL,
    acked_at        INTEGER NOT NULL,
    PRIMARY KEY (event_id, subscriber_id)
);

CREATE TABLE dead_letter (
    event_id        TEXT NOT NULL PRIMARY KEY,
    subscriber_id   TEXT NOT NULL,
    failure_reason  TEXT,
    failed_at       INTEGER NOT NULL,
    retry_count     INTEGER DEFAULT 0
);
```

### 5.4 Replay Protocol

```
Client connects → sends Last-Event-ID header
Server streams all events with seq > Last-Event-ID
Server catches up, switches to live streaming
```

---

## 6. Async Job System (Phase 3)

### 6.1 Service: 6dainas-job-engine

Port: dynamic (registered at gateway as `/v1/jobs`)

### 6.2 Job Model

```json
{
  "id": "uuid-v4",
  "type": "app.install | app.update | docker.pull | ota.update | storage.scan | backup.restore",
  "state": "pending | running | complete | failed | cancelled",
  "priority": 1,
  "payload": {},
  "progress": 0,
  "progress_detail": "Pulling image layer 3/8",
  "error": null,
  "retry_count": 0,
  "max_retries": 3,
  "created_at": "ISO8601",
  "started_at": null,
  "finished_at": null,
  "worker_id": null
}
```

### 6.3 Worker Pool

```
JobQueue (SQLite)
      │
   Dispatcher
      │
  ┌───┴───┐
Worker  Worker  Worker  Worker
  (1)     (2)     (3)     (4)
```

- 4 default workers (configurable)
- Each worker processes one job at a time
- Failed jobs → retry with exponential backoff
- Cancelled jobs → graceful stop signal

### 6.4 API

```
GET    /v1/jobs              list jobs (filter: state, type, limit)
POST   /v1/jobs              enqueue new job
GET    /v1/jobs/:id          get job status
DELETE /v1/jobs/:id/cancel   cancel running job
GET    /v1/jobs/:id/logs     stream job logs
```

---

## 7. Storage Orchestration (Phase 4)

### 7.1 Architecture

```
6dainas-local-storage (existing)
          │
    ┌─────▼──────┐
    │  Mount     │  ← atomic mount transactions
    │ Transaction│
    │  Engine    │
    └─────┬──────┘
          │
    ┌─────▼──────┐    ┌──────────────┐
    │ mergerfs   │    │ SMART Monitor │
    │ Validator  │    │ (background)  │
    └─────┬──────┘    └──────────────┘
          │
    ┌─────▼──────┐
    │  rclone    │
    │ Watchdog   │
    └────────────┘
```

### 7.2 Mount Transaction

1. Pre-flight: verify disk is healthy, not already mounted
2. Attempt mount
3. Verify mount point is readable
4. Commit: write mount record to SQLite
5. Rollback: if any step fails, unmount and restore prior state

### 7.3 SMART Monitoring

- Poll `smartctl -j` every 60s for each disk
- Alert if: reallocated sectors > 0, temperature > 55°C, hours > 40000
- Publish `6dainas:storage:smart_warning` event

---

## 8. Docker Orchestration (Phase 5)

### 8.1 Async Container Lifecycle

```
POST /v1/jobs  { type: "app.install", payload: { compose_yaml } }
      │
   job-engine picks up
      │
   Docker pull (streamed progress → job.progress)
      │
   Container create → start
      │
   Health check loop (30s)
      │
   Publish 6dainas:app:installed event
      │
   job state → complete
```

### 8.2 Container Health Watcher

- Goroutine per running container
- Poll `docker inspect` every 30s
- Restart unhealthy containers after 3 consecutive failures
- Publish `6dainas:container:unhealthy` event

### 8.3 Auto-Recovery

```go
type ContainerPolicy struct {
    MaxRestarts     int           // default: 3
    RestartWindow   time.Duration // default: 5m
    BackoffBase     time.Duration // default: 10s
    BackoffMax      time.Duration // default: 5m
}
```

---

## 9. Database Migration Engine (Phase 6)

### 9.1 Design

Each service that uses SQLite implements:

```go
type Migration struct {
    Version  int
    Name     string
    SQL      string    // raw SQL (simple migrations)
    Up       func(db *gorm.DB) error  // complex migrations
    Checksum string    // SHA256 of SQL/func source
}
```

### 9.2 Schema Table (per service DB)

```sql
CREATE TABLE schema_migrations (
    version     INTEGER PRIMARY KEY,
    name        TEXT NOT NULL,
    checksum    TEXT NOT NULL,
    applied_at  INTEGER NOT NULL,
    duration_ms INTEGER NOT NULL
);
```

### 9.3 Migration Flow

```
Start service
      │
  Acquire lock (advisory SQLite lock)
      │
  Read applied versions
      │
  For each unapplied migration (ordered by version):
      │
      ├─ Begin transaction
      ├─ Execute Up()
      ├─ Verify checksum matches
      ├─ Insert schema_migrations record
      └─ Commit (or rollback + fatal)
      │
  Release lock
  Continue startup
```

---

## 10. Observability Architecture (Phase 7)

### 10.1 Telemetry Stack

```
Service → [zap structured logger] → /var/log/6dainas/<service>.log
       → [Prometheus metrics]     → GET /metrics (per service)
       → [pprof]                  → GET /debug/pprof/* (per service, local only)
       → [X-Request-ID header]    → propagated across all service calls
```

### 10.2 Metrics Naming Convention

```
6dainas_<service>_<subsystem>_<metric>_<unit>

Examples:
6dainas_gateway_requests_total
6dainas_job_engine_queue_depth
6dainas_message_bus_events_published_total
6dainas_storage_disk_health_score
```

### 10.3 Key Alerts

| Condition                          | Severity | Action                |
|------------------------------------|----------|-----------------------|
| Service restart_count > 5 / 5min  | CRITICAL | Alert + degrade UI    |
| Job queue depth > 50               | WARNING  | Slow-drain warning    |
| Disk SMART errors                  | CRITICAL | Alert + block writes  |
| Docker socket unavailable          | HIGH     | Degrade app-mgmt UI   |
| Message bus event lag > 30s        | WARNING  | Log + alert           |
| Memory usage > 85%                 | WARNING  | Log + GC hint         |

### 10.4 pprof Access

Available at `http://127.0.0.1:<service-port>/debug/pprof/` — local only, no auth.

Profiles available:
- `/debug/pprof/heap` — heap memory
- `/debug/pprof/goroutine` — goroutine dump
- `/debug/pprof/profile?seconds=30` — 30s CPU profile
- `/debug/pprof/trace?seconds=5` — execution trace

---

## 11. Cluster Foundation (Phase 8)

> **Status: Foundation only — not implemented in v1.2.0**

### 11.1 Node Identity

```json
{
  "node_id": "uuid-stable-per-machine",
  "hostname": "6dainas-node-01",
  "ip": "192.168.1.100",
  "arch": "amd64",
  "version": "1.2.0",
  "capabilities": ["storage", "docker", "rclone"]
}
```

Node ID generated once at first boot, stored in `/etc/6dainas/node.id`.

### 11.2 Future Cluster Topology

```
         ┌─── Control Plane (future) ───┐
         │  leader election via Raft    │
         │  distributed config (etcd)   │
         └──────────────────────────────┘
              │              │
         ┌────▼────┐    ┌────▼────┐
         │ Node A  │    │ Node B  │
         │ (leader)│    │(replica)│
         └─────────┘    └─────────┘
```

### 11.3 Hooks Created in v1.2.0

- `GET /v1/system/node` — returns node identity
- `node.id` file created at first boot
- Event bus designed for multi-node fan-out (subscriber model already supports it)

---

## 12. Security Hardening V2 (Phase 9)

### 12.1 Attack Surface Reduction

| Vector                  | Current State     | v1.2.0 Target              |
|-------------------------|-------------------|----------------------------|
| App manifests           | Unsigned          | SHA256 checksum validation |
| Secrets                 | Environment vars  | /etc/6dainas/secrets (0600)|
| Container isolation     | Default Docker    | AppArmor profiles          |
| App permissions         | None              | Capability allowlist        |
| Audit log               | None              | /var/log/6dainas/audit.log |

### 12.2 Signed App Manifests

```
App store entry includes:
  "manifest_checksum": "sha256:<hash>",
  "manifest_signature": "<base64 ECDSA sig>",
  "signing_key_id": "<key fingerprint>"

Verification: ECDSA P-256, public key at /etc/6dainas/signing.pub
```

---

## 13. Frontend Enterprise Sync (Phase 10)

### 13.1 State Sync Architecture

```
Vue Store (Vuex)
      │
  [Socket.io client]
      │  6dainas:system:utilization  (1s interval from backend)
      │  6dainas:job:progress        (per job, on change)
      │  6dainas:service:degraded    (on degradation)
      │  6dainas:app:installed       (on job complete)
      │
  [Reconnect loop: 1s → 2s → 4s → 8s → 30s cap]
```

### 13.2 Degraded Mode UI Rules

| Condition              | UI Behavior                                          |
|------------------------|------------------------------------------------------|
| app-management down    | Apps tab shows "Service Unavailable" skeleton        |
| storage service down   | Storage tab shows last known state + warning banner  |
| docker unavailable     | App install button disabled + tooltip                |
| job-engine down        | Install/update queued locally, retry on reconnect    |
| full offline           | Dashboard shows cached data + "Offline" banner       |

### 13.3 Optimistic UI

- App install: immediately shows "Installing" card, rolls back on job failure
- Settings save: immediate local update, API call async, error reverts
- Storage rename: immediate UI rename, background PATCH

---

## 14. Performance Bottleneck Analysis

| Component              | Current Bottleneck              | Fix                              |
|------------------------|--------------------------------|----------------------------------|
| App install            | Synchronous Docker pull        | Job engine + async streaming     |
| OTA update             | Single-threaded download       | Chunked download + resume        |
| Container stats        | Per-call docker client create  | Persistent docker client         |
| Message bus fanout     | In-memory, no backpressure     | Buffered channels + backpressure |
| Storage scan           | Blocking on mount              | Background goroutine             |
| Gateway routing        | URL file read per request      | Cached + watch-file invalidation |

---

## 15. Production Deployment Sequence (v1.2.0)

```bash
# Zero-downtime upgrade sequence:

1. Stop job-engine (new service — not running yet)
2. Deploy new binaries
3. Run migration engine for each service DB
4. Start message-bus (no breaking changes)
5. Start gateway (backward compat)
6. Start user-service
7. Start main
8. Start local-storage
9. Start app-management (route fix active)
10. Start job-engine (new)

# Rollback: stop new services, re-deploy previous binaries
# No DB rollback needed (migrations are additive in v1.2.0)
```

---

## 16. Scalability Roadmap

| Version | Milestone                                      |
|---------|------------------------------------------------|
| v1.2.x  | Job engine, migration engine, pprof            |
| v1.3.x  | Event bus V2 (ACK + replay)                    |
| v1.4.x  | Storage orchestration (SMART, mount tx)        |
| v1.5.x  | Docker orchestration (async lifecycle)         |
| v2.0.0  | Cluster foundation (node identity + discovery) |
| v2.1.0  | Multi-node event propagation                   |
| v3.0.0  | Full HA cluster (Raft + distributed storage)   |

---

## 17. HA Roadmap

```
Phase 1 (now):    Single node, fault-tolerant services
Phase 2 (v2.0):   Multi-node, shared storage (NFS/Ceph hook)
Phase 3 (v3.0):   Full HA: automatic failover, distributed consensus
```

---

## 18. Zero-Downtime Upgrade Strategy

1. **New service additions**: deploy new service → register at gateway → frontend picks up
2. **DB migrations**: additive only (no column drops) until next major version
3. **API changes**: all breaking changes go under new version prefix (/v3/)
4. **Socket events**: new events additive; deprecated events kept for 2 versions
5. **Config changes**: always backward compatible; new keys have defaults

---
*Architecture approved for implementation in Sprint.21+*
