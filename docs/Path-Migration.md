# Legacy `casaos` Path Inventory

> **Purpose:** Concrete, code-level inventory of every reference to the legacy `/etc/casaos/`, `/var/run/casaos/`, `/var/lib/casaos/`, `/var/log/casaos/`, and `/usr/share/casaos/` paths in the **service & UI codebase**. Generated to support the v1.0 path-rename cutover when (and if) the conditions in [`Legacy-Path-Naming.md`](Legacy-Path-Naming.md) are met.
>
> **Scope:** `services/`, `apps/ui/`, `apps/cli/`, `installer/`, `scripts/`, `deploy/`, and `.claude/settings.local.json`. **`docs/` excluded by request.** UI build artifacts (minified `*.js`, fonts, images under `apps/ui/build/sysroot/var/lib/casaos/www/`) and `node_modules/` excluded as regenerated/vendored.
>
> **Generated:** 2026-05-17 (revised same day to merge installer/scripts/deploy/.claude)
>
> **For the WHY-we-defer rationale, decision matrix, and conditions to revisit:** see [`Legacy-Path-Naming.md`](Legacy-Path-Naming.md).

---

## Headline numbers

- **349 matches** across **131 files**
- Breakdown by tree: `services/` (96), `apps/ui/` (11), `apps/cli/` (2), `installer/` (3), `scripts/` (6), `deploy/` (3), `.claude/` (1), plus cross-cutting (READMEs / OpenAPI YAML / PKGBUILD) inside the above
- ~22 Go source files form the **migration anchor set** — change these and the rest follow (samples, units, scripts all flow from these defaults)
- Most installer/scripts/deploy files use **a single path-variable definition at the top of the file** that every later reference resolves through — change one line per file in that bucket

## Per-path totals

| Path | Matches | Distinct files | Where it shows up |
|---|---:|---:|---|
| `/etc/casaos` | 168 | 102 | Config file paths (live + samples), `start.d/` scripts, env file, `CASA_CONF_PATH` in installer, `CFGDIR`/`CONFDIR` in ops scripts |
| `/var/run/casaos` | 58 | 33 | URL files (service discovery), PID files, `routes.json`, `RUNDIR` in ops scripts |
| `/var/lib/casaos` | 96 | 60 | DBs, app compose files, AppData (bind mounts), `/www/` UI assets, `appstore/`, `LIBDIR` in entrypoint + backup |
| `/var/log/casaos` | 38 | 21 | Per-service log files; core-api health-check archive helper; `LOGDIR`/`upgradePath` in ops + installer |
| `/usr/share/casaos` | 126 | 43 | Shell helpers, cleanup scripts, `www/` static UI assets, avatar SVG |

## Per-service / per-area summary

| Area | Files | Matches |
|---|---:|---:|
| `services/gateway` | 16 | 45 |
| `services/message-bus` | 15 | 24 |
| `services/user-service` | 16 | 34 |
| `services/core-api` | 20 | 66 |
| `services/storage-service` | 20 | 32 |
| `services/app-management` | 16 | 27 |
| `services/app-store-api` | 2 | 2 |
| `apps/ui` | 11 | 17 |
| `apps/cli` | 2 | 2 |
| `installer/` | 3 | 21 |
| `scripts/` | 6 | 33 |
| `deploy/` | 3 | 29 |
| `.claude/settings.local.json` | 1 | 17 |
| **Total** | **131** | **349** |

---

## Migration anchors — Go source (the 22 files that matter most)

These are the **primary constants and `//go:embed` directives**. Change these and the rest is mechanical. Concrete current values shown below.

### Config-path constants (single-line literals — easiest to refactor)

| File | Line | Content |
|---|---:|---|
| `services/user-service/pkg/config/config.go` | 4 | `UserServiceConfigFilePath = "/etc/casaos/user-service.conf"` |
| `services/message-bus/config/config.go` | 4 | `MessageBusConfigFilePath = "/etc/casaos/message-bus.conf"` |
| `services/storage-service/pkg/config/config.go` | 4 | `LocalStorageConfigFilePath = "/etc/casaos/local-storage.conf"` |
| `services/core-api/pkg/config/init.go` | 32 | `ShellPath: "/usr/share/casaos/shell"` |
| `services/storage-service/pkg/config/init.go` | 23 | `ShellPath: "/usr/share/casaos/shell"` |

### `//go:embed` directives in each service `main.go` (build-time path)

These embed the sample config into the binary; if the sample is moved to `etc/6dainas-os/`, the directive must move in lockstep.

| File | Line | Embed path |
|---|---:|---|
| `services/gateway/main.go` | 45 | `build/sysroot/etc/casaos/gateway.ini.sample` |
| `services/message-bus/main.go` | 45 | `build/sysroot/etc/casaos/message-bus.conf.sample` |
| `services/user-service/main.go` | 46 | `build/sysroot/etc/casaos/user-service.conf.sample` |
| `services/core-api/main.go` | 50 | `build/sysroot/etc/casaos/casaos.conf.sample` |
| `services/storage-service/main.go` | 48 | `build/sysroot/etc/casaos/local-storage.conf.sample` |
| `services/app-management/main.go` | 47 | `build/sysroot/etc/casaos/app-management.conf.sample` |

### Runtime path references in handlers (need awareness, not just rename)

| File | Line | Content |
|---|---:|---|
| `services/core-api/route/v2/health.go` | 53, 78, 90 | `os.ReadDir("/var/log/casaos")`, `commonDir = "/var/log/casaos"`, `filepath.Join("/var/log/casaos", fname.Name())` — log-archive bundler |
| `services/user-service/route/v1/user.go` | 234, 241, 659 | Avatar paths under `/usr/share/casaos/www/` and `/var/lib/casaos/www/`; regex guard `^/var/lib/casaos/\d` on user-uploaded file paths |
| `services/core-api/service/system.go` | 125, 154 | `modelsPath := "/var/lib/casaos/www/modules"` (ML model directory) |
| `services/app-management/route/v1/docker.go` | 35 | `dockerRootDirFilePath = "/var/lib/casaos/docker_root"` |
| `services/storage-service/route/v2/merge.go` | 185, 194 | User-facing error messages: `"Please make sure the /var/lib/casaos/files directory is empty"` — exposes the path in the UI |
| `services/storage-service/service/v2/fs/mergerfs.go` | 14 | Comment: `// corresponding value could be for example: /var/lib/casaos/files` |

### Migration-tool sources (already aware of legacy CasaOS upstream paths)

These tools migrate from upstream CasaOS installs and so reference both old and current paths. Pattern is consistent across services.

- `services/gateway/cmd/migration-tool/main.go` — 1 match
- `services/message-bus/cmd/migration-tool/main.go` — 3 matches
- `services/user-service/cmd/migration-tool/main.go` — 3 matches
- `services/storage-service/cmd/migration-tool/main.go` — 3 matches
- `services/app-management/cmd/migration-tool/main.go` — 3 matches

### Other Go files (1 match each)

- `apps/cli/cmd/appManagementSetGlobal.go` — CLI app-management host path
- `apps/cli/cmd/root.go` — CLI config root
- `services/gateway/main.go` (line 45 embed already shown above)
- `services/message-bus/main.go` (line 45 embed)
- `services/user-service/main.go` (line 46 embed)
- `services/core-api/main.go` (line 50 embed)
- `services/storage-service/main.go` (line 48 embed)
- `services/app-management/main.go` (line 47 embed)

---

## Per-category file index

### Systemd unit files (8 files)

- `services/gateway/build/sysroot/usr/lib/systemd/system/6dainas-gateway.service` — 1
- `services/gateway/build/sysroot/usr/lib/systemd/system/6dainas-gateway.service.buildroot` — 2
- `services/message-bus/build/sysroot/usr/lib/systemd/system/6dainas-message-bus.service` — 2
- `services/user-service/build/sysroot/usr/lib/systemd/system/6dainas-user-service.service` — 2
- `services/core-api/build/sysroot/usr/lib/systemd/system/6dainas.service` — 2
- `services/storage-service/build/sysroot/usr/lib/systemd/system/6dainas-local-storage.service` — 2
- `services/app-management/build/sysroot/usr/lib/systemd/system/6dainas-app-management.service` — 2
- `services/app-management/build/sysroot/usr/lib/systemd/system/6dainas-app-management.service.buildroot` — 1

All reference `/etc/casaos/<svc>.conf` in `ExecStart=` and `/var/run/casaos/<svc>.pid` in `PIDFile=`.

### Config sample files (7 files)

- `services/gateway/build/sysroot/etc/casaos/gateway.ini.sample` — 1
- `services/message-bus/build/sysroot/etc/casaos/message-bus.conf.sample` — 2
- `services/user-service/build/sysroot/etc/casaos/user-service.conf.sample` — 4
- `services/core-api/build/sysroot/etc/casaos/casaos.conf.sample` — 4
- `services/core-api/conf/conf.conf.sample` — 5
- `services/storage-service/build/sysroot/etc/casaos/local-storage.conf.sample` — 4
- `services/app-management/build/sysroot/etc/casaos/app-management.conf.sample` — 4

Each contains `RuntimePath`, `DBPath`, `LogPath`, `AppStorePath`, etc. defaults.

### Shell scripts — `setup/service.d/<svc>/<distro>/setup-<svc>.sh` (30 files)

Per-distro setup scripts. Each touches `/etc/casaos/<svc>.conf.sample` → live file, plus systemd enable. The fallback chain `ubuntu/<codename>/` → `ubuntu/` → `debian/` → `arch/` is documented in BUG-004.

<details>
<summary>Expand 30 files</summary>

- `services/gateway/build/scripts/setup/service.d/gateway/{arch,debian,debian/bullseye,ubuntu,ubuntu/jammy}/setup-gateway.sh`
- `services/message-bus/build/scripts/setup/service.d/message-bus/{arch,debian,debian/bullseye,ubuntu,ubuntu/jammy}/setup-message-bus.sh`
- `services/user-service/build/scripts/setup/service.d/user-service/{arch,debian,debian/bullseye,ubuntu,ubuntu/jammy}/setup-user-service.sh`
- `services/core-api/build/scripts/setup/service.d/casaos/{arch,debian,debian/bullseye,ubuntu,ubuntu/jammy}/setup-casaos.sh`
- `services/storage-service/build/scripts/setup/service.d/local-storage/{arch,debian,debian/bullseye,ubuntu,ubuntu/jammy}/setup-local-storage.sh`
- `services/app-management/build/scripts/setup/service.d/app-management/{arch,debian,debian/bullseye,ubuntu,ubuntu/jammy}/setup-app-management.sh`

</details>

### Shell scripts — `cleanup/service.d/<svc>/<distro>/cleanup-<svc>.sh` (30 files)

Per-distro uninstall/cleanup scripts. Each removes `/etc/casaos/<svc>.conf`, `/var/run/casaos/<svc>.{url,pid}`, `/var/log/casaos/<svc>.log`, etc. These are install-time embedded into `/usr/share/casaos/cleanup/` on the host.

<details>
<summary>Expand 30 files (5 distros × 6 services)</summary>

- `services/gateway/build/sysroot/usr/share/casaos/cleanup/service.d/gateway/<distro>/cleanup-gateway.sh` (6 matches each)
- `services/message-bus/build/sysroot/usr/share/casaos/cleanup/service.d/message-bus/<distro>/cleanup-message-bus.sh` (2 matches each)
- `services/user-service/build/sysroot/usr/share/casaos/cleanup/service.d/user-service/<distro>/cleanup-user-service.sh` (3 matches each)
- `services/core-api/build/sysroot/usr/share/casaos/cleanup/service.d/casaos/<distro>/cleanup-casaos.sh` (6 matches each)
- `services/storage-service/build/sysroot/usr/share/casaos/cleanup/service.d/local-storage/<distro>/cleanup-local-storage.sh` (2 matches each)
- `services/app-management/build/sysroot/usr/share/casaos/cleanup/service.d/app-management/<distro>/cleanup-app-management.sh` (2 matches each)

</details>

### Top-level cleanup scripts (1 file)

- `services/core-api/build/sysroot/usr/share/casaos/cleanup/script.d/03-cleanup-casaos.sh` — 1

### Shell helpers under `/usr/share/casaos/shell/` (2 files)

- `services/core-api/build/sysroot/usr/share/casaos/shell/delete-old-service.sh` — 6
- `services/core-api/build/sysroot/usr/share/casaos/shell/update.sh` — 1

### App-store setup (1 file)

- `services/app-store-api/build/scripts/setup/script.d/99-setup-appstore.sh` — 1

### UI build & runtime hooks (4 files)

- `apps/ui/register-ui-events.sh` — 3 (source)
- `apps/ui/build/sysroot/etc/casaos/start.d/register-ui-events.sh` — 3 (deployed copy of the above)
- `apps/ui/message_bus.build.js` — 2 (build-time JS that writes UI message-bus events to `/var/lib/casaos/`)
- `apps/ui/package.json` — 1 (build path config)

### UI source — Vue components (5 files)

- `apps/ui/src/components/BrandBar.vue` — 1
- `apps/ui/src/components/settings/UpdateCompleteModal.vue` — 1
- `apps/ui/src/components/settings/UpdateModal.vue` — 1
- `apps/ui/src/components/share/ShareModal.vue` — 1
- `apps/ui/src/views/Login.vue` — 1

User-facing strings or asset references that contain `casaos`-rooted paths (e.g., avatar URL, log paths in error messages, share-modal language).

### Cross-cutting (READMEs, OpenAPI, PKGBUILD)

- `services/gateway/README.md` — 4
- `services/app-store-api/CONTRIBUTING.md` — 1
- `services/storage-service/api/local_storage/openapi.yaml` — 1
- `services/storage-service/PKGBUILD` — 1

---

## Cross-cutting code (installer / scripts / deploy / sandbox)

These 13 files sit outside `services/` and `apps/` but reference the legacy paths heavily. The good news: most use a **single path-variable definition at the top of the file** (e.g., `RUNDIR=/var/run/casaos`), so the per-file edit count is one even when the file has dozens of `${RUNDIR}` references. Where that pattern is broken (raw string literals scattered through the file), the count is higher.

### `installer/` (3 files, 21 matches)

| File | Matches | Path-handling pattern | Migration shape |
|---|---:|---|---|
| `installer/install.sh` | 2 | `CASA_CONF_PATH=/etc/casaos/gateway.ini` (top-level constant) | One-line change |
| `installer/update.sh` | 12 | Mix: `upgradePath="/var/log/casaos"` constant + scattered `/var/lib/casaos/`, `/etc/casaos/` literals in inline compose URL fixup | Multi-line sed sweep |
| `installer/upgrade.sh` | 7 | `upgradePath="/var/log/casaos"` constant + scattered legacy literals | Multi-line sed sweep |

**Note:** `installer/upgrade.sh` is the legacy CasaOS upgrade path (still pulls from IceWhale URLs per Architecture Report finding). Will need its own audit before any rename.

### `scripts/` (6 files, 33 matches — ops + tooling)

| File | Matches | Path-handling pattern | Migration shape |
|---|---:|---|---|
| `scripts/healthcheck.sh` | 1 | `RUNDIR="/var/run/casaos"` (single constant, used throughout) | One-line change |
| `scripts/service-manager.sh` | 10 | `RUNDIR=/var/run/casaos` + scattered literals for log/lib paths | Multi-line edit |
| `scripts/log-viewer.sh` | 1 | `LOGDIR="/var/log/casaos"` | One-line change |
| `scripts/watchdog.sh` | 2 | `RUNDIR="/var/run/casaos"` + one log literal | Two-line edit |
| `scripts/backup.sh` | 18 | Multiple constants: `CONFDIR=/etc/casaos`, `LIBDIR=/var/lib/casaos`, `LOGDIR=/var/log/casaos` plus inline literal references in tar/exclude lists | Multi-line edit; **also** the backup format itself encodes these paths — old backups need a migration story |
| `scripts/docker-test.sh` | 1 | `RUNDIR="/var/run/casaos"` | One-line change |

### `deploy/` (3 files, 29 matches — Docker dev environment)

| File | Matches | Path-handling pattern | Migration shape |
|---|---:|---|---|
| `deploy/Dockerfile.dev` | 19 | Hard-coded `COPY services/*/build/sysroot/etc/casaos/*.sample /etc/casaos/*.sample` lines (one per service × per category), plus `COPY .../usr/share/casaos/shell/ /usr/share/casaos/shell/` and `COPY .../var/lib/casaos/www/ /var/lib/casaos/www/`. Each line has the path twice (source + dest). | Mechanical sed but verify each line still resolves |
| `deploy/entrypoint.sh` | 6 | `RUNDIR/LOGDIR/LIBDIR/CFGDIR` constants at top + comments referencing legacy paths | One-shot edit of the constant block |
| `deploy/docker-compose.dev.yml` | 4 | Named-volume bind targets: `- casaos-lib:/var/lib/casaos`, `- casaos-log:/var/log/casaos`, plus 2 comments referencing optional `/etc/casaos` bind-mount override | Update mount targets; **named volumes** `casaos-lib` and `casaos-log` would also need renaming for full consistency |

### `.claude/settings.local.json` (1 file, 17 matches)

Sandbox allowlist for the Claude Code session. Entries like `"Bash(ls /etc/casaos:*)"` permit me to read those paths without prompting. **Local-only** — not shipped, not committed by default. Counts toward the inventory because the user explicitly asked for everything outside `docs/`, but irrelevant to a production rename: when paths change, regenerate the allowlist.

---

## What a clean cutover would touch (by edit pattern)

| Pattern | Tool | Approx file count |
|---|---|---:|
| Single-literal path constants in Go | `sed -i 's\|/etc/casaos\|/etc/6dainas-os\|g' …` (per file, careful with embed directives) | ~22 Go files |
| `//go:embed build/sysroot/etc/casaos/*.sample` directives | Manual edit (path is a build-time literal) | 6 main.go files |
| Config sample defaults | Manual edit + verify INI/conf parser still loads | 7 sample files |
| Systemd unit `ExecStart=/usr/bin/<svc> -c /etc/casaos/...` | sed on the 8 unit files | 8 unit files |
| `setup-*.sh` and `cleanup-*.sh` per-distro scripts | sed across the 60 scripts | 60 shell scripts |
| UI hooks (`register-ui-events.sh`, `message_bus.build.js`) | Manual edit | 4 files |
| UI Vue components | Manual edit per string | 5 files |
| Runtime path references in handlers (health.go, user.go, system.go, docker.go, merge.go) | Manual edit + verify behavior | ~6 files |

**Plus** the on-disk migration script (not in this inventory) that does the actual `mv /etc/casaos /etc/6dainas-os` + symlink + container recreate on existing installs — see `Legacy-Path-Naming.md § Risks` for the catastrophic-failure modes that script must guard against.

---

## What this inventory does NOT include

By scope:

- ✗ `docs/` — excluded by request (has ~4,800 lines in install-log captures + rebrand guides + this inventory itself)
- ✗ `apps/ui/build/sysroot/var/lib/casaos/www/*.{js,css,html,fonts,img}` — minified UI build artifacts, regenerated on every UI build
- ✗ `*/node_modules/` — vendored dependencies
- ✗ Sub-agent memory snapshots under `.claude/agent-memory/` — agent state, not project code
- ✗ App-store catalog (`data/app-store-catalog/` or similar) — 160+ apps, many with hardcoded `/var/lib/casaos/AppData/<app>/` in compose templates. Separate catalog-audit scope.

If/when the cutover happens, the app-store catalog needs its own inventory.

---

## Cross-references

- [`docs/Legacy-Path-Naming.md`](Legacy-Path-Naming.md) — **WHY** we defer this rename; risk analysis; conditions to revisit
- [`docs/Log-Files/BUG_TRACKER.md`](Log-Files/BUG_TRACKER.md) — top-of-file pointer to Legacy-Path-Naming
- [`docs/Log-Files/PHASE_TRACKER.md`](Log-Files/PHASE_TRACKER.md) — Phase 3 (Controlled Rebranding) — what's already done; Phase 4 — what's still ahead
