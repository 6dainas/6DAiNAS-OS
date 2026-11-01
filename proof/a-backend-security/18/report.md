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
