# 6DAiNAS-OS — Master Development Log

> **Project:** CasaOS → 6DAiNAS-OS rebranding and standalone build  
> **Maintainer:** iampmpksamy  
> **Log started:** 2026-05-02  
> **Status:** 🟢 Phase 5 Complete — UI + Backend + Systemd all fixed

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

## Pending Work

| # | Task | Priority | Status |
|---|------|----------|--------|
| P-01 | ~~Create systemd service files~~ | HIGH | ✅ Done |
| P-02 | Update `message_bus.build.js` paths for 6DAiNAS-OS | MEDIUM | Open |
| P-03 | Full integration test on real hardware / VM | HIGH | Open |
| P-04 | Replace `iconfonts-casaos` with 6DAiNAS-OS icon font | LOW | Open |
| P-05 | Evaluate Vue 2 → Vue 3 migration | LOW | Open |
| P-06 | Add CI smoke-test on non-tag push (PR builds) | MEDIUM | Open |
| P-07 | Security hardening: CSP headers, systemd sandboxing | MEDIUM | Open |

---

*Log maintained by Claude Code (claude-sonnet-4-6)*
