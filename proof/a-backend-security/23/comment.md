## ✅ Fixed — completion report

| | |
|---|---|
| **Status** | Completed (fix committed and pushed) |
| **Reported at** | 2026-11-01 21:09:14 UTC · 2026-11-02 02:39:14 IST |
| **Commit** | [`07aa561`](https://github.com/6dainas/6DAiNAS-OS/commit/07aa5615152a36f2a0f732d061b648b2bec4f12e) (committed 2026-11-01T20:38:16+00:00) |
| **Branch** | [`fix/p1-backend-security`](https://github.com/6dainas/6DAiNAS-OS/tree/fix/p1-backend-security). Ships to users once merged into `main` and released. |

### What was wrong
Two endpoints fetched a URL chosen by the caller and returned the full response. `GET /v1/sys/proxy?url=` (`route/v1/system.go`) used a plain HTTP client. `GET /v1/other/search` (`route/v1/other.go` → `service/other.go` `AgentSearch`) used resty. Any token holder could use the NAS to reach the 6DAiNAS service ports on 127.0.0.1, cloud metadata at 169.254.169.254, and admin pages that are only reachable on the LAN. The response body came back to the caller.

### What changed
- `services/core-api/route/v1/other.go` deleted, `AgentSearch` removed from `service/other.go`, and the `/v1/other/search` route removed from `route/v1.go`. Nothing in the UI or the services called it.
- `services/core-api/route/v1/proxy.go` (new; the old handler was removed from `system.go`): `/v1/sys/proxy` now fetches only `https://os-blog.6dainas.cloud/...`, the dashboard news feed and its only caller (`BrandBar.vue`). Any other scheme, host or port, and any URL with credentials, gets 400 before a request is made. Redirects are re-checked against the allow-list (at most 3). The body is capped at 2 MiB and served as `text/plain`.
- `pkg/platform/publichttp.go` (new): `IsPublicAddress` and `PublicOnlyHTTPClient`. The dialer's `Control` hook refuses loopback, private, link-local, CGNAT, multicast, reserved and documentation ranges (also in IPv4-mapped, NAT64 and 6to4 form). The check runs on the IP actually dialled after DNS resolution, so DNS rebinding is covered. Environment proxies are ignored.
- Tests: `pkg/platform/publichttp_test.go`, `core-api/route/v1/proxy_ssrf_test.go`, `core-api/route/v1/proxy_test.go`, `core-api/route/ssrf_routes_test.go`.

### Proof
`before.txt` runs the new tests on origin/main: `/v1/sys/proxy` fetched a loopback service port, both as `127.0.0.1` and as `localhost`, and returned its body ("internal secret", 200). The internal server received 2 requests, and `/v1/other/search` was still registered. Only local targets were used, so the unfixed code never contacted the sandbox's metadata or network. `after.txt` shows every target refused with 400 and no request reaching the server. It also shows that an allowed name resolving to 127.0.0.1 is refused at connect time, that redirects to internal addresses are not followed, and that the feed still works and comes back as plain text. All tests pass with `-race`, and `go vet` is clean apart from the known `notify.go` warning.

### Still to verify on a device
- The dashboard news feed still loads on a NAS with internet access (the real host could not be reached from the sandbox).
- A NAS that can reach the internet only through an HTTP proxy can no longer load the news feed, because environment proxies are ignored on purpose.
- `ExternalLinkPanel.vue` still has an unused method `getLinkAppByHost` that would call `/v1/sys/proxy` with a LAN URL. It is dead code today and would now get 400.

### Raw output
<details><summary>Before (on <code>main</code>)</summary>

```
# origin/main 91e4e1a: #23 regression tests run against the unfixed code
# (targets limited to this machine: loopback service port, localhost, [::1], file://)

$ (cd services/core-api && go test -v -run "TestSystemProxyRefuses|TestSearchProxyRouteIsRemoved" ./route/...)
    ssrf_routes_test.go:17: GET /v1/other/search is still registered
--- FAIL: TestSearchProxyRouteIsRemoved (0.00s)
FAIL
FAIL	github.com/IceWhaleTech/CasaOS/route	0.014s
    proxy_ssrf_test.go:44: http://127.0.0.1:33855/v1/users/current: status = 200, want 400 (body "internal secret")
    proxy_ssrf_test.go:47: http://127.0.0.1:33855/v1/users/current: response leaked the internal page
    proxy_ssrf_test.go:44: http://localhost:33855: status = 200, want 400 (body "internal secret")
    proxy_ssrf_test.go:47: http://localhost:33855: response leaked the internal page
    proxy_ssrf_test.go:44: http://[::1]:8080/: status = 500, want 400 (body "{\"success\":500,\"message\":\"Get \\\"http://[::1]:8080/\\\": dial tcp [::1]:8080: socket: address family not supported by protocol\",\"data\":null}\n")
    proxy_ssrf_test.go:44: file:///etc/shadow: status = 500, want 400 (body "{\"success\":500,\"message\":\"Get \\\"file:///etc/shadow\\\": unsupported protocol scheme \\\"file\\\"\",\"data\":null}\n")
    proxy_ssrf_test.go:51: internal server received 2 requests
--- FAIL: TestSystemProxyRefusesInternalAndArbitraryURLs (0.00s)
FAIL
FAIL	github.com/IceWhaleTech/CasaOS/route/v1	0.016s
FAIL
```
</details>

<details><summary>After (this fix)</summary>

```
# fix/p1-backend-security: #23 regression tests

$ (cd pkg/platform && go test -race -v -run "TestIsPublicAddress|TestPublicOnly" .)
--- PASS: TestIsPublicAddress (0.00s)
--- PASS: TestPublicOnlyHTTPClientRefusesLocalAddresses (0.00s)
--- PASS: TestPublicOnlyHTTPClientIgnoresEnvironmentProxy (0.00s)
PASS
ok  	github.com/6dainas/6DAiNAS-OS/pkg/platform	1.020s

$ (cd services/core-api && go test -race -v -run "TestSystemProxy|TestValidateProxyURL|TestSearchProxyRouteIsRemoved" ./route/...)
--- PASS: TestSearchProxyRouteIsRemoved (0.00s)
PASS
ok  	github.com/IceWhaleTech/CasaOS/route	1.045s
--- PASS: TestSystemProxyRefusesInternalAndArbitraryURLs (0.00s)
--- PASS: TestValidateProxyURL (0.00s)
--- PASS: TestSystemProxyFetchesTheFeedAsPlainText (0.01s)
--- PASS: TestSystemProxyDoesNotFollowRedirectsOffTheAllowList (0.01s)
--- PASS: TestSystemProxyRefusesAllowedNameThatResolvesLocally (0.00s)
--- PASS: TestSystemProxyLimitsResponseSize (0.10s)
PASS
ok  	github.com/IceWhaleTech/CasaOS/route/v1	1.161s

$ go vet
pkg/platform: clean
services/core-api: service/notify.go:244:9: GetList passes lock by value: github.com/IceWhaleTech/CasaOS/service.notifyServer contains golang.org/x/sync/syncmap.Map contains sync.noCopy
service/notify.go:346:9: return copies lock value: golang.org/x/sync/syncmap.Map contains sync.noCopy
(the notify.go copylocks warnings are the known pre-existing ones)
```
</details>

### 📸 Evidence: before → after

**Before — vulnerable (`main` @ `0bce40d`)**

![Issue #23 before the fix](https://github.com/6dainas/6DAiNAS-OS/blob/ec6c882d5fb481e61fdcb85d61fa8be952c6dae8/issue-23/before.png?raw=true)

**After — fixed (`fix/audit-p0`)**

![Issue #23 after the fix](https://github.com/6dainas/6DAiNAS-OS/blob/ec6c882d5fb481e61fdcb85d61fa8be952c6dae8/issue-23/after.png?raw=true)

<details><summary>Animated before → after (GIF)</summary>

![Issue #23 before and after](https://github.com/6dainas/6DAiNAS-OS/blob/ec6c882d5fb481e61fdcb85d61fa8be952c6dae8/issue-23/before-after.gif?raw=true)

</details>

<sub>Images are stored on the [`audit/evidence`](https://github.com/6dainas/6DAiNAS-OS/tree/ec6c882d5fb481e61fdcb85d61fa8be952c6dae8/issue-23) branch (commit `ec6c882`) and show real command output recorded while fixing this issue.</sub>

<sub>Engineering was done by a Claude subagent working on the P1 batch; the coordinating session reviewed the commit and test output before posting this report.</sub>
