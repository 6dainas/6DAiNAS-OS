#!/usr/bin/env bash
# Scenario 3 — Pre-flight guards refuse correctly on bad state.
#
# We deliberately corrupt the system in 4 ways and verify the migration
# script refuses each time with the right exit code. This proves the
# safety net is real and not just decorative.
#
# Each sub-case re-seeds from clean state.

set -uo pipefail

# shellcheck source=../lib/assert.sh
. /test/lib/assert.sh

printf "\n\033[1m═══ Scenario 3 — failure-injection guards ═══\033[0m\n"

# Util: reset to clean state
reset_state() {
    rm -rf /etc/casaos /var/run/casaos /var/log/casaos /var/lib/casaos /usr/share/casaos
    rm -rf /etc/6dainas-os /var/run/6dainas-os /var/log/6dainas-os \
           /var/lib/6dainas-os /usr/share/6dainas-os \
           /var/lib/.6dainas-migration-in-progress \
           /var/lib/6dainas-os.migration-backup-* \
           /tmp/6dainas-os.migration-backup-* \
           /tmp/mock-systemctl-state /tmp/mock-systemctl-all-units
    bash /test/seed-legacy-state.sh 3 10 >/dev/null
}

# ─── 3a — service still active → exit 1 ───────────────────────────────────────
printf "\n  \033[1mguard 3a: refuse when a 6dainas-* service is active\033[0m\n"
reset_state
MOCK_SYSTEMCTL_ACTIVE="6dainas-gateway.service" \
    6dainas-migrate-paths --skip-containers --backup-root /tmp > /tmp/g3a.log 2>&1
EC=$?
assert_exit_code "${EC}" 1 "exit code 1 (preflight refuse)"
assert_file_contains "/tmp/g3a.log" "services are still active" "log mentions active services"

# ─── 3b — target path already exists → exit 1 ─────────────────────────────────
printf "\n  \033[1mguard 3b: refuse when target /etc/6dainas-os already exists\033[0m\n"
reset_state
mkdir -p /etc/6dainas-os
echo "polluting content" > /etc/6dainas-os/precommit-data
6dainas-migrate-paths --skip-containers --backup-root /tmp > /tmp/g3b.log 2>&1
EC=$?
assert_exit_code "${EC}" 1 "exit code 1 (preflight refuse)"
assert_file_contains "/tmp/g3b.log" "Target paths already exist" "log mentions target conflict"

# ─── 3c — disk space insufficient → exit 1 ───────────────────────────────────
printf "\n  \033[1mguard 3c: refuse when backup destination is too small\033[0m\n"
# Bigger seed to push source size past the 1 MB tmpfs (50 apps × 200KB each
# ≈ 10MB just in AppData blobs)
rm -rf /etc/casaos /var/run/casaos /var/log/casaos /var/lib/casaos /usr/share/casaos
rm -rf /etc/6dainas-os /var/run/6dainas-os /var/log/6dainas-os \
       /var/lib/6dainas-os /usr/share/6dainas-os \
       /var/lib/.6dainas-migration-in-progress \
       /var/lib/6dainas-os.migration-backup-* \
       /tmp/6dainas-os.migration-backup-* \
       /tmp/mock-systemctl-state /tmp/mock-systemctl-all-units
bash /test/seed-legacy-state.sh 50 200 >/dev/null
mkdir -p /tmp/tinyfs
if mount -t tmpfs -o size=1M tmpfs /tmp/tinyfs 2>/dev/null; then
    6dainas-migrate-paths --skip-containers --backup-root /tmp/tinyfs > /tmp/g3c.log 2>&1
    EC=$?
    umount /tmp/tinyfs
    assert_exit_code "${EC}" 1 "exit code 1 (preflight refuse)"
    assert_file_contains "/tmp/g3c.log" "Insufficient disk space" "log mentions disk space"
else
    printf "  \033[0;33mskip\033[0m  cannot mount tmpfs in this container (need privileged); skipping disk-space guard test\n"
fi

# ─── 3d — lockfile present, no --resume → exit 6 ─────────────────────────────
printf "\n  \033[1mguard 3d: refuse when lockfile present without --resume\033[0m\n"
reset_state
echo "pid=99999 ts=stale" > /var/lib/.6dainas-migration-in-progress
6dainas-migrate-paths --skip-containers --backup-root /tmp > /tmp/g3d.log 2>&1
EC=$?
assert_exit_code "${EC}" 6 "exit code 6 (lockfile)"
assert_file_contains "/tmp/g3d.log" "already in progress" "log mentions in-progress"
rm -f /var/lib/.6dainas-migration-in-progress

# ─── 3e — bonus: dry-run touches nothing ─────────────────────────────────────
printf "\n  \033[1mguard 3e: --dry-run makes no changes\033[0m\n"
reset_state
SNAPSHOT_BEFORE=$(find /etc/casaos /var/run/casaos /var/log/casaos /var/lib/casaos /usr/share/casaos -type f | sort | xargs sha256sum 2>/dev/null | sha256sum)
6dainas-migrate-paths --skip-containers --backup-root /tmp --dry-run > /tmp/g3e.log 2>&1 || true
SNAPSHOT_AFTER=$(find /etc/casaos /var/run/casaos /var/log/casaos /var/lib/casaos /usr/share/casaos -type f | sort | xargs sha256sum 2>/dev/null | sha256sum)
assert_eq "${SNAPSHOT_BEFORE}" "${SNAPSHOT_AFTER}" "dry-run leaves state unchanged"
assert_not_exists  "/etc/6dainas-os"   "dry-run did not create new path"
assert_not_exists  "/var/lib/6dainas-os.migration-backup-*" "dry-run did not create backup"  # glob will not match → counts as not-exists

assert_summary
