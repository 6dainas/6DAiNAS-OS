# 6DAiNAS-OS — Phase Tracker

> Tracks high-level phases of the CasaOS → 6DAiNAS-OS rebuild.  
> Last updated: **2026-05-02 (Phase 5.6 complete)**

---

## Phase Overview

| Phase | Name | Status | Start | Completed |
|-------|------|--------|-------|-----------|
| 1 | Project Audit & Analysis | ✅ Complete | 2026-05-02 | 2026-05-02 |
| 2 | UI Build System Fix | ✅ Complete | 2026-05-02 | 2026-05-02 |
| 3 | Service Layer Refactor | ✅ Complete | 2026-05-02 | 2026-05-02 |
| 4 | CI/CD Pipeline (initial) | ✅ Complete | 2026-05-02 | 2026-05-02 |
| 5 | Backend & Systemd Integration | ✅ Complete | 2026-05-02 | 2026-05-02 |
| 5.5 | Monorepo Conversion & CI Fix | ✅ Complete | 2026-05-02 | 2026-05-02 |
| 5.6 | Common Package Implementations | ✅ Complete | 2026-05-02 | 2026-05-02 |
| 6 | Integration Testing | 🔴 Not started | — | — |
| 7 | Release Packaging | 🔴 Not started | — | — |
| 8 | Production Hardening | 🔴 Not started | — | — |

---

## Phase 1 — Project Audit & Analysis ✅

**Goal:** Understand the full state of the codebase before making changes.

- [x] Full directory tree documented
- [x] All broken dependencies identified
- [x] OpenAPI spec paths verified against backend source
- [x] CI failure root causes identified
- [x] Vue config logic bugs identified
- [x] Backend go.mod / go.sum status verified for all 5 services

---

## Phase 2 — UI Build System Fix ✅

**Goal:** Make `pnpm install && pnpm build` succeed with zero errors.

- [x] Remove `@icewhale/casaos-appmanagement-openapi`
- [x] Remove `@icewhale/casaos-openapi`
- [x] Remove `@icewhale/icewhale-files-openapi`
- [x] Fix build output to `./dist`
- [x] Decouple `message_bus.build.js` from main build

**Verify:** `cd ui && pnpm install && pnpm build` → `dist/index.html`

---

## Phase 3 — Service Layer Refactor ✅

**Goal:** Remove private OpenAPI SDK; replace with clean axios abstraction.

- [x] Rewrite `ui/src/service/index.js`
- [x] 17 methods mapped to `openapi.yaml` spec
- [x] Export shape `{ appManagement, appGrid, appCompose }` preserved

---

## Phase 4 — CI/CD Pipeline ✅

**Goal:** Full-stack CI/CD that produces correct release archives.

### Initial fix (2026-05-02, session 1)
- [x] Copy UI from `ui/dist/` only
- [x] Safe systemd copy (guarded)

### Phase 5 rebuild (2026-05-02, session 2)
- [x] Release archive uses FHS layout (`etc/systemd/system/`, `etc/6dainas/`, `usr/bin/`)
- [x] Config samples staged per service
- [x] Shell helpers staged from `services/main/build/`
- [x] Build flags: `-trimpath`, `-s -w`, git commit injection
- [x] `generate_release_notes: true` for changelog

---

## Phase 5 — Backend & Systemd Integration ✅ Complete (via 5.1–5.6)

**Goal:** All 5 services have correct systemd units, proper startup ordering, and a working installer.

### 5.1 — Backend Verification

All services verified:

| Service | go.sum | Config | Binary (CI) |
|---------|--------|--------|-------------|
| gateway | ✅ | `gateway.ini.sample` | `6dainas-gateway` |
| message-bus | ✅ | `message-bus.conf.sample` | `6dainas-message-bus` |
| user-service | ✅ | `user-service.conf.sample` | `6dainas-user-service` |
| app-management | ✅ | `app-management.conf.sample` + `env` | `6dainas-app-management` |
| main | ✅ | `6dainas.conf.sample` | `6dainas-main` |

### 5.2 — Systemd Service Files ✅

Canonical service files created in `systemd/` (project root, picked up by CI).

**Startup chain (revised — gateway first):**
```
network.target
    └── 6dainas-gateway   ← STARTS FIRST (writes management.url)
            └── 6dainas-message-bus
                    ├── 6dainas-user-service
                    └── 6dainas-app-management  [also Wants=docker.service]
                            └── 6dainas-main
```

**Critical bug fixed (Phase 5 revision):** Original Phase 5 systemd files put gateway LAST.
Code analysis proved gateway must be FIRST — it writes `/var/run/6dainas/management.url` which
all other services read via `external.NewManagementService()` on startup. Without the file,
every other service panics immediately. All 5 service files and startup scripts corrected.

**Binary naming standardised:** All use `6dainas-<service>` pattern. `main` → `6dainas-main` (previous `6dainas` name from CasaOS dropped).

### 5.3 — Installer ✅

`installer/install.sh` fully rewritten:
- Root check, colour output, error handling (`set -euo pipefail`)
- GitHub API for latest release resolution
- Creates all runtime directories (`/var/{lib,log,run}/6dainas`, `/etc/6dainas`)
- Seeds config from `.sample` files without overwriting existing live config
- Enables and starts all 5 services in dependency order
- Prints per-service status and log hints at the end

### 5.4 — Local Dev Workflow ✅

`build_all.sh` created at project root:
```
./build_all.sh              build everything
./build_all.sh services     Go binaries only
./build_all.sh ui           Vue UI only
sudo ./build_all.sh run     build → install → start
./build_all.sh status       service health
./build_all.sh logs         journal tail
./build_all.sh test         HTTP smoke tests
```

---

## Phase 5.5 — Monorepo Conversion & CI Fix ✅ Complete

**Goal:** Eliminate GitHub Actions `fatal: could not read Username` error caused by Go trying
to fetch non-existent private module paths from the internet.

- [x] Create `go.work` at repo root listing all 6 modules (common + 5 services)
- [x] Rename all 5 service modules: `github.com/6dainas/6dainas-*` → `github.com/iampmpksamy/6dainas-os/services/*`
- [x] Update all internal import paths in 307 Go source files
- [x] Fix GitHub Actions: build from workspace root (`go build ./services/$svc`), add `go work sync` step
- [x] Fix `build_all.sh`: workspace-aware builds from root
- [x] Verified: `grep -r '"github.com/6dainas/6dainas-"' services/ --include="*.go"` → 0 results

**Final module layout:**
```
go.work
├── common/                    → github.com/iampmpksamy/6dainas-os/common
└── services/
    ├── gateway/               → github.com/iampmpksamy/6dainas-os/services/gateway
    ├── message-bus/           → github.com/iampmpksamy/6dainas-os/services/message-bus
    ├── user-service/          → github.com/iampmpksamy/6dainas-os/services/user-service
    ├── app-management/        → github.com/iampmpksamy/6dainas-os/services/app-management
    └── main/                  → github.com/iampmpksamy/6dainas-os/services/main
```

**Remaining open item:** Circular dependency in `common/model/manifest_adapter.go` (imports
`docker/compose/v2` in the shared common module). This blocks `go mod tidy` on common.
Fix: move `manifest_adapter.go` to `services/app-management/` and update 4 callers.

---

## Phase 5.6 — Common Package Implementations ✅ Complete

**Goal:** Provide compilable implementations for every function imported from
`github.com/iampmpksamy/6dainas-os/common` across all 5 services.
Stubs replaced with minimal working code — no external API calls, no runtime crashes, stdlib only where possible.

- [x] `common/go.mod` — removed unused `compose-spec/compose-go`; bumped zap to 1.27
- [x] `common/utils/file/file.go` — complete rewrite: 22 functions (was 2 stubs); stdlib only
- [x] `common/utils/common_err` — 16 new error codes (10014–10029) + `GetMsg()` entries
- [x] `common/utils/port` — fixed `IsPortAvailable(int, string)` signature; added `GetAvailablePort`, `ListPortsInUse`
- [x] `common/utils/random` — added `RandomString(n, includeSpecial)` and `Name(interface{})` (Moby-style)
- [x] `common/utils/exec` — added `Command()` returning `*exec.Cmd`
- [x] `common/utils/ssh` — added `WsReadWriter` interface, `WsWriterCopy`, `WsReaderCopy`
- [x] `common/utils/systemctl` — added `IsServiceEnabled`, `ListServices`
- [x] `common/utils/logger` — added `var DebugMode = false`; wired into `LogInit`
- [x] `common/utils/jwt` — added `JWKSHandler([]byte) http.Handler`

**Pre-build prerequisite (one-time):**
```bash
go work sync    # from repo root — generates go.work.sum + populates each module's go.sum
```

**Remaining open item (from Phase 5.5):** Circular dep in `common/model/manifest_adapter.go`
still blocks `go mod tidy` on `common`. Fix: move to `services/app-management/` and update 4 callers.

---

## Phase 6 — Integration Testing 🔴 Not Started

**Goal:** Verify full stack on real hardware.

- [ ] Provision Ubuntu 22.04 VM (clean)
- [ ] Run `curl -fsSL .../install.sh | sudo bash`
- [ ] Verify login flow → dashboard loads
- [ ] Verify app store populates
- [ ] Install a test app (e.g. Jellyfin)
- [ ] Verify Socket.IO message bus connects in browser console
- [ ] Verify app start/stop controls work

---

## Phase 7 — Release Packaging 🔴 Not Started

**Goal:** First official tag and production-grade release.

- [ ] Tag `v1.0.0-alpha`
- [ ] CI builds all 5 binaries + UI
- [ ] Release archive passes structural check
- [ ] `install.sh` runs cleanly on fresh Ubuntu 22.04
- [ ] Smoke test all endpoints post-install

---

## Phase 8 — Production Hardening 🔴 Not Started

**Goal:** Security, stability, and branding completeness.

- [ ] systemd sandboxing: `ProtectSystem=strict`, `PrivateTmp=true`, etc.
- [ ] CSP headers in gateway config
- [ ] Replace `iconfonts-casaos` with rebranded font
- [ ] `message_bus.build.js` — update output paths for 6DAiNAS-OS
- [ ] Vue 2 → Vue 3 migration assessment
- [ ] Bundle size audit and code splitting review
- [ ] CI PR smoke build (non-tag trigger)

---

## Decision Log

| Date | Decision | Rationale |
|------|----------|-----------|
| 2026-05-02 | Axios adapter in single `index.js` | No complexity gain from splitting; component APIs intact |
| 2026-05-02 | Remove `message_bus.build.js` from main build | CasaOS output paths; kept as `build:messagebus` |
| 2026-05-02 | Binary: `6dainas-main` not `6dainas` | Consistent naming with all other services; simpler CI |
| 2026-05-02 | Release archive: FHS layout under `release/` | `cp release/* /` lands files in correct system paths |
| 2026-05-02 | `Restart=on-failure` not `always` | Prevents restart storm on config errors; safer for production |
| 2026-05-02 | `Wants=docker.service` not `Requires` | app-management can start without Docker if daemon initialises late |
| 2026-05-02 | `WsReadWriter` interface in common/ssh, not gorilla import | Avoids adding gorilla/websocket as a transitive dep to every service that imports common |
| 2026-05-02 | Removed `compose-spec/compose-go` from common/go.mod | Nothing in common imports it; keeping it was adding a heavy transitive dep tree to all consumers |
| 2026-05-02 | `ListPortsInUse` reads `/proc/net/tcp` directly | Avoids `ss`/`netstat` subprocess; returns empty slices gracefully on non-Linux |
| 2026-05-02 | `Name()` uses crypto/rand not math/rand | Random names used for container naming — crypto/rand avoids predictable sequences |

---

*Tracker maintained by Claude Code (claude-sonnet-4-6)*
