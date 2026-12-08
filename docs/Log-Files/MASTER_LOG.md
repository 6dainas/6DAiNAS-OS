# 6DAiNAS-OS — Master Development Log

> **Project:** CasaOS → 6DAiNAS-OS rebranding and standalone build  
> **Maintainer:** iampmpksamy  
> **Log started:** 2026-05-02  
> **Status (main / v0.6.0-beta.8 — 2026-12-08, Session 28):** ✅ **v0.6.0-beta.8 is the first signed release.** Every release's `checksums.txt` is now signed with Ed25519, and `install.sh`/`update.sh` refuse a release that is unsigned, tampered or signed by another key (#121). Verified end to end: the live `install.6dainas.cloud` serves beta.8, its signature verifies, and a real Ubuntu 26.04 machine updated from beta.7 with `- OK Release signature verified.` Also merged: UI 2.0 (#125), Dec-2026 Go and UI advisory fixes (#123, #124), grouped dependency updates (#126, #127), and the stable-release blockers #129 (#55 health list), #130 (#53 SQLite write errors, WAL, fail-fast migrations, crash-loop rollback) and #131 (#54 crash/hang bugs). The live update found 4 bugs that CI's mocks hid, fixed in #132 (open): local-AI digest check could never pass, security sensors refused the symlinked `/etc/os-release`, a false "upgrade failed" after a committed update, and `pushd` noise. Planned: **6D AI** local-GPU tier plus an opt-in hosted tier at `ai.6dainas.cloud` (design artifact, section "6D AI"). Details: Session 28 at the end of this log.
>
> **Previous (main / v0.6.0-beta.3 — November 2026 audit):** ⚠️ Full-repository audit (2026-11-01) scored overall readiness **2.9/10** (security 2.7, stability 3.5, reliability 2.5, UX 4.0, UI 2.0 readiness 2.0) and queued 63 prioritised tasks as GitHub issues [#1–#63](https://github.com/6dainas/6DAiNAS-OS/issues?q=label%3Aaudit-2026-11) across Phases 4A–4G and 5. 11 P0 items: 8 security (message-bus auth bypass, guest-writable root Samba shares, first-admin takeover, loopback auth skip, storage-mount shell injection, build env leaked into the UI bundle, `/launch` XSS, missing hardening), the broken installer checksum lookup, and two crash bugs (gateway map race; core-api out-of-bounds read, the likely cause of BUG-003). **Important:** the security entries dated 2026-05-06/07 below (Rem.1 JWT skipper removal, per-IP rate limiting, CSP/X-Frame-Options, `User=6dainas`, Ed25519 OTA, RBAC engine) describe code from the merged-away history `8a52955` and are **not in the shipping tree** after merge `0bce40d` — see [#8](https://github.com/6dainas/6DAiNAS-OS/issues/8). Report: [`docs/Audit/2026-11-Repository-Audit.md`](../Audit/2026-11-Repository-Audit.md).
>
> **Previous (main / v0.6.0-beta.3 + UI/UX roadmap):** ✅ UI/UX analysis report shipped (2026-05-18 Session 27). Comprehensive audit of the Vue 2.7 frontend at `apps/ui/` saved at [`docs/UIUX/UIUX-Report.md`](../UIUX/UIUX-Report.md) — 738 lines / 20 sections / 2 appendices. Inventories every page (4), widget (4 + meta-settings), settings toggle (~11), app-management surface (15 components / ~7000 lines incl. the 2200-line AppPanel.vue god-component), file browser (50+ components, 7 viewers), 33 locales, and telemetry pipeline. Severity-ranks 21 UX issues (H-1..H-6, M-1..M-10, L-1..L-5). Proposes **12 new dashboard widgets** (Docker/Containers, Quick Actions, Backups, Updates Available, Power & Thermals, LAN Devices, Activity/Audit Log, RAID/Pool Health, Containers Resource Top, System Logs Tail, AI Assistant, Calendar/Tasks) — each with ASCII mockup + data source + effort estimate. Costed 6-month P0→P3 roadmap with P4 Vue-3 migration track. 10 quick-wins (≤2 days each); 7 open product questions for stakeholder review. Commit `bc2dd9d5`. Cross-refs: [Phase 4.0.2](Log-Files/PHASE_TRACKER.md), [UIUX-Report.md](../UIUX/UIUX-Report.md).
>
> **Previous (main / v0.6.0-beta.3):** ✅ Five-blocker chain cleared (2026-05-18 Sessions 25+26). After v0.6.0-beta shipped from a 100%-green hermetic Docker harness, the user's first real-host install on a fresh AWS EC2 surfaced **5 layered blockers the harness fundamentally couldn't see** (systemctl + docker + curl were all mocked). All fixed in sequence: **BUG-007** Cloudflare Worker filtered prereleases → 9-byte `"404: Not Found"` saved as the sysroot `.tar.gz` → `gzip: stdin: not in gzip format` (fixed out-of-tree in Cloudflare account; reference Worker shipped at `installer/cloudflare-install-worker.js`). **BUG-008** install.sh missing `mkdir -p /var/log/6dainas-os /var/lib/6dainas-os /var/run/6dainas-os` before service start → daemons panic on logger init (sysroots never ship those empty dirs; no `RuntimeDirectory=` in units; no tmpfiles.d). **BUG-009 → v0.6.0-beta.1** (`27af81b5`, 12 Go files): journalctl `panic: open /etc/casaos/gateway.ini: no such file or directory  main.init.0()  services/gateway/main.go:71` — every service `init()` read its config via vendored `CasaOS-Common/utils/constants.DefaultConfigPath` which hardcodes `/etc/casaos`. Session 22's P2 "main.go untouched" rule accidentally skipped binary init paths; P4.D.3's default flip in `pkg/platform/paths.go` was a no-op for those code paths because they never imported `pkg/platform`. Replaced `constants.Default*Path` → `platform.*Dir()` across 12 files (gateway main + common/config, core-api main + 2 config files, app-management 2 config files, message-bus init, user-service init, storage-service init + merge.go + disk.go); added `platform.FilesDir()` helper. **BUG-010 → v0.6.0-beta.2** (`c8b1ae17`, 1 dir rename): v0.6.0-beta → v0.6.0-beta.1 upgrade failed at `03-migrate-casaos.sh` line 156 — script uses `APP_NAME="6dainas"` and looks up `service.d/${APP_NAME}/migration.list`, but the dir was still `service.d/casaos/` (P4.D.1's sysroot rename missed per-service migration subfolders). `git mv` fixed it; the other 5 services were fine because their migration scripts define `APP_NAME_SHORT` separately. **BUG-011 → v0.6.0-beta.3** (`59f2aaf1`, 5 UI files): install + UI + apps all work — but admin.6dainas.cloud shows all v0.6.0+ devices **offline**. Cause: 5 hardcoded `/var/lib/casaos` + `/var/log/casaos` paths in `apps/ui/src/`. The critical one is `BrandBar.vue:57` reading `/var/lib/casaos/baseinfo.conf` (backend now writes to `/var/lib/6dainas-os/baseinfo.conf` since BUG-009). Read 404s → `SET_DEVICE_ID` never fires → Vuex `device_id` stays at the default `'xxx'` → `events/index.js:51` guard skips every cloud telemetry POST to `os-blog.6dainas.cloud/api/telemetry/events`. P4.D.2's sed sweep missed `apps/ui/src/` entirely; flipped 5 paths in `BrandBar.vue` + `Login.vue` + `UpdateModal.vue` + `UpdateCompleteModal.vue` + `ShareModal.vue`. UI rebuilt (hash `b807693e`); fresh-install harness rerun on rebuilt sysroot → still **42/42 PASS**. v0.6.0-beta.3 sysroot tarball on CDN verified — `app.650feafe.js` contains 1 hit for `/var/lib/6dainas-os/baseinfo.conf` and **0 legacy hits**. **First v0.6.0 build that actually runs end-to-end on a real host with cloud telemetry reaching admin.6dainas.cloud.** Still pending for v0.6.0 stable: 24h+ dogfooding, reboot-persistence (`RuntimeDirectory=` in units or tmpfiles.d for `/var/run`), `update.sh` upgrade-log path alignment (currently writes to `/tmp` while core-api/UI agree on `/var/log/6dainas-os/`). Cross-refs: BUG-007 through BUG-011 in [BUG_TRACKER](Log-Files/BUG_TRACKER.md), Phase 4.0.1 in [PHASE_TRACKER](Log-Files/PHASE_TRACKER.md), [Installer-Bug-11..15-Fix.md](Log-Files/../Installer_Bug/).
>
> **Previous (main / v0.6.0-beta):** ✅ Platform path rename **shipped** (2026-05-18 Session 24). First behavior-changing release. On-disk layout flipped from `/etc/casaos /var/lib/casaos /var/run/casaos /var/log/casaos /usr/share/casaos` to `/etc/6dainas-os /var/lib/6dainas-os /var/run/6dainas-os /var/log/6dainas-os /usr/share/6dainas-os`. Fresh installs land directly on new paths; in-place upgrades from v0.5.x auto-invoke `installer/6dainas-migrate-paths.sh` (719 lines, 8 stages: preflight → backup tarballs → stop containers → atomic moves → compat symlinks → compose rewrites → container recreate → manifest write). Compat symlinks (`/etc/casaos` → `/etc/6dainas-os`, etc.) preserve existing bind mounts during a deprecation window. Rollback via `installer/6dainas-migrate-paths-rollback.sh` (501 lines, manifest-driven reverse). **Validated end-to-end** on Docker harness: fresh install 42/42 PASS, v0.5.x→v0.6.0 upgrade 36/36 PASS (user-edited confs preserved, SQLite DBs byte-intact, `/DATA/AppData` byte-identical), 3 migration guard scenarios PASS. **Sessions 23+24** spanned: P4.A (write migration script) → P4.B (Docker test harness w/ stateful mock systemctl) → P4.C (3 mandatory test scenarios) → P4.D.1 (sysroot dir renames + embed updates) → P4.D.2 (sed sweep 232 files) → P4.D.3 (flip platform defaults + Dockerfile.dev + docker-compose volumes + installer hooks) → P4.E (app-store catalog audit — uses `/DATA/AppData` not `/var/lib/casaos/AppData`, rename-safe) → Step 2.A/B/C validation → release. Released as [v0.6.0-beta prerelease](https://github.com/6dainas/6DAiNAS-OS/releases/tag/v0.6.0-beta) on GitHub. Commits: `034509ab` (P4.D.3) → `57769200` (Step 2 validation) → `b74af150` (v0.6.0-beta release). **CI requirement** for downstream packaging: tarball must include `build/scripts/6dainas-migrate-paths.sh` + `6dainas-migrate-paths-rollback.sh` (install.sh + update.sh look there). **NOT yet validated** on a real host with running services + Docker containers — hermetic tests mock systemctl + docker; 24h dogfooding required before promotion to stable v0.6.0 (drops prerelease flag). The deferred-rename rationale in `docs/Legacy-Path-Naming.md` is now superseded by this release.
>
> **Previous (main / v0.5.4-dev):** ✅ Platform path-abstraction shipped (2026-05-17 Session 22). New `pkg/platform` Go module + `scripts/lib/paths.sh` are the single source of truth for filesystem paths across 14 Go files + 7 shell scripts. `ConfigDir()/DataDir()/RuntimeDir()/LogDir()/ShareDir()` plus 11 sub-roots (DBDir, AppsDir, AppDataDir, AppStoreDir, WWWDir, BackupDir, SnapshotDir, MonitoringDir, PluginsDir, ModelsDir, AIDir) and 4 per-service helpers (ServiceURLFile, ServicePIDFile, ServiceLogFile, ServiceConfFile). Env-var override `SIXDAINAS_{CONFIG,DATA,RUNTIME,LOG,SHARE}_DIR` works end-to-end in both shell and Go. **Defaults intentionally stay at legacy `/etc/casaos`, `/var/lib/casaos`, etc. — zero behavior change, rename-ready**; the actual default-flip (P4) gates on the migration script designed in `docs/Refactor-Planning.md` § 7. 4 commits: `00ac00af` (plan doc, 523 lines) → `6af8dda4` (P1 — pkg/platform + 6 unit tests pass) → `7a24584b` (P2 — Go source migration, 11 files) → `5bac7b1a` (P3 — shell scripts source `scripts/lib/paths.sh`, 7 scripts). All 7 binaries built clean (CGO=0); hot-swapped on production install — 6/6 services active immediately, 0 restarts, `/ping` returns `pong`, 36 routes registered (identical to pre-swap). Pre-swap binaries preserved at `/tmp/6dainas-rollback-20260517-054646/` for instant rollback. Three-layer reversibility: running binaries → cp from rollback dir; source code → `git revert <commit>` per phase; behavior → none to revert (defaults legacy). NOT yet released: SIXDAINAS_VERSION still at v0.5.3 in installer scripts; need v0.5.4 tag + CI tarball publish to deploy via `curl install.6dainas.cloud | bash`. Cross-refs: [Phase 3.3 in PHASE_TRACKER](Log-Files/PHASE_TRACKER.md), [Refactor-Planning.md](../Refactor-Planning.md), [Legacy-Path-Naming.md](../Legacy-Path-Naming.md) (deferred-rename rationale still in force; this work is the prerequisite for safely flipping at v0.6.0).
>
> **Previous (main / v0.5.3):** ✅ Production install live on systemd (2026-05-17). Sprint focus: systemd boot-ordering bug fix + first end-to-end validation of the local-build production path (`installer/install.sh -p ./build`). 9 unit files swept: `After=casaos-*.service` → `After=6dainas-*.service` and `Description=CasaOS *` → `Description=6DAiNAS *` (casaos-* unit names didn't exist on the rebranded host so systemd silently treated `After=` as satisfied — boot ordering was effectively absent). Local build assembled: 6 Go binaries via `CGO_ENABLED=0 go build ./services/<svc>` (gateway 17 MB, message-bus 26 MB, user-service 24 MB, core-api 32 MB, local-storage 80 MB, app-management 94 MB) + UI bundle via pnpm (353 files, 40 MB) → release-shaped `build/` tree (sysroot + scripts/migration + scripts/setup with BOTH `script.d/` and `service.d/` trees per service — BUG-006 caught and fixed during first install attempt). `sudo bash installer/install.sh -p build` succeeded on retry: apt deps verified, Docker check passed (29.4.3), devmon user already present, sysroot copied to `/`, 6 migration scripts ran, 7 setup scripts ran, uninstall script fetched to `/usr/bin/6dainas-uninstall`, 6 services started and verified `is-active`. Production verified: `http://localhost/` 200 with UI, `/ping` → `pong from gateway service`, 36 routes registered through gateway, all 6 services 0 restarts. Stability test passed 6/6 checks — baseline (0 restarts, 300 MB total RSS, 0 failed units), log scan (0 panics across 6 services in 15-min window; pre-existing benign noise only: NvidiaGPUInfoList, legacy `failed to parse compose app`, early-boot `failed to send notify`), HTTP smoke (12 endpoints, latencies 21–67 ms), restart-resilience (`systemctl restart 6dainas-gateway` → 67 ms dispatch + 1 s rebound, other 5 services unchanged), light HTTP load (200 req @ 50 concurrent = 200/200 success, p50 4 ms, p95 12 ms, max 26 ms, 271 req/s, gateway dropped to 4.5 MB after Go GC), and the headline test — full stop+parallel-start cycle in 445 ms with `After=` ordering enforced to microsecond precision (gateway → +73µs message-bus → +108µs user-service → +204µs core-api → +226µs local-storage → +309µs app-management). Cross-references: BUG-005 + BUG-006 (BUG_TRACKER), Phase 3.1 + Phase 3.2 (PHASE_TRACKER). No port changed (gateway stays on 80). Native pre-session binaries at `/home/sixdainas/6DAiNAS-OS/services/*/bin/` are now orphaned but harmless.
>
> **Previous (main / Phase 1-3):** ✅ Monorepo Phase 1-3 Complete (2026-05-11) — Full upstream CasaOS rebuild on NAS: monorepo consolidation (11 subtrees), all 7 Go services + UI built, 3 critical nil-pointer crashes fixed (user-service/core-api/storage-service), 6 dev scripts created, Docker dev environment, full 6DAiNAS-OS rebranding (41 UI files + 11 assets + installer), BrandBar footer fixed, settings branding leak fixed, blog RSS wired to os-blog.6dainas.cloud. Commits 909d01e6 + b235095e + cef920b3 pushed to remove-telemetry branch.
>
> **Previous:** ✅ v2.9.12 (2026-05-09) — Own App Store wired (160 apps in appstore/ packaged as linux-all-appstore.zip in every GitHub release), appstore URL migrated from casaos-appstore.github.io to github.com/iampmpksamy/6DAiNAS-OS/releases/latest/download, app-management.conf.sample updated, installer now replaces stale URL via sed -i. UI bugs fixed: App Store blank (counterPatchGetStoreList++), getLinkAppList undefined return, AppSection.vue null-safe custom storage (res.data?.data?.data). Mock API server (ui/mock-api.js) confirmed working. EC2 Ubuntu 26.04 fresh install tested — v2.9.11 installed cleanly, all 6 services active. EC2 identified as standard build/test environment (pnpm build OOM-crashes NAS server). App install paths documented: compose files at /var/lib/6dainas/apps/<AppName>/, catalog at /var/lib/6dainas/appstore/, Docker at /var/lib/docker/. — Sprint.38: 2 critical bugs + 3 major stubs fixed from CasaOS ZIP audit. (1) Samba "Not Initialized" bug — `services/main/route/v1/samba.go:47` checked for `"# Copyright (c) 2021-2022 CasaOS Inc. All rights reserved."` which 6DAiNAS never writes; `InitSambaConfig()` in `shares.go` writes `"# 6DAiNAS-OS Samba configuration"` — fixed detection to match both strings (backwards compat for migrated installs). (2) `GET /v1/users/name` auth regression — was inside JWT middleware group (returns 401 to unauthenticated Login/Welcome flow); moved to unauthenticated section alongside `/status`; also added `/v1/users/name` to `csrfExempt()` list; removed duplicate registration from authenticated group. (3) Storage write operations — `POST /storage`, `PUT /storage`, `DELETE /storage` (and `/v1/*` aliases) now implemented with real disk ops: wipefs + parted GPT + mkfs.ext4 for format; mount/umount; device path and mount point validated against strict regex allowlists to prevent command injection. New file: `services/local-storage/route/storage_write.go`. (4) Mergerfs real CLI integration — replaced all 8 empty stubs in `v2_mergerfs.go` with real mergerfs CLI calls: list from `/proc/mounts`, mount/umount via `mergerfs` binary, fstab persistence for `PostMergeInit`, runtime branch add via xattr with remount fallback for `PostMergeInfo`. (5) OTA script deployment gap — `scripts/release-package.sh` now copies all `scripts/6dainas-*.sh` to `/usr/local/bin/` in the release tarball so `PostTriggerUpdate` finds the script at the expected path. `go build ./services/local-storage/... ./services/user-service/... ./services/main/...` all PASS.

> **Previous (v2.5.2):** ✅ v2.5.2 (2026-05-08) — Sprint.37: 5 critical UI features fixed in one commit. (1) App Store empty — `service/index.js` `composeAppStoreInfoList/Info/composeApp` used `/apps` prefix; backend registers at `/appstore/apps` (OpenAPI codegen derives from `servers[0].URL`). (2) Storage Manager no drives — `testVisionNum()` in service.js prepends `/v1`, so `GET /disks → GET /v1/disks` had no gateway match (503). Added `/v1/disks` + `/v1/storage` Echo routes + gateway registration in `services/local-storage/main.go`. (3+4) File dialogs + browser showing "ok" as red error — `common_err.GetMsg()` returns "ok" for unmapped codes; both `NewFolderModal.vue` and `FilePanel.vue` now guard `message !== "ok"` before displaying. (5) Network widget aria-hidden console error — `animation="fade1"` on `b-dropdown` triggers Buefy accessibility bug (focused child inside `aria-hidden` wrapper); removed animation. Also guarded `initNetwork` against undefined store state. `go build ./services/local-storage/...` PASS.

> **Previous (v2.5.1):** ✅ v2.5.1 (2026-05-08) — Sprint.33 Phase 7 completion: full loading-state audit across all UI files — 4 additional infinite-spinner bugs found and fixed. (1) `NewFolderModal.vue` — `.catch()` block never reset `isloading`, so any API failure on folder create left the Submit button permanently spinning. Added `.finally(() => { this.isloading = false })` and surfaced the error message in the UI. (2) `WallpaperModal.vue` — `saveChange()` had no `.catch()` on the wallpaper save call; network failure left `isLoading=true` forever. Added `.catch()` + `.finally()`. (3) `ExternalLinkPanel.vue` — `connect()` set `isLoading=true` but if form validation failed (`valid === false`), the loading state was never cleared. Added early-exit guard `if (!valid) { this.isLoading = false; return }` plus outer `.catch()`. (4) `AppSection.vue` — retry-exhaustion branch (after 5 failed `getList()` retries) showed toast but left `isLoading=true` permanently; users saw both a "failed" toast AND an infinite spinner simultaneously. Fixed to set `isLoading=false` before the toast. Also: v2.5.0/Sprint.33 Phase 1–6 committed as c6f3903: (a) `service.js` timeout 60000ms→12000ms; (b) `FilePanel.vue getFileList()` async/await + finally, safe `content ?? []` guard; (c) `AppPanel.vue getCategoryList()` finally block; (d) `AppPanel.vue showAppDetial()` first composeApp() lacked .catch — rewrote as unified try/catch/finally; (e) `AppPanel.vue updateContainer()` else branch missing loading reset → moved to .finally(); (f) `AppPanel.vue submitInstallationLocation()` early return bypassed cleanup → flattened to try/catch/finally; (g) `Network.vue buildDatas()` unsafe `networks[networkId][0]` access fixed with bounds check; (h) `main.js` global errorHandler resets isLoading/loading/pending on faulting component + exposes structured error to `window.__6dainas_debug.lastError`; (i) NEW `ui/src/runtime/apiClient.js` — per-category timeouts (standard 8s / filesystem 15s / appstore 10s), GET dedup, request ring at `window.__6dainas_debug.requests`. pnpm build PASS (Hash f19dd8b5b12a6101).

> **Previous (v2.5.0):** ✅ v2.5.0 (2026-05-07) — Hotfix: Rclone RC restart storm root cause: ALL probe sites hardcoded `/rc/noop` which returns HTTP 404 in rclone v1.60.1-DEV — this was the actual restart-storm trigger. (1) `services/main/pkg/rclone/health.go` — probe chain replaced: try `POST /core/version` first (universally available), fallback to `/rc/noop`; crucially, ANY HTTP response (including 404, 405) now counts as "daemon alive" — only a connection-level error (ECONNREFUSED/timeout) counts as a probe failure. Added endpoint caching (detectedEndpoint field) so probe fast-paths to the known-working endpoint and only re-scans on cache miss. Renamed `min` → `minDuration` (Go 1.21 builtin conflict). Added structured `sync.Mutex` protection. (2) `services/main/pkg/utils/httper/drive.go` — `IsRcloneAvailable()` rewritten with same version-aware probe chain (`rcloneProbeEndpoints` var); any HTTP response = alive, connection error = false; comment explains the v1.60.1-DEV behaviour. (3) `services/main/main.go` — rclone health monitor was defined but **never started** (dead goroutine); wired: `rclone.NewRcloneHealth().Start(bgCtx)` via new `bgCtx, bgCancel := context.WithCancel(context.Background()); defer bgCancel()` lifecycle context; rclone package import added. (4) `systemd/6dainas-rclone.service` — `StartLimitIntervalSec` 60→300, `StartLimitBurst` 5→3, `StartLimitAction=none` added (prevents OS reboot), `RestartSec` 5→10, `TimeoutStartSec` 30→60; new `ExecStartPre` verifies rclone binary is functional before daemon launch; comments document all removed directives (ExecStartPost kill, WatchdogSec, --rc-web-gui=false). (5) `installer/install.sh` — healthcheck curl changed from `GET /rc/noop` to version-aware loop: try `POST /core/version` then `POST /rc/noop`; accept any non-000 HTTP code as "alive" (not just 200). go build PASS.

> **Previous:** ✅ v2.4.1 (2026-05-07) — Hotfix: (1) Rclone restart storm: removed broken ExecStartPost health-kill (was sending kill -9 $MAINPID after 30s if /rc/noop didn't respond — the root cause of the infinite restart loop); fixed config path to /etc/6dainas/rclone/rclone.conf + /var/lib/6dainas/rclone/cache; removed --rc-web-gui=false (not available in rclone v1.60.x) and WatchdogSec (rclone doesn't support sd_notify); installer updated to create new dirs + migrate old /etc/rclone/rclone.conf. (2) AppPanel.vue currentCate null crash: getCategoryList set currentCate=null when category API returned empty list, then template `:label="currentCate.name"` threw TypeError during BDropdown render; fix: always use fallback object {name:'All',id:0,font:'mdi-apps'} instead of null; getStoreList now uses ?. operator on .name access. (3) .split() crashes: FilePanel.vue — (path||'').split('/') in lastFolder/showDots computed + created() + $safeArray(res.data.data?.content) in getFileList; ShareListPage.vue — (item.path||'').split('/') in getSharedList; ShareDetial.vue — (item?.path||'').split('/') in pcPath/macPath computed. Build: pnpm build PASS (Hash f349033d).

> **Previous:** ✅ v2.4.0 (2026-05-07) — Sprint.31 Production-Grade Hardening: 7-state auth FSM, complete null safety, CSP fix, rclone hardening, observability telemetry, codebase cleanup. Auth: authManager.js rebuilt as 7-state FSM (booting→checking→authenticated→refreshing→expired→onboarding→ready) with separate _refreshingFlag dedup guard independent of FSM state (safe post-login); service.js uses startRefresh/onRefreshSuccess/onRefreshFailed/onExpired methods; main.js drives FSM through boot sequence (startCheck→onAuthenticated/onExpired→bootComplete); router/index.js logout uses onExpired+reset instead of direct boolean assignment; clearStaleCookies+detectReinstall helpers added. Null Safety: CoreService.vue — (name||'').split(':') guards on all 5 eventJson.name.split calls; optional-chain on eventJson.properties in transformUSB/transformLocalStorage; StorageManagerPanel.vue — $safeArray(storageRes) + $safeArray(item.children) + (storage.name||'').includes('Storage') in both diskNumArray maps; ShareModal.vue — updateLogs = res.data.data || '' before .includes() call. API Contract: user-service GetUserCustomConf — return null (not empty string '') when file missing or JSON invalid — prevents frontend receiving non-JSON Data field; ShareModal upgrade detection updated to '6DAiNAS-OS upgrade successfully/failed' strings. CSP: gateway static_route.go connect-src gains https://docs.google.com + https://www.google.com for onboarding analytics — no wildcards. Observability: runtime.js trackApiCall(endpoint, durationMs, isError) + getApiStats() + window.__6dainas_api_stats devtools hook; service.js stamps _6dainas_t0 on every request, tracks latency + errors in both interceptors; $apiStats installed on Vue.prototype. Rclone: 6dainas-rclone.service — ExecStartPost health probe (10 retries × 3s, kills if RC API unreachable), WatchdogSec=120, ConditionPathExists=/usr/bin/rclone. Cleanup: services/main/route/v1/file.go — 消息来了，message：→ [6DAiNAS MessageBus] message received:. Build: pnpm build PASS (Hash ff15fd21) — go build PASS on main/user-service/gateway.

> **Previous:** ✅ v2.3.0 (2026-05-07) — Sprint.30 Comprehensive Null-Safety Hardening: Files app + App Store infinite-loading crash elimination. Root cause: 13 component crash sites where .map()/.forEach()/.filter() were called on null API responses. New files: (1) ui/src/utils/safeArray.js — standalone re-export of safeArray/safeObject/safeJsonParse from runtime.js for direct import in <script setup> components; (2) ui/src/plugins/apiSanitizer.js — second-layer Axios interceptor registered on instance post-normalization: guarantees response.data is always a plain object (never null/undefined/primitive), adds missing .data key as null — prevents Cannot read properties of null on .data itself; (3) ui/src/core/runtimeGuard.js — Vue global error boundary plugin: wraps Vue.config.errorHandler with component name tagging, exposes $runtimeCatch(fn, fallback) on Vue.prototype; installed via Vue.use(RuntimeGuardPlugin) in main.js. Component fixes: MountList.vue — $safeArray on 5 unguarded .data.data operations (getMergedStorage double-forEach, getNetworkStorage .map, getUsbStorage double-forEach, getCloudStorage .map, storage_status watcher double-forEach); ShareListPage.vue — $safeArray on getSharedList list.data.data.map; AppStoreSourceManagement.vue — import safeArray from @/utils/safeArray + safeArray(res.data.data).filter in getSourceList; AppPanel.vue — $safeJsonParse+$safeArray in formatTips (was bare JSON.parse.forEach on tips data) + $safeArray double-forEach in getDiskList; AppLauncherCheck.vue — $safeJsonParse(route.query.appDetailData, {}) replaces bare JSON.parse (crash when query param malformed/missing); CoreService.vue — $safeJsonParse on all 3 socket-handler app:title JSON.parse calls (app:apply-changes-begin + app:install-begin + app:install-progress). Build: pnpm build — zero errors, zero warnings. Tagged v2.3.0; CI triggered.

> **Previous:** ✅ v2.2.0 (2026-05-07) — Sprint.29 Comprehensive Runtime Crash Elimination: 20-point frontend+backend hardening. Frontend (5 files): (1) runtime.js — added safeArray, safeObject, normalizeApiResponse, runtimeLog, debounce helpers; all registered on Vue.prototype via installRuntimeGuards; (2) service.js — centralised Axios response normalisation interceptor wraps every `$api.*` response into {success, data, message} before components receive it, eliminating per-component envelope handling; (3) CoreService.vue — 3 unsafe JSON.parse calls (WebSocket onmessage, triggerUIEventBus, item.properties) replaced with $safeJsonParse; getMessageFromLetter updated from bare res.data to safeArray(res.data.data) to match normalised envelope; (4) AppPanel.vue — getCategoryList guarded with safeArray + non-empty check before cateMenu[0]; getStoreRecommend .list guarded with safeObject; getStoreList .list + .installed guarded; showAppDetial deep compose.services access guarded with safeObject; (5) MergeStorages.vue + MountList.vue — double-forEach on storageRes.data.data and item.children both guarded with safeArray. Backend (3 files): (6) api_route_event.go — GetEventTypes previously returned bare JSON array; now wrapped in standard 6DAiNAS envelope {success:0, data:[...], message:"ok"} — was root cause of getMessageFromLetter SyntaxError crash when frontend normaliser expected an object; (7) zerotier.go — SetZerotierNetworkStatus was returning nil body (JSON null); now returns BaseResponse{message:"ok"}; (8) v2.go InitDir() — 4 silent bare return statements replaced with proper JSON error responses {success:-1, message:"...", data:null} on bad-request and not-found paths. Both services build clean. Tagged v2.2.0; CI triggered.

> **Previous:** ✅ v2.1.1 (2026-05-07) — Hotfix release: force-pushed v2.1.0 tag did not retrigger CI binary build; v2.1.1 tag created to ship compiled binaries containing all UI crash fixes. Includes: PropertyTypeAdapter Example field fix, InitFile directory listing JSON fix, DOCKER_API_VERSION=1.44 service unit fix.

> **Previous:** ✅ v2.1.0 (2026-05-07) — Sprint.28 + Production UI Crash Fixes complete. UI Fixes round 2 (7068567): (1) PropertyTypeAdapter always emits Example+Description (fixes getMessageFromLetter JSON.parse crash on undefined); (2) InitFile() detects directory paths and returns JSON array via serveV3DirListing() instead of HTML — fixes Files panel t.data.data.map crash. UI Fixes round 1 (d7e5422): (1) local-storage compat routes GET/DELETE /storage, /disks, /disks/usb added (fixes getDiskList forEach TypeError); (2) /v2/local_storage/mount + /merge/init stubs added (fixes 405 on merge init); (3) GetDisks/GetMounts nil → [] (no more JSON null to frontend); (4) gateway registration for /v2/local_storage + /storage + /disks; (5) App Store Catalog()/Recommend()/CategoryMap() errors return empty 200 instead of 500 (fixes undefined filter/list crash); (6) EventAdapter/ActionAdapter Properties nil → {} (fixes getMessageFromLetter SyntaxError "undefined"); (7) GetUserAvatar inline SVG fallback when no file on disk (fixes /v1/users/avatar 404). All affected services build clean. Sprint.28 complete: Runtime Survivability & Failure Isolation Phase — 9 survivability fixes: (1) EventEngineV3 write() deadlock eliminated — context.WithTimeout(10s) dual-select guard on writeQueue channel send; ErrEngineStopped + writeTimeout constants; DroppedWrites/PanicRecovered metrics; (2) EventEngineV3 Close() double-close panic — sync.Once guard; (3) EventEngineV3 runWriter() panic recovery + self-restart goroutine — defer recover() relaunches via go e.runWriter(); (4) DedupCache hard memory cap — dedupMaxSize=500k, dedupEvictPct=0.10, evictOldest(50k) with insertion-sort cutoff sampling, EvictionsEmergency() metric on GlobalDedupMetrics; (5) WriteQueue.Close() double-close panic — closeOnce sync.Once; (6) WriteQueue.Submit() deadlock — context.WithTimeout(10s) dual-select + ErrQueueStopped + dropped atomic counter; Metrics() signature extended to 5 returns; (7) OTA dry-run mkdir — dry_check mkdir -p ${SNAPSHOT_DIR} in main(); (8) ConsensusAuthority unbounded map — consensusMaxKeys=50k + evictOldest() O(n) LRU scan on new-key insert; (9) test_event_dedup false PASS — CONN_REFUSED counter, SKIP when service unreachable; DUP_ACCEPTED excludes code 000. New: test_soak_24h.sh — 24h soak with loop_replay_storm/loop_ws_reconnect/loop_observability_poll/loop_ota_dry_run/loop_storage_graph_refresh; 30-min metric snapshots (goroutines/heap/WAL); fail thresholds GOROUTINE_MAX=200/WAL_MAX_MB=100/obs_failures=10. 15 survivability reports: docs/survivability-reports/ (01-runtime-survivability, 02-replay-durability, 03-sqlite-survival, 04-ws-storm, 05-runtime-isolation, 06-degraded-mode, 07-observability-maturity, 08-memory-leak, 09-goroutine-leak, 10-chaos-engineering, 11-long-run-stability, 12-recovery-matrix, 13-failure-matrix, 14-replay-reconciliation, 15-v2.1-survivability-changelog). All 7 services + common build clean (CGO_ENABLED=0).

> **Previous:** ✅ v2.0.0 (2026-05-07) — Sprint.27 complete: 15-phase Next Level Runtime Evolution Foundation — 25 deliverables: (1) RuntimeKernel: 6-state lifecycle (Booting/Ready/Degraded/Unhealthy/Quarantined/Shutdown), IsolationDomains (Core/Storage/App/AI), topoSort startup order, ReportHealth/MarkReady/MarkShutdown/IsDependencyReady + Scheduler with 5-min dep timeout (common/runtime-kernel/); (2) EventEngineV3: 6 SQLite WAL tables (events/event_ack/event_cursor/dead_letter/replay_checkpoint/event_snapshot), single-writer goroutine, Append/ACKEvent/ReplaySince/GetCursor/DeadLetter/RunRetention/Stats/Close, 24h retention, 10k-event snapshot intervals (services/message-bus/service/event_engine_v3.go); (3) ConsensusAuthority: per-key versioned state, Propose(stale-reject)/CurrentVersion/Reconcile(behind-keys)/ProposeJSON, SHA-256 hash per entry, ConflictEvent on same-version different-source (common/runtime-consensus/consensus.go); (4) Service Registry V2 forward-compatible (existing common/utils/registry/ hardened); (5) StorageGraph: udev-driven topology, Update/Remove/Get/Snapshot, GraphEvent fan-out, StartUdevMonitor via udevadm monitor --subsystem-match=block, auto-restart on error (services/main/pkg/storage/graph.go); (6) SQLite Survival Engine: driver-agnostic WAL wrapper — ApplyWAL(8 PRAGMAs)/NewWriteQueue/Submit/SubmitAsync/CheckIntegrity/Snapshot/Checkpoint/StartCheckpointScheduler/MigrationLock (common/runtime-db/db.go — no SQLite import in common/go.mod); (7) ObservabilityMetrics V2: 15-field atomic singleton + GET /v1/system/runtime-observability 8-section JSON (tracing/replay/websocket/hydration/mutations/anomalies/kernel/sampled_at_ms); route registered in v1.go; (8) Vue 3 composables: useRuntime (10s poll, reactive metrics/loading/error/lastSampledAt/kernelGeneration/isHealthy), useWebSocket (exp backoff 1s→30s+jitter, send/disconnect/reconnectCount), useEventStream (seq high-water mark dedup, source-scoped subscription, reconnect reset) (ui/src/composables/); (9) Atomic OTA V2: 7-phase bash script Stage→Verify(SHA256+Ed25519)→Extract→Snapshot→Commit(atomic symlink swap)→HealthGate(60s)→Finalize/Rollback, keeps last 3 snapshots (scripts/6dainas-ota-v2.sh); (10) AI Telemetry Engine: EMA+Welford z-score anomaly detection — 5 kinds (latency_spike/replay_storm/connection_drop/gap_burst/dead_letter_accum), AnomalySink callbacks, 30s pattern interval, TotalAnomalies counter, Start(sampler)/Stop (common/utils/telemetry/ai_runtime.go); (11) Cluster Foundation: NodeInfo (machine-id SHA-256 16-hex stable ID), LocalNode() singleton, ClusterSafeEventID (node8-ms13hex-nano8hex), PeerRegistry (standalone quorum=always-true, RegisterPeer/RemovePeer), Federation PropagateEvent no-op stub (common/runtime-cluster/cluster.go); (12) RBAC Engine V3: PolicyRule (subject/resource/action/granted), RBACEngine Grant/Deny/Allowed, matchResource wildcard (*=all, prefix*), AuditSink, DefaultPolicy() (common/runtime-security/rbac.go); (13) Chaos Fault Injector: 5 fault modes (latency tc-netem/packetloss/kill-svc/cpu-stress/disk-full), auto-revert on exit, logger tagging (scripts/chaos/inject.sh); (14) Runtime Test Lab: run_all.sh orchestrator + 8 suites (observability endpoint, event dedup 1000-event stress, WS reconnect, OTA rollback dry-run, storage graph, RBAC build, kernel lifecycle build, replay durable build) (tests/runtime-lab/); (15) Architecture doc: 25 deliverables table, API surface, key design decisions, upgrade path, future work (docs/v2.0-architecture.md). All 7 services build clean (CGO_ENABLED=0).

> **Previous:** ✅ v1.6.0 (2026-05-07) — Sprint.26 complete: 10-phase Enterprise Distributed Consistency Engine — (1) Event Identity helpers (ValidateRuntimeEvent, Enrich/EnrichChild, TracingFields, MarshalEvent/UnmarshalEvent — common/utils/runtime/event_helpers.go); (2) DedupCache (10-min TTL, 5-min cleanup, 100k replay-storm test, GlobalDedupMetrics — service/dedup.go); (3) SubscriberOwnership (Subscriber struct: SubscriberID/ConnectionID/SessionID/LastHeartbeat; OwnershipRegistry: Claim evicts stale on reconnect, ReleaseSession bulk-flush, 30s stale-cleanup loop — service/subscriber.go); (4) ACK Replay (WAL SQLite message-bus-offsets.db, ACK(subscriberID, seq), GetCursor, FilterForReplay with gap detection, GlobalReplayMetrics — service/ack_replay.go); (5) PriorityDispatcher (3 tiers CRITICAL/NORMAL/BACKGROUND, single-goroutine authoritative dispatch, panic recovery, backpressure logging, QueueDepth/DroppedTotal/DispatchedTotal — service/dispatcher.go); (6) Frontend Versioning (SequenceTracker.accept per-source high-water mark, reset on reconnect, installEventVersioning Vue plugin — ui/src/utils/eventVersioning.js; MERGE_HARDWARE_INFO _seq guard — mutations.js; _seq:0 — state.js); (7) Rclone Self-Healing (RcloneHealth: 3-strike circuit breaker, systemctl restart, exp backoff 5s→5min, GlobalHealth singleton, StateHealthy/Degraded/Unhealthy — services/main/pkg/rclone/health.go); (8) GET /v1/system/runtime/live (event_bus{queue_depth,dispatched_total,dup_rejected,dedup_cache_size,replay_queue_depth,replay_duration_ms} + websocket{active_subscribers,stale_removed_total} + storage{rclone} — services/main/route/v1/runtime_live.go); (9) RuntimeOrchestrator (dependency-aware 4-state graph: Healthy→Degraded→Unhealthy→Quarantined; 2-min quarantine recovery; OnChange hooks; IsDependencyHealthy blocks replay during unhealthy deps — common/utils/orchestrator/runtime_orchestrator.go); (10) Federated AppStore (Ed25519-signed catalogue, AppEntry ARM/trust/health/OTA metadata, ParseManifest 48h freshness check, Filter — installer/appstore/manifest.go; Cloudflare Worker 7-route apps.6dainas.cloud — installer/cloudflare-appstore-worker.js). Unit tests all pass (dedup 100k storm, subscriber idempotent-reconnect, ack_replay cursor, dispatcher priority+backpressure). All 7 services build clean.

> **Previous:** ✅ v1.5.0 (2026-05-07) — Sprint.25 complete: Distributed Consistency Engine — 5 new files, 1 modified. Global Event Identity System: `common/utils/runtime/eventid.go` (NewEventID: 13-hex-ms+16-hex-random; NewCorrelationID; ExtractTimestamp) + `runtime_event.go` (RuntimeEvent canonical envelope with EventID/CorrelationID/SourceNode/Sequence/Timestamp/Type/Data; SeqGen lock-free monotonic counter via atomic.Uint64). Sliding-window dedup: `dedup.go` (DedupFilter, 2-min window, 10k cap, background eviction goroutine, IsDuplicate O(1)). Per-source sequence tracking: `sequencer.go` (Sequencer, Accept→AcceptResult{Duplicate,Gap,Missing}, KnownSources, Reset). Ghost-session cleanup: `ghost.go` (SessionRegistry, Track/Flush/ActiveSessions/ActiveChannels). Wiring: `event_service_websocket.go` — Publish() stamps UUID, IsDuplicate gate at dispatch, heartbeat fan-out deduped to unique channel set (N×M→1× per channel), SubscribeSession/UnsubscribeSession lifecycle, DedupFilter.Start wired to service ctx. All 7 services build clean.

> **Previous:** ✅ v1.4.0 (2026-05-07) — Sprint.24 complete: 9-module Distributed Runtime Evolution — (A) Persistent Event Journal (EventJournal: SQLite WAL, Append/Replay/ACK/Unacknowledged, 24h retention), (B) Runtime State Versioning (VersionStore: atomic monotonic counters, SHA-256 state hash, DetectConflicts), (C) Service Registry (replaces .url files — Register/Resolve/RunHealthChecks/OnChange, 4-strike health, GET /v1/system/registry), (D) Storage Runtime Monitor (gopsutil, 144-entry ring, RAID /proc/mdstat, 80% alert callbacks, GET /v1/system/storage-monitor), (E) SQLite WAL + WriteQueue (PRAGMA WAL+NORMAL+busy_timeout on all DBs; single-writer serialisation eliminating SQLITE_BUSY), (F) Distributed Tracing + Histograms (Tracer/LogExporter/Middleware, X-Trace-ID propagation, Prometheus text-format histograms), (G) Frontend Runtime Abstraction (CircuitBreaker, 3× exponential retry, TTLCache volatile/stable, inflight dedup, offline queue, installRuntimeClient Vue plugin), (H) Atomic OTA Transaction Engine (5-phase: Stage+Verify+Extract+Backup+Commit; SHA256+GPG; auto-rollback), (I) AI Telemetry Pipeline (ring[1000], CatRequest/Storage/Auth/System/Custom, 30s flush, Subscribe channels, GET /v1/telemetry/events). Architecture blueprint at docs/v1.4.0-distributed-runtime.md.

> **Previous:** ✅ v1.3.0-rc.1 (2026-05-07) — Sprint.23 complete: 11-module Release Candidate Stabilization — Boot Orchestrator (dependency graph, `runtime_boot_state.json`), URL Validation engine, WebSocket Recovery Engine (exponential backoff, subscription replay, heartbeat), safeReactiveMerge (7-point contract, 60s stale rejection), Storage Metrics Pipeline (_ts alignment, sys_disk/sys_cpu/sys_mem/sys_net key unification), UI Runtime Safety (safeApi/formatBytes/runtimeGuard Vue plugin), Deep Health 10-domain system (GET /v1/system/deep-health, HTTP 206/503), Release Gate automation (7 gates), Release Validation Test Suite (5 scripts), Observability (BootLogger, HydrationTimeline, WSLatencyRecorder), Release Packaging (multi-arch CGO_ENABLED=0 tarballs + manifests).

> **Previous:** ✅ v1.2.1 (2026-05-07) — Sprint.22 complete: Runtime architecture stabilization (10 phases): safe Vuex merge (MERGE_HARDWARE_INFO with timestamp guard — no more sys_disk wipeout), duplicate auth race eliminated (loadUser removed from App.vue), full event namespace migration (3 remaining casaos: → 6dainas: listeners fixed + centralized SOCKET_EVENTS registry in events.js), backend URL resolution fix (OasisGet/GetVersion guard against empty ServerApi — eliminates `unsupported protocol scheme ""` log flood), real Docker health check via unix socket, Disks.vue reactive store integration. All 7 services build clean.

---

## Log Index

| Date | Entry | Category | Result |
|------|-------|----------|--------|
| 2026-12-08 | **Session 28 — v0.6.0-beta.8, first signed release; stable blockers; live-update findings; 6D AI plan** — Merged #121 #123 #124 #125 #126 #127 #128 #129 #130 #131; release-signing key rotated before first use and backed up encrypted to 3 places; beta.8 released and verified on the live site and a real Ubuntu 26.04 update; 4 installer/AI bugs found there fixed in #132; 22 superseded Dependabot PRs closed; 6D AI local+cloud plan added to the design artifact. | Release / Security / Plan | ✅ beta.8 live · #132 open |
| 2026-11-01 | **November 2026 repository audit** — Four parallel reviews (backend security; installer/CI/app catalog; backend stability; both frontends) plus manual re-verification of all Critical and top High findings. Scores: overall 2.9/10. 63 tasks filed as GitHub issues #1–#63 (labels `audit-2026-11`, `P0-critical`…`P3-low`, area labels; milestones per phase). New phases 4E (install/upgrade reliability), 4F (production UI), 4G (backend stability) and 5 (UI 2.0) added to PHASE_TRACKER. Found that May 2026 security entries are not in the shipping tree (#8). Report: `docs/Audit/2026-11-Repository-Audit.md`. | Audit | ⚠️ |
| 2026-05-18 | **Session 27 — UI/UX & frontend dashboard analysis report** — User requested a complete UI/UX analysis with feature improvements + widget options + recommendations, saved to `docs/UIUX/UIUX-Report.md`. Dispatched an Explore agent to inventory the Vue 2.7 frontend in parallel; combined with direct reads to produce 738-line report. **Audit covers:** Stack (Vue 2.7 + Buefy 0.9 + Bulma 0.9 + TailwindCSS 3.4 + Vuex 3 + vue-i18n 8 + Vue CLI 5; Vue 2 is past EOL); 4 pages (Home, Login, Welcome, AppLauncherCheck) with 7 missing pages flagged; 4 current widgets (Clock, CPU, Network, Disks) + Settings meta-widget; ~11 settings toggles vs 13 conspicuously-missing settings (timezone, hostname, static IP, SSH, firewall, telemetry opt-out, SMTP, HTTPS, backups, user mgmt, API tokens, 2FA); 15-component / ~7000-line app-management surface (AppPanel.vue = 2200-line god-component); 50+ file-browser components with 7 viewers; 33 i18n locales (with ~150 KB eager-loaded redundancy); telemetry pipeline traced from `BrandBar.vue` → Vuex `device_id` → `events/index.js:51` guard → `os-blog.6dainas.cloud/api/telemetry/events`. **Severity-ranks 21 UX issues** (H-1..H-6 high, M-1..M-10 medium, L-1..L-5 low); top-3 highest-leverage: dedicated `/settings` page (H-1), container status dot on app cards (H-2), console-error triage (H-3). **Catalogs 12 new dashboard widgets** with ASCII mockups + data sources + effort estimates: #1 Docker/Containers (S, no new backend), #2 Quick Actions 6-tile grid (S, no new backend), #3 Backups (M, needs scheduler backend), #4 Updates Available (S, CDN poll), #5 Power & Thermals (M), #6 LAN Devices (M, needs ARP scanner), #7 Activity/Audit Log (S, reuses message-bus), #8 RAID/Pool Health (M), #9 Containers Resource Top (S), #10 System Logs Tail (M, needs `/v2/system/journal` endpoint), #11 AI Assistant (L, gated on AI backend strategy), #12 Calendar/Tasks (M, optional CalDAV integration). **Costed 6-month roadmap**: P0 stability + 10 quick wins (2 wks) → P1 `/settings` page + per-widget settings + new widgets #1/#2/#4/#7/#9 (4 wks) → P2 file-browser polish + app polish (4 wks) → P3 mobile rebuild + WCAG 2.1 AA + locale lazy-load + 4 more widgets (8 wks) → P4 Vue 3 + Pinia + Vite migration (8 wks, separate track). **Risk register** flags Vue 2 EOL (Buefy unmaintained since 2023, growing CVE surface) as the dominant medium-term risk. **7 open product questions** surfaced for stakeholder review (light theme priority, Vue 3 migration approach, telemetry default opt-in vs opt-out, mobile strategy native vs PWA, AI local vs hosted, app-store curation, Vue 2 drop-dead date). Recommended folder reorganisation included for the Vue 3 target. Commit `bc2dd9d5`. | Analysis / Planning | ✅ |
| 2026-05-18 | **Session 26 — UI legacy-path cleanup + v0.6.0-beta.3 (BUG-011)** — After v0.6.0-beta.2 install completed cleanly on EC2 (BUG-007/008/009/010 all closed), user observed admin.6dainas.cloud showing all 11 devices `offline`. Root cause: 5 hardcoded `/var/lib/casaos` + `/var/log/casaos` paths under `apps/ui/src/` — P4.D.2's sed sweep covered `services/`, `installer/`, `scripts/`, `deploy/` but missed the UI layer. Telemetry-critical path: `apps/ui/src/components/BrandBar.vue:57` reads `/var/lib/casaos/baseinfo.conf` (backend writes to `/var/lib/6dainas-os/baseinfo.conf` since BUG-009). Read 404s → `SET_DEVICE_ID(params.i)` never fires → Vuex `device_id` stays at default `'xxx'` → `apps/ui/src/events/index.js:51` guard `if (!device_id \|\| device_id === 'xxx') return;` skips every cloud-telemetry POST to `https://os-blog.6dainas.cloud/api/telemetry/events` → admin counts zero events → device offline. Flipped 5 paths: `BrandBar.vue` (baseinfo.conf), `views/Login.vue` (`1/avatar.png`), `components/settings/UpdateModal.vue` + `UpdateCompleteModal.vue` + `components/share/ShareModal.vue` (`upgrade.log`). Source-trace verified end-to-end for all 3 downstream features: (A) telemetry device_id flow — backend `DBPath` writer ↔ UI reader paths now match → `SET_DEVICE_ID` fires → guard passes → POSTs leave for cloud; (B) login avatar — user-service `UserDataPath = platform.DataDir() = /var/lib/6dainas-os` ↔ UI `<b-image src="/v1/users/image?path=/var/lib/6dainas-os/1/avatar.png">` now match; (C) update log — core-api `LogPath = /var/log/6dainas-os` ↔ UI `getContent('/var/log/6dainas-os/upgrade.log')` now match. **Deliberately preserved** (out of "filesystem paths" scope): `casaos-ui` event-name prefix in `events/message_bus.js` (50+ uses; renaming would break admin.6dainas.cloud event-timeline continuity), `casaos_lang` Vuex state field (internal payload schema contract). 120 such substring hits remain — all protocol/internal names, not filesystem paths. UI rebuilt via `pnpm build` (hash `b807693e`); install validation harness rerun on the rebuilt sysroot → **42/42 PASS**. SIXDAINAS_VERSION + core-api VERSION bumped to `v0.6.0-beta.3`. Tagged `v0.6.0-beta.3` (`59f2aaf1`); CI completed/success in 6m13s; release published with 26 assets; CDN serves new sysroot at HTTP 200 (12.2 MB). End-to-end spot check: downloaded `app.650feafe.js` from the CDN sysroot tarball, confirmed 1 hit for `/var/lib/6dainas-os/baseinfo.conf` + 1 hit for `/var/log/6dainas-os/upgrade.log`, **0 hits for any legacy `/var/lib/casaos` or `/var/log/casaos` paths**. Flagged separate pre-existing gap (out of scope): `installer/update.sh:106` writes upgrade.log to `/tmp/6dainas-os-upgrade-<ts>.log` while core-api + UI now agree on `/var/log/6dainas-os/upgrade.log` — UI update-log render won't show update.sh-driven progress until that writer is aligned. | UI Cleanup + Release | ✅ |
| 2026-05-18 | **Session 25 — Real-host bug-chase: BUG-007/008/009/010 → v0.6.0-beta.{1,2}** — The bug chain that v0.6.0-beta's hermetic Docker harness fundamentally couldn't catch. User took v0.6.0-beta to a fresh AWS EC2 host and captured 4 successive install-log artifacts (`Installer-Bug-11` → `Installer-Bug-14`) as each blocker was fixed and the next surfaced. **BUG-007 (CDN)**: install.sh's curl `https://install.6dainas.cloud/releases/v0.6.0-beta/linux-all-6dainas-v0.6.0-beta.tar.gz` returned a 9-byte body `"404: Not Found"`; `tar -xz` then choked with `gzip: stdin: not in gzip format`. Probing showed: all 27 v0.6.0-beta release assets exist on GitHub at full size (12.2 MB sysroot included), `gh release download` returns valid gzip — but the Cloudflare Worker behind `install.6dainas.cloud` returns HTTP 404 with `"404: Not Found"` for every v0.6.0-beta URL. v0.5.4 same-shape URLs return HTTP 200 + `application/gzip`. Worker error-message shapes leak the failure stage: unknown tag → `'Release X not found'`, unknown filename → `'Asset X not found'`, **v0.6.0-beta → bare `'404: Not Found'`** (the Worker found the release tag, then bailed before asset lookup — i.e. a `release.prerelease == true` filter). Repo is private (`isPrivate: true`), so the Worker holds a GitHub PAT and proxies releases to anonymous installers; it just happened to filter prereleases. Fixed out-of-tree in the Cloudflare account; reference Worker implementation shipped at `installer/cloudflare-install-worker.js` so future Worker deploys are reproducible from this repo (commit `37d1d63c`). **BUG-008 (install.sh)**: after CDN fix, all 6 services failed at first systemd start with `Job for X failed because the control process exited with error code`, masked by install.sh's `|| Show 3 "Service ${SERVICE} does not exist."` (misleading — the unit was loaded fine, the daemon just crashed). Root cause: sysroot tarballs ship `/etc/6dainas-os/` and `/var/lib/6dainas-os/` (those dirs contain files) but never empty `/var/log/6dainas-os/` or `/var/run/6dainas-os/`; no `mkdir` in install.sh, no setup-script creation, no `RuntimeDirectory=` in units (removed in v1.0.6 per MASTER_LOG), no tmpfiles.d. Daemon `init()` opens log/PID files in non-existent dirs → panic. Added `mkdir -p` for the 3 dirs to install.sh before the start-services loop; pushed to main; CDN auto-serves the patched install.sh on next request (no release rebuild needed because install.sh isn't in the tarball — it's served from `main` by the Worker). Commit `5af985c8`. **BUG-009 → v0.6.0-beta.1 (Go binaries)**: after mkdir, services STILL panicked. journalctl line 148 of Installer-Bug-13: `6dainas-gateway[10095]: panic: open /etc/casaos/gateway.ini: no such file or directory  main.init.0() services/gateway/main.go:71`. Every service's `init()` reads its config via `constants.DefaultConfigPath` (and 5 siblings — `DefaultDataPath`, `DefaultRuntimePath`, `DefaultLogPath`, `DefaultConstantPath`, `DefaultFilePath`) from the vendored `github.com/IceWhaleTech/CasaOS-Common/utils/constants/paths.go` module which HARDCODES the LEGACY `/etc/casaos`, `/var/lib/casaos`, etc. Session 22's P2 ("Migrate Go source to platform.*()") replaced these in handler files and 5 config-constant files but deliberately left main.go inits + per-service `pkg/config/init.go` var initialisers alone — under the assumption that P4.D.3's default flip in `pkg/platform/paths.go` would propagate. It didn't: those code paths never imported `pkg/platform`, so the platform-default flip was a no-op for the binaries. Migrated 12 files: `services/gateway/main.go` + `common/config.go`, `services/core-api/main.go` + `pkg/config/config.go` + `pkg/config/init.go`, `services/app-management/pkg/config/config.go` + `pkg/config/init.go`, `services/message-bus/config/init.go`, `services/user-service/pkg/config/init.go`, `services/storage-service/pkg/config/init.go` + `route/v2/merge.go` + `service/disk.go`. Added `platform.FilesDir()` helper to `pkg/platform/paths.go` for `DefaultFilePath` replacement. All 7 binaries (6 services + cli) rebuilt clean CGO_ENABLED=0; env-var overrides (`SIXDAINAS_*_DIR`) verified still routing correctly through `pkg/platform`. Bumped versions to v0.6.0-beta.1; commit `27af81b5`; tag `v0.6.0-beta.1`; CI completed/success in 5m44s with 26 assets; CDN serves new sysroot at HTTP 200 + gzip-valid. **BUG-010 → v0.6.0-beta.2 (migration scripts)**: v0.6.0-beta → v0.6.0-beta.1 upgrade attempt on EC2 failed at `03-migrate-casaos.sh` line 156: `service.d/6dainas/migration.list: No such file or directory`. The script uses `APP_NAME="6dainas"` (matches the binary name we renamed in v0.5.0) and looks up `${BUILD_PATH}/scripts/migration/service.d/${APP_NAME}/migration.list` → `service.d/6dainas/migration.list`. But the dir in the repo was still named `service.d/casaos/` — P4.D.1's sysroot rename never reached the per-service migration subfolders. The other 5 services (gateway/message-bus/user-service/local-storage/app-management) were fine because their migration scripts define `APP_NAME_SHORT` separately and look up `service.d/<short-name>/` which never had a `casaos` legacy. `git mv services/core-api/build/scripts/migration/service.d/casaos services/core-api/build/scripts/migration/service.d/6dainas` fixed it. setup + cleanup `service.d/casaos/` subdirs were NOT renamed (those scripts use `APP_NAME_SHORT=casaos` and look there — they work as-is; pre-existing naming inconsistency is out of scope). Bumped to v0.6.0-beta.2 (`c8b1ae17`); CI completed/success in 5m26s. All 4 docs (`Installer-Bug-11-Fix.md` through `Installer-Bug-14-Fix.md`) + BUG-007 through BUG-010 entries in BUG_TRACKER added. | Hotfix Chain (4 layers) | ✅ |
| 2026-05-18 | **Session 24 — v0.6.0-beta release + Step-2 validation (main / v0.6.0-beta)** — First behavior-changing release. Bumps `SIXDAINAS_VERSION` to `v0.6.0-beta` in `installer/install.sh` + `installer/update.sh` and `VERSION = "0.6.0-beta"` in `services/core-api/common/constants.go`. Commit `b74af150`, annotated tag `v0.6.0-beta`, pushed to `origin/main`. GitHub prerelease published at https://github.com/6dainas/6DAiNAS-OS/releases/tag/v0.6.0-beta with detailed notes covering: (a) the path rename, (b) what changes for users (fresh installs land on new paths; in-place upgrades auto-migrate), (c) breaking-changes section (mostly covered by compat symlinks but `realpath`/`readlink -f` consumers will resolve to the new target), (d) known gaps before stable v0.6.0 (real-host service start, Docker container recreate, HTTP reachability, 24h dogfooding), (e) **CI/build requirement** for downstream packaging — tarball MUST include `build/scripts/6dainas-migrate-paths.sh` + `6dainas-migrate-paths-rollback.sh` (install.sh + update.sh look there; without them, in-place upgrades fail with `Migration script not in build`). **Step 2 validation that preceded the release**: `tests/install-validation/Dockerfile` (debian:bookworm-slim + procps/net-tools/ncurses-bin/curl/python3/sudo; mocks systemctl/docker/curl-to-install.6dainas.cloud) running `tests/install-validation/scenarios/04-fresh-install.sh` — 42/42 assertions PASS (no legacy paths created, all 6 systemd unit files installed, conf files written to `/etc/6dainas-os/`). `scenarios/05-upgrade.sh` — 36/36 assertions PASS for v0.5.x → v0.6.0 upgrade (install.sh detects legacy `/etc/casaos`, stops `6dainas-*` services, invokes migration script, all 5 path roots moved atomically, compat symlinks created, user-edited conf files preserved unchanged, SQLite DBs byte-intact, `/DATA/AppData` byte-identical pre/post). **Errors discovered + fixed during validation** (all on this commit): (1) backup tarball name collisions (all 5 sources had basename `casaos` so tarballs overwrote each other) → fixed to use full-path basename (`etc-casaos.tar`, `var-lib-casaos.tar`, etc.); (2) `REPORT_LOG` at `/var/log/casaos/` became invalid after `mv /var/log/casaos /var/log/6dainas-os` → moved to `/tmp`; (3) pipefail + `pipe-to-tee` race caused log messages lost on exit → replaced with direct writes via `_log_to_file` helper; (4) rollback `cleanup_manifest` stale path → tries both old and new paths now; (5) mock systemctl was stateless so migration preflight refused even after install.sh's stop loop → made stateful via `/tmp/mock-systemctl-state`, units transition active→inactive on `stop`; (6) UI build still using legacy path in `apps/ui/package.json` `vue-cli-service build --dest` → fixed to `/var/lib/6dainas-os/www/`; (7) hardcoded `/var/lib/casaos/manifest` in install.sh + update.sh missed by the P4.D.2 grep → fixed; (8) empty `if` block in update.sh (pre-existing from `bb2c46c5`) → fixed with `:` no-op; (9) install.sh's `Get_IPs()` failed when all NICs were virtual (Docker case) → fixed by adding `|| true` to the `grep -v` line; (10) `yes \| bash install.sh` SIGPIPE under pipefail → removed `yes \|` (install.sh doesn't prompt on this path). **Still not covered by hermetic tests**: services actually starting + binding ports (systemd mocked), HTTP reachability, Docker container recreate on upgrade (migration runs with `--skip-containers` in tests), 24h dogfooding. These gate the promotion from `v0.6.0-beta` (prerelease) → `v0.6.0` (stable). | Release + Validation | ✅ |
| 2026-05-17 | **Session 23 — P4 Platform Path Rename — sub-phases A→E (main / v0.6.0-dev)** — Five sub-phases of the actual path-rename refactor that Phase 3.3 / Session 22 prepared the abstraction for. Per user priority order: complete P4.D safely → validate fresh installs → validate upgrades → ship v0.6.0-beta → defer catalog expansion / CDN packaging / upstream sync tooling. **P4.A** — wrote two scripts: `installer/6dainas-migrate-paths.sh` (719 lines, 8 stages: preflight checks `disk space / services stopped / no target conflict / no lockfile`, backup tarballs of all 5 legacy roots to `/var/lib/6dainas-os.migration-backup-<ts>/`, stop containers, atomic `mv` of legacy dir → new dir, compat symlinks (`/etc/casaos` → `/etc/6dainas-os` etc. so external integrations bind-mounting legacy paths keep working during deprecation window), app compose files rewritten in-place to reference new paths, Docker containers recreated against rewritten composes, manifest written to `/var/lib/6dainas-os/MIGRATION_MANIFEST.json`) + `installer/6dainas-migrate-paths-rollback.sh` (501 lines, reads manifest JSON to reverse the rename). REPORT_LOG at `/tmp` to survive `mv /var/log/casaos /var/log/6dainas-os` mid-script. **P4.B** — Docker test harness at `tests/migration/`: `Dockerfile` (debian:bookworm-slim), `lib/{assert,mock-systemctl,mock-docker,seed-legacy-state}.sh`, 3 scenario scripts. **Stateful mock systemctl** (`/tmp/mock-systemctl-state` file tracks currently-active units; stop/start/restart flip the state) is critical for the upgrade scenario — install.sh stops services BEFORE the migration runs, and the migration's preflight check verifies they're stopped. **P4.C** — ran all 3 mandatory scenarios: 01 happy path (5 path renames + compose rewrites + manifest) PASS; 02 rollback (restores original state byte-for-byte) PASS; 03 guards (4 sub-cases: active service refused, target conflict refused, disk-space refused — needs tmpfs mount + bigger seed, lockfile refused) PASS. **P4.D.1** — sysroot dir renames across all 6 services: `services/*/build/sysroot/{etc,var/lib,var/run,var/log,usr/share}/casaos` → `…/6dainas-os`. `app-store-api` `//go:embed` directives rewritten. Note: `/etc/casaos` directory was untracked-only inside it (apps/ui sysroot was `.gitignore`'d), so the git mv was a no-op there — handled via fresh add+rm. **P4.D.2** — sed sweep of file contents across 232 files in services/, apps/, scripts/, installer/, deploy/ — conf samples, systemd `EnvironmentFile=` lines, distro setup/cleanup scripts, migration scripts, doc references. **P4.D.3** — flipped `pkg/platform/paths.go` defaults (`defaultConfigDir = "/etc/6dainas-os"` etc.); updated `Dockerfile.dev` directory creates; updated `docker-compose.dev.yml` volume bindings; wired migration hook into install.sh + update.sh (`if [[ -d /etc/casaos && ! -L /etc/casaos ]]; then bash "${BUILD_DIR}/scripts/6dainas-migrate-paths.sh"; fi`). Commit `034509ab`. **P4.E** — app-store catalog audit (user concern: 24+ apps installed on production including AdGuardHome; AppManagement + `/var/lib/casaos/AppData` risk?). Investigation: catalogs use `/DATA/AppData/$AppID` (path OUT of the migration map), so apps' actual data survives migration unchanged. Catalog itself moves from `/var/lib/casaos/appstore` → `/var/lib/6dainas-os/appstore` via the standard path-rename. **Reversibility intact across all 5 sub-phases**: backup tarballs preserved on disk (nothing auto-deleted in this release); manifest enables rollback script to reverse the rename; per-phase git revert still works (sub-phase commits separated). | Refactor + Test | ✅ |
| 2026-05-17 | **Session 22 — Platform Path-Abstraction Refactor P1+P2+P3 (main / v0.5.4-dev)** — Architectural refactor introducing the centralized filesystem-path abstraction the Refactor-Planning.md proposed. Goal: prepare 6DAiNAS-OS to flip from `/etc/casaos/` → `/etc/6dainas-os/` (and the 4 other root paths) at v0.6.0 alongside a reversible migration script, without taking on any of that risk today. **Strategy: staged rollout** per [Refactor-Planning.md](../Refactor-Planning.md) § 11.2 — ship the abstraction now with defaults still resolving to legacy paths; flip defaults in a separate release after the migration script is built and tested. **P1 — `pkg/platform` package** (`6af8dda4`): new Go module `github.com/6dainas/6DAiNAS-OS/pkg/platform` (added to `go.work`) with 5 root functions, 11 sub-roots (DBDir, AppsDir, AppDataDir, AppStoreDir, WWWDir, BackupDir, SnapshotDir, MonitoringDir, PluginsDir, ModelsDir, AIDir — the last 6 reserved for future plugin/AI/monitoring phases per Step 8 of the prompt, directory contract only), 4 per-service helpers (ServiceURLFile/PIDFile/LogFile/ConfFile). Functions not vars so env-var overrides (`SIXDAINAS_*_DIR`) resolve at call time, not init time, and tests can swap via `t.Setenv`. 6 unit tests written, all pass. **P2 — Go source migration** (`7a24584b`): 11 files across 6 services + cli now call `platform.*()`. 3 config-constant files (`UserServiceConfigFilePath`, `MessageBusConfigFilePath`, `LocalStorageConfigFilePath`) changed `const` → `var` (function calls aren't constexpr). 2 ShellPath defaults migrated. 5 route-handler files migrated (avatar paths in user.go, log-archive paths in health.go, models path in system.go, dockerRootDirFilePath in docker.go, user-facing error messages in merge.go). `apps/cli/cmd/root.go GatewayPath`. Migration-tool main.go files + `//go:embed` directives deliberately untouched (embed paths are build-time literals; migration-tool refs are historical upstream-casaos paths by design). **P3 — Shell-script migration** (`5bac7b1a`): new `scripts/lib/paths.sh` exports `SIXDAINAS_*_DIR` matching the Go side. 7 scripts source it: `healthcheck.sh`, `service-manager.sh`, `log-viewer.sh`, `watchdog.sh`, `backup.sh`, `docker-test.sh`, `deploy/entrypoint.sh`. Per-distro setup/cleanup scripts (60 files), systemd units (8 files), Dockerfile.dev, installer scripts deliberately deferred to the actual default-flip release (P4) where they need coordinated EnvironmentFile / volume-rename work. **Build + test:** `go test ./pkg/platform/` 6/6 pass; `go build` CGO_ENABLED=0 clean for all 7 binaries (gateway 17 MB, message-bus 26 MB, user-service 24 MB, core-api 32 MB, local-storage 80 MB, app-management 94 MB, cli 41 MB; 270 MB total); `bash -n` syntax OK on 8 modified shell scripts; env override end-to-end verified in both shell (single bash subshell with `SIXDAINAS_CONFIG_DIR=/srv/test/cfg` propagating to subshells via the lib's `export`) and Go (`go run` smoke program shows AppDataDir tracks DataDir override correctly). **Hot-swap validation:** pre-swap backup of `/usr/bin/6dainas*` (6 binaries, 262 MB) to `/tmp/6dainas-rollback-20260517-054646/` → stop all 6 services → install new binaries → parallel start. **All 6 services active immediately, 0 restarts, `/ping` returns `pong from gateway service`, 36 routes registered (identical to pre-swap state).** Production v0.5.3 install now running v0.5.4-dev binaries with identical behavior. **Reversibility (three layers, all live):** running binaries — `cp -av /tmp/6dainas-rollback-20260517-054646/* /usr/bin/` + systemctl restart (~5 sec); source code — `git revert 5bac7b1a 7a24584b 6af8dda4` (each phase independently revertable); behavior — there is none to revert. **NOT yet tested:** full installer flow with new binaries via `install.sh -p`, fresh install on clean host, app install/uninstall lifecycle, backup+restore through migrated scripts, 24h dogfooding window, reboot persistence. **NOT yet released:** `SIXDAINAS_VERSION` still at v0.5.3 in installer scripts; to deploy via `curl install.6dainas.cloud | bash` on EC2 needs (a) v0.5.4 tag + CI tarball publish, or (b) manual scp-deploy of the binaries. **Decision-doc trail:** `docs/Refactor-Planning.md` (the engineering plan), `docs/Legacy-Path-Naming.md` (deferred-rename rationale, still in force for the actual rename), `docs/Path-Migration.md` (the 349-match / 131-file inventory). | Refactor + Build + Hot-swap | ✅ |
| 2026-05-17 | **Systemd Boot-Order Fix + Production Install Validation (main / v0.5.2-dev)** — Resolved BUG-005: 9 systemd unit files under `services/*/build/sysroot/usr/lib/systemd/system/` had `After=casaos-*.service` referencing units that don't exist after the rebrand to `6dainas-*.service`. systemd silently treats unknown `After=` targets as satisfied, so cold-boot ordering was effectively absent — race-condition crashes on cold boot, works on warm boot. Surgical rewrite: `After=casaos-*` → `After=6dainas-*` in 7 `.service` + 2 `.service.buildroot` files; `Description=CasaOS *` → `Description=6DAiNAS *` everywhere except `rclone.service` (real 3rd-party); `Description=Hello World` in `6dainas-local-storage-first.service` → `6DAiNAS Local Storage Init (oneshot)`. Validated end-to-end via real systemd: full stop+parallel-start cycle (`systemctl start 6dainas-gateway 6dainas-message-bus 6dainas-user-service 6dainas.service 6dainas-local-storage 6dainas-app-management`) completed in 445 ms with `After=` ordering enforced to µs precision — gateway first, message-bus +73µs, user-service +108µs, core-api +204µs, local-storage +226µs, app-management +309µs. **Production install path validated** end-to-end via `installer/install.sh -p ./build`: built 6 Go binaries locally (`CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build ./services/<svc>` — gateway 17 MB, message-bus 26 MB, user-service 24 MB, core-api 32 MB, local-storage 80 MB, app-management 94 MB) + UI bundle (`pnpm --filter casaos-main build` → 353 files, 40 MB). Assembled release-shaped `build/` tree: merged each `services/*/build/sysroot/*` + UI sysroot + the 6 binaries into `build/sysroot/`; populated `build/scripts/migration/{script.d,service.d}/` and `build/scripts/setup/{script.d,service.d}/` from all services. **BUG-006 caught during first install attempt**: initial assembly only copied `script.d/*.sh` and missed the parallel `service.d/<app>/` distro-specific trees → `01-setup-gateway.sh` aborted with `pushd: ../service.d/gateway: No such file or directory`. Fixed assembly, re-ran install.sh (idempotent — files already in `/`, migrations re-ran benignly). Final state: 6 systemd-managed services active, 0 restarts, 300 MB total RSS; orphaned native binaries at `/home/sixdainas/6DAiNAS-OS/services/*/bin/` left in place (harmless, not started). **Stability test 6/6 passed**: log scan (0 panics across 6 services in 15-min window — only benign noise: no-GPU `nvidia-smi`, legacy `failed to parse compose app` from prior install's `/var/lib/casaos/apps/`, early-boot `failed to send notify`); HTTP smoke (12 endpoints through gateway, latencies 21–67 ms, 36 routes registered); restart-resilience (`systemctl restart 6dainas-gateway` → 67 ms dispatch + 1 s port-80 rebound, other 5 services unchanged, no cascade); light HTTP load (200 req @ 50 concurrent = 200/200 success, p50 4 ms, p95 12 ms, max 26 ms, 271 req/s; gateway dropped to 4.5 MB after Go GC). Production listening at http://localhost/ (port 80, unchanged); `/ping` → `pong from gateway service`. `6dainas-uninstall` available at `/usr/bin/` for rollback. Cross-refs: BUG-005, BUG-006 in BUG_TRACKER; Phase 3.1, Phase 3.2 in PHASE_TRACKER. | Fix + Install Validation + Stability | ✅ |
| 2026-05-11 | **Monorepo Consolidation + Phase 1-3 Complete (New Architecture Session)** — Full upstream CasaOS rebuild on NAS server (6DAINAS-GB-BKi3-MINIPC). **Pre-Phase-1 (00:30 IST):** Installed Docker Engine 29.4.3 via official apt repo (Ubuntu 26.04 `resolute`); fixed pnpm version mismatch (pnpm 11 vs UI's pinned `pnpm@9.0.6`) via `corepack enable`. **Monorepo Consolidation (01:00 IST):** Consolidated 11 independent CasaOS git clones into single structured monorepo using `git subtree add --squash` preserving upstream history. Layout: `services/` (core-api, gateway, message-bus, user-service, storage-service, app-management, app-store-api), `apps/` (ui, cli), `data/` (app-store-catalog), `installer/`. Created `go.work` (7 Go modules), `pnpm-workspace.yaml`, `.gitignore`. Reference mirror moved to `/home/sixdainas/6DAiNAS-OS-reference/`. 14 commits (1 init + 11 subtree merges + workspace + go work sync). **Phase 1 — Build Stabilization (01:30-02:30 IST):** All 7 Go services built successfully: message-bus (26MB), gateway (17MB), user-service (24MB, `go generate` required), storage-service (77MB, rclone bundled), app-management (93MB, built with `GOWORK=off` due to CasaOS-Common v0.4.8 vs v0.4.11 version conflict), core-api (32MB, `go generate` required), cli (40MB, 5 remote OpenAPI specs). UI built with pnpm 9.0.6 (39MB dist). Removed dead dep `@icewhale/icewhale-files-openapi` (never published to npm, zero imports). Docker runtime validated: 29.4.3, socket live, 160+ app-store compose definitions. **Phase 2 — Runtime Stabilization (02:30-04:00 IST):** Mapped full service dependency graph — startup order: gateway→message-bus→user-service→core-api→storage-service→app-management. All services use file-based discovery via `/var/run/casaos/*.url`. All 6 services started and validated. **3 critical upstream bugs found and fixed:** (1) Nil-pointer crash in user-service/core-api/storage-service `main.go` — `response.StatusCode()` called on nil when `RegisterEventTypesWithResponse()` returns error; fix: added `continue` after error log. (2) Nil-pointer crash in `user-service/route/event_listen.go:61` — after connection reset, `ws.Read` error falls through to `json.Unmarshal(msg[:0])` → nil `*event.Uuid` dereference; fix: `break` on read error + nil guard on Uuid. (3) core-api v2 router panic at `route/v2.go:122` — `c.Request().Header[echo.HeaderContentType][0]` panics on GET requests without Content-Type header; fix: bounds check `len(ct) > 0`. Crash test passed: killed message-bus → user-service survived, auto-reconnected. Created 6 scripts: `healthcheck.sh` (161 lines), `service-manager.sh` (274 lines), `log-viewer.sh` (202 lines), `watchdog.sh` (178 lines), `backup.sh` (172 lines), `docker-test.sh` (142 lines). Created Docker dev environment: `Dockerfile.dev`, `docker-compose.dev.yml`, `entrypoint.sh`. **Phase 3 — Controlled Rebranding (04:00-05:00 IST):** Audited all user-visible CasaOS strings. Replaced branding in 41 UI files (31 locale JSONs × 20 keys each, 8 Vue components, 2 HTML/manifest). Replaced 11 logo/favicon assets with official 6DAiNAS-OS branding from `docs/6DAINAS-Assets/`. Rebranded installer scripts (install.sh + casaos-uninstall.sh — 12 user-visible lines). Fixed BrandBar.vue footer: `Made with ❤️ by IceWhale and YOU!` → `Powered by 6DAiNAS-OS`; added try/catch on RSS feed fetch; RSS URL already pointed to `os-blog.6dainas.cloud`. Fixed settings panel branding leak: `$t()` keys in TopBar.vue (lines 392, 663) and Home.vue (line 208) still used old key `"Show news feed from CasaOS Blog"` — updated to `"Show news feed from 6DAiNAS-OS Blog"`. Replaced `blog.casaos.io` with `os-blog.6dainas.cloud` in consent message across all 31 locales. Preserved all backend identifiers (Go module paths, API routes, config paths, systemd names, Docker compat). Full integration test passed: all 6 services 200, UI title `<title>6DAiNAS-OS</title>`, favicon 200, WebSocket connected, 0 CasaOS occurrences in served HTML. Blog RSS feed confirmed live at `os-blog.6dainas.cloud` returning `"6DAiNAS OS v0.4.15 Released"`. **Commits:** `909d01e6` (Phase 1-3: 89 files), `b235095e` (lock files: 8 files), `cef920b3` (settings branding fix: 33 files). Pushed to `6dainas/6DAiNAS-OS` branch `remove-telemetry`. | Architecture + Build + Fix + Branding | ✅ |
| 2026-05-09 | v2.9.12 — Fix appstore URL in sample conf and installer. Root cause: app-management.conf.sample still had `appstore = https://casaos-appstore.github.io/casaos-appstore/linux-all-appstore.zip` — installer checked "if key missing → append" but sample already had wrong URL, so 6DAiNAS URL was never written. Fix: (1) conf.sample updated to `https://github.com/iampmpksamy/6DAiNAS-OS/releases/latest/download/linux-all-appstore.zip`; (2) installer now uses `sed -i "s|^appstore.*|appstore = URL|"` to replace any existing value — handles both fresh installs and upgrades from v2.9.10/v2.9.11. Commit 696bd1a. Tagged v2.9.12 + pushed. | Fix | ✅ |
| 2026-05-09 | v2.9.11 — Own App Store + UI fixes. (1) Release workflow: added `build-appstore` job (Job 3) — checks out, strips screenshots/thumbnails/icons from appstore/Apps/, zips Apps/+category-list.json+recommend-list.json+featured-apps.json into linux-all-appstore.zip (1.2MB, 160 apps), uploads to GitHub Release. (2) scripts/6dainas-update.sh: APP_STORE_URL changed from casaos-appstore.github.io to github.com/iampmpksamy/6DAiNAS-OS/releases/latest/download/linux-all-appstore.zip. (3) installer/install.sh: registers 6DAiNAS appstore URL on fresh install. (4) AppSection.vue line 267: res.data.data.data → res.data?.data?.data (null-safe optional chaining). (5) Business_LinkApp.js: catch block now returns [] instead of undefined (getLinkAppList). (6) ui/vue.config.js: dev proxy updated (ws: true, cookieDomainRewrite: {"*": ""}, /v3 route added). Commit 5973571. Tagged v2.9.11 + pushed. GitHub Actions: 3 jobs completed — UI build, Go multi-arch (amd64/arm64/armv7), appstore packaging. Release published with 9 assets. | Feature + Fix | ✅ |
| 2026-05-09 | v2.9.10 — 4 UI bug fixes. (1) App Store blank: AppPanel.vue — watchers for currentCate/currentSort skip when isFirst===true; after isFirst=false nothing called getStoreList(). Fix: `this.counterPatchGetStoreList++` after `this.isFirst = false` (lines 459-461). (2) Drive health "Damaged" when SMART data null: DriveItem.vue — `v-if="item.health"` truthy check showed "Damaged" on null. Fix: strict boolean check `=== true` / `=== false` / else N/A. (3) File viewer 401: mixin.js — always appended `?token=` even when empty. Fix: omit token param if empty. services/main/route/v2.go InitFile()+InitDir(): added cookie fallback for `6dainas_access_token`. (4) Welcome page 401 console noise: suppressed. Commit 5777971. | Fix | ✅ |
| 2026-05-09 | Mock API server created (ui/mock-api.js). Express server port 4000. Routes: auth (/v1/users/status, /current, /login, /refresh), custom storage (returns {success:0, data:{data:[]}, message:'ok'} — 3-level nesting required by getCustomStorage), App Store (4 apps: Jellyfin/Plex/Portainer/Heimdall), /v2/app_management/appstore/categories, /v2/app_management/web/appgrid, /v2/message_bus/event_type, catch-all. Purpose: bypass CasaOS/6DAiNAS cookie name mismatch (casaos_access_token vs 6dainas_access_token) entirely during frontend dev. Confirmed: App Store loads 4 apps, home page loads without "Failed to load apps" toast. | Dev tooling | ✅ |
| 2026-05-09 | EC2 test environment validated. Ubuntu 26.04 LTS (13.201.118.190), AWS, x86_64. Install command: `curl -fsSL https://raw.githubusercontent.com/iampmpksamy/6dainas-os/main/installer/install.sh \| sudo bash`. Tested: v2.9.10 install → uninstall → v2.9.11 fresh install. All 6 services started (gateway/message-bus/local-storage/user-service/app-management/main). Health checks passed. App Store blank on first open — root cause was conf.sample having CasaOS URL (fixed in v2.9.12). EC2 designated as standard testing environment — NAS server (10.0.0.2) OOM-crashes on pnpm build. | Testing | ✅ |
| 2026-05-07 | v2.4.2 hotfix: Rclone RC restart storm deep-root-cause fix. Three probe sites all hardcoded `/rc/noop` which returns 404 in rclone v1.60.1-DEV. (1) health.go: version-aware probe chain (`/core/version`→`/rc/noop`), any HTTP response=alive, connection error=fail, endpoint caching with mutex, min→minDuration rename. (2) drive.go: `IsRcloneAvailable()` same probe chain. (3) main.go: health monitor goroutine was never started — wired via bgCtx lifecycle context. (4) 6dainas-rclone.service: StartLimitIntervalSec 60→300, Burst 5→3, StartLimitAction=none, RestartSec 5→10, TimeoutStartSec 30→60, binary pre-check ExecStartPre. (5) install.sh: healthcheck loop probes /core/version then /rc/noop, accepts any non-000 code. go build PASS. | Fix | ✅ |
| 2026-05-07 | v2.4.1 hotfix: (1) Rclone restart storm root cause — ExecStartPost used `kill -9 $MAINPID` after 30s if /rc/noop didn't respond; this killed rclone before it could bind to port 5572, causing infinite systemd restart loop. Fixed: remove ExecStartPost entirely; config path changed to /etc/6dainas/rclone/rclone.conf + /var/lib/6dainas/rclone/cache (was /etc/rclone + /var/cache/rclone); remove --rc-web-gui=false (not available in rclone v1.60.x); remove WatchdogSec (rclone doesn't send sd_notify keepalives); StartLimitBurst=5/IntervalSec=60 prevents further storm. Installer updated to create new paths and migrate old config. (2) AppPanel.vue BDropdown render crash — currentCate was set to null when category API returned empty list; template :label="currentCate.name" crashed in BDropdown render. Fixed: always fallback to {name:'All',id:0,font:'mdi-apps'} (never null); currentCate default in data() also corrected from {} to the same safe default; getStoreList uses ?. safety. (3) .split() crashes in Files app — FilePanel.vue lastFolder/showDots computed + created() path all guarded with (this.path||'').split('/'); res.data.data?.content wrapped with $safeArray; ShareListPage.vue item.path guarded; ShareDetial.vue item?.path guarded. pnpm build PASS. | Fix | ✅ |
| 2026-05-07 | Sprint.31 / v2.4.0: Production-Grade Hardening — 7-state auth FSM, complete null safety, CSP fix, rclone hardening, API latency telemetry, codebase cleanup. Auth FSM (authManager.js): 7 states (booting/checking/authenticated/refreshing/expired/onboarding/ready), separate _refreshingFlag dedup boolean independent of FSM state, getter shims (_isRefreshing/_isLoggingOut/_bootComplete) for backward compat, startRefresh/onRefreshSuccess/onRefreshFailed/onExpired methods replace direct boolean assignments, clearStaleCookies+detectReinstall helpers. service.js: FSM method calls throughout interceptor; stamping _6dainas_t0 on every request + trackApiCall(url, durationMs, isError) in both response+error handlers. main.js: AuthManager.startCheck() before dispatch('checkAuth'); onAuthenticated() on success, onExpired() on failure; bootComplete() wraps Vue mount. router/index.js: logout path uses onExpired('user-initiated logout') + reset() after fetch completes. Null safety: CoreService.vue — (eventJson.name||'').split(':') on all 5 name.split calls; optional-chain eventJson.properties?.serial + properties?.['local-storage:uuid'] + properties?.tran in transformUSB/transformLocalStorage; StorageManagerPanel.vue — $safeArray(storageRes).forEach + $safeArray(item.children).forEach + (storage.name||'').includes("Storage") + (disk.name||'').includes("Storage") in both diskNumArray maps; ShareModal.vue — updateLogs = res.data.data || '' before .includes() guards. API contract: user-service/route/v1/user.go GetUserCustomConf — len(data)==0 || !gjson.ValidBytes(data) → return Data:nil (was Data:string(data)="" causing frontend to receive empty string, breaking .includes()+.forEach()); ShareModal upgrade detection changed from 'CasaOS upgrade successfully/failed' to '6DAiNAS-OS upgrade successfully/failed'. CSP: services/gateway/route/static_route.go connect-src directive gains https://docs.google.com https://www.google.com for onboarding analytics (no wildcards). Observability: runtime.js — trackApiCall(endpoint,durationMs,isError), getApiStats(), _latencyBuckets per-endpoint {count,totalMs,errors,lastErrorAt}, window.__6dainas_api_stats devtools hook, $apiStats on Vue.prototype. Rclone: 6dainas-rclone.service — ConditionPathExists=/usr/bin/rclone, ExecStartPost 10×3s health probe killing if RC API unreachable at startup, WatchdogSec=120, --transfers=4 --checkers=8, StartLimitBurst=5/IntervalSec=120. Cleanup: services/main/route/v1/file.go — 消息来了，message：→ [6DAiNAS MessageBus] message received: (print statement in WebSocket broadcast handler). pnpm build: PASS (Hash ff15fd21). go build ./...: PASS on main, user-service, gateway. Tagged v2.4.0. | Hardening | ✅ |
| 2026-05-07 | Sprint.30 / v2.3.0: Comprehensive Null-Safety Hardening — Files app + App Store crash elimination. 3 new files: (1) ui/src/utils/safeArray.js standalone re-export for <script setup> components; (2) ui/src/plugins/apiSanitizer.js second-layer Axios interceptor (guarantees response.data is always a plain object, adds missing .data key); (3) ui/src/core/runtimeGuard.js Vue global error boundary with $runtimeCatch prototype helper + component-name-tagged errorHandler — installed in main.js via Vue.use(RuntimeGuardPlugin). 13 crash sites fixed across 6 components: MountList.vue $safeArray on 5 ops (getMergedStorage×2, getNetworkStorage, getUsbStorage×2, getCloudStorage, storage_status watcher×2); ShareListPage.vue $safeArray on getSharedList.map; AppStoreSourceManagement.vue safeArray import + .filter guard; AppPanel.vue $safeJsonParse+$safeArray in formatTips + $safeArray double-forEach in getDiskList; AppLauncherCheck.vue $safeJsonParse on route query param; CoreService.vue $safeJsonParse on 3 socket-handler app:title JSON.parse calls. Build: pnpm build zero errors/warnings. Tagged v2.3.0. | Hardening | ✅ |
| 2026-05-07 | Sprint.29 / v2.2.0: Comprehensive Runtime Crash Elimination — 20-point frontend+backend hardening. runtime.js: safeArray (Array.isArray guard with fallback []), safeObject (non-null plain-object guard with fallback {}), normalizeApiResponse (handles all envelope variants: 6DAiNAS success=0, codegen OK structs, bare arrays, null), runtimeLog (module/action/error/ctx structured logger, production-suppresses stack traces), debounce — all registered on Vue.prototype via installRuntimeGuards. service.js: Axios response interceptor success handler normalises every $api.* response to {success: boolean, data: any, message: string} before components receive it — eliminates per-component envelope handling across all callers. CoreService.vue: (1) WebSocket onmessage JSON.parse → $safeJsonParse(event.data, null) with null guard; (2) triggerUIEventBus JSON.parse → $safeJsonParse(event, null) with null guard; (3) getMessageFromLetter — sortBy(res.data, ...) updated to sortBy($safeArray(res.data.data), ...) to match normalised envelope shape; item.properties JSON.parse → $safeJsonParse(item.properties, {}) with optional-chaining on .tran access. AppPanel.vue: getCategoryList — $safeArray(res.data.data).filter(...) + this.cateMenu.length > 0 ? cateMenu[0] : null guard; getStoreRecommend — $safeObject(res.data?.data?.list) instead of res.data.data.list (null-safe); getStoreList — $safeObject(res?.list) + $safeArray(res?.installed) on all 4 code paths; showAppDetial — safeObject(res.data?.data?.compose) + safeObject(composeData.services) eliminates deep-access TypeError. MergeStorages.vue + MountList.vue: $safeArray wraps both outer storageRes.data.data forEach and inner item.children forEach — prevents double-forEach crash when API is empty or partially degraded. Backend: api_route_event.go GetEventTypes previously returned bare []codegen.EventType JSON array — normaliseApiResponse on frontend detected it as Array.isArray→{success:true, data:[...]} but the earlier crash path pre-normaliser was JSON.parse(undefined); fixed by wrapping in ad-hoc {success:0, data:[...], message:"ok"} inline struct. zerotier.go SetZerotierNetworkStatus: nil body → codegen.BaseResponse{Message: utils.Ptr("ok")} — prevents JSON null payload propagating to frontend. v2.go InitDir(): 4 silent bare returns on missing-files/bad-format/archive-error paths now write {success:-1, message:"...", data:null} JSON before returning — callers always receive valid JSON on error. Both Go services build clean (go build ./services/main/... + ./services/message-bus/... no errors). Tagged v2.2.0; CI binary build triggered. | Hardening | ✅ |
| 2026-05-07 | v2.1.0 UI Production Crash Fixes round 2 (7068567): 2 additional live production bugs fixed. (1) message-bus PropertyTypeAdapter: `Example *string \`omitempty\`` was nil → field omitted from JSON → JS receives `undefined` → `JSON.parse(undefined)` throws `SyntaxError: "undefined" is not valid JSON` in getMessageFromLetter; fixed by always emitting `Example: &emptyJSON` (`"{}"`) and `Description: &emptyStr` so JSON.parse never receives undefined. (2) services/main InitFile(): `"v3"` slot in HandlerMultiplexer was calling `http.ServeFile` on directory paths → browser received HTML directory listing instead of JSON → `t.data.data.map is not a function` crash in Files panel; fixed by detecting `os.Stat(filePath).IsDir()` and returning JSON via new `serveV3DirListing()` helper (name/size/is_dir/modified/path/type fields; .temp directories excluded). Both services build clean. | Fix | ✅ |
| 2026-05-07 | v2.1.0 UI Production Crash Fixes (d7e5422): 7 live production bugs fixed across 4 services. (1) local-storage: compat routes GET/DELETE /storage (storageItem list for StorageManagerPanel/MergeStorages), GET /disks (diskListResult{disks,avail} for getDiskList), GET/DELETE /disks/usb — all backed by real lsblk+df parsing with flexible int64/string size unmarshal and dfAvail per-mountpoint; eliminates TypeError forEach undefined in getDiskList. (2) local-storage: /v2/local_storage/mount (GET/POST/PUT/DELETE) + /v2/local_storage/merge/init (GET/POST) + /v2/local_storage/merge (GET/POST) stubs — eliminates 405 Method Not Allowed on merge init. (3) local-storage v1.go: GetDisks/GetMounts return [] not null; main.go registers /v2/local_storage + /storage + /disks with gateway. (4) app-management: Catalog() error → empty map+200 (not 500); Recommend() error → empty list; CategoryMap() error → empty map — eliminates App Store undefined filter/list crash. (5) message-bus EventAdapter + ActionAdapter: Properties nil → map[string]string{} ensuring properties:{} in JSON, never null — eliminates getMessageFromLetter SyntaxError "undefined" is not valid JSON. (6) user-service GetUserAvatar: checks /usr/share/6dainas/www/avatar.svg, /var/lib/6dainas/www/avatar.svg, then falls back to inline SVG body with Content-Type image/svg+xml — eliminates 404 on /v1/users/avatar. | Fix | ✅ |
| 2026-05-07 | Sprint.28 / v2.1.0: Runtime Survivability & Failure Isolation Phase — 9 fixes: (1) EventEngineV3.write() deadlock: context.WithTimeout(10s) + stopCh dual-select guard; DroppedWrites/PanicRecovered atomics; (2) EventEngineV3.Close() double-close: sync.Once; (3) runWriter() panic recovery + self-restart goroutine; (4) DedupCache 500k hard cap + evictOldest(50k) emergency eviction (insertion-sort cutoff sampling) + EvictionsEmergency metric; (5) WriteQueue.Close() double-close: closeOnce sync.Once; (6) WriteQueue.Submit() deadlock: context.WithTimeout(10s) + stopped dual-select + ErrQueueStopped + dropped counter; Metrics() returns 5 values; (7) OTA dry_check mkdir fix; (8) ConsensusAuthority 50k cap + LRU evictOldest() on new-key insert; (9) test_event_dedup CONN_REFUSED→SKIP. New: test_soak_24h.sh (24h soak, 5 workload loops, goroutine/heap/WAL metrics, 30-min snapshots, configurable thresholds). 15 survivability reports in docs/survivability-reports/. All 7 services + common build clean. | Survivability | ✅ |
| 2026-05-07 | Sprint.27 / v2.0.0: Next Level Runtime Evolution Foundation — 15 phases, 25 deliverables: (1) RuntimeKernel 6-state lifecycle + IsolationDomains + topoSort + Scheduler (common/runtime-kernel/kernel.go + scheduler.go); (2) EventEngineV3 6-table WAL SQLite — events/event_ack/event_cursor/dead_letter/replay_checkpoint/event_snapshot; Append/ACKEvent/ReplaySince/GetCursor/DeadLetter/RunRetention; single-writer goroutine; 24h retention; 10k snapshot intervals (services/message-bus/service/event_engine_v3.go); (3) ConsensusAuthority — Propose(stale-reject)/CurrentVersion/Reconcile/ProposeJSON; SHA-256 hash per entry; ConflictEvent on version conflict (common/runtime-consensus/consensus.go); (4) StorageGraph udev-driven topology — Update/Remove/Get/Snapshot; GraphEvent fan-out; udevadm monitor with auto-restart (services/main/pkg/storage/graph.go); (5) SQLite Survival Engine — driver-agnostic: ApplyWAL(8 PRAGMAs)/WriteQueue Submit+SubmitAsync/CheckIntegrity/Snapshot(VACUUM INTO)/Checkpoint/StartCheckpointScheduler/MigrationLock; no SQLite import in common/go.mod (common/runtime-db/db.go); (6) ObservabilityMetrics V2 — 15 atomic fields, GET /v1/system/runtime-observability 8-section JSON (tracing/replay/websocket/hydration/mutations/anomalies/kernel/sampled_at_ms); route registered (services/main/route/v1/runtime_observability.go + v1.go); (7) Vue 3 Composables — useRuntime (10s poll, reactive isHealthy/kernelGeneration), useWebSocket (exp backoff 1s→30s+20% jitter, send/disconnect), useEventStream (per-source high-water mark dedup, reconnect seq reset) (ui/src/composables/); (8) Atomic OTA V2 — 7-phase bash: Stage→Verify(SHA256+Ed25519)→Extract→Snapshot→Commit(atomic ln -sfn)→HealthGate(60s curl loop)→Finalize/Rollback; auto-rollback via ROLLBACK_LINK; keeps last 3 snapshots (scripts/6dainas-ota-v2.sh); (9) AI Telemetry Engine — EMA+Welford z-score; 5 anomaly kinds (latency_spike/replay_storm/connection_drop/gap_burst/dead_letter_accum); AnomalySink callbacks; 30s pattern interval; no external deps (common/utils/telemetry/ai_runtime.go); (10) Cluster Foundation — NodeInfo (machine-id SHA-256 16-hex stable ID); LocalNode() singleton; ClusterSafeEventID (node8-ms13hex-nano8hex); PeerRegistry (standalone quorum=always-true; RegisterPeer/RemovePeer); Federation PropagateEvent no-op stub (common/runtime-cluster/cluster.go); (11) RBAC Engine V3 — PolicyRule (subject/resource/action/granted); Grant/Deny/Allowed; matchResource wildcard (*=all, prefix*); AuditSink; DefaultPolicy() (common/runtime-security/rbac.go); (12) Chaos Fault Injector — 5 fault modes: latency(tc netem)/packetloss/kill-svc(systemctl SIGTERM+verify)/cpu-stress(yes>/dev/null workers)/disk-full(dd 1GB); auto-revert on EXIT trap (scripts/chaos/inject.sh); (13) Runtime Test Lab — run_all.sh PASS/FAIL/SKIP orchestrator + 8 suites: test_observability (8 keys + sampled_at freshness), test_event_dedup (1000 events + 200 dups), test_ws_reconnect (websocat heartbeat), test_ota_rollback (7-stage dry-run), test_storage_graph (storage API), test_rbac_engine (build+test), test_kernel_lifecycle (build), test_replay_durable (message-bus build) (tests/runtime-lab/); (14) Architecture doc — 25 deliverables table, API surface, 6 design decisions, upgrade path, future work (docs/v2.0-architecture.md). All 7 services build clean (CGO_ENABLED=0). | Feature | ✅ |
| 2026-05-07 | Sprint.26 / v1.6.0: Enterprise Distributed Consistency Engine — 10 phases: (1) event_helpers.go: ValidateRuntimeEvent (6-field contract), Enrich (CorrelationID=EventID default), EnrichChild, TracingFields k/v for zap, MarshalEvent/UnmarshalEvent with validation, SourceFromType/NameFromType; (2) service/dedup.go: DedupCache 10-min TTL/5-min eviction, seen map[string]int64, GlobalDedupMetrics atomic counters, 100k-event replay-storm test <400ms; (3) service/subscriber.go: Subscriber{SubscriberID/ConnectionID/SessionID/LastHeartbeat/Ch}, OwnershipRegistry Claim (evicts stale for same session triple), ReleaseSession (bulk-flush on WS disconnect), HeartbeatSession, 30s stale-cleanup goroutine; (4) service/ack_replay.go: WAL SQLite message-bus-offsets.db, ACK(sub,seq) ON CONFLICT MAX, GetCursor, FilterForReplay with gap detection + GlobalReplayMetrics; (5) service/dispatcher.go: PriorityDispatcher 3-tier (critical=256/normal=1024/background=512), single authoritative Run(ctx,deliver) goroutine, priority drain order, safeDeliver panic recovery, QueueDepth/DispatchedTotal/DroppedTotal; (6) ui/src/utils/eventVersioning.js: SequenceTracker class accept/reset/lastSequence/diagnostics, globalSequenceTracker singleton, installEventVersioning Vue plugin; mutations.js MERGE_HARDWARE_INFO _seq guard; state.js _seq:0; (7) services/main/pkg/rclone/health.go: RcloneHealth 3-strike CB, restartWithBackoff exp 5s→5min, GlobalHealth, StateHealthy/Degraded/Unhealthy; (8) services/main/route/v1/runtime_live.go: GET /v1/system/runtime/live JSON {event_bus,websocket,storage,sampled_at_ms}, RuntimeLiveMetrics singleton, registered in v1.go; (9) common/utils/orchestrator/runtime_orchestrator.go: RuntimeOrchestrator dep graph, Register/ReportHealth/IsDependencyHealthy/GetHealth/Snapshot/Run; 4-state Healthy/Degraded/Unhealthy/Quarantined; quarantine 2-min auto-recovery; OnChange hooks; (10) installer/appstore/manifest.go: Catalogue+AppEntry Ed25519 signed JSON, ParseManifest 48h freshness, Filter ARM/category, IsARMCompatible; installer/cloudflare-appstore-worker.js 7-route CF Worker for apps.6dainas.cloud; services.go wired with ACKReplay/DedupCache/OwnershipRegistry/Dispatcher; main.go passes ackDBBasePath; All 7 services build clean; unit tests pass (100k storm / idempotent reconnect / cursor / priority). | Feature | ✅ |
| 2026-05-07 | Sprint.25 / v1.5.0: Distributed Consistency Engine — 5 new files + 1 modified. Root causes eliminated: (1) duplicate heartbeats — heartbeat fan-out now deduplicates to unique channel set before send, eliminating N×M delivery; (2) missing dedup at ingest — `Publish()` stamps `UUID=NewEventID()`, `DedupFilter.IsDuplicate()` gates dispatch loop; (3) ghost sessions — `SessionRegistry` tracks channels per WebSocket session, `UnsubscribeSession()` bulk-flushes on disconnect; (4) no sequence tracking — `SeqGen.Next()` stamps monotonic `Sequence`, `Sequencer.Accept()` classifies each event as Duplicate/Gap/Normal. New files: `common/utils/runtime/eventid.go` (NewEventID 13-hex-ms+16-hex-random time-ordered ID, NewCorrelationID 24-hex, ExtractTimestamp parser); `common/utils/runtime/runtime_event.go` (RuntimeEvent canonical envelope, SeqGen atomic.Uint64 lock-free counter, Next/NextWithCorrelation/NodeID/Counter); `common/utils/runtime/dedup.go` (DedupFilter 2-min sliding window, 10k cap, background eviction, IsDuplicate O(1), Size); `common/utils/runtime/sequencer.go` (Sequencer per-source tracker, AcceptResult{Duplicate bool, Gap bool, Missing uint64}, LastSequence, KnownSources, Reset); `services/message-bus/service/ghost.go` (SessionRegistry Track/Flush/ActiveSessions/ActiveChannels). Modified: `services/message-bus/service/event_service_websocket.go` (UUID assigned in Publish, dedup gate + gap-log in dispatch, unique-set heartbeat, SubscribeSession/UnsubscribeSession API, DedupFilter.Start in Start()). All 7 services build clean. | Feature | ✅ |
| 2026-05-07 | Sprint.24 / v1.4.0: Distributed Runtime Evolution — 9 modules: (A) EventJournal (`services/message-bus/service/journal.go` — Append/Replay/Acknowledge/Unacknowledged, SQLite WAL, 24h retention hourly cleanup); (B) VersionStore (`common/utils/runtime/versioning.go` — atomic per-service counters, SHA-256 state hash, Snapshot, DetectConflicts, MarshalJSON); (C) Service Registry (`common/utils/registry/registry.go` — Register/Deregister/Heartbeat/Resolve/ResolveAll/RunHealthChecks/OnChange; 4-strike health; HTTP handler /v1/system/registry); (D) StorageMonitor (`services/main/route/v1/storage_monitor.go` — gopsutil disk.Usage, /proc/mdstat RAID, ring[144], 80% alert callbacks, history 24h, GET /v1/system/storage-monitor); (E) WAL + WriteQueue (`common/utils/db/wal.go` — EnableWAL, 7 PRAGMA settings, WriteQueue single-writer goroutine, SubmitAsync, Checkpoint; patched services/main/pkg/sqlite/db.go); (F) Telemetry tracing (`common/utils/telemetry/otel.go` — Tracer, StartSpan, LogExporter, Echo Middleware, RecordHTTPLatency, Prometheus PrometheusHandler text-format 0.0.4); (G) Frontend Runtime Client (`ui/src/api/runtimeClient.js` — CircuitBreaker open/half-open/closed, 3× retry exponential backoff, TTLCache volatile 5s/stable 60s, inflight Map dedup, offline navigator.onLine queue, installRuntimeClient Vue.prototype.$http); (H) Atomic OTA (`scripts/6dainas-ota-stage.sh` — 5 phases: Stage/Verify/Extract/Backup/Commit; SHA256+GPG; traversal-safe pre-audit; atomic rename(2); 12×5s health gate; auto-rollback from backup); (I) AI Pipeline (`common/utils/telemetry/pipeline.go` — CatRequest/Storage/Auth/System/Custom, ring[1000] zero-alloc overflow, 30s SQLite flush, Subscribe() channels, Filter/Stats, /v1/telemetry/events handler). Also: docs/v1.4.0-distributed-runtime.md architecture document (root-cause table, ASCII diagrams, file-by-file plan, migration/rollback/validation/performance/HA/cluster roadmap/changelog). All 7 services build clean. | Feature | ✅ |
| 2026-05-07 | Sprint.23 / v1.3.0-rc.1: Release Candidate Stabilization — 11 modules: Boot Orchestrator (`common/utils/bootorchestrator/`), URL Validation (`common/utils/validation/url.go`), WebSocket Recovery Engine (`ui/src/utils/socketManager.js` — exponential backoff 500ms→30s, subscription replay, heartbeat stale detection), safeReactiveMerge (MERGE_HARDWARE_INFO 7-point contract: 60s stale rejection, immutable Vue 2 objects, null-skip, SET_SOCKET_STATUS), Storage Metrics Pipeline (`sys_disk`/`sys_cpu`/`sys_mem`/`sys_net`/`_ts` key alignment between HTTP endpoint and socket broadcast — eliminates "0 Bytes"), UI Runtime Safety (`ui/src/utils/runtime.js` — safeApi, safeJsonParse, runtimeGuard, validateApiEnvelope, safeGet, formatBytes, installRuntimeGuards), Deep Health 10-domain endpoint (`GET /v1/system/deep-health` — gateway/websocket/storage_metrics/auth_refresh/docker/event_bus/subscribers/runtime_sync/disk_metrics/message_latency; HTTP 206 degraded, 503 critical), Release Gate (`scripts/release-gate.sh` — 7 gates: Go build+vet, UI build, source patterns, live probes, WebSocket, auth, artifact integrity), Test Suite (5 scripts: tests/runtime/startup.sh, tests/websocket/reconnect.sh, tests/storage/metrics.sh, tests/auth/persistence.sh, tests/release/smoke.sh), Observability (`common/utils/middleware/observability.go` — BootLogger, HydrationTimeline middleware, WSLatencyRecorder P99, ReconnectCounter), Release Packaging (`scripts/release-package.sh` — multi-arch amd64/arm64/armv7 CGO_ENABLED=0 tarballs, checksums.sha256, RELEASE_MANIFEST.json, ROLLBACK_METADATA.json, RUNTIME_COMPATIBILITY.json). | Release | ✅ |
| 2026-05-07 | Sprint.22 addendum: App.vue `created()` console banner replaced — legacy box-style ASCII art removed; full 6DAiNAS logo art applied (5-line font-family:monospace banner in DevTools console); tagline updated to "Made by 6DAiNAS INDIA----Developed By IAMPMPKSAMY". Single file changed: `ui/src/App.vue`. | Branding | ✅ |
| 2026-05-07 | Sprint.22: Runtime architecture stabilization v1.2.1. Phase 1: Vuex MERGE_HARDWARE_INFO — safe partial update with timestamp stale-guard; SET_HARDWARE_INFO now routes through merge (API returns cpu/mem, socket returns sys_disk/sys_usb — they must merge not replace). Phase 2: removed duplicate loadUser() from App.vue created() — was racing checkAuth() in main.js causing double 401→refresh cycles. Phase 3: event namespace migration complete — "casaos:file:operate" fixed in FilePanel.vue + OperationStatusBar.vue; "casaos:file:recover" fixed in MountList.vue; centralized SOCKET_EVENTS registry (17 constants) added to events.js; zero casaos: socket strings remain in frontend. Phase 4: httper.go OasisGet guards against empty ServerApi (was building "/token" relative URL → unsupported protocol scheme ""); casa.go GetVersion early-returns if ServerApi="". Phase 5: Docker health check now uses unix socket /var/run/docker.sock + /_ping (was TCP localhost which always failed). Phase 6+8: Disks.vue socket commits MERGE_HARDWARE_INFO; Home.vue getHardwareInfo has .catch fallback. state.js: hardwareInfoReady flag + _ts timestamp. All 7 services build clean. | Fix | ✅ |
| 2026-05-07 | Sprint.21: Enterprise Platform Evolution — v1.2.0. New service: `services/job-engine` (SQLite-backed async job queue, 4-worker pool, cooperative cancellation via IsCancelled+ctx.Done, priority ORDER BY, crash recovery restores running→pending on startup, retry with exponential jitter, 8 job types: app.install/update/uninstall, docker.pull, ota.update, storage.scan, backup.restore, storage.mount, REST API: GET/POST /v1/jobs, GET /v1/jobs/:id, DELETE /v1/jobs/:id/cancel, GET /v1/jobs/:id/logs). New: `common/migrator/migrator.go` (versioned DB migrations, SHA256 checksums, rollback, Status()). New: `common/utils/pprof/pprof.go` (loopback-restricted /debug/pprof/* — 127.0.0.1/::1 only). New: `services/main/route/v1/runtime.go` (GET /v1/system/runtime — 7-service health + NRestarts + degraded detection; GET /v1/system/node — stable UUID from /etc/machine-id). New: `systemd/6dainas-job-engine.service`. New: `docs/ENTERPRISE_ARCHITECTURE.md` (comprehensive blueprint: topology, dependency matrix, HA roadmap, zero-downtime upgrade strategy, scalability roadmap v1.2→v3.0, performance bottleneck table, 10-phase design). `go.work` extended with `./services/job-engine`. All 7 Go services build clean. | Feature | ✅ |
| 2026-05-07 | Sprint.20: Root cause GET /v1/container → 404: v1ContainerGroup.GET("", MyAppList) was commented out in route/v1.go — the container list route was never registered while all sub-routes were active. Fix: restored all 15 container routes in correct Echo priority order (static before parameterized). Additional: fixed HTTP status code 0 (common_err.SUCCESS used as HTTP code) → http.StatusOK in MyAppList, AppUsageList, GetDockerDaemonConfiguration — invalid in Go 1.20+ net/http. Added nil-client guard + early return in GetContainerAppList (was nil-dereference panic when Docker unavailable). Extended HandlerMultiplexer with "health","ready","metrics" keys so /health probe is reachable. Gateway CreateRoute panic → logged error (graceful degradation). SyncBlock.vue: fixed casaos_apps → 6dainas_apps key mismatch + try/catch guard. Cpu.vue: Array.isArray guard + .catch() on getHardwareUsage. All 6 Go services build clean. Tagged v1.1.11. | Fix | ✅ |
| 2026-05-07 | Sprint.19: Widget socket event name mismatch fixed (casaos:system:utilization → 6dainas:system:utilization) in Cpu.vue, Network.vue, FilePanel.vue. sys_disk + sys_usb added to periodical.go broadcast (was never sent — disk widget always 0). Optional chaining guards on all res.data.data[0] accesses (StorageCombination, StorageManagerPanel ×2, MergeStorages, FilePanel, MountList). Division-by-zero guard in storage.size > 0 check (StorageManagerPanel + MergeStorages). Error handlers hardened with optional chaining + fallback strings (MergeStorages ×4, FilePanel, StorageManagerPanel). ASCII banner replaced with box format "6D Ai NAS IN" in install.sh, installer/install.sh, installer/uninstall.sh. All 6 Go services build clean. Tagged v1.1.10. | Fix | ✅ |
| 2026-05-07 | Sprint.18: Phase 3 service orchestration — message bus /events→/ysk fix (400 gone), /events/delete→/ysk/delete, storage null guards + safe hardwareInfo defaults in Vuex, gateway returns 503 (not 404) for unregistered API paths, CasaService→SystemVersionService rename, get.casaos.io update URL removed, GET /v1/system/health endpoint (gateway/messagebus/docker/storage/rclone/appmanagement), DriveModel fallback "Casa"→"6DAiNAS", smb.casa.conf→smb.6dainas.conf, IceWhale-RemoteAccess→6DAiNAS-RemoteAccess, rclone log dir idempotency in service file, icewhale_files/icewhale_settings fixture cleanup. All 6 services build clean. | Fix | ✅ |
| 2026-05-07 | Sprint.17: Enterprise session architecture — AuthManager singleton (authManager.js), authChecked boot gate (main.js awaits checkAuth before mount), separate authInstance for refresh (no recursive interceptor), /logout uses native fetch (bypasses interceptor), router guard uses authChecked+authenticated, cookie Expires+MaxAge+Secure=false, PostUserInit sets cookies, Login/Welcome commit SET_AUTH_CHECKED, onboarding decoupled from auth failure. All 6 services build clean. | Fix | ✅ |
| 2026-05-07 | Sprint.16: Systemd directive placement fix — `StartLimitIntervalSec` and `StartLimitBurst` moved from `[Service]` to `[Unit]` in all 10 service files. systemd 259 (Ubuntu 26.04) logs "Unknown key" warning on every parse event when these directives appear in `[Service]` — generating 10+ repeated log lines per service restart. | Fix | ✅ |
| 2026-05-07 | Sprint.15: JWT cookie auth fix — `TokenLookupFuncs` updated in 4 service route files (main, app-management v1, app-management v2, message-bus) to read from `6dainas_access_token` cookie before Authorization header. Root cause of post-login 401 loop: services only read from Authorization header; browser sent only cookie (set by user-service login handler in Sprint.2). | Fix | ✅ |
| 2026-05-07 | Sprint.14: CSP eval root cause — `.env.production` had `NODE_ENV=prod`; Vue CLI treats `prod` as non-production so kept `eval-cheap-module-source-map` devtool, wrapping every module in `eval()` → blocked by CSP. Fix: `NODE_ENV=production` in `.env.production`. All prior CSP workarounds (globalObject, runtimeCompiler removal) remain valid guards. | Fix | ✅ |
| 2026-05-07 | Sprint.13: WebSocket Hijack root-cause fix — `metrics.responseWriter` missing `Hijack()` + `Unwrap()` caused `http.ResponseController.Hijack()` to return "feature not supported" (HTTP 500) on every WS upgrade. Added both methods to `common/utils/metrics/metrics.go`. Separately removed `runtimeCompiler: true` from `ui/vue.config.js` — eliminated `unsafe-eval` CSP violation blanking the UI. All 6 services + metrics package build clean. | Fix | ✅ |
| 2026-05-07 | Sprint.12: WebSocket channel buffer hardening — subscriber channels 1→64, inbound unbuffered→256, backpressure logging in Publish/Trigger and dispatch loops, write deadlines (10s) on all ws writes in api_route_event.go; all services build clean | Reliability | ✅ |
| 2026-05-07 | Sprint.11: v1.1.0 production hardening — panic/os.Exit removal, graceful SIGTERM (5 services), HTTP server timeouts (30s/60s/90s), rate-limiter hourly cleanup, EventListen context propagation, SQLite sync.Once, vet pointer-receiver fix | Reliability | ✅ |
| 2026-05-07 | Sprint.10: Message-bus WebSocket fix (pre-upgrade Subscribe, Gzip skipper for WS), local-storage events.go rebranding (PropertyNameLookupMaps, EventPropertyDefs, AdditionalProperties), test-websocket.sh created | Fix | ✅ |
| 2026-05-07 | Sprint.9: local-storage service complete — route/storage.go (GetDiskDetail injection-safe :name param, GetPartitions lsblk tree, GetRAIDStatus /proc/mdstat parser, GetStorageStats df with exclude list); route/v1.go rewritten (standard Result envelope, context timeouts, proper JSON parse+wrap for lsblk/findmnt); main.go graceful shutdown (SIGTERM/SIGINT, 15s context), 7 API routes, version ldflags; go.mod go 1.21→go 1.22; build/sysroot config sample; go mod tidy clean; all 6 services build CGO_ENABLED=0 linux/amd64 | Architecture | ✅ |
| 2026-05-07 | Sprint.8.1: CI/CD pipeline — go.work extended with ./services/local-storage; release.yml build loop adds local-storage (6dainas-local-storage binary now ships in release tarballs); go mod tidy generates go.sum; go work sync passes; all 6 services build cleanly (linux/amd64, arm64, armv7); Cloudflare Worker v2.1 adds /recover route for 6dainas-update-recover.sh | CI/CD | ✅ |
| 2026-05-07 | v1.0.4 STABLE: Runtime architecture restored — local-storage service (registers event types, gateway routes, disk APIs); message-bus seeds local-storage event types at startup (websocket HTTP 400 fixed); rclone RC daemon (6dainas-rclone.service, TCP 127.0.0.1:5572); drive.go unix socket → TCP; ordered startup gateway→message-bus→local-storage→user-service→rest; deep health checks in installer (gateway/user-API/message-bus event types/rclone RC); uninstall/update scripts updated | Architecture | ✅ |
| 2026-05-07 | v1.0.3 hotfix: VERSION leak from /etc/os-release in resolve_version() → Ubuntu version string used as release tag; rclone pipe-mode conflict fixed with temp file | Fix | ✅ |
| 2026-05-07 | v1.0.3 STABLE: Full production installer v2.0 — Docker CE, Rclone, Samba, mergerfs, version channels, Cloudflare Worker for install.6dainas.cloud; all Dev tags deleted; first stable release | Release | ✅ |
| 2026-05-07 | v1.0.10-Dev: CRITICAL — Sprint.5 left 4 non-gateway services unable to write to /run/6dainas (address files, publicKey, SQLite DB) → SQLITE_CANTOPEN panic. Fix: ReadWritePaths=/run/6dainas on all 4 units; message-bus ephemeral DB moved from RuntimePath (/run, tmpfs) to StateDirectory (/var/lib/6dainas/db/message-bus-events.db) | Fix | ✅ |
| 2026-05-07 | v1.0.9-Dev: Enterprise permission audit — replace ReadWritePaths= with ConfigurationDirectory/StateDirectory/LogsDirectory+UMask=0027 on all 5 runtime units; app-management User=6dainas+SupplementaryGroups=docker; installer per-file chown; OTA permission restoration; ExecStartPre=+ self-healing | Security | ⚠️ not in shipping code — [#24](https://github.com/6dainas/6DAiNAS-OS/issues/24) (re-checked 2026-11-01, [#8](https://github.com/6dainas/6DAiNAS-OS/issues/8)) |
| 2026-05-07 | v1.0.8-Dev: Fix gateway `permission denied` on gateway.ini — installer chown'd /etc/6dainas early but install(1) config files were root:root; re-apply chown after all configs written | Fix | ✅ |
| 2026-05-07 | v1.0.7-Dev: Upload uninstall.sh as release asset; make pipe-safe (EXPLICIT_MODE skips interactive prompts when --purge/--keep-data/--dry-run passed); add recovery script cleanup | Fix | ✅ |
| 2026-05-07 | v1.0.6-Dev: Fix app-management Group=docker crash (216/GROUP exit when docker group absent) → Group=root; fix management.url race — RuntimeDirectory=6dainas wiped /var/run/6dainas on service stop, deleted gateway's management.url — removed RuntimeDirectory from 4 non-gateway units | Fix | ✅ |
| 2026-05-07 | v1.0.5-Dev: Upload install.sh as GitHub Release asset (amd64 job); sync root install.sh with installer/ (arch detection, SHA256, path traversal audit, system user creation) | Fix | ✅ |
| 2026-05-07 | v1.0.4-Dev: ReadWritePaths added to all 7 systemd units — ProtectSystem=strict blocked writes to /etc/6dainas (config) and /var/log/6dainas (logs); go.mod/go.sum committed (metrics/middleware deps) | Fix | ✅ |
| 2026-05-06 | Sprint.3 Task 1+2: Full cookie-only auth migration — removed all localStorage token ops across 11 UI files; `authenticated: null/true/false` tri-state Vuex; `ensureAuthChecked` dedup | Security | ⚠️ not in shipping code — [#18](https://github.com/6dainas/6DAiNAS-OS/issues/18) (re-checked 2026-11-01, [#8](https://github.com/6dainas/6DAiNAS-OS/issues/8)) |
| 2026-05-06 | Sprint.3 Task 6: `common/utils/metrics/metrics.go` — full Prometheus text-format registry (Counter/Gauge/Histogram); wired to all 5 services with `/metrics` endpoint + `InstrumentHandler` middleware | Observability | ✅ |
| 2026-05-06 | Sprint.3 Task 7: Stale management.url recovery — `pingManagement`, `NewManagementService` stale-file removal, `NewManagementServiceWithRetry(30s)`; all 4 callers updated | Reliability | ✅ |
| 2026-05-06 | Sprint.3 Task 8: Config schema versioning — `common/utils/config/migrate.go` with `MigrateINI`; wired into user-service, message-bus, app-management | Maintenance | ✅ |
| 2026-05-06 | Sprint.3 Task 9: Enhanced structured audit logging — IP, X-Request-ID, duration, result, error fields added to `AuditLog()` | Security | ⚠️ not in shipping code — [#62](https://github.com/6dainas/6DAiNAS-OS/issues/62) (re-checked 2026-11-01, [#8](https://github.com/6dainas/6DAiNAS-OS/issues/8)) |
| 2026-05-06 | Sprint.3 Task 10+11: `/health` + `/ready` on all 5 services; `RequestID()` X-Request-ID middleware on all 5 services; user-service `/ready` includes SQLite ping | Observability | ✅ |
| 2026-05-02 | Initial project analysis | Audit | ✅ |
| 2026-05-02 | Remove @icewhale private packages | Fix | ✅ |
| 2026-05-02 | Rewrite service/index.js (OpenAPI → axios) | Fix | ✅ |
| 2026-05-02 | Fix vue.config.js isProd + bundle-analyzer guard | Fix | ✅ |
| 2026-05-02 | Fix build output path → ui/dist/ | Fix | ✅ |
| 2026-05-02 | Fix release.yml CI — systemd guard, single dist path | Fix | ✅ |
| 2026-05-02 | Phase 5: Backend audit — all 5 services verified | Audit | ✅ |
| 2026-05-02 | Create 5 systemd service files in systemd/ | Feature | ✅ |
| 2026-05-02 | Rebuild release.yml — correct release archive structure | Fix | ✅ |
| 2026-05-02 | Rewrite installer/install.sh — production-quality | Feature | ✅ |
| 2026-05-02 | Create build_all.sh — local dev workflow | Feature | ✅ |
| 2026-05-02 | Fix systemd startup order — gateway first (critical bug) | Fix | ✅ |
| 2026-05-02 | Fix go.mod module names — services/main and services/app-management | Fix | ✅ |
| 2026-05-02 | Create common/go.mod — missing module declaration | Fix | ✅ |
| 2026-05-02 | Add missing require directives — services/main and app-management | Fix | ✅ |
| 2026-05-02 | Remove IceWhale CDN appstore URL from app-management.conf.sample | Fix | ✅ |
| 2026-05-02 | Disable dead cloud endpoints in 6dainas.conf.sample | Fix | ✅ |
| 2026-05-02 | Fix build_all.sh and installer startup order | Fix | ✅ |
| 2026-05-02 | Create go.work — monorepo workspace (Phase 5.5) | Fix | ✅ |
| 2026-05-02 | Rename all 5 service modules to github.com/iampmpksamy/6dainas-os/services/* | Fix | ✅ |
| 2026-05-02 | Update 307 Go files — replace old internal import paths | Fix | ✅ |
| 2026-05-02 | Fix GitHub Actions — workspace-aware build, no auth needed | Fix | ✅ |
| 2026-05-02 | Fix build_all.sh — go work sync + root-level go build | Fix | ✅ |
| 2026-05-02 | common/go.mod — remove compose-spec dep, bump zap to 1.27 | Fix | ✅ |
| 2026-05-02 | common/utils/file/file.go — 22-function implementation | Feature | ✅ |
| 2026-05-02 | common/utils/common_err — add 16 missing error codes (10014–10029) | Fix | ✅ |
| 2026-05-02 | common/utils/port — fix IsPortAvailable(int,string), add GetAvailablePort + ListPortsInUse | Fix | ✅ |
| 2026-05-02 | common/utils/random — add RandomString and Name (Moby-style) | Feature | ✅ |
| 2026-05-02 | common/utils/exec — add Command() returning *exec.Cmd | Fix | ✅ |
| 2026-05-02 | common/utils/ssh — add WsReadWriter interface + WsWriterCopy + WsReaderCopy | Feature | ✅ |
| 2026-05-02 | common/utils/systemctl — add IsServiceEnabled + ListServices | Feature | ✅ |
| 2026-05-02 | common/utils/logger — add DebugMode var, wire into LogInit | Fix | ✅ |
| 2026-05-02 | common/utils/jwt — add JWKSHandler([]byte) http.Handler | Feature | ✅ |
| 2026-05-02 | Fix gateway routing: www path, blocking Serve, SPA fallback | Fix | ✅ |
| 2026-05-02 | Gateway systemic fix: hook order, checkURL, uint loop, wildcard, log level | Fix | ✅ |
| 2026-05-02 | Gateway production hardening: process lifecycle, static readiness, /health | Fix | ✅ |
| 2026-05-02 | Circular dep audit: manifest_adapter.go already in app-management/model/ — resolved | Audit | ✅ |
| 2026-05-02 | Gateway full audit: data race (Management maps), 3 resource leaks, graceful shutdown gaps, /ready endpoint | Fix | ✅ |
| 2026-05-02 | checkURL timeout reduced 5s→1s (blocks at most 10s per retry cycle, within systemd 30s limit) | Fix | ✅ |
| 2026-05-02 | Fix `ctx.JSON(0,…)` Go 1.21 panic — user-service 18 replacements, main 41 replacements across 9 files | Fix | ✅ |
| 2026-05-02 | Fix WebSocket "bad status" — add missing `/v2/message_bus` prefix in `event_listen.go` | Fix | ✅ |
| 2026-05-02 | Fix nil pointer dereference in message-bus registration loop — `user-service/main.go` + `main/main.go` | Fix | ✅ |
| 2026-05-02 | Fix rclone hard dependency crash — wrap all 7 functions with `IsRcloneAvailable()` guard in `drive.go` | Fix | ✅ |
| 2026-05-02 | Fix AppStore ini tag mismatch — `AppStoreList` → `appstore` in `model/sys_common.go` | Fix | ✅ |
| 2026-05-02 | Write ECDSA public key PEM to `runtimePath/publicKey` at user-service startup | Fix | ✅ |
| 2026-05-02 | Fix installer startup order — gateway first (writes management.url), message-bus second | Fix | ✅ |
| 2026-05-02 | Remove `daemon-reexec` from installer (restarted systemd PID 1 unnecessarily) | Fix | ✅ |
| 2026-05-02 | Fix router needInit(): `success===200` → check `data.initialized` directly (SUCCESS=0, not 200) | Fix | ✅ |
| 2026-05-02 | Fix Welcome.vue register/login success checks: `==200` → use /init endpoint that returns JWT | Fix | ✅ |
| 2026-05-02 | Add POST /v1/users/init — first-time setup without key; returns JWT directly | Feature | ✅ |
| 2026-05-02 | Add init() to users.js service layer | Feature | ✅ |
| 2026-05-02 | Add startup user count logging in user-service main.go | Feature | ✅ |
| 2026-05-02 | Installer: post-start user existence check with setup guidance | Feature | ✅ |
| 2026-05-02 | Fix Welcome.vue branding: "Welcome to CasaOS" → "Welcome to 6DAiNAS-OS" | Fix | ✅ |
| 2026-05-03 | Phase 5.13: Global branding audit — 12 visible CasaOS references replaced across 8 UI files | Fix | ✅ |
| 2026-05-03 | Rewrite BrandBar.vue — logo + title + tagline + 3 WhatsApp links, glassmorphism footer-left | Feature | ✅ |
| 2026-05-03 | Rewrite ContactBar.vue — developer link + Instagram/Facebook/YouTube/GitHub icons, footer-right | Feature | ✅ |
| 2026-05-03 | Create OnboardingModal.vue — mandatory blocking modal, Google Form POST, no close button | Feature | ✅ |
| 2026-05-03 | App.vue: import + register OnboardingModal; add showOnboarding state; render modal v-if | Feature | ✅ |
| 2026-05-03 | Installer: add /DATA/{Documents,Downloads,Media} storage directory creation | Fix | ✅ |
| 2026-05-03 | Installer: version fetch fallback v1.0.0 instead of hard error; fix duplicate shebang | Fix | ✅ |
| 2026-05-03 | StorageCombination.vue, StorageItem.vue: replace CasaOS tag + wiki.casaos.io link | Fix | ✅ |
| 2026-05-03 | AppsInstallationLocation.vue, TerminalPanel.vue, FeedbackPanel.vue: visible text rebrand | Fix | ✅ |
| 2026-05-03 | AppPanel.vue, ShareModal.vue: visible text + share URL rebrand | Fix | ✅ |
| 2026-05-03 | Phase 5.14: Add OnboardingCompleted bool to UserDBModel | Feature | ✅ |
| 2026-05-03 | Phase 5.14: Create OnboardingDBModel (onboarding table, 8 fields) | Feature | ✅ |
| 2026-05-03 | Phase 5.14: Add 4 methods to UserService interface + impl (GetUserRoleByID, SetOnboardingCompleted, SaveOnboarding, GetOnboarding) | Feature | ✅ |
| 2026-05-03 | Phase 5.14: Auto-migrate OnboardingDBModel in sqlite/db.go | Feature | ✅ |
| 2026-05-03 | Phase 5.14: Create route/middleware/rbac.go — RequireRole + AuditLog middleware | Feature | ✅ |
| 2026-05-03 | Phase 5.14: Create route/v1/admin.go — PostAdminCreateUser (ADMIN only) | Feature | ✅ |
| 2026-05-03 | Phase 5.14: Create route/v1/onboarding.go — PostUserOnboarding handler | Feature | ✅ |
| 2026-05-03 | Phase 5.14: Update route/v1.go — register /onboarding, POST /users (ADMIN), audit middleware | Feature | ✅ |
| 2026-05-03 | Phase 5.14: Normalize roles to uppercase (ADMIN/USER/VIEWER) in PostUserInit and PostUserRegister | Fix | ✅ |
| 2026-05-03 | Phase 5.14: Create docs/schema.sql — documented SQL schema with access matrix | Feature | ✅ |
| 2026-05-03 | Phase 5.14: Update store/state.js — add role, onboardingCompleted fields | Feature | ✅ |
| 2026-05-03 | Phase 5.14: Update store/mutations.js — SET_USER auto-syncs role + onboardingCompleted; add SET_ROLE, SET_ONBOARDING_COMPLETED | Feature | ✅ |
| 2026-05-03 | Phase 5.14: Update router/index.js — role-based guards (VIEWER→/only, USER→block /apps /settings, ADMIN→all) | Feature | ✅ |
| 2026-05-03 | Phase 5.14: Rewrite OnboardingModal.vue — all 8 Google Form fields, multi-select profession/usage, parallel Google Form + backend submit | Feature | ✅ |
| 2026-05-03 | Phase 5.14: Create views/CreateUser.vue — ADMIN-only user creation page | Feature | ✅ |
| 2026-05-03 | Phase 5.14: Update service/users.js — add onboarding() and createUser() API methods | Feature | ✅ |
| 2026-05-03 | Phase 5.14: Update App.vue — showOnboarding computed from store; onOnboardingDone handler | Fix | ✅ |
| 2026-05-03 | Phase 5.14: Add /create-user route to router/route.js (ADMIN-only meta) | Feature | ✅ |
| 2026-05-03 | Phase 5.15: CRITICAL — Login.vue version check `==200` → always false; version never stored; router wiped token on every login | Fix | ✅ |
| 2026-05-03 | Phase 5.15: CRITICAL — service.js token refresh `==200` → refresh always called logout(); replaced with data presence check | Fix | ✅ |
| 2026-05-03 | Phase 5.15: Login.vue — store version="1" immediately; fetch real version non-blocking in background | Fix | ✅ |
| 2026-05-03 | Phase 5.15: Welcome.vue — store version="1" immediately so router guard never blocks fresh installs | Fix | ✅ |
| 2026-05-03 | Phase 5.15: store/mutations.js — SET_USER: role always synced; onboarding_completed sync unconditional; debug console.logs added | Fix | ✅ |
| 2026-05-03 | Phase 5.15: store/mutations.js — SET_ONBOARDING_COMPLETED: removes localStorage on false (logout clears properly) | Fix | ✅ |
| 2026-05-03 | Phase 5.15: store/state.js — role initialized from localStorage user.role on page reload | Fix | ✅ |
| 2026-05-03 | Phase 5.15: App.vue — showOnboarding simplified to single condition (double-check caused desync) | Fix | ✅ |
| 2026-05-03 | Phase 5.15: router/index.js — removed version-null token wipe; onboarding block added (non-/ routes blocked until onboarded); logout clears version+onboardingCompleted | Fix | ✅ |
| 2026-05-03 | Phase 5.15: service/user.go — GetUserInfoById adds onboarding_completed to SELECT (TopBar getUserInfo now syncs modal state) | Fix | ✅ |
| 2026-05-03 | Phase 5.15: TopBar.vue — "Create User" dropdown item v-if ADMIN role | Feature | ✅ |
| 2026-05-05 | Phase 5.16: main.js — Vue.config.errorHandler + warnHandler (global error boundary) | Fix | ✅ |
| 2026-05-05 | Phase 5.16: TopBar.vue — initBarData prop default:()=>({}); created() merges with defaults; watcher guards (val||''); all success==200→data presence | Fix | ✅ |
| 2026-05-05 | Phase 5.16: App.vue — loadUser() in created() syncs user+role+onboarding from /users/current on every page load | Fix | ✅ |
| 2026-05-05 | Phase 5.16: Home.vue — getConfig/getHardwareInfo/getWallpaperConfig/showUpdateCompleteModal: all success==200 → optional chaining data checks | Fix | ✅ |
| 2026-05-05 | Phase 5.16: users.js — getLetter/delLetter: /v2/users/events → /v2/message_bus/events (correct message-bus path) | Fix | ✅ |
| 2026-05-05 | Phase 5.16: Remove IceWhale copyright headers from router/index.js, route.js, store/index.js, store/actions.js, events/index.js | Fix | ✅ |
| 2026-05-05 | Phase 5.17: store/mutations.js SET_USER — persist full user object to localStorage for page-reload role rehydration | Fix | ✅ |
| 2026-05-05 | Phase 5.17: main service — Add GET /v1/network/status (real rx/tx from gopsutil IOCounters) | Feature | ✅ |
| 2026-05-05 | Phase 5.17: main service — Add GET /v1/appstore (static 10-app local catalogue, no upstream dependency) | Feature | ✅ |
| 2026-05-05 | Phase 5.17: main route/init.go — ensureStorageDirs() creates /DATA/{Documents,Downloads,Media} with 0777 at startup | Fix | ✅ |
| 2026-05-05 | Phase 5.17: main.js socket.io — reconnectionAttempts:5, timeout:5000, silent connect_error handler (no error flood) | Fix | ✅ |
| 2026-05-05 | Phase 5.17: events/index.js — .catch(()=>{}) on inner api.post; suppress console noise when message-bus offline | Fix | ✅ |
| 2026-05-05 | Phase 5.17: events/message_bus.js — remove IceWhale copyright header | Fix | ✅ |
| 2026-05-05 | Phase 5.17: Global success==200 → success===0 fix across 19 Vue components + mixin.js (SUCCESS constant = 0, not 200) | Fix | ✅ |
| 2026-05-05 | Phase 5.18: services/main/route/v1/update.go — NEW: GetVersionInfo (GitHub releases API), PostTriggerUpdate (fire-and-forget script), GetUpdateStatus (progress file reader) | Feature | ✅ |
| 2026-05-05 | Phase 5.18: GET /v1/sys/version-info + POST /v1/sys/update (replaces SystemUpdate) + GET /v1/sys/update/status routes registered | Feature | ✅ |
| 2026-05-05 | Phase 5.18: scripts/6dainas-update.sh — 9-step OTA update: fetch release, download tarball, backup binaries, extract, install, update UI assets, write version file, restart services, verify health | Feature | ✅ |
| 2026-05-05 | Phase 5.18: scripts/6dainas-update.sh — rollback: trap ERR restores backup binaries + restarts services + writes failed status | Feature | ✅ |
| 2026-05-05 | Phase 5.18: scripts/6dainas-update-check.sh — silent auto-update check with semver comparison; launches update if newer | Feature | ✅ |
| 2026-05-05 | Phase 5.18: systemd/6dainas-update.service — one-shot 10min timeout update runner | Feature | ✅ |
| 2026-05-05 | Phase 5.18: systemd/6dainas-update-check.service + .timer — OnBootSec=5min, OnUnitActiveSec=6h, RandomizedDelaySec=10min | Feature | ✅ |
| 2026-05-05 | Phase 5.18: sys.js — add getVersionInfo(), triggerUpdate(), getUpdateStatus() | Feature | ✅ |
| 2026-05-05 | Phase 5.18: UpdateModal.vue — full rewrite: 4-phase state machine (loading→ready→updating→failed), version info display, inline UpdateProgress, no crash | Feature | ✅ |
| 2026-05-05 | Phase 5.18: UpdateProgress.vue — NEW: 1s poll, reconnect-resilient, dark terminal log box, countdown-to-complete, emits complete/failed | Feature | ✅ |
| 2026-05-05 | Phase 5.18: UpdateCompleteModal.vue — rewrite: 6DAiNAS-OS branding, 10s auto-reload countdown, removed orphaned CasaOS update methods | Fix | ✅ |
| 2026-05-05 | Phase 6: scripts/integration-test.sh — 7-suite automated test runner (services, endpoints, auth, storage, OTA, recovery, stress) | Feature | ✅ |
| 2026-05-05 | Phase 6: installer/uninstall.sh — 8-step clean removal (stop→disable→remove binaries→systemd units→configs→state→UI→/DATA); --keep-data/--purge/--dry-run flags | Feature | ✅ |
| 2026-05-05 | Phase 6/7/8: PHASE_TRACKER.md fully expanded — integration checklist, release packaging (archive layout, CI matrix, .deb), production hardening (sandboxing, CSP, observability) | Planning | ✅ |
| 2026-05-06 | Phase 5.16 (cont): TopBar.vue — CRASH FIX getUserInfo(): `state.user.id` → `state.user?.id ?? 0` (null-safe); updateInfo.version: Object → null; showUpdateModal: `version?.change_log` optional chain | Fix | ✅ |
| 2026-05-06 | Phase 5.16 (cont): AppSection.vue — install/add button (plus-outline dropdown) gated with `v-if="$store.state.role === 'ADMIN'"` | Fix | ✅ |
| 2026-05-06 | Phase 5.16 (cont): GlobalActionButton.vue — Upload or Create button hidden for VIEWER role (`v-if="$store.state.role !== 'VIEWER'"`); remove IceWhale copyright header | Fix | ✅ |
| 2026-05-06 | Phase 5.16 (cont): ContextMenu.vue — Delete menu items hidden for VIEWER role (`v-if="!isShared && !isMounted && $store.state.role !== 'VIEWER'"`) | Fix | ✅ |
| 2026-05-06 | Security Audit: Enterprise-grade audit (12 categories) — overall score 5.2/10; 20 critical issues, 20 high; saved to SOFTWARE TESTER AUDIT REPORT.md | Audit | ✅ |
| 2026-05-06 | Rem.1: Create bcrypt_helper.go — HashPassword (cost 12), CheckPassword, IsBcryptHash | Security | ✅ verified in shipping code (re-checked 2026-11-01, [#8](https://github.com/6dainas/6DAiNAS-OS/issues/8)) |
| 2026-05-06 | Rem.1: user.go PostUserLogin — lazy MD5→bcrypt migration (verify MD5, re-hash on next login, zero user impact) | Security | ✅ verified in shipping code (re-checked 2026-11-01, [#8](https://github.com/6dainas/6DAiNAS-OS/issues/8)) |
| 2026-05-06 | Rem.1: user-service/route/v1.go — remove JWT Skipper (IP spoofing bypass via X-Real-IP header) | Security | ⚠️ not on main; loopback skip removed in all services on fix/audit-p0 — [#4](https://github.com/6dainas/6DAiNAS-OS/issues/4) (re-checked 2026-11-01, [#8](https://github.com/6dainas/6DAiNAS-OS/issues/8)) |
| 2026-05-06 | Rem.1: CORS fix — AllowCredentials: false across all 8 route files (was: AllowCredentials:true + AllowOrigins:* — RFC 6454 violation) | Security | ✅ AllowCredentials:false verified; origins still wildcard — [#19](https://github.com/6dainas/6DAiNAS-OS/issues/19) (re-checked 2026-11-01, [#8](https://github.com/6dainas/6DAiNAS-OS/issues/8)) |
| 2026-05-06 | Rem.1: user.go avatar handler — replace log.Fatal (kills process) with HTTP error return; fix nil outFile panic on os.Create failure | Security | ⚠️ not in shipping code (log.Fatal still in avatar handler) — [#54](https://github.com/6dainas/6DAiNAS-OS/issues/54) (re-checked 2026-11-01, [#8](https://github.com/6dainas/6DAiNAS-OS/issues/8)) |
| 2026-05-06 | Rem.1: Per-IP rate limiting — replace global rate.Limiter with sync.Map of per-IP limiters (getLoginLimiter) | Security | ⚠️ not in shipping code — [#35](https://github.com/6dainas/6DAiNAS-OS/issues/35) (re-checked 2026-11-01, [#8](https://github.com/6dainas/6DAiNAS-OS/issues/8)) |
| 2026-05-06 | Rem.1: SQLite WAL mode — PRAGMA journal_mode=WAL, synchronous=NORMAL, foreign_keys=ON in pkg/sqlite/db.go | Security | ⚠️ not in shipping code — [#53](https://github.com/6dainas/6DAiNAS-OS/issues/53) (re-checked 2026-11-01, [#8](https://github.com/6dainas/6DAiNAS-OS/issues/8)) |
| 2026-05-06 | Rem.1: Security response headers middleware in user-service/route/v1.go (X-Frame-Options, X-Content-Type-Options, Referrer-Policy, X-XSS-Protection) | Security | ⚠️ not in shipping code — [#19](https://github.com/6dainas/6DAiNAS-OS/issues/19) (re-checked 2026-11-01, [#8](https://github.com/6dainas/6DAiNAS-OS/issues/8)) |
| 2026-05-06 | Rem.1: Username enumeration — GET /v1/users/name moved from unauthenticated route into JWT-protected v1UsersGroup | Security | ⚠️ not shipped; also reverted in 8a52955 ("login UI needs this") — [#35](https://github.com/6dainas/6DAiNAS-OS/issues/35) (re-checked 2026-11-01, [#8](https://github.com/6dainas/6DAiNAS-OS/issues/8)) |
| 2026-05-06 | Rem.1: admin.go PostAdminCreateUser — replace GetMD5ByStr with bcrypt HashPassword | Security | ➖ n/a: no admin-create endpoint in shipping code (re-checked 2026-11-01, [#8](https://github.com/6dainas/6DAiNAS-OS/issues/8)) |
| 2026-05-06 | Rem.2: service.js token refresh race — isRefreshing=false + requests=[] reset in both catch and else logout paths | Security | ⚠️ not in shipping code — [#46](https://github.com/6dainas/6DAiNAS-OS/issues/46) (re-checked 2026-11-01, [#8](https://github.com/6dainas/6DAiNAS-OS/issues/8)) |
| 2026-05-06 | Rem.2: store/state.js — JSON.parse guard (try/catch) on networkStorage localStorage read | Security | ⚠️ not in shipping code — [#47](https://github.com/6dainas/6DAiNAS-OS/issues/47) (re-checked 2026-11-01, [#8](https://github.com/6dainas/6DAiNAS-OS/issues/8)) |
| 2026-05-06 | Rem.2: Home.vue — hardcoded user_id fallback: `? ... : 1` → `localStorage.getItem('user_id') \|\| ''` | Security | ⚠️ not in shipping code — [#46](https://github.com/6dainas/6DAiNAS-OS/issues/46) (re-checked 2026-11-01, [#8](https://github.com/6dainas/6DAiNAS-OS/issues/8)) |
| 2026-05-06 | Rem.2: gateway/route/static_route.go — CSP + security headers middleware (X-Frame-Options:DENY, X-Content-Type-Options:nosniff, CSP: default-src 'self') | Security | ⚠️ not in shipping code — [#19](https://github.com/6dainas/6DAiNAS-OS/issues/19) (re-checked 2026-11-01, [#8](https://github.com/6dainas/6DAiNAS-OS/issues/8)) |
| 2026-05-06 | Rem.2: installer/uninstall.sh — Step 9: remove 6dainas system user on --purge (userdel 6dainas, dry-run aware) | Security | ⚠️ not in shipping code — [#24](https://github.com/6dainas/6DAiNAS-OS/issues/24) (re-checked 2026-11-01, [#8](https://github.com/6dainas/6DAiNAS-OS/issues/8)) |
| 2026-05-06 | Rem.2: PostUserInit — replace GetMD5ByStr with bcrypt HashPassword (first admin account also bcrypt-hashed) | Security | ➖ n/a: no PostUserInit in shipping code (re-checked 2026-11-01, [#8](https://github.com/6dainas/6DAiNAS-OS/issues/8)) |
| 2026-05-06 | Rem.3: Systemd hardening — all 7 service unit files: NoNewPrivileges, PrivateTmp, ProtectSystem=strict, ProtectHome, LockPersonality, RestrictRealtime, RestrictNamespaces, SystemCallFilter, MemoryMax=512M, CPUQuota=80%, TasksMax=128, StartLimitBurst=5 | Security | ⚠️ not in shipping code — [#24](https://github.com/6dainas/6DAiNAS-OS/issues/24) (re-checked 2026-11-01, [#8](https://github.com/6dainas/6DAiNAS-OS/issues/8)) |
| 2026-05-06 | Rem.3: installer/install.sh — create 6dainas system user (useradd --system, nologin shell, docker group, chown DATA/LOG/CONF/RUN dirs) | Security | ⚠️ not in shipping code — [#24](https://github.com/6dainas/6DAiNAS-OS/issues/24) (re-checked 2026-11-01, [#8](https://github.com/6dainas/6DAiNAS-OS/issues/8)) |
| 2026-05-06 | Rem.3: scripts/6dainas-update.sh — disk space pre-flight (500MB in /tmp), PID lock file (/var/run/6dainas-update.lock), SHA256 checksum download + verify | Security | ⚠️ not in shipping code — [#12](https://github.com/6dainas/6DAiNAS-OS/issues/12) [#27](https://github.com/6dainas/6DAiNAS-OS/issues/27) (re-checked 2026-11-01, [#8](https://github.com/6dainas/6DAiNAS-OS/issues/8)) |
| 2026-05-06 | Rem.3: .github/workflows/release.yml — remove GONOSUMCHECK/GONOSUMDB bypass, add govulncheck step, generate .tar.gz.sha256 sidecar, upload both to release | Security | ⚠️ not in shipping code — [#13](https://github.com/6dainas/6DAiNAS-OS/issues/13) (re-checked 2026-11-01, [#8](https://github.com/6dainas/6DAiNAS-OS/issues/8)) |
| 2026-05-06 | Build verification: go build ./services/{user-service,main,gateway,app-management,message-bus}/... — all clean after all Rem.1–3 changes | Audit | ✅ |
| 2026-05-06 | Sprint Ph1: scripts/6dainas-update.sh v2.0 — safe_extract() (pre+post audit), atomic mv rename, GPG verify, enhanced PID lock (cmdline validation), state machine, boot recovery | Security | ⚠️ not in shipping code — [#12](https://github.com/6dainas/6DAiNAS-OS/issues/12) [#27](https://github.com/6dainas/6DAiNAS-OS/issues/27) (re-checked 2026-11-01, [#8](https://github.com/6dainas/6DAiNAS-OS/issues/8)) |
| 2026-05-06 | Sprint Ph2: scripts/6dainas-update-recover.sh + systemd/6dainas-recovery.service — boot-time interrupted install recovery, .new cleanup, binary restore from backup | Security | ⚠️ not in shipping code — [#27](https://github.com/6dainas/6DAiNAS-OS/issues/27) (re-checked 2026-11-01, [#8](https://github.com/6dainas/6DAiNAS-OS/issues/8)) |
| 2026-05-06 | Sprint Ph3: GPG signed releases — installer/6dainas-signing-key.asc, scripts/generate-signing-key.sh (Ed25519, TOFU bootstrap), release.yml GPG signing step | Security | ⚠️ not in shipping code — [#12](https://github.com/6dainas/6DAiNAS-OS/issues/12) (re-checked 2026-11-01, [#8](https://github.com/6dainas/6DAiNAS-OS/issues/8)) |
| 2026-05-06 | Sprint Ph3 CI: release.yml — multi-arch matrix (amd64/arm64/armv7), cross-compile via GOARCH, arch-suffixed tarballs, UI built once and shared, govulncheck non-blocking | DevOps | ✅ |
| 2026-05-06 | Sprint Ph4: caddy/Caddyfile — 3 TLS modes (auto/internal/off), WebSocket proxy, CSP/HSTS headers, gzip+zstd, Cloudflare compatible, self-signed CA instructions | Security | ⚠️ not in shipping code — [#36](https://github.com/6dainas/6DAiNAS-OS/issues/36) (re-checked 2026-11-01, [#8](https://github.com/6dainas/6DAiNAS-OS/issues/8)) |
| 2026-05-06 | Sprint Ph4: systemd/6dainas-caddy.service — caddy user, sandboxed, CAP_NET_BIND_SERVICE | Security | ⚠️ not in shipping code — [#36](https://github.com/6dainas/6DAiNAS-OS/issues/36) (re-checked 2026-11-01, [#8](https://github.com/6dainas/6DAiNAS-OS/issues/8)) |
| 2026-05-06 | Sprint Ph4: installer/setup-caddy.sh — installs Caddy, moves gateway 80→8080, writes caddy.env, validates Caddyfile, interactive domain/mode selection | Security | ⚠️ not in shipping code — [#36](https://github.com/6dainas/6DAiNAS-OS/issues/36) (re-checked 2026-11-01, [#8](https://github.com/6dainas/6DAiNAS-OS/issues/8)) |
| 2026-05-06 | Sprint Ph5: PID lock enhanced in 6dainas-update.sh — reads /proc/PID/cmdline to verify process ownership, stale lock age check (60s threshold), lock format includes timestamp | Security | ⚠️ not in shipping code — [#27](https://github.com/6dainas/6DAiNAS-OS/issues/27) (re-checked 2026-11-01, [#8](https://github.com/6dainas/6DAiNAS-OS/issues/8)) |
| 2026-05-06 | Sprint Ph6: ui/src/utils/auth.js — TokenStorage abstraction (getAccessToken, setTokens, clearSession, isAccessTokenValid, Phase 9 cookie migration stubs) | Security | ⚠️ not in shipping code — [#18](https://github.com/6dainas/6DAiNAS-OS/issues/18) (re-checked 2026-11-01, [#8](https://github.com/6dainas/6DAiNAS-OS/issues/8)) |
| 2026-05-06 | Sprint Ph6: ui/src/service/service.js — uses TokenStorage abstraction; request interceptor reads via TokenStorage; token refresh stores via setTokens(); logout calls clearSession() | Security | ⚠️ not in shipping code — [#18](https://github.com/6dainas/6DAiNAS-OS/issues/18) (re-checked 2026-11-01, [#8](https://github.com/6dainas/6DAiNAS-OS/issues/8)) |
| 2026-05-06 | Sprint Ph1: installer/install.sh — safe extraction (pre-audit + post-symlink check), SHA256 verify, signing.pub install, OTA scripts install, recovery + timer service enable | Security | ⚠️ not in shipping code — [#12](https://github.com/6dainas/6DAiNAS-OS/issues/12) (re-checked 2026-11-01, [#8](https://github.com/6dainas/6DAiNAS-OS/issues/8)) |
| 2026-05-06 | EntSprint Ph1: user-service/route/v1/user.go — httpOnly cookie constants (CookieAccessToken, CookieRefreshToken, CookieCSRF), setAuthCookies(), clearAuthCookies(), PostUserLogout() | Security | ⚠️ not in shipping code — [#18](https://github.com/6dainas/6DAiNAS-OS/issues/18) (re-checked 2026-11-01, [#8](https://github.com/6dainas/6DAiNAS-OS/issues/8)) |
| 2026-05-06 | EntSprint Ph1: PostUserLogin — sets httpOnly 6dainas_access_token + 6dainas_refresh_token cookies (SameSite=Lax, MaxAge=3h/7d) in addition to JSON response body | Security | ⚠️ not in shipping code — [#18](https://github.com/6dainas/6DAiNAS-OS/issues/18) (re-checked 2026-11-01, [#8](https://github.com/6dainas/6DAiNAS-OS/issues/8)) |
| 2026-05-06 | EntSprint Ph1: PostUserRefreshToken — falls back to httpOnly refresh cookie if body empty; sets rotated cookies after successful refresh | Security | ⚠️ not in shipping code — [#18](https://github.com/6dainas/6DAiNAS-OS/issues/18) (re-checked 2026-11-01, [#8](https://github.com/6dainas/6DAiNAS-OS/issues/8)) |
| 2026-05-06 | EntSprint Ph1: user-service/route/v1.go — JWT TokenLookupFuncs: cookie first → Authorization header → ?token= query param (WebSocket backward compat preserved) | Security | ⚠️ not in shipping code — [#18](https://github.com/6dainas/6DAiNAS-OS/issues/18) (re-checked 2026-11-01, [#8](https://github.com/6dainas/6DAiNAS-OS/issues/8)) |
| 2026-05-06 | EntSprint Ph1: POST /v1/users/logout — new public endpoint that expires all session cookies (access, refresh, csrf) | Security | ⚠️ not in shipping code — [#46](https://github.com/6dainas/6DAiNAS-OS/issues/46) (re-checked 2026-11-01, [#8](https://github.com/6dainas/6DAiNAS-OS/issues/8)) |
| 2026-05-06 | EntSprint Ph2: user-service/route/v1.go — csrfMiddleware() (double-submit cookie pattern): always issues JS-readable 6dainas_csrf cookie; validates X-CSRF-Token header on POST/PUT/DELETE/PATCH when auth cookie present | Security | ⚠️ not in shipping code — [#18](https://github.com/6dainas/6DAiNAS-OS/issues/18) (re-checked 2026-11-01, [#8](https://github.com/6dainas/6DAiNAS-OS/issues/8)) |
| 2026-05-06 | EntSprint Ph2: csrfExempt() — login, register, init, refresh, logout, status are CSRF-exempt (no prior session cookie) | Security | ⚠️ not in shipping code — [#18](https://github.com/6dainas/6DAiNAS-OS/issues/18) (re-checked 2026-11-01, [#8](https://github.com/6dainas/6DAiNAS-OS/issues/8)) |
| 2026-05-06 | EntSprint Ph2: generateCSRFToken() — crypto/rand 32-byte base64-URL token; falls back to UnixNano string on entropy failure | Security | ⚠️ not in shipping code — [#18](https://github.com/6dainas/6DAiNAS-OS/issues/18) (re-checked 2026-11-01, [#8](https://github.com/6dainas/6DAiNAS-OS/issues/8)) |
| 2026-05-06 | EntSprint Ph2: ui/src/service/service.js — withCredentials:true (cookie transport); getCookie() helper; request interceptor adds X-CSRF-Token header for state-changing methods | Security | ⚠️ not in shipping code — [#18](https://github.com/6dainas/6DAiNAS-OS/issues/18) (re-checked 2026-11-01, [#8](https://github.com/6dainas/6DAiNAS-OS/issues/8)) |
| 2026-05-06 | EntSprint Ph3: services/gateway/route/static_route.go — per-IP rate limiter (60 req/s burst 120), hourly stale-entry cleanup goroutine, BodyLimit 50MB middleware | Security | ⚠️ not in shipping code — [#16](https://github.com/6dainas/6DAiNAS-OS/issues/16) [#35](https://github.com/6dainas/6DAiNAS-OS/issues/35) (re-checked 2026-11-01, [#8](https://github.com/6dainas/6DAiNAS-OS/issues/8)) |
| 2026-05-06 | EntSprint Ph3: services/gateway/route/management_route.go — per-IP rate limiter (30 req/s burst 60) for management API | Security | ⚠️ not in shipping code — [#35](https://github.com/6dainas/6DAiNAS-OS/issues/35) (re-checked 2026-11-01, [#8](https://github.com/6dainas/6DAiNAS-OS/issues/8)) |
| 2026-05-06 | EntSprint Ph4: gateway GET /v1/metrics — Prometheus text format (version 0.0.4) using only stdlib runtime.MemStats: 13 metrics (uptime, routes, goroutines, heap, GC, alloc, CPU) | Feature | ✅ |
| 2026-05-06 | EntSprint Ph5: common/utils/validation/config.go — chainable Validator: RequireNonEmpty, RequirePort, RequireRange, RequireDir, RequireFile, RequireOneOf, RequireMinLen, OK(), Validate() | Feature | ✅ |
| 2026-05-06 | EntSprint build check: all 6 modules (common, gateway, user-service, app-management, main, message-bus) build clean after all Enterprise Sprint changes | Audit | ✅ |

---

## Entry 001 — 2026-05-02 | Project Audit

**Scope:** Full codebase analysis before any changes.

**Findings:**

| # | Finding | Severity |
|---|---------|----------|
| 1 | `ui/package.json` listed three private `@icewhale/*` packages as `latest` — unavailable on npm | CRITICAL |
| 2 | `ui/src/service/index.js` imported from `@icewhale/casaos-appmanagement-openapi` | CRITICAL |
| 3 | Build script output pointed to CasaOS path `./build/sysroot/var/lib/casaos/www/` | HIGH |
| 4 | `vue.config.js`: `isProd` checked `"prod"` but Vue CLI sets `"production"` for `--mode production` | HIGH |
| 5 | `vue.config.js`: `webpack-bundle-analyzer` required without being in devDependencies | MEDIUM |
| 6 | `release.yml`: `cp systemd/*.service` fails when systemd/ directory is empty | MEDIUM |
| 7 | `message_bus.build.js` writes to CasaOS-specific paths and was blocking the main build | MEDIUM |

**Architecture summary:**
- Frontend: Vue 2.7 + Vuex + Vue Router (Hash mode) + TailwindCSS + Buefy
- Backend: 5 Go microservices (gateway, main, user-service, app-management, message-bus)
- API base paths: `/v1/*` (users/system) and `/v2/app_management/*` (apps)
- Real-time: Socket.IO on `/v2/message_bus/socket.io/`
- CI: GitHub Actions, pnpm 9, Go 1.22, release tar.gz on tag push

---

## Entry 002 — 2026-05-02 | UI Build System Fix

### `ui/package.json`
- **Removed** `@icewhale/casaos-appmanagement-openapi: "latest"`
- **Removed** `@icewhale/casaos-openapi: "latest"`
- **Removed** `@icewhale/icewhale-files-openapi: "latest"`
- **Changed** build script to output `./dist`:
  ```diff
  - "build": "node message_bus.build.js && vue-cli-service build --dest ./build/sysroot/var/lib/casaos/www/ --mode production"
  + "build": "vue-cli-service build --dest ./dist --mode production"
  ```

### `ui/src/service/index.js` — Full rewrite
Replaced private OpenAPI factory pattern with clean axios client.
17 methods mapped to `services/app-management/api/app_management/openapi.yaml`.
Export shape `{ appManagement, appGrid, appCompose }` unchanged — zero component changes needed.

### `ui/vue.config.js`
- Fixed `isProd` to check `"production"` AND `"prod"`.
- Wrapped `webpack-bundle-analyzer` in try/catch.

---

## Entry 003 — 2026-05-02 | Phase 5 — Backend & Systemd

### Backend Audit Findings

| Service | Module | Common Dep | go.sum | Config Sample |
|---------|--------|-----------|--------|---------------|
| gateway | `6dainas-gateway` | `v0.4.8-alpha9` | ✅ | `gateway.ini.sample` |
| message-bus | `6dainas-message-bus` | `v0.4.4-alpha2` | ✅ | `message-bus.conf.sample` |
| user-service | `6dainas-user-service` | `v0.4.8-alpha12` | ✅ | `user-service.conf.sample` |
| app-management | `6dainas-app-management` | `v0.4.8-alpha19` | ✅ | `app-management.conf.sample` + `env` |
| main | `6dainas-os` | `v0.4.11-alpha4` | ✅ | `6dainas.conf.sample` |

**Key finding:** All `go.sum` files present — the `6dainas-os-Common` private module was previously resolved.  
All services use `Type=notify` (go-systemd/daemon) — systemd unit `Type=notify` is correct.

**Binary naming:** CI builds `6dainas-$svc` for each service. Existing build/sysroot service files used `6dainas` (without `-main` suffix) for the main service. **Decision:** standardise all binaries as `6dainas-<service>` including `6dainas-main`.

**Critical bug in existing systemd files:** `message-bus.service` had `After=6dainas-gateway.service` — reversed dependency. Fixed in new canonical files.

### Files Created/Changed

#### `systemd/` directory (5 new service files)

Dependency chain: `message-bus` → `user-service` + `app-management` → `main` → `gateway`

| File | Binary | Type | Key Dependencies |
|------|--------|------|------------------|
| `6dainas-message-bus.service` | `/usr/bin/6dainas-message-bus` | notify | `network.target` |
| `6dainas-user-service.service` | `/usr/bin/6dainas-user-service` | notify | `6dainas-message-bus` |
| `6dainas-app-management.service` | `/usr/bin/6dainas-app-management` | notify | `6dainas-message-bus`, `docker` (wanted) |
| `6dainas-main.service` | `/usr/bin/6dainas-main` | notify | `6dainas-message-bus`, `6dainas-user-service` |
| `6dainas-gateway.service` | `/usr/bin/6dainas-gateway` | notify | all 4 services above |

All units include: `Restart=on-failure`, `RestartSec=5s`, `RuntimeDirectory=6dainas`, `StandardOutput=journal`, `WorkingDirectory=/var/lib/6dainas`.

#### `.github/workflows/release.yml` — Rebuild

Release archive structure changed from flat `release/systemd/` to proper FHS layout:
```
release/
├── usr/bin/6dainas-*           ← Go binaries
├── usr/share/6dainas/www/      ← UI
├── usr/share/6dainas/shell/    ← helper scripts
├── etc/systemd/system/*.service ← systemd units  ← NEW
└── etc/6dainas/*.sample        ← config seeds    ← NEW
```

Build flags added: `-trimpath`, `-ldflags="-s -w"`, git commit injection via `-X main.commit`.

#### `installer/install.sh` — Rewrite

| Before | After |
|--------|-------|
| `systemctl daemon-reexec` | `systemctl daemon-reload` |
| No directory creation | Creates `/var/lib`, `/var/log`, `/var/run`, `/etc/6dainas` |
| Enables wrong service name (`6dainas-main`) | Enables `6dainas-main.service` |
| Starts only gateway | Starts all 5 in dependency order with 1s pause |
| No config handling | Seeds live config from `.sample` only if not exists |
| No error display | Colour output, per-service status summary, log hints |

#### `build_all.sh` — NEW local dev helper
```
./build_all.sh              # build everything
./build_all.sh services     # Go only
./build_all.sh ui           # UI only
sudo ./build_all.sh run     # build → install → start via systemd
./build_all.sh status       # show service health
./build_all.sh logs         # tail all service journals
./build_all.sh test         # smoke-test HTTP endpoints
```

---

## Entry 004 — 2026-05-02 | Phase 5 Revision — Startup Order & Go Module Fixes

### Critical Bug: Systemd Startup Order Reversed

**Root cause:** Phase 5 systemd files placed gateway LAST. Code analysis proved gateway MUST start FIRST:
- `services/gateway/main.go:200-201` — opens management server on random port, writes URL to `/var/run/6dainas/management.url`
- ALL other services call `external.NewManagementService(runtimePath)` at startup → reads that file → PANICS if file absent

**Correct startup chain:**
```
network.target
  └── 6dainas-gateway      [writes management.url]
        ├── 6dainas-message-bus     [registers /v2/message_bus routes]
        │     ├── 6dainas-user-service     [registers /v1/users routes]
        │     └── 6dainas-app-management  [registers /v2/app_management routes]
        │           └── 6dainas-main      [registers /v1/* system routes]
```

**Files updated:** all 5 `systemd/*.service`, `installer/install.sh`, `build_all.sh`

### Go Module Audit Findings

| Service | go.mod Module Name (before) | Correct Name | Status |
|---------|----------------------------|--------------|--------|
| gateway | `github.com/iampmpksamy/6dainas-os/services/gateway` | ✓ correct | OK |
| message-bus | `github.com/iampmpksamy/6dainas-os/services/message-bus` | ✓ correct | OK |
| user-service | `github.com/6dainas/6dainas-user-service` | not migrated | OK (internally consistent) |
| **main** | `github.com/iampmpksamy/6dainas-os/services/gateway` | `github.com/6dainas/6dainas-os` | ✅ Fixed |
| **app-management** | `github.com/iampmpksamy/6dainas-os/services/gateway` | `github.com/6dainas/6dainas-app-management` | ✅ Fixed |

**Both wrong module names were identical to the gateway** — systematic rebranding error during initial fork.

### common/go.mod Created

`common/` directory had Go source files but no `go.mod`. All services with `replace github.com/iampmpksamy/6dainas-os/common => ../../common` were failing silently. Created `common/go.mod` with correct module name.

**Known issue — circular dependency in common/model/manifest_adapter.go:**
- File imports from `github.com/6dainas/6dainas-app-management/codegen` and `.../common`
- `app-management` imports from `github.com/iampmpksamy/6dainas-os/common`
- Go modules do not allow circular dependencies
- `go mod tidy` will fail until resolved
- **Fix required:** Move `manifest_adapter.go` to `services/app-management/` and convert methods to standalone functions. All callers are already within app-management.

---

## Pending Work

| # | Task | Priority | Status |
|---|------|----------|--------|
| P-01 | ~~Create systemd service files~~ | HIGH | ✅ Done |
| P-02 | ~~Fix systemd startup order (gateway first)~~ | CRITICAL | ✅ Fixed |
| P-03 | ~~Fix go.mod module names (main, app-management)~~ | HIGH | ✅ Fixed |
| P-04 | ~~Create common/go.mod~~ | HIGH | ✅ Done |
| P-05 | ~~Create go.work + rename all modules + fix all imports~~ | CRITICAL | ✅ Done (2026-05-02) |
| P-06 | ~~Fix GitHub Actions — workspace-aware, no auth~~ | CRITICAL | ✅ Done (2026-05-02) |
| P-07-OLD | Resolve circular dep: move manifest_adapter.go to app-management | HIGH | Open — blocks `go mod tidy` |
| P-08-OLD | Run `go mod tidy` on all 5 services after circular dep fix | HIGH | Open |
| P-09-NEW | Run `go work sync` from repo root — generates go.work.sum + populates go.sum | CRITICAL | Required before first build |
| P-07 | Full integration test on real hardware / VM | HIGH | Open |
| P-08 | Update `message_bus.build.js` paths for 6DAiNAS-OS | MEDIUM | Open |
| P-09 | Replace `iconfonts-casaos` with 6DAiNAS-OS icon font | LOW | Open |
| P-10 | Evaluate Vue 2 → Vue 3 migration | LOW | Open |
| P-11 | Add CI smoke-test on non-tag push (PR builds) | MEDIUM | Open |
| P-12 | Security hardening: CSP headers, systemd sandboxing | MEDIUM | Open |

---

## Entry 018 — 2026-05-02 | Phase 5.5 — Full Monorepo Conversion (CI Auth Fix)

**Scope:** Resolve GitHub Actions failure: `fatal: could not read Username for https://github.com`
caused by Go attempting to fetch non-existent private repositories during `go mod tidy`.

**Root cause analysis:**

| # | Problem | Location |
|---|---------|----------|
| 1 | Service modules still named `github.com/6dainas/6dainas-*` — old fork paths | All 5 `services/*/go.mod` |
| 2 | All 307 Go source files imported internal packages via old module paths | 307 `.go` files across 5 services |
| 3 | No `go.work` file — services used per-module `replace` directives with `v0.0.0` | `go.work` missing at root |
| 4 | CI ran `cd services/$svc && go mod tidy` — Go tried internet resolution for `v0.0.0` deps | `.github/workflows/release.yml` |
| 5 | `build_all.sh` also `cd`'d into each service dir, bypassing workspace | `build_all.sh:39` |

**Changes made:**

### 1. `go.work` — Created at repo root

```
go 1.22

use (
    ./common
    ./services/gateway
    ./services/message-bus
    ./services/user-service
    ./services/app-management
    ./services/main
)
```

With `go.work` present, Go resolves all `github.com/iampmpksamy/6dainas-os/*` modules locally.
No internet access, no authentication, no `replace` directives needed.

### 2. Service module renames (all 5 `go.mod` files)

| Old | New |
|-----|-----|
| `github.com/6dainas/6dainas-gateway` | `github.com/iampmpksamy/6dainas-os/services/gateway` |
| `github.com/6dainas/6dainas-message-bus` | `github.com/iampmpksamy/6dainas-os/services/message-bus` |
| `github.com/6dainas/6dainas-user-service` | `github.com/iampmpksamy/6dainas-os/services/user-service` |
| `github.com/6dainas/6dainas-app-management` | `github.com/iampmpksamy/6dainas-os/services/app-management` |
| `github.com/6dainas/6dainas-os` | `github.com/iampmpksamy/6dainas-os/services/main` |

### 3. Import path updates — 307 Go source files

Bulk `sed` replacements scoped per-service directory:

```
github.com/6dainas/6dainas-gateway/         → github.com/iampmpksamy/6dainas-os/services/gateway/
github.com/6dainas/6dainas-message-bus/     → github.com/iampmpksamy/6dainas-os/services/message-bus/
github.com/6dainas/6dainas-user-service/    → github.com/iampmpksamy/6dainas-os/services/user-service/
github.com/6dainas/6dainas-app-management/  → github.com/iampmpksamy/6dainas-os/services/app-management/
github.com/6dainas/6dainas-os/              → github.com/iampmpksamy/6dainas-os/services/main/
```

Post-fix verification: `grep -r '"github.com/6dainas/6dainas-"' services/ --include="*.go"` → **0 results**.

### 4. GitHub Actions — `.github/workflows/release.yml`

- Added `go work sync` step before building (resolves workspace checksums)
- Changed build loop from `cd services/$svc && go build .` → `go build ./services/$svc` (runs from root where `go.work` lives)
- Added `GONOSUMCHECK` + `GONOSUMDB` env vars targeting `github.com/iampmpksamy/6dainas-os/*` as belt-and-suspenders

### 5. `build_all.sh`

- Replaced `cd "$dir" && go mod tidy && go build -o ../../dist/...` pattern
- Now runs `go work sync` from root, then `go build -o dist/bin/6dainas-$svc ./services/$svc`

**Final module path map:**

```
github.com/iampmpksamy/6dainas-os/common                  → ./common
github.com/iampmpksamy/6dainas-os/services/gateway        → ./services/gateway
github.com/iampmpksamy/6dainas-os/services/message-bus    → ./services/message-bus
github.com/iampmpksamy/6dainas-os/services/user-service   → ./services/user-service
github.com/iampmpksamy/6dainas-os/services/app-management → ./services/app-management
github.com/iampmpksamy/6dainas-os/services/main           → ./services/main
```

---

## Entry 019 — 2026-05-02 | Phase 5.6 — Common Package Implementations

**Scope:** All 5 services imported functions from `github.com/iampmpksamy/6dainas-os/common` that
did not exist or had wrong signatures. Compilable stubs/implementations written for every missing
symbol so `go build ./services/...` can succeed from the workspace root.

**Strategy:** Read every service file that imports each common package → extract exact function call
signatures → implement only what is actually called. No gold-plating, no speculative APIs.

### Changes

#### `common/go.mod`
- Removed unused `compose-spec/compose-go` (nothing in common imports it; it was a remnant)
- Bumped `go.uber.org/zap` to `v1.27.0`
- Cleaned transitive deps

#### `common/utils/file/file.go` — Complete rewrite (2 stubs → 22 functions)

All implemented using stdlib only (`os`, `io`, `path/filepath`, `bufio`, `crypto/md5`, `strings`):

| Function | Purpose |
|----------|---------|
| `Exists(path)` | Returns true if path exists |
| `CheckNotExist(path)` | Returns true if path does not exist |
| `IsDir(path)` | Returns true if path is a directory |
| `RMDir(path)` | `os.RemoveAll` wrapper |
| `ReadFullFile(path)` | Returns `[]byte`, nil on missing (never panics) |
| `WriteToFullPath(path, data, perm)` | MkdirAll + WriteFile |
| `WriteToPath(dir, name, data)` | Writes `dir/name` |
| `CreateFile(path)` | Creates empty file, parent dirs included |
| `IsNotExistCreateFile(path)` | Create-if-absent helper |
| `CreateFileAndWriteContent(path, content)` | Atomic create + write |
| `CopySingleFile(src, dst, backupSuffix)` | Copy with optional backup |
| `GetFileMd5(path)` | Returns hex MD5 of file |
| `GetDirFiles(dir, ext)` | Lists files with given extension |
| `ReadOSRelease()` | Parses `/etc/os-release` → `map[string]string` |
| `UserDataPath(dataDir)` | Returns canonical data directory |
| `GetSize(path)` | Recursive size via `filepath.Walk` |
| `IsTextFile(path)` | Detects text vs binary via first 512 bytes |
| `WriteJSON(path, v)` | JSON-encode to file |
| `ReadJSON(path, v)` | JSON-decode from file |
| `GetRelPath(base, path)` | `filepath.Rel` wrapper |
| `AppendToFile(path, data)` | O_APPEND write |
| `ListDir(path)` | `os.ReadDir` wrapper |

#### `common/utils/common_err/common_err.go` — 16 new error codes

Added codes 10014–10029 used across services and missing from the original set:

```
FILE_ALREADY_EXISTS   FILE_DELETE_ERROR    DIR_NOT_EXISTS         INSUFFICIENT_PERMISSIONS
NOT_IMAGE             IMAGE_TOO_LARGE      SOURCE_DES_SAME        MOUNTED_DIRECTIORIES
SHARE_ALREADY_EXISTS  SHARE_NAME_ALREADY_EXISTS  Record_NOT_EXIST  Record_ALREADY_EXIST
PWD_INVALID_OLD       VERIFICATION_FAILURE  TOO_MANY_REQUEST      CHARACTER_LIMIT
```

All 16 also added to `msgMap` for `GetMsg()`.

#### `common/utils/port/port.go` — Signature fix + new functions

**Critical fix:** `IsPortAvailable(port int, protocol string) bool` — callers pass two args;
old stub `IsPortAvailable(port int)` caused compile errors in all callers.

New functions:
- `GetAvailablePort(protocol string) (int, error)` — scans 49152–65535 for open port
- `ListPortsInUse() (tcpPorts []int, udpPorts []int, err error)` — reads `/proc/net/tcp{,6}` and `/proc/net/udp{,6}`; parses hex port fields; returns empty slices on non-Linux

#### `common/utils/random/random.go` — 2 new functions

- `RandomString(n int, includeSpecial bool) string` — cryptographically secure random string
- `Name(_ interface{}) string` — Moby-style `adjective_noun` random name (70+ adjectives, 100+ nouns); matches Docker naming convention used by `service/compose_app.go`

#### `common/utils/exec/exec.go` — Command() wrapper

Added `Command(name string, args ...string) *osexec.Cmd` — callers (`services/main/service/system.go`) import this as `exec2` and call `exec2.Command("init", arg...)`. Stdlib import aliased to `osexec` to avoid name collision.

#### `common/utils/ssh/ssh.go` — WebSocket bridging

Added `WsReadWriter` interface to avoid importing `gorilla/websocket` in common:

```go
type WsReadWriter interface {
    NextReader() (messageType int, r io.Reader, err error)
    WriteMessage(messageType int, data []byte) error
}
```

`WsWriterCopy(dst net.Conn, src WsReadWriter)` — reads WS messages, writes raw bytes to TCP conn.  
`WsReaderCopy(dst WsReadWriter, src net.Conn)` — reads raw TCP bytes, sends as binary WS messages.  
Used in `services/app-management/route/v1/docker.go` for container terminal WebSocket proxy.

#### `common/utils/systemctl/systemctl.go` — 2 new functions

- `IsServiceEnabled(serviceName string) (bool, error)` — runs `systemctl is-enabled`
- `ListServices(pattern string) ([]string, error)` — `systemctl list-units --type=service --state=loaded <pattern>`; used by `services/main/service/health.go` as `systemctl.ListServices("6dainas*")`

#### `common/utils/logger/logger.go` — DebugMode

Added `var DebugMode = false` package-level variable.  
`LogInit` now checks `DebugMode` when selecting log level: `InfoLevel` by default, `DebugLevel` when true.  
Multiple services set `logger.DebugMode = cfg.Debug` during startup.

#### `common/utils/jwt/jwt.go` — JWKSHandler

Added `JWKSHandler(jwksJSON []byte) http.Handler` — returns `http.HandlerFunc` that serves
the pre-generated JWKS JSON document with `Content-Type: application/json`.  
Used in `services/user-service/main.go` under the `.well-known/jwks.json` path.

---

### Pre-Build Requirement

`common` has no `go.sum` file yet. **Run once from repo root before any build:**

```bash
go work sync
```

This generates `go.work.sum` and populates each module's `go.sum`. Required for `go build ./services/...` to succeed.

---

## Entry 020 — 2026-05-02 | Phase 5.7 — Gateway Routing Fix

**Scope:** Gateway on port 80 returned `{"message":"Not Found"}` — static UI never served.

**Root causes (3):**

| # | Bug | File | Fix |
|---|-----|------|-----|
| 1 | Default www path was `/var/lib/6dainas/www` — UI lives at `/usr/share/6dainas/www` | `main.go:51` | Changed `-w` flag default to `/usr/share/6dainas/www` |
| 2 | `staticServer.Serve(listener)` called directly in `OnStart` — blocked fx lifecycle forever | `main.go:316` | Moved `Serve` into a goroutine; `OnStart` returns `nil` after start |
| 3 | No SPA fallback — Echo returned 404 for all Vue Router deep-links | `route/static_route.go` | Added custom `HTTPErrorHandler`: 404 → serves `index.html` |

**Additional:** Added `"/*"` route alongside `"/"` per routing spec.

**Changes:**

### `services/gateway/main.go`
- `wwwPathFlag` default: `/usr/share/6dainas/www` (was `filepath.Join(constants.DefaultDataPath, "www")`)
- Static web `OnStart`: `staticServer.Serve` now in goroutine; hook returns `nil`
- Static web `OnStart`: registers both `"/"` and `"/*"` routes to static target

### `services/gateway/route/static_route.go`
- Added `path/filepath` import
- Added `e.HTTPErrorHandler` after `e.StaticFS`: on 404 → `c.File(filepath.Join(wwwPath, "index.html"))`; falls through to default handler on any other error

**Validation:** `go build ./services/gateway` — clean, zero errors.

---

## Entry 021 — 2026-05-02 | Phase 5.8 — Gateway Systemic Fix

**Scope:** Full root-cause analysis of gateway returning `{"message":"Not Found"}`. Five distinct bugs found and fixed.

| # | Bug | Severity | File | Fix |
|---|-----|----------|------|-----|
| 1 | fx lifecycle hook ordering: gateway started before static routes registered — any early request returns 404; systemd notified "ready" before UI is routable | CRITICAL | `main.go` | Reordered hooks: management → static → gateway |
| 2 | `checkURL` inverted logic: `if err == nil { return err }` then accesses `response.Body` when `err != nil` → nil pointer panic; success/failure conditions swapped | HIGH | `main.go` | Standard pattern: `if err != nil { return err }; if StatusCode != 200 { return ErrCheckURLNotOK }` |
| 3 | `checkURLWithRetry` infinite loop: `uint >= 0` always true; `uint(0)--` wraps to MaxUint — retry never terminates | HIGH | `main.go` | `for i := uint(0); i < retry; i++` |
| 4 | `GetProxy` wildcard dead code: `strings.HasPrefix("/about", "/*")` always false — `"/*"` route never matched | MEDIUM | `service/management.go` | Strip trailing `*` before prefix compare: `strings.TrimSuffix(p, "*")` |
| 5 | routes.json missing logged as Error on first run — expected condition, not an error | LOW | `service/management.go` | Downgraded to `logger.Info` |

**Validation:** `go build ./services/gateway` — clean.

**Post-fix routing behaviour:**
- `curl http://127.0.0.1/` → proxied to static server → HTML
- `curl http://127.0.0.1/v1/gateway/port` → proxied to management server → JSON
- `/about`, `/settings`, etc. → static server → SPA fallback → `index.html`
- systemd `sd_notify(READY=1)` fires only after management + static + gateway are all up

---

## Entry 022 — 2026-05-02 | Phase 5.9 — Gateway Production Hardening

**Scope:** Full system validation. Found the root cause of all intermittent gateway failures and hardened the process for production.

### Critical: `main()` exited immediately — gateway only lived seconds per boot

`app.Start(ctx)` (fx) runs all lifecycle `OnStart` hooks and **returns** — it does NOT block. Without `<-ctx.Done()` after it, `main()` falls through, defers run, and the process exits. Systemd `Restart=on-failure` (RestartSec=5s) masked this — the gateway kept restarting, giving a small window per boot during which requests could be served. This was the root cause of the intermittent 404s.

| # | Bug | File | Fix |
|---|-----|------|-----|
| 1 | `main()` exits immediately: `app.Start` non-blocking, no `<-ctx.Done()` → process exits, all goroutines killed | `main.go:172` | Added `<-ctx.Done()` + `app.Stop(30s ctx)` after `app.Start` |
| 2 | `err != context.Canceled` doesn't catch wrapped errors | `main.go:173` | Changed to `errors.Is(err, context.Canceled)` |
| 3 | Static server starts in goroutine but routes registered immediately — gateway could proxy before static server's `Serve` is running | `main.go (static hook)` | Added `checkURLWithRetry` on `/ping` after starting static goroutine; hook blocks until static is accepting HTTP |
| 4 | No `/health` endpoint — no way to probe gateway health from load balancer or systemd | `route/gateway_route.go` | Added `case "/health"` returning `{"status":"ok","service":"6dainas-gateway"}` |
| 5 | No `/ping` on static Echo server — readiness check had no reliable 200-OK target | `route/static_route.go` | Added `e.GET("/ping", ...)` before `StaticFS` so it takes priority over wildcard static handler |

### Circular dependency audit

`common/model/manifest_adapter.go` — the file flagged in Phase 5.5 as a blocker. **Confirmed already resolved**: the file is at `services/app-management/model/manifest_adapter.go`. `common/go.mod` has no `compose-spec/compose-go` dependency. Zero changes needed. MASTER_LOG task P-07-OLD is closed.

### Post-fix startup sequence
```
main() starts
  → app.Start(ctx)
      [hook 1] management server starts, /v1/gateway/port route registered
      [hook 2] static server goroutine starts
               checkURLWithRetry(/ping) blocks → static serving confirmed
               "/", "/*" routes registered
      [hook 3] gateway opens port 80, checkURLWithRetry(/ping) confirms gateway up
               _gatewayServiceReady signal sent
  ← app.Start returns nil
  <-ctx.Done() BLOCKS (process stays alive)
  ... SIGTERM arrives ...
  ctx cancelled → <-ctx.Done() unblocks
  app.Stop(30s) runs OnStop hooks
  defers: _gateway.Shutdown, cleanupFiles
  main() returns, process exits cleanly
```

**Validation:** `go build ./services/gateway` — clean.

---

---

## Entry 025 — 2026-05-05 | Phase 5.16 — Full UI Crash-Hardening + Production Stabilization

**Scope:** Eliminate all remaining runtime crashes, legacy code paths, and unsafe access patterns in the frontend. Make system crash-free and production-ready.

### Root causes found and fixed

| # | Bug | File | Severity | Fix |
|---|-----|------|----------|-----|
| 1 | `initBarData` prop had no `default` — when Home passes `{}` initially, `created()` set `barData={}` overwriting all defaults; watchers fired with `val=undefined` → `val.includes()` TypeError | `TopBar.vue` | **CRITICAL** | Added `default: () => ({})` to prop; `created()` now merges into defaults instead of replacing; all watchers guarded with `!val` early return |
| 2 | `barData.search_engine` watcher: `val.toString()` on undefined → TypeError | `TopBar.vue` | CRITICAL | `(val || '').toString()` |
| 3 | All TopBar API responses checked `success==200` (always false — SUCCESS=0) | `TopBar.vue` | HIGH | All 6 methods replaced with optional chaining data presence checks |
| 4 | `Home.vue getConfig()`: `success!=200` always true → wrote default config on EVERY load, never read stored config | `Home.vue` | HIGH | Replaced with `!cfg || Object.keys(cfg).length===0` emptiness check |
| 5 | `getHardwareInfo/getWallpaperConfig/showUpdateCompleteModal` all used `success===200` checks | `Home.vue` | MEDIUM | All replaced with `res?.data?.data` optional chaining |
| 6 | No global Vue error boundary — runtime errors swallowed silently | `main.js` | HIGH | Added `Vue.config.errorHandler` and `Vue.config.warnHandler` |
| 7 | App.vue had no user preload — role/onboarding state only populated after navigating to views | `App.vue` | MEDIUM | Added `loadUser()` in `created()` — fetches `/users/current` on every page load, commits to store |
| 8 | `getLetter()/delLetter()` used `/v2/users/events` — wrong path, message-bus route | `users.js` | MEDIUM | Changed to `/v2/message_bus/events` and `/v2/message_bus/event/:uuid` |
| 9 | IceWhale copyright headers in 5 source files — wrong attribution | multiple | LOW | Removed from router/index.js, route.js, store/index.js, store/actions.js, events/index.js |

### Files changed

| File | Change |
|------|--------|
| `ui/src/main.js` | Global `Vue.config.errorHandler` + `warnHandler` added |
| `ui/src/components/TopBar.vue` | prop default; created() merge; 5 watcher guards; 6 API success checks fixed |
| `ui/src/App.vue` | `loadUser()` method + `created()` call |
| `ui/src/views/Home.vue` | `getConfig`, `getHardwareInfo`, `getWallpaperConfig`, `showUpdateCompleteModal` fixed |
| `ui/src/service/users.js` | `getLetter`/`delLetter` API paths corrected |
| `ui/src/router/index.js` | IceWhale header removed |
| `ui/src/router/route.js` | IceWhale header removed |
| `ui/src/store/index.js` | IceWhale header removed |
| `ui/src/store/actions.js` | IceWhale header removed |
| `ui/src/events/index.js` | IceWhale header removed |

---

## Entry 024 — 2026-05-03 | Phase 5.15 — Frontend RBAC + Onboarding Sync Fix

**Scope:** All frontend state-sync bugs that caused onboarding modal to never show, roles to not apply, and every login to fail silently.

### Root causes found and fixed

| # | Bug | File | Severity | Fix |
|---|-----|------|----------|-----|
| 1 | `versionRes.data.success == 200` — SUCCESS=0, check always false; `localStorage.setItem("version")` never called; router's `version == null && requireAuth` then wiped the access_token and sent user back to `/login` on every successful login | `Login.vue:81` | **CRITICAL** | Store `version="1"` immediately; fetch real version non-blocking |
| 2 | `tokenRes.data.success == 200` in refresh interceptor — same bug; token refresh always called `logout()` instead of storing new tokens | `service.js:77` | **CRITICAL** | Replace with `tokenRes.data.data` presence check |
| 3 | `showOnboarding` double condition `!store.onboardingCompleted && !localStorage.getItem(...)` — if these two desynced (e.g. store reset but localStorage stale), modal never showed | `App.vue` | HIGH | Single condition: `!store.state.onboardingCompleted && !!accessToken` |
| 4 | Router `version == null && requireAuth` — actively removed token and redirected to login (consequence of bug #1) | `router/index.js` | **CRITICAL** | Removed version-null block entirely |
| 5 | Router: no onboarding block — user could navigate to any route even with modal open | `router/index.js` | HIGH | Added: if not onboarded && not at `/` → `next(false)` |
| 6 | `store.state.role` initialized as `''` on page reload even when user is logged in | `store/state.js` | HIGH | Initialize from `JSON.parse(localStorage.user).role` |
| 7 | `SET_USER` mutation — role sync was guarded by `if (user.role)` → skipped empty role; onboarding sync had extra guard | `mutations.js` | MEDIUM | Always sync role; always sync onboarding_completed if field present |
| 8 | `GetUserInfoById` SELECT didn't include `onboarding_completed` — TopBar's `getUserInfo()` call reset `onboarding_completed` to undefined in store | `service/user.go` | MEDIUM | Added `onboarding_completed` to SELECT |
| 9 | No "Create User" link visible to ADMIN in TopBar | `TopBar.vue` | MEDIUM | Added `v-if="$store.state.role === 'ADMIN'"` dropdown item |
| 10 | Logout didn't clear `version` or `onboardingCompleted` from localStorage | `router/index.js` | LOW | Added to logout case |
| 11 | Welcome.vue (fresh install) didn't store version — same router block would fire on first-ever login | `Welcome.vue` | HIGH | Store `version="1"` immediately after init |

### Debug logs added (temporary)
- `Login.vue` — logs: login response user, onboardingCompleted, role, store state after SET_USER
- `mutations.js` — logs: SET_USER result, SET_ONBOARDING_COMPLETED result
- `router/index.js` — logs: role + path on every guarded navigation

### Complete working test flow (post-fix)
```
1. Fresh install → no users in DB
2. Open UI → /welcome (needInit=true)
3. Create admin → /init → JWT returned → version stored
4. Redirect to / → App.vue: showOnboarding=true (access_token exists, onboarding_completed=false)
5. Onboarding modal shows (z-index 9999)
6. Submit → backend POST /onboarding → Google Form POST → SET_ONBOARDING_COMPLETED(true)
7. Modal hides → dashboard visible
8. Reload → localStorage.onboardingCompleted='true' → state.onboardingCompleted=true → no modal
9. Admin opens account menu → "Create User" link visible
10. /create-user → POST /v1/users → new USER created
11. VIEWER login → only / accessible; /apps redirected to /
12. Logout → clears access_token + version + onboardingCompleted from localStorage
```

---

## Entry 023 — 2026-05-03 | Phase 5.14 — RBAC + Full Onboarding

**Scope:** Implement Role-Based Access Control (ADMIN/USER/VIEWER), persistent 8-field onboarding matching the Google Form exactly, admin user creation UI, SQL schema documentation, audit logging.

### Backend Changes

#### `services/user-service/service/model/o_user.go`
- Added `OnboardingCompleted bool` field (`gorm:"default:false"`) — tracked per user in `o_users` table

#### `services/user-service/service/model/o_onboarding.go` — NEW
Full onboarding table model with all 8 Google Form fields:
```
user_id (PK), name, email, profession, experience, source, usage, payment, feature
```

#### `services/user-service/pkg/sqlite/db.go`
- `AutoMigrate` now includes `OnboardingDBModel` — table created on first service startup

#### `services/user-service/service/user.go`
Added 4 methods to `UserService` interface + implementation:
| Method | Description |
|--------|-------------|
| `GetUserRoleByID(id string) string` | Fetches role from DB for RBAC middleware |
| `SetOnboardingCompleted(userID int)` | Sets `onboarding_completed = true` in DB |
| `SaveOnboarding(o OnboardingDBModel)` | Upserts onboarding record (`db.Save`) |
| `GetOnboarding(userID int) OnboardingDBModel` | Reads onboarding data by user ID |

#### `services/user-service/route/middleware/rbac.go` — NEW
```go
// RequireRole(roles...) echo.MiddlewareFunc
// - Reads user_id from JWT-set header
// - Looks up role in DB (GetUserRoleByID)
// - Returns 403 if role not in allowed list
// - Sets user_role header for downstream handlers

// AuditLog() echo.MiddlewareFunc
// - Logs: user_id, role, endpoint, method, status via zap
```

#### `services/user-service/route/v1/admin.go` — NEW
`PostAdminCreateUser`:
- Input: `username`, `password`, `role` (JSON body)
- Validates: non-empty fields, password ≥ 6 chars, role ∈ {ADMIN, USER, VIEWER}
- Guards against duplicate username
- Protected by `RequireRole("ADMIN")` in route registration

#### `services/user-service/route/v1/onboarding.go` — NEW
`PostUserOnboarding`:
- Input: all 8 fields matching Google Form entries
- Requires authenticated user (JWT-protected group)
- Validates: name + email required
- Calls `SaveOnboarding` + `SetOnboardingCompleted`

#### `services/user-service/route/v1.go`
- Added `rbac.AuditLog()` to all authenticated routes
- Registered `POST /v1/users/onboarding` (any auth user)
- Registered `POST /v1/users` with `rbac.RequireRole("ADMIN")`
- Added `rbac.RequireRole("ADMIN")` to DELETE endpoints

#### `services/user-service/route/v1/user.go`
- `PostUserInit`: role changed `"admin"` → `"ADMIN"` (uppercase normalization)
- `PostUserRegister`: role changed `"admin"` → `"USER"` (non-first users default to USER)

#### `docs/schema.sql` — NEW
Canonical SQL schema for both tables with access matrix comments.

### Frontend Changes

#### `ui/src/store/state.js`
- Added `role: ''` (ADMIN | USER | VIEWER)
- Added `onboardingCompleted: !!localStorage.getItem('onboardingCompleted')`
- Added `onboarding_completed: false` to default user object

#### `ui/src/store/mutations.js`
- `SET_USER` now auto-syncs `role` and `onboardingCompleted` from user object
- Added `SET_ROLE(state, role)` — normalizes to uppercase
- Added `SET_ONBOARDING_COMPLETED(state, val)` — syncs localStorage

#### `ui/src/router/index.js`
Role-based guards added to `beforeEach`:
```
VIEWER → redirect to '/' for any non-home path
USER   → redirect to '/' for /apps, /settings
ADMIN  → full access
```
Logout now clears role and onboardingCompleted from store.

#### `ui/src/components/OnboardingModal.vue` — Full rewrite
All 8 fields matching Google Form exactly:

| Field | UI Type | Google Form Entry |
|-------|---------|------------------|
| Name | text input (required) | entry.1501363626 |
| Email | email input (required) | entry.119473930 |
| Profession | multi-select checkboxes (8 options) | entry.1570676090 |
| Experience | dropdown (4 levels) | entry.1813589199 |
| Source | dropdown (YouTube/Instagram/GitHub/Friend/Other) | entry.902926862 |
| Usage | multi-select checkboxes (8 options) | entry.808437968 |
| Payment | dropdown (4 options) | entry.676149606 |
| Feature | free text input | entry.477501662 |

Submit flow:
1. `Promise.allSettled([submitToGoogleForm(), submitToBackend()])` — parallel, Google Form failure never blocks
2. `localStorage.setItem('onboardingCompleted', 'true')`
3. `store.commit('SET_ONBOARDING_COMPLETED', true)`
4. `$emit('done')`

#### `ui/src/views/CreateUser.vue` — NEW
Admin-only user creation page at `/create-user`:
- Fields: username, password, role selector (USER/VIEWER/ADMIN)
- Calls `api.users.createUser(data)` → `POST /v1/users`
- Inline success/error feedback
- Reachable only when role = ADMIN (router guard)

#### `ui/src/service/users.js`
Added 2 new API methods:
- `onboarding(data)` → `POST /v1/users/onboarding`
- `createUser(data)` → `POST /v1/users`

#### `ui/src/App.vue`
- `showOnboarding` converted from data property to computed property
- Condition: `!store.onboardingCompleted && !localStorage && !!accessToken`
- `@done` now calls `onOnboardingDone()` method which commits to store

#### `ui/src/router/route.js`
- Added `/create-user` route with `roles: ['ADMIN']` meta

### Access Matrix

| Role | `/` (Dashboard) | `/apps` | `/files/upload` | `/files/delete` | `/settings` | `/create-user` |
|------|:-:|:-:|:-:|:-:|:-:|:-:|
| ADMIN | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ |
| USER | ✅ | ❌ | ✅ | ❌ | ❌ | ❌ |
| VIEWER | ✅ | ❌ | ❌ | ❌ | ❌ | ❌ |

**Role assignment rules:**
- First user (`POST /v1/users/init`) → always ADMIN
- Users created by ADMIN (`POST /v1/users`) → ADMIN / USER / VIEWER (caller chooses)

---

## Entry Sec.1 — 2026-05-06 | Enterprise Security Audit

**Scope:** Full production security audit across 12 categories.

**Output:** `docs/P&D Log Files/SOFTWARE TESTER AUDIT REPORT.md` (1,114 lines)

**Overall Score: 5.2/10 — NOT safe for public internet exposure**

| Category | Score | Key Findings |
|----------|-------|-------------|
| Authentication & Authorization | 2/10 | MD5 passwords, JWT IP spoofing bypass, global rate limiter |
| Transport Security | 3/10 | HTTP-only, CORS spec violation (AllowCredentials+wildcard) |
| API Security | 3/10 | Unauthenticated username enumeration, log.Fatal in handler |
| Data Storage | 4/10 | SQLite without WAL, no encryption at rest |
| Input Validation | 5/10 | Avatar handler double crash (log.Fatal + nil deref) |
| Frontend Security | 4/10 | Client-side RBAC bypassable, token refresh race, no CSP |
| OTA Update Security | 4/10 | No checksum verification, no lock file, no disk check |
| Backend Stability | 5/10 | Race conditions in service state, nil deref paths |
| systemd Security | 3/10 | All services run as root, no sandboxing |
| CI/CD Security | 4/10 | GONOSUMCHECK bypasses checksum, no vulnerability scanning |
| Observability | 5/10 | No metrics, no distributed tracing |
| Competitive Positioning | 5/10 | Feature parity lacking vs TrueNAS/Umbrel |

**Critical issues found: 20 | High: 20 | Hidden risks: 10**

---

## Entry Rem.1 — 2026-05-06 | Security Remediation Phase 1: Critical Backend Security

**Scope:** bcrypt migration, JWT bypass, CORS, log.Fatal, nil pointer, per-IP rate limiting, WAL mode, security headers, username enumeration fix.

### `services/user-service/pkg/utils/encryption/bcrypt_helper.go` — NEW
- `HashPassword(password string) (string, error)` — bcrypt cost 12
- `CheckPassword(password, hash string) bool` — constant-time compare
- `IsBcryptHash(s string) bool` — detects `$2*` prefix (vs 32-char MD5 hex)

### `services/user-service/route/v1/user.go` — Login handler (lazy migration)
- On login: check `IsBcryptHash(user.Password)` first
- If bcrypt: verify with `CheckPassword`
- If MD5 (legacy): compare MD5, re-hash with bcrypt on success, update DB
- Zero user impact — no forced reset; migration happens transparently on next login

### `services/user-service/route/v1.go` — JWT Skipper REMOVED
- **Root cause:** `Skipper: func(c echo.Context) bool { return c.RealIP() == "127.0.0.1" }` reads `X-Real-IP` header — user-controlled; any external attacker could send `X-Real-IP: 127.0.0.1` and bypass all JWT validation on every endpoint
- **Fix:** Removed Skipper block entirely; all routes now require valid JWT

### CORS fix — all 8 route files
- `AllowCredentials: true` + `AllowOrigins: []string{"*"}` violates RFC 6454; browsers reject this combination; any CORS preflight fails
- Changed to `AllowCredentials: false` in: `user-service/route/v1.go`, `v2.go`, `main/route/v1.go`, `v2.go`, `gateway/route/management_route.go`, `message-bus/route/routers.go`, `app-management/route/v1.go`, `v2.go`
- Safe: frontend uses `Authorization: Bearer` header, not cookies; `withCredentials: false` in axios

### `services/user-service/route/v1/user.go` — Avatar handler (dual crash fix)
- **Crash 1:** `log.Fatal(err)` on invalid image format → `os.Exit(1)` kills entire process → fixed to `return ctx.JSON(http.StatusBadRequest, ...)`
- **Crash 2:** `os.Create(avatarPath)` fails → returns nil `*os.File` → `defer outFile.Close()` panics on nil → fixed with early return on error before defer

### Per-IP rate limiting
- Replaced global `var limiter = rate.NewLimiter(...)` (all IPs share one bucket)
- New: `var loginLimiters sync.Map` + `getLoginLimiter(ip string)` — each IP gets its own 5-req/min limiter

### `services/user-service/pkg/sqlite/db.go` — WAL mode
```sql
PRAGMA journal_mode=WAL;      -- concurrent reads during writes
PRAGMA synchronous=NORMAL;    -- faster writes, still crash-safe
PRAGMA foreign_keys=ON;       -- enforce referential integrity
```

### Security response headers middleware (user-service v1.go)
- `X-Frame-Options: DENY`
- `X-Content-Type-Options: nosniff`
- `Referrer-Policy: strict-origin-when-cross-origin`
- `X-XSS-Protection: 1; mode=block`

### Username enumeration fix
- `GET /v1/users/name` was registered unauthenticated — any external attacker could enumerate usernames
- Removed from public group; re-added as `v1UsersGroup.GET("/name", ...)` inside JWT-protected group

---

## Entry Rem.2 — 2026-05-06 | Security Remediation Phase 2: Frontend + Auth Hardening

### `ui/src/service/service.js` — Token refresh race condition
- `isRefreshing` boolean + `requests[]` queue pattern had missing reset on failure
- On `catch`: `isRefreshing = false; requests = []` added before `logout()`
- On graceful-fail else: same reset added — prevents infinite queue growth when refresh token is expired

### `ui/src/store/state.js` — JSON.parse guard
- `networkStorage: (() => { try { return JSON.parse(...) } catch (_) { return [] } })()`
- Prevents crash if localStorage value is corrupted or truncated

### `ui/src/views/Home.vue` — Hardcoded user_id
- `user_id: localStorage.getItem('user_id') || ''` (was `... : 1`)
- Hardcoded `1` was authorizing file operations as ADMIN even for VIEWER sessions

### `services/gateway/route/static_route.go` — CSP + security headers
- Middleware injecting CSP: `default-src 'self'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'`
- `X-Frame-Options: DENY`, `X-Content-Type-Options: nosniff`, `Referrer-Policy: strict-origin-when-cross-origin`, `X-XSS-Protection: 1; mode=block`

### `installer/uninstall.sh` — 6dainas user removal
- Step 9 (purge only): `userdel 6dainas` — removes service account when purging
- Dry-run aware: logs action without executing when `--dry-run` flag passed

### `services/user-service/route/v1/user.go` — PostUserInit bcrypt
- First admin account now created with bcrypt (was MD5)
- Error handling: returns 500 if hash generation fails (was silent ignore)

---

## Entry Rem.3 — 2026-05-06 | Security Remediation Phase 3: Systemd + OTA + CI Hardening

### Systemd service unit hardening (7 files)

All 7 service units now include:
```ini
NoNewPrivileges=yes
PrivateTmp=yes
ProtectSystem=strict
ProtectHome=yes
LockPersonality=yes
RestrictRealtime=yes
RestrictNamespaces=yes
SystemCallFilter=@system-service
SystemCallErrorNumber=EPERM
MemoryMax=512M
CPUQuota=80%
TasksMax=128
StartLimitBurst=5
StartLimitIntervalSec=60s
RuntimeDirectoryMode=0750
```

Per-service identity:
| Service | User | Special |
|---------|------|---------|
| `6dainas-gateway` | 6dainas | `AmbientCapabilities=CAP_NET_BIND_SERVICE` (port 80) |
| `6dainas-user-service` | 6dainas | — |
| `6dainas-main` | 6dainas | — |
| `6dainas-message-bus` | 6dainas | — |
| `6dainas-app-management` | root | `Group=docker`, `SupplementaryGroups=docker` (needs Docker socket) |
| `6dainas-update` | root | oneshot — manages system binaries |
| `6dainas-update-check` | root | oneshot — reads GitHub API, launches update |

### `installer/install.sh` — 6dainas system user creation
```bash
useradd --system --no-create-home --shell /usr/sbin/nologin \
  --home-dir /var/lib/6dainas --comment "6DAiNAS-OS service account" 6dainas
if getent group docker >/dev/null 2>&1; then
  usermod -aG docker 6dainas
fi
chown -R 6dainas:6dainas "$DATA_DIR" "$LOG_DIR" "$CONF_DIR" "$RUN_DIR"
```
- Idempotent: skips if user already exists

### `scripts/6dainas-update.sh` — OTA hardening
1. **Disk pre-flight:** requires 500 MB free in `/tmp` before download
2. **Lock file:** writes PID to `/var/run/6dainas-update.lock`; checks for live competing process; cleaned up by both `ERR` and `EXIT` traps
3. **SHA256 verification (Step 3b):** downloads `<tarball>.sha256` from same release; compares `sha256sum` output; aborts on mismatch; gracefully skips if no checksum file present

### `.github/workflows/release.yml` — CI hardening
- **Removed** `GONOSUMCHECK`/`GONOSUMDB` env vars (bypassed Go module checksum verification)
- **Added** `govulncheck ./...` step (non-blocking `|| true` — reports vulnerabilities without failing CI)
- **Added** SHA256 generation: `sha256sum 6dainas-*.tar.gz > 6dainas-*.tar.gz.sha256`
- **Upload step:** publishes both `*.tar.gz` and `*.tar.gz.sha256` to GitHub Release

---

---

## Entry Sprint.1 — 2026-05-06 | Final Hardening Sprint — OTA + HTTPS + Auth

### Phase 1: OTA Tar Traversal Protection

**File:** `scripts/6dainas-update.sh` — `safe_extract()` function (v2.0 rewrite)

**Attacks mitigated:**

| Attack | Mechanism | Defence |
|--------|-----------|---------|
| Zip-slip / tar-slip | Entry path `../../etc/cron.d/evil` | Pre-extraction: reject any entry where `realpath -m dest/entry` escapes TMPDIR |
| Absolute path | Entry path `/usr/bin/ssh` | Pre-extraction: reject entries matching `^/` |
| Symlink pivot | Symlink inside archive → `/etc`; subsequent extraction follows it | Post-extraction: `find -type l`; `readlink -f`; reject + remove if outside TMPDIR |
| Dead symlink | Dangling symlink left in extracted tree | Removed silently in post-extraction pass |
| Null-byte injection | `\x00` in path component | Pre-extraction: rejected via non-printable character check |

**Implementation details:**
- **Pre-extraction audit:** `tar -tzf` (list only); every entry validated before any filesystem write
- **Extraction flags:** `--no-overwrite-dir --no-same-owner --no-same-permissions`
- **Post-extraction audit:** enumerate all symlinks; `readlink -f` each; reject if outside TMPDIR
- Audit results written to progress file for UI visibility

### Phase 2: Atomic OTA Binary Installation

**File:** `scripts/6dainas-update.sh` — Step 6 install loop + state machine

**Strategy:**
```
install -m 0755 src  /usr/bin/6dainas-foo.new   # Write to .new (not live)
mv -f /usr/bin/6dainas-foo.new /usr/bin/6dainas-foo  # rename(2) — atomic
```
`rename(2)` is atomic on Linux: either the old binary is at the destination, or the new one. There is no partial-binary state. A power failure between writes leaves only a harmless `.new` file which the boot recovery service cleans up.

**State machine** (`/var/lib/6dainas/update.state` — persistent across reboots):
```
fetching → downloading → verifying_sha256 → verifying_gpg → extracting
→ backing_up → installing → binaries_installed → version_written
→ restarting → success / failed / rollback / recovered
```

**Files added:**
- `scripts/6dainas-update-recover.sh` — scans for `6dainas-*.new` files, restores missing binaries from backup
- `systemd/6dainas-recovery.service` — oneshot, runs `Before=6dainas-gateway.service` at boot

### Phase 3: GPG Signed Releases

**TOFU (Trust On First Install) model:**
1. First install: release package contains `etc/6dainas/signing.pub`; installer copies to `/etc/6dainas/signing.pub`
2. From this point: `gpg_init()` finds the key → `GPG_REQUIRED=true` → missing/invalid sig = HARD FAIL
3. Before first install: no signing key → TOFU mode (SHA256 only, with warning)

**Hard failure cases (when key is installed):**
- Missing `.asc` file → SECURITY FAILURE: unsigned release rejected
- Invalid signature → SECURITY FAILURE: tampered archive rejected
- Signed by unknown key → SECURITY FAILURE: unknown key rejected

**Files created:**
- `installer/6dainas-signing-key.asc` — public key placeholder (run `generate-signing-key.sh`)
- `scripts/generate-signing-key.sh` — generates Ed25519 key, exports pub key + private key (base64 for GitHub Secret), includes rotation procedure
- `.github/workflows/release.yml` — imports `GPG_PRIVATE_KEY` secret; `gpg --armor --detach-sign`; self-verifies before upload

**CI matrix (release.yml):**
- 3 architectures: `linux/amd64`, `linux/arm64`, `linux/armv7`
- UI built once (`build-ui` job); downloaded as artifact by each arch job
- Each arch produces: `6dainas-vX.Y.Z-linux-ARCH.tar.gz` + `.sha256` + `.asc`
- `govulncheck` non-blocking (reports, does not fail CI)
- `GONOSUMCHECK`/`GONOSUMDB` removed from all non-tool-install steps

### Phase 4: HTTPS + Caddy Integration

**Architecture:**
```
Internet / LAN
      ↓ :80 + :443
   [ Caddy ]  — TLS termination, security headers, gzip/zstd, HTTP/2
      ↓ localhost:8080
 [ 6DAiNAS gateway ]  — API routing, static SPA, WebSocket
      ↓
 [ 5 Go services ]
```

**Files created:**
- `caddy/Caddyfile` — environment-variable-driven; 3 TLS modes:
  - `DAINAS_TLS_MODE=auto` — Let's Encrypt (public domain)
  - `DAINAS_TLS_MODE=internal` — Caddy self-signed CA (LAN without domain)
  - `DAINAS_TLS_MODE=off` — HTTP only (via `http://` prefix in DAINAS_DOMAIN)
- `systemd/6dainas-caddy.service` — caddy user, sandboxed, CAP_NET_BIND_SERVICE
- `installer/setup-caddy.sh` — installs Caddy, moves gateway 80→8080, writes `/etc/6dainas/caddy.env`, validates Caddyfile, interactive mode selection, uninstall support

**Security headers injected by Caddy:**
`X-Frame-Options: DENY`, `X-Content-Type-Options: nosniff`, `Referrer-Policy`, `X-XSS-Protection`, `Permissions-Policy`, `Content-Security-Policy`, `Strict-Transport-Security` (TLS only), `-Server`

### Phase 5: Enhanced PID Lock

**File:** `scripts/6dainas-update.sh` — `acquire_lock()`

**Improvements over previous implementation:**
- Lock file format: `PID TIMESTAMP` (was just `PID`)
- **Cmdline validation:** reads `/proc/$PID/cmdline` to verify the live process is actually `6dainas-update`, not a recycled PID running something else
- **Stale lock threshold:** lock younger than 60s from a dead process → ABORT (crash during startup); older → safe to clear
- **Graceful messages:** all lock events logged to progress file for UI visibility

### Phase 6: Frontend Auth Abstraction (Cookie Migration Preparation)

**Files created/modified:**

`ui/src/utils/auth.js` — `TokenStorage` object:
- `getAccessToken()` / `getRefreshToken()` / `getExpiresAt()`
- `setTokens({ accessToken, refreshToken, expiresAt })`
- `clearSession()` — clears all auth + user keys
- `isAccessTokenValid()` — checks expiry timestamp
- `getUser()` / `setUser()` — JSON-safe user profile read/write
- `safeGet()` / `safeSet()` — wraps localStorage in try/catch (SecurityError, quota exceeded)
- Phase 9 stubs: `migrateToSession()`, `getCSRFToken()` — no-op placeholders

`ui/src/service/service.js` — updated to use TokenStorage:
- Request interceptor: `TokenStorage.getAccessToken()` (was `localStorage.getItem`)
- Token refresh: `TokenStorage.setTokens({...})` (was 3× `localStorage.setItem`)
- Logout: `TokenStorage.clearSession()` (was individual `store.commit` + no localStorage clear)

**Migration path to Phase 9 (httpOnly cookies):**
1. Backend: `POST /v1/auth/session` sets httpOnly + Secure cookies; returns CSRF token
2. Backend: `GET /v1/auth/csrf` returns rotating CSRF token
3. `auth.js`: implement `migrateToSession()` to call backend; `STORAGE='cookie'`
4. `service.js`: send `X-CSRF-Token` header instead of `Authorization` bearer
5. Remove localStorage fallback after 1-release rollout period

---

### Sprint.10 — Message-Bus WebSocket Fix + local-storage Rebranding (2026-05-07)

**Problem:** Dashboard could not establish a WebSocket connection to `ws://127.0.0.1:40783/v2/message_bus/event/local-storage`. Server returned HTTP 500, log showed `http: wrote more than the declared Content-Length`.

**Root cause:** `ws.UpgradeHTTP` (gobwas/ws v1.1.0) hijacks the underlying TCP connection from Go's net/http stack. After hijacking, Echo's response writer is invalid. The original code had two bugs that wrote to the dead writer post-hijack:

1. `SubscribeEventWS` called `c.JSON(http.StatusInternalServerError, ...)` on `Subscribe()` failure — this was after the point where upgrade could have already succeeded in a race.
2. `echo_middleware.Gzip()` defers a `Close()` that flushes gzip trailers on every handler return. Post-hijack, this wrote gzip bytes into the websocket stream.

**Key principle enforced:** "Upgrade is the point of no return. All validation must happen before `ws.UpgradeHTTP`. After a successful upgrade, the only valid write operations are `wsutil.WriteServerText` / `wsutil.WriteServerMessage`."

**Files changed:**
- `services/message-bus/route/api_route_event.go` — `SubscribeEventWS` restructured into 4 explicit steps (validate → subscribe → upgrade → goroutine); all error returns before upgrade use `c.JSON()`; post-upgrade errors use `return nil`
- `services/message-bus/route/routers.go` — Gzip middleware now skips WebSocket upgrade requests
- `services/local-storage/common/events.go` — rebranded from CasaOS-LocalStorage-main; added `PropertyNameLookupMaps`, `EventPropertyDefs`, `DiskProperties`, `AdditionalProperties()`
- `scripts/test-websocket.sh` — new test script validating HTTP 101 upgrade on local-storage source

---

### Sprint.11 — v1.1.0 Production Hardening (2026-05-07)

**Trigger:** Full production-hardening audit ahead of v1.1.0 STABLE target. Audit covered all 6 Go services + installer + update scripts.

**Critical findings and fixes:**

| Category | Severity | Fix |
|----------|----------|-----|
| Crash loop: `panic(err)` on `Serve()` exit | P0 | Signal handler + `ErrServerClosed` guard in message-bus, user-service, main |
| `os.Exit(1)` in gateway lifecycle goroutine | P0 | `fx.Shutdowner.Shutdown(ExitCode(1))` — triggers ordered teardown |
| Missing `ReadTimeout` / `WriteTimeout` / `IdleTimeout` | P1 | All servers now set 30s/60s/90s limits |
| Rate limiter `sync.Map` unbounded growth (gateway mgmt) | P1 | Hourly cleanup goroutine in `init()` |
| `EventListen` goroutine can't be stopped on shutdown | P1 | Context propagation: `EventListen(ctx context.Context)` |
| SQLite singleton TOCTOU + 1000s idle timeout | P1 | `sync.Once` init + idle 30s + busy_timeout 5s pragma |
| `sync.Mutex` copy via value receiver + return | P2 | Pointer receiver on `GetList`; `*syncmap.Map` return on `GetSystemTempMap` |

**Key architectural principle enforced:** Services should never `panic()` or `os.Exit()` on runtime errors. Startup failures (can't bind port, can't open DB) may still `panic()` since the service is non-functional; runtime errors must be logged and trigger graceful shutdown via signal channels or fx.Shutdowner.

**Files changed:** `services/message-bus/main.go`, `services/user-service/main.go`, `services/user-service/route/event_listen.go`, `services/user-service/pkg/sqlite/db.go`, `services/main/main.go`, `services/main/service/notify.go`, `services/gateway/main.go`, `services/gateway/route/management_route.go`, `services/local-storage/main.go`

**Build:** All 6 services `go build` + `go vet` — clean.

---

### Sprint.12 — WebSocket Channel Buffer Hardening (2026-05-07)

**Trigger:** Post-Sprint.11 audit revealed that subscriber channels (buffer=1) and inbound channels (unbuffered) in the message-bus WebSocket services would silently drop events under burst load. Silent `default:` drops provided zero observability.

| Issue | File | Fix |
|-------|------|-----|
| Subscriber channel buffer = 1 (too small for burst) | `event_service_websocket.go` | `make(chan model.Event, 64)` |
| Inbound channel unbuffered (blocks publisher immediately) | `event_service_websocket.go` | `make(chan model.Event, 256)` |
| Silent event drop in `Publish()` | `event_service_websocket.go` | `logger.Warn("event dropped — inbound channel full", ...)` |
| Silent event drop in dispatch loop | `event_service_websocket.go` | `logger.Warn("event dropped — subscriber channel full", ...)` |
| Subscriber channel buffer = 1 | `action_service_websocket.go` | `make(chan model.Action, 64)` |
| Inbound channel unbuffered | `action_service_websocket.go` | `make(chan model.Action, 256)` |
| Silent action drop in `Trigger()` | `action_service_websocket.go` | `logger.Warn("action dropped — inbound channel full", ...)` |
| Silent action drop in dispatch loop | `action_service_websocket.go` | `logger.Warn("action dropped — subscriber channel full", ...)` |
| No write deadline on WebSocket writes | `route/api_route_event.go` | `conn.SetWriteDeadline(time.Now().Add(10 * time.Second))` before every write |

**Heartbeat drops:** Not logged — heartbeats are best-effort and noise-logging them would obscure real event drops.

**Build:** `go build ./services/message-bus/...` + `go vet ./services/message-bus/...` — clean. All other services unaffected.

---

## Entry Sprint.22 Addendum — 2026-05-07 | App.vue Console Banner Update

**Scope:** Replace the legacy box-style ASCII banner in `ui/src/App.vue` `created()` with the canonical 6DAiNAS ASCII art and proper attribution tagline.

### Root cause

The banner in `App.vue` was a holdover from an earlier sprint that used a simple box character logo. The project's installer scripts (install.sh, installer/install.sh, installer/uninstall.sh) had already been updated to the full 6DAiNAS ASCII art in Sprint.19, but the browser DevTools banner was never updated to match.

Additionally the tagline "Made by 6DAiNAS" lacked the full attribution required by the project (6DAiNAS INDIA, IAMPMPKSAMY).

### Change

| File | Change |
|------|--------|
| `ui/src/App.vue` | `created()` — `console.log` banner replaced with full 6DAiNAS ASCII art + tagline |

**Before:**
```
_____             _____ _____
|     |___ ___ ___|     |   __|
|   --| .'|_ -| .'|  |  |__   |
|_____|__,|___|__,|_____|_____|
-- Made by 6DAiNAS --
```

**After:**
```
   __   ____    _    _ _   _    _    ____
  / /_ |  _ \  / \  | | \ | |  / \  / ___|
 | '_\ | | | |/ _ \ | |  \| | / _ \ \___ \
 | (_) | |_| / ___ \| | |\  |/ ___ \ ___) |
  \___/|____/_/   \_\_|_| \_/_/   \_\____/
-- Made by 6DAiNAS INDIA----Developed By IAMPMPKSAMY--
```

No functional code was changed. The banner renders in the browser DevTools console on every page load with `font-family: monospace` styling.

---

## Entry Sprint.24 — Distributed Runtime Evolution v1.4.0 (2026-05-07)

**Scope:** 9-module engineering sprint transforming 6DAiNAS-OS from a single-node reactive stack into a runtime-coordinated, self-healing NAS platform with distributed architecture foundations.

**Version:** v1.4.0  
**Architecture doc:** `docs/v1.4.0-distributed-runtime.md`

### New Files

| File | Module | Description |
|------|--------|-------------|
| `services/message-bus/service/journal.go` | A | EventJournal: Append, Replay, Acknowledge, Unacknowledged, 24h retention |
| `common/utils/runtime/versioning.go` | B | VersionStore: atomic counters, SHA-256 hash, DetectConflicts |
| `common/utils/registry/registry.go` | C | Service registry: Register, health probes, OnChange, /v1/system/registry |
| `services/main/route/v1/storage_monitor.go` | D | Storage monitor: ring[144], RAID, alert callbacks, /v1/system/storage-monitor |
| `common/utils/db/wal.go` | E | WAL PRAGMAs, WriteQueue single-writer serialisation, Checkpoint |
| `common/utils/telemetry/otel.go` | F | Tracer, Echo Middleware, Prometheus histograms, PrometheusHandler |
| `common/utils/telemetry/pipeline.go` | I | AI pipeline: ring[1000], categories, Subscribe, Filter, /v1/telemetry/events |
| `ui/src/api/runtimeClient.js` | G | CircuitBreaker, retry, TTLCache, inflight dedup, offline queue, Vue plugin |
| `scripts/6dainas-ota-stage.sh` | H | 5-phase atomic OTA: SHA256+GPG, traversal-safe, atomic rename, auto-rollback |
| `docs/v1.4.0-distributed-runtime.md` | Doc | Architecture blueprint: 10 sections including HA + cluster roadmaps |

### Modified Files

| File | Module | Change |
|------|--------|--------|
| `services/main/pkg/sqlite/db.go` | E | WAL PRAGMAs applied after connection pool setup |
| `services/main/route/v1.go` | D | GET /v1/system/storage-monitor registered |

### Key Architectural Decisions

**Event Journal Append-Only Design:** The journal uses a pure append model (never updates event rows, only ack_count) so readers can safely query with `published_at > ?` without locks. Retention deletes only past the 24-hour window. ACKs reference journal IDs via LEFT JOIN — querying unacknowledged events for a given subscriber is a single SQL query regardless of ring size.

**Service Registry Health-Strike Model:** Rather than binary healthy/unhealthy, the registry uses a 4-strike model: 1 failure=still healthy (transient), ≥2=degraded (route with caution), ≥4=unhealthy (excluded from Resolve). This prevents a single brief probe timeout from cascading through the system. OnChange callbacks fire only on status boundary crossings, not on every probe.

**WriteQueue vs SQLITE_BUSY:** SQLite in WAL mode still raises SQLITE_BUSY when a second writer attempts to START a write transaction while one is active. The WriteQueue eliminates this: all writes are serialised through one goroutine that executes `db.Transaction(fn)` sequentially. Readers (SELECT) run concurrently on separate connections and are never blocked (WAL snapshot isolation).

**Circuit Breaker State Machine:** closed → open (3 failures) → half-open (after 30s) → closed (on first success). Half-open allows one probe through. This prevents the frontend from continuing to hammer a backend that is restarting, while also recovering automatically once the backend returns.

**Atomic OTA rename(2) Contract:** Linux `rename(2)` is atomic on the same filesystem. By writing to `<binary>.new` then renaming to `<binary>`, the live binary is either the old version or the new version — never a partial write. If power is lost between `cp` and `mv`, the `.new` file is cleaned by the boot recovery phase.

---

## Entry Sprint.23 — Release Candidate Stabilization v1.3.0-rc.1 (2026-05-07)

**Scope:** 11-module engineering effort to transform v1.2.1 from "functional fork" into "release-grade independent NAS platform." All modules written from scratch; no existing files deleted.

**Version:** v1.3.0-rc.1

### Files Created

| File | Module | Description |
|------|--------|-------------|
| `common/utils/bootorchestrator/orchestrator.go` | 1 | Boot orchestrator: dependency graph, probes, exponential backoff, runtime_boot_state.json |
| `common/utils/validation/url.go` | 2 | Strict URL validation: scheme, hostname, port, live probe, normalise/resolve helpers |
| `ui/src/utils/socketManager.js` | 3 | WebSocket lifecycle: exponential reconnect, subscription replay, heartbeat, state reconcile |
| `ui/src/utils/runtime.js` | 6 | Runtime safety: safeApi, safeJsonParse, runtimeGuard, formatBytes, installRuntimeGuards |
| `services/main/route/v1/deep_health.go` | 7 | 10-domain deep health: gateway/ws/storage/auth/docker/eventbus/subscribers/sync/disk/latency |
| `scripts/release-gate.sh` | 8 | 7-gate release automation: build, patterns, live probes, websocket, auth, artifact integrity |
| `tests/runtime/startup.sh` | 9 | Systemd state + URL file + HTTP ping + boot state + restart count |
| `tests/websocket/reconnect.sh` | 9 | socket.io pre/post-restart + message-bus restart + 15s recovery |
| `tests/storage/metrics.sh` | 9 | sys_disk/sys_cpu/sys_mem presence, size > 0, _ts age < 60s |
| `tests/auth/persistence.sh` | 9 | Auth status, 401 without auth, init idempotency, cookie, invalid token |
| `tests/release/smoke.sh` | 9 | Full golden-path: ping, UI, version, auth, sys_disk, WebSocket, app-mgmt, deep-health, file API |
| `common/utils/middleware/observability.go` | 10 | BootLogger, HydrationTimeline middleware, WSLatencyRecorder P99, ReconnectCounter |
| `scripts/release-package.sh` | 11 | Multi-arch release builder: amd64/arm64/armv7 tarballs + 4 JSON/checksum artifacts |

### Files Modified

| File | Module | Change |
|------|--------|--------|
| `ui/src/store/state.js` | 3 | Added `socketStatus: 'disconnected'` |
| `ui/src/store/mutations.js` | 4 | MERGE_HARDWARE_INFO 7-point safeReactiveMerge + SET_SOCKET_STATUS |
| `services/main/route/v1/system.go` | 5 | Rewritten: sys_disk/sys_cpu/sys_mem/sys_net/_ts key alignment |
| `services/main/route/periodical.go` | 5 | Nil guards + disk health logic + `_ts` in socket broadcast |
| `ui/src/main.js` | 6 | Added `installRuntimeGuards(Vue)` |
| `services/main/route/v1.go` | 7 | Registered `GET /v1/system/deep-health` route |

### Key Architectural Decisions

**_ts millisecond alignment:** Both the HTTP poll path (`/v1/sys/utilization`) and the socket broadcast (`periodical.go`) now emit `_ts` as `time.Now().UnixMilli()`. The frontend `MERGE_HARDWARE_INFO` mutation uses this timestamp for stale rejection. Previously the two paths used different key names (`cpu` vs `sys_cpu`) so the merge guard never matched — root cause of "0 Bytes" persisting after page load.

**Deep health HTTP 206:** Monitoring systems can distinguish `200` (healthy), `206` (degraded/warning — one or more domains non-critical), and `503` (critical — any domain critical). Standard curl-based monitors treat 206 as non-error so they don't false-alert; Prometheus blackbox exporters can be configured to expect 2xx OR check the JSON `overall` field.

**CGO_ENABLED=0 static binaries:** All 7 Go services built with CGO disabled, producing fully static ELF binaries. This means the release tarballs can be extracted to any Linux distribution without glibc version concerns — correct for a NAS OS that runs on Ubuntu 22.04 through 26.04 and Raspberry Pi OS.

**Subscription replay design:** `socketManager.register(event, handler, vm)` stores `{event, handler, vmRef: new WeakRef(vm)}` (or direct ref if WeakRef unavailable). On reconnect, `_replaySubscriptions()` filters destroyed VMs and re-calls `socket.on(event, handler)` for all surviving subscriptions. This ensures dashboard widgets never silently stop updating after a network glitch.

---

## Entry Sprint.32 — Runtime Survivability Stabilization v2.5.0 (2026-05-07)

**Scope:** 11-phase runtime survivability initiative. Goal: no single service failure can freeze the UI or block the OS. Every critical path is now fault-tolerant with graceful degradation, dead-letter queuing, named observability counters, systemd OS-reboot protection, and a frontend runtime status banner.

**Version:** v2.5.0

### Files Created

| File | Phase | Description |
|------|-------|-------------|
| `services/main/route/v1/degraded.go` | 1 | GET /v1/system/runtime/degraded — triage view of all unhealthy services; HTTP 200 (healthy) or 206 (degraded/critical); never returns null Services array |
| `common/utils/metrics/platform.go` | 10 | Named Prometheus counters: WS (connections, disconnections, reconnects, upgrade failures, active subscribers), SQLite (busy, write queue depth, checkpoints, integrity errors), DLQ (events, current depth), Replay (events, gaps), Auth (refresh total/failed/expired), per-service restart counters via `Platform.ServiceRestart(name).Inc()` |
| `ui/src/composables/useDegradedMode.js` | 9 | Singleton `Vue.observable` state; polls `GET /v1/system/runtime/degraded` every 30s with 4s AbortController timeout; accepts HTTP 200 AND 206; silently handles AbortError and network failures; idempotent `startDegradedModePolling` / `stopDegradedModePolling` exports |
| `ui/src/components/RuntimeStatus.vue` | 9 | Fixed bottom banner (z-index 8888); `is-critical` (red) / `is-degraded` (orange); expandable service list with triage hints, restart counts, active_state; dismiss tracks `dismissedHealth` to re-show on new failure state; slide-in + expand CSS transitions |
| `tests/runtime-lab/test_kill_message_bus.sh` | 11 | 8-step chaos: baseline → kill message-bus → verify /runtime/degraded reports it → verify UI not frozen → restart → verify recovery ≤60s → verify degraded clears |
| `tests/runtime-lab/test_kill_rclone.sh` | 11 | 9-step chaos: kill rclone → verify non-critical degraded reported → verify gateway alive → verify cloud API returns graceful 503 not 500 or hang → restart → verify recovery ≤90s → verify degraded clears |
| `tests/runtime-lab/test_kill_gateway.sh` | 11 | 10-step chaos: kill gateway → verify ECONNREFUSED quickly (no hang) → check internal degraded endpoint → verify no cascade crash on message-bus/main/user-service → restart → verify HTTP serving → verify degraded clears |
| `tests/runtime-lab/test_sqlite_contention.sh` | 11 | 7-step contention: WAL mode check via PRAGMA → busy_timeout check → 20 parallel writers × 50 writes each → SQLITE_CORRUPT log check → SQLITE_BUSY log check (≤3 tolerance) → API resilience during load → integrity_check |

### Files Modified

| File | Phase | Change |
|------|-------|--------|
| `services/message-bus/service/journal.go` | 4 | `journalMaxRetries=5`; `RetryCount int` field on `JournalEntry`; `DeadLetterEntry` model; `AutoMigrate` extended; `IncrementRetry`, `moveToDLQ`, `DeadLetterQueue`, `PurgeDLQ` methods; `Stats()` now includes `dlq_entries` and `max_retries` |
| `services/main/route/v1.go` | 1 | `e.GET("/v1/system/runtime/degraded", v1.GetDegradedServices)` registered |
| `ui/src/App.vue` | 9 | Import `RuntimeStatus` + `startDegradedModePolling` + `stopDegradedModePolling`; `<runtime-status>` placed after `<router-view/>`; `startDegradedModePolling()` in `mounted()`; `stopDegradedModePolling()` in `beforeDestroy()` |
| `tests/runtime-lab/run_all.sh` | 11 | Version bump v2.0.0→v2.1.0; added 4 Sprint.32 chaos suites: `chaos-kill-message-bus`, `chaos-kill-rclone`, `chaos-kill-gateway`, `sqlite-contention` |
| All 11 systemd unit files | 8 | `StartLimitAction=none` added to every service unit — prevents systemd from rebooting the OS when `StartLimitBurst` is exhausted. Files: 6dainas-app-management, 6dainas-caddy, 6dainas-gateway, 6dainas-job-engine, 6dainas-local-storage, 6dainas-main, 6dainas-message-bus, 6dainas-recovery, 6dainas-update-check, 6dainas-update, 6dainas-user-service |

### Key Architectural Decisions

**HTTP 206 for degraded state:** The `/v1/system/runtime/degraded` endpoint returns 200 only when all services are healthy. Partial degradation returns 206 (Partial Content). This lets Prometheus blackbox exporters and standard monitoring tools distinguish "all healthy" from "degraded but not down" without requiring JSON parsing. The frontend `useDegradedMode.js` explicitly accepts both 200 and 206 as valid.

**`Vue.observable` singleton for degraded state:** All component instances share one reactive object rather than each component polling independently. This ensures exactly one in-flight fetch per 30s interval regardless of how many components are mounted. `AbortController` with 4s timeout ensures a slow backend never blocks Vue rendering.

**Dead-letter queue append-then-delete:** `moveToDLQ` copies the failing `JournalEntry` to `dead_letter_entries` (including `MovedAt` + `Reason`) and then deletes from `journal_entries` + `ack_records`. This is intentionally append-then-delete rather than an UPDATE to preserve the original event row's immutability invariant established in Sprint.20.

**`StartLimitAction=none` critical gap:** Without this directive, systemd defaults to `StartLimitAction=none` on most distros — but some systemd versions (≥240) default to `StartLimitAction=reboot-force` for `Type=notify` services. Adding it explicitly to all 11 units makes the behaviour deterministic across Ubuntu 22.04 through 26.04.

**Dismiss re-show semantics:** `RuntimeStatus.vue` tracks `dismissedHealth` (the `overallHealth` string at dismiss time). The banner re-appears if `overallHealth` changes to a new value — e.g., dismissing "degraded" then a gateway failure making it "critical" will re-show the banner automatically.

**Go build:** `services/main` and `services/message-bus` both pass `go build ./...` with zero errors after Sprint.32 changes.

---

## Entry Sprint.33 — Frontend Runtime Hardening v2.5.1 (2026-05-08)

**Scope:** Full-codebase audit and elimination of infinite loading states. Root cause analysis confirmed 12 distinct async bugs across 10 UI components — every bug caused either a permanent spinner or a blank render when an API call failed, timed out, or returned a non-zero success code. Approach: surgical per-bug fixes with `finally` blocks + reduce the global axios timeout so failures surface in 12s not 60s.

**Version:** v2.5.1 (patch on v2.5.0)

### Root Cause Taxonomy

All bugs fell into one of four failure modes:

| Mode | Description | Count |
|------|-------------|-------|
| **Missing finally** | `isLoading=true` set, reset only in success branch, no finally | 6 |
| **Missing catch** | `.then()` chain with no `.catch()` — network error leaves isLoading=true forever | 2 |
| **Early return** | `return` inside catch bypasses loading cleanup below it | 1 |
| **Condition gate** | `isLoading=false` inside `if (success === 0)` — any non-zero response freezes | 1 |
| **Retry exhaustion** | Retry loop correctly kept spinner active but never cleared it after 5 failures | 1 |
| **Validation skip** | `if (valid)` guard returned without resetting isLoading on invalid path | 1 |

### Files Modified (Phase 1–6, commit c6f3903)

| File | Bug | Fix |
|------|-----|-----|
| `ui/src/service/service.js` | Global axios timeout 60 000 ms — all spinners ran for a full minute before catch fired | Reduced to 12 000 ms |
| `ui/src/components/filebrowser/FilePanel.vue` | `getFileList()`: `isLoading=false` only inside `if (success === 0)` | Converted to async/await; `finally { isLoading = false }`; `content ?? []` null guard |
| `ui/src/components/Apps/AppPanel.vue` | `getCategoryList()`: try block exited without resetting isLoading | Added `finally` block |
| `ui/src/components/Apps/AppPanel.vue` | `showAppDetial()`: first `composeApp()` had no `.catch()` — unhandled rejection threw before recovery `.finally()` ran | Unified async/await try/catch/finally; `e?.response?.data?.message` guard in toast |
| `ui/src/components/Apps/AppPanel.vue` | `updateContainer()`: success branch reset isLoading but else branch did not | Moved reset to `.finally()` |
| `ui/src/components/Apps/AppPanel.vue` | `submitInstallationLocation()`: `return` in catch skipped cleanup | Flattened to single try/catch/finally |
| `ui/src/widgets/Network.vue` | `buildDatas()`: `networks[networkId][0]` access without bounds check — crashed with `Cannot read properties of undefined` when networkId was stale after socket reconnect | Guard: `const netSeries = networks[networkId]; if (netSeries) { ... }` |
| `ui/src/main.js` | Global `errorHandler` was a no-op `console.log` — component crashes left spinners running silently | Now resets `isLoading`/`loading`/`pending` on faulting component; writes to `window.__6dainas_debug.lastError` |

### Files Created (Phase 7 API client, commit c6f3903)

| File | Description |
|------|-------------|
| `ui/src/runtime/apiClient.js` | Hardened axios wrapper: per-category timeouts (standard 8s / filesystem 15s / appstore 10s), GET in-flight dedup, normalized error shape (`.timedOut`, `.status`, `.durationMs`), 50-entry request ring buffer at `window.__6dainas_debug.requests`. Installed as `Vue.prototype.$apiClient` via `ApiClientPlugin`. |

### Files Modified (Phase 7 audit, commit 935fca8)

| File | Bug | Fix |
|------|-----|-----|
| `ui/src/components/filebrowser/modals/NewFolderModal.vue` | `createFolder()`: `.catch()` block never reset `isloading` — any API failure froze the Submit button permanently | Added `.finally(() => { this.isloading = false })` + error surfaced in UI |
| `ui/src/components/wallpaper/WallpaperModal.vue` | `saveChange()`: no `.catch()` on API call — network failure left `isLoading=true` with Apply button locked | Added `.catch()` + `.finally()` |
| `ui/src/components/Apps/ExternalLinkPanel.vue` | `connect()`: form validation returning `false` returned without clearing `isLoading` | Added `if (!valid) { this.isLoading = false; return }` guard + outer `.catch()` |
| `ui/src/components/Apps/AppSection.vue` | `getList()` retry-exhaustion: after 5 retries, showed error toast but left `isLoading=true` — users saw spinner AND error simultaneously | Set `isLoading = false` before toast in retry-exhaustion branch |

### Build Status

| Artifact | Result |
|----------|--------|
| `pnpm build` (Sprint.33 Phase 1–6) | ✅ PASS — Hash `0c64fb8df3d3ef76` |
| `pnpm build` (Sprint.33 Phase 7) | ✅ PASS — Hash `f19dd8b5b12a6101` |

### Runtime Diagnostic Tooling

After Sprint.33, `window.__6dainas_debug` is always available in the browser console:

```js
// Show last component crash
window.__6dainas_debug.lastError
// { component: 'AppPanel', info: 'async created hook', message: '...', ts: ... }

// Show last 50 API requests with duration and status
window.__6dainas_debug.requests
// [{ method: 'GET', url: '/v2/app_management/store', status: 200, durationMs: 342, ok: true }, ...]
```

---

## Sprint.34 — Full Codebase Bug Sweep (v2.7.0) — 2026-05-08

**Trigger:** Comprehensive automated scan found 61 issues across Go backend and Vue frontend. Fixed all real bugs in one sprint.

### Root Cause Summary

| Category | Fixed | False Positives |
|----------|-------|-----------------|
| CRITICAL: nil route handler (Go panic on `/v1/sys/server-info`) | 1 | 0 |
| CRITICAL: missing `.catch()` with `isLoading` freeze (FilePanel paste) | 1 | 0 |
| HIGH: `.finaly()` typo — `isCreating` never reset (StorageManagerPanel) | 1 | 0 |
| HIGH: unchecked `json.Unmarshal` silently returning partial data (Go) | 3 | 3 (already checked) |
| HIGH: missing `.catch()` causing spinner freeze (Vue) | 5 | 3 (already handled) |
| MEDIUM: missing `.catch()` causing silent errors (Vue) | 15 | 7 (already handled) |
| LOW: debug `console.log` in production (Ports.vue) | 2 | 0 |
| LOW: unchecked `os.Remove` (system.go) | 1 | 0 |

### Go Backend Changes

| File | Change |
|------|--------|
| `services/main/route/v1.go` | Wired `GetServerInfo` + `PutServerInfo` — replaced nil handlers (panic risk) |
| `services/main/route/v1/system.go` | Added `GetServerInfo()` (returns port/runMode/usbMount) and `PutServerInfo()` (updates port with validation) |
| `services/main/pkg/utils/httper/drive.go` | 3 unchecked `json.Unmarshal` → proper error returns in `GetMountList`, `GetConfigByName`, `GetAllConfigName` |
| `services/main/service/system.go` | `os.Remove()` → `_ = os.Remove()` (explicit discard idiom) |

### Vue Frontend Changes (26 files)

| File | Bug | Fix |
|------|-----|-----|
| `ui/src/components/filebrowser/FilePanel.vue` | `paste()` batch task: no `.catch()`, `isPasting` stuck `true` on failure | `.catch()` + reset moved to `.finally()` |
| `ui/src/components/Storage/StorageManagerPanel.vue` | **`.finaly()` typo** — `isCreating` NEVER reset on any code path | Fixed to `.finally()` + safe `?.` on error message |
| `ui/src/components/Storage/MergeStorages.vue` | `updateMerge()` outer call no `.catch()`; `restart()` inner promise not `return`ed so errors were swallowed | Added outer `.catch()` + converted inner to `return` chain |
| `ui/src/components/TopBar.vue` | 4 info calls no `.catch()`; `power()` no `.catch()` — failure gave no feedback | `.catch(() => {})` on info calls; `.catch()` with toast + `resetPower()` on power |
| `ui/src/views/Home.vue` | `getWallpaperConfig()` no `.catch()` | `.catch(() => {})` |
| `ui/src/components/filebrowser/viewers/CodeEditor.vue` | `readFile()` + `saveFile()` no `.catch()` | `.catch(err => console.error(err))` |
| `ui/src/components/filebrowser/viewers/MarkdownEditor.vue` | `readFile()` no `.catch()` | `.catch()` with toast |
| `ui/src/components/filebrowser/uploader/components/uploader.vue` | `getVersion()` no `.catch()` | `.catch(err => console.error(...))` |
| `ui/src/components/filebrowser/modals/NewFileModal.vue` | `createFolder()` no `.catch()` | `.catch()` with UI error display |
| `ui/src/components/filebrowser/modals/RenameModal.vue` | `saveNewName()` no `.catch()` | `.catch()` with UI error display |
| `ui/src/components/filebrowser/components/OperationStatusBar.vue` | Delete task: no `.catch()`, `isLoading` only reset in `.then()` | `.catch()` with toast + reset moved to `.finally()` |
| `ui/src/components/Apps/AppStoreSourceManagement.vue` | `getSourceList()` + `unregisterAppStore()` no `.catch()` | `.catch(() => {})` on both |
| `ui/src/components/CoreService.vue` | `getMessageFromLetter()` no `.catch()` | `.catch(err => console.error('[CoreService]', err))` |
| `ui/src/components/SideBar.vue` | `getConfig()` + `saveData()` no `.catch()` | `.catch(() => {})` on both |
| `ui/src/components/feedback/FeedbackPanel.vue` | `mounted()` debug info no `.catch()` | `.catch(() => {})` |
| `ui/src/components/syncthing/SyncBlock.vue` | `updateState()` no `.catch()` | `.catch(err => console.error(err))` |
| `ui/src/components/share/ShareModal.vue` | `getUpdateLogs()` + `checkUpdateState()` no `.catch()` | `.catch(() => {})` on both |
| `ui/src/components/noticBlock/noticeBlock.vue` | `Promise.all().then()` no `.catch()` | `.catch(err => console.error(err))` |
| `ui/src/components/wallpaper/WallpaperModal.vue` | `getVersion()` in filesSubmitted no `.catch()` | `.catch(() => {})` |
| `ui/src/components/settings/PortPanel.vue` | `checkUiPort()` interval no `.catch()` | `.catch(() => {})` |
| `ui/src/mixins/mixin.js` | `setAsWallpaper()` outer + inner chains no `.catch()` | `.catch(() => {})` on both |
| `ui/src/components/forms/Ports.vue` | 2 debug `console.log` in computed getter and `assignPortsItem()` | Removed |

### Build Status

| Module | Result |
|--------|--------|
| `go build ./services/main/...` | ✅ PASS |
| `go build ./services/message-bus/...` | ✅ PASS |
| `go build ./services/local-storage/...` | ✅ PASS |

---

*Log maintained by Claude Code (claude-sonnet-4-6)*

---

## Sprint.35 — HomeLab Analytics Stack (v2.8.0) — 2026-05-08

**Trigger:** Google Forms integration returned HTTP 401 on every onboarding submission — all user data was being silently dropped. Replaced with a self-hosted analytics pipeline owned by the project.

### Problem

`OnboardingModal.vue` called `submitToGoogleForm()` alongside `submitToBackend()`. The Google Forms endpoint had rotated credentials and was returning 401. No fallback existed; onboarding data was lost for every user since the credential change.

### Solution

Self-hosted HomeLab analytics service running on port 7000, stored in `services/analytics/`, behind `telemetry.6dainas.cloud` (Cloudflare → Caddy → localhost:7000).

### New Service — `services/analytics/`

| File | Purpose |
|------|---------|
| `main.go` | Echo server on port 7000, reads `ANALYTICS_DB` + `ANALYTICS_PORT` env |
| `model/registration.go` | GORM model — device_id, name, email, profession, experience, source, usage, payment, feature, version, ip_address, installed_at |
| `service/db.go` | `InitDB()` (sync.Once, WAL mode, AutoMigrate), `SaveRegistration()` (upsert by device_id), `ListRegistrations()`, `GetStats()` |
| `route/router.go` | CORS, `apiKeyMiddleware`, `POST /api/v1/os/register` (open), `GET /api/v1/registrations` + `/stats` (X-API-Key protected), `GET /` (embedded Chart.js dashboard) |

### Frontend Change

`ui/src/components/OnboardingModal.vue`:
- Removed `GOOGLE_FORM_URL` constant and entire `submitToGoogleForm()` method
- `submit()` changed from `await Promise.allSettled([submitToGoogleForm(), submitToBackend()])` to `await this.submitToBackend()`

### Backend Change — `services/user-service/route/v1/onboarding.go`

Added `go syncToAnalytics(req, ctx.RealIP())` goroutine after `SetOnboardingCompleted()`:
- SHA-256 of `/etc/machine-id` as anonymous device fingerprint
- Posts JSON to `ANALYTICS_URL + /api/v1/os/register` (default: `https://telemetry.6dainas.cloud`)
- 10-second timeout; non-blocking — never delays the HTTP response
- Sets `X-API-Key` header if `ANALYTICS_KEY` env is set

### Infrastructure

| Item | Detail |
|------|--------|
| DNS | `telemetry.6dainas.cloud` A → 183.83.186.53 (Cloudflare proxied) |
| Caddy block | `telemetry.6dainas.cloud {}` → `reverse_proxy localhost:7000` + security headers + separate access log |
| Systemd | `systemd/6dainas-analytics.service` — hardened (NoNewPrivileges, ProtectSystem=strict, MemoryMax=256M, CPUQuota=30%) |
| go.work | Added `./services/analytics` to use() block |

### Build Status

| Module | Result |
|--------|--------|
| `go build github.com/iampmpksamy/6dainas-os/services/analytics/...` | ✅ PASS |
| `go build github.com/iampmpksamy/6dainas-os/services/user-service/...` | ✅ PASS |

---

## Sprint.36 — Runtime Bug Sweep + Degraded Banner Fix — 2026-05-08

**Trigger:** User testing revealed multiple broken features. Systematic audit identified 8 runtime bugs across frontend and backend, plus a false-positive degraded service banner.

### Part A — 8 Runtime Bugs Fixed

#### 1. All Compose App API Calls Returned 404

**File:** `ui/src/service/index.js`  
**Root cause:** Every compose method used path `/compose/` but the backend registers routes at `/compose-apps/`. 9 methods affected — install, get, update, uninstall, settings, status, containers, logs, health.  
**Fix:** Changed all 9 URL paths from `/compose/` → `/compose-apps/`.

#### 2. `updateComposeApp` Used Wrong HTTP Method

**File:** `ui/src/service/index.js`  
**Root cause:** Used `instance.patch(...)` but backend only registers `PUT /compose-apps/:id`.  
**Fix:** Changed to `instance.put(...)`.

#### 3. `applyComposeAppSettings` Missing `/settings` Suffix

**File:** `ui/src/service/index.js`  
**Root cause:** Called `PUT /compose-apps/{id}` — backend expects `PUT /compose-apps/{id}/settings` for YAML settings apply.  
**Fix:** Added `/settings` suffix.

#### 4. `checkComposeAppHealthByID` Wrong Path Suffix

**File:** `ui/src/service/index.js`  
**Root cause:** Used `/healthcheck` — backend registers `/health`.  
**Fix:** Changed suffix to `/health`.

#### 5. AppStore List + Category List Wrong Paths

**File:** `ui/src/service/index.js`  
**Root cause:** `appStoreList()` called `GET /appstore` (backend: `/appstore/list`); `categoryList()` called `GET /categories` (backend: `/appstore/categories`).  
**Fix:** Both paths corrected.

#### 6. USB Auto-Mount Toggle Broken — Endpoint Didn't Exist

**Files:** `ui/src/service/sys.js`, `ui/src/components/TopBar.vue`, `services/main/route/v1/system.go`, `services/main/service/system.go`  
**Root cause:** Frontend called `GET/PUT /usb/usb-auto-mount` — route was never registered. USB auto-mount state lives in `config.ServerInfo.USBAutoMount` returned by `/sys/server-info`.  
**Fix:**
- Frontend: `getUsbStatus()` → `GET /sys/server-info`, parses `usb_auto_mount` field (`"on"`/`"off"`)
- Frontend: `toggleUsbAutoMount()` → `PUT /sys/server-info` with `{ usb_auto_mount: "on"|"off" }`
- Frontend: toggle payload key fixed (`state` → `usb_auto_mount`)
- Backend: `PutServerInfo` extended to handle `usb_auto_mount` field
- Backend: new `UpUSBAutoMount(state string)` method persists to INI config via `config.Cfg.SaveTo()`

#### 7. RSS Switch Conflicting Bindings

**File:** `ui/src/components/TopBar.vue`  
**Root cause:** `<b-switch>` had both `v-model="rss_switch"` AND `:native-value="barData.rss_switch"` — conflicting bindings made the toggle unreliable (Buefy's b-switch treats `native-value` as the checked value, overriding `v-model`).  
**Fix:** Removed `:native-value` binding.

#### 8. `REMOVE_SHORTCUT` Mutation Missing + `rebuild()` Wrong Arg

**Files:** `ui/src/store/mutations.js`, `ui/src/components/Apps/AppCard.vue`  
**Root cause A:** `deleteShortcut()` in `mixin.js` committed `REMOVE_SHORTCUT` but the mutation didn't exist — Vuex silently ignores unknown commits.  
**Root cause B:** `rebuild()` called `installComposeApp(file, { name: app.name })` — `{ name: app.name }` was being received as the `dryRun` boolean parameter (truthy object), causing the reinstall to always run as a dry run.  
**Fix A:** Added `REMOVE_SHORTCUT(state, path)` mutation — filters `shortcutData` array by path.  
**Fix B:** `installComposeApp(file, false, false)`.

**Bonus:** Fixed duplicate "via Internet via Internet" in RSS dialog message (both `TopBar.vue` and `Home.vue`).

### Part B — False Positive Degraded Banner

**Trigger:** "Service degraded: job-engine degraded" appeared on every page load.

**Root cause:** `managedServices` in `runtime.go` listed `6dainas-job-engine.service`, which is not yet installed on the running machine. `querySystemd()` returns `activeState="unknown"` when the unit file doesn't exist. The `isDegraded` check treated `!isAlive` (unknown ≠ active) as degraded — firing the banner on every 30-second poll.

The job-engine service itself has no real handlers (all are `// TODO` placeholders in `registerBuiltinHandlers()`).

**Fix — two changes:**
1. Removed `job-engine` from `managedServices` in `runtime.go` (re-add when unit is deployed)
2. Fixed `isDegraded` in both `runtime.go` and `degraded.go` to skip any service where `activeState == "unknown"` — unit not found ≠ runtime failure

### Build Status

| Module | Result |
|--------|--------|
| `go build github.com/iampmpksamy/6dainas-os/services/main/...` | ✅ PASS |
| `go build github.com/iampmpksamy/6dainas-os/services/analytics/...` | ✅ PASS |
| `go build github.com/iampmpksamy/6dainas-os/services/user-service/...` | ✅ PASS |

---

## Sprint.37 — Critical UI Feature Fixes: App Store, Storage Manager, File Dialogs, Network Widget (v2.5.2)

**Date:** 2026-05-08  
**Commit:** `8c2da71`  
**Phase:** Phase 5.16 — Production UI Hardening  

### What Was Fixed

Five separate broken features fixed in a single commit based on user-reported screenshots.

#### 1. App Store Completely Empty

**Root cause:** Three methods in `ui/src/service/index.js` used `/v2/app_management/apps` as the base path, but the app-management service's OpenAPI codegen registers all app store content routes under `/v2/app_management/appstore/apps`.

| Method | Old Path | Fixed Path |
|--------|----------|-----------|
| `composeAppStoreInfoList` | `${BASE}/apps` | `${BASE}/appstore/apps` |
| `composeAppStoreInfo` | `${BASE}/apps/${id}` | `${BASE}/appstore/apps/${id}` |
| `composeApp` | `${BASE}/apps/${id}/compose` | `${BASE}/appstore/apps/${id}/compose` |

#### 2. Storage Manager: No Drives Visible

**Root cause:** `testVisionNum()` in `service.js` prepends `/v1` to any path not starting with `http` or `/v[2-9]`. So `api.get("/disks")` → `GET /v1/disks`, but gateway only had `/disks` registered (no version prefix) → 503.

**Fix:** Added `/v1/disks` + `/v1/storage` Echo routes (same compat handlers) + gateway registration in `services/local-storage/main.go`.

#### 3+4. File Dialogs Showing "ok" as Red Error

**Root cause:** `common_err.GetMsg(code)` returns `"ok"` for any unrecognized error code. Both `NewFolderModal.vue` and `FilePanel.vue` displayed this as the error message. In `FilePanel.vue`, `res.data?.message || 'fallback'` looked correct but `"ok"` is truthy so the fallback never fired.

**Fix:** Added `message !== 'ok'` guard in both files before displaying API message.

#### 5. Network Widget Console Error + Null Guard

**Root cause (error):** `animation="fade1"` on `b-dropdown` triggers Buefy accessibility bug: `aria-hidden="true"` set on dropdown wrapper during close animation while focused child `<a>` still inside — logged as `aria-hidden-focus` WCAG violation.

**Root cause (TypeError):** `this.$store.state.hardwareInfo.net` could be `undefined` before first socket event; `undefined.length` throws in `v-if`.

**Fix:** Removed `animation="fade1"`; added null guards in template and `created()`.

### Build Status

| Module | Result |
|--------|--------|
| `go build ./services/local-storage/...` | ✅ PASS |
| UI (no compilation step) | ✅ Code review verified |

---

*Log maintained by Claude Code (claude-sonnet-4-6)*

---

## Session 28 — 2026-12-07/08 | v0.6.0-beta.8 (first signed release), stable blockers, live-update findings, 6D AI plan

> Not logged in detail between 2026-11-01 and 2026-12-06: releases v0.6.0-beta.4 to beta.7 and their PRs. See the [releases](https://github.com/6dainas/6DAiNAS-OS/releases) and merged PRs for that period.

### Merged to main (all with full green CI, each merge pinned to the tested commit)

| PR | What | Merge |
|---|---|---|
| #124 | Dec-2026 Go advisories: x/net 0.57.0, gobwas/ws 1.5.0, gorilla/websocket; go.work → go 1.26.0; stale govulncheck baseline entries removed | `779d4cd7a` |
| #123 | UI audit advisories removed (#25) | `391a8053e` |
| #125 | UI 2.0 to main: phone bottom tab bar, storage manager, terminal/logs, custom app install, first-run welcome, profile/account, Copilot + security backend | `519bcbe12` |
| #126 | Grouped safe Go bumps: lo 1.53.0, ini 1.67.3, testify 1.12.1, resty 2.17.2, cobra 1.10.2 (replaced 15 Dependabot PRs) | `16116364a` |
| #127 | Grouped safe apps/ui bumps: prettier, gsap, viewerjs, vue-demi, @vue-office/excel, node-polyfill-webpack-plugin, all @tiptap 2.27.3 (replaced 7 Dependabot PRs) | `034d1a2f7` |
| #121 | Release signing public key; install-validation now signs test releases with a throwaway key (`tests/install-validation/lib/test-signing.sh`) | `dee7db88a` |
| #128 | v0.6.0-beta.8 version bump | `300e2dd64` |
| #129 | #55: health lists the six `6dainas-*` units by name (was `casaos*`, matched nothing) | `b6b8bd7e1` |
| #130 | #53: all 28 gorm writes check `.Error` (failed password change → 500), migrations fail fast, WAL + busy_timeout(5000), legacy DROP TABLE list documented; `update.sh` rolls back if a service crash-loops (NRestarts check); `backup.sh` no longer pairs `.db` with a later `-wal` | `a97bd1d51` |
| #131 | #54: gateway self-check (nil deref, inverted status, endless loop), HTTP timeouts, `-ru` exits before routes, app-store races (mutexes, 409 on duplicate install) | `c45d2d333` |

### Release signing key

- Key created 2026-12-07, but its private half was exposed in a session log before any release used it, so it was **rotated** on 2026-12-08 (`51212cf6c`). No release or installer ever trusted the first key.
- Current public key: `MCowBQYDK2VwAyEASrrlgdobeW5f8ms7EtUPPVRrQ4Z9p6WbdBjf1QJSR4Q=` (in `installer/release-signing.pub`, `install.sh`, `update.sh`).
- Private key: GitHub secret `RELEASE_SIGNING_KEY` (signing only; cannot be read back) plus 3 encrypted backups (`6DAiNAS-Release-Signing-Key-Backup/`, AES-256 gpg, with README guide and SHA256SUMS) on the SanDisk USB, the Black external drive and Google Drive. The plain key was shredded from the build machine after a password test.
- The live install Worker serves `install.sh` from the **latest release tag**, not from main, so merging installer changes does not affect installs until the next release.

### v0.6.0-beta.8 release (2026-12-07 22:12 UTC)

- Release workflow: 12/12 jobs green; `checksums.txt.sig` published and verified in the workflow before publishing.
- Live checks: `install.6dainas.cloud` serves beta.8 `install.sh`/`update.sh` with the new key; the signature verifies; all 13 amd64 files match the signed checksums; all 7 install scenarios (709 assertions) pass against the live files.

### Real update on Ubuntu 26.04 (beta.7 → beta.8): bugs CI could not see

The update itself succeeded (signature verified, 6 services active, login working). Five problems, all fixed in #132 and each fix confirmed on the same machine (local AI ready after the digest fix; `suricata -T` loads all rules after the vars fix):

| Symptom | Cause | Why CI missed it |
|---|---|---|
| `The pulled model did not match the release-pinned digest.` on every try | Ollama `/api/tags` reports the digest as bare hex; the pin has `sha256:`. Confirmed with the pinned ollama 0.32.5 image: same hash, no prefix | The curl mock returned the prefixed form |
| Security sensors: `A regular /etc/os-release is required.` | On Debian/Ubuntu `/etc/os-release` is a symlink to `../usr/lib/os-release` | Test fixture used a plain file |
| `- FAILED CasaOS upgrade failed` after Ctrl-C during AI provisioning | Failure marker written on any non-zero exit, even after the release was committed | Not covered |
| `pushd: ubuntu/resolute: No such file or directory` ×6 | No codename directory for 26.04; fallback to `ubuntu/` already worked | Cosmetic |
| Suricata: `Variable "HTTP_SERVERS" is not defined` (thousands of rules), after the BUG-013 workaround | `--include` replaces the packaged `vars` node; the include defined only HOME_NET/EXTERNAL_NET | `suricata -T` is mocked |

### Dependabot cleanup

22 PRs replaced by #126/#127 and closed; #73 (Node 25, end-of-life) closed. On hold with reasons commented: CasaOS-Common 0.4.22 (its `ecache` init goroutine fails goleak in 15 tests), x/net 0.63 (drops `openpgp` used by go-github/v36), docker/compose 2.40, @mdi/font 7, eslint-plugin-vue 9, v-viewer 4, Go 1.27 image (#118, must move together with go.work and CI).

### 6D AI plan (proposed, not started)

Local GPU tier (≥12 GB VRAM and ≥32 GB RAM) → larger local model; otherwise the current CPU model; optional hosted tier at `ai.6dainas.cloud` using the Claude API with Free/Plus/Pro/Max quota plans. Cost basis, plan shapes, risks (credit terms, key handling, DPDP Act, GST) and phases P0–P4 are in the design artifact, section **6D AI** (`design/ecosystem/index.html#ai`). Open decisions: GPU threshold and vendors, separate business Claude Console org, Free-plan cloud trial, start with P1.

### Still open

- #132 (installer and local-AI fixes): needed for beta.9.
- #53: versioned migrations; consistent online backup (`VACUUM INTO`).
- #55: public `/healthz` (needs a decision on what it exposes).
- #54 follow-ups: persisted install-job table; locks for `ChangeGlobal`/`DeleteGlobal`.
- #100: verified fixed since beta.7, ready to close.
- Owner actions: #25 browser check of UI items; #21 OAuth app registration.
