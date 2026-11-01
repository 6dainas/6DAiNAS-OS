## 🟡 Partly fixed — progress report

| | |
|---|---|
| **Status** | **Partial**: the parts that can be verified here are done; see what remains below. The issue stays open. |
| **Reported at** | 2026-11-01 21:09:17 UTC · 2026-11-02 02:39:17 IST |
| **Commit** | [`74462f6`](https://github.com/6dainas/6DAiNAS-OS/commit/74462f699a75aed4f6a924ee36edb37a55a07622) (committed 2026-11-01T20:33:30+00:00) |
| **Branch** | [`fix/p1-supply-chain`](https://github.com/6dainas/6DAiNAS-OS/tree/fix/p1-supply-chain). Ships to users once merged into `main` and released. |

### What was wrong
- `.github/workflows/release.yml` had no top-level `permissions:`, so every job got the repository's default token. Seven third-party actions were pinned by movable tags, including the job holding `contents: write`. `actions/checkout` persisted the token in `.git/config`, and setup-go wrote and restored a build cache inside the release pipeline. zizmor reported 34 findings, 17 of them high.
- Releases were built with Go 1.23 and the modules pinned toolchain 1.22.5. Neither gets security fixes any more. On origin/main, `govulncheck` against `services/gateway` with the release toolchain found 45 reachable vulnerabilities, 41 of them in the standard library.
- pnpm 9 ignores `allowBuilds` in `pnpm-workspace.yaml`, so every dependency's install scripts ran in CI.
- CI had no `go vet`, govulncheck, shellcheck or pnpm audit, and there was no Dependabot config. Adding vet surfaced a real bug: the core-api notify service copied a `sync.Map` on every read, a data race with concurrent writers.
- Go 1.24, the version the issue suggests, has also been end of life since February 2026, so I used Go 1.26.10.

### What changed
- `.github/workflows/release.yml`:
  - Every job now gets `permissions: contents: read`; only `release` gets `contents: write`.
  - Every action is pinned by commit SHA with a version comment. Each one stays on its current major version; I looked up the SHAs with `git ls-remote`.
  - All checkouts use `persist-credentials: false`, and setup-go runs with `cache: false`.
  - `${{ }}` values are passed through `env:` instead of inline in scripts, and the tag name is validated.
  - `softprops/action-gh-release` is replaced by the runner's `gh release create`. The step refuses to overwrite a release that already exists.
  - `validate` now runs a toolchain-match check, `shellcheck --severity=error`, `go vet` on all 8 modules, the govulncheck gate and its unit tests, and `pnpm run lint --no-fix`. It also posts a pnpm audit report to the job summary.
- Go 1.26.10 everywhere: the `toolchain` line in `go.work`, `GO_VERSION`, `deploy/Dockerfile.dev` (`golang:1.26.10-bookworm`) and the `toolchain` lines in 4 `go.mod` files. The `go` language lines are unchanged.
- pnpm 10.28.0 in the workflow, `deploy/Dockerfile.dev` and `apps/ui/package.json` (`packageManager`).
- Dependency upgrades in all 7 service/CLI `go.mod`/`go.sum` files, limited to the newest releases that keep `go 1.21`: x/net 0.35.0, x/crypto 0.33.0, x/text 0.22.0, x/image 0.24.0, jwt v4.5.2 and v5.2.2, websocket 1.5.3, xz 0.5.15, protobuf 1.33.0, spdystream 0.5.1 and runc 1.1.15.
- New `scripts/ci/govulncheck-gate.py`, with tests in `scripts/ci/test_govulncheck_gate.py`. It fails on any reachable finding that isn't in `.github/govulncheck-baseline.txt`, and on every standard-library finding.
- New `.github/govulncheck-baseline.txt` lists 189 reviewed findings, each with a reason.
- New `.github/dependabot.yml` covers actions, gomod (8 module directories), npm (`apps/ui`) and docker, with a 7-day cooldown.
- `services/core-api/service/notify.go`: `GetSystemTempMap` now returns `*syncmap.Map`, and `GetList` uses a pointer receiver.
- `installer/update.sh`: fixed the banner quoting (shellcheck SC2289).
- `scripts/lib/paths.sh` and `services/app-store-api/help/action.sh`: added shell directives (shellcheck SC2148).

### Proof
- `before.txt` (origin/main):
  - zizmor: 34 findings (13 unpinned-uses, 4 cache-poisoning, 3 excessive-permissions, 3 artipacked).
  - govulncheck on the gateway with Go 1.23: 45 findings, 41 of them in the standard library.
  - `go vet` on core-api: 2 copylocks errors.
  - shellcheck: 3 errors.
- `after.txt`:
  - zizmor: "No findings" (2 justified ignores, explained in comments); actionlint: clean.
  - Toolchain: go1.26.10 in both `go.work` and `go env`. shellcheck: no errors. `go vet`: clean on all 8 modules.
  - Go tests: only the 2 environment-only failures below.
  - Gate: 7 unit tests pass. The govulncheck run on all 8 modules has 0 new findings, and the gateway is down to 6 reachable findings, none in the standard library.
  - pnpm 10 frozen install, catalog validation, UI lint (0 errors) and UI tests (34/34) pass.
  - Tag validation and the gh publish step behave as intended (checked with a stubbed gh).
- Not run here: the workflow itself on GitHub, which needs a tag push.
- Environment-only test failures: TestPorts (no `/proc/net/udp6` in this sandbox) and TestCurrentArchitecture (no Docker daemon).

### Still to verify on a device
- Run a release from a test tag. Check that the pinned actions run (the v4/v5 majors use the node20 runtime, which GitHub now runs on Node 24), that `gh release create` publishes, and that the arm64 and arm-7 binaries start on real hardware.
- Smoke-test every daemon once on hardware. Go 1.26.10 doesn't change the GODEBUG defaults, because `go.work` keeps `go 1.22.5`, but it is a new compiler and runtime.

### Action for the owner
- Status is **partial**. The "zero unresolved govulncheck findings" criterion isn't met; 189 findings are baselined with reasons. The rest needs dedicated changes:
  - Raise the module `go` lines to 1.26 after a GODEBUG review. That unlocks the latest x/net, x/crypto, x/text, x/image, grpc and echo.
  - Upgrade the Docker/compose/buildkit/containerd/otel stack (app-management and the CLI).
  - Upgrade rclone (storage-service) and kin-openapi.
  - Replace jwt v3 (echo `middleware.JWT`), mholt/archiver with rardecode, and go-smb2, none of which have fixed releases.
- After merging, check the Dependabot tab. The gomod updater may fail on modules that import `pkg/platform` only through `go.work`. The npm entry points at `/apps/ui`, while the lockfile is at the workspace root.
- pnpm audit reports 235 production advisories in the Vue 2 UI (2 critical: swiper <6.5.1 and dompurify <2.4.2 via mermaid). For now it is report-only.

### Raw output
<details><summary>Before (on <code>main</code>)</summary>

```
### origin/main (91e4e1a) - zizmor --offline .github/workflows/release.yml
     13 error[unpinned-uses]: unpinned action reference
      4 error[cache-poisoning]: runtime artifacts potentially vulnerable to a cache poisoning attack
      3 warning[excessive-permissions]: overly broad permissions
      3 warning[artipacked]: credential persistence through GitHub Actions artifacts
      1 info[superfluous-actions]: action functionality is already included by the runner
34 findings (10 suppressed, 5 unsafe fixes): 1 informational, 0 low, 6 medium, 17 high

### origin/main - govulncheck ./... in services/gateway built with the release toolchain (Go 1.23, GO_VERSION in release.yml)
Your code is affected by 45 vulnerabilities from 3 modules and the Go standard library.
standard-library findings: 41
Vulnerability #1: GO-2026-6809
Vulnerability #2: GO-2026-6617
Vulnerability #3: GO-2026-6613

### origin/main - go vet ./... in services/core-api (Go 1.23.12)
# github.com/IceWhaleTech/CasaOS/service
# [github.com/IceWhaleTech/CasaOS/service]
service/notify.go:244:9: GetList passes lock by value: github.com/IceWhaleTech/CasaOS/service.notifyServer contains sync.Map contains sync.Mutex
service/notify.go:346:9: return copies lock value: sync.Map contains sync.Mutex
go vet exit=1

### origin/main - shellcheck --severity=error on all shell scripts
installer/update.sh:32:1: error: This is interpreted as a command name containing a linefeed. Double check syntax. [SC2289]
scripts/lib/paths.sh:1:1: error: Tips depend on target shell and yours is unknown. Add a shebang or a 'shell' directive. [SC2148]
services/app-store-api/help/action.sh:1:1: error: Tips depend on target shell and yours is unknown. Add a shebang or a 'shell' directive. [SC2148]

### origin/main - pnpm 9 ignores pnpm-workspace.yaml allowBuilds, so every dependency install script runs; there is no Dependabot config:
workflows
```
</details>

<details><summary>After (this fix)</summary>

```
### zizmor --offline on the hardened workflow + dependabot.yml
No findings to report. Good job! (2 ignored, 5 suppressed)
### actionlint (with shellcheck) on release.yml
actionlint: no problems

### toolchain check (go.work toolchain vs go env GOVERSION; local go is 1.24.7, go.work switches it)
go.work: go1.26.10  go env GOVERSION: go1.26.10

### shellcheck --severity=error on all shell scripts
shellcheck: no errors

### go vet (all 8 modules)
go version go1.26.10 linux/amd64
vet rc=0

### go test loop from release.yml (all 8 modules)
go version go1.26.10 linux/amd64
--- FAIL: TestPorts (0.00s)
MODULE FAILED: services/core-api
--- FAIL: TestCurrentArchitecture (0.00s)
MODULE FAILED: services/app-management
test rc=1
(TestPorts: no /proc/net/udp6 in this sandbox; TestCurrentArchitecture: no Docker daemon here. Both environment-only.)

### govulncheck gate unit tests
Ran 7 tests in 0.734s

OK
### govulncheck gate (govulncheck v1.9.0, Go 1.26.10)
== pkg/platform: 0 reachable, 0 baselined, 0 new
== apps/cli: 30 reachable, 30 baselined, 0 new
== services/gateway: 6 reachable, 6 baselined, 0 new
== services/message-bus: 10 reachable, 10 baselined, 0 new
== services/user-service: 7 reachable, 7 baselined, 0 new
== services/core-api: 24 reachable, 24 baselined, 0 new
== services/storage-service: 57 reachable, 57 baselined, 0 new
== services/app-management: 55 reachable, 55 baselined, 0 new

govulncheck gate passed
gate rc=0

### services/gateway: 45 reachable (41 stdlib) on origin/main with Go 1.23 -> now:
== services/gateway: 6 reachable, 6 baselined, 0 new

### pnpm 10.28.0 install --frozen-lockfile (allowBuilds honoured)
│   Ignored build scripts: esbuild@0.21.5.                                     │
Done in 1.5s using pnpm v10.28.0
### catalog + UI checks
Catalog valid: 162 synchronized app manifests and 28 categories.
✖ 7 problems (0 errors, 7 warnings)

 Test Files  2 passed (2)
      Tests  34 passed (34)

### tag validation used by the build job
accepted: v0.6.0-beta.5
accepted: v1.2.3
rejected: v1.2.3;id
rejected: v1.2

… (10 more lines)
```
</details>

### 📸 Evidence: before → after

**Before — vulnerable (`main` @ `0bce40d`)**

![Issue #13 before the fix](https://github.com/6dainas/6DAiNAS-OS/blob/ec6c882d5fb481e61fdcb85d61fa8be952c6dae8/issue-13/before.png?raw=true)

**After — fixed (`fix/audit-p0`)**

![Issue #13 after the fix](https://github.com/6dainas/6DAiNAS-OS/blob/ec6c882d5fb481e61fdcb85d61fa8be952c6dae8/issue-13/after.png?raw=true)

<details><summary>Animated before → after (GIF)</summary>

![Issue #13 before and after](https://github.com/6dainas/6DAiNAS-OS/blob/ec6c882d5fb481e61fdcb85d61fa8be952c6dae8/issue-13/before-after.gif?raw=true)

</details>

<sub>Images are stored on the [`audit/evidence`](https://github.com/6dainas/6DAiNAS-OS/tree/ec6c882d5fb481e61fdcb85d61fa8be952c6dae8/issue-13) branch (commit `ec6c882`) and show real command output recorded while fixing this issue.</sub>

<sub>Engineering was done by a Claude subagent working on the P1 batch; the coordinating session reviewed the commit and test output before posting this report.</sub>
