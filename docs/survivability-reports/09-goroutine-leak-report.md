# Goroutine Leak Analysis Report — v2.1.0 Sprint.28

**Date:** 2026-05-07

---

## Goroutine Inventory

All long-running goroutines in the system, their termination conditions, and leak risk.

### message-bus service

| Goroutine | Start | Stop condition | Leak Risk |
|-----------|-------|----------------|-----------|
| `runWriter()` | `NewEventEngineV3()` | `stopCh` closed | Low (self-restarts on panic) |
| `runCleanup()` | `DedupCache.Start()` | `stop` chan closed | None |
| `StartCheckpointScheduler` | service init | `ctx.Done()` | None |
| subscriber fan-out | per subscriber | subscriber disconnect | Low (bounded by client count) |

### common/runtime-kernel

| Goroutine | Start | Stop condition | Leak Risk |
|-----------|-------|----------------|-----------|
| Kernel scheduler loop | `kernel.Start()` | stopCh | None |
| AI telemetry loop | `AIRuntimeEngine.Start()` | ctx.Done() | None |
| Rclone circuit breaker | service init | stopCh | None |

### common/runtime-db

| Goroutine | Start | Stop condition | Leak Risk |
|-----------|-------|----------------|-----------|
| `WriteQueue.run()` | `NewWriteQueue()` | `close(queue)` via `Close()` | None (Close with Once) |
| `StartCheckpointScheduler` | caller | ctx.Done() | None |

---

## Previously Leaked Goroutines (Fixed)

### write() callers blocking on full queue

**Before:** `q.queue <- job` with no timeout. Under queue saturation, every HTTP request goroutine blocks indefinitely. 100 concurrent requests = 100 leaked goroutines.

**After:** 10s timeout via `context.WithTimeout`. All goroutines terminate within 10s of queue saturation.

### runWriter() permanent death on panic

**Before:** Panic in writer goroutine killed it permanently. Subsequent write callers blocked forever on `e.writeQueue <- job` (queue drainable but no consumer).

**After:** `defer recover()` in `runWriter()` restarts goroutine. Queue draining resumes within microseconds.

---

## Goroutine Count Baselines

| State | Expected Goroutine Count |
|-------|--------------------------|
| Startup | 80–120 |
| 10 active subscribers | 90–130 |
| 100 active subscribers | 180–220 |
| Storm (1000 events/s) | 90–140 (no new goroutines per event) |

---

## Soak Test Threshold

`test_soak_24h.sh` fails if goroutine growth over 24h exceeds `GOROUTINE_MAX=200`. This catches any new goroutine leak introduced in future sprints.

---

## Conclusion

All identified goroutine leak vectors fixed. Soak test provides automated regression coverage. No unbounded goroutine accumulation expected in v2.1.0.
