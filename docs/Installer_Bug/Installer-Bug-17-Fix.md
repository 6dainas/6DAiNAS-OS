# Installer-Bug-17 — diagnosis + fix

Tracked in [#100](https://github.com/6dainas/6DAiNAS-OS/issues/100) (Project board: 6DAiNAS-OS, milestone Phase 4E). Fix status and raw test output: [status report](https://github.com/6dainas/6DAiNAS-OS/issues/100#issuecomment-6651788024).

> **Bug:** fresh `curl -fsSL https://install.6dainas.cloud | sudo bash` on
> Ubuntu resolute (EC2, x86_64, 2026-11-05) installs samba, cifs-utils and
> Docker, then aborts while downloading the release:
>
> ```
> [ INFO ] Downloading linux-amd64-6dainas-cli-v0.6.0-beta.5.tar.gz...
> [ INFO ] Downloading linux-amd64-6dainas-rclone-v0.6.0-beta.5.tar.gz...
> curl: (22) The requested URL returned error: 404
> [FAILED] Failed to download linux-amd64-6dainas-rclone-v0.6.0-beta.5.tar.gz
> ```
>
> **Root cause:** the installer on `main` asks for release assets that the
> release it pins (`v0.6.0-beta.5`) was never built with, and the
> production Worker serves the installer from `main`.
>
> **Fix:** bump every version pin to `v0.6.0-beta.6` and release it, and
> deploy the reference Worker so installers come from the latest release
> tag. A flaky Go test that kept `main` red (and would fail the release's
> CI gate) is fixed too.

## Root cause chain

| Step | What happens |
|---|---|
| 1 | Tag `v0.6.0-beta.5` points at `956e310` (PR #72). Its release (published 2026-11-01 22:03 UTC) has 7 service tarballs per arch, `linux-all-…`, and `checksums.txt`. It has **no** `linux-<arch>-6dainas-rclone-…` tarball and **no** `install.sh` / `update.sh` / `6dainas-uninstall.sh` assets. |
| 2 | PR #68 (`d69989d`, merged after the tag) made `install.sh` and `update.sh` download `linux-<arch>-6dainas-rclone-${SIXDAINAS_VERSION}.tar.gz` and fetch `6dainas-uninstall.sh` from the release, and taught the release workflow to publish them. It left `SIXDAINAS_VERSION="v0.6.0-beta.5"`. |
| 3 | The Worker deployed behind `install.6dainas.cloud` serves `installer/install.sh` from `?ref=main` (the pre-#68 Worker; #68 changed only the reference copy in `installer/cloudflare-install-worker.js`). The log proves it: the `This installer has no release signing key yet` notice and the rclone download exist only in `main`'s installer, not in the `v0.6.0-beta.5` one. |
| 4 | `main`'s installer requests `releases/v0.6.0-beta.5/linux-amd64-6dainas-rclone-v0.6.0-beta.5.tar.gz` → the release has no such asset, the Worker answers 404 → `download_and_verify_packages` aborts. Had it got past rclone, it would have failed again at `6dainas-uninstall.sh`. |

`update.sh` on `main` has the same package list, so in-app updates served
from `main` fail the same way (before changing anything: downloads are
verified first).

Nothing of 6DAiNAS-OS was installed. Only the dependencies (samba,
cifs-utils, Docker, udevil/devmon) were, and rerunning the installer reuses
them.

## Fix

### 1. Version bump to `v0.6.0-beta.6`

Same 10 files as the `v0.6.0-beta.5` bump (`b06a4ae`): `installer/install.sh`,
`installer/update.sh`, `apps/cli/main.go`, `apps/ui/package.json`, and the
version constant of all six services. A release tagged `v0.6.0-beta.6` from
`main` builds the rclone tarballs (`release.yml` → `package.sh rclone`) and
publishes the installer scripts, which is everything `main`'s installers
download. The release workflow refuses to publish when the installers' pin
is not the tag, so the pin has to be bumped before tagging.

CI's install test on `main` (`d69989d`) already packages a release exactly
this way, pinned rclone included, and passed all install-validation
scenarios.

### 2. Flaky `TestNameAndTitle` (CI red on `main`)

The CI run for `d69989d` failed only in `Run Go tests`:

```
--- FAIL: TestNameAndTitle (0.01s)
    compose_app_test.go:70: assertion failed: error is not nil: invalid project name "eloquent_joão": ...
```

A compose app without a name gets `random.Name(nil)` from CasaOS-Common. Its
second word comes from 273 names, four of which are accented (`éric`,
`joão`, `kévin`, `üllar`), and compose rejects those as project names. About
1 in 70 unnamed apps failed to load, and the test failed as often. Because
the release workflow runs `ci.yml` as its `validate` gate, a tag could have
failed the same way.

`services/app-management/service/compose_app.go` now passes the name through
compose's own `loader.NormalizeProjectName` (lowercase, `[a-z0-9_-]` only):
`eloquent_joão` → `eloquent_joo`. `TestRandomProjectNameIsValid` draws 2000
names and checks each one; without the fix it fails on the first run
(`"empowering_éric"`).

## Tests

Run 2026-11-05 on `10417f1`:

| Check | Result |
|---|---|
| `tests/installer/checksum_lookup_test.sh` | 14/14 PASS |
| `tests/installer/rclone_install_test.sh` | 17/17 PASS |
| `tests/installer/release_signature_test.sh` | 21/21 PASS |
| `node --test tests/installer/*.test.mjs` (Worker) | 4/4 pass |
| release.yml version gate for `v0.6.0-beta.6` | both installers pin `v0.6.0-beta.6` |
| `TestRandomProjectNameIsValid` without the fix | FAIL on first run (`"energetic_joão"`) |
| `TestRandomProjectNameIsValid`, `TestNameAndTitle` with the fix, `-count=50` | 50/50 PASS each |
| app-management `go test ./...` (CI skip list) | pass, except `TestCurrentArchitecture` (no Docker daemon) and `TestSkipUpdateCatalog` (`casaos.app` blocked), which are sandbox-only and pass in CI |

Not run here: a live install through `install.6dainas.cloud` and a fresh
rclone download, because both hosts are blocked from the sandbox. CI's
install test on `d69989d` covers the rclone package path.

## Owner actions

1. **Deploy the reference Worker** (`installer/cloudflare-install-worker.js`)
   to `install.6dainas.cloud`. It serves the scripts from the latest
   published release tag, so the installer always matches the release it
   downloads. This alone fixes installs right away: it serves the
   `v0.6.0-beta.5` installer, which asks only for assets that release has.
   Check it:
   ```bash
   curl -sI https://install.6dainas.cloud/ | grep -i x-6dainas-release
   ```
   The reference Worker sets `x-6dainas-release: <tag>`; no header means the
   old Worker is still serving `main`.
2. Merge this branch, then tag the merge commit and push the tag:
   ```bash
   git tag v0.6.0-beta.6 <merge commit> && git push origin v0.6.0-beta.6
   ```
3. When the release workflow has published `v0.6.0-beta.6`, rerun the
   install on the EC2 instance:
   ```bash
   curl -fsSL https://install.6dainas.cloud | sudo bash
   ```

If step 1 is not done first, push the tag as soon as the merge lands: while
the Worker serves `main`, the bumped installer asks for `v0.6.0-beta.6`
assets that do not exist until the release workflow finishes.

### Releasing without pushing a tag

The Claude session that made this fix can push only to its own branch, so
GitHub refused its tag push (HTTP 403), and the owner had no clone or token
at hand. `release.yml` therefore also runs manually: **Actions → 6DAiNAS-OS
Release → Run workflow** on `main`, with `version` set to the release (for
example `v0.6.0-beta.6`). The same can be started through the API
(`POST /repos/6dainas/6DAiNAS-OS/actions/workflows/release.yml/dispatches`).

- A `preflight` job fails within seconds if:
  - the version is malformed;
  - `installer/install.sh` and `update.sh` pin another version;
  - the run was started on anything but `main`;
  - the version is already tagged.
- After that the run is the same as a tag push: the full CI gate, then the
  builds, `checksums.txt` and signing.
- When it publishes, `gh release create --target <commit>` creates the tag on
  the commit that was built. A tag that appeared during the build stops the
  publish instead of being trusted.
- The tag is created with the workflow's own token, so it does not start a
  second release run.
- Pushing a tag works as before.
