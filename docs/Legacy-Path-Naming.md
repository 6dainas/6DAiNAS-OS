# Legacy `casaos` Path Naming — Deferred Rename (historical)

> **Historical. Do not follow this decision.** It was reversed one day later: v0.6.0-beta (2026-05-18) renamed the paths to `/etc/6dainas-os`, `/var/lib/6dainas-os` and so on, and `installer/6dainas-migrate-paths.sh` moves older installs. See [Refactor-Planning.md](Refactor-Planning.md) and [Path-Migration.md](Path-Migration.md). The text below is kept as a record.

> **Decision:** Keep `/etc/casaos/`, `/var/run/casaos/`, `/var/lib/casaos/`, `/var/log/casaos/`, `/usr/share/casaos/`, and `/tmp/casaos-installer/` as-is for the entire v0.5.x and v0.6.x series. **Revisit at v1.0 only**, and only if the conditions in [§ Conditions to Revisit](#conditions-to-revisit) are met.
>
> **Decision date:** 2026-05-17  
> **Decided by:** product lead after risk analysis  
> **Owner:** revisit lead at v1.0 milestone planning  
> **Affects:** ~150 files (24 Go, 76 shell, 16 config, 8 systemd, ~25 docs)

---

## TL;DR

The on-disk paths under `casaos` are a legacy of the upstream CasaOS fork. The user-visible rebrand (UI strings, binaries, systemd unit names, installer URLs, app-store source) is complete; the filesystem paths are intentionally **not** rebranded. End users never see these paths — only admins running `ls /etc/casaos` see them.

Renaming the paths is a **high-risk, low-value** change at v0.5.x. The risk is concentrated in `/var/lib/casaos/` which holds SQLite databases, user-installed app compose files, and Docker bind-mount targets for ~24 installed apps on a typical host. A single migration bug destroys user app data permanently.

The value is purely cosmetic: admin-visible naming consistency. Users never see these paths.

---

## What "the casaos paths" actually are

| Path | Contents | Why renaming is risky |
|---|---|---|
| `/etc/casaos/` | Live configs: `gateway.ini`, `casaos.conf`, `user-service.conf`, `message-bus.conf`, `local-storage.conf`, `app-management.conf`. Plus `start.d/` and `.sample` files. | User-edited content. Must be moved on upgrade, not replaced. |
| `/var/run/casaos/` | Service-discovery URL files (`management.url`, `message-bus.url`, etc.), PID files, gateway's `routes.json`. | Ephemeral — safer to rename, but referenced from 35 files. |
| `/var/lib/casaos/db/` | SQLite DBs: `casaOS.db`, `local-storage.db`, `message-bus.db`, `user.db`. **All user accounts, all installed apps, all event subscriptions.** | Atomic move required. Crash mid-move = data corruption. |
| `/var/lib/casaos/apps/<name>/docker-compose.yml` | One compose file per installed app (24+ on a typical host). | Used by `docker compose --project-directory <path>` invocations. Moving requires recreating every container. |
| `/var/lib/casaos/AppData/<name>/` | Per-app persistent storage, bind-mounted into running Docker containers. | **The bind-mount host path is baked into each container at creation time**; renaming the host path doesn't update running containers. Recreate-every-container is the only fix. |
| `/var/lib/casaos/appstore/` | App-store catalog cache (~160 apps). Compose templates inside may hardcode `/var/lib/casaos/AppData/<app>/`. | Catalog update from upstream would re-introduce old paths. |
| `/var/lib/casaos/www/` | Vue.js UI static assets. Served by the gateway. | Gateway's static-route config must move in lockstep. |
| `/var/log/casaos/` | Per-service log files written directly by the service binaries. | Easy to rename — but referenced from 19 files including all log-viewer scripts. |
| `/usr/share/casaos/` | Shell helpers + per-distro cleanup scripts called by setup/migration scripts. | 14 files. Setup scripts walk these paths at install time. |
| `/tmp/casaos-installer/` | Install-time scratch dir for `installer/install.sh`. | Trivial — safe to rename but no benefit unless other paths also rename. |

---

## Decision matrix (the three options that were considered)

| Option | Scope | Files touched | Migration complexity | Data-loss risk | Net value | Verdict |
|---|---|---:|---|---|---|---|
| **A** | `/etc/casaos/start.d/` only | ~3 | trivial | none | very low (cosmetic) | **Defer** — not worth a release on its own |
| **B** | Config + runtime + log + share (no `/var/lib/casaos/`) | ~80–100 | medium (migration scripts must move live configs + update systemd refs) | low if correctly implemented | medium (completes the admin-visible rebrand) | **Defer to v1.0** — possibly worth doing, but not at v0.5.x patch level |
| **C** | Everything including `/var/lib/casaos/` | ~150 | very high (atomic DB move, container recreate, appstore catalog rewrite, bind-mount cutover) | **catastrophic** (data-loss class) | cosmetic | **Don't do** — value never matches risk |

---

## Risks if we did the rename today

1. **Upstream merge friction (permanent tax).** Every future `git subtree pull` from the CasaOS upstream re-introduces the old path names. Each sync would require re-applying the rename across ~150 files.
2. **Migration script must be reversible.** In-place downgrades (e.g., v1.0 → v0.6 if v1.0 introduces a regression) need the migration to run in reverse. Writing a robust two-way migration roughly doubles the engineering scope.
3. **Running Docker containers ignore host-side path changes.** Bind-mount targets are fixed at container creation. Renaming `/var/lib/casaos/AppData/<app>/` requires `docker compose down && docker compose up -d` for every installed app — extending downtime during what should be a simple upgrade.
4. **External integrations break silently.** Anything bind-mounting `/var/lib/casaos/...` from outside the OS (rsync, Restic, NFS exports) keeps referencing the old path and writes nothing useful until manually reconfigured.
5. **Backups become invalid.** Backups made via `scripts/backup.sh` reference old paths. Restoring a pre-rename backup needs translation logic.
6. **Documentation rot.** Every existing user-written tutorial, forum post, and YouTube comment says `/etc/casaos/...`. Grep-and-replace doesn't update Google search results.
7. **App-store catalog drift.** ~160 packaged apps may hardcode `/var/lib/casaos/AppData/<app>/` in their compose volume sections. Each one would need an audit and a release.

---

## What's the actual benefit?

| Claimed benefit | Reality |
|---|---|
| Brand consistency | Admin-only paths. End users never see them. The user-visible rebrand (UI strings, binaries, systemd unit names, installer URLs, app-store source, branding assets) is already 100% complete. |
| Removes "casaos" leakage in logs | Logs already say `6DAiNAS *` per BUG-005 (`Description=` rewrite). The `/var/log/casaos/` directory name appears only in admin-level log-viewer output. |
| Easier for new contributors | Marginal — the codebase still has `IceWhaleTech/CasaOS-*` Go import paths which are a much larger source of "this is a fork" confusion. Those are also intentionally preserved for upstream merge compatibility. |

In short: the paths are visible to roughly the same population (root-shell admins on the host) that would be unsurprised to learn the OS started as a CasaOS fork.

---

## Conditions to revisit

Reopen this decision **only** when **all** of these are true:

1. **v1.0 milestone planning is underway** — never as a patch release.
2. **A reversible migration script exists**, tested on a real install with ≥10 installed apps + ≥1 GB of AppData, and verified to leave the system bit-identical after migrate-forward + migrate-backward.
3. **CI publishes both pre-cutover and post-cutover release tarballs** for at least one release cycle, so users can downgrade if v1.0 has issues.
4. **The app-store catalog has been audited** for hardcoded `/var/lib/casaos/AppData/` references in compose templates, and either rewritten or filtered.
5. **An upstream-merge strategy is in place** — either a `git rebase --strategy-option=ours` rule, a post-merge sed script, or a decision to stop syncing from upstream entirely.
6. **A user-facing migration doc exists** explaining what the new paths are, where their old data went, and how to verify the migration succeeded.

If any of these aren't true, defer further.

---

## What's been done in the rebrand (for context)

Per `PHASE_TRACKER.md` Phase 3 (Controlled Rebranding) — completed 2026-05-11:

- ✅ UI strings (41 files): 31 locale JSONs, 8 Vue components, HTML + manifest
- ✅ Branding assets (11 logo/favicon files)
- ✅ Installer scripts (`install.sh`, `update.sh`): user-visible lines + download URLs
- ✅ Blog/RSS URLs: `blog.casaos.io` → `os-blog.6dainas.cloud` across 31 locales
- ✅ Settings panel branding leaks fixed
- ✅ Systemd unit cross-references (per BUG-005, v0.5.3): `After=casaos-*` → `After=6dainas-*`, `Description=CasaOS *` → `Description=6DAiNAS *`
- ✅ Binary names: `casaos-*` → `6dainas-*` (and the core-api binary is now `6dainas`)
- ✅ Service identifiers: `6dainas-gateway.service`, `6dainas-message-bus.service`, etc.

Deliberately preserved for upstream merge compatibility:

- 🔒 Go module import paths (`github.com/IceWhaleTech/CasaOS-*`)
- 🔒 API route prefixes (`/v1`, `/v2`)
- 🔒 Config file names (`casaos.conf`, `casaOS.db`)
- 🔒 On-disk path roots (the subject of this document)

---

## Related references

- [`docs/Path-Migration.md`](Path-Migration.md) — code-level inventory: every `/etc/casaos`, `/var/run/casaos`, `/var/lib/casaos`, `/var/log/casaos`, `/usr/share/casaos` reference in `services/`, `apps/ui/`, `apps/cli/` (249 matches, 118 files), with per-service tables and migration anchors. **Use this when the v1.0 cutover is approved.**
- `docs/Log-Files/BUG_TRACKER.md` — BUG-005 (systemd unit cross-references; closed)
- `docs/Log-Files/PHASE_TRACKER.md` — Phase 3 (Controlled Rebranding), Phase 4 (Enterprise Hardening — not yet started)
- `docs/Log-Files/MASTER_LOG.md` — full session-by-session history
