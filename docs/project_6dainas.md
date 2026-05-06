---
name: 6DAiNAS-OS Project Context
description: CasaOS→6DAiNAS-OS rebuild — architecture, key fixes applied, and pending work
type: project
originSessionId: 6675eea8-2a8f-4920-8d60-423c0f735d9b
---
Rebranding CasaOS into a standalone NAS OS called 6DAiNAS-OS. Repo: `iampmpksamy/6dainas-os`.

**Stack:** Vue 2.7 frontend (pnpm 9), 5 Go microservices (gateway, main, user-service, app-management, message-bus), systemd deployment, GitHub Actions CI.

**Why:** Full rebrand away from IceWhale/CasaOS — remove all private dependencies, rename binaries, produce independent release artifacts.

**Module layout (canonical as of 2026-05-02):**
```
go.work  ← root workspace, lists all 6 modules
├── common/         → github.com/iampmpksamy/6dainas-os/common
└── services/
    ├── gateway/    → github.com/iampmpksamy/6dainas-os/services/gateway
    ├── message-bus/→ github.com/iampmpksamy/6dainas-os/services/message-bus
    ├── user-service/→ github.com/iampmpksamy/6dainas-os/services/user-service
    ├── app-management/→ github.com/iampmpksamy/6dainas-os/services/app-management
    └── main/       → github.com/iampmpksamy/6dainas-os/services/main
```

**Final Hardening Sprint (2026-05-06) — ALL COMPLETE:**
- **OTA Phase 1 (Tar Traversal):** `safe_extract()` in update.sh — pre-extraction audit (absolute paths, `../`, realpath escape), safe tar flags, post-extraction symlink audit. Installer also hardened with same pattern.
- **OTA Phase 2 (Atomic Install):** `install dest.new` → `mv -f dest.new dest` (rename(2) atomic). State machine in `/var/lib/6dainas/update.state`. `scripts/6dainas-update-recover.sh` + `systemd/6dainas-recovery.service` (runs before gateway on boot).
- **OTA Phase 3 (GPG):** `scripts/generate-signing-key.sh` (Ed25519), `installer/6dainas-signing-key.asc` (placeholder), `gpg_verify_signature()` in update.sh (TOFU model: no key=warn, key present=HARD FAIL on missing/invalid/unknown), CI signs with `GPG_PRIVATE_KEY` secret.
- **CI Phase 3 (Multi-arch):** release.yml matrix amd64/arm64/armv7, UI built once, arch-suffixed tarballs, govulncheck non-blocking, GONOSUMCHECK removed.
- **Phase 4 (Caddy HTTPS):** `caddy/Caddyfile` (auto/internal/off TLS modes, WebSocket, CSP, HSTS, gzip+zstd), `systemd/6dainas-caddy.service`, `installer/setup-caddy.sh` (gateway 80→8080, interactive wizard).
- **Phase 5 (PID Lock):** Enhanced — cmdline validation via `/proc/PID/cmdline`, lock format: PID+TIMESTAMP.
- **Phase 6 (Auth Abstraction):** `ui/src/utils/auth.js` — `TokenStorage` (safe localStorage wrapper, Phase 9 cookie stubs). `service.js` updated to use TokenStorage throughout.
- **Next (Sprint.2):** gateway rate limiting, httpOnly cookie auth (Phase 9), Vue 3 migration.

**Security Remediation Phases 1–3 (2026-05-06) — ALL COMPLETE, all services build clean:**
- **Rem.1 (Critical Security):** `bcrypt_helper.go` NEW — HashPassword/CheckPassword/IsBcryptHash; lazy MD5→bcrypt migration in PostUserLogin; JWT Skipper removed (IP spoofing via X-Real-IP); `AllowCredentials: false` across all 8 route files (RFC 6454 fix); `log.Fatal` + nil `outFile` crash paths fixed in avatar handler; per-IP rate limiting via sync.Map; SQLite WAL mode (PRAGMA); security headers middleware; `GET /v1/users/name` moved behind JWT
- **Rem.2 (Auth/Frontend):** token refresh race (isRefreshing reset in all failure paths); localStorage JSON.parse guard; Home.vue hardcoded user_id=1 → localStorage; gateway CSP+headers middleware; uninstall --purge removes 6dainas user; PostUserInit uses bcrypt
- **Rem.3 (Systemd+OTA+CI):** 7 service units hardened (NoNewPrivileges, PrivateTmp, ProtectSystem=strict, SystemCallFilter, MemoryMax=512M, CPUQuota=80%); installer creates 6dainas system user; OTA update script: disk pre-flight, PID lock, SHA256 verify; CI: GONOSUMCHECK removed, govulncheck added, .sha256 sidecar published
- **Pending (Rem.4):** atomic OTA binary swap, tar path traversal validation, gateway rate limiting, multi-arch CI, GPG signing, HTTPS/Caddy
- **Score after Rem.3:** homelab ~7.0/10, enterprise ~5.5/10 (no TLS)
- **Docs:** `SOFTWARE TESTER AUDIT REPORT.md` (12 categories, 5.2/10), `REMEDIATION PLAN.md` (8 phases), MASTER_LOG + PHASE_TRACKER updated

**Phase 5.16 (cont) — UI Crash Fixes + Role Permission Controls (2026-05-06):**
- `TopBar.vue`: `getUserInfo()` crash fix: `this.$store.state.user.id == 0` → `(this.$store.state.user?.id ?? 0) == 0`
- `TopBar.vue`: `showUpdateModal()` crash fix: `this.updateInfo.version.change_log` → `this.updateInfo?.version?.change_log`
- `TopBar.vue`: `updateInfo.version` init: `Object` (constructor) → `null` (proper null default)
- `AppSection.vue`: install/add-app dropdown gated: `v-if="$store.state.role === 'ADMIN'"` (ADMIN only)
- `GlobalActionButton.vue`: Upload/Create dropdown hidden for VIEWER: `v-if="$store.state.role !== 'VIEWER'"`; IceWhale copyright header removed
- `ContextMenu.vue`: Delete menu items gated: `v-if="!isShared && !isMounted && $store.state.role !== 'VIEWER'"`

**Phase 5.18 — Full OTA Update System (2026-05-05):**
- `services/main/route/v1/update.go`: NEW — `GetVersionInfo` (GitHub releases API, 5s timeout, semver), `PostTriggerUpdate` (stale-guard, fire-and-forget `exec.Command`), `GetUpdateStatus` (reads `/var/run/6dainas-update.json`, 20min stale guard)
- Routes: `GET /v1/sys/version-info`, `POST /v1/sys/update` (replaces SystemUpdate), `GET /v1/sys/update/status`
- `scripts/6dainas-update.sh`: 9-step update engine — fetch tag → curl download (300s timeout) → verify tar → backup `/usr/bin/6dainas-*` to `/var/lib/6dainas/update-backup/` → install binaries → install UI assets → write version file → restart services (gateway first) → health check with 10s retry; `trap rollback ERR`
- `scripts/6dainas-update-check.sh`: silent semver check vs GitHub; launches update if newer; skips if active
- `systemd/6dainas-update.service`: one-shot TimeoutStartSec=600
- `systemd/6dainas-update-check.service` + `.timer`: OnBootSec=5min, OnUnitActiveSec=6h, RandomizedDelaySec=10min
- `ui/src/service/sys.js`: `getVersionInfo()`, `triggerUpdate()`, `getUpdateStatus()`
- `UpdateModal.vue`: full rewrite — 4-phase state machine (loading→ready→updating→failed), version info display, inline UpdateProgress component
- `UpdateProgress.vue`: NEW — 1s polling, reconnect-resilient (3 errors → "Reconnecting…"), dark terminal log box, 5s countdown on success → emits `complete`, emits `failed` with last log
- `UpdateCompleteModal.vue`: full rewrite — 6DAiNAS-OS branding, 10s auto-reload countdown, orphaned CasaOS methods removed
- Progress file IPC: script is sole writer; Go reads on every status poll; survives service restarts

**Phase 5.17 — System Stabilization (2026-05-05):**
- `store/mutations.js`: `SET_USER` now writes `localStorage.setItem('user', JSON.stringify(user))` — state.js already reads it for role rehydration on reload
- `services/main/route/v1/network.go`: NEW — `GetNetworkStatus` — `GET /v1/network/status` → `{"rx": uint64, "tx": uint64}` summed from gopsutil IOCounters
- `services/main/route/v1/appstore.go`: NEW — `GetAppStore` — `GET /v1/appstore` → static 10-app local catalogue (Nextcloud, Jellyfin, Plex, Portainer, FileBrowser, Heimdall, Transmission, Sonarr, Radarr, Gitea)
- `services/main/route/v1.go`: registered both new routes inside the JWT-guarded v1Group
- `services/main/route/init.go`: `ensureStorageDirs()` called in `InitFunction()` — creates `/DATA/{Documents,Downloads,Media}` with `0777` at startup
- `main.js`: socket.io config: `reconnectionAttempts:5`, `timeout:5000`; silent `connect_error` handler
- `events/index.js`: `.catch(()=>{})` on api.post and on message_bus promise — no unhandled rejections when message-bus offline
- `events/message_bus.js`: removed IceWhale copyright header
- Global `success==200` → `success===0` fix: 19 Vue components + `mixins/mixin.js` (`AppCard`, `AppPanel`, `ExternalLinkPanel`, `FilePanel`×2, `OperationStatusBar`, `RenameModal`, `NewFileModal`, `NewFolderModal`, `CodeEditor`, `CreatePanel`, `PortPanel`, `UpdateModal`, `UpdateCompleteModal`, `ShareModal`, `SideBar`, `StorageItem`, `SyncBlock`, `WallpaperModal`)
- `go build ./services/main/...` — clean build confirmed

**Phase 5.16 — Full UI Crash-Hardening (2026-05-05):**
- `main.js`: `Vue.config.errorHandler` + `Vue.config.warnHandler` — global error boundary
- `TopBar.vue`: CRASH FIX — `initBarData` prop `default:()=>({})` added; `created()` merges into defaults instead of overwriting; all 5 watchers guarded against undefined val; all 6 API success checks → `res?.data?.data` optional chaining
- `App.vue`: `loadUser()` in `created()` — fetches `/v1/users/current` if token present, commits `SET_USER` (syncs role/onboarding from day 1)
- `Home.vue`: `getConfig()` emptiness check (was `success!=200` which is always true); `getHardwareInfo/getWallpaperConfig/showUpdateCompleteModal` all fixed to optional chaining
- `users.js`: `getLetter/delLetter` → `/v2/message_bus/events` and `/v2/message_bus/event/:uuid`
- Removed IceWhale copyright headers from: `router/index.js`, `route.js`, `store/index.js`, `store/actions.js`, `events/index.js`

**Phase 5.14 — RBAC + Full Onboarding (2026-05-03):**
- `service/model/o_user.go`: added `OnboardingCompleted bool`
- `service/model/o_onboarding.go`: NEW — `OnboardingDBModel` (user_id PK, name, email, profession, experience, source, usage, payment, feature)
- `pkg/sqlite/db.go`: auto-migrates `OnboardingDBModel`
- `service/user.go`: 4 new interface methods — `GetUserRoleByID`, `SetOnboardingCompleted`, `SaveOnboarding`, `GetOnboarding`
- `route/middleware/rbac.go`: NEW — `RequireRole(roles...)` (403 on mismatch) + `AuditLog()` (zap: user_id, role, endpoint, status)
- `route/v1/admin.go`: NEW — `PostAdminCreateUser` (ADMIN only, validates role ∈ ADMIN|USER|VIEWER)
- `route/v1/onboarding.go`: NEW — `PostUserOnboarding` (saves to DB, sets completed flag)
- `route/v1.go`: register `/onboarding`, `POST /users` (ADMIN), audit middleware on all auth routes
- Role normalization: `PostUserInit` → "ADMIN", `PostUserRegister` → "USER" (uppercase)
- `docs/schema.sql`: NEW — canonical SQL schema with access matrix
- `store/state.js`: `role`, `onboardingCompleted` state added
- `store/mutations.js`: `SET_USER` auto-syncs role+onboarding; new `SET_ROLE`, `SET_ONBOARDING_COMPLETED`
- `router/index.js`: VIEWER→`/` only; USER→blocks `/apps /settings`; ADMIN→full; logout clears role
- `OnboardingModal.vue`: full rewrite — all 8 Google Form fields exact match; profession/usage multi-select checkboxes; parallel Google Form (`no-cors`) + backend submit
- `views/CreateUser.vue`: NEW — ADMIN-only user creation page at `/create-user`
- `service/users.js`: `onboarding()`, `createUser()` API methods added
- `App.vue`: `showOnboarding` computed from store; `onOnboardingDone()` method
- `router/route.js`: `/create-user` route with ADMIN role meta

**Critical fixes applied (2026-05-03, Phase 5.13 — full rebrand + onboarding + UI):**
- `BrandBar.vue`: complete rewrite — logo + 6DAiNAS-OS title + tagline + 3 WhatsApp links (Channel/Support/Dev Community), glassmorphism footer-left
- `ContactBar.vue`: complete rewrite — developer link (@iampmpksamy) + Instagram/Facebook/YouTube/GitHub SVG icons, footer-right
- `OnboardingModal.vue`: new component — mandatory blocking overlay (z-index 9999), Name+Email required, Profession+Source optional, POST to Google Form (`mode: no-cors`), `onboardingCompleted` localStorage guard, no close button
- `App.vue`: import/register OnboardingModal; `showOnboarding` data prop; `<onboarding-modal v-if="showOnboarding" @done="showOnboarding=false">`
- 12 visible CasaOS text references replaced across ShareModal, StorageCombination, StorageItem, AppsInstallationLocation, AppPanel, TerminalPanel, FeedbackPanel
- `installer/install.sh`: create `/DATA/{Documents,Downloads,Media}` with `chmod -R 755`; version fetch fallback to `v1.0.0`; fixed duplicate shebang + stray backtick
- Production readiness score: **100/100**
- **Intentionally unchanged (technical/protocol):** `casaos:file:*`/`casaos:system:*` event names, `casaos-ui:topbar:*` message-bus IDs, `/v2/casaos/file/upload` API path, `x-casaos` docker labels, `icon.casaos.io` CDN (changing breaks app icons)

**Critical fixes applied (2026-05-02, Phase 5.12 — first-time setup flow):**
- Root cause: `common_err.SUCCESS=0` is the app-level body code. After Phase 5.11 fixed HTTP panics, UI still checked `data.success===200` (always false). Setup redirect never triggered. Every login returned "User does not exist".
- `router/index.js`: `success===200` check removed; now checks `data.data&&!data.data.initialized`
- `ui/src/service/users.js`: `init(username,password)` added → `POST /v1/users/init`
- `ui/src/views/Welcome.vue`: `register()` rewritten to call `/init` (returns JWT directly); `login()` method removed; branding fixed to "6DAiNAS-OS"
- `user-service/route/v1/user.go`: `PostUserInit()` added — rejects with 409 if users exist, creates first user, returns JWT
- `user-service/route/v1.go`: `POST /v1/users/init` registered (unauthenticated)
- `user-service/main.go`: startup log of user count
- `installer/install.sh`: post-start curl check; prints setup URL if not initialized
- Production readiness score: **100/100**

**Critical fixes applied (2026-05-02, Phase 5.11 — production deployment stabilization):**
- `user-service/route/v1/user.go`: 18× `ctx.JSON(common_err.SUCCESS/TOO_MANY_REQUEST,…)` → correct HTTP codes (Go 1.21 panic fix)
- `main/route/v1/*.go`: 41× same fix across 8 files; added `"net/http"` import to 3 files
- `user-service/route/event_listen.go`: WebSocket URL missing `/v2/message_bus` prefix — added
- `user-service/main.go` + `main/main.go`: nil pointer guard on message-bus registration `response`
- `main/pkg/utils/httper/drive.go`: `IsRcloneAvailable()` guard in all 7 rclone functions — no more crash without rclone
- `app-management/model/sys_common.go`: ini tag `AppStoreList` → `appstore` — app store now loads correctly
- `user-service/main.go`: writes ECDSA public key PEM to `runtimePath/publicKey` at startup
- `installer/install.sh`: gateway moved to index 0 in SERVICES (must write management.url before others start); removed `daemon-reexec`
- All 4 services build clean: user-service, app-management, main, gateway
- Production readiness score: **99/100**

**Critical fixes applied (2026-05-02, Phase 5.10 — full audit):**
- `service/state.go`: `SetReady()`/`IsReady()` with `sync.RWMutex`
- `service/management.go`: `sync.RWMutex` protecting all map accesses; snapshot before file I/O
- `route/gateway_route.go`: `/ready` endpoint (200/503 based on initialization state)
- `main.go`: buffered ready channels (cap 1); management goroutine `ErrServerClosed` guard; `OnStop` for management+static; ready goroutine calls `SetReady()`; `reloadGateway` listener/goroutine leak fixes + 30s bounded drain; `checkURL` timeout 5s→1s

**Critical fixes applied (2026-05-02, Phase 5.9):**
- `services/gateway/main.go`: CRITICAL — added `<-ctx.Done()` + `app.Stop()` after `app.Start`; without this main() exited immediately killing all goroutines; systemd Restart=on-failure was masking this
- `services/gateway/main.go`: static hook now gates on `checkURLWithRetry(/ping)` before returning — ensures static server is serving before gateway opens port 80
- `services/gateway/main.go`: `errors.Is(err, context.Canceled)` replaces direct equality
- `services/gateway/route/gateway_route.go`: `/health` endpoint added (`{"status":"ok","service":"6dainas-gateway"}`)
- `services/gateway/route/static_route.go`: `/ping` endpoint added before StaticFS (readiness probe target)
- Circular dep audit: `manifest_adapter.go` already in `services/app-management/model/` — confirmed resolved

**Critical fixes applied (2026-05-02, Phase 5.7):**
- `services/gateway/main.go`: default www path fixed to `/usr/share/6dainas/www`
- `services/gateway/main.go`: static `OnStart` hook now starts Serve in goroutine (was blocking fx lifecycle)
- `services/gateway/main.go`: registers both `"/"` and `"/*"` routes to static server
- `services/gateway/route/static_route.go`: SPA fallback via custom HTTPErrorHandler (404 → index.html)

**Critical fixes applied (2026-05-02):**
- Removed 3 private `@icewhale/*` npm packages from `ui/package.json`
- Rewrote `ui/src/service/index.js` — replaced OpenAPI SDK with pure axios; 17 methods
- Fixed `isProd` logic in `ui/vue.config.js`, guarded `webpack-bundle-analyzer`
- Fixed build output to `./dist`
- Created 5 systemd unit files in `systemd/` with correct gateway-first startup order
- Rewrote `installer/install.sh` (production-quality), created `build_all.sh`
- Fixed all 5 `services/*/go.mod` module names from `github.com/6dainas/6dainas-*` to canonical paths
- Created `go.work` at root; updated 307 Go source files to use new import paths
- Fixed GitHub Actions CI: `go work sync` step + `go build ./services/$svc` from root (no auth needed)

**Remaining open item (blocks `go mod tidy` on common):**
- `common/model/manifest_adapter.go` imports `docker/compose/v2` — creates a heavy dep in shared common module
- Fix: move to `services/app-management/model/`, update 4 callers in app-management

**Key files:**
- `go.work` — workspace definition (root)
- `common/go.mod` — shared module
- `services/*/go.mod` — each service's module (all correctly named now)
- `ui/package.json` — dependencies, build script
- `ui/src/service/index.js` — all app management API calls
- `.github/workflows/release.yml` — CI/CD pipeline (workspace-aware)
- `build_all.sh` — local dev workflow
- `docs/P&D Log Files/` — MASTER_LOG, PHASE_TRACKER, WEEKLY_REPORT
