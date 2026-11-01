## Summary
GitHub's CI and release runners don't run as root. Two Go tests wrote to fixed system paths, so they only passed as root. That would have failed the release's validate step for `v0.6.0-beta.5`. The new CI workflow from PR #68 is already red for the same reason.

- **app-management `TestSkipUpdateCatalog`:** failed with `mkdir /var/lib/6dainas-os: permission denied`. It now uses `t.TempDir()` for the app store path, as the neighbouring tests already do.
- **storage-service `TestFSTab`:** wrote `/tmp/fstab`, which breaks when that file already exists and belongs to another user. It now uses `t.TempDir()`.

Only test files change.

## Verified
- Ran the release workflow's Go test loop as uid 65534 (`nobody`), using the release `SKIP_TESTS` list plus `TestPorts` and `TestCurrentArchitecture`. Those two need UDP or Docker, which this container doesn't have.
- All 8 modules pass.
- Before the fix, the same run failed both tests.
- `gofmt` is clean.

Refs #28

🤖 Generated with [Claude Code](https://claude.com/claude-code)

https://claude.ai/code/session_013a8usPZvrZ6MD6Xc6hdxgb
