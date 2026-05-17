# Installer-Bug-12 — diagnosis + fix

> **Bug:** Fresh EC2 install of `v0.6.0-beta` extracts cleanly, runs setup
> scripts cleanly, then **all 6 systemd services fail to start**
> (see [Installer-Bug-12](Installer-Bug-12) lines 581–604):
> ```
> [ INFO ] Starting 6dainas-gateway.service...
> Job for 6dainas-gateway.service failed because the control process exited with error code.
> ```
>
> **Root cause:** the sysroot tarball ships `/etc/6dainas-os/` and
> `/var/lib/6dainas-os/` (because they contain files), but **never ships
> empty `/var/log/6dainas-os/` or `/var/run/6dainas-os/` directories**.
> Nothing in `install.sh`, the setup scripts, the systemd units
> (`RuntimeDirectory=` was removed in v1.0.6 per MASTER_LOG entry), or
> any `tmpfiles.d` snippet creates them either. Each service's `init()`
> function reads its config (which points at
> `LogPath = /var/log/6dainas-os/` and `runtimepath = /var/run/6dainas-os`)
> then tries to open its log file / write its PID file → panic → systemd
> reports "Job failed" → install.sh's `systemctl start ... || ...` falls
> into the misleading `Show 3 "Service ${SERVICE} does not exist."`
> branch.
>
> **Fix shipped (immediate, installer/install.sh):** mkdir the three dirs
> before the start-services loop. CDN serves the patched install.sh on
> next request via the Worker; no release rebuild required.
>
> **Follow-up (long-term, requires rebuild + release):** add
> `RuntimeDirectory=6dainas-os` (with `RuntimeDirectoryPreserve=yes`) and
> `LogsDirectory=6dainas-os` to each systemd unit, OR a tmpfiles.d
> snippet for `/var/run/6dainas-os/`. install.sh's mkdir covers `/var/log`
> and `/var/lib` permanently (persistent FS) but `/var/run` is tmpfs and
> gets wiped on every boot — without the long-term fix, the system will
> work after install but break after the first reboot.

## Why this is a fresh-install bug

Why didn't this show up in the v0.5.4 EC2 install ([Refactor-Test-01](../Refactor-Test/Refactor-Test-01))?

| Hypothesis | Evidence |
|---|---|
| The legacy `/var/log/casaos/` dir was pre-existing on that EC2 from a prior CasaOS run | Most likely. No git history shows the sysroot ever shipped an empty `/var/log/casaos/` dir. |
| Logger has `MkdirAll` that we can't see in the repo | Possible — upstream `CasaOS-Common/utils/logger` is a vendored dep. If it does MkdirAll under the hood, then v0.5.4 worked because the binary self-created `/var/log/casaos/`. v0.6.0-beta would then ALSO self-create `/var/log/6dainas-os/` and the actual crash would be elsewhere. |
| Something in `setup.sh` mkdir'd the legacy dirs | No grep hits for `mkdir.*casaos` or `mkdir.*6dainas-os` in setup scripts. |

Without `journalctl -xeu 6dainas-gateway.service` from the EC2 host I can't pin down which init step actually panicked, but the *fix* is the same either way — the dirs need to exist before init runs.

## Evidence trail

```
grep -rIE 'tmpfiles\.d|RuntimeDirectory=' .  # → 0 hits in code (only in MASTER_LOG mentions)
grep -nE 'mkdir.*var/(log|run)' installer/install.sh services/*/build/scripts/  # → 0 hits
ls services/*/build/sysroot/var/log services/*/build/sysroot/var/run 2>/dev/null  # → no dirs

cat services/core-api/build/sysroot/etc/6dainas-os/casaos.conf.sample | head -5
  → LogPath = /var/log/6dainas-os/        # ← binary opens log file here on init
cat services/gateway/build/sysroot/etc/6dainas-os/gateway.ini.sample
  → runtimepath=/var/run/6dainas-os       # ← binary writes PID/URL files here on init

# locally-built core-api smoke-confirms init-time panic:
/tmp/6dainas-v06 -c /etc/6dainas-os/casaos.conf
  → panic: open /etc/6dainas-os/casaos.conf: no such file or directory
    at github.com/IceWhaleTech/CasaOS/pkg/config.InitSetup
    called from main.init.0()  # ← Go init() function, runs before main()
```

`Job for 6dainas-gateway.service failed` is systemd reporting that the daemon exited non-zero (the panic). The `[NOTICE] Service ${SERVICE} does not exist` second line is install.sh's own helper text from line 624 — it's misleading; the unit file exists fine.

## The fix shipped

```diff
+ # BUG-008: services panic on first start if /var/log/6dainas-os or
+ # /var/run/6dainas-os don't exist…
+ ${sudo_cmd} mkdir -p \
+     /var/log/6dainas-os \
+     /var/lib/6dainas-os \
+     /var/run/6dainas-os \
+     || Show 1 "Failed to create 6dainas-os runtime/log/lib directories"
+
  for SERVICE in "${SIXDAINAS_SERVICES[@]}"; do
      Show 2 "Starting ${SERVICE}..."
      GreyStart
      ${sudo_cmd} systemctl start "${SERVICE}" || Show 3 "Service ${SERVICE} does not exist."
      ColorReset
  done
```

Pushed to `main`. The Cloudflare Worker serves `installer/install.sh` from the repo on next request — no release rebuild needed for this fix to reach EC2.

## Re-test

```bash
# on the same EC2, just re-run; the patched install.sh will mkdir the dirs first
curl -fsSL https://install.6dainas.cloud/ | bash
```

If services still fail after the mkdir patch, capture the new log as `Installer-Bug-13` and include the `journalctl -xeu 6dainas-gateway.service` output — the panic stack will pinpoint the next missing dependency.

## Long-term fix (next release)

Pick one (or both, if you want belt + suspenders):

### Option A: systemd-managed directories
Add to every unit file under `services/*/build/sysroot/usr/lib/systemd/system/*.service`:
```
[Service]
RuntimeDirectory=6dainas-os
RuntimeDirectoryPreserve=yes
LogsDirectory=6dainas-os
StateDirectory=6dainas-os
```
- `RuntimeDirectoryPreserve=yes` is critical — without it, stopping one service wipes `/var/run/6dainas-os/` and breaks the others (this is the v1.0.6 incident recorded in MASTER_LOG).
- systemd creates these on first start AND on every boot. No tmpfiles.d needed.

### Option B: tmpfiles.d
Ship `services/<any>/build/sysroot/usr/lib/tmpfiles.d/6dainas-os.conf`:
```
d /var/run/6dainas-os 0755 root root -
d /var/log/6dainas-os 0755 root root -
d /var/lib/6dainas-os 0755 root root -
```
- Covered on every boot by `systemd-tmpfiles --create`.
- Doesn't depend on which service starts first.

Once either ships in a release tarball, the `mkdir -p` in install.sh becomes redundant (but harmless) and can be left as defense-in-depth.
