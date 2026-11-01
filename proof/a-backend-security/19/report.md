### What was wrong
All 10 echo routers configured CORS with `AllowOrigins: []string{}`. Echo treats an empty list as "allow everything" and answered every request with `Access-Control-Allow-Origin: *`, so any website a user visited could read unauthenticated API responses from the NAS. Nothing stopped another site from sending "simple" POSTs (CSRF) or opening websockets either. The gateway only set `X-Content-Type-Options`: there was no Content-Security-Policy and no anti-framing header, so the UI (restart, shutdown, uninstall) could be clickjacked inside another site's frame.

### What changed
- `services/gateway/route/security.go` (new): an Origin check and a response wrapper that sets `Content-Security-Policy`, `X-Frame-Options: SAMEORIGIN`, `X-Content-Type-Options: nosniff` and `Referrer-Policy: no-referrer` on every response. The wrapper supports `Unwrap()`, so websocket hijacking and flushing through the reverse proxy keep working.
- `services/gateway/route/gateway_route.go`: every request goes through the Origin check before it is proxied. A request with an `Origin` that is not the gateway's own host gets 403 and never reaches a service. The gateway's own host can also come from `X-Forwarded-Host` (for reverse proxies) or from the new `AllowedOrigins` setting. `Origin: null` and non-web schemes are refused.
- `services/gateway/common/config.go`, `gateway.ini.sample`: new `[gateway] AllowedOrigins` setting, for a reverse proxy that rewrites the Host header.
- The wildcard CORS middleware was removed from the 10 routers: `core-api/route/v1.go`, `v2.go`, `user-service/route/v1.go`, `v2.go`, `app-management/route/v1.go`, `v2.go`, `storage-service/route/v1.go`, `v2.go`, `message-bus/route/routers.go`, `gateway/route/management_route.go`.
- Tests: `gateway/route/security_test.go`, `core-api/route/cors_test.go`, `user-service/route/cors_test.go`.
- Deviation from the issue text: framing is limited to `'self'` (`SAMEORIGIN`) instead of `'none'` (`DENY`), because the UI downloads files through a hidden same-origin iframe (`mixins/mixin.js`). Other origins still cannot frame the UI. The CSP keeps `'unsafe-eval'` (the Vue build includes the runtime template compiler, and the linters and animation library build functions at runtime) and inline styles. Inline `<script>` is not allowed.

### Proof
`before.txt` runs the new tests against origin/main: the gateway passes requests from other origins through (200 instead of 403), there is no CSP and no Referrer-Policy, an upstream `X-Frame-Options: ALLOWALL` gets through, and core-api and user-service answer `Access-Control-Allow-Origin: *`. `after.txt` shows the same tests passing (with `-race` on the gateway) and a clean `go vet`. It also shows the built UI loaded through the gateway in headless Chrome: the UI boots with no CSP violation, and a control page with an inline script is blocked.

### Still to verify on a device
- Use the full UI over plain HTTP on the LAN with the new headers, including the file manager (download iframe, PDF, video and document viewers), the app store, the terminal and the dashboard news. The headless check covered only boot and the login page, and the `@vue-office` viewers were stubbed.
- Open the UI through a reverse proxy (nginx with and without `proxy_set_header Host`, Caddy) and confirm that logins and saves are not refused. If they are, set `AllowedOrigins`.
- Developers using `vue-cli-service serve` (localhost:8080) must add that origin to `AllowedOrigins`.
- Not covered: DNS rebinding (a hostile domain resolving to the NAS) passes the same-origin check. It would need a Host allow-list.
