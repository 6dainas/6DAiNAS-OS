---
name: project-path-split
description: Live system uses /etc/casaos legacy paths but repo templates target /etc/6dainas-os — installed service files not rebuilt for beta.3
metadata:
  type: project
---

The v0.6.0-beta.3 release tarballs were built before the BUG-011 path-rename commit was packaged. As a result:

- All installed `/usr/lib/systemd/system/6dainas*.service` files reference `/etc/casaos`, `/var/run/casaos`, `/var/lib/casaos`
- The repo-side templates in `services/*/build/sysroot/` reference `/etc/6dainas-os` and `/var/lib/6dainas-os`
- The live config directory is `/etc/casaos/` (real) — NOT `/etc/6dainas-os/` (which does not exist on the installed system)
- `/var/run/casaos/` is the live runtime dir; `/var/run/6dainas-os/` does not exist
- `6dainas-migrate-paths.sh` has NOT been run — do not suggest running it without explicit user request

**Why:** BUG-011 commit only changed the repo template files, not the already-uploaded release artifacts on install.6dainas.cloud

**How to apply:** Before recommending any path change, check which directory is real: `ls /etc/casaos/ /etc/6dainas-os/ 2>/dev/null`. Trust what exists on disk. The release gate CI check to add: `grep -r "/etc/casaos" services/*/build/sysroot/ --include="*.service"` must be empty before any release cut.

See also [[rclone-missing]], [[appstore-default-missing]]
