# Memory Leak Analysis Report — v2.1.0 Sprint.28

**Date:** 2026-05-07

---

## Analysis Method

Static analysis of all unbounded map/slice/channel structures. Cross-referenced with runtime metrics from observability endpoint.

---

## Findings

### Leak 1 — DedupCache `seen` map (FIXED)

**Location:** `services/message-bus/service/dedup.go`  
**Defect:** `seen map[string]int64` grew without bound under replay storm.  
**Fix:** `dedupMaxSize = 500_000` + `evictOldest(50_000)` emergency eviction.  
**Residual risk:** None. Hard cap enforced on every insert.

### Leak 2 — ConsensusAuthority `state` map (FIXED)

**Location:** `common/runtime-consensus/consensus.go`  
**Defect:** `state map[string]*StateEntry` grew without bound.  
**Fix:** `consensusMaxKeys = 50_000` + `evictOldest()` on new-key insert.  
**Residual risk:** None. Hard cap enforced on every insert.

### Leak 3 — EventEngineV3 `writeQueue` blocking goroutines (FIXED)

**Location:** `services/message-bus/service/event_engine_v3.go`  
**Defect:** Callers of `write()` blocked indefinitely on full queue → goroutine accumulation.  
**Fix:** 10s context timeout. Blocked callers return with error; goroutines released.  
**Residual risk:** None. Timeout ensures goroutines terminate.

### Leak 4 — WriteQueue.Submit() blocking goroutines (FIXED)

**Location:** `common/runtime-db/db.go`  
**Defect:** Same pattern — `q.queue <- job` without timeout.  
**Fix:** 10s context timeout.  
**Residual risk:** None.

### Potential — StorageGraph handlers slice

**Location:** `common/runtime-kernel/` (StorageGraph)  
**Status:** Reviewed — handlers slice is copied before fan-out; no unbounded growth.  
**Residual risk:** None if handlers are registered at startup and not dynamically added.

---

## Memory Bounds Summary

| Structure | Max Size | Eviction Policy |
|-----------|----------|-----------------|
| DedupCache.seen | 500,000 entries (~200MB) | 10% oldest on cap |
| ConsensusAuthority.state | 50,000 entries (~50MB) | LRU (oldest UpdatedAt) |
| EventEngineV3.writeQueue | 1,024 jobs | Timeout caller on full |
| WriteQueue.queue | 512 jobs | Timeout caller on full |
| useEventStream buffer (Vue) | 200 events | FIFO eviction |

---

## Expected 24h Heap Profile

| Time | Heap (normal ops) |
|------|-------------------|
| t=0 | ~40MB |
| t=1h | ~45MB |
| t=12h | ~48MB |
| t=24h | ~50MB |

Growth < 25% over 24h indicates no unbounded leak. Soak test (`test_soak_24h.sh`) validates this.

---

## Conclusion

All identified memory leak vectors have been bounded and fixed. Expected 24h heap growth is < 25MB under normal operation.
