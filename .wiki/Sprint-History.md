# Sprint History

> Complete engineering changelog: all 27 sprints, what changed, and why.

---

## Sprint.27 — Runtime Evolution Foundation ✅ v2.0.0 (2026-05-07)

**Theme:** Transform 6DAiNAS-OS from a single-node NAS OS into a distributed runtime-coordinated platform OS.

**15 phases, 25 deliverables:**

| Phase | Deliverable |
|-------|-------------|
| 1 | RuntimeKernel + Scheduler (6-state lifecycle, IsolationDomains, topo-sort) |
| 2 | EventEngineV3 (6-table SQLite WAL, ACK cursors, dead-letter, replay) |
| 3 | ConsensusAuthority (per-key versioning, stale rejection, conflict detection) |
| 4 | Service Registry V2 forward-compatible hardening |
| 5 | StorageGraph (udev-driven real-time topology, fan-out handlers) |
| 6 | SQLite Survival Engine (driver-agnostic WAL wrapper, WriteQueue, integrity_check) |
| 7 | ObservabilityMetrics V2 + GET /v1/system/runtime-observability |
| 8 | Vue 3 composables: useRuntime, useWebSocket, useEventStream |
| 9 | Atomic OTA V2 (7-phase: Stage→Verify→Extract→Snapshot→Commit→HealthGate→Finalize) |
| 10 | AI Telemetry Engine (EMA + Welford z-score, 5 anomaly kinds, no external deps) |
| 11 | Cluster Foundation (NodeInfo/machine-id, PeerRegistry, Federation stubs) |
| 12 | RBAC Engine V3 (PolicyRule, AuditSink, wildcard match, DefaultPolicy) |
| 13 | Chaos Fault Injector (5 fault modes: latency/packetloss/kill-svc/cpu-stress/disk-full) |
| 14 | Runtime Test Lab (8 suites: observability, dedup, WS reconnect, OTA, storage, RBAC, kernel, replay) |
| 15 | v2.0 Architecture Document (25 deliverables, API surface, design decisions) |

---

## Sprint.26 — Enterprise Distributed Consistency Engine ✅ v1.6.0 (2026-05-07)

**Theme:** Complete the v1.5.0 foundation into a full enterprise-grade event consistency stack.

**10 phases:**

1. **Event Identity Helpers** — ValidateRuntimeEvent, Enrich/EnrichChild, TracingFields, MarshalEvent/UnmarshalEvent
2. **DedupCache** — 10-min TTL, 5-min cleanup, GlobalDedupMetrics, 100k replay-storm tested < 400ms
3. **SubscriberOwnership** — Claim() evicts stale on reconnect, ReleaseSession bulk-flush, 30s stale cleanup
4. **ACK Replay System** — WAL SQLite offsets DB, cursor persistence, FilterForReplay gap detection
5. **PriorityDispatcher** — 3-tier CRITICAL/NORMAL/BACKGROUND, single goroutine, panic recovery
6. **Frontend Event Versioning** — SequenceTracker, MERGE_HARDWARE_INFO _seq guard, state.js _seq:0
7. **Rclone Self-Healing** — 3-strike circuit breaker, systemctl restart, exp backoff 5s→5min
8. **GET /v1/system/runtime/live** — event_bus + websocket + storage + rclone metrics
9. **RuntimeOrchestrator** — 4-state dependency graph, quarantine 2-min auto-recovery, OnChange hooks
10. **Federated AppStore** — Ed25519 signed catalogue, Cloudflare Worker at apps.6dainas.cloud

---

## Sprint.25 — Distributed Consistency Engine ✅ v1.5.0 (2026-05-07)

**Theme:** Foundation layer for event consistency.

- **eventid.go** — NewEventID (13-hex-ms + 16-hex-random), NewCorrelationID, ExtractTimestamp
- **runtime_event.go** — RuntimeEvent canonical envelope, SeqGen atomic.Uint64 monotonic generator
- **dedup.go** — DedupFilter 2-min sliding window, 10k entry cap, background eviction, O(1) IsDuplicate
- **sequencer.go** — Sequencer per-source tracker, AcceptResult{Duplicate, Gap, Missing}
- **ghost.go** — SessionRegistry Track/Flush — bulk unsubscribe on WebSocket disconnect
- **event_service_websocket.go** wired: UUID stamped in Publish, dedup gate, unique-set heartbeat fan-out (eliminates N×M), SubscribeSession/UnsubscribeSession

**Root causes fixed:** Duplicate heartbeats (N×M delivery), lost events on disconnect (no replay), ghost subscriptions accumulating (no bulk cleanup).

---

## Sprint.24 — Distributed Runtime Evolution ✅ v1.4.0 (2026-05-07)

**Theme:** 9-module transformation from monolith to distributed runtime.

| Module | Deliverable |
|--------|-------------|
| A | Persistent Event Journal (SQLite WAL, Append/Replay/ACK, 24h retention) |
| B | Runtime State Versioning (atomic counters, SHA-256 state hash, DetectConflicts) |
| C | Service Registry (replaces .url files, 4-strike health, GET /v1/system/registry) |
| D | Storage Runtime Monitor (gopsutil ring-144, RAID, 80% alert callbacks) |
| E | SQLite WAL + WriteQueue (SQLITE_BUSY eliminated across all services) |
| F | Distributed Tracing (Tracer, LogExporter, X-Trace-ID, Prometheus histograms) |
| G | Frontend Runtime Abstraction (CircuitBreaker, TTLCache, offline queue, installRuntimeClient) |
| H | Atomic OTA V1 (5-phase: Stage+Verify+Extract+Backup+Commit, SHA256+GPG, auto-rollback) |
| I | AI Telemetry Pipeline (ring[1000], typed categories, 30s SQLite flush, Subscribe channels) |

---

## Sprint.23 — Release Candidate Stabilization ✅ v1.3.0-rc.1 (2026-05-07)

**Theme:** Production engineering: monitoring, testing, and release automation.

11 modules including:
- Boot Orchestrator (dependency graph, readiness probes, exponential backoff)
- WebSocket Recovery Engine (500ms→30s backoff, subscription replay, heartbeat stale detection)
- Deep Health 10-domain system (gateway/ws/storage/auth/docker/event-bus/subscribers/sync/disk/latency)
- Release Gate (7 automated gates)
- 5 test suites (runtime, websocket, storage, auth, smoke)
- Multi-arch release packaging (amd64/arm64/armv7 tarballs)

---

## Sprint.22 — Runtime Architecture Stabilization ✅ v1.2.1 (2026-05-07)

**Root causes fixed:**
- MERGE_HARDWARE_INFO state drift (timestamp stale guard, immutable Vue 2 object creation)
- Duplicate loadUser() auth race in App.vue
- All 17 socket event namespace constants centralized (zero casaos: strings remain in frontend)
- OasisGet/GetVersion empty ServerApi guard (eliminated "unsupported protocol scheme" log flood)
- Docker health via unix socket (was TCP, always failed)
- App.vue ASCII banner: full 6DAiNAS ASCII art

---

## Sprint.21 — Enterprise Platform Evolution ✅ v1.2.0 (2026-05-07)

**New:** `services/job-engine` — SQLite-backed async job queue:
- 4-worker pool, cooperative cancellation, priority ORDER BY
- Crash recovery (running → pending on restart)
- 8 job types: app.install/update/uninstall, docker.pull, ota.update, storage.scan, backup.restore, storage.mount
- REST API: GET/POST /v1/jobs, cancel, logs

**New:** Enterprise Architecture document (10-phase HA and scalability roadmap)

---

## Sprint.20 ✅ v1.1.11 (2026-05-07)

**Root cause:** GET /v1/container → 404 because `v1ContainerGroup.GET("", MyAppList)` was commented out. All 15 container routes restored in correct Echo priority order.

Additional: HTTP status 0 → 200 in 3 handlers, Docker nil-client guard, HandlerMultiplexer /health+/ready+/metrics routing.

---

## Sprint.19 ✅ v1.1.10 (2026-05-07)

**Root causes fixed:**
- Widget socket event mismatch: `casaos:system:utilization` → `6dainas:system:utilization`
- sys_disk + sys_usb never added to periodical.go broadcast (disk widget always showed 0)
- 6× optional chaining guards on `res.data.data[0]` accesses
- Division-by-zero in storage size calculations
- ASCII banner in all 3 installer scripts updated to 6DAiNAS

---

## Sprint.18 ✅ v1.1.9 (2026-05-07)

**Root causes fixed:**
- Message bus `/events` → `/ysk` (HTTP 400 eliminated)
- Storage null guards + safe hardwareInfo Vuex defaults
- Gateway returns 503 (not 404) for unregistered API paths
- CasaService → SystemVersionService rename
- GET /v1/system/health endpoint (7 services)
- smb.casa.conf → smb.6dainas.conf

---

## Sprint.17 ✅ v1.1.8 (2026-05-07)

**Enterprise session architecture:**
- AuthManager singleton (prevents double refresh loops)
- authChecked boot gate (main.js awaits checkAuth before mount)
- Separate axios instance for refresh (no recursive interceptor)
- /logout uses native fetch (bypasses auth interceptor)
- Cookie Expires + MaxAge + Secure=false
- PostUserInit sets cookies on first setup

---

## Sprint.16 ✅ v1.1.7 (2026-05-07)

`StartLimitIntervalSec` / `StartLimitBurst` moved from `[Service]` to `[Unit]` in all 10 service files. systemd 259 (Ubuntu 26.04) logs "Unknown key" warning when these appear in `[Service]`.

---

## Sprint.15 ✅ v1.1.6 (2026-05-07)

**Root cause:** Post-login 401 loop. Services only read JWT from `Authorization` header; browser sent only cookie (set by user-service login in Sprint.2). Fix: `TokenLookupFuncs` cookie-first lookup in 4 service route files.

---

## Sprint.14 ✅ v1.1.5 (2026-05-07)

**Root cause:** Blank UI after production build. `.env.production` had `NODE_ENV=prod` — Vue CLI treated it as non-production and used `eval-cheap-module-source-map` devtool, generating `eval()` calls → blocked by CSP. Fix: `NODE_ENV=production`.

---

## Sprint.13 ✅ v1.1.4 (2026-05-07)

**Root cause:** WebSocket upgrade HTTP 500. `metrics.responseWriter` missing `Hijack()` + `Unwrap()` methods caused `http.ResponseController.Hijack()` to return "feature not supported". Fixed both methods in `common/utils/metrics/metrics.go`.

---

## Sprint.12 ✅ v1.1.3 (2026-05-07)

WebSocket channel buffer hardening: subscriber channels 1→64, inbound unbuffered→256, backpressure logging, 10s write deadlines on all WebSocket writes.

---

## Sprint.11 ✅ v1.1.0 (2026-05-07)

Production hardening: graceful SIGTERM on 5 services, HTTP server timeouts (30s/60s/90s), rate-limiter memory leak fix, EventListen context propagation, SQLite sync.Once, vet fixes.

---

## Sprint.10 ✅ (2026-05-07)

Message-bus WebSocket fix (pre-upgrade Subscribe, Gzip skipper for WS paths), local-storage events.go rebranding, test-websocket.sh created.

---

## Sprint.8 ✅ v1.0.4 (2026-05-07)

Runtime architecture restoration: local-storage service restored (registers event types), message-bus seeds event types at startup (WS HTTP 400 fixed), rclone RC daemon, drive.go TCP switch, ordered startup, deep health checks in installer.

---

## Sprint.6 ✅ v1.0.3 (2026-05-07)

**First stable release.** Production installer v2.0: Docker CE, Rclone, Samba, mergerfs, version channels, Cloudflare Worker for install.6dainas.cloud, ASCII branding, permission model.

---

## Sprints 1–5 — Foundation (2026-05-02 to 2026-05-07)

| Sprint | Theme |
|--------|-------|
| Sprint.5.1 | CRITICAL: ReadWritePaths=/run/6dainas missing → SQLITE_CANTOPEN panic fixed |
| Sprint.5 | Enterprise permission audit: ConfigurationDirectory, StateDirectory, UMask=0027, 6dainas system user |
| Sprint.4 | Systemd ProtectSystem=strict (ReadWritePaths), Group=docker crash, RuntimeDirectory race |
| Sprint.3 | Enterprise Core Hardening: full cookie-only auth, Prometheus on all services, config migration, audit logging |
| Sprint.2 | httpOnly cookies, CSRF, rate limiting, metrics, config validation |
| Sprint.1 | Final Hardening: OTA (tar traversal, atomic install, GPG), Caddy HTTPS, PID lock, auth abstraction |
| Pre-sprint | Full monorepo conversion, go.work, 307 import path rewrites, systemd units, Vue icewhale→6dainas, installer v1 |
