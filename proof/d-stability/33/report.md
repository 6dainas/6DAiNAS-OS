## #33 [REL-13] Add graceful shutdown to every service

### What was wrong
- **No signal handling in five services.** user-service, core-api, storage-service, app-management and message-bus ended with `err = s.Serve(listener); if err != nil { panic(err) }` and didn't handle signals. SIGTERM from `systemctl stop`, an update or a reboot killed them at once:
  - in-flight requests got an empty reply;
  - deferred cleanup never ran (message-bus `repository.Close`, cron `Stop`).
- **Gateway shutdown was incomplete.** The gateway caught SIGTERM, but:
  - it called `_gateway.Shutdown(context.Background())` with no timeout, and only on the main gateway server;
  - its static-web `OnStart` hook blocked forever in `Serve`;
  - the management and static servers were never shut down.

### What changed
- `pkg/platform/lifecycle.go` (new):
  - `SignalContext()` wraps `signal.NotifyContext` for SIGTERM and SIGINT.
  - `ServeUntilShutdown(ctx, timeout, listeners...)` serves several listeners and, when the context ends or one listener fails, shuts all of them down.
  - `ShutdownServers` shuts servers down in parallel with a timeout and force-closes what is still busy at the deadline.
  - `ShutdownTimeout` is 20 s, under systemd's default 90 s `TimeoutStopSec`.
- `services/message-bus/main.go`:
  - both the TCP and the unix-socket server are shut down;
  - the signal context stops the bus workers (the subscriptions close, so the websocket clients and the YSK listener return);
  - the deferred `repository.Close` now runs.
- `services/{user-service,core-api,storage-service,app-management}/main.go` use the signal context and `ServeUntilShutdown`. storage-service's uevent monitor gets the signal context, and the cron jobs stop through `defer`.
- `services/gateway/main.go`:
  - `fx` `OnStop` hooks shut down the management, gateway and static servers;
  - static web serves in the background instead of blocking `OnStart`;
  - `main` waits for the signal, then calls `app.Stop` with the timeout;
  - a port change stops the old gateway with the timeout.
- Serve errors still exit non-zero (logged instead of a panic), so `Restart=always` restarts the service.
- Tests: `pkg/platform/lifecycle_test.go`.

### Proof
- `before.txt` (origin/main, real gateway and message-bus binaries in a temp root): a POST whose body trickles in over 2 s, with SIGTERM to the message bus 0.5 s in. The bus dies with **exit status 143 after 9 ms**, the client gets `curl: (52) Empty reply from server`, and no shutdown is logged.
- `after.txt`:
  - The same script on this branch: the bus waits for the request (**HTTP 200**), logs "ysk event subscription closed" and "MessageBus service stopped", and **exits 0 after 1.6 s**. The gateway runs all three OnStop hooks and logs "Gateway stopped".
  - The unit tests pass with `-race`: an in-flight request survives a real SIGTERM, a stuck request is cut off at the timeout (bounded), both TCP and unix listeners close, and a failing listener stops the others.
  - `go build` and `go vet` pass for all six main packages, and `gofmt` is clean.

### Status: partial
The done-when criterion, "SIGTERM drains in-flight requests within a bounded time in every service", is met for HTTP requests in all six services.

What remains: background jobs that request handlers start with `context.Background()` (for example app-management compose install, update and uninstall goroutines in `route/v2/compose_app.go` and `service/compose_app.go`, and core-api file-copy tasks) are not tracked or awaited. On SIGTERM they are still cut off when the process exits after the drain. Fixing this needs a job registry (start, track, wait with a deadline, and preferably resumable installs) threaded through those handlers. That's best done together with the core-api file API work owned by another agent.

### Still to verify on a device
- Run `systemctl stop 6dainas-local-storage` during a format and `systemctl stop 6dainas` during an upload. The request should complete if it finishes within 20 s. `journalctl` should show "... stopped", and the unit should end with status 0 (not `SIGKILL` or `status=2/INVALIDARGUMENT` from a panic).
- `systemctl restart 6dainas-gateway`: the UI should come back, the PID and URL files should be cleaned up, and no "address already in use" should appear.
- Reboot: shutdown should not wait the full 90 s on any 6DAiNAS unit.
- Only the gateway and the message bus were run as real binaries here. The other four services need a database, Docker or disks, and were verified by build, vet and the shared, tested helper.
