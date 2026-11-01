# Security hardening missing from the shipping code (issue #8)

> **Date:** 2026-11-01 · **Tracking:** [#8](https://github.com/6dainas/6DAiNAS-OS/issues/8) · **Related:** [`2026-11-Repository-Audit.md`](2026-11-Repository-Audit.md)

## What happened

`main` is the result of merge `0bce40d` ("merge: preserve personal repository history"), whose two parents are:

- `1eb052c` — the organisation baseline: the upstream-CasaOS rebuild with `services/core-api`, `storage-service`, `apps/ui`, … This is the tree that ships.
- `8a52955` — the older personal-repository history: a different architecture (`services/main`, `local-storage`, `job-engine`, `analytics`, `ui/`, `caddy/`, top-level `systemd/`), 2,360 files.

The merge kept the first parent's files. All of `8a52955`'s history is reachable from `main`, but **none of its files are in the shipping tree**. MASTER_LOG's security entries from 2026-05-06/07 describe work done in `8a52955`, so they read as done while the code that users run doesn't have them.

## Result of re-checking all 44 MASTER_LOG "Security" rows

| | Rows |
|---|---|
| ✅ In shipping code | 3 (bcrypt hashing, MD5→bcrypt upgrade, `AllowCredentials:false`) |
| ⚠️ Fixed on `fix/audit-p0`, not yet on `main` | 1 (loopback auth skip, [#4](https://github.com/6dainas/6DAiNAS-OS/issues/4)) |
| ➖ Not applicable (endpoint doesn't exist) | 2 |
| ❌ Not in shipping code | 38 |

Each row in [`MASTER_LOG.md`](../Log-Files/MASTER_LOG.md) now carries its re-checked status and the issue that tracks the missing work.

## Claim by claim

| Log rows | Claimed hardening | Where it lived in `8a52955` | Status in shipping code | Tracked by |
|---|---|---|---|---|
| 240–241 | bcrypt password hashing (cost 12) with MD5→bcrypt upgrade on login | `services/user-service/pkg/utils/encryption/bcrypt_helper.go` | ✅ In shipping code | — |
| 243 | CORS `AllowCredentials: false` | all route files | ✅ In shipping code (origins still `*`) | [#19](https://github.com/6dainas/6DAiNAS-OS/issues/19) |
| 242 | No auth skip for local IPs in user-service | `services/user-service/route/v1.go` (v2.go still had it) | ⚠️ Partial in 8a52955 too; removed from **all** services on `fix/audit-p0` | [#4](https://github.com/6dainas/6DAiNAS-OS/issues/4) |
| 102, 256, 257, 254 | Services run as a `6dainas` user with systemd sandboxing (UMask, NoNewPrivileges, ProtectSystem…); installer creates/removes the user | `systemd/*.service` (8 units), `install.sh`, `installer/uninstall.sh` | ❌ Not shipped | [#24](https://github.com/6dainas/6DAiNAS-OS/issues/24) |
| 108, 269–270, 272–280 | httpOnly cookie auth, TokenStorage, logout endpoint, CSRF double-submit | `services/user-service/route/v1.go`, `ui/src/utils/auth.js`, `ui/src/utils/authManager.js` | ❌ Not shipped | [#18](https://github.com/6dainas/6DAiNAS-OS/issues/18) [#46](https://github.com/6dainas/6DAiNAS-OS/issues/46) |
| 112 | Structured audit logging (`AuditLog()`) | `services/user-service/route/middleware/rbac.go` | ❌ Not shipped | [#62](https://github.com/6dainas/6DAiNAS-OS/issues/62) |
| 244 | Avatar handler returns errors instead of `log.Fatal` | `services/user-service/route/v1/user.go` | ❌ Not shipped | [#54](https://github.com/6dainas/6DAiNAS-OS/issues/54) |
| 245 | Per-IP login rate limiting | `services/user-service/route/v1/user.go` (`getLoginLimiter`) | ❌ Not shipped | [#35](https://github.com/6dainas/6DAiNAS-OS/issues/35) |
| 246 | SQLite WAL mode in user-service | `services/user-service/pkg/sqlite/db.go` | ❌ Not shipped | [#53](https://github.com/6dainas/6DAiNAS-OS/issues/53) |
| 247, 253 | Security response headers / CSP / X-Frame-Options | `services/user-service/route/v1.go`, `services/gateway/route/static_route.go` | ❌ Not shipped | [#19](https://github.com/6dainas/6DAiNAS-OS/issues/19) |
| 248 | `GET /v1/users/name` behind auth | — (reverted inside 8a52955: "login UI needs this") | ❌ Never in place | [#35](https://github.com/6dainas/6DAiNAS-OS/issues/35) |
| 250, 252 | UI token-refresh race reset; no `user_id` fallback to 1 | `ui/src/utils/authManager.js` (state machine) | ❌ Not shipped | [#46](https://github.com/6dainas/6DAiNAS-OS/issues/46) |
| 251 | Guard `JSON.parse` of `networkStorage` | `ui/src/store/state.js` | ❌ Not shipped | [#47](https://github.com/6dainas/6DAiNAS-OS/issues/47) |
| 258, 261, 262, 268, 271 | Update script v2: PID lock, disk pre-flight, safe extraction, GPG verify, atomic swap, boot recovery service | `scripts/6dainas-update.sh`, `scripts/6dainas-update-recover.sh`, `systemd/6dainas-recovery.service` | ❌ Not shipped | [#12](https://github.com/6dainas/6DAiNAS-OS/issues/12) [#27](https://github.com/6dainas/6DAiNAS-OS/issues/27) |
| 259 | `govulncheck` in the release workflow | `.github/workflows/release.yml` | ❌ Not shipped | [#13](https://github.com/6dainas/6DAiNAS-OS/issues/13) |
| 263 | Signed releases (Ed25519 signing key) | `.github/workflows/release.yml`, `scripts/generate-signing-key.sh` | ❌ Not shipped | [#12](https://github.com/6dainas/6DAiNAS-OS/issues/12) |
| 265–267 | Caddy TLS reverse proxy (HTTPS, HSTS) | `caddy/Caddyfile`, `systemd/6dainas-caddy.service`, `installer/setup-caddy.sh` | ❌ Not shipped | [#36](https://github.com/6dainas/6DAiNAS-OS/issues/36) |
| 281–282 | Gateway per-IP rate limits and 50 MB body limit | `services/gateway/route/static_route.go`, `management_route.go` | ❌ Not shipped | [#16](https://github.com/6dainas/6DAiNAS-OS/issues/16) [#35](https://github.com/6dainas/6DAiNAS-OS/issues/35) |
| 249, 255 | bcrypt for admin-created users / first-run init | `services/user-service/route/v1/admin.go`, `user.go` (`PostUserInit`) | ➖ N/A — those endpoints don't exist in shipping code | — |
| Sprint 27 (feature) | RBAC engine (roles, permissions) | `common/runtime-security/rbac.go`, `services/user-service/route/middleware/rbac.go` | ❌ Not shipped | [#17](https://github.com/6dainas/6DAiNAS-OS/issues/17) |
| Sprint 27 (feature) | Atomic OTA v2 with SHA256 + Ed25519 verification and rollback | `scripts/6dainas-ota-v2.sh` | ❌ Not shipped | [#12](https://github.com/6dainas/6DAiNAS-OS/issues/12) |
| Sprint 26 (feature) | Ed25519-signed app-store catalogue | `installer/appstore/manifest.go`, `installer/cloudflare-appstore-worker.js` | ❌ Not shipped | [#14](https://github.com/6dainas/6DAiNAS-OS/issues/14) |

Method: each claim was matched to the code it describes and searched for with `git grep` in `8a52955` and in the shipping tree; ambiguous matches were read by hand.

## How to use `8a52955` from here

- **Don't merge or check out its tree.** Its service layout differs from what ships (`services/main` vs `services/core-api`, `local-storage` vs `storage-service`, `ui/` vs `apps/ui`), so a merge would replace the working system.
- **Port feature by feature, under the issue listed above**, using the old files as reference: `git show 8a52955:<path>`, e.g. `git show 8a52955:scripts/6dainas-ota-v2.sh`.
- **Add a regression test with every port.** The hardening was lost silently once; tests are what keep it in place.
- **Only log work as done once it's on `main`.** Use the commit or PR link as the proof in MASTER_LOG.
