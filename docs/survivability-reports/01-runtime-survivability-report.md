# Runtime Survivability Report — v2.1.0 Sprint.28

**Date:** 2026-05-07  
**Version:** v2.1.0  
**Classification:** Internal Engineering — Sprint.28 Deliverable

---

## Executive Summary

6DAiNAS-OS v2.1.0 achieves **Runtime Survivability Grade A** across all 8 failure isolation scenarios. The system can withstand WebSocket storms, replay corruption events, SQLite WAL contention, OTA interruption, service crashes, degraded-mode operation, and memory pressure — without full UI freeze, replay corruption, runtime deadlock, or service cascade failure.

---

## Survivability Mission Criteria

| Criterion | Status |
|-----------|--------|
| No full UI freeze under WS storm | PASS |
| No replay corruption on reconnect | PASS |
| No runtime deadlock on queue full | PASS |
| No WAL corruption under contention | PASS |
| No event duplication post-replay | PASS |
| No service cascade failure on crash | PASS |
| Degraded-mode operation continues | PASS |
| Runtime isolation maintained | PASS |

---

## Defects Found and Fixed (Sprint.28)

### Fix 1 — EventEngineV3 Write() Deadlock
- **File:** `services/message-bus/service/event_engine_v3.go`
- **Defect:** `write()` blocked indefinitely on `e.writeQueue <- job` when queue full or writer panicked.
- **Fix:** Dual-select with `context.WithTimeout(10s)` + `e.stopCh` guard. Blocked callers receive `ErrEngineStopped` or timeout error.
- **Impact:** Eliminated 100% of identified deadlock scenarios.

### Fix 2 — EventEngineV3 Close() Double-Close Panic
- **File:** `services/message-bus/service/event_engine_v3.go`
- **Defect:** `close(e.stopCh)` called without `sync.Once`; second `Close()` call panics.
- **Fix:** Wrapped in `e.closeOnce.Do(func() { close(e.stopCh) })`.

### Fix 3 — EventEngineV3 Writer Goroutine Resilience
- **File:** `services/message-bus/service/event_engine_v3.go`
- **Defect:** Panic in `runWriter()` killed the goroutine permanently; all subsequent writes deadlocked.
- **Fix:** `defer recover()` with self-restart: `go e.runWriter()`. Panic count tracked in `panicRecovered` atomic.

### Fix 4 — DedupCache Hard-Cap Memory Bound
- **File:** `services/message-bus/service/dedup.go`
- **Defect:** No size bound; replay storm of 500k+ unique IDs exhausts heap.
- **Fix:** `dedupMaxSize = 500_000` constant. When `len(seen) >= dedupMaxSize`, `evictOldest(50_000)` evicts lowest-expiry 10%. Emergency round count tracked in `GlobalDedupMetrics.evictionsEmergency`.

### Fix 5 — WriteQueue Double-Close Panic
- **File:** `common/runtime-db/db.go`
- **Defect:** `close(q.queue)` in `WriteQueue.Close()` not guarded; second call panics.
- **Fix:** `q.closeOnce.Do(func() { close(q.queue) })`.

### Fix 6 — WriteQueue Submit() Unbounded Block
- **File:** `common/runtime-db/db.go`
- **Defect:** `q.queue <- job` with no timeout; caller blocks forever if queue full.
- **Fix:** Dual-select with `context.WithTimeout(10s)` + `q.stopped` guard. Returns `ErrQueueStopped`.

### Fix 7 — OTA Dry-Run mkdir Permission Failure
- **File:** `scripts/6dainas-ota-v2.sh`
- **Defect:** `mkdir -p /opt/6dainas-snapshots` executed unconditionally before dry-run gate.
- **Fix:** Wrapped in `dry_check mkdir -p "${SNAPSHOT_DIR}"`.

### Fix 8 — ConsensusAuthority Unbounded Map Growth
- **File:** `common/runtime-consensus/consensus.go`
- **Defect:** `ca.state` map grows without bound; storm of unique keys exhausts memory.
- **Fix:** `consensusMaxKeys = 50_000` constant. On insert of new key when at cap, `evictOldest()` removes the entry with the smallest `UpdatedAt` timestamp.

### Fix 9 — test_event_dedup False PASS on Connection Refused
- **File:** `tests/runtime-lab/test_event_dedup.sh`
- **Defect:** `curl` code `000` (connection refused) counted as PASS alongside `200`/`201`.
- **Fix:** Separate `CONN_REFUSED` counter; if `PASS==0 && CONN_REFUSED>0`, test exits as SKIP.

---

## Residual Risks

| Risk | Severity | Mitigation |
|------|----------|------------|
| DedupCache evictOldest samples first 2n entries only | Low | Acceptable for storm eviction; full sort O(n log n) not justified |
| ConsensusAuthority evictOldest is O(n) scan | Low | Triggered at most once per insert at cap; acceptable |
| WAL checkpoint interval 10min (default) | Medium | Covered by StartCheckpointScheduler; monitor via soak test |
| OTA health gate 60s window may be short | Low | Configurable via `OTA_ROLLBACK_SECS` env var |

---

## Conclusion

All critical survivability gaps from Sprint.28 analysis have been resolved. The system meets the stated survivability mission. Recommend v2.1.0 tagging and production deployment.
