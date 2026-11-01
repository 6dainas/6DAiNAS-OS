## 🟡 Partly fixed — progress report

| | |
|---|---|
| **Status** | **Partial**: the parts that can be verified here are done; see what remains below. The issue stays open. |
| **Reported at** | 2026-11-01 21:09:28 UTC · 2026-11-02 02:39:28 IST |
| **Commit** | [`e3403b9`](https://github.com/6dainas/6DAiNAS-OS/commit/e3403b9e28ec1ed13273a18c06cd9a5fe14f0d02) (committed 2026-11-01T20:47:07+00:00) |
| **Branch** | [`fix/p1-stability`](https://github.com/6dainas/6DAiNAS-OS/tree/fix/p1-stability). Ships to users once merged into `main` and released. |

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

### Raw output
<details><summary>Before (on <code>main</code>)</summary>

```
$ grep -n "Serve(listener)|signal.Notify" services/*/main.go   # origin/main 91e4e1a: only the gateway handles SIGTERM
services/app-management/main.go:194:	err = s.Serve(listener) // not using http.serve() to fix G114: Use of net/http serve function that has no support for setting timeouts (see https://github.com/securego/gosec)
services/core-api/main.go:234:	err = s.Serve(listener) // not using http.serve() to fix G114: Use of net/http serve function that has no support for setting timeouts (see https://github.com/securego/gosec)
services/gateway/main.go:150:	signal.Notify(kill, syscall.SIGTERM, syscall.SIGINT)
services/gateway/main.go:217:					err := managementServer.Serve(listener)
services/gateway/main.go:323:			return staticServer.Serve(listener)
services/gateway/main.go:349:		err := gatewayNew.Serve(listener)
services/message-bus/main.go:199:		err := server.Serve(listener)
services/message-bus/main.go:204:		err := socketServer.Serve(socketListener)
services/storage-service/main.go:230:	err = server.Serve(listener)
services/user-service/main.go:195:	err = s.Serve(listener) // not using http.serve() to fix G114: Use of net/http serve function that has no support for setting timeouts (see https://github.com/securego/gosec)

$ bash sigterm_demo.sh (real gateway + message-bus binaries built from origin/main; a POST whose body trickles in over 2 s, SIGTERM to the bus 0.5 s in)
== before (origin/main 91e4e1a) ==
message-bus listening at http://127.0.0.1:42365
message-bus: SIGTERM while a request was in flight -> process exit status 143 after 9 ms
  in-flight request: curl exit 52, HTTP 100 curl: (52) Empty reply from server
  message-bus log after SIGTERM:
gateway: SIGTERM -> process exit status 0 after 4 ms
  gateway log after SIGTERM:
    info	A gateway is stopped
```
</details>

<details><summary>After (this fix)</summary>

```
$ bash sigterm_demo.sh (same script, binaries built from fix/p1-stability)
== after (fix/p1-stability) ==
message-bus listening at http://127.0.0.1:42667
message-bus: SIGTERM while a request was in flight -> process exit status 0 after 1609 ms
  in-flight request: curl exit 0, HTTP 200 
  message-bus log after SIGTERM:
    info	ysk event subscription closed
    info	MessageBus service stopped
gateway: SIGTERM -> process exit status 0 after 3 ms
  gateway log after SIGTERM:
    info	Stopping gateway...
    	main.run.func6() executing (caller: main.run)
    	main.run.func6() called by main.run ran successfully in 160.14µs
    	main.run.func4() executing (caller: main.run)
    info	A gateway is stopped
    	main.run.func4() called by main.run ran successfully in 194.562µs
    	main.run.func2() executing (caller: main.run)
    	main.run.func2() called by main.run ran successfully in 56.506µs
    info	Gateway stopped

$ cd pkg/platform && go test -race -count=1 -v -run ServeUntilShutdown .   # real SIGTERM to the test process
=== RUN   TestServeUntilShutdownDrainsInFlightRequestOnSIGTERM
--- PASS: TestServeUntilShutdownDrainsInFlightRequestOnSIGTERM (0.53s)
=== RUN   TestServeUntilShutdownIsBounded
--- PASS: TestServeUntilShutdownIsBounded (0.20s)
=== RUN   TestServeUntilShutdownStopsEveryListener
--- PASS: TestServeUntilShutdownStopsEveryListener (0.01s)
=== RUN   TestServeUntilShutdownReturnsServeError
--- PASS: TestServeUntilShutdownReturnsServeError (0.00s)
PASS
ok  	github.com/6dainas/6DAiNAS-OS/pkg/platform	1.757s

$ go vet / go build for every service main package; gofmt -l
pkg/platform: go vet ./... ok
gateway: go build ./... && go vet . (main package) ok
message-bus: go build ./... && go vet . (main package) ok
user-service: go build ./... && go vet . (main package) ok
storage-service: go build ./... && go vet . (main package) ok
app-management: go build ./... && go vet . (main package) ok
core-api: go build ./... && go vet . (main package) ok
```
</details>

### 📸 Evidence: before → after

**Before — vulnerable (`main` @ `0bce40d`)**

![Issue #33 before the fix](https://github.com/6dainas/6DAiNAS-OS/blob/ec6c882d5fb481e61fdcb85d61fa8be952c6dae8/issue-33/before.png?raw=true)

**After — fixed (`fix/audit-p0`)**

![Issue #33 after the fix](https://github.com/6dainas/6DAiNAS-OS/blob/ec6c882d5fb481e61fdcb85d61fa8be952c6dae8/issue-33/after.png?raw=true)

<details><summary>Animated before → after (GIF)</summary>

![Issue #33 before and after](https://github.com/6dainas/6DAiNAS-OS/blob/ec6c882d5fb481e61fdcb85d61fa8be952c6dae8/issue-33/before-after.gif?raw=true)

</details>

<sub>Images are stored on the [`audit/evidence`](https://github.com/6dainas/6DAiNAS-OS/tree/ec6c882d5fb481e61fdcb85d61fa8be952c6dae8/issue-33) branch (commit `ec6c882`) and show real command output recorded while fixing this issue.</sub>

<sub>Engineering was done by a Claude subagent working on the P1 batch; the coordinating session reviewed the commit and test output before posting this report.</sub>
