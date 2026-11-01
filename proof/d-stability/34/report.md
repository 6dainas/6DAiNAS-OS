## #34 [REL-14] Retry and re-register with the gateway and message bus; fix first-boot ordering

### What was wrong
- **One-shot registration.** Services registered gateway routes once at startup and panicked on failure. Event types were registered with at most 10 tries over 10 s, or only once in app-management. `external.NewManagementService` (CasaOS-Common) waited only 10 s for the gateway's address file before the service panicked, and then kept that first address for good. As a result:
  - if the gateway or the bus started late, services crashed or silently skipped registration;
  - if the gateway or the bus restarted later (always on a new random port), routes and event types stayed missing until every service was restarted by hand.
- **Message-bus first boot.** The message bus created only its runtime DB directory, with mode 0777, and opened `<DBPath>/db/message-bus.db` before anything created `db/`. A fresh install failed its first boot with sqlite's "unable to open database file".
- **user-service event listener.** It read `ws.Read` into a 1 KB buffer, so larger events were cut and dropped as invalid JSON. It used `defer ws.Close()` inside the retry loop, leaking one connection per reconnect, and gave up for good after 1000 attempts. Because read errors reconnect with no delay, that took about 1 s.

### What changed
- `pkg/platform/registration.go` (new):
  - `Retry`: exponential backoff, 1 s doubling to 30 s, cancellable.
  - `ReadAddress`: reads a service's published address.
  - `KeepRegistered(ctx, what, addressFile, register)`: retries until registered, then checks every 5 s and registers again when the published address changes. It stops with the service's signal context from #33.
  - `RegisterGatewayRoutes`: POSTs to `/v1/gateway/routes` at the current management address. It goes through `http.DefaultTransport`, so the #4 service token is still sent.
- The `main.go` of message-bus, user-service, core-api, storage-service and app-management registers routes (`management.url`) and event types (`message-bus.url`) through `KeepRegistered` in the background, logging to the service log. storage-service's `RegMsg` now registers all its event types in one idempotent call.
- `services/{user-service,storage-service,app-management,core-api}/service/gateway_lazy.go` (new):
  - `Gateway()` returns a `lazyGateway` that looks the gateway up on each call;
  - `NewService` no longer blocks or panics when the gateway is absent;
  - core-api's `ChangePort` and `GetPort` follow a restarted gateway.
- `services/message-bus/repository/repository_db.go`: `MkdirAll` for both DB directories, mode 0755 instead of 0777.
- `services/user-service/route/event_listen.go`:
  - `EventListen(ctx)` is split into a reconnect loop with backoff and `listenOnce`;
  - `listenOnce` reads whole messages with `websocket.Message.Receive`, always closes its connection, and closes it on cancel through `context.AfterFunc`;
  - it keeps `websocket.NewConfig` + `platform.SetServiceTokenHeader` and now dials with `Config.DialContext`, the context-aware form of `DialConfig`.
- Tests:
  - `pkg/platform/registration_test.go`;
  - `services/message-bus/repository/repository_db_test.go`;
  - `services/user-service/route/event_listen_test.go`.

### Proof
- `before.txt` (origin/main):
  - **End to end** with the real binaries: the bus started 15 s before the gateway **panicked** (`open .../management.url: no such file or directory`, exit 2). After the gateway restarted with an empty route table, the bus routes **never came back** (waited 60 s).
  - The first-boot test fails: `unable to open database file: out of memory (14)`, sqlite's error for a missing directory.
  - The listener test: **0 of 1000** 4 KB events stored, **99 file descriptors leaked**, and the listener gave up after exactly 1000 connections.
- `after.txt`:
  - The same end-to-end script: the bus keeps running while the gateway is missing, retrying at 1, 2, 4 and 8 s, and registers once the gateway is up. After the gateway restart it logs "address changed ... registering again", and the routes are back **6 s** later.
  - The platform, repository and listener tests pass with `-race`: every event is stored whole, no descriptor leaks, and the listener stops on cancel.
  - The full module test loop, run as in CI minus the known environment-only tests, gives 33 packages ok and 0 failures.

### Still to verify on a device
- **Fresh install first boot:**
  - `/var/lib/6dainas-os/db/message-bus.db` should be created and `6dainas-message-bus` should come up without a restart;
  - `stat /var/run/6dainas-os` should not be world-writable (`MkdirAll` doesn't change an existing directory, so the installer's mode decides).
- **Restarts:**
  - `systemctl restart 6dainas-gateway`: within about 5 s every service's routes should be back (UI pages under `/v1/...` and `/v2/...` load) without restarting the other services.
  - `systemctl restart 6dainas-message-bus`: event types should be re-registered and user-service should log "subscribed to ..." again. Disk-added events (now over 1 KB as well) should appear in the notification list.
- Unit ordering (`After=`) is unchanged. Startup no longer depends on it for correctness, only for speed. `Wants=` and start-limit tuning are left to #44.
- Small inaccuracy in the commit message: its bullet list names "gateway" among the services that register through `KeepRegistered`. The gateway registers its own routes internally and wasn't changed for #34.
