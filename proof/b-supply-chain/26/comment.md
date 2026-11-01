## ✅ Fixed — completion report

| | |
|---|---|
| **Status** | Completed (fix committed and pushed) |
| **Reported at** | 2026-11-01 21:09:19 UTC · 2026-11-02 02:39:19 IST |
| **Commit** | [`cbd30bb`](https://github.com/6dainas/6DAiNAS-OS/commit/cbd30bb370fb9349470971e15361474663a6d4b3) (committed 2026-11-01T21:00:59+00:00) |
| **Branch** | [`fix/p1-supply-chain`](https://github.com/6dainas/6DAiNAS-OS/tree/fix/p1-supply-chain). Ships to users once merged into `main` and released. |

### What was wrong
- When the installed rclone wasn't exactly "rclone v1.61.1", `installer/update.sh` deleted whatever `command -v rclone` returned, even a user's own binary in `/usr/local/bin`. It then downloaded rclone.org's install.sh and `sed`-rewrote its download host to `install.6dainas.cloud`, which returns 404.
- The resulting `Show 1` exit came after the new sysroot had already been copied to `/` and before any service restarted. The NAS was left half-upgraded, services down and rclone gone, with `./install.sh` and `./errors` left in the working directory.
- The uninstall-script download was also a fatal step after the sysroot copy.
- `install.sh` never installed rclone at all, although `rclone.service` (in the core-api sysroot) runs `/usr/bin/rclone rcd`.

### What changed
- `scripts/release/rclone.lock` (new) pins rclone v1.75.2 (published 2026-10-09) with per-arch SHA-256 values. The values come from rclone's SHA256SUMS; I checked its PGP signature: Good signature, Nick Craig-Wood, FBF7 37EC E9F8 AB18 604B D2AC 9393 5E02 FF3B 54FA.
- `scripts/release/package.sh rclone`: downloads the upstream zip, refuses it unless the hash matches the pin, and packages `build/rclone/{rclone,VERSION}` as `linux-<arch>-6dainas-rclone-<tag>.tar.gz`.
- `.github/workflows/release.yml` (build job) and `ci.yml` (install job) package rclone too. Like every other release file, it is listed in `checksums.txt`.
- `installer/install.sh` and `installer/update.sh` share identical new functions, `rclone_version_at_least` and `Install_Rclone`. The rclone package is added to the download list, so it is checksum-verified with the rest. `Install_Rclone` runs right after extraction, before any service stops or file changes:
  - An rclone at `/usr/bin/rclone` that is at least as new is kept.
  - rclone binaries elsewhere are never touched.
  - A replacement is staged next to the old binary and renamed over it, so there is always a working binary.
  - A broken bundle stops the run with nothing changed.
- `Fetch_Uninstall_Script`: the uninstall script is downloaded to a temp file before the system changes, and installed non-fatally at the end.
- After the sysroot copy nothing can abort before services restart. The old `wget rclone.org/install.sh` path and its leftover `./install.sh` and `./errors` files are gone.
- install.sh enables and starts `rclone.service`.
- Tests:
  - New `tests/installer/rclone_install_test.sh` (no Docker). It checks that both installers carry identical functions, covers version comparison, and runs both installers against no, older, newer and non-working rclone, broken bundles and builds without a bundle.
  - New `tests/install-validation/scenarios/07-update-rclone.sh` covers 4 update cases.
  - Dockerfile stubs added for update.sh's dependency probes. The curl mock now honours `-o` and gains a failure switch.

### Proof
- `before.txt`: origin/main's update.sh, run in a disposable overlay-root sandbox with real network, on a box with rclone v1.70.0.
  - Result: "Will change rclone from rclone v1.70.0 to rclone v1.61.1", "curl: (22) ... 404", "FAILED Installation failed", exit 1.
  - Afterwards `/usr/bin/rclone` is DELETED, the new sysroot is ALREADY COPIED, the services are inactive, and `errors` and `install.sh` are left in the working directory.
  - One substitution: wget is a stand-in that writes only the first network call of rclone's install.sh, so no downloaded third-party script is executed. origin/main's own sed and the real curl produce the 404.
- `after.txt`:
  - rclone unit test: all 17 checks pass; checksum test passes.
  - A tampered upstream zip is refused (hash mismatch, exit 1, nothing packaged).
  - install-validation 07: newer rclone kept and user rclone untouched, with services restarted; old rclone replaced atomically; broken bundle and unreachable uninstall script both stop with the sysroot not copied and rclone unchanged. The working directory is empty in every case.
  - 04, 05 and 06 still PASS.

### Still to verify on a device
- On a real v0.6.0 box, run an update to a release built by the new workflow. Confirm `/usr/bin/rclone version` reports v1.75.2 (or the newer one you had) and that `systemctl status rclone` is active.
- Check that the cloud-storage features (rclone RC over `/var/run/rclone/rclone.sock`) still work after rclone moves from v1.61.1 to v1.75.2. The RC API is stable, but this isn't tested here.
- Check the arm64 and arm-7 rclone packages on Pi hardware.

### Action for the owner
- None required. To bump rclone, update `scripts/release/rclone.lock` after checking the SHA256SUMS signature, as described in the file header.

### Raw output
<details><summary>Before (on <code>main</code>)</summary>

```
# origin/main (91e4e1a) installer/update.sh run in a disposable overlay-root sandbox (systemctl/docker mocked).
# Network is real (via proxy). wget is a stand-in that writes only the first network call of rclone.org/install.sh
# (curl -fsS https://downloads.rclone.org/version.txt); origin/main's own sed rewrites it to install.6dainas.cloud.
# Live check of that rewritten download host: curl https://install.6dainas.cloud/rclone-current-linux-amd64.zip -> 404

### origin/main: fresh install, then a newer rclone (v1.70.0) at /usr/bin/rclone
install.sh exit=0
before update: rclone v1.70.0

### origin/main: update.sh -p /build (run from /root/work)
update.sh exit=1
- NOTICE Will change rclone from rclone v1.70.0 to rclone v1.61.1.
curl: (22) The requested URL returned error: 404
- FAILED Installation failed, please try again.

### state after the failed update
/usr/bin/rclone: DELETED
new sysroot: ALREADY COPIED to /
6dainas.service: inactive
6dainas-gateway.service: inactive
rclone.service: inactive
left in the working directory: errors install.sh 
```
</details>

<details><summary>After (this fix)</summary>

```
### tests/installer/rclone_install_test.sh (both installers)
PASS  install.sh and update.sh carry the same rclone functions
PASS  install.sh: version comparison
PASS  install.sh: installs the bundled rclone when none is present
PASS  install.sh: replaces an older rclone in place
PASS  install.sh: keeps a newer rclone
PASS  install.sh: replaces an rclone that reports no version
PASS  install.sh: refuses a bundle with a bad VERSION and changes nothing
PASS  install.sh: refuses a bundle without the binary and changes nothing
PASS  install.sh: leaves rclone alone when the build has no rclone package
PASS  update.sh: version comparison
PASS  update.sh: installs the bundled rclone when none is present
PASS  update.sh: replaces an older rclone in place
PASS  update.sh: keeps a newer rclone
PASS  update.sh: replaces an rclone that reports no version
PASS  update.sh: refuses a bundle with a bad VERSION and changes nothing
PASS  update.sh: refuses a bundle without the binary and changes nothing
PASS  update.sh: leaves rclone alone when the build has no rclone package

all checks passed

### tests/installer/checksum_lookup_test.sh (unchanged behaviour)
all checks passed

### scripts/release/package.sh rclone: pinned hash enforced
Packaged: linux-amd64-6dainas-rclone-v0.6.0-beta.5.tar.gz (rclone v1.75.2)
./
./build/
./build/rclone/
./build/rclone/rclone
./build/rclone/VERSION
--- with a tampered upstream zip:
rclone-v1.75.2-linux-amd64.zip: sha256 5322238b2bb857c09202cc0c56761524ada63e62d54ca09ed38c97cc294b62a7 does not match the pinned 349ac8fba6ff65d6247043f1750cdcb518ec5d500ef91463a10d37c0ccdf3702
exit=1; package written: 0 files

### tests/install-validation (sandbox runner): scenario 07 update.sh + rclone, plus 04/05/06
=== running scenario 07-update-rclone ===

═══ Scenario 07 — update.sh and rclone ═══

  fresh install (install.sh -p /build)
  ok    install.sh exit 0
  ok    fresh install puts the bundled rclone v1.75.2 at /usr/bin/rclone

  case 1: newer rclone at /usr/bin/rclone, user rclone in /usr/local/bin
  ok    update.sh exit 0
  ok    newer /usr/bin/rclone kept
  ok    rclone in /usr/local/bin untouched
  ok    log says the newer rclone is kept
  ok    all services restarted
  ok    nothing left in the working directory (case 1)

  case 2: rclone v1.61.1 installed
  ok    update.sh exit 0
  ok    old rclone replaced by the bundled one
  ok    log names the replaced version
  ok    no staged rclone left behind
  ok    all services restarted
  ok    nothing left in the working directory (case 2)

… (18 more lines)
```
</details>

### 📸 Evidence: before → after

**Before — vulnerable (`main` @ `0bce40d`)**

![Issue #26 before the fix](https://github.com/6dainas/6DAiNAS-OS/blob/ec6c882d5fb481e61fdcb85d61fa8be952c6dae8/issue-26/before.png?raw=true)

**After — fixed (`fix/audit-p0`)**

![Issue #26 after the fix](https://github.com/6dainas/6DAiNAS-OS/blob/ec6c882d5fb481e61fdcb85d61fa8be952c6dae8/issue-26/after.png?raw=true)

<details><summary>Animated before → after (GIF)</summary>

![Issue #26 before and after](https://github.com/6dainas/6DAiNAS-OS/blob/ec6c882d5fb481e61fdcb85d61fa8be952c6dae8/issue-26/before-after.gif?raw=true)

</details>

<sub>Images are stored on the [`audit/evidence`](https://github.com/6dainas/6DAiNAS-OS/tree/ec6c882d5fb481e61fdcb85d61fa8be952c6dae8/issue-26) branch (commit `ec6c882`) and show real command output recorded while fixing this issue.</sub>

<sub>Engineering was done by a Claude subagent working on the P1 batch; the coordinating session reviewed the commit and test output before posting this report.</sub>
