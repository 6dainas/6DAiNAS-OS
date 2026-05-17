# Installer-Bug-13 — diagnosis + fix

> **Bug:** After BUG-007 (Worker prerelease filter) and BUG-008 (missing
> runtime/log dirs) were both fixed, EC2 install of v0.6.0-beta still failed
> all 6 service starts. Journalctl (Installer-Bug-13 line 148) shows:
> ```
> 6dainas-gateway[10095]: panic: open /etc/casaos/gateway.ini: no such file or directory
>                          main.init.0()  services/gateway/main.go:71
> ```
>
> **Root cause:** every service's Go `init()` reads its config via
> `constants.DefaultConfigPath` (and 5 siblings) from the vendored
> `github.com/IceWhaleTech/CasaOS-Common/utils/constants/paths.go`
> module — those constants are HARDCODED to the legacy `/etc/casaos`
> family of paths. Session 22's P2 ("Migrate Go source to platform.*()")
> swept handler files but deliberately left main.go inits + per-service
> config defaults alone, assuming P4.D.3's default flip in
> `pkg/platform/paths.go` would cover them. It didn't — those code paths
> never imported `pkg/platform`, so the flip was a no-op for the binaries.
>
> **Fix shipped:** v0.6.0-beta.1 (commit `27af81b5`, tag `v0.6.0-beta.1`).
> 12 Go files migrated from `constants.Default*Path` → `platform.*Dir()`.
> All 7 binaries rebuilt clean (CGO_ENABLED=0). Env-var overrides verified
> still wired correctly through `pkg/platform`.

## Diagnostic chain (three layers, three release blockers)

| Layer | Bug | Symptom | Fix |
|---|---|---|---|
| CDN | BUG-007 | `gzip: stdin: not in gzip format` at sysroot extract; CDN returns 9-byte body `"404: Not Found"` for v0.6.0-beta assets | Cloudflare Worker updated to serve prereleases (deployed out-of-tree) + reference Worker shipped at `installer/cloudflare-install-worker.js` |
| Installer | BUG-008 | All 6 services fail at first systemd start; journalctl shows daemon exits early; install.sh prints misleading `Service X does not exist` | `installer/install.sh` mkdir's `/var/log/6dainas-os`, `/var/lib/6dainas-os`, `/var/run/6dainas-os` before service-start loop |
| Binaries | BUG-009 (this one) | After fixes 1+2, services STILL fail; journalctl `panic: open /etc/casaos/gateway.ini: no such file or directory  main.init.0() services/gateway/main.go:71` | Replace `constants.DefaultConfigPath` → `platform.ConfigDir()` (and 5 siblings) across 12 Go files; release v0.6.0-beta.1 |

## The 12 files changed

| File | Before | After |
|---|---|---|
| `pkg/platform/paths.go` | — | added `FilesDir()` helper for `constants.DefaultFilePath` replacement |
| `services/gateway/main.go` | `constants.DefaultConfigPath`, `constants.DefaultDataPath` | `platform.ConfigDir()`, `platform.WWWDir()` |
| `services/gateway/common/config.go` | `constants.DefaultLogPath`, `constants.DefaultRuntimePath`, `constants.DefaultConfigPath` | `platform.LogDir()`, `platform.RuntimeDir()`, `platform.ConfigDir()` |
| `services/message-bus/config/init.go` | 3× `constants.Default*Path` | 3× `platform.*Dir()` |
| `services/user-service/pkg/config/init.go` | 4× `constants.Default*Path` | 4× `platform.*Dir()` |
| `services/storage-service/pkg/config/init.go` | 3× `constants.Default*Path` | 3× `platform.*Dir()` |
| `services/storage-service/route/v2/merge.go` | 5× `constants.DefaultFilePath` | 5× `platform.FilesDir()` |
| `services/storage-service/service/disk.go` | `constants.DefaultFilePath` | `platform.FilesDir()` |
| `services/core-api/main.go` | `constants.DefaultConfigPath` (start.d scriptDirectory) | `platform.ConfigDir()` |
| `services/core-api/pkg/config/config.go` | `constants.DefaultConfigPath` | `platform.ConfigDir()` |
| `services/core-api/pkg/config/init.go` | 4× `constants.Default*Path` | 4× `platform.*Dir()` |
| `services/app-management/pkg/config/config.go` | 2× `constants.DefaultConfigPath` | 2× `platform.ConfigDir()` |
| `services/app-management/pkg/config/init.go` | 4× `constants.Default*Path` | `platform.RuntimeDir()`, `platform.AppStoreDir()`, `platform.AppsDir()`, `platform.LogDir()` |

Migration-tool `main.go` files under `cmd/migration-tool/` were deliberately left untouched — they reference upstream-import-history paths (`/etc/casaos`) and only run for v0.4.x → v0.5.x upgrades inside our own `migration-script.d/*.sh` wrappers, where the legacy paths are the intentional target.

## Why Session 22's P2 missed these

From the session summary:
> Migration-tool files + `main.go` embed directives deliberately untouched.

The "main.go" exclusion was intended for `//go:embed` directives (compile-time constants that can't be functions). But it accidentally also skipped main.go's `init()` calls that read paths. Plus, the per-service `pkg/config/init.go` files have `var` initialisers (not embed directives) — there was no real reason to skip those; they were just missed.

## How to verify the fix locally

```bash
# build all 7 binaries
for s in gateway message-bus user-service core-api storage-service app-management ; do
  CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /tmp/v6beta1/6dainas-${s} ./services/${s}
done
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /tmp/v6beta1/6dainas-cli ./apps/cli

# confirm no constants.Default* refs remain (except migration-tool, intentional)
grep -rn 'constants\.Default[A-Z]' services/ apps/ | grep -v '_test.go' | grep -v 'migration-tool'
# (should print nothing)

# confirm env override still works
SIXDAINAS_CONFIG_DIR=/tmp/test-cfg /tmp/v6beta1/6dainas-gateway 2>&1 | head -3
# (should mention /tmp/test-cfg/gateway.ini, not /etc/6dainas-os/gateway.ini)
```

## Re-test on EC2

```bash
# wait for CI to publish v0.6.0-beta.1 tarballs (~5-6 min after push of tag)
# then on EC2:
sudo bash /usr/bin/6dainas-uninstall  # clean v0.6.0-beta state
curl -fsSL https://install.6dainas.cloud/ | bash
# install.sh now resolves SIXDAINAS_VERSION=v0.6.0-beta.1, pulls new tarballs,
# new binaries read /etc/6dainas-os/ — init() succeeds, services start.
```

If the install completes and `Check_Service_status` reports all 6 services `active`, BUG-009 is closed.
