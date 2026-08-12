---
name: appstore-default-missing
description: Default appstore directory never created at startup — app-management logs error but self-heals via remote download
metadata:
  type: project
---

The `NewDefaultAppStore()` function in `services/app-management/service/appstore.go` line 270 looks for `${AppStorePath}/default`. On a fresh install:

- `AppStorePath = /var/lib/casaos/appstore` (from `/etc/casaos/app-management.conf`)
- `/var/lib/casaos/appstore/default` does NOT exist
- The CDN-downloaded content lands at a deeply nested path: `/var/lib/casaos/appstore/cdn.jsdelivr.net/<hash>/build/sysroot/var/lib/casaos/appstore/default.new/`
- The `99-setup-appstore.sh` script was written to promote `default.new` → `default` but is NOT called by the main installer

Fix: Manually `cp -a <nested-default.new> /var/lib/casaos/appstore/default` then restart 6dainas-app-management.

**Why:** The app-store-api component (which was responsible for the default store creation) is a separate package not installed in the 6DAiNAS-OS self-contained release.

**How to apply:** "default appstore not found" error at startup is always this issue. Service still works — it falls back to remote CDN stores after ~30-60s download.
