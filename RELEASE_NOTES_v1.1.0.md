# 6DAiNAS-OS v1.1.0 — Runtime Stabilization & Production Hardening

**Released:** 2026-05-07  
**Tag:** `v1.1.0`  
**Branch:** `main`

---

## Summary

v1.1.0 is a production hardening release. No new features. All changes target fault tolerance, graceful shutdown, and WebSocket reliability. The system no longer crash-loops on any recoverable runtime error.

---

## What Changed

### Graceful Shutdown (all 5 services)

All services now handle `SIGTERM`/`SIGINT` correctly:

- Signal channel `quit` blocks `main()` instead of `panic()` on `Serve()` exit
- `errors.Is(err, http.ErrServerClosed)` guard prevents normal shutdown from triggering the error path
- 15-second graceful shutdown context on all HTTP servers
- Address files (`/run/6dainas/*.address`) cleaned up on exit
- `services/gateway`: `os.Exit(1)` inside fx lifecycle goroutines replaced with `shutdowner.Shutdown(fx.ExitCode(1))` for ordered teardown

### HTTP Server Timeouts

All servers now enforce:

```
ReadHeaderTimeout: 5s   (Slowloris prevention — was already set on some)
ReadTimeout:      30s   (was missing)
WriteTimeout:     60s   (was missing)
IdleTimeout:      90s   (was missing)
```

Note: WebSocket connections are not affected — `ws.UpgradeHTTP` hijacks the TCP connection before any timeouts apply.

### WebSocket Channel Buffers

`services/message-bus` event and action websocket services:

| Channel | Before | After |
|---------|--------|-------|
| Subscriber (per client) | `make(chan ..., 1)` | `make(chan ..., 64)` |
| Inbound (publisher → dispatcher) | `make(chan ...)` (unbuffered) | `make(chan ..., 256)` |

### WebSocket Backpressure Logging

Silent `default: // drop event` cases in `Publish()`, `Trigger()`, and the dispatch loop are now logged at `WARN` level:

```
event dropped — inbound channel full  {source_id: "local-storage", name: "disk:added"}
event dropped — subscriber channel full  {source_id: "local-storage", name: "disk:added"}
```

Heartbeat drops are not logged (best-effort, no operational value).

### WebSocket Write Deadlines

`api_route_event.go` now calls `conn.SetWriteDeadline(time.Now().Add(10 * time.Second))` before every `wsutil.WriteServerText` and `wsutil.WriteServerMessage` call. A hung client can no longer block the event dispatch goroutine indefinitely.

### Rate Limiter Memory Leak Fix

`services/gateway/route/management_route.go`: The per-IP `*rate.Limiter` map had no cleanup, growing unboundedly. An hourly cleanup goroutine (matching the existing one in `static_route.go`) now resets the map.

### EventListen Context Propagation (user-service)

`EventListen()` now accepts `context.Context`. Both the outer reconnect loop and inner read loop check `ctx.Done()`. The reconnect sleep uses `select { case <-ctx.Done(): return / case <-time.After(1s): }` so shutdown is immediate.

### SQLite Singleton Fix (user-service)

`GetDb()` had a TOCTOU race (`if gdb != nil { return gdb }` without a lock). Replaced with `sync.Once`. Connection pool improved:

- `SetMaxIdleConns(1)` (down from 10)
- `SetConnMaxIdleTime(30s)` (down from 1000s)
- `SetConnMaxLifetime(5m)` (new)
- `PRAGMA busy_timeout=5000` (prevents immediate `SQLITE_BUSY` errors)

### sync.Mutex Copy Fix (services/main)

`notify.go` had a `go vet` error: `GetList()` used a value receiver on a struct containing `sync.Map` (which embeds `sync.Mutex`), causing a lock-by-value copy. Fixed by switching to pointer receivers and returning `*syncmap.Map`.

---

## Files Changed

| Service | File | Change |
|---------|------|--------|
| message-bus | `main.go` | Graceful shutdown, HTTP timeouts, ErrServerClosed guard |
| message-bus | `service/event_service_websocket.go` | Buffer 1→64 (subscriber), unbuffered→256 (inbound), backpressure logging |
| message-bus | `service/action_service_websocket.go` | Buffer 1→64 (subscriber), unbuffered→256 (inbound), backpressure logging |
| message-bus | `route/api_route_event.go` | Write deadlines (10s) on all ws writes |
| user-service | `main.go` | Graceful shutdown, context for EventListen, address file cleanup |
| user-service | `route/event_listen.go` | Context propagation, `break` on read error, instant-stop reconnect sleep |
| user-service | `pkg/sqlite/db.go` | sync.Once, connection pool tuning, busy_timeout pragma |
| services/main | `main.go` | Graceful shutdown, address file cleanup |
| services/main | `service/notify.go` | Pointer receivers, *syncmap.Map return |
| gateway | `main.go` | fx.Shutdowner replacing os.Exit in lifecycle goroutines |
| gateway | `route/management_route.go` | Hourly rate-limiter map cleanup |
| local-storage | `main.go` | Removed os.Exit(1) on serveErr; falls through to graceful shutdown |

---

## Build Validation

```
go build ./services/message-bus/...    → OK
go build ./services/user-service/...   → OK
go build ./services/main/...           → OK
go build ./services/gateway/...        → OK
go build ./services/local-storage/...  → OK
go build ./services/app-management/... → OK
go vet  ./services/message-bus/...     → OK (no issues)
go vet  ./services/user-service/...    → OK (no issues)
go vet  ./services/main/...            → OK (no issues)
go vet  ./services/gateway/...         → OK (no issues)
go vet  ./services/local-storage/...   → OK (no issues)
```

---

## Upgrade Notes

Drop-in upgrade. No configuration changes required. No database migrations. Restart all services after upgrade.

```bash
curl -fsSL https://install.6dainas.cloud | sudo bash -s -- --upgrade
```

---

*Release notes generated by Claude Code (claude-sonnet-4-6)*
