#!/usr/bin/env bash
# Scenario 4 — a migration killed at any stage can be finished or undone.
#
#   4a  rollback --from-backup restores the original tree byte for byte
#   4b  killed at each stage → a plain re-run refuses (exit 6), and the
#       rollback brings back the original tree
#   4c  killed at each stage → --resume finishes the migration
#   4d  apps stopped before a crash are restarted by --resume
#   4e  a second run while one holds the lock refuses and leaves the
#       marker alone
#
# The crash is SIGKILL (SIXDAINAS_MIGRATE_TEST_CRASH_AT), so no EXIT trap
# runs: the same as a power cut or the OOM killer.

set -uo pipefail

# shellcheck source=../lib/assert.sh
. /test/lib/assert.sh

printf "\n\033[1m═══ Scenario 4 — crash recovery ═══\033[0m\n"

MARKER=/var/lib/.6dainas-migration-in-progress
CRASH_POINTS=(after-backup after-stop after-move-1 after-move-2 after-move-3
              after-move-4 after-move-5 after-symlinks after-rewrite)

reset_state() {
    rm -rf /etc/casaos /var/run/casaos /var/log/casaos /var/lib/casaos /usr/share/casaos
    rm -rf /etc/6dainas-os /var/run/6dainas-os /var/log/6dainas-os \
           /var/lib/6dainas-os /usr/share/6dainas-os \
           "${MARKER}" \
           /tmp/6dainas-os.migration-backup-* \
           /tmp/mock-systemctl-state /tmp/mock-systemctl-all-units \
           /tmp/mock-docker-compose.log
    bash /test/seed-legacy-state.sh 3 10 >/dev/null
}

snapshot_legacy_state() {
    find /etc/casaos /var/run/casaos /var/log/casaos /var/lib/casaos /usr/share/casaos \
        -type f \
        ! -name '6dainas-os-migration-*.log' \
        ! -name '*.pre-migration.bak' \
        ! -name 'MIGRATION_MANIFEST.json' \
        -print0 2>/dev/null \
      | sort -z | xargs -0 sha256sum
}

assert_legacy_restored() { # <snapshot file> <label>
    local now
    now=$(mktemp)
    snapshot_legacy_state > "${now}"
    if diff -q "$1" "${now}" >/dev/null; then
        _pass "$2: every legacy file restored"
    else
        _fail "$2: legacy files differ from before"
        diff "$1" "${now}" | head -10 >&2
    fi
    rm -f "${now}"
    local legacy new
    for legacy in /etc/casaos /var/run/casaos /var/log/casaos /var/lib/casaos /usr/share/casaos; do
        new="${legacy/casaos/6dainas-os}"
        if [[ -d "${legacy}" && ! -L "${legacy}" && ! -e "${new}" ]]; then
            _pass "$2: ${legacy} is real again, ${new} gone"
        else
            _fail "$2: ${legacy} / ${new} not back to the legacy layout"
        fi
    done
}

assert_migrated() { # <label>
    local legacy new
    for legacy in /etc/casaos /var/run/casaos /var/log/casaos /var/lib/casaos /usr/share/casaos; do
        new="${legacy/casaos/6dainas-os}"
        if [[ -d "${new}" && ! -L "${new}" && -L "${legacy}" && "$(readlink "${legacy}")" == "${new}" ]]; then
            _pass "$1: ${new} real, ${legacy} links to it"
        else
            _fail "$1: ${legacy} → ${new} not migrated"
        fi
    done
    assert_file_contains /var/lib/6dainas-os/MIGRATION_MANIFEST.json '"status": "complete"' "$1: manifest complete"
    assert_file_contains /var/lib/6dainas-os/apps/testapp-1/docker-compose.yml '/var/lib/6dainas-os/AppData' "$1: compose rewritten"
    assert_file_not_contains /var/lib/6dainas-os/apps/testapp-1/docker-compose.yml '/var/lib/casaos/' "$1: no legacy path left in compose"
    assert_not_exists "${MARKER}" "$1: marker removed"
    assert_not_exists /var/lib/casaos/MIGRATION_MANIFEST.json.tmp "$1: no temp manifest left"
}

# ─── 4a — rollback --from-backup ─────────────────────────────────────────────
printf "\n  \033[1m4a: rollback --from-backup restores the original tree\033[0m\n"
reset_state
BEFORE=$(mktemp)
snapshot_legacy_state > "${BEFORE}"
6dainas-migrate-paths --skip-containers --backup-root /tmp > /tmp/s4a-migrate.log 2>&1
assert_exit_code "$?" 0 "migrate succeeded"
# Damage the live tree; the backup must not care.
echo corrupted > /var/lib/6dainas-os/db/casaOS.db
6dainas-migrate-paths-rollback --from-backup > /tmp/s4a-rollback.log 2>&1
EC=$?
assert_exit_code "${EC}" 0 "rollback --from-backup succeeded"
[[ ${EC} -eq 0 ]] || tail -20 /tmp/s4a-rollback.log >&2
assert_file_contains /tmp/s4a-rollback.log "checksum ok" "tarball checksums verified before restoring"
assert_legacy_restored "${BEFORE}" "4a"

# A tampered tarball is refused before anything is deleted.
reset_state
6dainas-migrate-paths --skip-containers --backup-root /tmp > /tmp/s4a2-migrate.log 2>&1
echo tampered >> /tmp/6dainas-os.migration-backup-*/etc-casaos.tar
6dainas-migrate-paths-rollback --from-backup > /tmp/s4a2-rollback.log 2>&1
assert_exit_code "$?" 2 "tampered tarball → exit 2"
assert_dir_exists /var/lib/6dainas-os "live data left in place after the refused restore"

# ─── 4b — crash at each stage, then roll back ────────────────────────────────
for point in "${CRASH_POINTS[@]}"; do
    printf "\n  \033[1m4b: killed %s, then rollback\033[0m\n" "${point}"
    reset_state
    snapshot_legacy_state > "${BEFORE}"
    SIXDAINAS_MIGRATE_TEST_CRASH_AT="${point}" \
        6dainas-migrate-paths --skip-containers --backup-root /tmp > "/tmp/s4b-${point}.log" 2>&1
    assert_exit_code "$?" 137 "killed at ${point}"
    assert_file_exists "${MARKER}" "marker left behind"

    6dainas-migrate-paths --skip-containers --backup-root /tmp > "/tmp/s4b-${point}-rerun.log" 2>&1
    assert_exit_code "$?" 6 "plain re-run refuses"
    assert_file_exists "${MARKER}" "refused re-run keeps the marker"

    6dainas-migrate-paths-rollback > "/tmp/s4b-${point}-rollback.log" 2>&1
    EC=$?
    assert_exit_code "${EC}" 0 "rollback succeeded"
    [[ ${EC} -eq 0 ]] || tail -20 "/tmp/s4b-${point}-rollback.log" >&2
    assert_legacy_restored "${BEFORE}" "${point}"
    assert_not_exists "${MARKER}" "marker cleared by the rollback"
    assert_not_exists /var/lib/casaos/MIGRATION_MANIFEST.json "manifest cleared"
done

# ─── 4c — crash at each stage, then --resume ─────────────────────────────────
for point in "${CRASH_POINTS[@]}"; do
    printf "\n  \033[1m4c: killed %s, then --resume\033[0m\n" "${point}"
    reset_state
    SIXDAINAS_MIGRATE_TEST_CRASH_AT="${point}" \
        6dainas-migrate-paths --skip-containers --backup-root /tmp > "/tmp/s4c-${point}.log" 2>&1
    assert_exit_code "$?" 137 "killed at ${point}"

    6dainas-migrate-paths --skip-containers --backup-root /tmp --resume > "/tmp/s4c-${point}-resume.log" 2>&1
    EC=$?
    assert_exit_code "${EC}" 0 "--resume finished the migration"
    [[ ${EC} -eq 0 ]] || tail -20 "/tmp/s4c-${point}-resume.log" >&2
    assert_migrated "${point}"
    BACKUPS=$(find /tmp -maxdepth 1 -name '6dainas-os.migration-backup-*' | wc -l)
    assert_eq "${BACKUPS}" 1 "--resume reused the first backup"
done

# ─── 4d — apps stopped before the crash come back after --resume ─────────────
printf "\n  \033[1m4d: apps stopped before a crash are restarted by --resume\033[0m\n"
reset_state
MOCK_DOCKER_PS_RUNNING=1 SIXDAINAS_MIGRATE_TEST_CRASH_AT=after-move-2 \
    6dainas-migrate-paths --backup-root /tmp > /tmp/s4d.log 2>&1
assert_exit_code "$?" 137 "killed after two moves"
assert_file_contains /var/lib/casaos/MIGRATION_MANIFEST.json '"apps_running_pre_migration": \["testapp-1","testapp-2","testapp-3"\]' \
    "manifest recorded the stopped apps"
: > /tmp/mock-docker-compose.log
6dainas-migrate-paths --backup-root /tmp --resume > /tmp/s4d-resume.log 2>&1
assert_exit_code "$?" 0 "--resume finished"
for app in testapp-1 testapp-2 testapp-3; do
    assert_file_contains /tmp/mock-docker-compose.log "/var/lib/6dainas-os/apps/${app} up -d" "${app} recreated"
done

# ─── 4e — a run that holds the lock is not disturbed ─────────────────────────
printf "\n  \033[1m4e: a second run refuses while the lock is held\033[0m\n"
reset_state
flock "${MARKER}" sleep 5 &
HOLDER=$!
sleep 0.5
6dainas-migrate-paths --skip-containers --backup-root /tmp --resume > /tmp/s4e.log 2>&1
assert_exit_code "$?" 6 "refused while locked (even with --resume)"
assert_file_contains /tmp/s4e.log "already in progress" "log says a run is in progress"
assert_file_exists "${MARKER}" "marker of the running run not deleted"
6dainas-migrate-paths-rollback > /tmp/s4e-rollback.log 2>&1
assert_exit_code "$?" 6 "rollback refuses while locked"
kill "${HOLDER}" 2>/dev/null
wait "${HOLDER}" 2>/dev/null

rm -f "${BEFORE}"
assert_summary
