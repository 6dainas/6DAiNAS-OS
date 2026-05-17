# Installer-Bug-11 — diagnosis + fix

> **Bug:** Fresh EC2 install of `v0.6.0-beta` aborts at sysroot extract with
> `gzip: stdin: not in gzip format` (see [Installer-Bug-11](Installer-Bug-11) line 422).
>
> **Root cause:** the `install.6dainas.cloud` Cloudflare Worker filters out
> GitHub prereleases. The v0.6.0-beta release is flagged `prerelease: true`,
> so the Worker returns HTTP 404 with a 9-byte body `"404: Not Found"` for
> every asset under `/releases/v0.6.0-beta/`. `install.sh`'s `curl` saved
> that body as `linux-all-6dainas-v0.6.0-beta.tar.gz`. `tar -xz` then choked
> on it.
>
> **Fix:** redeploy the Worker with [`installer/cloudflare-install-worker.js`](../../installer/cloudflare-install-worker.js)
> (or the equivalent one-line patch to the existing Worker).

## Why this is a Worker bug, not a code/migration bug

| Check | Result |
|---|---|
| All 27 v0.6.0-beta assets exist on GitHub | ✅ (`gh release view v0.6.0-beta --json assets` returns full list, 12.2 MB sysroot included) |
| `gh release download v0.6.0-beta` works | ✅ (authenticated; file extracts cleanly, `gzip compressed data` per `file`) |
| Direct unauthenticated GitHub download URL `https://github.com/6dainas/6DAiNAS-OS/releases/download/v0.6.0-beta/...` | ❌ HTTP 404 — but this is true for **every** release on this repo because the repo is **private** |
| `install.6dainas.cloud/releases/v0.5.4/linux-all-6dainas-v0.5.4.tar.gz` (working release) | ✅ HTTP 200, `content-type: application/gzip` |
| `install.6dainas.cloud/releases/v0.6.0-beta/linux-all-6dainas-v0.6.0-beta.tar.gz` | ❌ HTTP 404, body `"404: Not Found"` |
| Worker leak — body for unknown tag | `Release v99.99.99 not found` (tag-lookup-stage error) |
| Worker leak — body for unknown filename in known tag | `Asset xxx.tar.gz not found` (asset-lookup-stage error) |
| Worker body for v0.6.0-beta | `404: Not Found` (generic, no stage-specific message) → Worker reached the release object, then bailed before the asset-lookup stage |

The only thing between "tag found" and "asset lookup" that could fire a generic 404 is a guard like `if (release.prerelease) return 404`. v0.6.0-beta is the only release with the prerelease flag set; every prior release was a regular release. That's the bug.

## The fix

Replace (or patch) the existing Worker so it serves prereleases. The reference implementation in [`installer/cloudflare-install-worker.js`](../../installer/cloudflare-install-worker.js):

- routes `GET /`, `/install.sh`, `/uninstall.sh`, `/update`, `/update.sh`, `/upgrade.sh` to the matching script in `installer/` on `main`
- routes `GET /releases/<tag>/<filename>` to the matching GitHub release asset
- includes prereleases by default (toggle with `ALLOW_PRERELEASE=false`)
- still 404s drafts
- preserves the existing error-message shapes (`Release X not found`, `Asset X not found`)

### Required env / secrets

| Var | Required | Default | Purpose |
|---|---|---|---|
| `GITHUB_TOKEN` | ✅ | — | PAT or fine-grained token with `contents: read` on `6dainas/6DAiNAS-OS`. Required because the repo is private. |
| `GITHUB_OWNER` | — | `6dainas` | Repo owner |
| `GITHUB_REPO` | — | `6DAiNAS-OS` | Repo name |
| `ALLOW_PRERELEASE` | — | `true` | Set to `false` to restore the v1 (buggy) behavior that 404'd prereleases |

### Deploy

```bash
# in a separate Cloudflare-Workers project directory:
cp installer/cloudflare-install-worker.js src/index.js
# minimal wrangler.toml:
cat > wrangler.toml <<'EOF'
name = "install-6dainas-cloud"
main = "src/index.js"
compatibility_date = "2024-09-23"
routes = [
  { pattern = "install.6dainas.cloud/*", zone_name = "6dainas.cloud" }
]
EOF
wrangler secret put GITHUB_TOKEN
wrangler deploy
```

### One-line patch alternative

If you'd rather minimal-diff the existing Worker, find the line that looks like:

```js
if (release.prerelease) return new Response('404: Not Found', { status: 404 });
```

…and delete it. (Or guard it behind an env flag; see the reference impl.)

## Verification after deploy

```bash
# both should return HTTP 200 + application/gzip
curl -sI https://install.6dainas.cloud/releases/v0.5.4/linux-all-6dainas-v0.5.4.tar.gz | head -3
curl -sI https://install.6dainas.cloud/releases/v0.6.0-beta/linux-all-6dainas-v0.6.0-beta.tar.gz | head -3

# end-to-end: re-run the EC2 install
curl -fsSL https://install.6dainas.cloud/ | bash
```

## Why the prerelease flag exists in the first place

v0.6.0-beta is the first behavior-changing release (on-disk path rename). It was tagged `--prerelease` deliberately so existing v0.5.x deployments running `update.sh` don't auto-pick it up before 24h+ dogfooding has happened. Dropping the prerelease flag is a one-line alternative fix (`gh release edit v0.6.0-beta --prerelease=false`), but it forfeits that safety — once-the-Worker fix is the right long-term answer.
