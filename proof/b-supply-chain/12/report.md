### What was wrong
- core-api's in-app update ran `curl -fsSL <UpdateUrl> | bash` as root.
- The install Worker served `installer/*.sh` straight from `main` (`?ref=main`).
- Release checksums came from the same origin as the packages, and nothing was signed. Anyone who could push to main, replace a release asset, or control the Worker, DNS or CDN could run code as root on every install and update.

### What changed
- `.github/workflows/release.yml`:
  - `install.sh`, `update.sh`, `upgrade.sh` and `6dainas-uninstall.sh` are now release assets, listed in `checksums.txt`.
  - "Sign checksums.txt" makes an Ed25519 signature with the `RELEASE_SIGNING_KEY` secret, published as `checksums.txt.sig` (base64), then verifies it against the committed key.
  - With no secret and no committed key, the release goes out unsigned with a warning. With only one of the two, the workflow fails.
  - A tag/`SIXDAINAS_VERSION` consistency check is added.
  - SHA-pinned `attest-build-provenance` runs for public repositories only.
- `installer/release-signing.pub` (new, empty placeholder) is the single source of the public key.
- `scripts/release/set-signing-key.sh` (new) writes the key there and into both installers. `scripts/release/build-binaries.sh` builds it into core-api (`common.ReleaseSigningPublicKey`).
- `installer/install.sh` and `installer/update.sh` (identical new functions):
  - `verify_release_checksums` and `verify_release_signature` (OpenSSL 3, now a listed dependency). They fail closed once a key is configured; until then they print a notice and check checksums only.
  - The uninstall script is fetched from the release and checksum-verified.
- `services/core-api/service/release_update.go` (new) and `service/system.go`: the update validates the version, downloads the release's `update.sh`, `checksums.txt` and `.sig` (size-limited, https only), verifies them, writes the script 0700 and runs it. No more `| bash`.
- `installer/cloudflare-install-worker.js`: scripts are served from the newest published release tag (drafts skipped, prereleases optional), never from a branch.
- `scripts/release/package.sh scripts` packages the installer scripts; the CI install job and the test Dockerfile (openssl) are updated.
- Tests:
  - Go updater tests.
  - `tests/installer/release_signature_test.sh`: 21 checks.
  - `tests/installer/worker.test.mjs`: 4 tests.
  - `tests/install-validation/scenarios/09-signed-release.sh`.

### Proof
- `before.txt`: the `| bash` call and `ref=main` on origin/main, and no signature handling anywhere.
- `after.txt`:
  - Updater tests pass: signed release OK; tampered script, checksums changed after signing, foreign key, unsigned-with-key, bad versions, plain http and a malformed key are all refused.
  - 21/21 installer signature checks pass, including `set-signing-key.sh`.
  - Worker tests pass 4/4.
  - The signing step was run locally in all 5 key/secret combinations plus the version check.
  - Scenario 09, run with a throwaway key: unsigned, re-checksummed tampered and foreign-key releases are refused with nothing installed; the correctly signed release installs and its uninstall script is the verified release copy.
  - Install scenarios 04–08 still pass on the same tree.

### Still to verify on a device
- A real tagged release with the secret set: `checksums.txt.sig` is published, and a fresh install and an in-app update both verify it. On Debian 11 or older with OpenSSL 1.1 the installer will refuse, by design.
- Deploy the updated Worker to Cloudflare; the repo only holds the reference implementation.

### Action for the owner
- Status is **partial**: signing is fully wired but no key exists yet. One-time setup:
  1. `openssl genpkey -algorithm ed25519 -out release-signing.key` (keep it offline).
  2. `openssl pkey -in release-signing.key -pubout -out release-signing.pub.pem`
  3. `gh secret set RELEASE_SIGNING_KEY --repo 6dainas/6DAiNAS-OS < release-signing.key`
  4. `scripts/release/set-signing-key.sh release-signing.pub.pem`, then commit.
- Deploy the new Worker code.
- Build provenance attestations run only once the repository is public (on a private repo they need GitHub Enterprise Cloud).
