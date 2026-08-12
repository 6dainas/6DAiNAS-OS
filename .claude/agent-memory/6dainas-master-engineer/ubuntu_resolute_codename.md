---
name: ubuntu-resolute-codename
description: Ubuntu 26.xx dev release codename is 'resolute' — no distro-specific setup dir exists, causes harmless pushd warning
metadata:
  type: project
---

Setup scripts in `services/*/build/scripts/setup/service.d/<svc>/ubuntu/` only have a `jammy/` subdirectory. When running on Ubuntu Resolute, the `pushd ubuntu/resolute` in `__get_setup_script_directory_by_os_release()` fails with "No such file or directory". The `||` fallback to `pushd ubuntu` succeeds, so setup completes correctly.

Fix for next release: Add `resolute` symlinks pointing to the generic ubuntu handler, OR add `2>/dev/null` to the inner `pushd` call on line 18 of each setup script.

The fallback chain is: `ubuntu/<codename>/` → `ubuntu/` → `ID_LIKE` → fail. As long as `ubuntu/setup-<svc>.sh` exists, new Ubuntu codenames degrade gracefully (cosmetic stderr noise only).

**How to apply:** Any time user reports `pushd: <codename>: No such file or directory` during install, this is harmless. Confirm setup completed (service is running) before investigating further.
