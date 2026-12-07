# Pending Tasks

Updated: 2026-08-12 17:47 IST

Format: `P# | priority | task | blocker/exit`

- P1 | CRITICAL | Review, commit, and push the current UI 2.0/File Manager working tree to both
  GitHub remotes | exit: intentional commit scope, clean verification, and matching remote branch
  heads
- P2 | CRITICAL | Create and validate the next release artifacts on a clean machine | exit: signed
  checksums plus fresh-install, upgrade, reboot-persistence, and rollback evidence
- P3 | HIGH | Implement File Manager trash, version history, secure links, sync, and cloud storage |
  blocker: supported authorization, persistence, quota, expiry, and audit contracts
- P4 | HIGH | Implement AI provider, SMTP, domain, and Cloudflare settings | blocker: server-side secret
  storage, validation, permissions, audit, and rollback contracts
- P5 | HIGH | Replace polling with authenticated message-bus updates where supported | exit: reconnect,
  replay, cancellation, stale-state, and offline tests
- P6 | HIGH | Harden browser authentication | exit: HttpOnly SameSite session design or approved and
  documented compatibility decision
- P7 | HIGH | Complete UI 2.0 browser and accessibility acceptance | exit: keyboard, focus, contrast,
  reduced motion, 390/768/1024/1440 px, supported-browser, session-expiry, and partial-failure tests
- P8 | MEDIUM | Replace internal app-grid reads with a supported dashboard contract | blocker: stable
  backend API
- P9 | MEDIUM | Reconcile still-open UI 1.x and installer issues before default-route migration |
  reference:docs/Log-Files/BUG_TRACKER.md

## Production Guardrails

- Keep UI 1.x build, installation, upgrade, and rollback paths working until UI 2.0 parity sign-off.
- Never commit credentials, bearer tokens, SMTP passwords, Cloudflare tokens, private keys, or raw
  private-source data.
- Keep File Manager operations within `/DATA`; do not expose legacy unrestricted file APIs to UI
  2.0.
- Require authorization and explicit confirmation for destructive or machine-state changes.
- Do not represent a preview, sandbox activation, source implementation, or passing build as a
  published production release.
- Treat `docs/New-LogFile-System/test-results/` as append-only evidence.
