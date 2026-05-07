# Feature Deep Dives

> Detailed technical explanation of every major feature in 6DAiNAS-OS v2.0.0

---

## 1. Runtime Kernel

**Files:** `common/runtime-kernel/kernel.go`, `common/runtime-kernel/scheduler.go`

### What It Is

The RuntimeKernel is the **central nervous system** of 6DAiNAS-OS. Every service registers with it, reports health to it, and reads dependency status from it.

### 6-State Lifecycle

```
StateBooting (0) ──► StateReady (1)
                          │
                     StateReady ──► StateDegraded (2)
                          │
                     StateDegraded ──► StateUnhealthy (3)
                          │
                     StateUnhealthy ──► StateQuarantined (4)
                          │             (auto-recovery after 2min)
                     StateShutdown (5) ◄─────────────────────────
```

Each transition emits a `LifecycleEvent` to registered `OnLifecycle` handlers. The kernel tracks a global `KernelGeneration` counter (incremented on any state change) that surfaces in the observability endpoint.

### IsolationDomains

Services are grouped into 4 isolation domains:

| Domain | Services | Failure impact |
|--------|----------|----------------|
| `DomainCore` | gateway, user-service, message-bus | Full platform failure |
| `DomainStorage` | main, local-storage | Storage UI broken |
| `DomainApp` | app-management | App install broken |
| `DomainAI` | job-engine | Background jobs paused |

A domain failure does not cascade to other domains.

### Topological Startup

```go
order, err := kernel.StartupOrder()
// Returns services in dependency order:
// ["gateway", "user-service", "message-bus", "main", "local-storage", ...]
```

The scheduler emits `StartSignal` for each service in topo order, waiting 2 seconds between polls for dependencies to become `StateReady`. Maximum wait: 5 minutes per service.

### Advantage

**No more blind restarts.** When a service is unhealthy, the kernel *knows*. It can hold back dependent services, emit structured events, and auto-recover from quarantine without operator intervention.

---

## 2. Event Engine V3

**File:** `services/message-bus/service/event_engine_v3.go`

### 6-Table Schema

```sql
events              -- immutable append-only log (sequence-indexed)
event_ack           -- per-subscriber ACK records
event_cursor        -- per-subscriber last ACKed sequence
dead_letter         -- events undeliverable after 5 attempts
replay_checkpoint   -- periodic sequence watermarks
event_snapshot      -- compressed state snapshots for fast bootstrap
```

### Replay Guarantee

When a subscriber reconnects after a disconnection:

```
1. GetCursor(subscriberID) → last ACKed sequence (e.g., 1042)
2. ReplaySince(subscriberID, limit=500) →
   SELECT events WHERE sequence > 1042 AND NOT IN event_ack
   ORDER BY sequence ASC
3. Fan-out replayed events to subscriber
4. Subscriber ACKs each → cursor advances
```

### Gap Detection

Events are assigned monotonic sequences. If `sequence` 1045 arrives after 1043 (skipping 1044), the gap is detected in `FilterForReplay` and flagged in `GlobalReplayMetrics.replayMissingEvts`.

### Dead-Letter Queue

After 5 delivery failures (tracked in `dead_letter.attempts`), an event is marked permanently undeliverable and preserved for inspection:

```bash
sqlite3 /var/lib/6dainas/db/event-engine-v3.db \
  "SELECT * FROM dead_letter ORDER BY created_at DESC LIMIT 10"
```

### WAL Mode

All SQLite operations use:
```
PRAGMA journal_mode=WAL
PRAGMA synchronous=NORMAL
PRAGMA busy_timeout=5000
PRAGMA foreign_keys=ON
```

A single-writer goroutine serialises all writes through a `writeQueue` channel — `SQLITE_BUSY` is architecturally eliminated.

---

## 3. Distributed Consistency Engine

**Files:** `common/utils/runtime/eventid.go`, `dedup.go`, `sequencer.go`, `event_helpers.go`; `services/message-bus/service/dedup.go`, `subscriber.go`, `ack_replay.go`, `dispatcher.go`

### Global Event Identity

Every event gets a **time-ordered, cluster-safe 29-char ID**:

```
NewEventID() → "018f4d2a3b1c-deadbeef1234abcd"
               └─────────────┘ └──────────────┘
               13-hex unix-ms   16-hex random
```

The time-ordering means events sort correctly without a database round-trip. The random suffix provides uniqueness within the same millisecond.

### DedupCache (Service Layer)

```
10-minute TTL sliding window
5-minute background cleanup
seen: map[string]int64 (eventID → expiry unix-ms)

IsDuplicate("evt-123") → false (first time, registers)
IsDuplicate("evt-123") → true  (seen within 10 min)
```

Tested against 100,000-event replay storms with < 400ms processing time.

### OwnershipRegistry — Idempotent Reconnect

When a WebSocket client reconnects and re-subscribes to the same `(sessionID, sourceID, eventName)` triple:

```
Claim(newSub) →
  if existing sub found for same triple:
    close(existing.Ch)        // evict stale connection
    return evicted            // caller cleans up
  register(newSub)
  return nil                  // clean claim
```

This means browser tab refreshes, network drops, and service restarts never leave zombie subscribers consuming memory.

### Priority Dispatcher

```
CRITICAL (cap 256)   → system health, auth events
NORMAL   (cap 1024)  → storage metrics, app events
BACKGROUND (cap 512) → telemetry, cleanup events

Single authoritative goroutine: always drains CRITICAL first,
then NORMAL, then BACKGROUND. Never starves any tier.
```

Panic recovery wraps every `deliver()` call — a crashing subscriber handler cannot bring down the dispatcher.

---

## 4. Storage Runtime Graph

**File:** `services/main/pkg/storage/graph.go`

### Event-Driven vs. Polling

| Traditional NAS | 6DAiNAS-OS |
|----------------|-----------|
| `lsblk` every 5s | udevadm monitor (instant) |
| Missed hotplug events | Every add/remove/change captured |
| Stale disk list in UI | UI updates within 200ms of device event |

### How It Works

```bash
# udevadm monitor output (parsed by handleUdevLine):
UDEV  [12345.678] add     /devices/pci0000:00/..../block/sdb (block)
UDEV  [12345.901] remove  /devices/.../block/sdb (block)
UDEV  [12346.012] change  /devices/.../block/sda (block)
```

Each line is parsed into an action + device path and routed to `Update()` (add/change) or `Remove()` (remove).

### Graph Fan-Out

```go
graph.OnEvent(func(ev GraphEvent) {
    // emit to message-bus
    // update observability counters
    // trigger storage scan job
})
```

Any subsystem can register a handler. Handlers are called synchronously (non-blocking reads only recommended).

---

## 5. Consensus Authority

**File:** `common/runtime-consensus/consensus.go`

### The Problem It Solves

When multiple goroutines or services update the same piece of state, race conditions produce inconsistent state. The ConsensusAuthority is a **single-node CRDT-like state store** that:
- Rejects stale updates (`Propose` returns `false` if version ≤ current)
- Detects conflicts (same version, different source → `ConflictEvent`)
- Provides `Reconcile()` to identify keys where a remote node is ahead

### Usage Pattern

```go
ca := runtimeconsensus.New()

// Service A proposes an update
accepted := ca.Propose("disk.pool.health", "service-a", 5, payload)
// → true (version 5 is ahead of current 0)

// Service B proposes stale update
accepted = ca.Propose("disk.pool.health", "service-b", 3, stalePayload)
// → false (version 3 < current 5)

// Conflict detection
ca.Propose("disk.pool.health", "service-c", 5, differentPayload)
// → OnConflict handler fires: same version, different source/hash
```

### Cluster Forward

In v3.0, `ConsensusAuthority` will be the primary target for raft log application. The API surface is identical — only the `Propose()` implementation changes from in-memory to raft-replicated.

---

## 6. SQLite Survival Engine

**File:** `common/runtime-db/db.go`

### 8 WAL PRAGMAs Applied on Open

```sql
PRAGMA journal_mode=WAL        -- write-ahead log, no reader blocking
PRAGMA synchronous=NORMAL      -- fsync on checkpoint, not every write
PRAGMA cache_size=-32000       -- 32MB page cache
PRAGMA temp_store=MEMORY       -- temp tables in RAM
PRAGMA mmap_size=134217728     -- 128MB memory-mapped I/O
PRAGMA busy_timeout=5000       -- wait 5s before SQLITE_BUSY
PRAGMA wal_autocheckpoint=1000 -- checkpoint every 1000 pages
PRAGMA foreign_keys=ON         -- referential integrity
```

### WriteQueue — Zero SQLITE_BUSY

```
goroutine A → Submit(fn) → writeQueue channel → writer goroutine
goroutine B → Submit(fn) ↗                      → fn(db)
goroutine C → Submit(fn) ↗                      → fn(db)
                                                 → fn(db)
(serialised, never concurrent)
```

All goroutines block on `Submit()` until the write completes. `SubmitAsync()` fires-and-forgets with error logging.

### Integrity Check

```go
err := runtimedb.CheckIntegrity(db)
// Runs "PRAGMA integrity_check" and returns non-nil on corruption
```

### Point-in-Time Snapshot

```go
err := runtimedb.Snapshot(db, "/backup/db-20260507.sqlite")
// VACUUM INTO — creates a defragmented, consistent copy with no WAL
```

---

## 7. AI Telemetry Engine

**File:** `common/utils/telemetry/ai_runtime.go`

### Why No External ML?

External ML requires Python, model files, network calls, and GPU. 6DAiNAS-OS runs on Raspberry Pis. The AI Telemetry Engine uses **Welford's online algorithm** — a single-pass streaming statistics method that:
- Uses O(1) memory regardless of sample count
- Computes mean and variance without storing history
- Works on any hardware that can run Go

### EMA + Z-Score

```
emaState tracks:
  avg = exponential moving average (α = 0.2)
  m2  = Welford's running variance accumulator
  n   = sample count

zScore(x) = |x - avg| / sqrt(m2)

If zScore > 3.0: anomaly detected (< 0.3% false positive rate)
```

### 5 Anomaly Kinds

| Kind | Trigger | Action |
|------|---------|--------|
| `latency_spike` | avg_latency > 3σ from EMA | Log + AnomalySink |
| `replay_storm` | replay queue depth > 500 | Log + AnomalySink |
| `connection_drop` | WS connections drop > 50% in one cycle | Log + AnomalySink |
| `gap_burst` | > 10 gap events in window | Log + AnomalySink |
| `dead_letter_accum` | dead-letter delta > 100/cycle | Log + AnomalySink |

### Integration

```go
engine := telemetry.NewAITelemetryEngine()
engine.OnAnomaly(func(ev telemetry.AnomalyEvent) {
    // send to Prometheus alert manager
    // post to Slack/WhatsApp
    // trigger job-engine self-heal job
})

stop := engine.Start(func() telemetry.AIRuntimeSnapshot {
    return telemetry.AIRuntimeSnapshot{
        AvgLatencyMs:     ObservabilityMetrics.AvgLatencyMs.Load(),
        ReplayQueueDepth: ObservabilityMetrics.ReplayQueueDepth.Load(),
        // ...
    }
})
defer stop()
```

---

## 8. Atomic OTA Engine V2

**File:** `scripts/6dainas-ota-v2.sh`

### Why 7 Phases?

| Phase | What Can Go Wrong | Protection |
|-------|------------------|------------|
| STAGE (download) | Network corruption, MITM | Ed25519 signature + SHA-256 |
| VERIFY | Wrong binary | Checksum comparison vs. manifest |
| EXTRACT | Tar path traversal | Stripped + staged to isolated dir |
| SNAPSHOT | No rollback point | Backup current binaries + DBs |
| COMMIT | Power loss mid-copy | Atomic `ln -sfn` (single rename syscall) |
| HEALTHGATE | Binary crashes on start | 60s rolling health check loop |
| FINALIZE/ROLLBACK | Gate failed | Revert symlink + restart services |

### Atomic Symlink Swap

```bash
# NOT atomic: copy binary over binary
cp new-binary /usr/bin/6dainas-main

# ATOMIC: single rename syscall (POSIX rename)
ln -sfn /opt/6dainas-v2.0.0 /opt/6dainas-current
# → symlink update is atomic at the filesystem level
```

A power failure between these two states leaves the system in one of two known-good states.

### Health Gate Logic

```bash
deadline = now + 60 seconds
while now < deadline:
    status = curl -o /dev/null -w "%{http_code}" http://127.0.0.1:8080/v1/health
    if status == "200": return PASS
    sleep 5
return FAIL → ROLLBACK
```

---

## 9. Cluster Foundation

**File:** `common/runtime-cluster/cluster.go`

### Stable Node Identity

```
/etc/machine-id content → SHA-256 → first 8 bytes → 16-char hex ID
"6f3a2b..." (stable across reboots, unique per machine)
```

This ID is embedded in every event ID generated by `ClusterSafeEventID()`:
```
<node_id_8>-<timestamp_13hex>-<nano_8hex>
a3f2b1c9-018f4d2a3b1c-deadbeef
```

In a multi-node deployment, event IDs from different nodes never collide — no central ID server needed.

### Standalone → Cluster Migration Path

```
v2.0 (now):                v3.0 (future):
PeerRegistry               PeerRegistry
  peers["local"] = me        + gossip.Discover()
HasQuorum() → true          + raft.HasQuorum()
                             
Federation.PropagateEvent   Federation.PropagateEvent
  → logs only                → gRPC to all peers
```

Zero API changes at call sites. Only the internal implementation changes.

---

## 10. Vue 3 Composables

**Files:** `ui/src/composables/useRuntime.js`, `useWebSocket.js`, `useEventStream.js`

### useRuntime — Reactive Observability

```javascript
const { metrics, loading, error, isHealthy, kernelGeneration } = useRuntime()
// Polls /v1/system/runtime-observability every 10 seconds
// isHealthy: no gap events AND WS connections ≥ 0
// kernelGeneration: increments on any kernel state change
```

### useWebSocket — Resilient Connection

```javascript
const { connected, send, reconnectCount, lastMessage } = useWebSocket(url, {
    onMessage: handleEvent,
    onOpen: () => resetSequenceCounters(),
})
// Reconnect backoff: 1s → 2s → 4s → ... → 30s (+ ±20% jitter)
// Manual close does NOT trigger reconnect loop
// Torn down automatically on component unmount
```

### useEventStream — Source-Scoped Subscription

```javascript
const { events, connected, clearEvents } = useEventStream('sys.disk', ['health', 'io'])
// Per-source high-water mark dedup
// Sequence resets on reconnect (prevents missing replayed events)
// Buffers last 200 events (ring buffer, oldest evicted)
```

These composables work with both Vue 3 native and the Vue 2 `@vue/composition-api` shim.
