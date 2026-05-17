# 6DAiNAS-OS — Platform Path-Abstraction Refactor Plan

> **Status:** DRAFT — awaiting decision gates in [§ 4](#4-decision-gates-needed-before-kickoff) before kickoff.
>
> **Author:** lead platform architect (this session)  
> **Drafted:** 2026-05-17  
> **Target release:** **v0.6.0 (minor)** or **v1.0.0 (major)** — see [§ 6](#6-versioning--sequencing). **Not** a patch release.  
> **Supersedes:** [`docs/Legacy-Path-Naming.md`](Legacy-Path-Naming.md) on approval of this plan — see [§ 1](#1-relationship-to-the-deferred-rename-decision).  
> **Companion data:** [`docs/Path-Migration.md`](Path-Migration.md) — 349 matches across 131 files, the empirical inventory this plan is sized against.

---

## 0. TL;DR

Replace hardcoded `/etc/casaos`, `/var/run/casaos`, `/var/lib/casaos`, `/var/log/casaos`, `/usr/share/casaos` with a single source-of-truth package `pkg/platform/paths.go`, refactor 131 files to import from it, write a reversible on-disk migration script, and ship in a single major-version release.

**Three blockers before any code is written.** All three need owner sign-off:

1. **This plan reverses [`Legacy-Path-Naming.md`](Legacy-Path-Naming.md), which we shipped 25 min ago.** Need explicit acknowledgment that the deferred-rename decision is being overridden, and that the v1.0 conditions in that doc (reversible migration, both-tarballs CI, app-store catalog audit, etc.) must be satisfied within this plan rather than treated as future work.
2. **Naming inconsistency.** The request specifies `/etc/6dainasos/` (no hyphen). Existing binaries and systemd units are `6dainas-gateway`, `6dainas-message-bus`, hyphenated. Either rename everything to `6dainasos` (more churn) or use `6dainas-os` (consistent with binaries) for the paths. Owner must pick.
3. **Catastrophic-failure modes from `Legacy-Path-Naming.md` apply to this plan unchanged.** Running Docker containers have host bind-mounts baked in at creation; renaming `/var/lib/casaos/AppData/` requires recreating every container (24+ on this host). SQLite DB move must be atomic. The migration script in [§ 7](#7-migration-script-design) is the load-bearing piece — its design and review gate are non-negotiable.

If those three are answered, the work is **3–5 engineer-weeks** of careful execution. Mechanical sed sweep alone is ~1 day; the rest is the migration script, testing, app-store catalog audit, and CI pipeline updates.

---

## 1. Relationship to the Deferred-Rename Decision

`docs/Legacy-Path-Naming.md` (commit `44af8142`, 2026-05-17) recommends keeping the legacy paths through v0.5.x and v0.6.x and revisiting at v1.0 *only if* six specific conditions are met:

1. v1.0 milestone planning is underway
2. Reversible migration script tested on a real install with ≥10 apps + ≥1 GB AppData
3. CI publishes both pre-cutover and post-cutover release tarballs
4. App-store catalog audited for hardcoded `/var/lib/casaos/AppData/` references
5. Upstream-merge strategy in place
6. User-facing migration doc exists

**This plan, on approval, supersedes that doc** — but it does *not* dismiss those conditions. They become the plan's **gating deliverables** (see [§ 4](#4-decision-gates-needed-before-kickoff) and [§ 9](#9-testing--validation-plan)). If those conditions can't be met inside this plan, the deferred-rename decision should remain in force.

The Legacy-Path-Naming doc's risk analysis (data-loss class for Option C — full incl. `/var/lib/casaos/`) is **referenced, not overridden**: every catastrophic-failure mode it lists is now an explicit constraint the migration script must address.

---

## 2. Goals & Non-Goals

### Goals

- **G1.** Single source of truth for filesystem paths: one Go package, one `paths.go`, imported everywhere.
- **G2.** Zero hardcoded `/etc/casaos`, `/var/run/casaos`, `/var/lib/casaos`, `/var/log/casaos`, `/usr/share/casaos` in `services/`, `apps/`, `installer/`, `scripts/`, `deploy/`.
- **G3.** Future-extensible structure: `monitoring/`, `plugins/`, `ai/`, `models/`, `backups/`, `snapshots/` directories derive from `platform.DataDir` and are wired through the same package.
- **G4.** Reversible on-disk migration script that moves an existing v0.5.x install to the new paths without data loss, with a tested downgrade path back to v0.5.x.
- **G5.** Environment-variable override for the entire path root (essential for containers, dev environments, future multi-node).
- **G6.** Zero behavior change in the steady state — same APIs, same ports, same systemd unit names, same UI.

### Non-Goals

- ❌ Renaming Go module import paths (`github.com/IceWhaleTech/CasaOS-*`) — preserved for upstream merge compatibility per Phase 3 of `PHASE_TRACKER.md`.
- ❌ Renaming API route prefixes (`/v1/casaos`, `/v2/casaos`) — protocol, not filesystem.
- ❌ Renaming config file *names* (`casaos.conf`, `casaOS.db`) — only their parent directory moves; file names stay so embedded `//go:embed` and Go binary expectations are minimally perturbed. Can be a follow-up.
- ❌ Renaming systemd unit names (`6dainas-gateway.service` etc.) — already done in v0.5.3.
- ❌ Building plugin or AI infrastructure — only creating the *directory contract* for those to land into later.
- ❌ Multi-node / clustering. Same — directory contract only.

---

## 3. Architecture: `pkg/platform/paths.go`

### 3.1 Improvements over the starting design

The starter sketch in the prompt uses package-level `const` + `var` and direct constants. That works for a first cut but locks in two things we'll want to revisit immediately:

1. **No environment-variable override.** Containers and tests need to redirect paths.
2. **No subdir mutability.** `AppDataDir` is computed at package-init from `DataDir`, but if `DataDir` is itself derived from `$SIXDAINAS_DATA_DIR`, the order-of-init matters. Functions are simpler.
3. **No clear evolution story.** Adding `MonitoringDir`, `PluginsDir`, `AIDir` later means editing the same file in every PR.

Proposed shape:

```go
// pkg/platform/paths.go
package platform

import (
    "os"
    "path/filepath"
    "sync"
)

// Default roots. Override with environment variables:
//   SIXDAINAS_CONFIG_DIR, SIXDAINAS_DATA_DIR, SIXDAINAS_RUNTIME_DIR,
//   SIXDAINAS_LOG_DIR, SIXDAINAS_SHARE_DIR.
const (
    defaultConfigDir  = "/etc/6dainas-os"
    defaultDataDir    = "/var/lib/6dainas-os"
    defaultRuntimeDir = "/var/run/6dainas-os"
    defaultLogDir     = "/var/log/6dainas-os"
    defaultShareDir   = "/usr/share/6dainas-os"
)

var (
    cfg  string
    data string
    run  string
    log  string
    shr  string
    once sync.Once
)

func resolve() {
    once.Do(func() {
        cfg = envOr("SIXDAINAS_CONFIG_DIR",  defaultConfigDir)
        data = envOr("SIXDAINAS_DATA_DIR",    defaultDataDir)
        run = envOr("SIXDAINAS_RUNTIME_DIR", defaultRuntimeDir)
        log = envOr("SIXDAINAS_LOG_DIR",     defaultLogDir)
        shr = envOr("SIXDAINAS_SHARE_DIR",   defaultShareDir)
    })
}

func envOr(key, def string) string {
    if v := os.Getenv(key); v != "" { return v }
    return def
}

// Roots
func ConfigDir()  string { resolve(); return cfg }
func DataDir()    string { resolve(); return data }
func RuntimeDir() string { resolve(); return run }
func LogDir()     string { resolve(); return log }
func ShareDir()   string { resolve(); return shr }

// Data sub-roots (Phase-3 today)
func DBDir()       string { return filepath.Join(DataDir(), "db") }
func AppsDir()     string { return filepath.Join(DataDir(), "apps") }
func AppDataDir()  string { return filepath.Join(DataDir(), "AppData") }
func AppStoreDir() string { return filepath.Join(DataDir(), "appstore") }
func WWWDir()      string { return filepath.Join(DataDir(), "www") }

// Future-extensible sub-roots (Phase 4 / 5 — directory contract only,
// no functional code yet — see Refactor-Planning.md § 8).
func BackupDir()     string { return filepath.Join(DataDir(), "backups") }
func SnapshotDir()   string { return filepath.Join(DataDir(), "snapshots") }
func MonitoringDir() string { return filepath.Join(DataDir(), "monitoring") }
func PluginsDir()    string { return filepath.Join(DataDir(), "plugins") }
func ModelsDir()     string { return filepath.Join(DataDir(), "models") }
func AIDir()         string { return filepath.Join(DataDir(), "ai") }

// Shell helpers shipped under /usr/share/6dainas-os/shell/
func ShellDir() string { return filepath.Join(ShareDir(), "shell") }

// Per-service URL/PID file conveniences (most-called paths in the codebase)
func ServiceURLFile(name string) string { return filepath.Join(RuntimeDir(), name+".url") }
func ServicePIDFile(name string) string { return filepath.Join(RuntimeDir(), name+".pid") }
func ServiceLogFile(name string) string { return filepath.Join(LogDir(),     name+".log") }
func ServiceConfFile(name string) string { return filepath.Join(ConfigDir(), name+".conf") }
```

### 3.2 Why functions, not vars

`var AppDataDir = filepath.Join(DataDir, "AppData")` evaluates `DataDir` at package-init time. If `DataDir` is itself the result of `os.Getenv()` inside the same init chain, ordering is fragile and unit tests can't override.

Functions:
- evaluate lazily, after env-vars are set
- can be re-resolved in tests via `t.Setenv()`
- can be mocked with a build tag for unit tests
- don't change call-site ergonomics much: `platform.AppDataDir` → `platform.AppDataDir()` is one set of parens

### 3.3 Environment overrides — why they matter

Without env-var overrides:
- the dev Docker container needs to bind-mount real `/var/lib/6dainas-os` from the host or accept that it's writing to ephemeral container storage
- unit tests touch the real `/etc/6dainas-os` directory
- future multi-node code can't have per-node prefixes
- a "portable mode" install (everything under `~/6dainas-os/`) is impossible

The overrides are 8 lines of Go and unblock all the above.

### 3.4 What lives in `pkg/platform/` over time

Today: `paths.go` only. Future additions, governed by separate plans:
- `version.go` — central `Version`, `Codename`, `BuildHash` (currently in `services/core-api/common/constants.go`)
- `branding.go` — display strings for UI consumption (`ProductName`, `ProductTagline`)
- `caps.go` — feature-flag map for plugin system
- `events.go` — well-known event-bus subjects

Out of scope for this refactor.

---

## 4. Decision Gates Needed Before Kickoff

These three answers gate any source change. Listed in order of blockage severity.

### 4.1 — Override `Legacy-Path-Naming.md`?

The decision committed in `44af8142` says: keep legacy paths through v0.5.x and v0.6.x, revisit at v1.0 only under six conditions. This plan asks to override that decision.

**Owner sign-off required:** explicit "yes, supersede Legacy-Path-Naming.md, the six conditions are now plan deliverables."

Acceptable answers:
- (a) Yes — supersede. Plan continues; conditions become deliverables in [§ 9](#9-testing--validation-plan).
- (b) No — keep deferred. Plan is shelved as v1.0 prep artifact.
- (c) Partial — do the abstraction (`pkg/platform/paths.go`) but don't switch the actual root paths yet. The package's defaults stay at `/etc/casaos`; the rename comes later. **This is actually the highest-value, lowest-risk option** — gets the codebase ready, leaves data alone. Strongly recommended (see [§ 11.2](#112-strong-recommendation-staged-rollout)).

### 4.2 — Path naming: `6dainasos` vs `6dainas-os` vs `6dainas`?

The prompt specifies `/etc/6dainasos/` (no hyphen). Existing binaries and systemd units are `6dainas-gateway`, `6dainas-message-bus`, etc. (hyphenated). Inconsistency would be confusing:

```
/usr/bin/6dainas-gateway       # binary, hyphenated
/etc/6dainasos/gateway.ini     # config dir, no hyphen
```

| Option | Path example | Pros | Cons |
|---|---|---|---|
| `6dainas-os` (recommended) | `/etc/6dainas-os/`, `/var/lib/6dainas-os/` | Consistent with `6dainas-gateway` and the OS's official name "6DAiNAS-OS" | One hyphen wider |
| `6dainasos` (in prompt) | `/etc/6dainasos/` | Slightly shorter | Visually merges, inconsistent with binary names, breaks naturally with "6DAiNAS OS" branding |
| `6dainas` (alternative) | `/etc/6dainas/` | Shortest | Conflicts with `6dainas` core-api binary name; ambiguous |

**Recommendation:** `6dainas-os`. Matches binaries, matches product name, no ambiguity. The prompt is read as a directional sketch, not literal.

### 4.3 — Migration-script review & test gate

The migration script ([§ 7](#7-migration-script-design)) is the load-bearing piece. **No code lands without:**
- (a) Migration script written, peer-reviewed by ≥1 person besides the author
- (b) Tested on a clone of a real production install with ≥10 installed apps + ≥1 GB AppData
- (c) Reverse migration also tested (move new → old, verify identical state)
- (d) Backup taken before tests, used to restore between attempts

This is the "reversible migration" condition from `Legacy-Path-Naming.md` made concrete.

---

## 5. Inventory & Scale (from `Path-Migration.md`)

The empirical scope was inventoried in commit `44af8142`. Numbers reproduced here for planning:

| Area | Files | Matches |
|---|---:|---:|
| `services/` (all 7 services) | 96 | 220 |
| `apps/ui/` (UI source + hooks) | 11 | 17 |
| `apps/cli/` | 2 | 2 |
| `installer/` | 3 | 21 |
| `scripts/` (ops + tools) | 6 | 33 |
| `deploy/` (Docker dev env) | 3 | 29 |
| `.claude/settings.local.json` | 1 | 17 (regenerable) |
| **In-scope total** | **131** | **349** |

**Plus separately:**

| Area | Notes |
|---|---|
| App-store catalog | ~160 apps with compose templates that may hardcode `/var/lib/casaos/AppData/` — needs separate audit before [§ Step 7](#step-7-appstore-template-refactor) |
| `docs/` (4,800+ lines) | History, not refactored; updated post-cutover to reflect new paths |
| UI build artifacts | Regenerated from source; auto-fixed |
| Existing user installs in the wild | Anyone running v0.5.x has `/etc/casaos`, `/var/lib/casaos`, etc. populated — migration script handles |

---

## 6. Versioning & Sequencing

### 6.1 Target version

**Not a patch release.** This is filesystem-layout-changing and breaks backwards compatibility for anyone with a v0.5.x install if migration fails. Two options:

- **v0.6.0 (minor)** — appropriate per semver (additive: new env vars, new package; subtractive: legacy hardcoded paths). The migration is the only breaking part. Most natural fit.
- **v1.0.0 (major)** — if this is paired with the broader "stable platform" milestone in `PHASE_TRACKER.md` Phase 4.

**Recommendation:** v0.6.0. Reserve v1.0 for when Phase 4A (security/auth hardening) is also done — the path rename alone doesn't merit a major bump.

### 6.2 Phase ordering (the actual work plan)

Six phases, sequenced for safety. Each phase has its own commit / PR / review.

| Phase | Title | Scope | Risk | Reversible? |
|---|---|---|---|---|
| **P1** | Introduce `pkg/platform/paths.go` | New package, no callers yet, defaults still at `/etc/casaos` | Trivial | Yes (revert one PR) |
| **P2** | Migrate Go source to use `platform.*()` | 22 Go anchor files; package defaults still legacy paths so binaries behave identically | Low | Yes (revert) |
| **P3** | Migrate shell scripts + systemd units + Dockerfile.dev to use new package constants via embedded values | 60 distro setup/cleanup scripts, 8 unit files, 3 deploy files | Low-Medium | Yes (revert) |
| **P4** | Switch `pkg/platform/paths.go` defaults to `/etc/6dainas-os/...` + ship migration script | Default change; migration script runs on upgrade | **HIGH (data movement)** | Yes (via migration-rollback script) |
| **P5** | App-store catalog audit + sweep | ~160 compose templates audited; ones with hardcoded paths fixed | Medium | Yes (catalog versioned) |
| **P6** | Installer / CI / deploy updates | install.sh, update.sh, GitHub Actions, Dockerfile, docker-compose use new paths | Low | Yes |

**P1, P2, P3 are zero-behavior-change.** They can ship in v0.5.x patch releases without any user-visible effect, because the abstraction defaults still resolve to the old paths. This is the strong recommendation in [§ 4.1 option (c)](#41-override-legacy-path-namingmd) — value capture without risk.

**P4 is the actual rename and the actual risk.** It ships in v0.6.0 *only* when the conditions in [§ 4.3](#43-migration-script-review--test-gate) are satisfied.

**P5 and P6 are dependent on P4 landing successfully.**

---

## 7. Migration Script Design

This is the load-bearing piece. Spec rather than code, because the code review is the gate.

### 7.1 What it must do

Given a system with `/etc/casaos`, `/var/run/casaos`, `/var/lib/casaos`, `/var/log/casaos`, `/usr/share/casaos` populated:

1. **Pre-flight checks** (refuse to proceed on failure):
   - All 6 services stopped: `systemctl is-active 6dainas-* | grep -v inactive` returns empty
   - All app containers either stopped or are listed for graceful stop
   - Disk free in target filesystem ≥ source size + 20%
   - Source dirs are not mount points (no NFS / iSCSI mounted at `/var/lib/casaos`)
   - No active backups in progress
2. **Backup taken** to `/var/lib/6dainas-os.migration-backup-<timestamp>/`: tar of all source dirs plus a manifest file listing every file path + sha256. Migration aborts if this can't be made.
3. **Stop all installed-app Docker containers** (compose-down for each, capturing the list for restart later)
4. **Move directories atomically**:
   - `mv /etc/casaos /etc/6dainas-os`
   - `mv /var/run/casaos /var/run/6dainas-os`
   - `mv /var/lib/casaos /var/lib/6dainas-os`
   - `mv /var/log/casaos /var/log/6dainas-os`
   - `mv /usr/share/casaos /usr/share/6dainas-os`
   - On any `mv` failure: roll back previously-moved dirs from backup, abort
5. **Compatibility symlinks** for graceful behavior during the gap:
   - `ln -s /etc/6dainas-os /etc/casaos` (and same for the other four)
   - Removed at next major version (v1.0)
   - Reason: external integrations (rsync targets, NFS exports, third-party scripts the user has written) keep working until they get migrated. Same pattern Docker used for `/var/lib/docker` rename in some distros.
6. **Rewrite compose files** under `/var/lib/6dainas-os/apps/<name>/docker-compose.yml`:
   - sed `/var/lib/casaos/AppData/` → `/var/lib/6dainas-os/AppData/` (and any other host-path references)
   - sed `/var/lib/casaos/` → `/var/lib/6dainas-os/` (catch-all)
   - Per-file backup before sed
7. **Recreate Docker containers** for each previously-running app:
   - `docker compose --project-directory <new-path> up -d`
   - Wait for healthcheck or 60s timeout
   - On any failure: log app name, continue with others, surface in final report
8. **Migration manifest** at `/var/lib/6dainas-os/MIGRATION_MANIFEST.json`:
   - Source paths, destination paths, timestamp, backup location, list of containers recreated, success/failure per step
   - Used by the **rollback script** ([§ 7.3](#73-rollback-script)) to know what to undo
9. **Final-report file** at `/var/log/6dainas-os/migration-<timestamp>.log` with full transcript

### 7.2 Failure modes the script must guard against

| Failure | Detection | Response |
|---|---|---|
| `mv` fails midway (mid-rename, partial) | non-zero exit from `mv` | Roll back from backup, restore previous state, abort with clear error |
| Container fails to come up after compose-up | compose exits non-zero or container `state != running` after 60s | Note in final report, leave container stopped, continue. User reviews. |
| Disk full during backup | `df` check before backup | Refuse to proceed |
| Crash during the script (kernel panic, SIGKILL by OOM) | next-boot detection via `/var/lib/.migration-in-progress` lockfile | Refuse to start services until manual review; provide a `--resume` flag |
| User has bind-mounted `/var/lib/casaos` from outside (NFS) | `findmnt /var/lib/casaos` check | Refuse to proceed; user must unmount or rewrite their NFS config |
| Two services try to write to `/etc/casaos/*.conf` and `/etc/6dainas-os/*.conf` concurrently (during the symlink gap) | this is the bind-mount race | Symlink guarantees both paths resolve to the same inode — safe in this direction |

### 7.3 Rollback script

`6dainas-migration-rollback` — separate script, shipped in v0.6.0 alongside the migration:

1. Read `MIGRATION_MANIFEST.json` to know what was moved where, when, and what containers were recreated
2. Stop all containers + services
3. Move dirs back: `mv /etc/6dainas-os /etc/casaos`, etc.
4. Remove the compat symlinks
5. Rewrite compose files: sed `/var/lib/6dainas-os/` → `/var/lib/casaos/`
6. Recreate containers from the legacy compose files
7. Start v0.5.x binaries (assumes v0.5.x binaries are still on disk or the user has re-downloaded)
8. Final-report at `/var/log/casaos/migration-rollback-<timestamp>.log`

**Tested as part of the migration-script test gate**, not optional.

### 7.4 Testing the migration

Three mandatory test scenarios before P4 can ship:

| # | Scenario | Pass criteria |
|---|---|---|
| 1 | Clean v0.5.x install with 10 random apps from app-store, 1 GB AppData, migrate forward → verify all apps still serve traffic | All 10 apps healthchecks green, gateway routes registered, no errors in /var/log |
| 2 | Same install, migrate forward → migrate backward → verify state identical to step 1 baseline | `diff -r baseline new` shows only timestamps and log files differ |
| 3 | Inject failures mid-migration (kill during `mv`, fill disk during backup, NFS-mount the source dir) → verify script refuses or rolls back cleanly | No partial state left; all backup files intact |

---

## 8. Future-Platform Directories (Step 8 of the prompt)

The prompt asks for these directories to be created and addressable:

- `BackupDir`     — already informally used by `scripts/backup.sh`; formalize the path
- `SnapshotDir`   — for future LVM/ZFS snapshot integration
- `MonitoringDir` — for Prometheus textfile-collector outputs, Grafana dashboards, alert rules
- `PluginsDir`    — drop-in plugin discovery, `<plugin>/manifest.json` convention
- `ModelsDir`     — local LLM model weights for on-device inference
- `AIDir`         — pipeline state, fine-tuning datasets, vector indexes

**In this refactor:** add the functions to `paths.go`, create the directories in setup scripts. **Don't build any functionality behind them.** The directory contract is enough; features that need them ship in their own future plans.

This is the only piece of "AI-native infrastructure" the prompt mentions that this refactor can actually deliver. Everything else (real plugin loader, real AI pipeline, real multi-node) is out of scope and shipped behind these directories in future plans.

---

## 9. Testing & Validation Plan

Maps to the 10-step testing block in the prompt + the conditions from `Legacy-Path-Naming.md`.

### 9.1 Per-phase tests

| Phase | Test |
|---|---|
| P1 | `go test ./pkg/platform/... -run TestPathsEnvOverride` — env-var override works, default works, function results are stable across calls |
| P2 | `go build ./services/... ./apps/...` clean; all 6 services start in dev container; `/v1/ping` 200; `/var/run/casaos/*.url` files written |
| P3 | Fresh install on a throwaway VM via `install.sh -p <build>`; all 6 services systemd-active; UI loads |
| P4 | The three migration-script scenarios in [§ 7.4](#74-testing-the-migration) |
| P5 | App-store catalog: install one app from each category (~10 apps); compose files render with `/var/lib/6dainas-os/AppData/<app>/`; data persists across container restart |
| P6 | Fresh install from scratch on EC2 (matches `Installer-Bug-N` pattern); upgrade from v0.5.3 install on EC2 |

### 9.2 The 10 acceptance tests from the prompt

| # | Test | Pass criteria |
|---|---|---|
| 1 | Fresh install | All 6 services active, UI loads, no errors |
| 2 | Gateway startup | Port 80 bound, /ping 200 |
| 3 | Message bus startup | URL file written, OpenAPI doc reachable |
| 4 | App install | One app installed from store, container running, AppData under new path |
| 5 | Docker compose generation | Generated compose has `/var/lib/6dainas-os/AppData/<app>` for volume mounts |
| 6 | AppData mount validation | Container's `/data` (or per-app mount) actually reads/writes to host `/var/lib/6dainas-os/AppData/<app>/` |
| 7 | UI accessibility | UI at http://localhost/ loads, no /v1/* 404s for routes that should exist |
| 8 | Reboot persistence | After reboot, all 6 services come back up, app containers still running, data intact |
| 9 | Log generation | New logs landing in `/var/log/6dainas-os/<svc>.log`; old `/var/log/casaos/` symlink still resolves during compat window |
| 10 | Backup path validation | `scripts/backup.sh` writes to new path, restores cleanly |

### 9.3 Long-running acceptance (post-deploy)

1 week of dogfooding on the production install (this host) after P4 lands, before declaring v0.6.0 stable:
- App install/uninstall × ≥5 apps
- Reboot × ≥3 cycles
- Backup + restore × ≥2 cycles
- No restart-loops, no panics in journalctl

---

## 10. Risk Register

| # | Risk | Severity | Likelihood | Mitigation |
|---|---|---|---|---|
| R1 | Docker bind-mount host paths in running containers reference legacy paths after rename | **Critical** | Certain (every running app) | Migration script recreates every container after sed-fixing compose files. Tested in [§ 7.4 scenario 1](#74-testing-the-migration). |
| R2 | SQLite DB corruption from concurrent access during `mv` | **Critical** | Low (services stopped before move) | Pre-flight check refuses if any service is active. Mandatory backup before move. |
| R3 | User has external bind-mounts (NFS, rsync targets) on legacy path | High | Medium | Compat symlinks `ln -s /etc/6dainas-os /etc/casaos` keep external paths working during a 1-release deprecation window |
| R4 | App-store catalog has hardcoded `/var/lib/casaos/AppData/` in compose template | High | Medium (need to audit) | P5 catalog audit; fix at source. Filter at install time as backstop. |
| R5 | Upstream CasaOS merge re-introduces old paths | Medium | Certain on every subtree-pull | Migration-pull script: after `git subtree pull`, run sed sweep to re-apply rename. Document in CONTRIBUTING. |
| R6 | Migration script crashes mid-execution | High | Low | Pre-flight + lockfile + on-crash detection + manual `--resume`. Tested in scenario 3. |
| R7 | Owner can't downgrade if v0.6.0 has issues | High | Low (script tested) | Rollback script ([§ 7.3](#73-rollback-script)) tested in scenario 2. CI ships both pre-cutover (v0.5.4) and post-cutover (v0.6.0) tarballs for ≥1 release. |
| R8 | Documentation/tutorials in the wild reference old paths | Low | Certain | Compat symlinks soften the user impact for 1 release; v0.6.0 release notes prominent about the rename; CHANGELOG and Settings UI both surface the new paths. |
| R9 | Backup format encodes old paths; restore from old backup needs translation | Medium | Certain | `scripts/backup.sh` updated to record path-prefix in manifest; restore script detects old-format backups and translates on restore. |
| R10 | Hardcoded path leaked back in via a sloppy PR | Medium | Medium | Add CI step: `grep -rE "/etc/casaos\|/var/lib/casaos\|/var/run/casaos\|/var/log/casaos\|/usr/share/casaos" services/ apps/ installer/ scripts/ deploy/ && exit 1`. Gates merges. |

---

## 11. Effort Estimate & Recommendation

### 11.1 Effort

Per phase, in engineer-days, assuming one full-time platform engineer:

| Phase | Effort | Notes |
|---|---:|---|
| P1 (pkg/platform/paths.go) | 0.5 | Trivial — write code, write tests |
| P2 (Go source migration) | 2 | 22 anchor files + transitive; mostly sed + verify build |
| P3 (shell + systemd + Docker) | 3 | 60 distro scripts + 8 units + 3 deploy files + per-file ladder-up |
| P4 (migration script + flag day) | **8–12** | This is the load-bearing piece. Writing + 3 test scenarios + rollback script + rollback testing |
| P5 (app-store catalog audit) | 2–4 | ~160 apps; most clean, a long tail will need per-app fixes |
| P6 (installer / CI / deploy) | 2 | install.sh + update.sh + GH Actions + Dockerfile + docker-compose |
| Buffer / docs / release notes | 2 | |
| **Total** | **~20–25 days** | **3–5 engineer-weeks** |

### 11.2 Strong recommendation: staged rollout

**Ship P1+P2+P3 in v0.5.4 with package defaults still at `/etc/casaos`.** This is option (c) in [§ 4.1](#41-override-legacy-path-namingmd). Concrete effect:

- All Go code, shell scripts, systemd units, Dockerfiles use `platform.ConfigDir()` etc.
- `platform.ConfigDir()` returns `/etc/casaos` because that's the default
- Existing installs are bit-identical
- Net effect: codebase is **rename-ready** without renaming anything

Then **ship P4+P5+P6 in v0.6.0** after the migration script is tested per [§ 7.4](#74-testing-the-migration). On install/upgrade, `platform.ConfigDir()` switches to `/etc/6dainas-os` because the default flips.

Benefits:
- v0.5.4 is **zero-risk** (no behavior change) — gets the architectural value into production immediately
- v0.6.0 carries only the migration risk, scoped tightly
- A bug in v0.6.0 only requires reverting the default-change PR (one line in `paths.go`), not unwinding the whole refactor
- Future contributors immediately use `platform.*()` for new code without thinking — the rename direction is encoded in the package

### 11.3 What I (architect) recommend you decide

| Decision | My recommendation | Reasoning |
|---|---|---|
| [§ 4.1] Supersede Legacy-Path-Naming.md? | **Partial / option (c)** — do the abstraction now, defer the actual default-change to v0.6.0 with full migration script | Captures all the value of the refactor without taking the catastrophic-risk path until the migration script is built and tested |
| [§ 4.2] Naming | **`6dainas-os`** (hyphenated) | Consistency with `6dainas-gateway` binaries and the product name "6DAiNAS-OS" |
| [§ 4.3] Migration test gate | **Mandatory** — no P4 ship until all three scenarios in [§ 7.4](#74-testing-the-migration) pass | This is the difference between a 3-week refactor and a 3-month disaster recovery |

---

## 12. Open Questions for the Owner

Tagged for owner review before code starts:

1. **Q1.** Naming: `6dainas-os` (rec) vs `6dainasos` (prompt) vs `6dainas` — confirm.
2. **Q2.** Should this ship as v0.6.0 (rec) or wait for v1.0?
3. **Q3.** Compat symlinks (`/etc/casaos → /etc/6dainas-os`) — how long is the deprecation window? One release? Two? Forever?
4. **Q4.** Env-var overrides — confirm the names: `SIXDAINAS_CONFIG_DIR`, `SIXDAINAS_DATA_DIR`, etc.? Or use a different prefix?
5. **Q5.** Future directories (`monitoring`, `plugins`, `ai`, `models`) — these get created at install time with what permissions? Empty? Or with manifest stubs?
6. **Q6.** App-store catalog — where does that live (separate repo? `data/app-store-catalog/`?) and who owns the audit work in P5?
7. **Q7.** CI infrastructure — who owns updating `release.yml` / `update.yml` / cloud CDN scripts to publish both `linux-*-v0.5.4-*.tar.gz` (pre-cutover) and `linux-*-v0.6.0-*.tar.gz` (post-cutover)?
8. **Q8.** Communication — release-notes blog post? UI banner about the migration? Discord/forum announcement?

---

## 13. Cross-References

- [`docs/Legacy-Path-Naming.md`](Legacy-Path-Naming.md) — the deferred-rename decision this plan supersedes (on approval)
- [`docs/Path-Migration.md`](Path-Migration.md) — the empirical 349-match / 131-file inventory this plan sizes against
- [`docs/Log-Files/BUG_TRACKER.md`](Log-Files/BUG_TRACKER.md) — top-of-file pointer to Legacy-Path-Naming.md (will need updating post-cutover)
- [`docs/Log-Files/PHASE_TRACKER.md`](Log-Files/PHASE_TRACKER.md) — would gain a Phase 4.0 entry "Platform Path Abstraction" on plan approval
- v0.5.3 release notes: https://github.com/6dainas/6DAiNAS-OS/releases/tag/v0.5.3 — the last release before this work begins

---

## 14. Status & Next Action

**Status:** DRAFT — awaiting answers to [§ 12 Open Questions](#12-open-questions-for-the-owner).

**Owner's next action:** answer Q1–Q8 (or at least Q1, Q2, Q3) + the three decision gates in [§ 4](#4-decision-gates-needed-before-kickoff). On approval, the plan moves to "ACTIVE" and Phase P1 begins.

**Architect's next action on approval:**
1. Commit this plan
2. Create `pkg/platform/paths.go` (P1) — a single PR, single review
3. Update `PHASE_TRACKER.md` with a Phase 4.0 row
4. Begin P2 after P1 is merged

**On rejection:** the plan stays in repo as a v1.0 prep artifact; `Legacy-Path-Naming.md` remains authoritative.
