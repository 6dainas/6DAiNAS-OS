## ✅ Fixed — completion report

| | |
|---|---|
| **Status** | Completed (fix committed and pushed) |
| **Reported at** | 2026-11-01 20:33:36 UTC · 2026-11-02 02:03:36 IST |
| **Commit** | [`6f83f0b`](https://github.com/6dainas/6DAiNAS-OS/commit/6f83f0bf9878e9e16f59a2229dcca85acf2bfed7) (committed 2026-11-01T20:28:05+00:00) |
| **Branch** | [`fix/p1-stability`](https://github.com/6dainas/6DAiNAS-OS/tree/fix/p1-stability). Ships to users once merged into `main` and released. |

## #30 [REL-10] Message bus: Unsubscribe deadlock, unlocked fan-out and dropped events

### What was wrong
- **Deadlock:** `EventServiceWS.Unsubscribe` called `mutex.Lock(); defer mutex.Unlock()` inside its loop over subscribers, using a package-wide `var mutex`. Unsubscribing any subscriber except the first locked the mutex a second time and deadlocked. Every later `Subscribe`, from any `EventServiceWS` in the process, then blocked forever on the leaked lock. `ActionServiceWS.Unsubscribe` had the same bug with its own per-instance mutex.
- **Races:** the dispatcher in `Start` read the subscriber maps without the lock, and `ActionServiceWS.Subscribe` wrote them without the lock. This caused data races and `fatal error: concurrent map read and map write`.
- **Wrong channel owner:** the websocket routes did `defer close(channel)` on channels the dispatcher still sent on, which could panic with a send on a closed channel.
- **Dropped events:**
  - `Publish` did a non-blocking send into an *unbuffered* inbound channel, so any event published while the dispatcher was busy was dropped.
  - The dispatcher then did a non-blocking send into one-slot subscriber buffers, so further events were dropped silently.
  - The HTTP handlers published from a new goroutine per event, which could also reorder events.
  - This is why install-progress cards got stuck and `TestUpdateProgress` was flaky.
- **CPU spin:** the YSK listener didn't return when its channel was closed, so it spun at 100% CPU.

### What changed
- `services/message-bus/service/broker.go` (new): a generic `broker[T]`.
  - Every map access holds an `RWMutex`.
  - `publish` and `broadcast` fan out under the read lock with non-blocking sends into a per-subscriber ordered queue (`SubscriberQueueSize` = 256).
  - Drops happen only when one subscriber is 256 messages behind. They are counted (per subscriber and in total, exposed through `Stats()`) and logged with rate limiting.
  - The broker is the only owner that closes channels: when the last name is unsubscribed, on `unsubscribeAll`, and on shutdown. Closes happen under the write lock, so a send can never hit a closed channel.
- `service/event_service_websocket.go` and `service/action_service_websocket.go` are rewritten on the broker:
  - `Subscribe` returns `<-chan`, so consumers can't close it.
  - `Unsubscribe`, `UnsubscribeAll` and `Stats` are new or reworked.
  - `Start` only sends heartbeats and closes all subscriptions when the context ends.
  - The package-wide mutex is gone.
- `route/api_route_event.go` and `route/api_route_action.go`:
  - They subscribe before the websocket upgrade and release with `UnsubscribeAll` instead of closing the channel.
  - The hijacked conn is closed if the upgrade fails.
  - They publish synchronously, which keeps one publisher's events in order.
- `service/ysk.go`: the listener ranges over its channel and returns when the bus stops.
- Tests:
  - `service/bus_regression_test.go` uses only the old public API, so it also runs on main. It covers the deadlock (timeout-guarded), the concurrent stress test, and in-order delivery of a 200-event burst.
  - `service/broker_test.go` covers overflow accounting, close-after-last-name, heartbeat fan-out, shutdown semantics, and the YSK listener exiting (checked with goleak).
  - `route/api_route_event_ws_test.go` is an end-to-end websocket test: a later subscriber disconnects, its subscription is released, and the earlier and new clients still get events.
  - `service/event_type_service_test.go` was updated: a closed channel at shutdown is now expected.

### Proof
- `before.txt` (origin/main):
  - both Unsubscribe tests fail with "did not return within 2s (deadlock)" plus DATA RACE reports;
  - the leaked package-wide lock then hangs the next test in `Subscribe` until `timeout` kills the run;
  - the burst test alone gets 1 of 200 events (2 of 200 without -race);
  - the concurrent test crashes with `fatal error: concurrent map read and map write` and 12 DATA RACE reports.
- `after.txt`:
  - all service and route tests pass with `-race -v`, then again with `-race -count=20`;
  - `TestUpdateProgress` passed 100/100 runs with `-race` (306 s);
  - `go vet ./...` and `gofmt` are clean.

### Still to verify on a device
- Open two UI tabs (two websocket subscribers), close the second, then open a new tab. Events (for example install progress) should still reach every open tab.
- Install an app and watch the progress card go from 0 to 100 and disappear without getting stuck.
- After `systemctl restart 6dainas-message-bus`, check `top` that no message-bus thread is spinning.
- Behaviour change for API consumers: on bus shutdown, websocket subscribers are now disconnected instead of left hanging.

### Raw output
<details><summary>Before (on <code>main</code>)</summary>

```
$ cd services/message-bus && timeout 300 go test -race -count=1 -v -run "TestEventUnsubscribeLaterSubscriberDoesNotDeadlock|TestActionUnsubscribeLaterSubscriberDoesNotDeadlock|TestEventPublishBurstDeliversEveryEventInOrder" ./service/   # origin/main 91e4e1a
# Both Unsubscribe calls deadlock. The leaked lock is package-wide, so the next test (Burst) then blocks forever in Subscribe and the run is killed by timeout(1) after 300 s.
=== RUN   TestEventUnsubscribeLaterSubscriberDoesNotDeadlock
    bus_regression_test.go:92: Unsubscribe of the second subscriber did not return within 2s (deadlock)
--- FAIL: TestEventUnsubscribeLaterSubscriberDoesNotDeadlock (2.10s)
==================
WARNING: DATA RACE
Write at 0x00c000400c30 by goroutine 19:
  runtime.mapdelete_faststr()
      /usr/local/go1.24.7/src/internal/runtime/maps/runtime_faststr_swiss.go:396 +0x0
  github.com/IceWhaleTech/CasaOS-MessageBus/service.(*EventServiceWS).Start.func2()
      /tmp/claude-0/-home-user-6dainas-os/ee49e82d-2a74-5516-84f6-473234a9d9c4/scratchpad/main-wt/services/message-bus/service/event_service_websocket.go:157 +0x305
  runtime.deferreturn()
      /usr/local/go1.24.7/src/runtime/panic.go:610 +0x5d
  github.com/IceWhaleTech/CasaOS-MessageBus/service.startEventService.gowrap1()
      /tmp/claude-0/-home-user-6dainas-os/ee49e82d-2a74-5516-84f6-473234a9d9c4/scratchpad/main-wt/services/message-bus/service/bus_regression_test.go:47 +0x44

Previous read at 0x00c000400c30 by goroutine 21:
  runtime.mapaccess1_faststr()
      /usr/local/go1.24.7/src/internal/runtime/maps/runtime_faststr_swiss.go:103 +0x0
  github.com/IceWhaleTech/CasaOS-MessageBus/service.(*EventServiceWS).Unsubscribe()
      /tmp/claude-0/-home-user-6dainas-os/ee49e82d-2a74-5516-84f6-473234a9d9c4/scratchpad/main-wt/services/message-bus/service/event_service_websocket.go:109 +0x14e
  github.com/IceWhaleTech/CasaOS-MessageBus/service.TestEventUnsubscribeLaterSubscriberDoesNotDeadlock.func1()
      /tmp/claude-0/-home-user-6dainas-os/ee49e82d-2a74-5516-84f6-473234a9d9c4/scratchpad/main-wt/services/message-bus/service/bus_regression_test.go:93 +0x5d
  github.com/IceWhaleTech/CasaOS-MessageBus/service.within.func1()
      /tmp/claude-0/-home-user-6dainas-os/ee49e82d-2a74-5516-84f6-473234a9d9c4/scratchpad/main-wt/services/message-bus/service/bus_regression_test.go:75 +0x81

Goroutine 19 (running) created at:
  github.com/IceWhaleTech/CasaOS-MessageBus/service.startEventService()
      /tmp/claude-0/-home-user-6dainas-os/ee49e82d-2a74-5516-84f6-473234a9d9c4/scratchpad/main-wt/services/message-bus/service/bus_regression_test.go:47 +0x425
  github.com/IceWhaleTech/CasaOS-MessageBus/service.TestEventUnsubscribeLaterSubscriberDoesNotDeadlock()
      /tmp/claude-0/-home-user-6dainas-os/ee49e82d-2a74-5516-84f6-473234a9d9c4/scratchpad/main-wt/services/message-bus/service/bus_regression_test.go:85 +0x3d
  testing.tRunner()
      /usr/local/go1.24.7/src/testing/testing.go:1792 +0x225
  testing.(*T).Run.gowrap1()
      /usr/local/go1.24.7/src/testing/testing.go:1851 +0x44

Goroutine 21 (running) created at:
  github.com/IceWhaleTech/CasaOS-MessageBus/service.within()
      /tmp/claude-0/-home-user-6dainas-os/ee49e82d-2a74-5516-84f6-473234a9d9c4/scratchpad/main-wt/services/message-bus/service/bus_regression_test.go:73 +0x118
  github.com/IceWhaleTech/CasaOS-MessageBus/service.TestEventUnsubscribeLaterSubscriberDoesNotDeadlock()
      /tmp/claude-0/-home-user-6dainas-os/ee49e82d-2a74-5516-84f6-473234a9d9c4/scratchpad/main-wt/services/message-bus/service/bus_regression_test.go:92 +0x219
  testing.tRunner()
      /usr/local/go1.24.7/src/testing/testing.go:1792 +0x225
  testing.(*T).Run.gowrap1()
      /usr/local/go1.24.7/src/testing/testing.go:1851 +0x44
==================
=== RUN   TestActionUnsubscribeLaterSubscriberDoesNotDeadlock
=== NAME  
    testing.go:1490: race detected during execution of test
    bus_regression_test.go:117: Unsubscribe of the second subscriber did not return within 2s (deadlock)
    testing.go:1490: race detected during execution of test
--- FAIL: TestActionUnsubscribeLaterSubscriberDoesNotDeadlock (2.09s)
=== RUN   TestEventPublishBurstDeliversEveryEventInOrder
[... 6 more DATA RACE report(s) omitted ...]

$ go test -race -count=1 -v -run TestEventPublishBurstDeliversEveryEventInOrder ./service/   # alone, origin/main
=== RUN   TestEventPublishBurstDeliversEveryEventInOrder
    bus_regression_test.go:224: subscriber received 1 of 200 events
--- FAIL: TestEventPublishBurstDeliversEveryEventInOrder (1.12s)
… (75 more lines)
```
</details>

<details><summary>After (this fix)</summary>

```
$ cd services/message-bus && go test -race -count=1 -v ./service/ ./route/
=== RUN   TestSubscriberQueueOverflowIsCountedAndOrdered
--- PASS: TestSubscriberQueueOverflowIsCountedAndOrdered (0.00s)
=== RUN   TestUnsubscribeClosesChannelAfterLastName
--- PASS: TestUnsubscribeClosesChannelAfterLastName (0.00s)
=== RUN   TestHeartbeatReachesEachSubscriberOnce
--- PASS: TestHeartbeatReachesEachSubscriberOnce (0.00s)
=== RUN   TestStopClosesSubscriptionsAndRejectsNewOnes
--- PASS: TestStopClosesSubscriptionsAndRejectsNewOnes (0.08s)
=== RUN   TestYSKListenerExitsWhenBusStops
--- PASS: TestYSKListenerExitsWhenBusStops (0.06s)
=== RUN   TestEventUnsubscribeLaterSubscriberDoesNotDeadlock
--- PASS: TestEventUnsubscribeLaterSubscriberDoesNotDeadlock (0.10s)
=== RUN   TestActionUnsubscribeLaterSubscriberDoesNotDeadlock
--- PASS: TestActionUnsubscribeLaterSubscriberDoesNotDeadlock (0.12s)
=== RUN   TestEventBusConcurrentSubscribePublishUnsubscribe
--- PASS: TestEventBusConcurrentSubscribePublishUnsubscribe (5.59s)
=== RUN   TestEventPublishBurstDeliversEveryEventInOrder
--- PASS: TestEventPublishBurstDeliversEveryEventInOrder (0.09s)
=== RUN   TestEventTypeService
--- PASS: TestEventTypeService (0.07s)
=== RUN   TestInsertAndGetCardList
--- PASS: TestInsertAndGetCardList (0.04s)
=== RUN   TestInsertAllTypeCardList
--- PASS: TestInsertAllTypeCardList (0.04s)
PASS
ok  	github.com/IceWhaleTech/CasaOS-MessageBus/service	7.248s
=== RUN   TestEventRoute
--- PASS: TestEventRoute (0.07s)
=== RUN   TestSubscribeEventWSReleasesSubscriptionOnDisconnect
--- PASS: TestSubscribeEventWSReleasesSubscriptionOnDisconnect (0.08s)
=== RUN   TestAuthRejectsSpoofedHeaders
--- PASS: TestAuthRejectsSpoofedHeaders (0.01s)
    --- PASS: TestAuthRejectsSpoofedHeaders/LAN_request_with_spoofed_Host:_unix (0.00s)
    --- PASS: TestAuthRejectsSpoofedHeaders/LAN_websocket_upgrade_without_token (0.00s)
    --- PASS: TestAuthRejectsSpoofedHeaders/LAN_websocket_upgrade_with_query_token (0.00s)
    --- PASS: TestAuthRejectsSpoofedHeaders/LAN_socket.io_polling_with_query_token (0.00s)
    --- PASS: TestAuthRejectsSpoofedHeaders/query_token_is_not_accepted_on_ordinary_routes (0.00s)
    --- PASS: TestAuthRejectsSpoofedHeaders/LAN_request_with_Authorization_header (0.00s)
    --- PASS: TestAuthRejectsSpoofedHeaders/LAN_request_with_wrong_token (0.00s)
    --- PASS: TestAuthRejectsSpoofedHeaders/loopback_caller_without_service_token_(#4) (0.00s)
    --- PASS: TestAuthRejectsSpoofedHeaders/loopback_caller_with_wrong_service_token_(#4) (0.00s)
    --- PASS: TestAuthRejectsSpoofedHeaders/local_service_with_service_token_(#4) (0.00s)
    --- PASS: TestAuthRejectsSpoofedHeaders/LAN_client_with_the_service_token_is_still_rejected_(#4) (0.00s)
    --- PASS: TestAuthRejectsSpoofedHeaders/connection_accepted_on_the_unix_socket (0.00s)
=== RUN   TestAccessLogOmitsQueryString
--- PASS: TestAccessLogOmitsQueryString (0.00s)
PASS
ok  	github.com/IceWhaleTech/CasaOS-MessageBus/route	1.218s

$ go test -race -count=20 ./service/ ./route/
ok  	github.com/IceWhaleTech/CasaOS-MessageBus/service	146.345s
ok  	github.com/IceWhaleTech/CasaOS-MessageBus/route	4.489s

$ go test -race -run TestUpdateProgress -count=100 -v ./pkg/ysk/   (summary of 100 runs; "done when" criterion)
--- PASS count: 100 / 100, --- FAIL count: 0
ok  	github.com/IceWhaleTech/CasaOS-MessageBus/pkg/ysk	306.300s

$ go vet ./... && gofmt -l .
go vet ./... : no issues
```
</details>

### 📸 Evidence: before → after

**Before — vulnerable (`main` @ `0bce40d`)**

![Issue #30 before the fix](https://github.com/6dainas/6DAiNAS-OS/blob/fd56e9fc1259958e214b392fa0054e9b33c3e469/issue-30/before.png?raw=true)

**After — fixed (`fix/audit-p0`)**

![Issue #30 after the fix](https://github.com/6dainas/6DAiNAS-OS/blob/fd56e9fc1259958e214b392fa0054e9b33c3e469/issue-30/after.png?raw=true)

<details><summary>Animated before → after (GIF)</summary>

![Issue #30 before and after](https://github.com/6dainas/6DAiNAS-OS/blob/fd56e9fc1259958e214b392fa0054e9b33c3e469/issue-30/before-after.gif?raw=true)

</details>

<sub>Images are stored on the [`audit/evidence`](https://github.com/6dainas/6DAiNAS-OS/tree/fd56e9fc1259958e214b392fa0054e9b33c3e469/issue-30) branch (commit `fd56e9f`) and show real command output recorded while fixing this issue.</sub>

<sub>Engineering was done by a Claude subagent working on the P1 batch; the coordinating session reviewed the commit and test output before posting this report.</sub>
