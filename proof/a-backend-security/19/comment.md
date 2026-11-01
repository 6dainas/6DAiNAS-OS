## ✅ Fixed — completion report

| | |
|---|---|
| **Status** | Completed (fix committed and pushed) |
| **Reported at** | 2026-11-01 21:09:05 UTC · 2026-11-02 02:39:05 IST |
| **Commit** | [`237f5c5`](https://github.com/6dainas/6DAiNAS-OS/commit/237f5c53e94a0fc62c0e43d60b6acfe351a7dec8) (committed 2026-11-01T20:34:34+00:00) |
| **Branch** | [`fix/p1-backend-security`](https://github.com/6dainas/6DAiNAS-OS/tree/fix/p1-backend-security). Ships to users once merged into `main` and released. |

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

### Raw output
<details><summary>Before (on <code>main</code>)</summary>

```
# origin/main 91e4e1a: #19 regression tests run against the unfixed code

$ (cd services/gateway && go test -v -run "TestGateway" ./route/)
    security_test.go:98: status = 200, want 403
    security_test.go:98: status = 200, want 403
    security_test.go:98: status = 200, want 403
    security_test.go:98: status = 200, want 403
    security_test.go:98: status = 200, want 403
    security_test.go:98: status = 200, want 403
    security_test.go:98: status = 200, want 403
--- FAIL: TestGatewayRefusesCrossOriginRequests (0.10s)
    --- PASS: TestGatewayRefusesCrossOriginRequests/no_Origin_(curl,_navigation,_same-origin_GET) (0.00s)
    --- PASS: TestGatewayRefusesCrossOriginRequests/same_origin (0.00s)
    --- PASS: TestGatewayRefusesCrossOriginRequests/same_origin,_different_case (0.00s)
    --- PASS: TestGatewayRefusesCrossOriginRequests/configured_origin (0.00s)
    --- PASS: TestGatewayRefusesCrossOriginRequests/reverse_proxy_reporting_X-Forwarded-Host (0.00s)
    --- FAIL: TestGatewayRefusesCrossOriginRequests/other_website,_simple_POST_(CSRF) (0.00s)
    --- FAIL: TestGatewayRefusesCrossOriginRequests/other_website,_CORS_read (0.00s)
    --- FAIL: TestGatewayRefusesCrossOriginRequests/other_website,_preflight (0.00s)
    --- FAIL: TestGatewayRefusesCrossOriginRequests/other_website,_websocket_handshake (0.00s)
    --- FAIL: TestGatewayRefusesCrossOriginRequests/other_port_on_this_host_(an_app) (0.00s)
    --- FAIL: TestGatewayRefusesCrossOriginRequests/sandboxed_frame_or_file://_page (0.00s)
    --- FAIL: TestGatewayRefusesCrossOriginRequests/non-web_scheme (0.00s)
    security_test.go:139: CSP "" lacks "frame-ancestors 'self'"
    security_test.go:139: CSP "" lacks "object-src 'none'"
    security_test.go:139: CSP "" lacks "base-uri 'self'"
    security_test.go:139: CSP "" lacks "default-src 'self'"
    security_test.go:151: Referrer-Policy = [], want exactly ["no-referrer"]
    security_test.go:151: X-Frame-Options = ["ALLOWALL"], want exactly ["SAMEORIGIN"]
    security_test.go:139: CSP "" lacks "frame-ancestors 'self'"
    security_test.go:139: CSP "" lacks "object-src 'none'"
    security_test.go:139: CSP "" lacks "base-uri 'self'"
    security_test.go:139: CSP "" lacks "default-src 'self'"
    security_test.go:151: X-Frame-Options = ["ALLOWALL"], want exactly ["SAMEORIGIN"]
    security_test.go:151: Referrer-Policy = [], want exactly ["no-referrer"]
    security_test.go:139: CSP "" lacks "frame-ancestors 'self'"
    security_test.go:139: CSP "" lacks "object-src 'none'"
    security_test.go:139: CSP "" lacks "base-uri 'self'"
    security_test.go:139: CSP "" lacks "default-src 'self'"
    security_test.go:151: Referrer-Policy = [], want exactly ["no-referrer"]
    security_test.go:151: X-Frame-Options = [], want exactly ["SAMEORIGIN"]
    security_test.go:151: X-Content-Type-Options = [], want exactly ["nosniff"]
    security_test.go:139: CSP "" lacks "frame-ancestors 'self'"
    security_test.go:139: CSP "" lacks "object-src 'none'"
    security_test.go:139: CSP "" lacks "base-uri 'self'"
    security_test.go:139: CSP "" lacks "default-src 'self'"
    security_test.go:151: X-Frame-Options = ["ALLOWALL"], want exactly ["SAMEORIGIN"]
    security_test.go:151: Referrer-Policy = [], want exactly ["no-referrer"]
--- FAIL: TestGatewaySetsSecurityHeadersOnEveryResponse (0.02s)
    --- FAIL: TestGatewaySetsSecurityHeadersOnEveryResponse/UI_page (0.00s)
    --- FAIL: TestGatewaySetsSecurityHeadersOnEveryResponse/API_response (0.00s)
    --- FAIL: TestGatewaySetsSecurityHeadersOnEveryResponse/gateway_ping (0.00s)
    --- FAIL: TestGatewaySetsSecurityHeadersOnEveryResponse/refused_(foreign) (0.00s)
    security_test.go:173: X-Frame-Options = ""
--- FAIL: TestGatewayKeepsAServiceOwnCSP (0.02s)
--- PASS: TestGatewayStillProxiesWebsocketUpgrades (0.02s)
FAIL
FAIL	github.com/IceWhaleTech/CasaOS-Gateway/route	0.166s
FAIL

… (22 more lines)
```
</details>

<details><summary>After (this fix)</summary>

```
# fix/p1-backend-security: #19 regression tests

$ (cd services/gateway && go test -race -v -run "TestGateway|TestParseAllowedOrigins" ./route/)
--- PASS: TestGatewayRefusesCrossOriginRequests (0.04s)
    --- PASS: TestGatewayRefusesCrossOriginRequests/no_Origin_(curl,_navigation,_same-origin_GET) (0.01s)
    --- PASS: TestGatewayRefusesCrossOriginRequests/same_origin (0.00s)
    --- PASS: TestGatewayRefusesCrossOriginRequests/same_origin,_different_case (0.00s)
    --- PASS: TestGatewayRefusesCrossOriginRequests/configured_origin (0.00s)
    --- PASS: TestGatewayRefusesCrossOriginRequests/reverse_proxy_reporting_X-Forwarded-Host (0.00s)
    --- PASS: TestGatewayRefusesCrossOriginRequests/other_website,_simple_POST_(CSRF) (0.00s)
    --- PASS: TestGatewayRefusesCrossOriginRequests/other_website,_CORS_read (0.00s)
    --- PASS: TestGatewayRefusesCrossOriginRequests/other_website,_preflight (0.00s)
    --- PASS: TestGatewayRefusesCrossOriginRequests/other_website,_websocket_handshake (0.00s)
    --- PASS: TestGatewayRefusesCrossOriginRequests/other_port_on_this_host_(an_app) (0.00s)
    --- PASS: TestGatewayRefusesCrossOriginRequests/sandboxed_frame_or_file://_page (0.00s)
    --- PASS: TestGatewayRefusesCrossOriginRequests/non-web_scheme (0.00s)
--- PASS: TestGatewaySetsSecurityHeadersOnEveryResponse (0.02s)
    --- PASS: TestGatewaySetsSecurityHeadersOnEveryResponse/UI_page (0.01s)
    --- PASS: TestGatewaySetsSecurityHeadersOnEveryResponse/API_response (0.00s)
    --- PASS: TestGatewaySetsSecurityHeadersOnEveryResponse/gateway_ping (0.00s)
    --- PASS: TestGatewaySetsSecurityHeadersOnEveryResponse/refused_(foreign) (0.00s)
--- PASS: TestGatewayKeepsAServiceOwnCSP (0.01s)
--- PASS: TestGatewayStillProxiesWebsocketUpgrades (0.01s)
--- PASS: TestParseAllowedOrigins (0.00s)
PASS
ok  	github.com/IceWhaleTech/CasaOS-Gateway/route	1.114s

$ (cd services/core-api && go test -v -run TestRoutersDoNotAllowOtherOrigins ./route/)
--- PASS: TestRoutersDoNotAllowOtherOrigins (0.00s)
PASS
ok  	github.com/IceWhaleTech/CasaOS/route	0.023s

$ (cd services/user-service && go test -v -run TestUserRouterDoesNotAllowOtherOrigins ./route/)
--- PASS: TestUserRouterDoesNotAllowOtherOrigins (0.00s)
PASS
ok  	github.com/IceWhaleTech/CasaOS-UserService/route	0.014s

$ go vet (route and common packages of the 6 touched modules)
services/gateway: clean
services/core-api: clean
services/user-service: clean
services/app-management: clean
services/storage-service: clean
services/message-bus: clean

# Built UI loaded in headless Chrome through the gateway handler (temporary harness, not committed).
# The UI boots and renders the login page with no CSP violation; the control page with an inline script is blocked.
    zz_csp_ui_test.go:73: page /: 3 console lines
    zz_csp_ui_test.go:75: [23438:23438:1101/203005.448089:INFO:CONSOLE:82] "%c
    zz_csp_ui_test.go:75: [23438:23438:1101/203005.476832:INFO:CONSOLE:9394] "Download the Vue Devtools extension for a better development experience:
    zz_csp_ui_test.go:75: [23438:23438:1101/203005.687602:INFO:CONSOLE:0] "[DOM] Password field is not contained in a form: (More info: https://goo.gl/9p2vKq) %o", source: http://127.0.0.1:37205/#/login (0)
    zz_csp_ui_test.go:73: page /#/login: 3 console lines
    zz_csp_ui_test.go:75: [23848:23848:1101/203036.171113:INFO:CONSOLE:82] "%c
    zz_csp_ui_test.go:75: [23848:23848:1101/203036.201486:INFO:CONSOLE:9394] "Download the Vue Devtools extension for a better development experience:
    zz_csp_ui_test.go:75: [23848:23848:1101/203036.453982:INFO:CONSOLE:0] "[DOM] Password field is not contained in a form: (More info: https://goo.gl/9p2vKq) %o", source: http://127.0.0.1:37205/#/login (0)
    zz_csp_ui_test.go:73: page /csp-control.html: 1 console lines
    zz_csp_ui_test.go:75: [26724:26724:1101/203105.977283:INFO:CONSOLE:1] "Executing inline script violates the following Content Security Policy directive 'script-src 'self' 'unsafe-eval''. Either the 'unsafe-inline' keyword, a hash ('sha256-rswx0ZaM7hgW5QMX6
--- PASS: TestCSPWithBuiltUI (90.93s)
PASS
ok  	github.com/IceWhaleTech/CasaOS-Gateway/route	90.941s
```
</details>

### 📸 Evidence: before → after

**Before — vulnerable (`main` @ `0bce40d`)**

![Issue #19 before the fix](https://github.com/6dainas/6DAiNAS-OS/blob/ec6c882d5fb481e61fdcb85d61fa8be952c6dae8/issue-19/before.png?raw=true)

**After — fixed (`fix/audit-p0`)**

![Issue #19 after the fix](https://github.com/6dainas/6DAiNAS-OS/blob/ec6c882d5fb481e61fdcb85d61fa8be952c6dae8/issue-19/after.png?raw=true)

<details><summary>Animated before → after (GIF)</summary>

![Issue #19 before and after](https://github.com/6dainas/6DAiNAS-OS/blob/ec6c882d5fb481e61fdcb85d61fa8be952c6dae8/issue-19/before-after.gif?raw=true)

</details>

<sub>Images are stored on the [`audit/evidence`](https://github.com/6dainas/6DAiNAS-OS/tree/ec6c882d5fb481e61fdcb85d61fa8be952c6dae8/issue-19) branch (commit `ec6c882`) and show real command output recorded while fixing this issue.</sub>

<sub>Engineering was done by a Claude subagent working on the P1 batch; the coordinating session reviewed the commit and test output before posting this report.</sub>
