#!/usr/bin/env bash
# Scenario 08 — default app store and app-store config (#14).
#
# Verifies:
#   - a fresh install gets the project's catalog from the release as the
#     default store (/var/lib/6dainas-os/appstore/default) and no remote store
#     in app-management.conf
#   - update.sh leaves the user's app-store config byte-for-byte alone and
#     refreshes the default store from the release
#   - an update whose release ships no catalog keeps the current one

set -uo pipefail

# shellcheck source=../../migration/lib/assert.sh
. /test/lib/assert.sh

printf "\n\033[1m═══ Scenario 08 — default app store ═══\033[0m\n"

STORE=/var/lib/6dainas-os/appstore/default
CONF=/etc/6dainas-os/app-management.conf
shipped=$(find /build/sysroot/var/lib/6dainas-os/appstore/default.new/Apps -name 'docker-compose.y*ml' | wc -l)

bash /test/installer/install.sh -p /build > /tmp/install.log 2>&1
assert_exit_code $? 0 "install.sh exit 0"
assert_dir_exists "${STORE}/Apps" "default store installed"
assert_file_exists "${STORE}/category-list.json" "category list installed"
assert_not_exists "${STORE}.new" "default.new promoted, not left behind"
installed=$(find "${STORE}/Apps" -name 'docker-compose.y*ml' | wc -l)
assert_eq "${installed}" "${shipped}" "all ${shipped} catalog apps installed"
assert_eq "$([[ ${installed} -gt 100 ]] && echo yes || echo no)" "yes" "the project catalog (>100 apps) is the default store"
assert_eq "$(grep -cE '^[[:space:]]*appstore[[:space:]]*=' "${CONF}")" "0" "no remote app store configured"

# The user adds a store of their own; the shipped catalog went stale.
printf 'appstore = https://example.com/my-own-store/archive/main.zip\n' >> "${CONF}"
conf_before=$(sha256sum "${CONF}" | cut -d' ' -f1)
victim=$(find "${STORE}/Apps" -mindepth 1 -maxdepth 1 -type d | head -1)
rm -rf "${victim}"

printf "\n  update.sh -p /build\n"
(cd "$(mktemp -d)" && bash /test/installer/update.sh -p /build) > /tmp/update.log 2>&1
assert_exit_code $? 0 "update.sh exit 0"
assert_eq "$(sha256sum "${CONF}" | cut -d' ' -f1)" "${conf_before}" "app-management.conf unchanged by update.sh"
assert_file_contains "${CONF}" "my-own-store" "user's store still configured"
assert_file_not_contains "${CONF}" "IceWhaleTech|bigbeartechworld" "no upstream store written into the config"
assert_dir_exists "${victim}" "default store refreshed from the release"
assert_not_exists "${STORE}.old" "no backup of the old store left behind"

printf "\n  update.sh -p /build with a release that ships no catalog\n"
rm -rf /build/sysroot/var/lib/6dainas-os/appstore/default.new
(cd "$(mktemp -d)" && bash /test/installer/update.sh -p /build) > /tmp/update-nostore.log 2>&1
assert_exit_code $? 0 "update.sh exit 0"
assert_dir_exists "${STORE}/Apps" "current default store kept"
assert_eq "$(find "${STORE}/Apps" -name 'docker-compose.y*ml' | wc -l)" "${shipped}" "no apps lost"

assert_summary
