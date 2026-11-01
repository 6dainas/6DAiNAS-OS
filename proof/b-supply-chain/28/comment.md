## ✅ Fixed — completion report

| | |
|---|---|
| **Status** | Completed (fix committed and pushed) |
| **Reported at** | 2026-11-01 21:09:22 UTC · 2026-11-02 02:39:22 IST |
| **Commit** | [`1c33bf8`](https://github.com/6dainas/6DAiNAS-OS/commit/1c33bf8c660c250446193a5b06f0a53c5288a1ce) (committed 2026-11-01T20:50:36+00:00) |
| **Branch** | [`fix/p1-supply-chain`](https://github.com/6dainas/6DAiNAS-OS/tree/fix/p1-supply-chain). Ships to users once merged into `main` and released. |

### What was wrong
- `.github/workflows/release.yml` was the only workflow and it ran only on `v*.*.*` tags. A push to main or a pull request ran no check, even though the install Worker serves `installer/*.sh` live from main (`?ref=main`).
- `tests/migration` (3 scenarios), `tests/install-validation` (2 scenarios) and `tests/installer` never ran in CI. install-validation had no runner and needed a hand-assembled `/build` tree.

### What changed
- New `.github/workflows/ci.yml`. It runs on every branch push, every pull request, `workflow_dispatch`, and as a reusable workflow (`workflow_call`). It has `contents: read`, SHA-pinned actions, `persist-credentials: false` and no Go cache. Its jobs:
  - `go`: toolchain-vs-`go.work` check, gofmt, `go vet` on all 8 modules, arm64 and arm-7 release builds, the Go test loop, and the govulncheck gate plus its unit tests.
  - `scripts`: `bash -n`, `shellcheck --severity=error`, every `tests/installer/*_test.sh`, and node tests (`*.test.mjs`).
  - `ui`: catalog validation, `pnpm run lint --no-fix`, vitest, the production build (uploaded for the install job), and a pnpm audit report.
  - `migration`: `tests/migration/run-all.sh` with `MIGRATION_TEST_PRIVILEGED=0` (unprivileged containers).
  - `install`: packages an amd64 release with the release scripts, then runs `tests/install-validation/run-all.sh`.
- `.github/workflows/release.yml`: the `validate` job is now `uses: ./.github/workflows/ci.yml`, so releases are gated on the same suite. Build and packaging moved into scripts.
- New `scripts/release/build-binaries.sh` and `scripts/release/package.sh` hold the build and packaging logic that used to be inline in `release.yml`. CI's install test packages exactly what a release ships.
- New `tests/install-validation/run-all.sh` extracts the release tarballs into the build tree and runs scenarios 04, 05 and 06 in throwaway containers without `--privileged`.
- New `tests/install-validation/scenarios/06-download-install.sh` runs `install.sh` through the real download path, with the release files served by the curl mock. A tampered package and a package missing from `checksums.txt` must both abort before anything is installed; the untouched release must install.
- `tests/install-validation/lib/mock-curl.sh` now serves `install.6dainas.cloud/releases/<tag>/<file>` from `MOCK_RELEASE_DIR`.
- `tests/migration/run-all.sh` runs every `scenarios/NN-*.sh` (new scenarios run automatically) and can drop `--privileged`. `tests/migration/README.md` notes the CI usage.

### Proof
- `before.txt` (origin/main): the only workflow triggers on `{'push': {'tags': ['v*.*.*']}}`, no workflow references `tests/`, 6 test scripts never run, and the Worker serves from main.
- `after.txt`:
  - ci.yml triggers on push, pull_request, workflow_dispatch and workflow_call; release `validate` uses ci.yml.
  - actionlint: clean on both workflows. zizmor: 0 medium/high. The remaining low finding asks for a `$/` self-reference syntax I could not verify, so the documented `./` form stays.
  - `scripts` job commands pass, and the checksum test passes.
  - arm64 and arm-7 cross-builds produce ARM ELF binaries.
  - UI catalog check, lint (0 errors), 34/34 tests and build pass.
  - Migration harness: 01, 02 and 03 PASS.
  - Install harness: 04 fresh install, 05 v0.5 upgrade and 06 download path (tampered and unlisted packages refused, clean release installed) all PASS.
- Locally there is no Docker daemon. Both `run-all.sh` scripts ran unmodified, with `docker` on PATH replaced by a shim that runs each container command in a disposable overlay-root sandbox (private mount namespace, tmpfs upper layer), mirroring the test Dockerfiles. In that sandbox `apt-get` is stubbed because it has no network; CI's containers run the real `apt-get update`.
- Go vet/test/govulncheck results are in `../13/after.txt`.

### Still to verify on a device
- Run the workflow on GitHub with a push and a PR: Docker image builds, the unprivileged container runs, and artifact handoff from `ui` to `install`. It cannot run here; the first PR after merge is the real test.
- Check the duration of the `install` and `ui` jobs; a few minutes each is expected.

### Action for the owner
- Branch protection / required status checks for main cannot be enabled on the current plan: the API returns 403 "Upgrade to GitHub Pro". With Pro/Team, or if the repository is public, add a ruleset on main that:
  - requires a PR, and
  - requires the CI checks `Go (build, vet, test, govulncheck)`, `Shell scripts and installer tests`, `UI (lint, test, build) and app catalog`, `Path-migration harness` and `Install test (download path, fresh install, upgrade)`.
- Until then the checks are informative only. The install Worker should stop serving scripts from main (see #12).
- There is no `ui-v2` app in the tree, so the issue's ui-v2 typecheck/test/build items don't apply.

### Raw output
<details><summary>Before (on <code>main</code>)</summary>

```
### origin/main (91e4e1a): workflows in .github/workflows
release.yml

### their triggers (python yaml: the 'on' key of every workflow)
.github/workflows/release.yml -> {'push': {'tags': ['v*.*.*']}}

### does any workflow run the test suites under tests/ ?
no: no workflow references tests/ (migration, install-validation, installer)

### test suites that exist but never run in CI
tests/install-validation/scenarios/04-fresh-install.sh
tests/install-validation/scenarios/05-upgrade.sh
tests/installer/checksum_lookup_test.sh
tests/migration/scenarios/01-forward.sh
tests/migration/scenarios/02-roundtrip.sh
tests/migration/scenarios/03-guards.sh

### tests/install-validation has no runner and needs a hand-assembled /build
Dockerfile
lib
scenarios
52:# At run time: docker run -v /tmp/6dainas-build-v0.6.0/build:/build ...

### a push to main or a pull request starts no workflow at all, while the Worker serves installer/*.sh from main:
75:  const apiUrl = `https://api.github.com/repos/${owner}/${repo}/contents/${path}?ref=main`;
```
</details>

<details><summary>After (this fix)</summary>

```
### workflows and triggers
.github/workflows/ci.yml -> ['push', 'pull_request', 'workflow_dispatch', 'workflow_call'] jobs: ['go', 'scripts', 'ui', 'migration', 'install']
.github/workflows/release.yml -> ['push'] jobs: ['validate', 'build', 'build-ui', 'release']
release.yml validate job: {'permissions': {'contents': 'read'}, 'uses': './.github/workflows/ci.yml'}

### actionlint + zizmor
actionlint: no problems
6 findings (1 ignored, 4 suppressed, 1 unsafe fixes): 0 informational, 1 low, 0 medium, 0 high

### job 'scripts': bash -n, shellcheck errors, installer tests
bash -n: ok
shellcheck: no errors
=== tests/installer/checksum_lookup_test.sh
all checks passed

### job 'go': cross-builds with scripts/release/build-binaries.sh (vet/test/govulncheck: see 13/after.txt)
=== Building all services (GOOS=linux GOARCH=arm64 GOARM=) ===
/tmp/claude-0/-home-user-6dainas-os/ee49e82d-2a74-5516-84f6-473234a9d9c4/scratchpad/bin-arm64/6dainas-gateway: ELF 64-bit LSB executable, ARM aarch64
=== Building all services (GOOS=linux GOARCH=arm GOARM=7) ===
/tmp/claude-0/-home-user-6dainas-os/ee49e82d-2a74-5516-84f6-473234a9d9c4/scratchpad/bin-arm7/6dainas-gateway: ELF 32-bit LSB executable, ARM

### job 'ui': catalog, lint (--no-fix), tests, build
Catalog valid: 162 synchronized app manifests and 28 categories.

      Tests  34 passed (34)
 DONE  Build complete. The build/sysroot/var/lib/6dainas-os/www directory is ready to be deployed.

### job 'migration': tests/migration/run-all.sh with MIGRATION_TEST_PRIVILEGED=0
(docker is replaced here by a local shim that runs each container command in a throwaway overlay-root sandbox)
=== running scenario 01-forward ===
  ─── ALL ASSERTIONS PASSED ───
=== running scenario 02-roundtrip ===
  ─── ALL ASSERTIONS PASSED ───
=== running scenario 03-guards ===
  ─── ALL ASSERTIONS PASSED ───
  PASS  scenario 01
  PASS  scenario 03
  PASS  scenario 02
All scenarios passed.

### job 'install': release packaged with scripts/release/*.sh, then tests/install-validation/run-all.sh
checksums.txt
linux-all-6dainas-v0.6.0-beta.5.tar.gz
linux-amd64-6dainas-app-management-v0.6.0-beta.5.tar.gz
linux-amd64-6dainas-cli-v0.6.0-beta.5.tar.gz
linux-amd64-6dainas-core-api-v0.6.0-beta.5.tar.gz
linux-amd64-6dainas-gateway-v0.6.0-beta.5.tar.gz
linux-amd64-6dainas-local-storage-v0.6.0-beta.5.tar.gz
linux-amd64-6dainas-message-bus-v0.6.0-beta.5.tar.gz
linux-amd64-6dainas-user-service-v0.6.0-beta.5.tar.gz
=== running scenario 04 (fresh-install) ===
  ─── ALL ASSERTIONS PASSED ───
=== running scenario 05 (upgrade) ===
  ─── ALL ASSERTIONS PASSED ───
=== running scenario 06 (download-install) ===
  case 1: one package's bytes changed after checksums.txt was written
  case 2: checksums.txt has no entry for one package
  case 3: untouched release
  ─── ALL ASSERTIONS PASSED ───
  PASS  scenario 05
… (3 more lines)
```
</details>

### 📸 Evidence: before → after

**Before — vulnerable (`main` @ `0bce40d`)**

![Issue #28 before the fix](https://github.com/6dainas/6DAiNAS-OS/blob/ec6c882d5fb481e61fdcb85d61fa8be952c6dae8/issue-28/before.png?raw=true)

**After — fixed (`fix/audit-p0`)**

![Issue #28 after the fix](https://github.com/6dainas/6DAiNAS-OS/blob/ec6c882d5fb481e61fdcb85d61fa8be952c6dae8/issue-28/after.png?raw=true)

<details><summary>Animated before → after (GIF)</summary>

![Issue #28 before and after](https://github.com/6dainas/6DAiNAS-OS/blob/ec6c882d5fb481e61fdcb85d61fa8be952c6dae8/issue-28/before-after.gif?raw=true)

</details>

<sub>Images are stored on the [`audit/evidence`](https://github.com/6dainas/6DAiNAS-OS/tree/ec6c882d5fb481e61fdcb85d61fa8be952c6dae8/issue-28) branch (commit `ec6c882`) and show real command output recorded while fixing this issue.</sub>

<sub>Engineering was done by a Claude subagent working on the P1 batch; the coordinating session reviewed the commit and test output before posting this report.</sub>
