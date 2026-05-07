# Degraded Mode Operation Report — v2.1.0 Sprint.28

**Date:** 2026-05-07

---

## Overview

Validates that 6DAiNAS-OS continues to serve core functions when individual subsystems fail or become unavailable.

---

## Degraded Mode Scenarios

### Scenario A — Message-Bus Unavailable

**Core functions available:**
- System health endpoint (`/v1/health`)
- User authentication
- App management (container listing, install, remove)
- Local storage stats

**Degraded:**
- Real-time events not delivered to UI (WebSocket disconnected)
- Event replay unavailable
- AI telemetry events not propagated

**Recovery:** Automatic on message-bus restart. WebSocket clients reconnect via exponential backoff.

---

### Scenario B — SQLite Write Queue Saturated

**Behaviour (v2.1.0):**
- `WriteQueue.Submit()` returns timeout error after 10s
- HTTP handler propagates 503 to client
- Write queue drains naturally as backlog clears
- Subsequent requests succeed normally

**Before Fix (v2.0.0):** Callers blocked indefinitely → goroutine accumulation → OOM.

---

### Scenario C — OTA In Progress (Partial Upgrade)

**Behaviour:**
- Services continue running on `/opt/6dainas-current` symlink
- New version staged in `/opt/6dainas-staging`
- Health gate checks for 60s before commit
- On gate failure: automatic rollback to `/opt/6dainas-prev`

**Degraded during OTA:**
- Service restart (5–15 seconds downtime during commit phase)
- WebSocket clients reconnect after restart

---

### Scenario D — Rclone Mount Failed

**Behaviour:**
- Circuit breaker enters `StateUnhealthy` after 3 failures
- `runtime/live` endpoint reports rclone unhealthy
- NAS file serving via rclone unavailable
- All other services unaffected

---

### Scenario E — AI Telemetry EMA Cold Start

**Behaviour:**
- First 5 samples: z-score detection disabled (insufficient history)
- Samples 6+: normal anomaly detection active
- No false positives during warm-up

---

## Core Availability SLA

| Function | Available in Degraded Mode |
|----------|---------------------------|
| HTTP health endpoint | Always |
| User auth | Yes (unless user-service down) |
| App management | Yes (unless app-management down) |
| Real-time events | No (requires message-bus) |
| Storage stats | Yes (unless local-storage down) |
| OTA upgrade | Yes (degraded: fallback to prev) |

---

## Conclusion

6DAiNAS-OS satisfies degraded-mode operation requirements. Critical path services remain available when auxiliary services fail. Write queue timeout (Fix 6) eliminates the main degraded-mode escalation path from queue saturation to OOM.
