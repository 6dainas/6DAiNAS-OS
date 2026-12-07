# AI Context

Updated: 2026-08-12 17:47 IST

## Current Goal

Complete 6DAiNAS-OS UI 2.0 as an authenticated, service-backed, production-ready interface while
keeping UI 1.x install, update, and rollback paths operational.

## Current State

- Repository: `6dainas/6DAiNAS-OS`; active branch: `ui-v2.0`.
- Both configured GitHub remotes currently expose `ui-v2.0` at commit `a42d2118` (`feat(ui-v2):
  build dashboard foundation`). Newer UI 2.0 and Core File Manager work remains uncommitted in the
  working tree.
- UI package version is `2.0.0-alpha.1` and its additive route base is `/ui-v2/`; UI 1.x remains in
  `apps/ui`.
- UI 2.0 currently includes authenticated Dashboard, File Manager, Apps, Alerts, Analytics,
  Network, Security, Store, Marketplace, Connect, and Settings routes backed by typed live service
  adapters. Unsupported write capabilities are visibly gated rather than simulated.
- The hardened File Manager Core API is confined to virtual `/DATA`, rejects hidden/traversal and
  symbolic-link paths, prevents implicit overwrite, protects SMB-shared items, limits batch size,
  and requires the exact `DELETE PERMANENTLY` confirmation phrase.
- Sandbox `6DAINAS-GB-BKi3-MINIPC` (`10.0.0.6`) has an active `6dainas.service`; the hardened
  `/v1/file-manager` route returns the five visible `/DATA` folders. The running Core binary SHA-256
  is `ff0024e34d77bd58987b67d80e56020ff0a3401dbd2ed52d9b117a4668ef3228`, with a pre-activation
  rollback binary retained on that host.
- UI 2.0 preview is available on the sandbox at `http://10.0.0.6:4174/ui-v2/` for local-network
  validation. This preview is not a public production release.
- The installed Core reports `0.6.0-beta.3`. The repository also has a `v2.9.56` Git tag; do not
  treat these as the same version stream.
- Latest verification: 22 UI test files / 48 tests passed, the complete Core API Go test suite
  passed, UI 2.0 staged production output built, both UI and Go production Docker builder targets
  passed, and sandbox UI/Core health checks passed.
- Current evidence: `docs/New-LogFile-System/test-results/2026-08-12_17-47-30_IST/`.

## Open Gates

- Review, commit, and push the current uncommitted UI 2.0/File Manager work to both GitHub remotes.
- Prove the combined release through fresh-install, upgrade, reboot-persistence, and rollback tests
  before declaring UI 2.0 or the new File Manager Core generally available.
- AI provider setup, SMTP, domain control, Cloudflare control, File Manager sync, version history,
  trash, secure links, and cloud storage still need supported server contracts.
- Replace browser-readable bearer-token persistence with an HttpOnly, SameSite session design, or
  explicitly accept and document the compatibility risk before general availability.
- Replace internal app-grid dependencies with supported public contracts before UI 2.0 becomes the
  default interface.
- Complete keyboard, accessibility, mobile, offline, session-expiry, partial-failure, and browser
  acceptance testing.

## Read Next Only If Needed

- `pending-task.md` for unresolved work.
- `testing.md` for validation evidence.
- `new-feature.md` for feature status.
- `docs/Log-Files/` for historical rebrand, installer, migration, and UI 1.x records.
