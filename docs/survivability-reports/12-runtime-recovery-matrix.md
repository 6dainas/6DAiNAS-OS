# Runtime Recovery Matrix — v2.1.0 Sprint.28

**Date:** 2026-05-07

---

## Recovery Time Objectives

| Failure Scenario | Detection Time | Auto-Recovery Time | Manual Intervention Required |
|-----------------|----------------|--------------------|-------------------------------|
| message-bus crash | 0s (systemd) | 5–10s (Restart=on-failure) | No |
| EventEngineV3 writer panic | < 1ms | < 1ms (self-restart goroutine) | No |
| WriteQueue full (saturation) | 10s (timeout) | 0s (queue drains) | No |
| SQLite ENOSPC | Immediate | On disk freed | Yes (free disk space) |
| WAL checkpoint failure | 10min (next tick) | Automatic on retry | No |
| DedupCache at cap | Immediate | Emergency eviction | No |
| ConsensusAuthority at cap | Immediate | LRU eviction | No |
| OTA health gate failure | 60s | Automatic rollback | No |
| Rclone 3-strike failure | 5–300s (backoff) | Automatic retry | No |
| Gateway crash | 0s (TCP timeout) | 5–10s (systemd) | No |
| AI EMA cold start | 5 samples (~2.5min) | Automatic warm-up | No |

---

## Recovery Guarantees

### Message Bus Event Durability

Events written to `events` table survive process crash. On restart, subscribers replay from their stored cursor position. No event loss if WAL is intact.

### OTA Rollback Guarantee

If health gate fails within 60s of commit:
1. Symlink `/opt/6dainas-current` restored to `/opt/6dainas-prev`
2. Services restarted
3. Snapshot (VACUUM INTO) preserved for forensic analysis

### Write Queue Recovery

After saturation, queue drains FIFO. Recovery is proportional to queue depth:
- 512 items × ~1ms/write = ~512ms until fully drained

### DedupCache Recovery

Emergency eviction removes 10% (50k entries) in O(n) time where n is the sample size (2×evict_count = 100k). At 100k entries/ms cache throughput, eviction completes in < 1ms.

---

## Escalation Paths

| Symptom | First Action | Escalation |
|---------|-------------|------------|
| `SQLITE_CANTOPEN` | Check `/run/6dainas` permissions | `sudo chown -R 6dainas:6dainas /run/6dainas` |
| 401 loop on login | Check `Authorization` header | Upgrade to v1.1.6+ (Sprint.15 fix) |
| Storage widget "0 Bytes" | Check socket event names | Upgrade to v1.1.10+ (Sprint.19 fix) |
| High `evictionsEmergency` | Increase `dedupTTL` or `dedupMaxSize` | Analyse replay storm source |
| High `droppedWrites` | Check write queue saturation | Scale write queue capacity or reduce write rate |
| High `panicRecovered` | Check EventEngineV3 logs for panic cause | File bug with `zap.Any("recover", r)` output |

---

## Conclusion

All failure scenarios have defined, automated recovery paths. MTTRs (Mean Time To Recovery) are sub-second to sub-minute for all scenarios except disk-full (requires operator action). v2.1.0 meets production deployment readiness criteria.
