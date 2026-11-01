## 🟡 Partly fixed — progress report

| | |
|---|---|
| **Status** | **Partial**: the parts that can be verified here are done; see what remains below. The issue stays open. |
| **Reported at** | 2026-11-01 21:09:08 UTC · 2026-11-02 02:39:08 IST |
| **Commit** | [`5ecc0c6`](https://github.com/6dainas/6DAiNAS-OS/commit/5ecc0c60a25d63a22314692e9ba4593c9e243dfd) (committed 2026-11-01T20:49:09+00:00) |
| **Branch** | [`fix/p1-backend-security`](https://github.com/6dainas/6DAiNAS-OS/tree/fix/p1-backend-security). Ships to users once merged into `main` and released. |

### What was wrong
`GET /v1/recover/:type` is the OAuth callback for adding Google Drive, Dropbox or OneDrive. It is registered outside the JWT group because the provider's redirect can't carry the user's token. It took the `code` from the query string, exchanged it, and created and mounted the storage, with no check that a logged-in user had started the sign-in. A LAN attacker, or a link opened by the admin (CSRF), could make the NAS mount the attacker's cloud drive and plant attacker-controlled files. Errors were concatenated into the HTML page without escaping. The Dropbox app key and secret were hard-coded as struct-tag defaults in `drivers/dropbox/meta.go`.

### What changed
- `services/core-api/pkg/oauthstate` (new): one-time states. Each is 128 bits of randomness, valid for 30 minutes, usable once, bound to one driver and recorded with the requesting user id. At most 64 can be outstanding.
- `services/core-api/route/v1/driver.go`: the JWT-protected driver list issues a state per driver and appends it to the callback address inside each auth URL's `state` parameter. The live relay (`cloudoauth.files.casaos.app`) redirects to `<state parameter>/?code=…` (checked with a request to the relay), so the callback receives the state as a path segment and the UI needs no change.
- `services/core-api/route/v1/recover.go`: the callback consumes the state before anything else. A state that was never issued, has expired, was already used or belongs to another driver gets 403, and no code exchange is attempted. Every message on the page is HTML-escaped. The page sends its own CSP, which allows only its `window.close()` script by hash (the gateway from #19 keeps a service's own CSP). The provider account name is reduced to one safe path component before it becomes `/mnt/<name>`. The three duplicated per-provider flows are now one, with the same notifications and rclone settings.
- `services/core-api/route/v1.go`: callback routes `/v1/recover/:type[/][:state][/]`. Requests without a state are refused.
- `services/core-api/drivers/dropbox/meta.go`: the hard-coded Dropbox credentials were removed. They were unused, because `GetConfig` sets the values from build variables.
- Tests: `pkg/oauthstate/oauthstate_test.go`, `route/v1/recover_test.go`, `route/recover_route_test.go`.

### Proof
`before.txt` runs the route-level test on origin/main. The outbound proxy points at a closed local port, so nothing left the sandbox. An unauthenticated request with an attacker's code went straight to the token exchange (`Post "https://www.googleapis.com/oauth2/v4/token"` and the Dropbox token URL appear in main's log) instead of being refused. `after.txt` shows the state store tests and the callback tests passing with `-race`: requests without a state, with an unknown state, with a state for another driver, or replaying a state are refused with no exchange attempted, and an issued state works exactly once. It also shows that errors are escaped and that the driver list puts a valid state into every auth URL.

### Still to verify on a device
- Add Google Drive, Dropbox and OneDrive from the UI end to end with real credentials and the live relay. Note that release builds currently ship `client_id = "private build"`, so these flows can only work in a build that injects real OAuth app credentials.
- If the driver list stays open for more than 30 minutes, the auth links expire and the pop-up shows "invalid or has expired". The user has to reopen the add-storage menu so the list is fetched again.
- Partial: the codes still pass through IceWhale's relay and IceWhale's OAuth apps. Moving to the project's own OAuth apps and relay needs Google, Microsoft and Dropbox accounts and a hosted relay, which is a project decision.

### Raw output
<details><summary>Before (on <code>main</code>)</summary>

```
# origin/main 91e4e1a: #21 regression test run against the unfixed code
# (HTTP(S)_PROXY points at a closed local port so main's token exchange can't reach Google, Dropbox or Microsoft)

$ (cd services/core-api && go test -v -run TestRecoverCallbackRefusesRequestsWithoutAValidState ./route/)
2026-11-01T20:48:22.641Z	error	Then init error: 	{"error": "Post \"https://www.googleapis.com/oauth2/v4/token\": proxyconnect tcp: dial tcp 127.0.0.1:9: connect: connection refused", "name": "google_drive", "func": "v1.GetRecoverStorage", "file": "/tmp/claude-0/-home-user-6dainas-os/ee49e82d-2a74-5516-84f6-473234a9d9c4/scratchpa
{"level":"-","prefix":"echo","file":"recover.go","line":"119","message":"[PANIC RECOVER] runtime error: invalid memory address or nil pointer dereference goroutine 9 [running]:\ngithub.com/IceWhaleTech/CasaOS/route.InitV1Router.Recover.RecoverWithConfig.func6.1.1()\n\t/root/go/pkg/mod/github.com/labstack/echo/v4@v4.12.0/middlewa
    recover_route_test.go:26: /v1/recover/GoogleDrive?code=attacker-code: status = 500, want 403
2026-11-01T20:48:23.833Z	error	Then init error: 	{"error": "Post \"https://api.dropbox.com/oauth2/token\": proxyconnect tcp: dial tcp 127.0.0.1:9: connect: connection refused", "name": "dropbox", "func": "v1.GetRecoverStorage", "file": "/tmp/claude-0/-home-user-6dainas-os/ee49e82d-2a74-5516-84f6-473234a9d9c4/scratchpad/main-wt-a
{"level":"-","prefix":"echo","file":"recover.go","line":"119","message":"[PANIC RECOVER] runtime error: invalid memory address or nil pointer dereference goroutine 9 [running]:\ngithub.com/IceWhaleTech/CasaOS/route.InitV1Router.Recover.RecoverWithConfig.func6.1.1()\n\t/root/go/pkg/mod/github.com/labstack/echo/v4@v4.12.0/middlewa
    recover_route_test.go:26: /v1/recover/Dropbox/?code=attacker-code: status = 500, want 403
{"id":"","remote_ip":"192.0.2.1","host":"example.com","method":"GET","uri":"/v1/recover/Onedrive/0123456789abcdef0123456789abcdef/?code=attacker-code","user_agent":"","status":200,"error":"","bytes_in":0,"bytes_out":57}
    recover_route_test.go:26: /v1/recover/Onedrive/0123456789abcdef0123456789abcdef/?code=attacker-code: status = 200, want 403
--- FAIL: TestRecoverCallbackRefusesRequestsWithoutAValidState (2.41s)
FAIL
```
</details>

<details><summary>After (this fix)</summary>

```
# fix/p1-backend-security: #21 regression tests

$ (cd services/core-api && go test -race -v ./pkg/oauthstate/)
--- PASS: TestStateIsSingleUseAndBoundToItsDriver (0.00s)
--- PASS: TestUnknownAndMalformedStatesAreRefused (0.00s)
--- PASS: TestStatesExpire (0.00s)
--- PASS: TestPendingStatesAreBounded (0.00s)
--- PASS: TestStoreIsSafeForConcurrentUse (0.00s)
PASS
ok  	github.com/IceWhaleTech/CasaOS/pkg/oauthstate	1.036s

$ (cd services/core-api && go test -race -v -run "TestRecover|TestDriverList|TestWithOAuthState|TestRemoteName" ./route/...)
--- PASS: TestRecoverCallbackRefusesRequestsWithoutAValidState (0.01s)
PASS
ok  	github.com/IceWhaleTech/CasaOS/route	1.055s
--- PASS: TestRecoverCallbackNeedsAnIssuedStateOnce (0.00s)
--- PASS: TestRecoverCallbackEscapesErrorsAndAllowsNoOtherScript (0.00s)
--- PASS: TestDriverListBindsAStateToEachAuthURL (0.00s)
--- PASS: TestWithOAuthState (0.00s)
--- PASS: TestRemoteNameIsOneSafePathComponent (0.01s)
PASS
ok  	github.com/IceWhaleTech/CasaOS/route/v1	1.048s

$ go vet ./route/... ./pkg/oauthstate/ ./drivers/...
clean
```
</details>

### 📸 Evidence: before → after

**Before — vulnerable (`main` @ `0bce40d`)**

![Issue #21 before the fix](https://github.com/6dainas/6DAiNAS-OS/blob/ec6c882d5fb481e61fdcb85d61fa8be952c6dae8/issue-21/before.png?raw=true)

**After — fixed (`fix/audit-p0`)**

![Issue #21 after the fix](https://github.com/6dainas/6DAiNAS-OS/blob/ec6c882d5fb481e61fdcb85d61fa8be952c6dae8/issue-21/after.png?raw=true)

<details><summary>Animated before → after (GIF)</summary>

![Issue #21 before and after](https://github.com/6dainas/6DAiNAS-OS/blob/ec6c882d5fb481e61fdcb85d61fa8be952c6dae8/issue-21/before-after.gif?raw=true)

</details>

<sub>Images are stored on the [`audit/evidence`](https://github.com/6dainas/6DAiNAS-OS/tree/ec6c882d5fb481e61fdcb85d61fa8be952c6dae8/issue-21) branch (commit `ec6c882`) and show real command output recorded while fixing this issue.</sub>

<sub>Engineering was done by a Claude subagent working on the P1 batch; the coordinating session reviewed the commit and test output before posting this report.</sub>
