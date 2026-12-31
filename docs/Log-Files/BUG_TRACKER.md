# 6DAiNAS-OS Bug Tracker

> **Update 2026-12-08 — real Ubuntu 26.04 update to v0.6.0-beta.8 (Session 28).** The update succeeded (signature verified, 6 services active), but surfaced four installer bugs that the hermetic install tests could not see. All are fixed in [#132](https://github.com/6dainas/6DAiNAS-OS/pull/132) (open; ships in v0.6.0-beta.9): **BUG-012** local-AI digest check, **BUG-013** security sensors and the symlinked `/etc/os-release`, **BUG-014** false "upgrade failed" after a committed update, **BUG-015** Suricata rules failing on undefined variables (found once BUG-013 was worked around), and **BUG-004** below (pushd noise). Also: [#100](https://github.com/6dainas/6DAiNAS-OS/issues/100) (rclone package 404) is verified fixed since beta.7 (the live site serves the 29 MB package), and BUG-003's in-repo cause is tracked in [#11](https://github.com/6dainas/6DAiNAS-OS/issues/11).
>
> **Update 2026-11-01 — repository audit.** Bugs found by the November 2026 audit are tracked as GitHub issues labelled `audit-2026-11` (#1–#63) rather than new BUG-nnn entries. Full report: [`docs/Audit/2026-11-Repository-Audit.md`](../Audit/2026-11-Repository-Audit.md); plan: Phases 4A–4G and 5 in [`PHASE_TRACKER.md`](PHASE_TRACKER.md).
>
> **New crash, hang and install bugs:** network installs/updates always fail at the checksum lookup ([#9](https://github.com/6dainas/6DAiNAS-OS/issues/9)); gateway route map race crashes the gateway ([#10](https://github.com/6dainas/6DAiNAS-OS/issues/10)); message-bus `Unsubscribe` deadlock and fan-out races ([#30](https://github.com/6dainas/6DAiNAS-OS/issues/30)); storage disk-busy map race ([#31](https://github.com/6dainas/6DAiNAS-OS/issues/31)); `update.sh` deletes rclone and aborts mid-upgrade ([#26](https://github.com/6dainas/6DAiNAS-OS/issues/26)).
>
> **Update 2026-12-31 — [#63](https://github.com/6dainas/6DAiNAS-OS/issues/63):** every entry below now shows its real status. BUG-001 to BUG-015 are all fixed.
>
> **Update 2026-05-18 — deferred-rename superseded by [v0.6.0-beta](https://github.com/6dainas/6DAiNAS-OS/releases/tag/v0.6.0-beta):** the on-disk paths have been renamed from `/etc/casaos`, `/var/run/casaos`, `/var/lib/casaos`, `/var/log/casaos`, `/usr/share/casaos` to `/etc/6dainas-os`, `/var/run/6dainas-os`, `/var/lib/6dainas-os`, `/var/log/6dainas-os`, `/usr/share/6dainas-os`. Fresh installs land directly on the new paths; in-place upgrades from v0.5.x auto-invoke `installer/6dainas-migrate-paths.sh` (8-stage migration with backup tarballs, atomic moves, compat symlinks, compose rewrites). Rollback via `installer/6dainas-migrate-paths-rollback.sh`. The deferred-rename rationale in [`docs/Legacy-Path-Naming.md`](../Legacy-Path-Naming.md) is now historical and no longer in force. See Phase 4.0 in [`PHASE_TRACKER.md`](PHASE_TRACKER.md) for details.
>
> **Historical context (2026-05-17):** the codebase was made **rename-ready** via the `pkg/platform` abstraction shipped in commits `6af8dda4`/`7a24584b`/`5bac7b1a` — all hardcoded paths in 14 Go files + 7 shell scripts route through `platform.*()` functions / `SIXDAINAS_*` env vars. The actual default flip and on-disk rename was executed in Sessions 23+24 and released as v0.6.0-beta on 2026-05-18.

---

## BUG-012: Local AI Never Provisions — "The pulled model did not match the release-pinned digest"
- **Status:** FIXED in [#132](https://github.com/6dainas/6DAiNAS-OS/pull/132) (2026-12-08; ships in v0.6.0-beta.9)
- **Severity:** Major — local Copilot model never becomes ready on any real machine
- **Found:** v0.6.0-beta.8, real Ubuntu 26.04 update; repeats on every `sudo 6dainas-ai-retry`
- **Component:** `installer/ai/provision-ollama-cpu.sh` → `verify_model`

### Root Cause
Ollama's `/api/tags` reports `"digest"` as bare hex. The pin in `installer/ai/ollama-pins.env` is `sha256:7df6b6e0…e435`, and `verify_model` looked for `"digest":"sha256:…"`. Confirmed by running the pinned `ollama/ollama` 0.32.5 image: `qwen3:0.6b` reports `7df6b6e0…e435`, the same hash without the prefix. The model was correct; only the comparison was wrong.

### Why CI missed it
`tests/install-validation/lib/mock-curl.sh` answered `/api/tags` with the prefixed form, which real Ollama never returns.

### Fix
`verify_model` accepts the hash with or without `sha256:` (name and digest must still be in the same model object). The mock now returns the real format. New `tests/installer/ai_model_digest_test.sh` fails on the old code.

### Workaround before beta.9
```bash
sudo sed -i 's|expected_digest="${SIXDAINAS_OLLAMA_MODEL_DIGEST}"|expected_digest="${SIXDAINAS_OLLAMA_MODEL_DIGEST#sha256:}"|' /usr/share/6dainas-os/ai/provision-ollama-cpu.sh
sudo 6dainas-ai-retry
```

---

## BUG-013: Security Sensors Never Provision on Debian/Ubuntu — "A regular /etc/os-release is required."
- **Status:** FIXED in [#132](https://github.com/6dainas/6DAiNAS-OS/pull/132) (2026-12-08; ships in v0.6.0-beta.9)
- **Severity:** Major — Cyber Attack Map sensors never become ready on Debian/Ubuntu
- **Found:** v0.6.0-beta.8, real Ubuntu 26.04 update
- **Component:** `installer/security/provision-security-sensors.sh`

### Root Cause
The provisioner required `/etc/os-release` to be a regular file and not a symlink. On Debian and Ubuntu it is a symlink to `../usr/lib/os-release`.

### Why CI missed it
The test fixture wrote `/etc/os-release` as a plain file.

### Fix
Follows os-release(5): read `/etc/os-release`, else `/usr/lib/os-release`, following symlinks only to a regular file inside the (test) root. The fixture now uses the real symlinked layout.

---

## BUG-014: "FAILED CasaOS upgrade failed" After a Successful, Committed Update
- **Status:** FIXED in [#132](https://github.com/6dainas/6DAiNAS-OS/pull/132) (2026-12-08; ships in v0.6.0-beta.9)
- **Severity:** Medium — misleading; UI 1's update modal shows failure for a healthy, updated NAS
- **Found:** v0.6.0-beta.8, real Ubuntu 26.04 update (Ctrl-C during AI provisioning)
- **Component:** `installer/update.sh` → `cleanup_updater`

### Root Cause
`cleanup_updater` wrote the failure marker on any non-zero exit, including an exit after `commit_release_transaction`, while only the optional AI/security provisioning was running. Nothing was rolled back; the OS stayed on the new release.

### Fix
`UPDATE_RELEASE_COMMITTED` is set at commit. After it, a non-zero exit logs a NOTICE with the retry command and the success marker UI 1 polls. Before the commit, behaviour is unchanged and rollback still runs.

---

## BUG-015: Suricata Refuses ET Open Rules — 'Variable "HTTP_SERVERS" is not defined'
- **Status:** FIXED in [#132](https://github.com/6dainas/6DAiNAS-OS/pull/132) (`1c108f696`, 2026-12-08; ships in v0.6.0-beta.9). Validated on the real machine: `suricata -T` → "Configuration provided was successfully loaded".
- **Severity:** Major — security sensors never enabled, so the Cyber Attack Map stays empty
- **Found:** v0.6.0-beta.8, real Ubuntu 26.04, after working around BUG-013
- **Component:** `installer/security/provision-security-sensors.sh` (generated `/etc/suricata/6dainas-security.yaml`)

### Root Cause
Suricata is started with `-c /etc/suricata/suricata.yaml --include /etc/suricata/6dainas-security.yaml`. The include's `vars:` node **replaces** the packaged one instead of merging, and it defined only `HOME_NET` and `EXTERNAL_NET`. Every ET Open rule that references `$HTTP_SERVERS`, `$HTTP_PORTS`, `$SQL_SERVERS`, … failed to parse, the validation step failed, and the sensors were not enabled.

### Why CI missed it
The provisioner test mocks `suricata -T`.

### Fix
The include defines all of Suricata's default address groups (15) and port groups (12), with `HOME_NET` still derived from the LAN. The test asserts each group is present.

---

## BUG-001: /v1/container 404 Error
- **Status:** FIXED (2026-12-31, #63). `SyncBlock.vue` reads the app grid (`/v2/app_management/web/appgrid`), like the rest of the UI; `getMyAppListV2()` would not have worked, its answer has another shape. Its Start and Install buttons used the old API and store id too, and are fixed with it.
- **Severity:** Minor — only affects Syncthing feature
- **Found:** v0.5.0
- **Component:** UI → `apps/ui/src/components/syncthing/SyncBlock.vue:65`

### Description
Browser console shows `GET /v1/container 404 (Not Found)` on every page load.
SyncBlock.vue calls `getMyAppList()` which uses deprecated `/v1/container` endpoint.

### Root Cause
- `container.js` has both v1 (`PREFIX = "/container"`) and v2 (`PREFIX2 = "/v2/app_management/container"`) methods
- `getMyAppList()` uses v1 — deprecated/removed
- `getMyAppListV2()` uses v2 — working
- Only `SyncBlock.vue:65` calls the v1 version
- All other UI components already use v2

### Fix (when ready)
```diff
# apps/ui/src/components/syncthing/SyncBlock.vue:65
- const listRes = await this.$api.container.getMyAppList();
+ const listRes = await this.$api.container.getMyAppListV2();
```

### Risk: LOW
- One file change
- Syncthing feature only
- No mass /v1→/v2 migration needed — UI already has v2 methods

### DO NOT
- ❌ Mass migrate all /v1 → /v2 calls
- ❌ UI already has v2 methods, most components use v2
- ❌ Don't touch working code

---

## BUG-002: x-casaos Extension Not Found (Log Spam)
- **Status:** FIXED (2026-12-31, #63). An app without `x-casaos` metadata is normal and no longer logged as an error.
- **Severity:** Cosmetic — log spam only, no functional impact
- **Found:** v0.4.15
- **Component:** Backend → `services/app-management/service/app.go:18`

### Description
App management logs flood with:
```
error  extension `x-casaos` not found
```
Repeats for every app grid refresh (~8 times per request).

### Root Cause
- `app.go:13-19` — `StoreInfo()` function checks for `x-casaos` extension in docker-compose.yml
- Custom Docker apps (like `6dainas-web`) don't have `x-casaos` metadata
- Function logs error but continues (not fatal) — just spams logs

### Fix (when ready)
```diff
# services/app-management/service/app.go:16-19
  ex, ok := a.Extensions[common.ComposeExtensionNameXCasaOS]
  if !ok {
-   logger.Error("extension `x-casaos` not found")
+   // Silently skip apps without x-casaos metadata
+   return storeInfo, nil
  }
```

### Risk: LOW
- One line change
- Removes log spam
- Won't break any functionality — function already continues after error

---

## BUG-003: Core API Periodic Crash (Go Runtime GC)
- **Status:** FIXED in [#11](https://github.com/6dainas/6DAiNAS-OS/issues/11). It was an in-repo bug, not the Go runtime: `services/core-api/route/periodical.go` cast a 96-byte struct to a 120-byte type every 5 s and read past its end. The analysis below is the original, mistaken one.
- **Severity:** Medium — requires restart, other 5 services unaffected
- **Found:** v0.4.15
- **Component:** Backend → `services/core-api`

### Description
Core API (6dainas) crashes periodically with:
```
fatal error: found pointer to free object
```
Go runtime garbage collector memory corruption bug.

### Root Cause
- Go runtime GC bug — not our code
- Happens with concurrent Go programs under memory pressure
- Same crash exists in upstream CasaOS
- Our `GetNetState()` sysfs fix reduced frequency but didn't eliminate

### Workaround
Service auto-restarts via systemd `Restart=always`. Manual restart:
```bash
sudo systemctl restart 6dainas
```

### Fix
- Upstream Go runtime issue — monitor Go version updates
- Consider adding watchdog script for automatic detection + restart

---

## BUG-004: pushd ubuntu/resolute Warning During Install
- **Status:** FIXED in [#132](https://github.com/6dainas/6DAiNAS-OS/pull/132) (2026-12-08; ships in v0.6.0-beta.9). The fallback to `ubuntu/` already worked; the expected `pushd` error is now silenced (`&>/dev/null`), as the cleanup scripts already did.
- **Severity:** Cosmetic — warning only, install completes successfully
- **Found:** v0.5.0
- **Component:** Installer → `services/*/build/scripts/setup/script.d/*.sh`

### Description
During install, every setup script shows:
```
line 18: pushd: ubuntu/resolute: No such file or directory
```

### Root Cause
Setup scripts try to `pushd` into distro-specific directory (`ubuntu/resolute`)
which doesn't exist in Ubuntu 26.04 (resolute is new, scripts only have
`jammy` and `bullseye` subdirectories).

### Fix (when ready)
Add `resolute` directory or make pushd failure non-fatal (already non-fatal,
just noisy).

---

## BUG-005: Systemd `After=` References Use Old casaos-* Unit Names
- **Status:** ✅ RESOLVED (2026-05-17, v0.5.2-dev)
- **Severity:** Medium — silent: systemd treats unknown `After=` targets as satisfied, so boot ordering was effectively absent. Caused intermittent race-condition crashes on cold boot (services starting before their actual dependencies).
- **Found:** Architecture report 2026-05-16
- **Component:** All 9 systemd unit files under `services/*/build/sysroot/usr/lib/systemd/system/`

### Description
Unit files post-rebrand were named `6dainas-*.service` but their `[Unit]` sections still read:
```
After=casaos-message-bus.service
After=casaos-gateway.service
Description=CasaOS App Management Service
```
The referenced units never exist on the rebranded host. systemd silently treats an unknown unit in `After=` as already satisfied — so ordering was a no-op. Also one unit literally had `Description=Hello World` (developer debug leftover).

### Root Cause
Incomplete rebrand. Service binaries, paths, and unit *filenames* were updated to `6dainas-*` but the cross-references inside the unit files weren't swept.

### Fix Applied
Surgical rewrite across 9 files (5 lines in 2 files first, then extended across all units):
- `After=casaos-*` → `After=6dainas-*` (no logic change — just the dependency name)
- `Description=CasaOS …` → `Description=6DAiNAS …`
- `Description=Hello World` → `Description=6DAiNAS Local Storage Init (oneshot)`

`After=docker.service`, `After=rclone.service`, `After=network.target` left untouched (real 3rd-party units).

### Validation
Parallel start of all 6 units in one `systemctl start` call (simulates `multi-user.target` on boot) — ordering enforced to microsecond precision: gateway → +73µs message-bus → +108µs user-service → +204µs core-api → +226µs local-storage → +309µs app-management.

### Files
- `services/gateway/build/sysroot/usr/lib/systemd/system/6dainas-gateway.service`
- `services/message-bus/build/sysroot/usr/lib/systemd/system/6dainas-message-bus.service`
- `services/user-service/build/sysroot/usr/lib/systemd/system/6dainas-user-service.service`
- `services/core-api/build/sysroot/usr/lib/systemd/system/6dainas.service`
- `services/storage-service/build/sysroot/usr/lib/systemd/system/6dainas-local-storage.service`
- `services/storage-service/build/sysroot/usr/lib/systemd/system/6dainas-local-storage-first.service`
- `services/app-management/build/sysroot/usr/lib/systemd/system/6dainas-app-management.service`
- `services/app-management/build/sysroot/usr/lib/systemd/system/6dainas-app-management.service.buildroot`
- `services/gateway/build/sysroot/usr/lib/systemd/system/6dainas-gateway.service.buildroot`

---

## BUG-011: UI Telemetry Broken — Hardcoded Legacy /var/lib/casaos/baseinfo.conf in BrandBar.vue
- **Status:** ✅ RESOLVED in v0.6.0-beta.3
- **Severity:** Medium — install + UI both work; only cloud telemetry to admin.6dainas.cloud is silent. All v0.6.0+ devices appear "offline" on the admin dashboard.
- **Found:** 2026-05-18 (Installer-Bug-15 screenshot of admin.6dainas.cloud showing 0 online / 11 offline)
- **Component:** `apps/ui/src/` — 5 files

### Description
After v0.6.0-beta.2 EC2 install completes successfully (services running, UI rendering, AdGuardHome + Immich installable), admin.6dainas.cloud shows the device as **offline**. No cloud telemetry POSTs leave the browser.

### Root Cause
UI hardcoded `getContent('/var/lib/casaos/baseinfo.conf')` in `BrandBar.vue:57`. Backend (after BUG-009) writes `baseinfo.conf` to `/var/lib/6dainas-os/baseinfo.conf` (via `config.AppInfo.DBPath = platform.DataDir()`). Read 404s → `SET_DEVICE_ID(params.i)` never fires → Vuex `device_id` stays at default `'xxx'` → `events/index.js:51` guard `if (!properties.device_id || properties.device_id === 'xxx') return;` skips every cloud telemetry POST → admin counts zero events → offline.

P4.D.2's sed sweep covered `services/` + `installer/` + `scripts/` + `deploy/` but missed `apps/ui/src/`. Five hardcoded legacy filesystem paths slipped through.

### Fix
Flipped 5 paths in `apps/ui/src/`:

| File | Path |
|---|---|
| `components/BrandBar.vue:57` | `/var/lib/casaos/baseinfo.conf` → `/var/lib/6dainas-os/baseinfo.conf` |
| `views/Login.vue:6` | `/var/lib/casaos/1/avatar.png` → `/var/lib/6dainas-os/1/avatar.png` |
| `components/settings/UpdateCompleteModal.vue:84` | `/var/log/casaos/upgrade.log` → `/var/log/6dainas-os/upgrade.log` |
| `components/settings/UpdateModal.vue:77` | same |
| `components/share/ShareModal.vue:88` | same |

Rebuilt UI bundle (hash `b807693e`). Fresh-install harness 42/42 PASS on rebuilt sysroot.

### What was deliberately NOT touched
- `casaos-ui` event-name prefix (50+ uses in `events/message_bus.js`) — admin.6dainas.cloud backend keys events by this prefix to maintain device-timeline continuity
- `casaos_lang` Vuex state field — internal contract between store and telemetry payload schema

### Pre-existing related gap (fixed since)
**Fixed:** `installer/update.sh` now writes to `/var/log/6dainas-os/upgrade.log`, which the UI polls. As found then:

`installer/update.sh:106` writes upgrade.log to `/tmp/6dainas-os-upgrade-<timestamp>.log` while core-api + UI now agree on `/var/log/6dainas-os/upgrade.log`. The UI poll won't see content from update.sh-driven upgrades. Out of scope for this UI cleanup.

### Cross-references
[Installer-Bug-15](../Installer_Bug/Installer-Bug-15-F/Installer-Bug-15), [Installer-Bug-15-Fix.md](../Installer_Bug/Installer-Bug-15-Fix.md). Fifth blocker in the BUG-007 → BUG-008 → BUG-009 → BUG-010 → BUG-011 chain. Final UI-layer miss from the P4.D path-rename sweep.

---

## BUG-010: Core-API Migration Dir Still Named `service.d/casaos/` (Script Expects `service.d/6dainas/`)
- **Status:** ✅ RESOLVED in v0.6.0-beta.2 (commit `c8b1ae17`, tag `v0.6.0-beta.2`)
- **Severity:** Medium — blocks any in-place upgrade to a NEW v0.6.0-beta.X version (CURRENT_VERSION and SOURCE_VERSION differ, triggers migration); doesn't block initial fresh install because CURRENT_VERSION=CURRENT_VERSION_NOT_FOUND skips the migration entirely
- **Found:** 2026-05-18 (Installer-Bug-14 — v0.6.0-beta → v0.6.0-beta.1 upgrade on EC2 after BUG-009 fix shipped)
- **Component:** `services/core-api/build/scripts/migration/service.d/`

### Description
```
[ INFO ] Running .../migration/script.d/03-migrate-casaos.sh...
✅ CURRENT_VERSION: v0.6.0-beta
✅ SOURCE_VERSION: v0.6.0-beta.1
🟩 ARCH: amd64
.../migration/script.d/../../../scripts/migration/service.d/6dainas/migration.list:
  No such file or directory
[FAILED] Failed to run migration script
```

### Root Cause
03-migrate-casaos.sh uses `APP_NAME="6dainas"` and looks for
`${BUILD_PATH}/scripts/migration/service.d/${APP_NAME}/migration.list`
→ `service.d/6dainas/migration.list`. But the dir in our repo was still
named `service.d/casaos/`. P4.D.1's sysroot rename swept `/etc/casaos`
→ `/etc/6dainas-os` etc. but never touched the per-service migration
subfolders.

The other 5 services were fine because their migration scripts define
`APP_NAME_SHORT` separately (e.g., gateway uses
`APP_NAME_SHORT="gateway"` and looks for `service.d/gateway/`) — no
`casaos` legacy name was ever in the lookup path.

### Fix
`git mv services/core-api/build/scripts/migration/service.d/casaos services/core-api/build/scripts/migration/service.d/6dainas`. Bumped `SIXDAINAS_VERSION` to v0.6.0-beta.2 in install.sh + update.sh and core-api `VERSION` to `0.6.0-beta.2`. Tagged `v0.6.0-beta.2`; CI publishes new tarballs.

### Pre-existing naming inconsistency
**Since then** the setup scripts use `service.d/6dainas/` too. Only the cleanup script still uses `service.d/casaos/`; it works and is internal. As found then:


| Script family | APP_NAME convention | Expected subdir |
|---|---|---|
| migration | `APP_NAME="6dainas"` | `service.d/6dainas/` ✓ (after this fix) |
| setup | `APP_NAME_SHORT=casaos` | `service.d/casaos/` ✓ (works as-is) |
| cleanup | `APP_NAME_SHORT=casaos` | `service.d/casaos/` ✓ (works as-is) |

Setup + cleanup still use `service.d/casaos/`. Not blocking; harmonising is a follow-up clean-up.

### Cross-references
[Installer-Bug-14](../Installer_Bug/Installer-Bug-14), [Installer-Bug-14-Fix.md](../Installer_Bug/Installer-Bug-14-Fix.md). Fourth and (hopefully) final blocker in the BUG-007 → BUG-008 → BUG-009 → BUG-010 chain.

---

## BUG-009: Fresh v0.6.0-beta Install — Binaries Hardcoded to Legacy /etc/casaos via Vendored Constants
- **Status:** ✅ RESOLVED in v0.6.0-beta.1 (commit `27af81b5`, tag `v0.6.0-beta.1`)
- **Severity:** High — gateway + all 5 other services panic on first start; cascade failure (other services wait on `/var/run/6dainas-os/management.url` that gateway never writes)
- **Found:** 2026-05-18 (Installer-Bug-13 journalctl after BUG-007 + BUG-008 were both already fixed)
- **Component:** All 6 service binaries (gateway, message-bus, user-service, core-api, storage-service, app-management) — 12 Go source files

### Description
Journalctl shows the actual panic that install.sh's "Service X does not exist" was hiding:
```
6dainas-gateway[10095]: v0.4.8
6dainas-gateway[10095]: git commit: b74af15
6dainas-gateway[10095]: build date: 2026-05-17T21:10:27Z
6dainas-gateway[10095]: config file not exist, create it
6dainas-gateway[10095]: panic: open /etc/casaos/gateway.ini: no such file or directory
6dainas-gateway[10095]: goroutine 1 [running]:
6dainas-gateway[10095]: main.init.0()
6dainas-gateway[10095]:   /home/runner/work/6DAiNAS-OS/6DAiNAS-OS/services/gateway/main.go:71
systemd[1]: 6dainas-gateway.service: Main process exited, code=exited, status=2/INVALIDARGUMENT
```

User-service then loops `gateway management address file '/var/run/6dainas-os/management.url' not found, retrying in 1 second...` 10× and panics in turn — every other service does the same because gateway never starts.

### Root Cause
Each service's Go `init()` reads its config via `constants.DefaultConfigPath` (and 5 siblings) from the vendored module `github.com/IceWhaleTech/CasaOS-Common/utils/constants/paths.go`. That module HARDCODES the LEGACY values:
```go
DefaultConfigPath  = "/etc/casaos"
DefaultDataPath    = "/var/lib/casaos"
DefaultRuntimePath = "/var/run/casaos"
DefaultLogPath     = "/var/log/casaos"
DefaultConstantPath = "/usr/share/casaos"
DefaultFilePath    = "/var/lib/casaos/files"
```
Session 22's P2 ("Migrate Go source to platform.*()") replaced these in handler files and 5 config-constant files, but deliberately left main.go inits + per-service `pkg/config/init.go` `var` initialisers alone — under the assumption that P4.D.3's default flip in `pkg/platform/paths.go` would propagate. It didn't: those code paths never imported `pkg/platform`, so the platform-default flip was a no-op for the binaries. They kept reading from the vendored legacy constants.

### Fix
Replaced `constants.Default*Path` → `platform.*Dir()` across 12 Go files (gateway main + common/config, core-api main + 2 config files, app-management 2 config files, message-bus init, user-service init, storage-service init + merge.go + disk.go). Added `platform.FilesDir()` helper to `pkg/platform/paths.go` for the `DefaultFilePath` case. Bumped `SIXDAINAS_VERSION` to v0.6.0-beta.1 in install.sh + update.sh and core-api `VERSION` to `0.6.0-beta.1`. All 7 binaries rebuilt clean (CGO_ENABLED=0). Env-var overrides (`SIXDAINAS_*_DIR`) verified still routing correctly through `pkg/platform`.

Tagged `v0.6.0-beta.1`; CI publishes 27 tarballs to GitHub release.

### Why Session 22's "main.go untouched" rule missed this
The "don't touch main.go" was meant to preserve `//go:embed` directives (compile-time constants that can't be functions). It accidentally also skipped `init()` calls that read paths. Plus, the per-service `pkg/config/init.go` files have `var` initialisers (not embed directives) — there was no reason to skip those; they were just missed.

### Files
12 Go files (see [Installer-Bug-13-Fix.md](../Installer_Bug/Installer-Bug-13-Fix.md) for the full table).

### Cross-references
[Installer-Bug-13](../Installer_Bug/Installer-Bug-13) (raw EC2 journalctl), [Installer-Bug-13-Fix.md](../Installer_Bug/Installer-Bug-13-Fix.md), BUG-007 + BUG-008 (the two predecessor blockers that had to be fixed first for this one to surface).

---

## BUG-008: Fresh v0.6.0-beta Install — Services Panic on First Start (Missing Runtime/Log Dirs)
- **Status:** FIXED. `installer/install.sh` creates the folders, and `usr/lib/tmpfiles.d/6dainas-os.conf` recreates them after each boot. Hardening the unit files is [#44](https://github.com/6dainas/6DAiNAS-OS/issues/44).
- **Severity:** High — fresh install on a host with no prior CasaOS leaves all 6 services failing to start
- **Found:** 2026-05-18 (Installer-Bug-12, fresh AWS EC2 install of v0.6.0-beta after BUG-007 fix)
- **Component:** Build + installer — sysroot tarballs + `installer/install.sh`

### Description
After the Worker fix (BUG-007) let v0.6.0-beta assets download cleanly, the EC2 install extracts the sysroot, runs setup scripts, and reaches the start-services loop — then all 6 services fail systemd start:
```
[ INFO ] Starting 6dainas-gateway.service...
Job for 6dainas-gateway.service failed because the control process exited with error code.
[NOTICE] Service 6dainas-gateway.service does not exist.    ← install.sh's own helper text; misleading
```
Pattern repeats for `6dainas-message-bus`, `6dainas-user-service`, `6dainas-local-storage`, `6dainas-app-management`, `6dainas.service`. Install ends with `[FAILED] 6dainas-gateway.service is not running, Please reinstall.`

### Root Cause
Sysroot tarballs ship `/etc/6dainas-os/` and `/var/lib/6dainas-os/` because they contain files. They do NOT ship empty directories for `/var/log/6dainas-os/` or `/var/run/6dainas-os/`. Nothing in the flow creates them:
- `installer/install.sh` had no `mkdir` for these
- Setup scripts only copy `*.conf.sample` → `*.conf` and `systemctl enable`
- Unit files have no `RuntimeDirectory=` (was removed in v1.0.6 per MASTER_LOG)
- No `tmpfiles.d` snippet exists anywhere in the repo

Each service's binary `init()` reads its config (which points `LogPath = /var/log/6dainas-os/` and `runtimepath = /var/run/6dainas-os`) and the logger / PID-writer attempts to open a file in a non-existent dir → panic → systemd reports "Job failed" → install.sh's `systemctl start ${SERVICE} || Show 3 "Service ${SERVICE} does not exist."` prints the misleading second line.

Did NOT show up in v0.5.4 EC2 fresh-install because that host most likely had a pre-existing legacy `/var/log/casaos/` dir from a prior CasaOS run (or because the vendored CasaOS-Common logger silently MkdirAll's the dir for the legacy path — in which case the path rename to `/var/log/6dainas-os/` would still need the dir created, just maybe lazily by the binary instead of eagerly by the installer).

### Fix (shipped — first-install path)
Patched `installer/install.sh` to `mkdir -p /var/log/6dainas-os /var/lib/6dainas-os /var/run/6dainas-os` right before the start-services loop. Cloudflare Worker serves the patched install.sh from `main` on next request — no release rebuild needed.

### Follow-up (NOT yet shipped — reboot persistence)
`/var/run/` is tmpfs and gets wiped on every boot. The install.sh fix covers first-install, but the system will break after the first reboot until one of these ships in a release tarball:

- **Option A (preferred):** Add to every unit file:
  ```
  [Service]
  RuntimeDirectory=6dainas-os
  RuntimeDirectoryPreserve=yes
  LogsDirectory=6dainas-os
  StateDirectory=6dainas-os
  ```
  `RuntimeDirectoryPreserve=yes` is critical — without it, stopping one service wipes `/var/run/6dainas-os/` and breaks the others (this is the v1.0.6 incident in MASTER_LOG).

- **Option B:** Ship `services/<any>/build/sysroot/usr/lib/tmpfiles.d/6dainas-os.conf`:
  ```
  d /var/run/6dainas-os 0755 root root -
  d /var/log/6dainas-os 0755 root root -
  d /var/lib/6dainas-os 0755 root root -
  ```

### Files
- `installer/install.sh` (patched — `mkdir -p` block added before start-services loop)
- `docs/Installer_Bug/Installer-Bug-12-Fix.md` (diagnosis + long-term fix options)

### Cross-references
[Installer-Bug-12](../Installer_Bug/Installer-Bug-12) (raw EC2 log), [Installer-Bug-12-Fix.md](../Installer_Bug/Installer-Bug-12-Fix.md), MASTER_LOG entry "v1.0.6: RuntimeDirectory=6dainas wiped /var/run/6dainas on service stop" (the historical reason `RuntimeDirectory=` was removed and why the follow-up MUST include `RuntimeDirectoryPreserve=yes`).

---

## BUG-007: install.6dainas.cloud Worker Filters Out Prereleases
- **Status:** FIXED. The Worker fix was deployed through the Cloudflare dashboard (PHASE_TRACKER 4.0.1), and later betas install through it.
- **Severity:** High — fresh `curl -fsSL https://install.6dainas.cloud/ | bash` of v0.6.0-beta aborts with `gzip: stdin: not in gzip format` at the sysroot extract step
- **Found:** 2026-05-18 (Installer-Bug-11, fresh AWS EC2 install of v0.6.0-beta)
- **Component:** Cloudflare Worker behind `install.6dainas.cloud` (source not in this repo)

### Description
EC2 install of v0.6.0-beta downloads 8 tarballs from `install.6dainas.cloud/releases/v0.6.0-beta/`, then `tar -xz` of the first one (`linux-all-6dainas-v0.6.0-beta.tar.gz`) fails:
```
gzip: stdin: not in gzip format
tar: Child returned status 1
tar: Error is not recoverable: exiting now
[FAILED] Failed to extract package
```

### Root Cause
The Worker returns HTTP 404 with body `"404: Not Found"` (9 bytes) for every asset under `/releases/v0.6.0-beta/`. `install.sh`'s `curl -o file.tar.gz` saved those 9 bytes as the tarball.

The Worker leaks its logic via error-message shapes:
- unknown tag → body `'Release X not found'`
- unknown filename within a known tag → body `'Asset X not found'`
- **v0.6.0-beta** → body `'404: Not Found'` (generic) — meaning the Worker found the release object then bailed before the asset-lookup stage. The only thing between those two stages is a `prerelease` filter.

v0.6.0-beta is the only release with `prerelease: true` set. Every prior release (v0.5.4, v0.5.3, v0.5.2, v0.5.1) was tagged as a regular release and works through the same Worker.

Repo visibility check: `6dainas/6DAiNAS-OS` is **private** (`isPrivate: true`), which is why the Worker exists — it holds a GitHub PAT and proxies releases to anonymous installers. The Worker just happens to filter prereleases on the way through.

### Fix
Reference Worker at [`installer/cloudflare-install-worker.js`](../../installer/cloudflare-install-worker.js); deployment guide at [`docs/Installer_Bug/Installer-Bug-11-Fix.md`](../Installer_Bug/Installer-Bug-11-Fix.md). Either replace the entire Worker with the reference impl or delete the line `if (release.prerelease) return new Response('404: Not Found', { status: 404 });` from the existing Worker source in the Cloudflare account.

Required Worker env: `GITHUB_TOKEN` (fine-grained token with `contents: read` on the repo).

### One-line alternative (forfeits prerelease safety)
```bash
gh release edit v0.6.0-beta --prerelease=false
```
Side effect: any existing v0.5.x deployment running `update.sh` will auto-pick this up as latest. Currently the only known deployment is the user's NAS at v0.5.3, which we plan to upgrade anyway, so the side effect is small in practice — but the Worker fix is the correct long-term answer because future prereleases (v0.7.0-beta etc.) will hit this same bug.

### Risk: HIGH if unaddressed
Every future prerelease will fail the same way at the CDN until the Worker is fixed.

---

## BUG-006: install.sh `-p` Mode Fails Without `service.d/` Trees in Build
- **Status:** ✅ RESOLVED (2026-05-17, build-process docs)
- **Severity:** Low — only affects `install.sh -p <local_build>` flow (local-build install); the CDN download path is unaffected because the release tarballs include the trees.
- **Found:** 2026-05-17 during first production install attempt
- **Component:** Release-build assembly process

### Description
Setup scripts under `services/*/build/scripts/setup/script.d/*.sh` reference a sibling tree:
```
pushd "$(dirname ${BASH_SOURCE[0]})/../service.d/${APP_NAME_SHORT}"
```
If the assembled `build/` directory only contains `scripts/setup/script.d/` without the parallel `scripts/setup/service.d/`, `01-setup-gateway.sh` aborts with `pushd: ../service.d/gateway: No such file or directory` and install.sh exits 1 before any service starts.

### Root Cause
The local-build assembly recipe needs to merge BOTH `script.d/*.sh` AND `service.d/<app>/` trees from each `services/*/build/scripts/{setup,migration}/` into the top-level `build/scripts/{setup,migration}/`. CI does this automatically when producing release tarballs.

### Fix Applied
Documented the assembly steps. Concrete command added to build runbook:
```bash
mkdir -p $BUILD/scripts/{setup,migration}/{script.d,service.d}
for p in services/*/build/scripts/setup/script.d/*.sh; do cp "$p" $BUILD/scripts/setup/script.d/; done
for d in services/*/build/scripts/setup/service.d; do cp -a "$d/." $BUILD/scripts/setup/service.d/; done
# (repeat for migration/)
```

---

## RESOLVED BUGS

### RESOLVED: Update Downloads from IceWhale CasaOS
- **Fixed in:** v0.5.2
- **Fix:** Added `UpdateUrl` to casaos.conf.sample, changed Go fallback URL

### RESOLVED: Device Name Shows "Casa"
- **Fixed in:** v0.5.1
- **Fix:** Uses hostname instead of hardcoded "Casa"

### RESOLVED: Core API Crash (GetNetState shell exec)
- **Fixed in:** v0.4.16 (6dainas-telemetry branch)
- **Fix:** Replaced shell exec with sysfs read

### RESOLVED: Installer Docker Infinite Loop
- **Fixed in:** v0.5.0
- **Fix:** Added retry logic, removed recursive Check_Docker_Install_Final

### RESOLVED: Installer Samba Check Fails
- **Fixed in:** v0.4.16
- **Fix:** Changed dependency check from `samba` to `smbd` binary name

### RESOLVED: CommandsInput.vue Null Crash
- **Fixed in:** v0.4.16
- **Fix:** Added `|| []` fallback for null vdata prop

### RESOLVED: Migration Scripts Wrong Binary Names
- **Fixed in:** v0.5.0
- **Fix:** Updated APP_NAME in 70+ migration/setup/cleanup scripts

### RESOLVED: Core API Config Filename
- **Fixed in:** v0.5.0
- **Fix:** Hardcoded `casaos.conf` instead of deriving from APP_NAME

### RESOLVED: Old casaos Services Not Stopped on Upgrade
- **Fixed in:** v0.5.0
- **Fix:** CASA_SERVICES array includes both old casaos-* and new 6dainas-*
