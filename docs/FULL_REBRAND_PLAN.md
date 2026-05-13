# 6DAiNAS-OS Full Rebrand Plan — Safe Production Strategy

## Objective
Rebrand PUBLIC-FACING components only (binaries, services, UI, installer).
KEEP internal paths (`/etc/casaos/`, `/var/lib/casaos/`) for upstream compatibility.

**Reference:** `docs/6_dainas_os_safe_rebrand_guide_tamil_english.md`

**Target Release:** v0.5.0

## Architecture Decision
```
Public Branding = 6DAiNAS-OS (binaries, services, UI, installer)
Internal Compatibility = CasaOS Core (paths, Go modules, configs)
```

**DO NOT CHANGE:**
- `/etc/casaos/`, `/var/lib/casaos/`, `/usr/share/casaos/` — keeps data safe
- Go module paths (`github.com/IceWhaleTech/*`) — keeps upstream sync
- OAuth redirect URIs — registered with cloud providers

---

## CATEGORY 1: Binary Names (7 binaries)

| Current | New | Files to change |
|---------|-----|-----------------|
| `/usr/bin/casaos` | `/usr/bin/6dainas` | Go build output, systemd, installer, scripts |
| `/usr/bin/casaos-gateway` | `/usr/bin/6dainas-gateway` | Same |
| `/usr/bin/casaos-message-bus` | `/usr/bin/6dainas-message-bus` | Same |
| `/usr/bin/casaos-user-service` | `/usr/bin/6dainas-user-service` | Same |
| `/usr/bin/casaos-local-storage` | `/usr/bin/6dainas-local-storage` | Same |
| `/usr/bin/casaos-app-management` | `/usr/bin/6dainas-app-management` | Same |
| `/usr/bin/casaos-cli` | `/usr/bin/6dainas-cli` | Same |

### Risk: MEDIUM
- Go build `-o` flag in workflow → easy change
- Systemd service files reference binary path → must update
- Installer references binary names → must update
- entrypoint.sh references binary names → must update

### Dependencies:
- Category 2 (systemd) must change simultaneously
- Category 6 (release artifacts) must change simultaneously

---

## CATEGORY 2: Systemd Service Files (7 services)

| Current | New |
|---------|-----|
| `casaos-gateway.service` | `6dainas-gateway.service` |
| `casaos-message-bus.service` | `6dainas-message-bus.service` |
| `casaos-user-service.service` | `6dainas-user-service.service` |
| `casaos-local-storage.service` | `6dainas-local-storage.service` |
| `casaos-local-storage-first.service` | `6dainas-local-storage-first.service` |
| `casaos-app-management.service` | `6dainas-app-management.service` |
| `casaos.service` | `6dainas.service` |

### Files to change:
- `services/*/build/sysroot/usr/lib/systemd/system/*.service` (7 files)
- Inside each .service file: `ExecStart=` path to binary
- `installer/install.sh` — CASA_SERVICES array
- `installer/update.sh` — CASA_SERVICES array
- `deploy/entrypoint.sh` — service start commands

### Risk: HIGH
- Wrong service name → service won't start → OS dead
- Migration needed for existing installs (stop old, enable new)

---

## CATEGORY 3: System Directories (5 paths)

| Current | New |
|---------|-----|
| `/etc/casaos/` | `/etc/6dainas/` |
| `/var/lib/casaos/` | `/var/lib/6dainas/` |
| `/var/log/casaos/` | `/var/log/6dainas/` |
| `/var/run/casaos/` | `/var/run/6dainas/` |
| `/usr/share/casaos/` | `/usr/share/6dainas/` |
| `/tmp/casaos-installer/` | `/tmp/6dainas-installer/` |

### Files to change:
- **Every Go service** — config paths hardcoded in:
  - `services/core-api/pkg/config/init.go`
  - `services/core-api/build/sysroot/etc/casaos/casaos.conf.sample`
  - `services/gateway/build/sysroot/etc/casaos/gateway.ini.sample`
  - `services/*/build/sysroot/etc/casaos/*.conf.sample`
  - All conf.sample files reference `/var/lib/casaos`, `/var/log/casaos`
- **deploy/entrypoint.sh** — all RUNDIR, LOGDIR, CFGDIR paths
- **installer/install.sh** — TMP_ROOT, all path references
- **installer/update.sh** — same
- **Shell scripts** in `services/*/build/sysroot/usr/share/casaos/shell/`
- **Cleanup scripts** in `services/*/build/sysroot/usr/share/casaos/cleanup/`
- **Migration scripts** in `services/*/build/scripts/migration/`
- **Setup scripts** in `services/*/build/scripts/setup/`

### Risk: EXTREME
- Every Go service reads config from `/etc/casaos/` — if path wrong, service crashes
- DB files in `/var/lib/casaos/` — if path wrong, all data lost
- UI served from `/var/lib/casaos/www/` — if wrong, no web interface
- 100+ files to change across services

### Existing install migration:
```bash
# Must move data, not just rename
mv /etc/casaos /etc/6dainas
mv /var/lib/casaos /var/lib/6dainas
mv /var/log/casaos /var/log/6dainas
mv /usr/share/casaos /usr/share/6dainas
```

---

## CATEGORY 4: Config File Names

| Current | New |
|---------|-----|
| `casaos.conf` | `6dainas.conf` |
| `casaos.conf.sample` | `6dainas.conf.sample` |
| `gateway.ini` / `gateway.ini.sample` | same (no change needed) |
| `user-service.conf` | same |
| `message-bus.conf` | same |
| `local-storage.conf` | same |
| `app-management.conf` | same |

### Risk: MEDIUM
- Only core-api config file needs rename
- Go code references `casaos.conf` → must change
- Installer copies `.sample` to live config

---

## CATEGORY 5: Go Source Code Hardcoded Paths

### Files with hardcoded `/casaos/` paths:
```
services/core-api/pkg/config/init.go          — DBPath, LogPath, ShellPath
services/core-api/common/const.go             — VERSION, paths
services/core-api/route/init.go               — baseinfo.conf path
services/core-api/service/system.go           — file paths
services/gateway/main.go                      — management URL path
services/message-bus/main.go                  — DB path
services/user-service/main.go                 — config path
services/storage-service/main.go              — config path
services/app-management/main.go               — config path
services/app-management/service/appstore.go   — store paths
```

### Risk: EXTREME
- Go import paths (`github.com/IceWhaleTech/CasaOS`) CANNOT change (breaks modules)
- Only file system paths and string constants change
- Must grep entire Go codebase for `/casaos/`, `/etc/casaos`, `/var/lib/casaos`, etc.
- Estimated: 50-80 Go files to modify

---

## CATEGORY 6: Release Artifact Names

| Current | New |
|---------|-----|
| `linux-amd64-casaos-gateway-v0.5.0.tar.gz` | `linux-amd64-6dainas-gateway-v0.5.0.tar.gz` |
| `linux-all-casaos-v0.5.0.tar.gz` | `linux-all-6dainas-v0.5.0.tar.gz` |

### Files to change:
- `.github/workflows/release.yml` — tarball naming
- `installer/install.sh` — SIXDAINAS_PACKAGES URLs
- `installer/update.sh` — SIXDAINAS_PACKAGES URLs
- Cloudflare Worker — asset name matching

### Risk: LOW (isolated change)

---

## CATEGORY 7: Installer & Scripts

| Current | New |
|---------|-----|
| `casaos-uninstall` | `6dainas-uninstall` |
| `CASA_SERVICES` array | `SIXDAINAS_SERVICES` array |
| `CASA_CONF_PATH` | `SIXDAINAS_CONF_PATH` |
| `/tmp/casaos-installer/` | `/tmp/6dainas-installer/` |

### Risk: MEDIUM
- Must update install.sh, update.sh, 6dainas-uninstall.sh
- All CASA_ variable prefixes → SIXDAINAS_

---

## CATEGORY 8: UI Font Files & Image References

| Current | New |
|---------|-----|
| `fonts/casaos.ttf` | `fonts/6dainas.ttf` (or keep — it's icon font) |
| `img/casaos.svg` | `img/6dainas.svg` |
| `img/casa-dark.svg` | Already replaced with 6DAiNAS logo |
| `img/casa-white.svg` | Already replaced with 6DAiNAS logo |
| `img/CasaConnect.svg` | Rename or remove |

### Risk: LOW
- Font rename may break icon references in CSS

---

## CATEGORY 9: Things that CANNOT change

| Item | Reason |
|------|--------|
| Go module paths (`github.com/IceWhaleTech/CasaOS-*`) | Breaking module resolution, 500+ import references |
| OAuth redirect URIs (`cloudoauth.files.casaos.app`) | Registered with Google/Dropbox/OneDrive |
| Third-party Docker images (`icewhaletech/*`) | External vendor images |
| App Store catalog Docker compose files | External community content |

---

## EXECUTION PLAN

### Phase 1: Branch + Config Paths (Day 1)
```
git checkout -b full-rebrand-v0.5.0
```
1. Change all `.conf.sample` files — paths only
2. Change conf file names (`casaos.conf` → `6dainas.conf`)
3. Update Go config init code to read new paths
4. **TEST:** Build all services, start locally, verify config loading

### Phase 2: Binary Names + Systemd (Day 1)
1. Rename binary outputs in build
2. Rename systemd .service files
3. Update ExecStart paths inside .service files
4. Update entrypoint.sh
5. **TEST:** Start all services, verify systemd status

### Phase 3: System Directories (Day 2)
1. Update all Go hardcoded paths (`/var/lib/casaos` → `/var/lib/6dainas`)
2. Update all shell scripts in sysroot
3. Update all cleanup scripts
4. Update all migration scripts
5. Update all setup scripts
6. **TEST:** Full clean install on VM, verify all paths

### Phase 4: Installer + Release (Day 2)
1. Update installer script paths and variables
2. Update update.sh paths and variables
3. Update uninstall script
4. Update release workflow artifact names
5. Update Cloudflare Worker
6. **TEST:** Full install from `install.6dainas.cloud`

### Phase 5: Migration Script (Day 3)
1. Create migration script for existing v0.4.x → v0.5.0
   - Stops old services
   - Moves directories
   - Installs new binaries
   - Enables new services
   - Starts new services
2. **TEST:** Upgrade existing v0.4.16 machine to v0.5.0

### Phase 6: Final Testing (Day 3)
1. Fresh install on x86_64
2. Fresh install on ARM64 (if available)
3. Upgrade from v0.4.16
4. Verify: `grep -r casaos /etc/6dainas/ /var/lib/6dainas/ /usr/bin/6dainas*`
5. Verify: All services running, telemetry working, apps installable

---

## RISK SUMMARY

| Category | Risk | Impact if wrong |
|----------|------|-----------------|
| Binary names | MEDIUM | Services won't start |
| Systemd services | HIGH | OS completely dead |
| System directories | EXTREME | Data loss, no UI |
| Config files | MEDIUM | Services crash on start |
| Go source paths | EXTREME | Everything breaks |
| Release artifacts | LOW | Installer fails |
| Installer scripts | MEDIUM | Can't install/update |
| UI assets | LOW | Missing icons |

**Overall Risk: EXTREME — requires separate branch, phased testing, and migration support**

---

## ESTIMATED EFFORT

| Phase | Files | Estimate |
|-------|-------|----------|
| Config paths | 20-30 | 2 hours |
| Binary + systemd | 15-20 | 1 hour |
| System directories | 50-80 | 3 hours |
| Installer + release | 10-15 | 1 hour |
| Migration script | 1 new | 1 hour |
| Testing | — | 2 hours |
| **TOTAL** | **~150 files** | **~10 hours** |
