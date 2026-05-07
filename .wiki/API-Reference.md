# API Reference

> Base URL: `http://<your-nas-ip>` (gateway port 80)
> Auth: JWT in `6dainas_access_token` cookie or `Authorization: Bearer <token>` header

---

## System Endpoints (No Authentication Required)

### GET /v1/system/health

Returns health status for all 7 services.

```bash
curl http://localhost/v1/system/health
```

```json
{
  "gateway": "healthy",
  "main": "healthy",
  "message_bus": "healthy",
  "user_service": "healthy",
  "app_management": "healthy",
  "local_storage": "healthy",
  "job_engine": "healthy"
}
```

---

### GET /v1/system/deep-health

10-domain deep health check. Returns HTTP 200 (all healthy), 206 (some degraded), or 503 (critical failure).

```bash
curl -sv http://localhost/v1/system/deep-health
```

```json
{
  "overall": "healthy",
  "domains": {
    "gateway": { "status": "healthy", "latency_ms": 2 },
    "websocket": { "status": "healthy", "active_connections": 47 },
    "storage_metrics": { "status": "healthy", "disk_count": 2 },
    "auth_refresh": { "status": "healthy" },
    "docker": { "status": "healthy", "version": "26.1.0" },
    "event_bus": { "status": "healthy", "queue_depth": 0 },
    "subscribers": { "status": "healthy", "active": 12 },
    "runtime_sync": { "status": "healthy" },
    "disk_metrics": { "status": "healthy" },
    "message_latency": { "status": "healthy", "p99_ms": 45 }
  },
  "checked_at": 1746637200000
}
```

---

### GET /v1/system/runtime

Runtime status and service restart counts.

```bash
curl http://localhost/v1/system/runtime
```

```json
{
  "services": {
    "main": { "status": "healthy", "restarts": 0 },
    "message_bus": { "status": "healthy", "restarts": 1 }
  },
  "degraded": false,
  "sampled_at": 1746637200000
}
```

---

### GET /v1/system/runtime/live

Real-time event bus, WebSocket, and storage metrics (Sprint.26).

```bash
curl http://localhost/v1/system/runtime/live
```

```json
{
  "event_bus": {
    "queue_depth": 0,
    "dispatched_total": 12840,
    "dup_rejected": 12,
    "dedup_cache_size": 847,
    "replay_queue_depth": 0,
    "replay_duration_ms": 3
  },
  "websocket": {
    "active_subscribers": 47,
    "stale_removed_total": 3
  },
  "storage": {
    "rclone_state": "healthy",
    "rclone_restarts": 0
  },
  "sampled_at_ms": 1746637200000
}
```

---

### GET /v1/system/runtime-observability

V2 observability snapshot. 8 sections, 15 atomic counters. Sprint.27.

```bash
curl http://localhost/v1/system/runtime-observability
```

```json
{
  "tracing": {
    "active_traces": 4,
    "total_spans": 18420,
    "avg_latency_ms": 12
  },
  "replay": {
    "queue_depth": 0,
    "last_duration_ms": 3,
    "missing_events": 0
  },
  "websocket": {
    "active_connections": 47,
    "p99_latency_ms": 45
  },
  "hydration": {
    "avg_ms": 8,
    "stale_rejections": 2
  },
  "mutations": {
    "total": 12840,
    "rejected_stale": 12
  },
  "anomalies": {
    "duplicate_events": 0,
    "gap_events": 3
  },
  "kernel": {
    "generation": 7
  },
  "sampled_at_ms": 1746637200000
}
```

---

### GET /v1/system/node

Stable node identity (cluster foundation).

```bash
curl http://localhost/v1/system/node
```

```json
{
  "node_id": "a3f2b1c9d4e5f6a7",
  "hostname": "my-nas",
  "role": "standalone",
  "started_at": 1746637000000,
  "version": "v2.0.0"
}
```

---

### GET /v1/system/storage-monitor

Storage ring buffer (144 samples), RAID status, alert callbacks.

```bash
curl http://localhost/v1/system/storage-monitor
```

```json
{
  "current": {
    "path": "/DATA",
    "total_bytes": 4000000000000,
    "used_bytes": 1200000000000,
    "used_percent": 30.0
  },
  "history": [...],
  "raid": { "status": "clean", "array": "/dev/md0" },
  "alerts": []
}
```

---

### GET /ping

Readiness probe. Returns `pong`.

---

### GET /metrics

Prometheus metrics in text format 0.0.4. All 7 services instrument HTTP request counts, latency histograms, and custom runtime counters.

---

## Authentication Endpoints

### POST /v1/users/init

First-time setup — creates the admin user. Returns `409` if users already exist.

```bash
curl -X POST http://localhost/v1/users/init \
  -H "Content-Type: application/json" \
  -d '{"username": "admin", "password": "strongpassword"}'
```

```json
{
  "success": 0,
  "message": "ok",
  "data": {
    "token": "eyJ...",
    "expire": "2026-05-08T00:00:00Z"
  }
}
```

---

### POST /v1/users/login

```bash
curl -X POST http://localhost/v1/users/login \
  -H "Content-Type: application/json" \
  -d '{"username": "admin", "password": "yourpassword"}'
```

Sets `6dainas_access_token` httpOnly cookie. Returns JWT in body too for API clients.

---

### GET /v1/users/current

Returns current authenticated user info.

```bash
curl http://localhost/v1/users/current \
  -H "Authorization: Bearer <token>"
```

---

## System Management (Authenticated)

### GET /v1/sys/version/current

```bash
curl http://localhost/v1/sys/version/current \
  -H "Authorization: Bearer <token>"
# → "v2.0.0"
```

### GET /v1/sys/version/check

Checks GitHub releases API for a newer version.

```json
{
  "current": "v2.0.0",
  "latest": "v2.1.0",
  "has_update": true,
  "release_notes": "..."
}
```

### POST /v1/sys/update

Triggers the OTA upgrade job asynchronously.

```bash
curl -X POST http://localhost/v1/sys/update \
  -H "Authorization: Bearer <token>"
```

### GET /v1/sys/update/status

```json
{
  "running": true,
  "stage": "HEALTHGATE",
  "progress_pct": 75,
  "log": ["Stage 6: checking health...", "HTTP 200 received"]
}
```

---

## Job Engine (Authenticated)

### GET /v1/jobs

```json
{
  "success": 0,
  "data": [
    {
      "id": "job-abc123",
      "type": "app.install",
      "status": "running",
      "progress": 45,
      "created_at": 1746637100000
    }
  ]
}
```

### POST /v1/jobs

```bash
curl -X POST http://localhost/v1/jobs \
  -H "Authorization: Bearer <token>" \
  -H "Content-Type: application/json" \
  -d '{"type": "storage.scan", "payload": {"path": "/DATA"}}'
```

### DELETE /v1/jobs/:id/cancel

### GET /v1/jobs/:id/logs

---

## WebSocket Events

### Subscribe

```
ws://your-nas-ip/v1/message-bus/subscribe?source=sys.disk&events=health,io
```

Each message is a JSON event object:

```json
{
  "event_id": "018f4d2a3b1c-deadbeef1234abcd",
  "correlation_id": "018f4d2a3b1c-deadbeef1234abcd",
  "source_node": "sys.disk",
  "sequence": 1042,
  "timestamp": 1746637200000,
  "type": "sys.disk/health",
  "data": { "device": "/dev/sda", "state": "present" }
}
```

Heartbeat frames (every 30s):

```json
{ "type": "heartbeat", "timestamp": 1746637200000 }
```

### Publish

```bash
curl -X POST http://localhost/v1/message-bus/publish \
  -H "Authorization: Bearer <token>" \
  -H "Content-Type: application/json" \
  -d '{
    "source_id": "my.service",
    "name": "health",
    "data": {"status": "ok"}
  }'
```

---

## Error Response Format

All errors follow:

```json
{
  "success": <error_code>,
  "message": "human readable message",
  "data": null
}
```

| Code | Meaning |
|------|---------|
| 0 | Success |
| 500 | Internal error |
| 401 | Unauthorized |
| 403 | Forbidden (RBAC) |
| 404 | Not found |
| 409 | Conflict (already exists) |
| 429 | Rate limited |
