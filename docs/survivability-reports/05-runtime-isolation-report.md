# Runtime Isolation Report — v2.1.0 Sprint.28

**Date:** 2026-05-07

---

## Overview

Each 6DAiNAS-OS service runs as an independent process with its own SQLite database, port, and systemd unit. This document validates that a failure in one service does not cascade to others.

---

## Service Isolation Matrix

| Failing Service | Impact on Others | Cascade? |
|-----------------|------------------|----------|
| message-bus crash | Gateway returns 502 for WS connects; main service unaffected | No |
| main service crash | Gateway routes to unhealthy backend; other services continue | No |
| app-management crash | Container listing fails; storage, user, message-bus unaffected | No |
| local-storage crash | Disk stats missing from UI; all other services unaffected | No |
| user-service crash | Auth fails; gateway rejects requests; other services unaffected | No |
| job-engine crash | Background jobs halt; all live services continue | No |
| gateway crash | All external traffic blocked; internal service-to-service OK | Partial |

---

## Database Isolation

Each service owns exactly one SQLite database file:

| Service | Database |
|---------|----------|
| main | `/var/lib/6dainas/db/main.db` |
| message-bus | `/var/lib/6dainas/db/event-engine-v3.db` |
| user-service | `/var/lib/6dainas/db/users.db` |
| app-management | `/var/lib/6dainas/db/apps.db` |
| local-storage | `/var/lib/6dainas/db/storage.db` |

No cross-service SQLite access. A WAL corruption in one database cannot affect others.

---

## WriteQueue Isolation

Each service that uses `runtimedb.WriteQueue` has its own instance. A blocked queue in one service does not block writes in another.

- `ErrQueueStopped` propagates to the calling service's request handler as HTTP 503
- Other services' queues continue unaffected

---

## Consensus Authority Isolation

`ConsensusAuthority` is process-local. State version disagreements between services are detected via `Reconcile()` but do not block operation. Each service can continue with its local state version while reconciliation is pending.

---

## Circuit Breaker (Rclone)

The Rclone mount uses a 3-strike exponential backoff (StateHealthy → StateUnhealthy). An unhealthy Rclone does not affect the main runtime; the `runtime/live` endpoint reports rclone status separately.

---

## Conclusion

Service isolation is confirmed. No cascade failure scenarios identified. Gateway crash is the only partial cascade (external traffic only; internal services continue). Recommend adding an internal service mesh or sidecar health proxy in a future sprint for full isolation even on gateway failure.
