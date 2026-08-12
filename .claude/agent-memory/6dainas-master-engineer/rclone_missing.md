---
name: rclone-missing
description: rclone binary not installed; rclone.service deployed but disabled; causes 5-second error loop in core-api
metadata:
  type: project
---

`rclone` is not listed in `CASA_DEPANDS_PACKAGE` in `installer/install.sh` but the `rclone.service` unit file is deployed by the core-api tarball. The service is `disabled` at `/usr/lib/systemd/system/rclone.service`. Result: `/var/run/rclone/rclone.sock` never exists, and the core-api service logs a RESTY error every 5 seconds.

Fix: `sudo apt-get install -y rclone && sudo systemctl enable --now rclone.service`

Also create `/etc/tmpfiles.d/rclone.conf` with `d /var/run/rclone 0755 root root - -` for reboot survival.

**Why:** rclone was added as a cloud-mount dependency but never added to the installer dependency list.

**How to apply:** Whenever the user reports repeated rclone.sock errors in 6dainas.service journal, this is the root cause.
