#!/usr/bin/env bash
# Scenario 2 — Forward then backward = identity.
#
# Verifies that after migrate + rollback, the filesystem state is identical
# (modulo timestamps + the backup tarball, which lives outside the migrated
# tree). This is the headline reversibility guarantee.

set -uo pipefail

# shellcheck source=../lib/assert.sh
. /test/lib/assert.sh

printf "\n\033[1m═══ Scenario 2 — round-trip migrate + rollback = identity ═══\033[0m\n"

# Seed
bash /test/seed-legacy-state.sh 10 50 >/dev/null

# ── Snapshot BEFORE ──
# Hash every regular file under the 5 legacy roots. We ignore the backup dir
# (it shouldn't exist yet) and accept that the rollback may leave the backup
# tarballs behind — those are outside the legacy tree.
# Snapshot helper — excludes ephemera created by migrate / rollback that
# wouldn't exist pre-migration: log files (legacy + new naming), per-app
# .pre-migration.bak backups, the migration manifest itself.
snapshot_legacy_state() {
    find /etc/casaos /var/run/casaos /var/log/casaos /var/lib/casaos /usr/share/casaos \
        -type f \
        ! -name 'migration-*.log' \
        ! -name 'migration-rollback-*.log' \
        ! -name '6dainas-os-migration-*.log' \
        ! -name '6dainas-os-migration-rollback-*.log' \
        ! -name '*.pre-migration.bak' \
        ! -name 'MIGRATION_MANIFEST.json' \
        ! -name 'MIGRATION_MANIFEST.json.rolled-back-*' \
        -print0 2>/dev/null \
      | sort -z | xargs -0 sha256sum
}

SNAPSHOT_BEFORE=$(mktemp)
snapshot_legacy_state > "${SNAPSHOT_BEFORE}"

PRE_FILE_COUNT=$(wc -l < "${SNAPSHOT_BEFORE}")
echo "  before: ${PRE_FILE_COUNT} files hashed"

# ── Forward migration ──
6dainas-migrate-paths --skip-containers --backup-root /tmp > /tmp/migrate.log 2>&1
MIGRATE_EC=$?
assert_exit_code "${MIGRATE_EC}" 0 "migrate succeeded"

# ── Rollback ──
6dainas-migrate-paths-rollback > /tmp/rollback.log 2>&1
ROLLBACK_EC=$?
assert_exit_code "${ROLLBACK_EC}" 0 "rollback succeeded"

# ── Snapshot AFTER rollback ──
SNAPSHOT_AFTER=$(mktemp)
snapshot_legacy_state > "${SNAPSHOT_AFTER}"

POST_FILE_COUNT=$(wc -l < "${SNAPSHOT_AFTER}")
echo "  after:  ${POST_FILE_COUNT} files hashed"

assert_eq "${POST_FILE_COUNT}" "${PRE_FILE_COUNT}" "file count identical"

# ── Diff the snapshots ──
if diff -q "${SNAPSHOT_BEFORE}" "${SNAPSHOT_AFTER}" > /dev/null; then
    printf "  \033[0;32mok\033[0m    every file's sha256 identical pre vs post\n"
else
    printf "  \033[0;31mFAIL\033[0m  files differ between pre and post round-trip\n"
    diff "${SNAPSHOT_BEFORE}" "${SNAPSHOT_AFTER}" | head -20 >&2
    ASSERT_FAILED=$((ASSERT_FAILED + 1))
fi

# ── Sanity: legacy paths are dirs again, new paths gone ──
assert_dir_exists  "/etc/casaos"                      "/etc/casaos is a real directory again"
assert_not_exists  "/etc/6dainas-os"                  "/etc/6dainas-os removed"
assert_not_exists  "/var/lib/6dainas-os"              "/var/lib/6dainas-os removed"

# Confirm not a symlink
if [[ -L /etc/casaos ]]; then
    printf "  \033[0;31mFAIL\033[0m  /etc/casaos is still a symlink (should be real dir)\n"
    ASSERT_FAILED=$((ASSERT_FAILED + 1))
else
    printf "  \033[0;32mok\033[0m    /etc/casaos is not a symlink\n"
fi

rm -f "${SNAPSHOT_BEFORE}" "${SNAPSHOT_AFTER}"

assert_summary
