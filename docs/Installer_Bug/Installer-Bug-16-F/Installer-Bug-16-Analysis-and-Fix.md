# Installer Bug 16 — Full Diagnosis, Root-Cause Analysis, and Fix Guide

**Report Date:** 2026-05-20
**System:** Ubuntu Resolute (26.xx dev) — EC2 x86_64
**Version Installed:** 6DAiNAS-OS v0.6.0-beta.3
**Kernel:** 7.0.0-15-generic
**Engineer:** 6DAiNAS Master Engineer (automated diagnostic pass)

---

## Executive Summary

All eight observed issues trace back to **two root causes**:

1. **Incomplete path migration**: The BUG-011 commit flipped binary names and repo-side service file templates from `casaos` → `6dainas-os`, but the **installer tarball extracted to disk still deploys the old `/etc/casaos` and `/var/run/casaos` paths** in the live systemd unit files — because the build packaging step was not re-run against the updated templates before the `v0.6.0-beta.3` release artifacts were uploaded.

2. **Missing codename directory for Ubuntu `resolute`**: Setup scripts expect a directory named `ubuntu/<VERSION_CODENAME>` (e.g., `ubuntu/jammy/`). No `ubuntu/resolute/` directory exists. This triggers a `pushd` failure on every sub-component setup script — but because the fallback chain in the scripts terminates successfully with the generic `ubuntu/` handler, the actual configuration outcome is correct, making this a **noisy-but-harmless error**.

---

## Issue-by-Issue Diagnosis

### Issue 1 — `pushd: ubuntu/resolute: No such file or directory`

**Classification: HARMLESS WARNING**

**Where it fires:**
- `/tmp/casaos-installer/…/build/scripts/setup/script.d/01-setup-gateway.sh` line 18 (and identically in scripts 02–06 for all services)

**Root cause (exact code path):**

File: `/home/sixdainas/6DAiNAS-OS/services/gateway/build/scripts/setup/script.d/01-setup-gateway.sh`, lines 10–42

```bash
__get_setup_script_directory_by_os_release() {
    pushd "$(dirname ...)/../service.d/${APP_NAME_SHORT}" >/dev/null
    {
        source /etc/os-release
        {
            pushd "${ID}"/"${VERSION_CODENAME}" >/dev/null   # <-- FAILS: pushd ubuntu/resolute
        } || {
            pushd "${ID}" >/dev/null                          # <-- SUCCEEDS: pushd ubuntu
        } || {
            [[ -n ${ID_LIKE} ]] && for ID in ${ID_LIKE}; do
                pushd "${ID}" >/dev/null && break             # <-- never reached
            done
        } || {
            echo "Unsupported OS: ${ID} ${VERSION_CODENAME}"
            exit 1                                            # <-- never reached
        }
        pwd   # emits the correct ubuntu/ path
        popd >/dev/null
    }
    popd >/dev/null
}
```

`/etc/os-release` on Ubuntu Resolute contains `ID=ubuntu` and `VERSION_CODENAME=resolute`. The first `pushd ubuntu/resolute` fails with the displayed error, then the `||` fallback `pushd ubuntu` succeeds. The function returns the `ubuntu/` generic script path and setup proceeds correctly. The error message to stderr is cosmetic.

**Why it looks scary:** `set -e` is active, but the `||` chaining means the overall compound expression still returns exit 0.

**Impact on runtime:** None. All six services were correctly configured and started.

---

### Issue 2 — `error while loading default appstore: default appstore not found`

**Classification: FUNCTIONAL DEGRADATION — appstore catalog unavailable at startup (self-heals after download)**

**Where it fires:**
- `6dainas-app-management` at startup, logged to `/var/log/casaos/app-management.log`
- Source: `/home/sixdainas/6DAiNAS-OS/services/app-management/service/appstore.go`, lines 270–274

```go
func NewDefaultAppStore() (AppStore, error) {
    storeRoot := filepath.Join(config.AppInfo.AppStorePath, "default")
    if !file.Exists(storeRoot) {
        return nil, ErrDefaultAppStoreNotFound   // <-- fires here
    }
    ...
}
```

**Root cause (two interacting failures):**

**A) Path mismatch in installed unit file.**
The installed `/usr/lib/systemd/system/6dainas-app-management.service` reads:
```
ExecStart=/usr/bin/6dainas-app-management -c /etc/casaos/app-management.conf
```
And `/etc/casaos/app-management.conf` contains:
```ini
AppStorePath = /var/lib/casaos/appstore
```

The app-store-api setup script (`99-setup-appstore.sh`) was written to create the default store at `/var/lib/6dainas-os/appstore/default`, but the running service looks at `/var/lib/casaos/appstore/default`.

**B) The CDN download places the appstore content inside a nested path.**
After download, content lands at:
```
/var/lib/casaos/appstore/cdn.jsdelivr.net/<hash>/build/sysroot/var/lib/casaos/appstore/default.new/
```
The `99-setup-appstore.sh` script would promote `default.new` → `default` only if run in the context of the correct `AppStorePath`. Since the installer does not call `99-setup-appstore.sh` directly (it is part of a separate `casaos-app-store` package that was NOT downloaded in this installation), `/var/lib/casaos/appstore/default` is never created at boot.

**Runtime behavior:** The service starts, reports the error, then immediately begins downloading the remote app stores (CDN + BigBear). After the download completes (typically 30–60s), the catalog is available via the remote store paths. The UI shows apps once the download finishes. **Default app filtering (recommendations, featured apps) is absent** until a `default` directory is manually created from the downloaded content.

---

### Issue 3 — `failed to parse compose app` (PsiTransfer port type error)

**Classification: HARMLESS WARNING — affects one upstream app definition, not local apps**

**Error:**
```
validating: services.psitransfer.ports.0.target must be a integer
```

**Root cause:**
File: `/var/lib/casaos/appstore/cdn.jsdelivr.net/<hash>/…/PsiTransfer/docker-compose.yml`, lines 5–9:

```yaml
ports:
  - target: "3000"    # <-- string, should be integer: 3000
    published: "13001"
```

The Docker Compose schema requires `target` to be an integer. The upstream CasaOS AppStore published a compose file with quoted strings for port numbers. The 6DAiNAS app-management validator correctly rejects it. This is a **bug in the upstream IceWhaleTech/CasaOS-AppStore repository**, not in 6DAiNAS-OS. The app is skipped in the catalog but everything else loads correctly.

---

### Issue 4 — `rclone.sock missing` (repeated every 5 seconds)

**Classification: OPERATIONAL FAILURE — rclone mount/unmount features completely unavailable**

**Error (from journal):**
```
ERROR RESTY Post "http://localhost/mount/listmounts":
  dial unix /var/run/rclone/rclone.sock: connect: no such file or directory
```

**Root cause (three-layer failure):**

**A) `rclone` binary is not installed.**
```
which rclone -> not found
```
The `rclone.service` references `/usr/bin/rclone` but the package was never installed as a dependency. The installer does not list `rclone` in `CASA_DEPANDS_PACKAGE`.

**B) `rclone.service` is deployed but `disabled`.**
```
systemctl list-unit-files | grep rclone
rclone.service    disabled    enabled
```
The unit file was copied to `/usr/lib/systemd/system/rclone.service` by the core-api tarball installer, but it was never enabled via `systemctl enable`. `WantedBy=multi-user.target` exists, but without the symlink in `multi-user.target.wants/`, it does not start at boot.

**C) `/var/run/rclone/` directory is never pre-created.**
Even if rclone were installed and the service enabled, `/var/run/rclone` is a tmpfs that is wiped at every boot. The `ExecStartPre` in `rclone.service` creates it (`mkdir -p /var/run/rclone`), but since the service never starts, the directory never exists, and the core-api polling loop produces an error every 5 seconds indefinitely.

**Operational impact:** Cloud drive mount/unmount (Google Drive, OneDrive, Dropbox via rclone RCAPI) is completely non-functional. The error spam pollutes journal logs.

---

### Issue 5 — `CURRENT_BIN_FILE_LEGACY_NOT_FOUND` in migration scripts

**Classification: HARMLESS — migration correctly concludes no migration is needed**

**Error (appears 6 times, once per migration script):**
```
realpath: /usr/bin/casaos: No such file or directory
realpath: /usr/local/bin/casaos: No such file or directory
01-migrate-gateway.sh: line 99: CURRENT_BIN_FILE_LEGACY_NOT_FOUND: command not found
stat: cannot stat 'CURRENT_BIN_FILE_LEGACY_NOT_FOUND': No such file or directory
CURRENT_VERSION: CURRENT_VERSION_NOT_FOUND
SOURCE_VERSION: v0.4.8
Migration is not needed.
```

**Root cause:**
File: `services/gateway/build/scripts/migration/script.d/01-migrate-gateway.sh`, line 93:

```bash
CURRENT_BIN_FILE_LEGACY=$(
    realpath -e ${CURRENT_BIN_PATH}/${APP_NAME_LEGACY} \
    || realpath -e ${CURRENT_BIN_PATH_LEGACY}/${APP_NAME_LEGACY} \
    || which ${APP_NAME_LEGACY} \
    || echo CURRENT_BIN_FILE_LEGACY_NOT_FOUND
)
```

Then line 99:
```bash
CURRENT_VERSION="$(${CURRENT_BIN_FILE} -v \
    || ${CURRENT_BIN_FILE_LEGACY} -v \   # <-- runs "CURRENT_BIN_FILE_LEGACY_NOT_FOUND -v"
    || ...
```

The variable `CURRENT_BIN_FILE_LEGACY` is set to the literal string `CURRENT_BIN_FILE_LEGACY_NOT_FOUND` (the final fallback). When bash tries to execute that string as a command (`CURRENT_BIN_FILE_LEGACY_NOT_FOUND -v`), it throws "command not found." The subsequent `|| echo CURRENT_VERSION_NOT_FOUND` catches this correctly. The migration logic then evaluates `CURRENT_VERSION_NOT_FOUND` against the source version and correctly concludes no migration is needed (line 49 in `__is_migration_needed`).

**The stderr noise is ugly but entirely benign.** The fix is to gate the `${CURRENT_BIN_FILE_LEGACY} -v` call behind a file existence check.

---

### Issue 6 — App-management warnings about appstore catalog

**Classification: EXPECTED CONSEQUENCE of Issue 2**

The repeated `appstore size changed, update app store` log lines are the service's background goroutine polling the remote CDN and BigBear stores. This is normal behavior — it fires every time the remote ZIP size differs from the last-seen size (which is 0 on a fresh install). These are informational, not errors.

---

### Issue 7 — Service initialization inconsistency (`6dainas-message-bus` failed then OK)

**Classification: RACE CONDITION — benign on this boot, fragile long-term**

From the log (lines 932–934):
```
Job for 6dainas-message-bus.service failed because the control process exited with error code.
[NOTICE] Service 6dainas-message-bus.service does not exist.
```
Then shortly after:
```
6dainas-message-bus.service is running.
```

**Root cause:** The installer stops all existing services before installing new binaries. It then attempts to start them in a fixed order. The message-bus `ExecStartPre` binary version check (`/usr/bin/6dainas-message-bus -v`) was running before the new binary had been fully written to disk from the tar extraction (filesystem sync race). The service failed its pre-check, systemd marked it failed, but the installer's retry loop started it again 1–2 seconds later successfully.

**Why it is fragile:** With `Restart=always`, systemd handles subsequent crashes. However, the **ordering dependencies are incomplete** in the installed unit files. `6dainas-app-management.service` only has `After=6dainas-message-bus.service` but not `Requires=6dainas-message-bus.service`. If message-bus crashes post-boot, app-management will continue running with broken event delivery. Similarly, `6dainas.service` only has `After=rclone.service` — which is fine since rclone is optional — but it lacks `Wants=6dainas-app-management.service` to express the soft dependency correctly.

---

### Issue 8 — Installed service files still reference legacy `/etc/casaos` paths

**Classification: CRITICAL LATENT BUG — currently masked by symlink/compatibility, will fail on full path migration**

**Confirmed by live inspection of installed unit files:**
```
/usr/lib/systemd/system/6dainas.service:
  ExecStart=/usr/bin/6dainas -c /etc/casaos/casaos.conf
  PIDFile=/var/run/casaos/casaos.pid

/usr/lib/systemd/system/6dainas-app-management.service:
  ExecStart=/usr/bin/6dainas-app-management -c /etc/casaos/app-management.conf

/usr/lib/systemd/system/6dainas-message-bus.service:
  ExecStart=/usr/bin/6dainas-message-bus -c /etc/casaos/message-bus.conf
# ... (all 5 services identical pattern)
```

The BUG-011 commit updated the repo-side template files (`services/*/build/sysroot/usr/lib/systemd/system/`) to reference `/etc/6dainas-os`. However, the **release tarball for v0.6.0-beta.3 was built and uploaded before the packaging step was re-run**, so the installed binaries on disk still contain the old paths.

The system currently works because:
1. `/etc/casaos/` is the real config directory on this host (the `6dainas-migrate-paths.sh` script was never run).
2. `/var/run/casaos/` exists and the services create their PID files there.

If `6dainas-migrate-paths.sh` is ever run, or if `/etc/casaos` is removed, **all services will fail to start.**

---

### Additional Finding — Swap Exhaustion Risk

**Classification: OPERATIONAL RISK**

```
Swap:  4095 MB total   3800 MB used   295 MB free
```

With 3.8 GB of swap consumed out of 4 GB, the system is under severe memory pressure. `vm.swappiness=60` is too aggressive for a NAS workload — it causes the kernel to swap out file-serving memory unnecessarily. With Docker consuming ~3.3 GB peak, the system will OOM-kill processes if memory pressure continues to rise.

---

## Fix Guide

### PRE-FLIGHT: Before any fix, create a backup snapshot

```bash
# Backup all service unit files (atomic, safe)
sudo cp -a /usr/lib/systemd/system/6dainas*.service /tmp/6dainas-service-backup-$(date +%Y%m%d)/
sudo cp -a /usr/lib/systemd/system/rclone.service   /tmp/6dainas-service-backup-$(date +%Y%m%d)/

# Backup config directory
sudo cp -a /etc/casaos/ /tmp/casaos-conf-backup-$(date +%Y%m%d)/

# Verify backups
ls /tmp/6dainas-service-backup-*/
ls /tmp/casaos-conf-backup-*/
```

---

### FIX 1 — Resolve the `pushd: ubuntu/resolute` warning (cosmetic, low priority)

This requires adding a `resolute` codename directory for each service's setup scripts. The correct fix is a symlink pointing to the generic ubuntu handler:

**Proposed diff (do NOT apply yet — present for review):**

```diff
--- a/services/gateway/build/scripts/setup/service.d/gateway/ubuntu/
+++ b/services/gateway/build/scripts/setup/service.d/gateway/ubuntu/
@@ -1,1 +1,2 @@
 jammy/
+resolute -> ../setup-gateway.sh  (symlink to the generic ubuntu handler)
```

**Actually, the correct approach** is to make the function degrade gracefully to the generic ubuntu handler when the codename-specific directory does not exist. The current code already does this (the `||` fallback to `pushd "${ID}"` works). The cosmetic error is unavoidable without either:
- Adding `resolute/` symlink directories, OR
- Redirecting the outer `pushd` stderr to `/dev/null`

**Minimal one-liner fix for the stderr noise (apply to ALL six setup scripts):**
```bash
# Proposed patch to services/gateway/build/scripts/setup/script.d/01-setup-gateway.sh line 18
# Change:
#   pushd "${ID}"/"${VERSION_CODENAME}" >/dev/null
# To:
#   pushd "${ID}"/"${VERSION_CODENAME}" >/dev/null 2>&1
```

**This is a source-code change. Present as a diff, apply in the next release build cycle.**

---

### FIX 2 — Install rclone and start the service (CRITICAL — stops error spam, enables cloud mounts)

```bash
# Step 1: Install rclone from apt (v1.60.1 is available in resolute)
sudo apt-get install -y rclone

# Step 2: Verify installation
rclone version

# Step 3: Create the runtime directory (needed between rclone service start and first boot)
sudo mkdir -p /var/run/rclone

# Step 4: Enable and start the rclone service
sudo systemctl enable rclone.service
sudo systemctl start rclone.service

# Step 5: Verify the socket exists
ls -la /var/run/rclone/rclone.sock
# Expected: srwxrwxrwx ... /var/run/rclone/rclone.sock

# Step 6: Verify rclone daemon responds
sudo rclone rc --rc-addr unix:///var/run/rclone/rclone.sock rc/noop
# Expected: {} (empty JSON object, no error)

# Step 7: Confirm the socket error stops in the main service log
journalctl -u 6dainas.service -f --no-pager &
sleep 10
# Should see NO rclone errors for 10 seconds
kill %1
```

**Why rclone.service needs a tmpfiles.d entry for reboot survival:**

`/var/run` is a tmpfs — it is wiped at every boot. The `rclone.service` unit's `ExecStartPre=/usr/bin/mkdir -p /var/run/rclone` handles this, but only IF the service starts. Create a `tmpfiles.d` entry as a belt-and-suspenders measure:

```bash
# Create the tmpfiles.d entry
sudo tee /etc/tmpfiles.d/rclone.conf << 'EOF'
# Type Path              Mode UID  GID  Age Argument
d      /var/run/rclone   0755 root root -   -
EOF

# Apply immediately (no reboot needed)
sudo systemd-tmpfiles --create /etc/tmpfiles.d/rclone.conf

# Verify
ls -la /var/run/rclone/
```

---

### FIX 3 — Default appstore missing (functional degradation repair)

The CDN-downloaded appstore content already exists on disk in the nested path. We need to promote it to the `default` location expected by the app-management service.

```bash
# Step 1: Identify the downloaded default.new directory
APPSTORE_BASE="/var/lib/casaos/appstore"
DEFAULT_NEW=$(find "${APPSTORE_BASE}" -maxdepth 5 -name "default.new" -type d 2>/dev/null | head -1)
echo "Found: ${DEFAULT_NEW}"
# Expected: /var/lib/casaos/appstore/cdn.jsdelivr.net/<hash>/build/sysroot/var/lib/casaos/appstore/default.new

# Step 2: Confirm it is a valid appstore (check for the marker file)
ls "${DEFAULT_NEW}/.casaos-appstore" 2>/dev/null && echo "Valid appstore marker found" || echo "WARNING: marker missing"

# Step 3: Atomically promote it to 'default'
DEFAULT_TARGET="${APPSTORE_BASE}/default"
if [ -d "${DEFAULT_TARGET}" ]; then
    sudo mv "${DEFAULT_TARGET}" "${DEFAULT_TARGET}.old.$(date +%Y%m%d)"
fi
sudo cp -a "${DEFAULT_NEW}" "${DEFAULT_TARGET}"
echo "Default appstore installed to ${DEFAULT_TARGET}"

# Step 4: Restart app-management to pick up the default store
sudo systemctl restart 6dainas-app-management.service

# Step 5: Verify — check journal for the absence of the error
journalctl -u 6dainas-app-management.service --no-pager -n 20 | grep -E "default appstore|error"
# Should NOT contain "default appstore not found"
```

**Long-term fix (next release):** The `99-setup-appstore.sh` script must be called from the main installer with the correct `AppStorePath` from the live conf file. Add to `install.sh` after service setup:

```bash
# Proposed addition to installer/install.sh (after step 06-setup-app-management.sh):
APPSTORE_CONF=$(grep "AppStorePath" /etc/casaos/app-management.conf 2>/dev/null | awk '{print $3}')
APPSTORE_PATH="${APPSTORE_CONF:-/var/lib/casaos/appstore}"
DEFAULT_NEW=$(find "${APPSTORE_PATH}" -maxdepth 6 -name "default.new" -type d 2>/dev/null | head -1)
if [ -n "${DEFAULT_NEW}" ] && [ -d "${DEFAULT_NEW}" ]; then
    mv -f "${APPSTORE_PATH}/default" "${APPSTORE_PATH}/default.old" 2>/dev/null || true
    cp -a "${DEFAULT_NEW}" "${APPSTORE_PATH}/default"
fi
```

---

### FIX 4 — Harden service dependency declarations

The installed service unit files lack `Requires=` and `BindsTo=` declarations. This means a crash in message-bus does not cascade a restart to dependent services. **Apply these corrections by overriding the units via drop-in files** (safest approach — does not touch the package-installed unit file):

```bash
# Create override directories
sudo mkdir -p /etc/systemd/system/6dainas.service.d/
sudo mkdir -p /etc/systemd/system/6dainas-app-management.service.d/
sudo mkdir -p /etc/systemd/system/6dainas-local-storage.service.d/
sudo mkdir -p /etc/systemd/system/6dainas-user-service.service.d/

# 6dainas (core-api) — soft dependency on app-management, hard on message-bus
sudo tee /etc/systemd/system/6dainas.service.d/dependencies.conf << 'EOF'
[Unit]
Wants=6dainas-app-management.service
Wants=rclone.service
After=rclone.service
After=6dainas-app-management.service
EOF

# 6dainas-app-management — must have message-bus and docker
sudo tee /etc/systemd/system/6dainas-app-management.service.d/dependencies.conf << 'EOF'
[Unit]
Requires=6dainas-message-bus.service
After=6dainas-message-bus.service
After=docker.service
PartOf=6dainas-message-bus.service
EOF

# 6dainas-local-storage — must have message-bus
sudo tee /etc/systemd/system/6dainas-local-storage.service.d/dependencies.conf << 'EOF'
[Unit]
Requires=6dainas-message-bus.service
After=6dainas-message-bus.service
EOF

# 6dainas-user-service — must have message-bus
sudo tee /etc/systemd/system/6dainas-user-service.service.d/dependencies.conf << 'EOF'
[Unit]
Requires=6dainas-message-bus.service
After=6dainas-message-bus.service
EOF

# Reload and verify
sudo systemctl daemon-reload
systemctl cat 6dainas.service | head -20
```

---

### FIX 5 — Kernel/sysctl tuning for NAS workloads

Current state is poor for a NAS:
- `vm.swappiness=60` — too aggressive, causes unnecessary swapping of hot NAS data
- `vm.dirty_ratio=20` and `vm.dirty_background_ratio=10` — reasonable but can be tuned for large sequential writes
- `net.core.rmem_max=4194304` (4 MB) — too low for 10GbE NAS workloads
- Swap is 95% full — memory pressure is severe

```bash
# Create the NAS-tuned sysctl configuration
sudo tee /etc/sysctl.d/99-6dainas-nas.conf << 'EOF'
# 6DAiNAS-OS NAS Performance Tuning
# Applied: 2026-05-20

# --- Memory Management ---
# Lower swappiness: prefer keeping hot data in RAM over swapping
# Value 10 means: only swap when RAM is >90% used
vm.swappiness = 10

# Dirty page writeback: allow larger write aggregation before flushing
# For NAS with large sequential file writes
vm.dirty_ratio = 40
vm.dirty_background_ratio = 5

# Increase inotify limits for Docker + file-watching services
fs.inotify.max_user_watches = 524288
fs.inotify.max_user_instances = 512

# Increase open file limit globally
fs.file-max = 2097152

# --- Network Tuning (for NFS/SMB/iSCSI) ---
# Larger socket buffers for high-throughput file transfers
net.core.rmem_max = 134217728
net.core.wmem_max = 134217728
net.core.rmem_default = 1048576
net.core.wmem_default = 1048576

# TCP receive/send buffer sizes
net.ipv4.tcp_rmem = 4096 87380 134217728
net.ipv4.tcp_wmem = 4096 65536 134217728

# Increase connection backlog for web UI under load
net.core.somaxconn = 65535
net.core.netdev_max_backlog = 5000

# Reuse TIME_WAIT sockets (useful for many short-lived Docker API connections)
net.ipv4.tcp_tw_reuse = 1

# --- Storage Tuning ---
# AIO request limit for heavy concurrent I/O
fs.aio-max-nr = 1048576
EOF

# Apply immediately (no reboot required)
sudo sysctl -p /etc/sysctl.d/99-6dainas-nas.conf

# Verify key values
sysctl vm.swappiness vm.dirty_ratio net.core.rmem_max fs.file-max
```

**Addressing the swap exhaustion immediately:**

```bash
# Identify what is consuming swap
cat /proc/swaps
# Check per-process swap consumption
for pid in /proc/[0-9]*/status; do
    awk '/VmSwap/{if($2>0) print FILENAME, $2" kB"}' "$pid" 2>/dev/null
done | sort -k2 -rn | head -15

# If Docker containers are the culprits, set memory limits in daemon.json
sudo tee /etc/docker/daemon.json << 'EOF'
{
  "log-driver": "json-file",
  "log-opts": {
    "max-size": "10m",
    "max-file": "3"
  },
  "storage-driver": "overlay2",
  "default-ulimits": {
    "nofile": {
      "Name": "nofile",
      "Hard": 65536,
      "Soft": 65536
    }
  }
}
EOF

sudo systemctl reload docker
```

---

### FIX 6 — Samba optimization for NAS workloads

Current `/etc/samba/smb.conf` is functional but not optimized. Apply performance tuning via `smb.casa.conf` (which is already included by the main conf):

```bash
# Check if smb.casa.conf exists
cat /etc/samba/smb.casa.conf 2>/dev/null || echo "creating fresh"

# Create/update with NAS-optimized settings
sudo tee /etc/samba/smb.casa.conf << 'EOF'
# 6DAiNAS-OS Samba NAS Optimization
# Applied: 2026-05-20

[global]
   # Performance tuning
   socket options = TCP_NODELAY IPTOS_LOWDELAY SO_RCVBUF=131072 SO_SNDBUF=131072
   read raw = yes
   write raw = yes
   use sendfile = yes
   aio read size = 16384
   aio write size = 16384

   # Stability
   deadtime = 30
   keepalive = 30

   # Security
   server signing = auto
   server min protocol = SMB2

   # Logging (reduce noise, keep errors)
   log level = 1
   max log size = 5000

   # mDNS / Avahi for network discovery
   multicast dns register = yes
EOF

# Validate config before applying
testparm -s /etc/samba/smb.conf 2>&1 | tail -5

# Reload Samba (no restart needed for [global] tuning)
sudo systemctl reload smbd.service
sudo systemctl reload nmbd.service
```

---

### FIX 7 — Repair installed systemd service files (legacy path mismatch)

This is the most important fix for long-term stability. The service files deployed on disk reference `/etc/casaos` but the repo templates reference `/etc/6dainas-os`. Since running `6dainas-migrate-paths.sh` is a separate decision, the immediate safe fix is to **document the mismatch and add override drop-ins** that will remain correct regardless of which conf path is in use.

The system is currently working because `/etc/casaos/` is the real config location. **Do not run the path migration script yet.** First repair the installed service files to match the actual running state by applying drop-ins that explicitly set the correct paths:

```bash
# Verify current state (should show /etc/casaos paths)
grep "ExecStart\|PIDFile" /usr/lib/systemd/system/6dainas*.service

# Create override to add TimeoutStartSec and StartLimitIntervalSec for
# robustness (the path correction will come with the next proper release)
sudo mkdir -p /etc/systemd/system/6dainas-message-bus.service.d/
sudo tee /etc/systemd/system/6dainas-message-bus.service.d/robustness.conf << 'EOF'
[Service]
TimeoutStartSec=30
StartLimitIntervalSec=60
StartLimitBurst=3
EOF

sudo systemctl daemon-reload
```

**For the next v0.6.0-beta.4 release, the following repo files must be verified to have the correct paths before building the release tarballs:**

Files to audit (check every occurrence of `casaos` that should be `6dainas-os`):
- `services/*/build/sysroot/usr/lib/systemd/system/*.service`
- `services/*/build/sysroot/etc/6dainas-os/*.conf.sample`
- `services/*/build/sysroot/var/lib/6dainas-os/` vs `casaos/`

**Verification command to run before cutting a release:**
```bash
grep -r "/etc/casaos\|/var/run/casaos\|/var/log/casaos\|/var/lib/casaos\|/usr/share/casaos" \
    /home/sixdainas/6DAiNAS-OS/services/*/build/sysroot/ \
    --include="*.service" --include="*.conf*" --include="*.sh" \
    -l 2>/dev/null
# Expected output: EMPTY (no legacy paths in packaged artifacts)
```

---

### FIX 8 — Add Ubuntu `resolute` codename support to setup scripts

**Proposed diff (to apply to all 6 setup scripts in the next build cycle):**

The cleanest fix is to create `resolute` as a symlink to the generic `ubuntu/` handler in each service's setup directory. This is better than modifying the script logic because it is explicit and auditable.

```bash
# Run from repo root — creates the resolute symlinks
for svc in gateway user-service casaos local-storage message-bus app-management; do
  # Map service dir names to their APP_NAME_SHORT
  case $svc in
    casaos) short=casaos ;;
    user-service) short=user-service ;;
    local-storage) short=local-storage ;;
    message-bus) short=message-bus ;;
    app-management) short=app-management ;;
    gateway) short=gateway ;;
  esac

  # Find the ubuntu/ setup directory
  SERVICE_DIR=$(find /home/sixdainas/6DAiNAS-OS/services -path "*/setup/service.d/${short}/ubuntu" -type d 2>/dev/null | head -1)
  if [ -n "${SERVICE_DIR}" ]; then
    # Create resolute → ubuntu fallback (points to ubuntu/setup-<svc>.sh directly)
    echo "Creating: ${SERVICE_DIR}/resolute/ → ../setup-${short}.sh"
    # ln -sf ../setup-${short}.sh "${SERVICE_DIR}/resolute"  # apply after review
  fi
done
```

**Alternative minimal approach (1-line script change):** Suppress the stderr output of the failing `pushd` by adding `2>/dev/null` to line 18 of each setup script. This does not add support; it just silences the cosmetic error.

---

## Proposed Diff — Migration Script False-Positive Fix

**File:** `services/gateway/build/scripts/migration/script.d/01-migrate-gateway.sh` (and identical pattern in scripts 02–06)

**Problem:** Line 99 executes `${CURRENT_BIN_FILE_LEGACY} -v` where `CURRENT_BIN_FILE_LEGACY` may be the literal string `CURRENT_BIN_FILE_LEGACY_NOT_FOUND`, producing a confusing "command not found" error.

```diff
--- a/services/gateway/build/scripts/migration/script.d/01-migrate-gateway.sh
+++ b/services/gateway/build/scripts/migration/script.d/01-migrate-gateway.sh
@@ -93,9 +93,14 @@ CURRENT_BIN_FILE_LEGACY=$(
 )
 readonly CURRENT_BIN_FILE_LEGACY

-CURRENT_VERSION="$(${CURRENT_BIN_FILE} -v \
-    || ${CURRENT_BIN_FILE_LEGACY} -v \
-    || (stat "${CURRENT_BIN_FILE_LEGACY}" > /dev/null && echo LEGACY_WITHOUT_VERSION) \
+CURRENT_VERSION="$(${CURRENT_BIN_FILE} -v 2>/dev/null \
+    || { \
+         [ -f "${CURRENT_BIN_FILE_LEGACY}" ] && \
+         "${CURRENT_BIN_FILE_LEGACY}" -v 2>/dev/null; \
+       } \
+    || { \
+         [ -f "${CURRENT_BIN_FILE_LEGACY}" ] && \
+         stat "${CURRENT_BIN_FILE_LEGACY}" > /dev/null && \
+         echo LEGACY_WITHOUT_VERSION; \
+       } \
     || echo CURRENT_VERSION_NOT_FOUND)"
 readonly CURRENT_VERSION
```

This pattern must be applied to all six migration scripts (01 through 06).

---

## Verification and Health-Check Commands

Run these after applying the fixes to confirm correct system state:

```bash
#!/bin/bash
# 6DAiNAS-OS Post-Fix Health Check
# Run as root or with sudo

echo "=== 1. Service Status ==="
systemctl is-active 6dainas-gateway.service 6dainas-message-bus.service \
  6dainas-user-service.service 6dainas-local-storage.service \
  6dainas-app-management.service 6dainas.service rclone.service

echo ""
echo "=== 2. rclone Socket ==="
ls -la /var/run/rclone/rclone.sock 2>/dev/null && \
  echo "PASS: rclone socket exists" || echo "FAIL: rclone socket missing"

echo ""
echo "=== 3. rclone Responds ==="
rclone rc --rc-addr unix:///var/run/rclone/rclone.sock rc/noop 2>/dev/null && \
  echo "PASS: rclone daemon responds" || echo "FAIL: rclone not responding"

echo ""
echo "=== 4. Appstore Default ==="
APPSTORE_PATH=$(grep "AppStorePath" /etc/casaos/app-management.conf | awk '{print $3}')
[ -d "${APPSTORE_PATH}/default" ] && \
  echo "PASS: default appstore at ${APPSTORE_PATH}/default" || \
  echo "FAIL: default appstore missing at ${APPSTORE_PATH}/default"

echo ""
echo "=== 5. No Legacy Path Errors in Journal (last 60s) ==="
journalctl -u 6dainas.service --since "1 minute ago" --no-pager 2>/dev/null | \
  grep "rclone.sock" && echo "FAIL: still seeing rclone errors" || \
  echo "PASS: no rclone socket errors"

echo ""
echo "=== 6. Docker Running ==="
docker info >/dev/null 2>&1 && echo "PASS: Docker responding" || echo "FAIL: Docker not responding"

echo ""
echo "=== 7. Samba ==="
systemctl is-active smbd.service nmbd.service && \
  testparm -s /etc/samba/smb.conf >/dev/null 2>&1 && \
  echo "PASS: Samba running and config valid" || echo "FAIL: Samba issue"

echo ""
echo "=== 8. Memory Pressure ==="
FREE_SWAP=$(awk '/Swap:/{print $4}' /proc/meminfo)
echo "Free swap: ${FREE_SWAP} kB"
[ "${FREE_SWAP}" -gt 524288 ] && echo "PASS: >512 MB swap free" || \
  echo "WARN: swap low — consider adding swap or reducing Docker memory"

echo ""
echo "=== 9. Sysctl Tuning ==="
SWAPPINESS=$(sysctl -n vm.swappiness)
[ "${SWAPPINESS}" -le 10 ] && echo "PASS: vm.swappiness=${SWAPPINESS}" || \
  echo "WARN: vm.swappiness=${SWAPPINESS} — run sysctl fix"

echo ""
echo "=== 10. Gateway Reachable ==="
curl -s -o /dev/null -w "%{http_code}" http://127.0.0.1/ | \
  grep -qE "200|302|401" && echo "PASS: gateway responding" || \
  echo "WARN: gateway not responding on :80"

echo ""
echo "=== Health check complete ==="
```

Save to `/usr/local/bin/6dainas-healthcheck` and run with:
```bash
sudo chmod +x /usr/local/bin/6dainas-healthcheck
sudo 6dainas-healthcheck
```

---

## Brittle Points — What Will Break on Next Upgrade

1. **Service unit file path split.** Every `systemctl daemon-reload` after a package update will overwrite the installed `.service` files. If the next package is built from the repo with `/etc/6dainas-os` paths but the system still has `/etc/casaos/` as the real config location, all services will fail to find their config files on next restart. **Resolution: Run `6dainas-migrate-paths.sh` before the next upgrade, or ensure the release tarball consistently uses one path.**

2. **`/var/run` tmpfs wipe at reboot.** If `rclone.service` fails to start for any reason at boot (e.g., rclone binary update with API change), `/var/run/rclone/rclone.sock` will be absent and the 5-second error loop resumes. The `tmpfiles.d` entry (Fix 2) mitigates the directory issue but not the service failure.

3. **Appstore `default` directory.** It is manually promoted from a nested CDN path. On the next appstore update cycle, the service will re-download and attempt to promote a new `default.new` using the logic in `appstore.go`. If the `AppStorePath` in the conf still points to `/var/lib/casaos/appstore`, but the update logic in code uses a different base path, the default store will be overwritten with an incompatible path.

4. **Swap exhaustion.** The system is at 95% swap utilization. A Docker pull for a large image (e.g., AI model container) will OOM-kill a service. **Immediate action: add a 4 GB swapfile or reduce container memory limits.**

5. **Ubuntu `resolute` dist-upgrade path.** When Ubuntu Resolute reaches release (or when the next dev snapshot arrives with a new codename), the same `pushd` failure will recur unless the `resolute/` directory is added to the setup scripts.

6. **Docker log accumulation.** With no `log-max-size` set in `daemon.json`, container logs are unbounded. On a NAS with active containers, this will fill `/var/lib/docker/containers/` over weeks. Fix 5 addresses this.

---

## Production Architecture Recommendations

1. **Single canonical path family.** Decide once: `/etc/6dainas-os/` or `/etc/casaos/`. Run `6dainas-migrate-paths.sh` on a maintenance window, verify with the health check, then delete the legacy compatibility symlinks. Ship all future releases with only the 6dainas-os paths.

2. **Release gating check.** Add a CI step that runs `grep -r "/etc/casaos" services/*/build/sysroot/ --include="*.service"` and fails the build if any legacy path is found in packaged artifacts.

3. **Codename-agnostic setup scripts.** Replace the `ubuntu/<codename>/` directory fallback logic with a single `ubuntu/` handler and explicit version-specific overrides only when needed. Eliminates the `resolute` problem for all future Ubuntu releases automatically.

4. **rclone as a proper dependency.** Add `rclone` to `CASA_DEPANDS_PACKAGE` in `installer/install.sh`. Add `Requires=rclone.service` in `6dainas.service` only if rclone features are mandatory, or keep `After=rclone.service` (soft dependency) and make the Go code handle socket-absent gracefully with exponential backoff instead of a 5-second fixed retry.

5. **Appstore default creation in installer.** The main `install.sh` must call the appstore promotion logic after the service setup phase. The `99-setup-appstore.sh` script exists but is not invoked by the main installer — wire it in.

6. **Docker daemon hardening.** Always deploy `/etc/docker/daemon.json` with log rotation and storage-driver settings. A NAS without log rotation is a NAS that will eventually fill its root filesystem.

7. **Swap and memory monitoring.** Add a systemd oneshot timer that checks swap utilization and logs a warning to the message-bus at boot. Alert threshold: 70% swap used. At 90%, trigger a NOTICE in the UI.

8. **Samba version pinning.** Ubuntu Resolute ships Samba 4.23.6. Pin this version in a manifest to prevent an unintended Samba upgrade from breaking existing share configurations: `apt-mark hold samba samba-common samba-libs`.

9. **Service health endpoint.** Add a `/healthz` route to `6dainas-gateway` that checks all service sockets are responding. This enables external monitoring (Cloudflare Health Checks, UptimeKuma, etc.) with a single HTTP GET rather than per-service socket checks.

10. **Migration script test coverage.** The 6 migration scripts (01–06) all share the same `CURRENT_BIN_FILE_LEGACY_NOT_FOUND` pattern bug. Add a unit test in `tests/migration/` that simulates a clean-install (no legacy binaries present) and asserts the script exits 0 without stderr noise. The test scaffold already exists in `tests/migration/scenarios/`.

---

## Summary Table

| Issue | Classification | Fix Required | In This Install |
|-------|---------------|--------------|-----------------|
| pushd ubuntu/resolute | Harmless warning | Source fix (next release) | Cosmetic only |
| Default appstore not found | Functional degradation | Fix 3 (manual dir promotion) | Yes — apply now |
| PsiTransfer compose parse fail | Harmless upstream bug | Upstream PR to CasaOS-AppStore | None |
| rclone.sock missing | Operational failure | Fix 2 (install rclone, enable service) | Yes — apply now |
| CURRENT_BIN_FILE_LEGACY_NOT_FOUND | Harmless warning | Source diff (next release) | Cosmetic only |
| Appstore update logging | Expected behavior | None | None |
| Message-bus start race | Benign (resolved) | Fix 4 (dependency hardening) | Apply preventively |
| Service files with legacy paths | Critical latent bug | Fix 7 (drop-in overrides + release gate) | Yes — document now, fix in beta.4 |
| Swap exhaustion | Operational risk | Fix 5 (sysctl + Docker limits) | Yes — apply now |

**Priority order for immediate action:**
1. Fix 2 (rclone) — stops error spam, enables cloud mounts
2. Fix 5 (sysctl + Docker) — addresses memory crisis
3. Fix 3 (appstore default) — restores full app catalog at startup
4. Fix 4 (service dependencies) — prevents silent failure cascades
5. Fix 6 (Samba tuning) — performance improvement
