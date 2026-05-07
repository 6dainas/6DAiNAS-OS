# Runtime Failure Matrix — v2.1.0 Sprint.28

**Date:** 2026-05-07

---

## Failure Classification

All identified failure modes classified by impact severity and fix status.

| ID | Component | Failure Mode | Severity | Fixed in | Fix Type |
|----|-----------|--------------|----------|----------|----------|
| F01 | EventEngineV3 | `write()` deadlock on queue full | CRITICAL | v2.1.0 | Context timeout |
| F02 | EventEngineV3 | `Close()` double-close panic | HIGH | v2.1.0 | sync.Once |
| F03 | EventEngineV3 | Writer goroutine permanent death on panic | HIGH | v2.1.0 | Panic recovery + self-restart |
| F04 | DedupCache | Unbounded memory growth on replay storm | CRITICAL | v2.1.0 | Hard cap + emergency eviction |
| F05 | WriteQueue | `Close()` double-close panic | HIGH | v2.1.0 | sync.Once |
| F06 | WriteQueue | `Submit()` deadlock on saturated queue | CRITICAL | v2.1.0 | Context timeout |
| F07 | OTA script | `mkdir` fails in test/non-root environment | MEDIUM | v2.1.0 | dry_check wrapper |
| F08 | ConsensusAuthority | Unbounded map growth | MEDIUM | v2.1.0 | Hard cap + LRU eviction |
| F09 | test_event_dedup | False PASS on connection refused | MEDIUM | v2.1.0 | CONN_REFUSED counter |

---

## CRITICAL Failures (Service-Stopping)

### F01: EventEngineV3 write() Deadlock

**Trigger:** writeQueue channel full (1024 capacity) while publish storm active.  
**Symptom:** All HTTP publish handlers block indefinitely → goroutine accumulation → OOM → process kill.  
**Root Cause:** `select { case e.writeQueue <- job: }` without stopCh or timeout.  
**Fix:** Dual-select with `context.WithTimeout(10s)`.

### F04: DedupCache OOM

**Trigger:** Replay storm with 500k+ unique UUIDs in 10-minute window.  
**Symptom:** Heap grows to available RAM → OOM killer terminates process.  
**Root Cause:** `seen map[string]int64` with no size bound.  
**Fix:** 500k hard cap + 10% emergency eviction.

### F06: WriteQueue Submit() Deadlock

**Trigger:** `WriteQueue` queue full (512 capacity) while write-heavy workload active.  
**Symptom:** Same as F01 — all callers block.  
**Fix:** Dual-select with `context.WithTimeout(10s)`.

---

## HIGH Failures (Panic-Causing)

### F02: EventEngineV3 Close() Panic

**Trigger:** `Close()` called twice (e.g., from deferred cleanup + explicit call).  
**Symptom:** `panic: close of closed channel`.  
**Fix:** `sync.Once` guard.

### F03: Writer Goroutine Death

**Trigger:** Panic inside `job.fn(e.db)` (e.g., from SQLite driver bug).  
**Symptom:** All future writes deadlock (queue full, no consumer).  
**Fix:** `defer recover()` + `go e.runWriter()` self-restart.

### F05: WriteQueue Close() Panic

**Trigger:** Same pattern as F02 for `WriteQueue.Close()`.  
**Fix:** `sync.Once` guard.

---

## MEDIUM Failures (Degraded Operation)

### F07: OTA dry-run mkdir Permission

**Trigger:** Running test as non-root user.  
**Symptom:** test_ota_rollback FAIL with permission denied.  
**Fix:** `dry_check mkdir`.

### F08: ConsensusAuthority Unbounded Growth

**Trigger:** Many unique state keys (e.g., one key per connected device).  
**Symptom:** Gradual memory growth → eventual OOM (slow).  
**Fix:** 50k cap + LRU eviction.

### F09: test_event_dedup False PASS

**Trigger:** message-bus not running during test.  
**Symptom:** Test reports PASS when connection was refused (curl 000).  
**Fix:** Separate CONN_REFUSED counter; SKIP when service unreachable.

---

## No-Fix Required (Acceptable Behaviour)

| Scenario | Verdict |
|----------|---------|
| chaos cpu-stress: `kill: no such process` warning | Benign race in trap; stress process may have already exited |
| WAL checkpoint WARN on disk full | Non-fatal; retry on next 10min tick |
| AI EMA 5-sample warmup | By design; prevents false positives |

---

## Conclusion

9 failure modes identified, all resolved. 3 CRITICAL failures (deadlock/OOM) eliminated by timeout guards and size bounds. Zero unresolved HIGH or CRITICAL failures remain.
