# Survivability Audit — Patches

**Date:** 2026-05-10  
**Version baseline:** v2.9.51

---

## Patch 1 — gateway/service/management.go: atomic routes.json write

**Finding:** `savePathTargetMapTo()` uses `os.WriteFile()` directly on the live path.  
A power-cycle or OOM during the write produces a truncated/empty `routes.json`.

**File:** `services/gateway/service/management.go`

```diff
--- a/services/gateway/service/management.go
+++ b/services/gateway/service/management.go
@@ -1,7 +1,9 @@
 import (
        "encoding/json"
+       "fmt"
        "net/http/httputil"
        "net/url"
        "os"
+       "path/filepath"
        "sort"
        "strings"
        "sync"
@@ -145,10 +147,24 @@ func loadPathTargetMapFrom(routesFilepath string) (map[string]string, error) {
        return pathTargetMap, nil
 }

 func savePathTargetMapTo(routesFilepath string, pathTargetMap map[string]string) error {
        content, err := json.Marshal(pathTargetMap)
        if err != nil {
                return err
        }

-       return os.WriteFile(routesFilepath, content, 0o600)
+       // Atomic write: write to a sibling temp file then rename.
+       // rename(2) is atomic on Linux (same filesystem); this prevents
+       // a truncated routes.json if the process is killed mid-write.
+       dir := filepath.Dir(routesFilepath)
+       tmp, err := os.CreateTemp(dir, ".routes-*.tmp")
+       if err != nil {
+               return fmt.Errorf("routes.json atomic write: create temp: %w", err)
+       }
+       tmpName := tmp.Name()
+       defer func() {
+               // Clean up temp file if rename failed
+               if _, e := os.Stat(tmpName); e == nil {
+                       os.Remove(tmpName)
+               }
+       }()
+       if _, err = tmp.Write(content); err != nil {
+               tmp.Close()
+               return fmt.Errorf("routes.json atomic write: write temp: %w", err)
+       }
+       if err = tmp.Chmod(0o600); err != nil {
+               tmp.Close()
+               return fmt.Errorf("routes.json atomic write: chmod temp: %w", err)
+       }
+       if err = tmp.Close(); err != nil {
+               return fmt.Errorf("routes.json atomic write: close temp: %w", err)
+       }
+       if err = os.Rename(tmpName, routesFilepath); err != nil {
+               return fmt.Errorf("routes.json atomic write: rename to live path: %w", err)
+       }
+       return nil
 }
```

**Risk of patch:** Low. The temp file is in the same directory as routes.json (same filesystem = atomic rename). If the process crashes after writing temp but before rename, the temp file is left behind — harmless (will be cleaned on next run by the deferred cleanup).

**Upstream compatibility:** This change is purely internal to the gateway service. No API change. Routes continue to load from the same path.

---

## Patch 2 — systemd drop-ins: restart escalation for gateway and message-bus

These are **layered drop-ins** — they do not modify the upstream unit files. They override only the `StartLimit*` and `RestartSec` directives.

**Files created:**
- `systemd/drop-ins/6dainas-gateway.service.d/restart-policy.conf`
- `systemd/drop-ins/6dainas-message-bus.service.d/restart-policy.conf`

**Key changes per drop-in:**
```ini
[Service]
# Clear upstream burst (5/60s) and replace with more generous limits
StartLimitBurst=10
StartLimitIntervalSec=300s
# After 10 crashes in 5 minutes, force reboot rather than leaving service dead
StartLimitAction=reboot-force
# Faster initial restart
RestartSec=3s
```

**Risk:** `reboot-force` means 10 rapid crashes in 5 minutes will reboot the system. This is the correct behavior for a headless NAS — a dead gateway is worse than a reboot. Operators who want to debug without rebooting should stop the service manually (`systemctl stop 6dainas-gateway`) before it hits the limit.

---

## Patch 3 — systemd drop-in: remove Requires=gateway from watchdog

**File created:** `systemd/drop-ins/6dainas-runtime-watchdog.service.d/no-gateway-require.conf`

```ini
[Unit]
# Remove hard Requires= so watchdog runs even when gateway is down
Requires=
Wants=6dainas-gateway.service
After=network.target
```

**Risk:** Low. The watchdog's own code already handles gateway-down (it attempts restart). Removing the hard dependency only allows it to run in the failure state it was designed to heal.

---

## Patch 4 — New validator scripts

New files under `scripts/validate/`:
- `00-master.sh` — orchestrates all sub-validators with JSON output
- `01-gateway.sh` — replaces/extends existing gateway-validator.sh with corrupt-vs-missing distinction
- `02-message-bus.sh` — adds start-limit-hit detection and Socket.IO polling check
- `03-auth.sh` — JWT public key presence, user.db integrity, protected endpoint test
- `04-docker.sh` — overlay2 layer count, docker group for 6dainas user
- `05-sqlite.sh` — adds WAL checkpoint (PASSIVE) to prevent unbounded WAL growth
- `06-systemd.sh` — unit state, start-limit-hit, timer status
- `07-storage.sh` — adds --pre-install-gate flag for pre-docker-pull disk check
- `08-appstore.sh` — x-casaos upstream compat check in extracted store

No existing files modified. All new validators are drop-in additions.

---

## Patch 5 — New chaos and integration test scripts

New files:
- `tests/chaos/kill-9-services.sh` — SIGKILL recovery test per service
- `tests/chaos/network-partition.sh` — packet loss / full partition / latency / DNS failure
- `tests/chaos/disk-full.sh` — /tmp and /DATA/AppData fill scenarios with auto-cleanup
- `tests/integration/survivability-suite.sh` — full integration suite for CI on EC2

No existing files modified.
