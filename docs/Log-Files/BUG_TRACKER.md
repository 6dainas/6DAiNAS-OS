# 6DAiNAS-OS Bug Tracker

---

## BUG-001: /v1/container 404 Error
- **Status:** OPEN (Low Priority)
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
- **Status:** OPEN (Cosmetic)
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
- **Status:** KNOWN (Upstream)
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
- **Status:** OPEN (Cosmetic)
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
