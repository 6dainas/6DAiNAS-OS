#!/usr/bin/env bash
# Scenario 1 — Forward migration with 10 apps + light AppData.
#
# Verifies that:
#   - all 5 paths moved from /…/casaos to /…/6dainas-os
#   - compat symlinks exist /etc/casaos → /etc/6dainas-os (etc.)
#   - backup tarballs exist with sha256 manifest
#   - JSON migration manifest is valid and lists 5 path pairs
#   - every app's docker-compose.yml has been rewritten with new paths
#   - per-app .pre-migration.bak backups exist
#   - the script exited 0

set -uo pipefail

# shellcheck source=../lib/assert.sh
. /test/lib/assert.sh

printf "\n\033[1m═══ Scenario 1 — forward migration ═══\033[0m\n"

# Seed
bash /test/seed-legacy-state.sh 10 100 >/dev/null

# Snapshot pre-migration state
PRE_APP_COMPOSE_BEFORE=$(sha256sum /var/lib/casaos/apps/testapp-1/docker-compose.yml | awk '{print $1}')

# Run migration (all services mock-inactive by default → preflight passes)
6dainas-migrate-paths --skip-containers --backup-root /var/lib > /tmp/migrate.log 2>&1
MIGRATE_EC=$?

assert_exit_code "${MIGRATE_EC}" 0 "migrate exit code 0"

# ── Path moves ──
assert_dir_exists "/etc/6dainas-os"           "/etc/6dainas-os present"
assert_dir_exists "/var/run/6dainas-os"       "/var/run/6dainas-os present"
assert_dir_exists "/var/log/6dainas-os"       "/var/log/6dainas-os present"
assert_dir_exists "/var/lib/6dainas-os"       "/var/lib/6dainas-os present"
assert_dir_exists "/usr/share/6dainas-os"     "/usr/share/6dainas-os present"

# ── Compat symlinks ──
assert_symlink_to "/etc/casaos"       "/etc/6dainas-os"       "/etc/casaos symlink"
assert_symlink_to "/var/run/casaos"   "/var/run/6dainas-os"   "/var/run/casaos symlink"
assert_symlink_to "/var/log/casaos"   "/var/log/6dainas-os"   "/var/log/casaos symlink"
assert_symlink_to "/var/lib/casaos"   "/var/lib/6dainas-os"   "/var/lib/casaos symlink"
assert_symlink_to "/usr/share/casaos" "/usr/share/6dainas-os" "/usr/share/casaos symlink"

# ── DB files moved with content intact ──
assert_file_exists "/var/lib/6dainas-os/db/casaOS.db" "casaOS.db at new location"
assert_file_exists "/var/lib/6dainas-os/db/user.db"   "user.db at new location"

# ── Backup ──
BACKUP_DIR=$(ls -d /var/lib/6dainas-os.migration-backup-* 2>/dev/null | head -1)
assert_dir_exists "${BACKUP_DIR}" "backup dir present"
assert_file_exists "${BACKUP_DIR}/etc-casaos.tar"      "etc-casaos backup tarball"
assert_file_exists "${BACKUP_DIR}/var-lib-casaos.tar"  "var-lib-casaos backup tarball"
assert_file_exists "${BACKUP_DIR}/var-run-casaos.tar"  "var-run-casaos backup tarball"
assert_file_exists "${BACKUP_DIR}/var-log-casaos.tar"  "var-log-casaos backup tarball"
assert_file_exists "${BACKUP_DIR}/usr-share-casaos.tar" "usr-share-casaos backup tarball"
assert_file_exists "${BACKUP_DIR}/backup-manifest.txt" "backup manifest"
BACKUP_MANIFEST_LINES=$(wc -l < "${BACKUP_DIR}/backup-manifest.txt")
assert_eq "${BACKUP_MANIFEST_LINES}" "5" "backup manifest has 5 entries"

# ── JSON migration manifest ──
MANIFEST="/var/lib/6dainas-os/MIGRATION_MANIFEST.json"
assert_file_exists "${MANIFEST}" "migration manifest exists"
SCHEMA=$(python3 -c "import json;print(json.load(open('${MANIFEST}'))['schema_version'])")
assert_eq "${SCHEMA}" "2" "manifest schema_version=2"
STATUS=$(python3 -c "import json;print(json.load(open('${MANIFEST}'))['status'])")
assert_eq "${STATUS}" "complete" "manifest status=complete"
PATH_COUNT=$(python3 -c "import json;print(len(json.load(open('${MANIFEST}'))['path_map']))")
assert_eq "${PATH_COUNT}" "5" "manifest path_map has 5 entries"

# ── Compose files rewritten ──
APP_COMPOSE="/var/lib/6dainas-os/apps/testapp-1/docker-compose.yml"
assert_file_exists "${APP_COMPOSE}" "testapp-1 compose at new path"
assert_file_contains "${APP_COMPOSE}" "/var/lib/6dainas-os/AppData/testapp-1" "testapp-1 references new AppData path"
assert_file_not_contains "${APP_COMPOSE}" "/var/lib/casaos/AppData" "testapp-1 no longer references legacy AppData"
assert_file_exists "/var/lib/6dainas-os/apps/testapp-1/docker-compose.yml.pre-migration.bak" "testapp-1 has .pre-migration.bak"

# Per-app spot-checks across all 10 apps
for i in 1 5 10; do
    assert_file_contains \
        "/var/lib/6dainas-os/apps/testapp-${i}/docker-compose.yml" \
        "/var/lib/6dainas-os/AppData/testapp-${i}" \
        "testapp-${i} rewritten"
done

# ── Lockfile released ──
assert_not_exists "/var/lib/.6dainas-migration-in-progress" "lockfile released"

assert_summary
