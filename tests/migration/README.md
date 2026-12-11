# Migration Test Harness

End-to-end tests for `installer/6dainas-migrate-paths*.sh`. Designed to be safe to run anywhere: everything happens inside a Docker container, never against the host filesystem.

## What's tested

| Scenario | What it proves |
|---|---|
| `01-forward.sh` | Migration moves all 5 path roots, creates compat symlinks, rewrites every app's compose file, writes a valid JSON manifest, leaves the per-app `.pre-migration.bak` backups, releases the lockfile |
| `02-roundtrip.sh` | Migrate-then-rollback returns the filesystem to a byte-identical state (sha256 every file before and after) |
| `03-guards.sh` | Each pre-flight guard refuses with the documented exit code: active service (1), target path collision (1), insufficient disk space (1, requires `--privileged`), lockfile present without `--resume` (6), `--dry-run` makes zero changes |
| `04-crash-recovery.sh` | The migration is SIGKILLed after every stage (`SIXDAINAS_MIGRATE_TEST_CRASH_AT`): a plain re-run then refuses (6), the rollback restores a byte-identical tree, and `--resume` finishes the migration with the first backup and the recorded app list. Also: `rollback --from-backup` restores the original tree and refuses a tampered tarball (2), and a second run or a rollback refuses while another run holds the lock (6) |

## What's NOT tested by this harness

- **Real Docker container recreate** — scenarios pass `--skip-containers`, except 4d, which only checks the mocked `docker compose` calls. The container-recreate logic (Stage 7) is validated on the production install separately, where real apps and a real Docker daemon are present.
- **Real systemd** — `systemctl` is mocked via `MOCK_SYSTEMCTL_ACTIVE`.
- **NFS-mounted source paths** — would require an NFS server in the test environment.
- **24h dogfooding / reboot persistence** — done on a real install.

These gaps are intentional. See `docs/Refactor-Planning.md` § 7.4 — the harness covers the file-system migration logic in isolation; the production install validates the integration.

## Running

```bash
# build image and run all 3 scenarios
bash tests/migration/run-all.sh

# only one scenario (1, 2, or 3)
bash tests/migration/run-all.sh 2
```

Requires Docker. Scenario 3 (specifically the disk-space guard) needs `--privileged` because it mounts a 1 MB tmpfs; the test skips with a warning if mount fails. `MIGRATION_TEST_PRIVILEGED=0` runs every container unprivileged; CI (`.github/workflows/ci.yml`) runs the harness that way on every push and pull request.

## Layout

```
tests/migration/
├── Dockerfile               # debian:bookworm-slim + mocks + seed
├── README.md                # this file
├── run-all.sh               # orchestrator
├── seed-legacy-state.sh     # populates /etc/casaos, /var/lib/casaos, etc. with fake but realistic data
├── lib/
│   ├── assert.sh            # assertion helpers (assert_dir_exists, assert_symlink_to, ...)
│   ├── mock-systemctl.sh    # mock systemctl; honours MOCK_SYSTEMCTL_ACTIVE env
│   └── mock-docker.sh       # mock docker; honours MOCK_DOCKER_FAIL env
└── scenarios/
    ├── 01-forward.sh
    ├── 02-roundtrip.sh
    └── 03-guards.sh
```

## Adding a scenario

1. Drop a new file at `scenarios/04-<name>.sh`.
2. Source `/test/lib/assert.sh` for assertions; the harness mounts it at that path.
3. Call `assert_summary` at the end — it exits 99 if anything failed.
4. Add a corresponding `run_scenario "04" "<name>"` line in `run-all.sh`.

## How the harness differs from a real install

The real production install runs systemd and a real Docker daemon. The harness doesn't. It tests:

- **In scope:** every pre-flight check; every directory move; every symlink; the backup tarball logic; the JSON manifest; the per-app compose file rewrite; the lockfile semantics; the rollback's reverse-mv and compose-revert.
- **Out of scope:** systemctl unit lifecycle (mocked); Docker compose container lifecycle (mocked to no-op via `--skip-containers`); cross-filesystem mv (the container is one fs).

The remaining gaps are validated in production — see the v0.6.0 release acceptance plan in `docs/Refactor-Planning.md` § 9.
