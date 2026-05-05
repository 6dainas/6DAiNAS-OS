# 6DAiNAS-OS — Master Development Log

> **Project:** CasaOS → 6DAiNAS-OS rebranding and standalone build  
> **Maintainer:** iampmpksamy  
> **Log started:** 2026-05-02  
> **Status:** 🟡 Phase 6 In Progress — Integration testing suite (7 suites: services/endpoints/auth/storage/OTA/recovery/stress), uninstall script (--keep-data/--purge/--dry-run), Phase 7/8 planning complete in PHASE_TRACKER

---

## Log Index

| Date | Entry | Category | Result |
|------|-------|----------|--------|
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

*Log maintained by Claude Code (claude-sonnet-4-6)*
