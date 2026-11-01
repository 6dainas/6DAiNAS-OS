# 6DAiNAS-OS Repository Audit — November 2026

> **Date:** 2026-11-01
> **Scope:** whole repository at `ui-v2.0` @ `780dea5` (= `main` @ `0bce40d` plus the UI 2.0 dashboard commits). Backend, installer, CI and production UI are identical to `main`.
> **Method:** four parallel read-only reviews (backend security; installer, CI and app catalog; backend stability; both frontends), followed by manual re-verification of every Critical finding and the most severe High findings in the source. Builds, `go vet`, `go test -race`, frontend lint/test/build and `pnpm audit` were run in a sandbox. Two backend bugs (message-bus auth bypass, loopback trust) and three crash/hang bugs (gateway map race, message-bus deadlock and race) were reproduced with proof-of-concept tests.
> **Tracking:** 63 GitHub issues ([#1–#63](https://github.com/6dainas/6DAiNAS-OS/issues?q=label%3Aaudit-2026-11)) labelled `audit-2026-11`, a priority label (`P0-critical` … `P3-low`) and area labels, grouped into milestones by phase. A live status board is at https://claude.ai/artifact/7vx2vRrDjJMkQJMZxD27p6 (private; share it from its Share menu).

## Scores (out of 10)

| Area | Score | Summary |
|------|-------|---------|
| **Overall readiness** | **2.9** | Average of the nine area scores below. |
| Backend security | 3 | Unauthenticated LAN attackers can bypass message-bus auth, write to every Samba share as root, and claim the first admin on a fresh install. Loopback callers skip auth everywhere. |
| Installer & supply-chain security | 3 | HTTPS-only downloads with retries, but nothing is signed, the root installer is served live from `main`, and the default app stores are third-party and unpinned. |
| Frontend security | 2 | The build embeds the build machine's environment in public JS; a link-triggered XSS on an unauthenticated route; HTML-rendering toasts fed by app-store data; 2 critical + 93 high npm advisories. |
| Backend stability | 4 | All 8 Go modules build and most tests pass, but the gateway and message bus can crash or deadlock, and core-api reads past a struct every 5 seconds. |
| Backend reliability | 3 | No graceful shutdown, one-shot service registration, non-atomic config/fstab writes, ignored DB errors, 0.6–19% test coverage. |
| Install & upgrade reliability | 2 | Every network install and update currently fails at the checksum step; upgrades aren't transactional and the documented rollback paths don't work. |
| Production UI stability | 3 | Tests and build pass, but lint is broken, the "production" build runs in development mode, and a failed token refresh hangs the session. |
| UX quality | 4 | Polished visuals and full key coverage across 31 locales; duplicate Settings, missing error states and weak keyboard/screen-reader support. |
| UI 2.0 readiness | 2 | Clean architecture and tokens, but a static fixture shell: about 22 inert controls, no auth, no live APIs, not served by the gateway. |

Roll-ups shown on the board: **Security 2.7**, **Stability 3.5** (backend + production UI), **Reliability 2.5** (backend + install/upgrade), **UX 4.0**, **UI 2.0 readiness 2.0**.

## Fix first (P0)

These are exploitable from the LAN without credentials, break every installation, or crash core services. Security items come first.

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
| REL-01 | P0 | Critical | Network installs and updates always fail at the checksum check | [#9](https://github.com/6dainas/6DAiNAS-OS/issues/9) |
| REL-08 | P0 | Critical | Gateway route table has no lock and can crash the whole UI and API | [#10](https://github.com/6dainas/6DAiNAS-OS/issues/10) |
| REL-09 | P0 | Critical | core-api reads past the end of a struct every 5 seconds (likely cause of BUG-003 crashes) | [#11](https://github.com/6dainas/6DAiNAS-OS/issues/11) |

## All tasks by phase

### Phase 4A — Security & Auth Hardening (27 tasks; P0: 8 · P1: 13 · P2: 6)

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

### Phase 4B — CI/CD & Testing Automation (5 tasks; P1: 2 · P2: 2 · P3: 1)

GitHub milestone: [Phase 4B — CI/CD & Testing Automation](https://github.com/6dainas/6DAiNAS-OS/milestone/2)

| ID | Priority | Severity | Task | Issue |
|----|----------|----------|------|-------|
| SEC-10 | P1 | High | Harden the release workflow and update the Go toolchain | [#13](https://github.com/6dainas/6DAiNAS-OS/issues/13) |
| CI-01 | P1 | High | Run CI on every push and pull request, and protect main | [#28](https://github.com/6dainas/6DAiNAS-OS/issues/28) |
| REL-04 | P2 | Medium | Release pipeline: fail on missing artifacts, correct prerelease flags, supported architectures | [#42](https://github.com/6dainas/6DAiNAS-OS/issues/42) |
| CI-02 | P2 | Medium | Raise backend test coverage and separate network-dependent tests | [#56](https://github.com/6dainas/6DAiNAS-OS/issues/56) |
| CLN-01 | P3 | Low | Remove committed binaries and fix the dev tooling | [#59](https://github.com/6dainas/6DAiNAS-OS/issues/59) |

### Phase 4C — Monitoring & Observability (2 tasks; P2: 1 · P3: 1)

GitHub milestone: [Phase 4C — Monitoring & Observability](https://github.com/6dainas/6DAiNAS-OS/milestone/6)

| ID | Priority | Severity | Task | Issue |
|----|----------|----------|------|-------|
| OBS-01 | P2 | Medium | Fix the health endpoint broken by the rebrand and add /healthz | [#55](https://github.com/6dainas/6DAiNAS-OS/issues/55) |
| GAP-02 | P3 | Medium | Core NAS features: RAID/pool health, SMART alerts, scheduled backups, metrics, audit log | [#62](https://github.com/6dainas/6DAiNAS-OS/issues/62) |

### Phase 4E — Install & Upgrade Reliability (8 tasks; P0: 1 · P1: 2 · P2: 4 · P3: 1)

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

### Phase 4F — Production UI Stability & UX (7 tasks; P1: 1 · P2: 5 · P3: 1)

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

### Phase 4G — Backend Stability & Data Integrity (11 tasks; P0: 2 · P1: 5 · P2: 3 · P3: 1)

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

### Phase 5 — UI 2.0 Integration (3 tasks; P2: 3)

GitHub milestone: [Phase 5 — UI 2.0 Integration](https://github.com/6dainas/6DAiNAS-OS/milestone/5)

| ID | Priority | Severity | Task | Issue |
|----|----------|----------|------|-------|
| V2-01 | P2 | Medium | Serve UI 2.0 from the gateway and package it in releases | [#50](https://github.com/6dainas/6DAiNAS-OS/issues/50) |
| V2-02 | P2 | Medium | Finish UI 2.0 Milestone 1: inert controls, drawer focus, states, visual tests | [#51](https://github.com/6dainas/6DAiNAS-OS/issues/51) |
| V2-03 | P2 | Medium | Close UI 2.0 Milestone 0 decisions before API integration | [#52](https://github.com/6dainas/6DAiNAS-OS/issues/52) |


## Important context

- **Security fixes in MASTER_LOG are not in the code ([#8](https://github.com/6dainas/6DAiNAS-OS/issues/8)).** Merge `0bce40d` joined this tree with an older history (`8a52955`) but kept only this tree's files. Hardening that MASTER_LOG records as done — JWT skipper removal (Rem.1), per-IP rate limiting, CSP/X-Frame-Options, `User=6dainas`, Ed25519-verified OTA, an RBAC engine — exists only in `8a52955`. Treat those entries as not shipped until each is ported and tested.
- **BUG-003 likely has an in-repo cause ([#11](https://github.com/6dainas/6DAiNAS-OS/issues/11)).** `services/core-api/route/periodical.go:32` casts a 96-byte gopsutil struct to a 120-byte local type every 5 seconds, which fits the "found pointer to free object" crash better than a Go runtime bug. Not yet proven.
- **The live installer is broken today ([#9](https://github.com/6dainas/6DAiNAS-OS/issues/9)).** `install.6dainas.cloud` serves `install.sh` from `main`, and its checksum lookup can never match what CI publishes. v0.6.0-beta.4 also failed to publish (Actions artifact quota), so beta.3 is still the latest release.
- **Unverified items** are marked in each issue. Notably: the `/launch` XSS ([#7](https://github.com/6dainas/6DAiNAS-OS/issues/7)) was traced statically but not run in a browser, and dependency CVEs were not confirmed with `govulncheck` (the sandbox refused to run it); [#13](https://github.com/6dainas/6DAiNAS-OS/issues/13) adds it to CI.

## Build and test results

| Module / app | Build | Vet / lint | Tests | Coverage |
|--------------|-------|------------|-------|----------|
| pkg/platform | OK | 0 | 6 pass | 96.0% |
| apps/cli | OK | 0 | none | 0% |
| services/gateway | OK | 0 | 9 pass | 19.3% |
| services/message-bus | OK | 0 | 14 pass, 1 flaky (`TestUpdateProgress`) | 10.8% |
| services/user-service | OK | 0 | 2 pass | 0.6% |
| services/storage-service | OK | 0 | 9 pass | 3.3% |
| services/core-api | OK | **2** (copylocks in `service/notify.go`) | 7 pass, 1 env failure | 1.2% |
| services/app-management | OK | 0 | 9 pass, 2 env failures, 1 hang on failed download | 5.8% |
| apps/ui (Vue 2.7) | OK* | **fails** (172 parser errors: babel-eslint 10 vs eslint 8.57) | 11 pass (1 spec file) | n/a |
| apps/ui-v2.0 (Vue 3) | OK | typecheck OK | 3 pass | n/a |

\* With install scripts disabled the build needs a workaround for `@vue-office/docx`; a normal install should build. `pnpm audit --prod` on apps/ui: 2 critical, 93 high, 114 moderate, 26 low.

## NAS capability matrix

| Capability | Status | Notes |
|------------|--------|-------|
| RAID / pool health | Missing | No mdadm/ZFS/btrfs code; `raid_status` events are never produced. |
| Storage pooling | Partial | mergerfs support exists, but the installer doesn't ship mergerfs, so merge returns 503. |
| SMART monitoring | Partial | On-demand only, cached 24 h, errors swallowed; no schedules, thresholds or alerts. |
| Scheduled backups / snapshots | Missing | Only the manual `scripts/backup.sh`. |
| Notifications / alerts | Partial | In-UI only; no email, webhook or push. |
| Metrics endpoint | Missing | No Prometheus endpoint (Phase 4C). |
| Health / readiness | Partial | Gateway `/ping`; services health endpoint broken by the rebrand ([#55](https://github.com/6dainas/6DAiNAS-OS/issues/55)). |
| Audit log | Missing | |
| Config backup / restore | Partial | Script and migration tarballs only; no API/UI. |
| Multi-user / roles | Partial | Multiple accounts, but every user is admin and nothing checks roles ([#17](https://github.com/6dainas/6DAiNAS-OS/issues/17)). |
| Log rotation / export | Exists | lumberjack rotation (but `MaxAge: 1` deletes logs after a day) and zip export. |
| Disks, SMB shares, cloud drives, Docker apps | Exist | With the security issues listed above. |

## App catalog risk (162 bundled compose apps)

| Risk | Apps |
|------|------|
| `privileged: true` | 8 |
| `network_mode: host` | 15 |
| Docker socket mounted | 6 |
| `cap_add: SYS_ADMIN` | 3 |
| Password literally `casaos` | 11 |
| Static signing secret shared by every install | 13 |
| Any literal credential | 34 |
| `:latest` / floating / untagged image | 23 |
| Digest-pinned image | 2 |

The bundled catalog is never packaged into releases; installs use third-party stores instead ([#14](https://github.com/6dainas/6DAiNAS-OS/issues/14)).

## What's already done well

- Passwords use bcrypt (cost 12) with MD5 hashes upgraded on login; JWTs are ES256 with algorithm checks and in-memory keys rotated every boot; all gorm queries are parameterised.
- Backend services bind to 127.0.0.1 on random ports behind the gateway, and the gateway strips client `X-Forwarded-For`/`X-Real-IP`.
- `pkg/platform` path abstraction (96% covered) made the path rename manageable; the migration script has strong preflight checks, backups and a dry-run mode, with a hermetic Docker test harness.
- Downloads use `curl --fail --proto '=https' --tlsv1.2 --retry 3`; the uninstaller is conservative; the install Worker has no open redirect or SSRF.
- All 31 UI locales contain the full key set; explicit `v-html` sinks go through DOMPurify; UI 2.0 has a typed service boundary, design tokens, visible focus and reduced-motion support.
