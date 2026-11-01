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
