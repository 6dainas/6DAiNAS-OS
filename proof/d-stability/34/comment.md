## ✅ Fixed — completion report

| | |
|---|---|
| **Status** | Completed (fix committed and pushed) |
| **Reported at** | 2026-11-01 21:09:30 UTC · 2026-11-02 02:39:30 IST |
| **Commit** | [`d5685ef`](https://github.com/6dainas/6DAiNAS-OS/commit/d5685ef7682d549978de04d4c893e8701f1f7303) (committed 2026-11-01T20:58:57+00:00) |
| **Branch** | [`fix/p1-stability`](https://github.com/6dainas/6DAiNAS-OS/tree/fix/p1-stability). Ships to users once merged into `main` and released. |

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

### Raw output
<details><summary>Before (on <code>main</code>)</summary>

```
$ bash reregister_demo.sh   # real gateway + message-bus binaries built from origin/main 91e4e1a
== before (origin/main 91e4e1a) ==
1. bus started 15 s before the gateway: EXITED with status 2 -> panic: open /tmp/claude-0/-home-user-6dainas-os/ee49e82d-2a74-5516-84f6-473234a9d9c4/scratchpad/demo-nnMR/run/management.url: no such file or directory
   (bus started again by hand, as systemd's Restart=always would)
2. gateway started; bus routes registered at the gateway? yes, after 0 s
3. gateway restarted on a new management port with an empty route table; bus routes back? NO (waited 60 s)
   bus log lines about registration:

$ cd services/message-bus && go test -race -count=1 -v ./repository/   # origin/main, fresh install without <DBPath>/db
=== RUN   TestNewDatabaseRepositoryCreatesMissingDirectories

[error] failed to initialize database, got error unable to open database file: out of memory (14)
    repository_db_test.go:20: first boot: unable to open database file: out of memory (14)
--- FAIL: TestNewDatabaseRepositoryCreatesMissingDirectories (0.01s)
FAIL
FAIL	github.com/IceWhaleTech/CasaOS-MessageBus/repository	0.040s
FAIL

$ cd services/user-service && go test -race -count=1 -v -run TestEventListen ./route/   # origin/main (test adapted only to call EventListen() without a context)
# EventListen gave up by itself after exactly 1000 connections (~1 s, since read errors reconnect without delay)
=== RUN   TestEventListenReceivesLargeEventsAndDoesNotLeakConnections
    event_listen_test.go:120: 99 file descriptors still open after 1000 reconnects: connections are leaked
    event_listen_test.go:124: stored 0 events from 1000 connections; events over 1 KB were dropped
--- FAIL: TestEventListenReceivesLargeEventsAndDoesNotLeakConnections (1.35s)
FAIL
FAIL	github.com/IceWhaleTech/CasaOS-UserService/route	1.399s
FAIL
```
</details>

<details><summary>After (this fix)</summary>

```
$ bash reregister_demo.sh   # same script, binaries built from fix/p1-stability
== after (fix/p1-stability) ==
1. bus started 15 s before the gateway: still running
2. gateway started; bus routes registered at the gateway? yes, after 0 s
3. gateway restarted on a new management port with an empty route table; bus routes back? yes, after 6 s
   bus log lines about registration:
     gateway routes: attempt 2 failed, retrying in 2s
     gateway routes: attempt 3 failed, retrying in 4s
     gateway routes: attempt 4 failed, retrying in 8s
     gateway routes: registered with http://127.0.0.1:44353
     gateway routes: address changed from http://127.0.0.1:44353 to http://127.0.0.1:43105, registering again
     gateway routes: registered with http://127.0.0.1:43105

$ cd pkg/platform && go test -race -count=1 -v -run "KeepRegistered|Retry|ReadAddress" .
=== RUN   TestKeepRegisteredSurvivesLateStartAndRestart
--- PASS: TestKeepRegisteredSurvivesLateStartAndRestart (0.12s)
=== RUN   TestRetryBacksOffAndStopsOnCancel
--- PASS: TestRetryBacksOffAndStopsOnCancel (0.03s)
=== RUN   TestReadAddress
--- PASS: TestReadAddress (0.00s)
PASS
ok  	github.com/6dainas/6DAiNAS-OS/pkg/platform	1.276s

$ cd services/message-bus && go test -race -count=1 -v ./repository/
=== RUN   TestNewDatabaseRepositoryCreatesMissingDirectories
--- PASS: TestNewDatabaseRepositoryCreatesMissingDirectories (0.15s)
PASS
ok  	github.com/IceWhaleTech/CasaOS-MessageBus/repository	1.184s

$ cd services/user-service && go test -race -count=1 -v -run TestEventListen ./route/
=== RUN   TestEventListenReceivesLargeEventsAndDoesNotLeakConnections
--- PASS: TestEventListenReceivesLargeEventsAndDoesNotLeakConnections (0.42s)
PASS
ok  	github.com/IceWhaleTech/CasaOS-UserService/route	1.458s

$ vet / build
gofmt -l pkg services: clean
go build ./... and go vet . ./service/ ok for gateway, message-bus, user-service, storage-service, app-management, core-api
(core-api ./service: only the known pre-existing notify.go copylocks warning, #54)
go vet ./... ok for pkg/platform; go vet ./route/ ok for user-service; go vet ./repository/ ok for message-bus
```
</details>

### 📸 Evidence: before → after

**Before — vulnerable (`main` @ `0bce40d`)**

![Issue #34 before the fix](https://github.com/6dainas/6DAiNAS-OS/blob/ec6c882d5fb481e61fdcb85d61fa8be952c6dae8/issue-34/before.png?raw=true)

**After — fixed (`fix/audit-p0`)**

![Issue #34 after the fix](https://github.com/6dainas/6DAiNAS-OS/blob/ec6c882d5fb481e61fdcb85d61fa8be952c6dae8/issue-34/after.png?raw=true)

<details><summary>Animated before → after (GIF)</summary>

![Issue #34 before and after](https://github.com/6dainas/6DAiNAS-OS/blob/ec6c882d5fb481e61fdcb85d61fa8be952c6dae8/issue-34/before-after.gif?raw=true)

</details>

<sub>Images are stored on the [`audit/evidence`](https://github.com/6dainas/6DAiNAS-OS/tree/ec6c882d5fb481e61fdcb85d61fa8be952c6dae8/issue-34) branch (commit `ec6c882`) and show real command output recorded while fixing this issue.</sub>

<sub>Engineering was done by a Claude subagent working on the P1 batch; the coordinating session reviewed the commit and test output before posting this report.</sub>
