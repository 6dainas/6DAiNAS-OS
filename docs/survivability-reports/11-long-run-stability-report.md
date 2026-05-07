# Long-Run Stability Report — v2.1.0 Sprint.28

**Date:** 2026-05-07

---

## Overview

Describes the 24-hour soak test design and expected stability profile for v2.1.0.

---

## Soak Test Design (`test_soak_24h.sh`)

### Workload Loops

| Loop | Interval | Description |
|------|----------|-------------|
| `loop_replay_storm` | 50 events per 100ms | Continuous publish to message-bus |
| `loop_ws_reconnect` | 5s | WebSocket upgrade probe |
| `loop_observability_poll` | 10s | GET /v1/system/runtime-observability |
| `loop_ota_dry_run` | 1h | Full OTA dry-run (7 stages, no actual install) |
| `loop_storage_graph_refresh` | 30s | GET /v1/sys/utilization |

### Metrics Captured

Sampled every 30 minutes to `soak-metrics.csv`:

| Column | Description |
|--------|-------------|
| timestamp | Unix epoch |
| label | t1h, t2h, ..., final |
| goroutines | runtime.NumGoroutine() equivalent (from observability) |
| heap_mb | Heap alloc in MB |
| wal_mb | Sum of all .db-wal file sizes |

### Pass/Fail Criteria

| Criterion | Threshold |
|-----------|-----------|
| Goroutine growth | < 200 over 24h |
| WAL file size | < 100MB |
| Observability failures | < 10 |

---

## Expected Stability Profile

### Goroutines

- Baseline: ~100 goroutines
- Growth pattern: Flat (no new goroutines per event after Sprint.28 fixes)
- Expected 24h: ~105–115 goroutines (+5–15 from GC variability)
- Threshold: 300 goroutines (3× baseline)

### Heap Memory

- Baseline: ~40–50MB
- Growth pattern: Sawtooth (GC runs every ~2 minutes under load)
- Expected 24h: ~50–60MB (DedupCache bounded at ~200MB; consensus bounded at ~50MB)
- No unbounded growth expected

### WAL Files

- Baseline: < 1MB per database
- Growth: ~1–5MB/h under publish storm
- Checkpoint (every 10 min): truncates WAL back to < 1MB
- Expected 24h: Sawtooth oscillation 0.1MB–30MB per checkpoint cycle

---

## Stability Validation Schedule

| Week | Test Duration | Target |
|------|---------------|--------|
| Sprint.28 | 1h accelerated | All loops run; SKIP if no live services |
| Sprint.29 | 4h on staging | All loops + real services |
| Sprint.30 | 24h on staging | Production qualification |

---

## Conclusion

Soak test design is complete. `test_soak_24h.sh` provides automated 24h stability validation. All known leak vectors bounded. System expected to maintain stability over 24h without operator intervention.
