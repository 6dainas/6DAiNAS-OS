# 6DAiNAS-OS — Phase Tracker

> Tracks high-level phases of the upstream CasaOS rebuild & 6DAiNAS-OS evolution.  
> Last updated: **2026-05-17 (Phase 3.3 — Platform path abstraction shipped + validated on EC2 via v0.5.4 release)**

---

## Phase Overview

| Phase | Name | Status | Date | Summary |
|-------|------|--------|------|---------|
| Pre-1 | Environment Setup | ✅ Complete | 2026-05-11 | Docker 29.4.3 installed, pnpm 9.0.6 via Corepack |
| 0 | Monorepo Consolidation | ✅ Complete | 2026-05-11 | 11 CasaOS repos → single git subtree monorepo |
| 1 | Build Stabilization | ✅ Complete | 2026-05-11 | All 7 Go services + UI built, Docker validated |
| 2 | Runtime Stabilization | ✅ Complete | 2026-05-11 | 3 critical bugs fixed, 6 scripts, Docker dev env |
| 3 | Controlled Rebranding | ✅ Complete | 2026-05-11 | Full 6DAiNAS-OS branding, 0 CasaOS leaks |
| 3.1 | Systemd Boot-Order Fix | ✅ Complete | 2026-05-17 | 9 unit files: `After=casaos-*`→`6dainas-*`, `Description=` rebranded; ordering validated to µs precision (gateway→bus→user→core→storage→app-mgmt) |
| 3.2 | Production Install Validation | ✅ Complete | 2026-05-17 | Local-build path via `installer/install.sh -p ./build` proven end-to-end; 6 services systemd-managed; 6-check stability test passed |
| 3.3 | Platform Path Abstraction (P1+P2+P3) | ✅ Complete | 2026-05-17 | New `pkg/platform` Go module + `scripts/lib/paths.sh` are the single source of truth for `/etc/casaos`, `/var/run/casaos`, `/var/lib/casaos`, `/var/log/casaos`, `/usr/share/casaos`. 14 Go files + 7 shell scripts migrated. Defaults stay at legacy paths (zero behavior change, rename-ready). Env override via `SIXDAINAS_*_DIR`. Hot-swapped on prod (0 restarts). Released as [v0.5.4](https://github.com/6dainas/6DAiNAS-OS/releases/tag/v0.5.4), CI published all 8 tarballs, **fresh EC2 install verified end-to-end** ([Refactor-Test-01](../Refactor-Test/Refactor-Test-01)) — zero install/runtime regressions. P4–P6 (default flip + migration script) plan'd at [Refactor-Planning.md](../Refactor-Planning.md). |
| 4A | Security & Auth Hardening | 🔲 Not Started | — | HTTPS/TLS, rate limiting, JWT hardening |
| 4B | CI/CD & Testing Automation | 🔲 Not Started | — | GitHub Actions, integration tests |
| 4C | Monitoring & Observability | 🔲 Not Started | — | Prometheus, Grafana, alerting |
| 4D | Multi-node & Plugin Architecture | 🔲 Not Started | — | Network service discovery, plugin API |

---

## Phase Details

### Pre-Phase-1: Environment Setup ✅

| Task | Status | Notes |
|------|--------|-------|
| Install Docker Engine (official apt repo) | ✅ | Docker 29.4.3, Compose v5.1.3, Buildx v0.33.0 |
| Fix pnpm version mismatch | ✅ | `corepack enable` → pnpm 9.0.6 per UI's packageManager field |
| Verify Go toolchain | ✅ | Go 1.22.5 — satisfies all modules (require go 1.21) |
| Verify Node.js | ✅ | Node v22.22.1 LTS |

### Phase 0: Monorepo Consolidation ✅

| Task | Status | Notes |
|------|--------|-------|
| Choose merge strategy | ✅ | Git subtree (preserves upstream history, allows future `git subtree pull`) |
| Choose directory layout | ✅ | Role-based: services/ apps/ data/ |
| Move Reference mirror | ✅ | `/home/sixdainas/6DAiNAS-OS-reference/` |
| Subtree-add all 11 components | ✅ | 11 `git subtree add --squash` operations |
| Create go.work | ✅ | 7 Go modules linked |
| Create pnpm-workspace.yaml | ✅ | apps/ui |
| Create .gitignore | ✅ | Go + Node + Docker + binaries |

### Phase 1: Build Stabilization ✅

| Task | Status | Notes |
|------|--------|-------|
| Build message-bus | ✅ | 26 MB, pure Go, zero issues |
| Build gateway | ✅ | 17 MB, clean |
| Build user-service | ✅ | 24 MB, `go generate` required |
| Build storage-service | ✅ | 77 MB, `go generate` required, large (rclone) |
| Build app-management | ✅ | 93 MB, **GOWORK=off required** (CasaOS-Common version conflict) |
| Build core-api | ✅ | 32 MB, `go generate` required, skip Makefile |
| Build cli | ✅ | 40 MB, `go generate` (5 remote OpenAPI specs) |
| Build UI (pnpm) | ✅ | 39 MB dist, removed dead dep `@icewhale/icewhale-files-openapi` |
| Validate Docker runtime | ✅ | 29.4.3, socket live, 160+ app-store definitions |
| Verify app-store repos | ✅ | Pure JSON data catalogs, not buildable |

### Phase 2: Runtime Stabilization ✅

| Task | Status | Notes |
|------|--------|-------|
| Map service dependency graph | ✅ | gateway→message-bus→user-service→core-api→storage→app-mgmt |
| Start all 6 services | ✅ | All running, 36 gateway routes registered |
| Fix nil-pointer crash (3 services) | ✅ | `response.StatusCode()` on nil after error — added `continue` |
| Fix EventListen nil crash | ✅ | Read error + nil Uuid dereference — added `break` + nil guard |
| Fix core-api v2 router panic | ✅ | Content-Type header bounds check |
| Validate WebSocket | ✅ | socket.io handshake working, event types registered |
| Validate gateway routing | ✅ | 36 routes, all endpoints tested |
| Crash resilience test | ✅ | Kill message-bus → user-service survives, auto-reconnects |
| Create healthcheck.sh | ✅ | 161 lines, color-coded status table |
| Create service-manager.sh | ✅ | 274 lines, start/stop/restart/status/logs |
| Create log-viewer.sh | ✅ | 202 lines, follow/errors/per-service |
| Create watchdog.sh | ✅ | 178 lines, auto-restart with --once flag |
| Create backup.sh | ✅ | 172 lines, backup/restore, keeps last 5 |
| Create docker-test.sh | ✅ | 142 lines, 8/8 tests pass |
| Create Docker dev environment | ✅ | Dockerfile.dev + docker-compose.dev.yml + entrypoint.sh |

### Phase 3: Controlled Rebranding ✅

| Task | Status | Notes |
|------|--------|-------|
| Audit all CasaOS strings | ✅ | 38 distinct changes, 11 asset files, ~55 code-only (skip) |
| Rebrand 31 i18n locale files | ✅ | 20 keys each, "CasaOS" → "6DAiNAS-OS", "CasaOS HD" → "6DAiNAS HD" |
| Rebrand 6 hardcoded Vue strings | ✅ | MountList, AppsInstallation, AppPanel, UpdateComplete, Terminal, StorageCombination |
| Rebrand HTML + manifest | ✅ | Title, noscript, webmanifest name/short_name |
| Rebrand installer scripts | ✅ | install.sh (8 lines) + casaos-uninstall.sh (4 lines) |
| Replace 11 logo/favicon assets | ✅ | Official 6DAiNAS-OS branding from docs/6DAINAS-Assets/ |
| Fix BrandBar footer | ✅ | "IceWhale" → "6DAiNAS-OS", RSS error handling added |
| Fix settings branding leak | ✅ | $t() key mismatch in TopBar.vue + Home.vue |
| Replace blog.casaos.io URL | ✅ | → os-blog.6dainas.cloud in consent message (31 locales) |
| Verify blog RSS live | ✅ | os-blog.6dainas.cloud returns "6DAiNAS OS v0.4.15 Released" |
| Full integration test | ✅ | All services 200, 0 CasaOS in HTML, branding clean |
| Preserve backend identifiers | ✅ | Go imports, API routes, configs, systemd — all untouched |

### Phase 3.1: Systemd Boot-Order Fix ✅ (2026-05-17)

| Task | Status | Notes |
|------|--------|-------|
| Audit all 9 unit files for casaos-* refs | ✅ | 7 `.service` + 2 `.service.buildroot`; cross-references between renamed units silently no-op'd |
| Rewrite `After=casaos-*` → `After=6dainas-*` | ✅ | Surgical; no port, logic, ExecStart, or path changes |
| Rewrite `Description=CasaOS …` → `6DAiNAS …` | ✅ | All units except `rclone.service` (real 3rd-party) |
| Fix `Description=Hello World` in local-storage-first | ✅ | → `6DAiNAS Local Storage Init (oneshot)` |
| Validate ordering on parallel start | ✅ | µs-precise: gateway→bus(+73µs)→user(+108µs)→core(+204µs)→storage(+226µs)→app(+309µs) |

### Phase 3.2: Production Install Validation ✅ (2026-05-17)

| Task | Status | Notes |
|------|--------|-------|
| Build all 6 Go binaries locally (CGO=0) | ✅ | gateway/message-bus/user-service/core-api/local-storage/app-management; 270 MB total; all respond to `-v` |
| Build UI bundle (pnpm) | ✅ | 353 files (40 MB); index.html + app.c36b297b.js shipped |
| Assemble release-shaped `build/` tree | ✅ | sysroot merged + binaries + UI + scripts/migration + scripts/setup (incl. service.d/ trees — BUG-006) |
| Run `sudo bash installer/install.sh -p build` | ✅ | Idempotent re-run after BUG-006 discovery; full migration + setup ran clean |
| Verify all 6 systemd units active | ✅ | Zero restarts, 300 MB total RSS, 0 failed units system-wide |
| Smoke 12 endpoints through gateway | ✅ | Latencies 21–67 ms, 36 routes registered |
| Restart-resilience: kill gateway | ✅ | 67 ms dispatch + 1 s rebound; other 5 untouched (no cascade) |
| Light HTTP load 200 req @ 50 concurrent | ✅ | 200/200 success, p95 12 ms, 271 req/s |
| Full stop+parallel-start cycle | ✅ | 445 ms total; boot ordering enforced |
| Production listening at http://localhost/ | ✅ | `pong from gateway service` |

### Phase 3.3: Platform Path Abstraction (P1+P2+P3) ✅ (2026-05-17)

Decision: **staged rollout** per [`Refactor-Planning.md`](../Refactor-Planning.md) § 11.2 — capture all the architectural value of a single source of truth for filesystem paths WITHOUT renaming any path on disk. Defaults still resolve to `/etc/casaos`, `/var/lib/casaos`, etc.

| Task | Status | Notes |
|------|--------|-------|
| P1: Create `pkg/platform/paths.go` Go module | ✅ | Module `github.com/6dainas/6DAiNAS-OS/pkg/platform`. 5 root functions, 11 sub-roots, 4 per-service helpers. Env-var override via `SIXDAINAS_*_DIR`. 6 unit tests pass. Added to `go.work`. |
| P2: Migrate Go source to `platform.*()` | ✅ | 11 Go files across 6 services + cli: 3 config-constant files (`const`→`var`), 2 `ShellPath` defaults, route handlers (`user.go`, `health.go`, `system.go`, `docker.go`, `merge.go`), `apps/cli/cmd/root.go`. Migration-tool files + `main.go` embed directives deliberately untouched. |
| P3: Create `scripts/lib/paths.sh` + migrate ops scripts | ✅ | Shared bash exports matching `SIXDAINAS_*_DIR` env vars. 7 scripts source it: `healthcheck`, `service-manager`, `log-viewer`, `watchdog`, `backup`, `docker-test`, `deploy/entrypoint`. Per-distro setup/cleanup scripts + systemd units + Dockerfile.dev left for P4 (default-flip release). |
| Build + unit tests | ✅ | `go test ./pkg/platform/` 6/6 pass; `go build` clean for all 7 binaries (270 MB); `bash -n` syntax OK on 8 modified scripts; env override end-to-end verified |
| Hot-swap on production install | ✅ | Pre-swap backup at `/tmp/6dainas-rollback-20260517-054646/` (262 MB); all 6 systemd units `active` immediately post-swap, 0 restarts, `/ping` returns `pong`, 36 routes registered (same as pre-swap) |
| **v0.5.4 release** (tag + GitHub release + CI tarballs) | ✅ | Tag `v0.5.4` on commit `3557b940`; GitHub release [v0.5.4](https://github.com/6dainas/6DAiNAS-OS/releases/tag/v0.5.4); SIXDAINAS_VERSION bumped to `v0.5.4` in install.sh + update.sh; CI published all 8 tarballs to `install.6dainas.cloud/releases/v0.5.4/` within minutes |
| **Fresh-install validation on EC2** ([Refactor-Test-01](../Refactor-Test/Refactor-Test-01)) | ✅ | Fresh AWS EC2 t-class Ubuntu 26.04, `curl -fsSL https://install.6dainas.cloud/ \| bash` pulled v0.5.4 tarballs, ran the full installer end-to-end, all 6 services reached `is running`, banner displayed `6DAiNAS-OS v0.5.4 is running at:`, UI rendered (screenshot: dashboard + system status + storage widget + 3 apps incl. AdGuard Home). Refactor proven invisible to install/runtime/UI paths. |
| **Install / runtime regressions from refactor** | ✅ NONE | Every error in the test log was either (a) pre-existing in v0.5.3 — `pushd: ubuntu/resolute` BUG-004, `CURRENT_BIN_FILE_LEGACY_NOT_FOUND` benign sentinels, initial message-bus start failure recovered via `Restart=always` — or (b) pre-existing UI bugs surfaced in the browser console — `/v1/container` 404 BUG-001, `/v2/local_storage/merge` 503 mergerfs-absent |

**Commits:** `00ac00af` (plan) → `6af8dda4` (P1) → `7a24584b` (P2) → `5bac7b1a` (P3) → `ed408698` (Log: Session 22) → `3557b940` (Release v0.5.4).

**Reversibility (three layers, all live):**
- Running binaries: `cp -av /tmp/6dainas-rollback-20260517-054646/* /usr/bin/` + systemctl restart (local prod install)
- Source: `git revert 3557b940 ed408698 5bac7b1a 7a24584b 6af8dda4 00ac00af` (each phase independently revertable)
- Behavior: there is none to revert; defaults resolve to legacy paths identical to v0.5.3

**Still not tested:** app install/uninstall lifecycle beyond AdGuard Home; backup/restore through migrated scripts; 24h dogfooding window; reboot persistence on the EC2 install.

**Carry-overs to next session** (separate from this refactor):
- BUG-001 `/v1/container 404` UI dead route + BUG-002 `x-casaos` extension log spam — visible in the EC2 test screenshot's browser console; closing them needs a v0.5.5 patch
- `/v2/local_storage/merge` 503 — release tarballs don't bundle `mergerfs` binary; needs `mergerfs` added to installer dep list
- BUG-004 `pushd: ubuntu/resolute` — add `resolute/` symlink or fix fallback chain to be silent

### Phase 4: Enterprise Hardening 🔲

Not started. Planned sub-phases:

| Sub-Phase | Scope |
|-----------|-------|
| 4A | HTTPS/TLS, rate limiting, CORS, CSP, JWT hardening, Docker socket proxy |
| 4B | GitHub Actions CI/CD, integration tests, automated builds |
| 4C | Prometheus metrics, Grafana dashboards, alerting rules |
| 4D | Network service discovery, multi-node, plugin API |
