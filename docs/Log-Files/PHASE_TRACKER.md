# 6DAiNAS-OS — Phase Tracker

> Tracks high-level phases of the upstream CasaOS rebuild & 6DAiNAS-OS evolution.  
> Last updated: **2026-12-08 (Session 28 — v0.6.0-beta.8, the first signed release; audit milestones at 31 of 68 issues closed; 6D AI plan proposed as Phase 6)**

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
| 4.0 | Platform Path Rename → v0.6.0-beta | ✅ Complete | 2026-05-18 | First behavior-changing release. Sub-phases P4.A→P4.E executed in sequence; full code-base sed sweep (232 files); `pkg/platform` defaults flipped; migration script + rollback bundled. Docker harness: fresh 42/42 + upgrade 36/36 + guards 3/3 all PASS. Tagged [v0.6.0-beta](https://github.com/6dainas/6DAiNAS-OS/releases/tag/v0.6.0-beta) as prerelease. |
| 4.0.2 | UI/UX Analysis & Roadmap | ✅ Complete | 2026-05-18 | Full audit of the Vue 2.7 + Buefy 0.9 frontend (`apps/ui/`) saved at [`docs/UIUX/UIUX-Report.md`](../UIUX/UIUX-Report.md). 738 lines / 20 sections + 2 appendices. Catalogs every page (4), widget (4 + meta-settings), settings toggle (~11), app-management surface (15 components, ~7000 lines; AppPanel.vue = 2200-line god-component), file browser (50+ components, 7 viewers), i18n (33 locales), telemetry pipeline, and accessibility gaps. Severity-ranks 21 issues (H-1..H-6, M-1..M-10, L-1..L-5). Proposes **12 new dashboard widgets** with ASCII mockups + data sources + effort estimates (Docker/Containers, Quick Actions, Backups, Updates Available, Power & Thermals, LAN Devices, Activity/Audit Log, RAID/Pool Health, Containers Resource Top, System Logs Tail, AI Assistant, Calendar/Tasks). Costed 6-month P0→P3 roadmap: P0 stability + telemetry opt-out + container status dot (2 wks) → P1 dedicated `/settings` page + per-widget settings (4 wks) → P2 file-browser polish + app polish (4 wks) → P3 mobile + WCAG 2.1 AA + Vue 3 migration prep (8 wks). 10 quick-wins (≤2 days each) ready to ship. 7 open product questions surfaced for stakeholder review. |
| 4.0.1 | Real-Host Install Validation + Hotfix Chain → v0.6.0-beta.{1,2,3} | ✅ Complete | 2026-05-18 | Real-host EC2 install surfaced **5 blockers the hermetic harness couldn't see** (systemctl + docker were mocked). All fixed in sequence: **BUG-007** (Cloudflare Worker filtered prereleases → out-of-tree Worker fix + reference impl at `installer/cloudflare-install-worker.js`); **BUG-008** (install.sh missing `mkdir -p /var/{log,lib,run}/6dainas-os` before service start; tmpfiles.d follow-up flagged for reboot persistence); **BUG-009** → [v0.6.0-beta.1](https://github.com/6dainas/6DAiNAS-OS/releases/tag/v0.6.0-beta.1) (12 Go files still used `constants.Default*Path` from the vendored CasaOS-Common hardcoded to `/etc/casaos` — P2's "main.go untouched" rule accidentally skipped binary init paths; replaced with `platform.*Dir()`); **BUG-010** → [v0.6.0-beta.2](https://github.com/6dainas/6DAiNAS-OS/releases/tag/v0.6.0-beta.2) (`services/core-api/build/scripts/migration/service.d/casaos/` → `service.d/6dainas/` — P4.D.1's sysroot rename missed per-service migration subfolders); **BUG-011** → [v0.6.0-beta.3](https://github.com/6dainas/6DAiNAS-OS/releases/tag/v0.6.0-beta.3) (UI telemetry silent because 5 hardcoded `/var/lib/casaos` + `/var/log/casaos` paths in `apps/ui/src/` kept `Vuex device_id` at the `'xxx'` default → `events/index.js:51` guard skipped every cloud POST → admin.6dainas.cloud showed all devices offline). Fresh-install harness rerun on the beta.3 sysroot → still 42/42 PASS. **First v0.6.0 build that actually runs end-to-end on a real host with cloud telemetry reaching the admin dashboard.** |
| 4A | Security & Auth Hardening | 🟡 In progress — 16 of 27 closed; Ed25519 release signing live from v0.6.0-beta.8 | 2026-12-08 | Auth bypasses, Samba root shares, first-admin takeover, shell injection, file confinement, authorization, signed updates, supply chain. [Milestone](https://github.com/6dainas/6DAiNAS-OS/milestone/1) |
| 4B | CI/CD & Testing Automation | 🟡 In progress — 1 of 5 closed; CI runs Go, UI, shell, path-migration and install tests on every PR | 2026-12-08 | CI on push/PR, hardened release workflow, Go toolchain, test coverage. [Milestone](https://github.com/6dainas/6DAiNAS-OS/milestone/2) |
| 4C | Monitoring & Observability | 🟡 In progress — 0 of 2 closed; #55 health service list fixed (#129), `/healthz` pending | 2026-12-08 | Prometheus, Grafana, alerting; fix health endpoint; SMART/RAID/backup features. [Milestone](https://github.com/6dainas/6DAiNAS-OS/milestone/6) |
| 4D | Multi-node & Plugin Architecture | 🔲 Not Started | — | Network service discovery, plugin API |
| 4E | Install & Upgrade Reliability | 🟡 In progress — 2 of 9 closed; transactional update with rollback, crash-loop rollback (#130), signed releases; Ubuntu 26.04 fixes in #132 | 2026-12-08 | Broken checksum lookup blocks all network installs; transactional upgrades and working rollback; v0.6.0 stable. [Milestone](https://github.com/6dainas/6DAiNAS-OS/milestone/3) |
| 4F | Production UI Stability & UX | 🟡 In progress — 1 of 7 closed | 2026-12-08 | Production build mode, session refresh, error states, Settings, i18n, accessibility, Vue 2 exit plan. [Milestone](https://github.com/6dainas/6DAiNAS-OS/milestone/4) |
| 4G | Backend Stability & Data Integrity | 🟡 In progress — 6 of 11 closed; #53 write errors/WAL (#130) and #54 crash bugs (#131) merged, issues still open for follow-ups | 2026-12-08 | Gateway map race, core-api out-of-bounds read (BUG-003), message-bus deadlock, atomic writes, graceful shutdown. [Milestone](https://github.com/6dainas/6DAiNAS-OS/milestone/7) |
| 5 | UI 2.0 Integration | 🟡 In progress — UI 2.0 merged to main (#125) and shipped in v0.6.0-beta.8 at `/ui-v2/`; 0 of 3 audit issues closed | 2026-12-08 | Finish Milestone 0/1 of `apps/ui-v2.0`, serve it from the gateway, then connect live APIs. [Milestone](https://github.com/6dainas/6DAiNAS-OS/milestone/5) |
| 4.1 | Signed Releases → v0.6.0-beta.8 | ✅ Complete | 2026-12-08 | Ed25519 signature over `checksums.txt`; installers refuse unsigned, tampered or foreign-key releases; key rotated before first use, 3 encrypted offline backups; verified on the live site and a real Ubuntu 26.04 update |
| 6 | 6D AI — local GPU tier + hosted cloud tier | 📝 Proposed | 2026-12-08 | Local GPU model at ≥12 GB VRAM + ≥32 GB RAM; opt-in `ai.6dainas.cloud` on the Claude API with Free/Plus/Pro/Max quotas. Plan in the design artifact, section 6D AI |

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

### Phase 4.0: Platform Path Rename → v0.6.0-beta ✅ (2026-05-18)

The deferred-rename gating conditions from `Legacy-Path-Naming.md` are no longer in force as of this release: defaults flipped, on-disk layout is now `/etc/6dainas-os` etc., compat symlinks preserve existing CasaOS-named bind mounts during a deprecation window.

| Sub-Phase | Scope | Status | Notes |
|-----------|-------|--------|-------|
| P4.A | Write migration + rollback scripts | ✅ | `installer/6dainas-migrate-paths.sh` (719 lines, 8 stages: preflight → backup → stop containers → atomic moves → compat symlinks → compose rewrites → container recreate → manifest write) + `installer/6dainas-migrate-paths-rollback.sh` (501 lines, manifest-driven reverse). REPORT_LOG at `/tmp` so it survives `mv /var/log/casaos /var/log/6dainas-os`. Backup tarballs use full-path basename to avoid collisions (`etc-casaos.tar`, `var-lib-casaos.tar`, etc.). |
| P4.B | Docker-based migration test harness | ✅ | `tests/migration/` — `Dockerfile`, `lib/{assert,mock-systemctl,mock-docker,seed-legacy-state}.sh`, 3 scenarios (`01-happy-path`, `02-rollback`, `03-guards`). Stateful mock systemctl tracks active units in `/tmp/mock-systemctl-state` — install.sh's stop loop transitions units active→inactive, enabling the migration script's preflight to pass when invoked from the upgrade hook. |
| P4.C | Run mandatory test scenarios | ✅ | Scenario 01 (happy path: 5 path renames + compose rewrites + manifest) PASS. Scenario 02 (rollback restores original state byte-for-byte) PASS. Scenario 03 (4 guard sub-cases — active service refused, target conflict refused, disk-space refused, lockfile refused) PASS. |
| P4.D.1 | Rename sysroot source dirs + `//go:embed` updates | ✅ | `services/*/build/sysroot/{etc,var/lib,var/run,var/log,usr/share}/casaos` → `…/6dainas-os` across all 6 services. `app-store-api` embed directives rewritten. `apps/ui/package.json` `vue-cli-service build --dest` updated to new path. |
| P4.D.2 | Sed sweep of file contents | ✅ | 232 files swept across `services/`, `apps/`, `scripts/`, `installer/`, `deploy/`. Conf samples, systemd EnvironmentFile lines, distro setup scripts, migration scripts, doc references — all flipped to new paths. Two pre-existing bugs surfaced during sweep: hardcoded `/var/lib/casaos/manifest` in install.sh + update.sh (missed in P4.D.2 grep, fixed); empty `if` block in update.sh from commit `bb2c46c5` (fixed with `:` no-op). |
| P4.D.3 | Flip platform defaults + Dockerfile.dev + docker-compose volumes + installer hooks | ✅ | `pkg/platform/paths.go` defaults flipped (`defaultConfigDir = "/etc/6dainas-os"` etc.). `Dockerfile.dev` directory creates updated. `docker-compose.dev.yml` volume bindings updated. Migration hook added to install.sh + update.sh: `if [[ -d /etc/casaos && ! -L /etc/casaos ]]; then bash "${BUILD_DIR}/scripts/6dainas-migrate-paths.sh"; fi`. |
| P4.E | App-store catalog audit | ✅ | Investigated whether app catalogs reference `/var/lib/casaos/AppData` — confirmed they use `/DATA/AppData/$AppID` (out of the migration path map), so the 24+ apps on production survive migration unchanged. |
| Step 2.A | Assemble v0.6.0 release build | ✅ | Local build artifacts merged into `build/` tree; binaries verified report `v0.6.0-beta` from `-v`. |
| Step 2.B | Fresh-install validation (Docker harness) | ✅ | `tests/install-validation/scenarios/04-fresh-install.sh` — 42/42 assertions PASS. Verified: clean install lands directly on `/etc/6dainas-os` family, no legacy paths created, no migration script invoked, all 6 systemd unit files installed, conf files written to new locations. |
| Step 2.C | Upgrade validation (v0.5.x → v0.6.0) | ✅ | `tests/install-validation/scenarios/05-upgrade.sh` — 36/36 assertions PASS. Verified: install.sh detects legacy `/etc/casaos`, stops `6dainas-*` services, invokes migration script, all 5 path roots moved atomically, compat symlinks created, user-edited conf files preserved (not overwritten), SQLite DBs byte-intact, `/DATA/AppData` byte-identical pre/post. Migration manifest written to `/var/lib/6dainas-os/MIGRATION_MANIFEST.json`. |
| Release v0.6.0-beta | Tag + push + GitHub prerelease | ✅ | Version constants bumped: `SIXDAINAS_VERSION="v0.6.0-beta"` in install.sh + update.sh, `VERSION = "0.6.0-beta"` in core-api. Commit `b74af150`, annotated tag `v0.6.0-beta`, pushed to `origin/main`. GitHub prerelease created at https://github.com/6dainas/6DAiNAS-OS/releases/tag/v0.6.0-beta with detailed notes covering breaking changes, migration design, and CI requirement to bundle migration scripts in tarball at `build/scripts/`. |
| Stable v0.6.0 promotion | 24h dogfooding on a real host | 🔲 | Hermetic Docker tests mock `systemctl` + `docker`. Real-host validation still needed: services actually bind ports, containers recreate on upgrade, UI serves over HTTP, no regressions over 24h. Triggers promotion of `v0.6.0-beta` → `v0.6.0` (drops prerelease flag). |

**Commits (P4.0 phases — partial list):**
- `034509ab` P4.D.3 — Flip defaults + Dockerfile.dev + docker-compose volumes + installer hooks
- `57769200` Step 2 validation — fresh install + v0.5.x→v0.6.0 upgrade both PASS
- `b74af150` Release v0.6.0-beta — Platform path rename, first behavior-changing release

**CI requirement (read if you're packaging release tarballs):** the tarball MUST include `build/scripts/6dainas-migrate-paths.sh` and `build/scripts/6dainas-migrate-paths-rollback.sh` (install.sh + update.sh look there). Without these, in-place v0.5.x → v0.6.0-beta upgrades fail with `Migration script not in build` at the upgrade hook.

**Not in scope for this phase (deferred):**
- Catalog expansion (own AppStore beyond the migrated 232 apps)
- Own CDN packaging at `install.6dainas.cloud`
- Upstream CasaOS sync tooling

### Phase 4.0.1: Real-Host Install Hotfix Chain → v0.6.0-beta.{1,2,3} ✅ (2026-05-18)

The hermetic Docker harness for Phase 4.0 mocked `systemctl`, `docker`, and `curl` (to intercept install.6dainas.cloud). When the user took v0.6.0-beta to a real AWS EC2 host, five blockers surfaced one after another that the harness fundamentally couldn't see. Each one was fixed and validated before the next bug was visible — the install needed to get past each layer to reveal the next.

| Bug | Layer | Tag | Commit | Fix |
|-----|-------|-----|--------|-----|
| **BUG-007** | CDN proxy | _(out-of-tree)_ | `37d1d63c` (diagnosis + reference Worker) | Cloudflare Worker behind `install.6dainas.cloud` filtered `prerelease == true` releases → returned 9-byte `"404: Not Found"` for every v0.6.0-beta asset URL. `install.sh`'s `curl` saved those 9 bytes as the .tar.gz → `gzip: stdin: not in gzip format`. Fixed via Cloudflare-dashboard update; reference Worker shipped at `installer/cloudflare-install-worker.js` so future deploys can be reproduced from this repo. ([Installer-Bug-11-Fix.md](../Installer_Bug/Installer-Bug-11-Fix.md)) |
| **BUG-008** | install.sh | `5af985c8` | install.sh patch | After CDN fixed, all 6 services failed at first start. `Job for X failed because the control process exited with error code` masked by install.sh's misleading `Service X does not exist` text. Root cause: `/var/log/6dainas-os/` and `/var/run/6dainas-os/` never created on fresh hosts — no sysroot ships them as empty dirs, no setup script makes them, no `RuntimeDirectory=` in unit files (removed in v1.0.6 per MASTER_LOG). install.sh now `mkdir -p`s the 3 dirs before the start loop. Follow-up: `RuntimeDirectory=6dainas-os` + `RuntimeDirectoryPreserve=yes` in unit files OR `/usr/lib/tmpfiles.d/6dainas-os.conf` for reboot persistence (`/var/run` is tmpfs). ([Installer-Bug-12-Fix.md](../Installer_Bug/Installer-Bug-12-Fix.md)) |
| **BUG-009** | Go binaries | [v0.6.0-beta.1](https://github.com/6dainas/6DAiNAS-OS/releases/tag/v0.6.0-beta.1) `27af81b5` | 12 files | After mkdir, services STILL panicked. journalctl: `panic: open /etc/casaos/gateway.ini: no such file or directory  main.init.0() services/gateway/main.go:71`. Each service binary's Go `init()` reads its config via `constants.DefaultConfigPath` (and 5 siblings) from the vendored `CasaOS-Common/utils/constants/paths.go` — which hardcodes the LEGACY `/etc/casaos`, `/var/lib/casaos`, etc. Session 22's P2 "main.go untouched" rule accidentally skipped binary init paths. P4.D.3's default flip in `pkg/platform/paths.go` was a no-op for those code paths because they never imported `pkg/platform`. Migrated 12 files (`gateway/main.go` + `common/config.go`, `core-api/main.go` + 2 config files, `app-management/` 2 config files, `message-bus/` init, `user-service/` init, `storage-service/` init + `merge.go` + `disk.go`) — `constants.Default*Path` → `platform.*Dir()`. Added `platform.FilesDir()` helper. ([Installer-Bug-13-Fix.md](../Installer_Bug/Installer-Bug-13-Fix.md)) |
| **BUG-010** | Migration scripts | [v0.6.0-beta.2](https://github.com/6dainas/6DAiNAS-OS/releases/tag/v0.6.0-beta.2) `c8b1ae17` | 1 dir rename | After BUG-009, v0.6.0-beta → v0.6.0-beta.1 upgrade failed at `03-migrate-casaos.sh` line 156: `service.d/6dainas/migration.list: No such file or directory`. The script uses `APP_NAME="6dainas"` (matches renamed binary) and looks up `service.d/${APP_NAME}/migration.list`, but the dir was still named `service.d/casaos/` — P4.D.1's sysroot rename missed per-service migration subfolders. The other 5 services were fine because their migration scripts define `APP_NAME_SHORT` separately. `git mv` of one dir. ([Installer-Bug-14-Fix.md](../Installer_Bug/Installer-Bug-14-Fix.md)) |
| **BUG-011** | UI | [v0.6.0-beta.3](https://github.com/6dainas/6DAiNAS-OS/releases/tag/v0.6.0-beta.3) `59f2aaf1` | 5 UI files | After BUG-010, install + UI + apps all work — but admin.6dainas.cloud shows all v0.6.0+ devices **offline**. Cause: 5 hardcoded `/var/lib/casaos` + `/var/log/casaos` paths in `apps/ui/src/`. The critical one is `BrandBar.vue:57` reading `/var/lib/casaos/baseinfo.conf` (backend now writes to `/var/lib/6dainas-os/baseinfo.conf` since BUG-009). Read 404s → `SET_DEVICE_ID` never fires → Vuex `device_id` stays at default `'xxx'` → `events/index.js:51` guard `if (!device_id || device_id === 'xxx') return;` skips every cloud telemetry POST. P4.D.2's sed sweep missed `apps/ui/src/` entirely. Flipped 5 paths: `BrandBar.vue` (baseinfo.conf), `Login.vue` (1/avatar.png), `UpdateModal.vue` + `UpdateCompleteModal.vue` + `ShareModal.vue` (upgrade.log). UI rebuilt; fresh-install harness still 42/42 PASS on the rebuilt sysroot. ([Installer-Bug-15-Fix.md](../Installer_Bug/Installer-Bug-15-Fix.md)) |

**Commits:** `37d1d63c` → `5af985c8` → `27af81b5` → `2f1caf67` (BUG-009 docs) → `c8b1ae17` → `eeec9029` (BUG-010 docs) → `59f2aaf1` (BUG-011 + v0.6.0-beta.3).

**Lessons learned:**
1. **Hermetic mocks hide layered failures.** systemctl + docker + curl all mocked → install.sh + binaries never actually executed against real systemd or real file dependencies. Each blocker only became visible once the preceding one was fixed. Future: keep the hermetic harness for fast regression coverage but pair it with a single real-host install pass on every release (even if manual) before declaring the build green.
2. **Path-rename sweeps need a sub-target enumeration.** P4.D.2 covered `services/`, `installer/`, `scripts/`, `deploy/` — but the sweep author's mental model of "code" didn't include vendored Go constants (BUG-009), per-service migration subfolders (BUG-010), or UI runtime path strings (BUG-011). Future renames should start from a `grep -r` of the OLD name across the WHOLE tree and explicit-exclude only known-safe categories (upstream docs, app-store catalog metadata).
3. **install.sh error masking.** `|| Show 3 "Service ${SERVICE} does not exist."` after `systemctl start` mis-attributes daemon panics as missing units; debugging time wasted assuming the unit file was the problem. Future: capture `journalctl -xeu $SERVICE` and surface the last N lines on start failure inline.

**Still pending for stable v0.6.0:**
- 24h+ dogfooding on v0.6.0-beta.3
- Reboot-persistence follow-up for BUG-008 (`/var/run` is tmpfs; needs `RuntimeDirectory=` in units or tmpfiles.d)
- `installer/update.sh:106` writes `upgrade.log` to `/tmp/6dainas-os-upgrade-<ts>.log` while core-api + UI now agree on `/var/log/6dainas-os/upgrade.log` — UI update-log render won't show update.sh-driven progress until aligned
- After all that's clean, drop the prerelease flag → v0.6.0 stable

### Phase 4: Enterprise Hardening 🔲

Not started. Planned sub-phases:

| Sub-Phase | Scope |
|-----------|-------|
| 4A | HTTPS/TLS, rate limiting, CORS, CSP, JWT hardening, Docker socket proxy |
| 4B | GitHub Actions CI/CD, integration tests, automated builds |
| 4C | Prometheus metrics, Grafana dashboards, alerting rules |
| 4D | Network service discovery, multi-node, plugin API |
| 4E | Install & upgrade reliability (added 2026-11-01) |
| 4F | Production UI stability & UX (added 2026-11-01) |
| 4G | Backend stability & data integrity (added 2026-11-01) |
| 5 | UI 2.0 integration (added 2026-11-01) |

### Phase 4 backlog from the November 2026 audit 🔲 (2026-11-01)

A full-repository audit on 2026-11-01 produced 63 prioritised tasks, tracked as GitHub issues [#1–#63](https://github.com/6dainas/6DAiNAS-OS/issues?q=label%3Aaudit-2026-11) (label `audit-2026-11`) and on the live board at https://claude.ai/artifact/7vx2vRrDjJMkQJMZxD27p6. Full report: [`docs/Audit/2026-11-Repository-Audit.md`](../Audit/2026-11-Repository-Audit.md). Priorities: P0 fix now, P1 next, P2 planned, P3 later; security work comes first within each priority.

Scores: overall readiness **2.9/10** · security 2.7 · stability 3.5 · reliability 2.5 · UX 4.0 · UI 2.0 readiness 2.0.

> ⚠️ Security hardening that MASTER_LOG records as done in May 2026 (JWT skipper removal, rate limiting, CSP, `User=6dainas`, Ed25519 OTA, RBAC) is **not in the shipping tree** — it exists only in the merged-away history `8a52955`. See [#8](https://github.com/6dainas/6DAiNAS-OS/issues/8).

#### Phase 4A — Security & Auth Hardening (27 tasks; P0: 8 · P1: 13 · P2: 6)

GitHub milestone: [Phase 4A — Security & Auth Hardening](https://github.com/6dainas/6DAiNAS-OS/milestone/1)

| ID | Priority | Severity | Task | Issue |
|----|----------|----------|------|-------|
| SEC-01 | P0 | High | Message bus accepts unauthenticated requests via spoofed Host or Upgrade headers | [#1](https://github.com/6dainas/6DAiNAS-OS/issues/1) |
| SEC-02 | P0 | High | Samba shares are guest-writable and force every user to root | [#2](https://github.com/6dainas/6DAiNAS-OS/issues/2) |
| SEC-03 | P0 | High | Anyone on the LAN can claim the first admin account | [#3](https://github.com/6dainas/6DAiNAS-OS/issues/3) |
| SEC-04 | P0 | High | Every service skips authentication for loopback callers | [#4](https://github.com/6dainas/6DAiNAS-OS/issues/4) |
| SEC-05 | P0 | High | Root shell injection in storage mount, including through disk labels | [#5](https://github.com/6dainas/6DAiNAS-OS/issues/5) |
| SEC-06 | P0 | High | Production UI bundle embeds the build machine's entire environment | [#6](https://github.com/6dainas/6DAiNAS-OS/issues/6) |
| SEC-07 | P0 | High | Link-triggered XSS through the unauthenticated /launch route | [#7](https://github.com/6dainas/6DAiNAS-OS/issues/7) |
| SEC-08 | P0 | High | Security fixes recorded in MASTER_LOG are missing from the shipping code | [#8](https://github.com/6dainas/6DAiNAS-OS/issues/8) |
| SEC-09 | P1 | High | Sign releases and stop running updates through curl \| bash | [#12](https://github.com/6dainas/6DAiNAS-OS/issues/12) |
| SEC-11 | P1 | High | App stores come from untrusted defaults and are fetched unsafely | [#14](https://github.com/6dainas/6DAiNAS-OS/issues/14) |
| SEC-12 | P1 | High | Catalog apps ship known default passwords and shared signing secrets | [#15](https://github.com/6dainas/6DAiNAS-OS/issues/15) |
| SEC-13 | P1 | Medium | Confine the file APIs to data directories | [#16](https://github.com/6dainas/6DAiNAS-OS/issues/16) |
| SEC-14 | P1 | Medium | Add an authorization model and fix mass assignment in user update | [#17](https://github.com/6dainas/6DAiNAS-OS/issues/17) |
| SEC-15 | P1 | Medium | Tokens: refresh tokens work as access tokens, no revocation, secrets in URLs | [#18](https://github.com/6dainas/6DAiNAS-OS/issues/18) |
| SEC-16 | P1 | Medium | Lock down CORS and add browser security headers | [#19](https://github.com/6dainas/6DAiNAS-OS/issues/19) |
| SEC-17 | P1 | High | Toasts, dialogs and i18n parameters render HTML (stored XSS) | [#20](https://github.com/6dainas/6DAiNAS-OS/issues/20) |
| SEC-18 | P1 | Medium | Unauthenticated OAuth callback can mount an attacker's cloud drive | [#21](https://github.com/6dainas/6DAiNAS-OS/issues/21) |
| SEC-19 | P1 | Medium | SMB client mounts over system paths from remote share names and logs passwords | [#22](https://github.com/6dainas/6DAiNAS-OS/issues/22) |
| SEC-20 | P1 | Medium | Remove or restrict the two server-side request forgery endpoints | [#23](https://github.com/6dainas/6DAiNAS-OS/issues/23) |
| SEC-21 | P1 | Medium | Run services as non-root with systemd sandboxing; secure rclone and the bus socket | [#24](https://github.com/6dainas/6DAiNAS-OS/issues/24) |
| SEC-22 | P1 | High | Upgrade vulnerable frontend dependencies (2 critical, 93 high advisories) | [#25](https://github.com/6dainas/6DAiNAS-OS/issues/25) |
| SEC-23 | P2 | Medium | Per-client login rate limiting; hide the username list | [#35](https://github.com/6dainas/6DAiNAS-OS/issues/35) |
| SEC-24 | P2 | Medium | Offer HTTPS for the web UI | [#36](https://github.com/6dainas/6DAiNAS-OS/issues/36) |
| SEC-25 | P2 | Medium | Installer hardening: cwd execution, /tmp races, unverified third-party scripts | [#37](https://github.com/6dainas/6DAiNAS-OS/issues/37) |
| SEC-26 | P2 | Medium | Gate privileged catalog apps with a policy check and an install warning | [#38](https://github.com/6dainas/6DAiNAS-OS/issues/38) |
| SEC-27 | P2 | Medium | Fix world-writable state directories and the unauthenticated image endpoint | [#39](https://github.com/6dainas/6DAiNAS-OS/issues/39) |
| SEC-28 | P2 | Medium | Put unauthenticated info endpoints behind auth | [#40](https://github.com/6dainas/6DAiNAS-OS/issues/40) |

#### Phase 4B — CI/CD & Testing Automation (5 tasks; P1: 2 · P2: 2 · P3: 1)

GitHub milestone: [Phase 4B — CI/CD & Testing Automation](https://github.com/6dainas/6DAiNAS-OS/milestone/2)

| ID | Priority | Severity | Task | Issue |
|----|----------|----------|------|-------|
| SEC-10 | P1 | High | Harden the release workflow and update the Go toolchain | [#13](https://github.com/6dainas/6DAiNAS-OS/issues/13) |
| CI-01 | P1 | High | Run CI on every push and pull request, and protect main | [#28](https://github.com/6dainas/6DAiNAS-OS/issues/28) |
| REL-04 | P2 | Medium | Release pipeline: fail on missing artifacts, correct prerelease flags, supported architectures | [#42](https://github.com/6dainas/6DAiNAS-OS/issues/42) |
| CI-02 | P2 | Medium | Raise backend test coverage and separate network-dependent tests | [#56](https://github.com/6dainas/6DAiNAS-OS/issues/56) |
| CLN-01 | P3 | Low | Remove committed binaries and fix the dev tooling | [#59](https://github.com/6dainas/6DAiNAS-OS/issues/59) |

#### Phase 4C — Monitoring & Observability (2 tasks; P2: 1 · P3: 1)

GitHub milestone: [Phase 4C — Monitoring & Observability](https://github.com/6dainas/6DAiNAS-OS/milestone/6)

| ID | Priority | Severity | Task | Issue |
|----|----------|----------|------|-------|
| OBS-01 | P2 | Medium | Fix the health endpoint broken by the rebrand and add /healthz | [#55](https://github.com/6dainas/6DAiNAS-OS/issues/55) |
| GAP-02 | P3 | Medium | Core NAS features: RAID/pool health, SMART alerts, scheduled backups, metrics, audit log | [#62](https://github.com/6dainas/6DAiNAS-OS/issues/62) |

#### Phase 4E — Install & Upgrade Reliability (8 tasks; P0: 1 · P1: 2 · P2: 4 · P3: 1)

GitHub milestone: [Phase 4E — Install & Upgrade Reliability](https://github.com/6dainas/6DAiNAS-OS/milestone/3)

| ID | Priority | Severity | Task | Issue |
|----|----------|----------|------|-------|
| REL-01 | P0 | Critical | Network installs and updates always fail at the checksum check | [#9](https://github.com/6dainas/6DAiNAS-OS/issues/9) |
| REL-02 | P1 | High | update.sh deletes rclone and then aborts halfway through the upgrade | [#26](https://github.com/6dainas/6DAiNAS-OS/issues/26) |
| REL-03 | P1 | High | Make upgrades transactional and fix the path-migration rollback | [#27](https://github.com/6dainas/6DAiNAS-OS/issues/27) |
| REL-05 | P2 | Medium | Fix in-app updates and the non-root install path | [#43](https://github.com/6dainas/6DAiNAS-OS/issues/43) |
| REL-06 | P2 | Low | systemd units: restart backoff, dependencies, RuntimeDirectory, dead unit | [#44](https://github.com/6dainas/6DAiNAS-OS/issues/44) |
| REL-07 | P2 | Low | backup.sh: consistent SQLite copies, include apps, private permissions | [#45](https://github.com/6dainas/6DAiNAS-OS/issues/45) |
| REL-17 | P2 | Medium | Promote v0.6.0 to stable once installs work again | [#58](https://github.com/6dainas/6DAiNAS-OS/issues/58) |
| CLN-02 | P3 | Low | Cache and rate-limit the install Worker | [#60](https://github.com/6dainas/6DAiNAS-OS/issues/60) |

#### Phase 4F — Production UI Stability & UX (7 tasks; P1: 1 · P2: 5 · P3: 1)

GitHub milestone: [Phase 4F — Production UI Stability & UX](https://github.com/6dainas/6DAiNAS-OS/milestone/4)

| ID | Priority | Severity | Task | Issue |
|----|----------|----------|------|-------|
| UI-01 | P1 | High | Production UI build runs in development mode | [#29](https://github.com/6dainas/6DAiNAS-OS/issues/29) |
| SEC-29 | P2 | Medium | Remove telemetry or make it opt-in | [#41](https://github.com/6dainas/6DAiNAS-OS/issues/41) |
| UI-02 | P2 | Medium | Fix the session-refresh deadlock and make logout revoke tokens | [#46](https://github.com/6dainas/6DAiNAS-OS/issues/46) |
| UI-03 | P2 | Medium | Show error states instead of a blank dashboard | [#47](https://github.com/6dainas/6DAiNAS-OS/issues/47) |
| UI-04 | P2 | Medium | Merge the two Settings controls, finish translations, remove CasaOS strings | [#48](https://github.com/6dainas/6DAiNAS-OS/issues/48) |
| UI-05 | P2 | Medium | Keyboard and screen-reader accessibility for the production UI | [#49](https://github.com/6dainas/6DAiNAS-OS/issues/49) |
| UI-06 | P3 | Low | Plan the exit from Vue 2 (end of life since December 2023) | [#61](https://github.com/6dainas/6DAiNAS-OS/issues/61) |

#### Phase 4G — Backend Stability & Data Integrity (11 tasks; P0: 2 · P1: 5 · P2: 3 · P3: 1)

GitHub milestone: [Phase 4G — Backend Stability & Data Integrity](https://github.com/6dainas/6DAiNAS-OS/milestone/7)

| ID | Priority | Severity | Task | Issue |
|----|----------|----------|------|-------|
| REL-08 | P0 | Critical | Gateway route table has no lock and can crash the whole UI and API | [#10](https://github.com/6dainas/6DAiNAS-OS/issues/10) |
| REL-09 | P0 | Critical | core-api reads past the end of a struct every 5 seconds (likely cause of BUG-003 crashes) | [#11](https://github.com/6dainas/6DAiNAS-OS/issues/11) |
| REL-10 | P1 | High | Message bus: Unsubscribe deadlock, unlocked fan-out and dropped events | [#30](https://github.com/6dainas/6DAiNAS-OS/issues/30) |
| REL-11 | P1 | High | Storage disk-busy lock is an unlocked map: concurrent formats can hit the same disk | [#31](https://github.com/6dainas/6DAiNAS-OS/issues/31) |
| REL-12 | P1 | High | Write config files and /etc/fstab atomically | [#32](https://github.com/6dainas/6DAiNAS-OS/issues/32) |
| REL-13 | P1 | High | Add graceful shutdown to every service | [#33](https://github.com/6dainas/6DAiNAS-OS/issues/33) |
| REL-14 | P1 | High | Retry and re-register with the gateway and message bus; fix first-boot ordering | [#34](https://github.com/6dainas/6DAiNAS-OS/issues/34) |
| REL-15 | P2 | Medium | SQLite: check write errors, set busy timeout and WAL, use real migrations | [#53](https://github.com/6dainas/6DAiNAS-OS/issues/53) |
| REL-16 | P2 | Medium | Fix smaller backend crash and hang bugs | [#54](https://github.com/6dainas/6DAiNAS-OS/issues/54) |
| GAP-01 | P2 | Medium | Fix go.mod hygiene and plan to own the CasaOS-Common dependency | [#57](https://github.com/6dainas/6DAiNAS-OS/issues/57) |
| DOC-01 | P3 | Low | Close out open bugs and leftover upstream names | [#63](https://github.com/6dainas/6DAiNAS-OS/issues/63) |

#### Phase 5 — UI 2.0 Integration (3 tasks; P2: 3)

GitHub milestone: [Phase 5 — UI 2.0 Integration](https://github.com/6dainas/6DAiNAS-OS/milestone/5)

| ID | Priority | Severity | Task | Issue |
|----|----------|----------|------|-------|
| V2-01 | P2 | Medium | Serve UI 2.0 from the gateway and package it in releases | [#50](https://github.com/6dainas/6DAiNAS-OS/issues/50) |
| V2-02 | P2 | Medium | Finish UI 2.0 Milestone 1: inert controls, drawer focus, states, visual tests | [#51](https://github.com/6dainas/6DAiNAS-OS/issues/51) |
| V2-03 | P2 | Medium | Close UI 2.0 Milestone 0 decisions before API integration | [#52](https://github.com/6dainas/6DAiNAS-OS/issues/52) |

---

### Status update — 2026-12-08 (Session 28)

Milestone counts from GitHub on 2026-12-08: 4A 16/27 closed · 4B 1/5 · 4C 0/2 · 4E 2/9 · 4F 1/7 · 4G 6/11 · 5 0/3.

- **Phase 4.1 — Signed releases ✅.** v0.6.0-beta.8 is the first release whose `checksums.txt` is signed (Ed25519). `install.sh`/`update.sh` refuse unsigned, tampered or foreign-key releases. The live Worker serves installers from the latest release tag, so installer changes on main reach users only with the next release.
- **Phase 4G.** #130 (#53): every gorm write checks its error, migrations fail fast, WAL + busy_timeout(5000). #131 (#54): gateway self-check panic and endless loop, HTTP timeouts, `-ru` exit, app-store races. Issues stay open for versioned migrations, online backup and the install-job table.
- **Phase 4E.** `update.sh` now rolls back when a service crash-loops after the update (NRestarts check). A real Ubuntu 26.04 update found four bugs CI's mocks hid (AI digest format, symlinked os-release, false failure marker, pushd noise), fixed in #132 (open).
- **Phase 4C.** #129 (#55): health lists the six `6dainas-*` units. The public `/healthz` needs a decision on what it exposes.
- **Phase 5.** UI 2.0 merged (#125) and shipped in beta.8.
- **Phase 6 (proposed) — 6D AI.** P0 decisions (credit terms, business Console org, plan prices, privacy policy) → P1 local GPU tier → P2 cloud gateway MVP (Haiku, internal) → P3 billing → P4 launch. Recommended start: P1.
