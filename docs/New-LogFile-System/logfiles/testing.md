# Testing Log

Updated: 2026-08-12 17:47 IST

Format: `<IST timestamp> | <scope> | <status> | <note> | <evidence>`

## Latest Known

- 2026-08-12 17:47 IST | ui-v2-file-manager-production-verification | PASS WITH RELEASE GATE | 22 UI test files / 48 tests; staged UI production build; complete Core API Go tests; UI and Go production Docker builder targets; exact sandbox UI asset sync; active hardened `/v1/file-manager` route and rollback binary | evidence:docs/New-LogFile-System/test-results/2026-08-12_17-47-30_IST/
- 2026-08-12 17:47 IST | compact-log-system-migration | PASS | eight ledgers converted to factual 6DAiNAS-OS state; imported project names, quota claims, unrelated screenshot, and unrelated JSON removed; Markdown/reference/whitespace audit completed | evidence:docs/New-LogFile-System/test-results/2026-08-12_17-47-30_IST/
- 2026-08-12 11:44 IST | ui-v2-dashboard-foundation | PASS | UI unit tests, production build, sysroot staging, sandbox preview, and responsive shell checks completed | commit:a42d2118
- 2026-08-12 05:42 IST | release-artifact-retention | PASS | GitHub Actions artifacts reduced to one-day retention while release assets remain published separately | commit:bca1d4d6
- 2026-08-12 04:06 IST | production-favicon | PASS | official `6dainas-white.svg` source propagated through production UI packaging and validated on a clean-machine build | commit:7a77c0fe
- 2026-05-18 04:40 IST | v0.6.0-beta.3-fresh-install | PASS | final legacy-path and telemetry blocker chain fixed; hermetic fresh-install harness remained 42/42 | reference:docs/Log-Files/BUG_TRACKER.md
- 2026-05-18 02:35 IST | platform-path-migration | PASS WITH REAL-HOST FOLLOW-UP | fresh install 42/42, v0.5.x upgrade 36/36, and migration guard scenarios passed | reference:docs/Log-Files/PHASE_TRACKER.md

## Required Before UI 2.0 Becomes Default

- [ ] Current UI 2.0 and File Manager source committed and pushed to both remotes.
- [ ] Release artifacts generated from the committed tag and checksums verified.
- [ ] Fresh installation completed on a supported clean machine.
- [ ] Supported in-place upgrade completed with application and data preservation checks.
- [ ] Reboot persistence and service ordering verified.
- [ ] UI 1.x fallback and release rollback drill completed.
- [ ] Authentication expiry, offline, partial-service failure, and destructive-action authorization
  covered.
- [ ] Desktop, tablet, mobile, keyboard, reduced-motion, and supported-browser acceptance completed.
