## ✅ Fixed — completion report

| | |
|---|---|
| **Status** | Completed (fix committed and pushed) |
| **Reported at** | 2026-11-01 21:45:59 UTC · 2026-11-02 03:15:59 IST |
| **Commit** | [`405faac`](https://github.com/6dainas/6DAiNAS-OS/commit/405faac4fb94e7c41a9616eae3de17823841c6fc) (committed 2026-11-01T21:30:32+00:00) |
| **Branch** | [`fix/p1-backend-security`](https://github.com/6dainas/6DAiNAS-OS/tree/fix/p1-backend-security). Ships to users once merged into `main` and released. |

### What was wrong
CasaOS-Common's `jwt.Validate` never checked the issuer, so a 7-day refresh token worked as an access token on every API. Logout only cleared the browser's storage. Password changes and account deletion revoked nothing, so a stolen token stayed valid until it expired. The access token travelled in query strings (`/v3/file`, `/v2/casaos/health/logs`, the message-bus websocket and socket.io, and the broken links for thumbnails, folder downloads, the avatar and the terminals). The SSH terminal put the host's SSH password in its websocket URL. The echo access logs, which `/v1/sys/logs` serves, recorded the full URI, and `DropPage.vue` printed a URL containing the token to the console.

### What changed
- `pkg/platform/authtoken.go` (new):
  - Token types by issuer: access, refresh, and a new "browser" token.
  - `CheckToken`, which every service calls after the signature check.
  - The revocation state: per-user token versions and logged-out sessions, kept in a 0600 file under the data folder. The user service writes it, and the other services re-read it within a second.
  - The session-cookie allow-list and helpers.
  - `AccessLogFormat`, which logs the path instead of the URI.
- `services/user-service/service/tokens.go` (new): tokens keep CasaOS-Common's claim layout and add `jti = "<version>.<session>"`. Login starts a session, and refresh keeps it.
- `services/user-service/route/v1/user.go` and `route/v1.go`:
  - New `POST /v1/users/logout` revokes this device's session and clears the cookie.
  - A password change revokes every token of the user and returns new ones for this device. Deleting an account revokes its tokens.
  - Refresh refuses revoked tokens and deleted accounts.
  - Login and refresh set an HttpOnly, SameSite=Strict `nas_session` cookie. New `POST /v1/users/current/session` sets it for a UI that was already signed in before this change.
- Every JWT check now calls `CheckToken`: `core-api/route/v1.go`, `v2.go` (including `/v3/file`), `user-service/route/v1.go` and `v2.go`, `app-management/route/v1.go` and `v2.go`, `storage-service/route/v1.go` and `v2.go`, `message-bus/route/routers.go`, and `gateway/route/management_route.go`. On the routes a browser can't add a header to, the session cookie is accepted, and only there: `/v3/file`, `GET /v1/batch`, `/v1/image`, `/v1/users/avatar`, `/v2/casaos/health/logs`, and the SSH, container-terminal, file-drop, message-bus and socket.io websockets. `?token=` is no longer accepted anywhere. All access logs now log the path only.
- `services/core-api/route/v1/ssh.go`: the SSH credentials come in the first websocket message. A failed login used to be retried in an endless loop; it now gets one attempt.
- UI (`apps/ui/src`): there are no tokens in URLs any more (`mixins/mixin.js`, `TerminalPanel.vue`, `DropPage.vue` (also no console log), `AppTerminalPanel.vue`, `AccountPanel.vue`, `WallpaperModal.vue`, `CoreService.vue`, `main.js` for socket.io). `TerminalCard.vue` sends the SSH login as the first message. `router/index.js` calls logout. `main.js` sets up the session cookie before connecting socket.io. `AccountPanel.vue` keeps the new tokens after a password change. `service/users.js` has the two new calls.
- Tests: `pkg/platform/authtoken_test.go`, `user-service/route/tokens_test.go`, `core-api/route/tokens_test.go`, `session_cookie_test.go`, `core-api/route/v1/ssh_test.go`, and the updated `message-bus/route/routers_auth_test.go`.
- Deviation from the suggested fix: I used an HttpOnly cookie instead of single-use tickets. Video and PDF previews request the same URL many times (range requests), which a single-use ticket can't serve, and an HttpOnly cookie can't be read by page scripts.

### Proof
`before.txt` runs the tests against origin/main:
- core-api and user-service accept a refresh token (user-service answers 200).
- There is no logout endpoint (404).
- After a password change, the old access token and the old refresh token both still work (200).
- `/v3/file` accepts `?token=`.
- The core-api access logs contain `uri":"/ping?token=SECRET-TOKEN-IN-URL&password=SECRET-SSH-PASSWORD`.
- The message bus accepts query tokens.

`after.txt` shows all these tests passing with `-race`, including:
- logout revokes only that session;
- a password change revokes every device and the new tokens work;
- a deleted user's tokens stop working;
- the cookie works only on the allow-listed routes and only as a cookie;
- a revocation written to the file is picked up by core-api;
- the SSH credentials are read from the first message only, with one attempt.

It also shows clean full suites and `go vet`, and UI lint with 0 errors and 34 passing unit tests.

### Still to verify on a device
- In a real browser, signed in fresh and also after upgrading with an existing session: open video, image and PDF previews, thumbnails, single-file and folder downloads, the log download, the avatar, the SSH terminal, an app's container terminal, file drop, and live updates (message bus and socket.io).
- Log out on one browser while another stays signed in. Change the password and check that the other device is signed out.
- Behind HTTPS (reverse proxy setting `X-Forwarded-Proto`), check the cookie gets `Secure`.
- `vue-cli-service serve` dev setups point websockets straight at the device, so the cookie won't reach them there.
- Not changed: the access and refresh tokens are still kept in `localStorage`, where page scripts can read them (tracked in #46). Tokens issued before this release carry no session, so they can only be revoked together, by the user's first logout, password change or deletion. Until then they expire normally (3 hours for access tokens, 7 days for refresh tokens).

### Raw output
<details><summary>Before (on <code>main</code>)</summary>

```
# origin/main 91e4e1a: #18 regression tests run against the unfixed code

$ (cd services/core-api && go test -v -run "TestCoreAPIRefusesRefreshTokens|TestCoreAPIAccessLog|TestV3FileTakesNoToken" ./route/)
    tokens_test.go:50: refresh token on /v1: status 500, want 401
    tokens_test.go:57: refresh token on /v2: status 500, want 401
--- FAIL: TestCoreAPIRefusesRefreshTokens (0.01s)
    tokens_test.go:76: v1 access log contains the query string: {"time":"2026-11-01T21:28:46.769203789Z","id":"","remote_ip":"192.0.2.1","host":"example.com","method":"GET","uri":"/ping?token=SECRET-TOKEN-IN-URL&password=SECRET-SS
    tokens_test.go:76: v2 access log contains the query string: {"time":"2026-11-01T21:28:46.769244483Z","id":"","remote_ip":"192.0.2.1","host":"example.com","method":"GET","uri":"/ping?token=SECRET-TOKEN-IN-URL&password=SECRET-SS
--- FAIL: TestCoreAPIAccessLogLeavesOutQueryStrings (0.00s)
    tokens_test.go:94: token in the URL: status 200, want 401
    tokens_test.go:100: access token in the header: status 401
--- FAIL: TestV3FileTakesNoTokenFromTheURL (0.00s)
FAIL
FAIL	github.com/IceWhaleTech/CasaOS/route	0.027s
FAIL

$ (cd services/user-service && go test -v -run TestBefore18 ./route/)   # probe using only main APIs
    zz_before18_user_test.go:26: GET /v1/users/current with a 7-day refresh token: status 200
    zz_before18_user_test.go:28: refresh token accepted as an access token
--- FAIL: TestBefore18RefreshTokenWorksAsAccessToken (0.05s)
    zz_before18_user_test.go:41: POST /v1/users/logout: status 404
    zz_before18_user_test.go:43: there is no logout endpoint to revoke a session
    zz_before18_user_test.go:47: password change: status 200
    zz_before18_user_test.go:49: token issued before the password change, used after it: status 200
    zz_before18_user_test.go:51: password change did not invalidate existing tokens
    zz_before18_user_test.go:54: refresh token issued before the password change, refreshed after it: status 200
    zz_before18_user_test.go:56: old refresh token still mints new tokens
--- FAIL: TestBefore18NoLogoutAndPasswordChangeKeepsOldTokens (1.06s)
FAIL
FAIL	github.com/IceWhaleTech/CasaOS-UserService/route	1.123s
FAIL

$ (cd services/message-bus && go test -v -run TestAuthRejectsSpoofedHeaders ./route/)
--- FAIL: TestAuthRejectsSpoofedHeaders (0.02s)
    --- FAIL: TestAuthRejectsSpoofedHeaders/query_token_is_no_longer_accepted_on_websockets_(#18) (0.00s)
    --- FAIL: TestAuthRejectsSpoofedHeaders/query_token_is_no_longer_accepted_on_socket.io_(#18) (0.00s)
    --- FAIL: TestAuthRejectsSpoofedHeaders/websocket_with_the_session_cookie_(#18) (0.00s)
    --- FAIL: TestAuthRejectsSpoofedHeaders/socket.io_polling_with_the_session_cookie_(#18) (0.00s)
    --- PASS: TestAuthRejectsSpoofedHeaders/session_cookie_is_not_accepted_on_ordinary_routes_(#18) (0.00s)
FAIL
FAIL	github.com/IceWhaleTech/CasaOS-MessageBus/route	0.023s
FAIL
```
</details>

<details><summary>After (this fix)</summary>

```
# fix/p1-backend-security: #18 regression tests

$ (cd pkg/platform && go test -race -v -run "TestCheckToken|TestLogout|TestRevok|TestRevocation|TestBrowserCookie|TestAccessLog" .)
--- PASS: TestCheckTokenRequiresTheRightType (0.00s)
--- PASS: TestLogoutRevokesOnlyThatSession (0.00s)
--- PASS: TestRevokingAUserRevokesAllTheirTokens (0.00s)
--- PASS: TestRevocationWrittenByAnotherProcessIsSeen (1.01s)
--- PASS: TestRevocationFileIsPrivate (0.00s)
--- PASS: TestBrowserCookieOnlyOnAllowListedRoutes (0.00s)
--- PASS: TestBrowserCookieAttributes (0.00s)
--- PASS: TestAccessLogFormatHasNoQueryString (0.00s)
PASS
ok  	github.com/6dainas/6DAiNAS-OS/pkg/platform	2.046s

$ (cd services/user-service && go test -race -v -run "TestRefreshToken|TestLogin|TestLogout|TestPasswordChange|TestDeletedUsers|TestRefreshKeeps" ./route/)
--- PASS: TestRefreshTokenIsNotAnAccessToken (0.05s)
--- PASS: TestLoginSetsAnHttpOnlySessionCookieForMediaOnly (8.01s)
--- PASS: TestLogoutRevokesTheSessionsTokensAndCookie (0.07s)
--- PASS: TestPasswordChangeRevokesEveryOldToken (12.10s)
--- PASS: TestDeletedUsersTokensStopWorking (0.06s)
--- PASS: TestRefreshKeepsTheSessionAndSetsTheCookie (0.03s)
PASS
ok  	github.com/IceWhaleTech/CasaOS-UserService/route	21.445s

$ (cd services/core-api && go test -race -v -run "TestCoreAPI|TestV3FileTakes|TestSessionCookie|TestRevokedTokens|TestSSHCredentials" ./route/...)
--- PASS: TestSessionCookieWorksOnlyWhereBrowsersCantSendHeaders (0.03s)
--- PASS: TestRevokedTokensAreRefusedByCoreAPI (0.03s)
--- PASS: TestCoreAPIRefusesRefreshTokens (0.01s)
--- PASS: TestCoreAPIAccessLogLeavesOutQueryStrings (0.00s)
--- PASS: TestV3FileTakesNoTokenFromTheURL (0.00s)
PASS
ok  	github.com/IceWhaleTech/CasaOS/route	1.158s
--- PASS: TestSSHCredentialsComeFromTheFirstMessageNotTheURL (0.11s)
PASS
ok  	github.com/IceWhaleTech/CasaOS/route/v1	1.162s

$ (cd services/message-bus && go test -race -v -run TestAuthRejectsSpoofedHeaders ./route/)
--- PASS: TestAuthRejectsSpoofedHeaders (0.01s)
    --- PASS: TestAuthRejectsSpoofedHeaders/LAN_request_with_spoofed_Host:_unix (0.00s)
    --- PASS: TestAuthRejectsSpoofedHeaders/LAN_websocket_upgrade_without_token (0.00s)
    --- PASS: TestAuthRejectsSpoofedHeaders/query_token_is_no_longer_accepted_on_websockets_(#18) (0.00s)
    --- PASS: TestAuthRejectsSpoofedHeaders/query_token_is_no_longer_accepted_on_socket.io_(#18) (0.00s)
    --- PASS: TestAuthRejectsSpoofedHeaders/websocket_with_the_session_cookie_(#18) (0.00s)
    --- PASS: TestAuthRejectsSpoofedHeaders/socket.io_polling_with_the_session_cookie_(#18) (0.00s)
    --- PASS: TestAuthRejectsSpoofedHeaders/session_cookie_is_not_accepted_on_ordinary_routes_(#18) (0.00s)
    --- PASS: TestAuthRejectsSpoofedHeaders/LAN_request_with_Authorization_header (0.00s)
    --- PASS: TestAuthRejectsSpoofedHeaders/LAN_request_with_wrong_token (0.00s)
    --- PASS: TestAuthRejectsSpoofedHeaders/loopback_caller_without_service_token_(#4) (0.00s)
    --- PASS: TestAuthRejectsSpoofedHeaders/loopback_caller_with_wrong_service_token_(#4) (0.00s)
    --- PASS: TestAuthRejectsSpoofedHeaders/local_service_with_service_token_(#4) (0.00s)
    --- PASS: TestAuthRejectsSpoofedHeaders/LAN_client_with_the_service_token_is_still_rejected_(#4) (0.00s)
    --- PASS: TestAuthRejectsSpoofedHeaders/connection_accepted_on_the_unix_socket (0.00s)
PASS
ok  	github.com/IceWhaleTech/CasaOS-MessageBus/route	1.048s

$ full suites (go test -race ./... in each touched module; known environment-only tests skipped)
ok  	github.com/6dainas/6DAiNAS-OS/pkg/platform
ok  	github.com/IceWhaleTech/CasaOS-AppManagement/cmd/validator/pkg
ok  	github.com/IceWhaleTech/CasaOS-AppManagement/model
ok  	github.com/IceWhaleTech/CasaOS-AppManagement/pkg/docker
… (43 more lines)
```
</details>

### 📸 Evidence: before → after

**Before — vulnerable (`main` @ `91e4e1a`)**

![Issue #18 before the fix](https://github.com/6dainas/6DAiNAS-OS/blob/8ba63fa3a94549759cf68174e4fc0ec7bc36cdc8/issue-18/before.png?raw=true)

**After — fixed (`fix/p1-backend-security` @ `405faac`)**

![Issue #18 after the fix](https://github.com/6dainas/6DAiNAS-OS/blob/8ba63fa3a94549759cf68174e4fc0ec7bc36cdc8/issue-18/after.png?raw=true)

<details><summary>Animated before → after (GIF)</summary>

![Issue #18 before and after](https://github.com/6dainas/6DAiNAS-OS/blob/8ba63fa3a94549759cf68174e4fc0ec7bc36cdc8/issue-18/before-after.gif?raw=true)

</details>

<sub>Images are stored on the [`audit/evidence`](https://github.com/6dainas/6DAiNAS-OS/tree/8ba63fa3a94549759cf68174e4fc0ec7bc36cdc8/issue-18) branch (commit `8ba63fa`) and show real command output recorded while fixing this issue.</sub>

<sub>Engineering was done by a Claude subagent working on the P1 batch; the coordinating session reviewed the commit and test output before posting this report.</sub>
