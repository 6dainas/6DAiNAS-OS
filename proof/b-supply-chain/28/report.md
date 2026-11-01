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
