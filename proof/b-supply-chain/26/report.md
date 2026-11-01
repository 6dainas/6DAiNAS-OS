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
