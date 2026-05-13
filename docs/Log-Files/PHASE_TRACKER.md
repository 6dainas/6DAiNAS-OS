# 6DAiNAS-OS — Phase Tracker

> Tracks high-level phases of the upstream CasaOS rebuild & 6DAiNAS-OS evolution.  
> Last updated: **2026-05-11**

---

## Phase Overview

| Phase | Name | Status | Date | Summary |
|-------|------|--------|------|---------|
| Pre-1 | Environment Setup | ✅ Complete | 2026-05-11 | Docker 29.4.3 installed, pnpm 9.0.6 via Corepack |
| 0 | Monorepo Consolidation | ✅ Complete | 2026-05-11 | 11 CasaOS repos → single git subtree monorepo |
| 1 | Build Stabilization | ✅ Complete | 2026-05-11 | All 7 Go services + UI built, Docker validated |
| 2 | Runtime Stabilization | ✅ Complete | 2026-05-11 | 3 critical bugs fixed, 6 scripts, Docker dev env |
| 3 | Controlled Rebranding | ✅ Complete | 2026-05-11 | Full 6DAiNAS-OS branding, 0 CasaOS leaks |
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

### Phase 4: Enterprise Hardening 🔲

Not started. Planned sub-phases:

| Sub-Phase | Scope |
|-----------|-------|
| 4A | HTTPS/TLS, rate limiting, CORS, CSP, JWT hardening, Docker socket proxy |
| 4B | GitHub Actions CI/CD, integration tests, automated builds |
| 4C | Prometheus metrics, Grafana dashboards, alerting rules |
| 4D | Network service discovery, multi-node, plugin API |
