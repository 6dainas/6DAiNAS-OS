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
