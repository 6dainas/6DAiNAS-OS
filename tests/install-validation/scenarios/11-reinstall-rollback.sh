#!/usr/bin/env bash
# Scenario 11 — running install.sh over an installed 6DAiNAS-OS (#27).
#
# A reinstall or upgrade stops every service and overwrites the release.
# When it fails, the installer must put the previous release, its live
# configuration and databases back and restart what ran before. When it is
# killed part-way, the next install.sh or update.sh must undo it first.
#
#   1. a clean reinstall succeeds and leaves no transaction behind
#   2. a failing setup script: old binary, config and manifest come back,
#      files the scripts created are removed, services run again
#   3. a service that does not come up: same, and services run again
#   4. install killed with SIGKILL mid-install: the next install.sh undoes it
#   5. the same, but update.sh is the next run (shared transaction format)
#   6. a disabled/masked unit keeps its policy after a rollback

set -uo pipefail

# shellcheck source=../../migration/lib/assert.sh
. /test/lib/assert.sh

printf "\n\033[1m═══ Scenario 11 — reinstall over an existing install ═══\033[0m\n"

SERVICES=(
    6dainas-gateway.service
    6dainas-message-bus.service
    6dainas-user-service.service
    6dainas-local-storage.service
    6dainas-app-management.service
    6dainas.service
)
TXN_ROOT=/var/lib/6dainas-update/transactions
CREATED_FILES=(
    /etc/6dainas-os/test-reinstall-migration.conf
    /var/lib/6dainas-os/db/test-reinstall-migration.sqlite
    /etc/6dainas-os/test-reinstall-setup.conf
    /var/lib/6dainas-os/db/test-reinstall-setup.sqlite
)
export INSTALL_SERVICE_SETTLE_SECONDS=0
export UPDATE_SERVICE_SETTLE_SECONDS=0

file_hash() { sha256sum "$1" | awk '{print $1}'; }

assert_all_services_active() {
    local unit
    for unit in "${SERVICES[@]}"; do
        if systemctl is-active "${unit}" >/dev/null 2>&1; then
            _pass "$1: ${unit} is active"
        else
            _fail "$1: ${unit} is not active"
        fi
    done
}

assert_no_transactions() {
    local left=""
    [[ -d "${TXN_ROOT}" ]] && left=$(find "${TXN_ROOT}" -mindepth 1 -maxdepth 1 -name 'txn-*' -print -quit)
    if [[ -z "${left}" ]]; then _pass "$1"; else _fail "$1 (left ${left})"; fi
}

assert_created_files_absent() {
    local path
    for path in "${CREATED_FILES[@]}"; do
        assert_not_exists "${path}" "$1: ${path} removed"
    done
}

# A copy of /build whose scripts change live files, plus one extra script
# (setup/script.d/99-test.sh) given as $1.
TEST_BUILD=""
make_test_build() { # <body of the extra setup script>
    [[ -n "${TEST_BUILD}" && -d "${TEST_BUILD}" ]] && rm -rf "${TEST_BUILD}"
    TEST_BUILD=$(mktemp -d /tmp/6dainas-reinstall-build.XXXXXXXX)
    ln -s /build/sysroot "${TEST_BUILD}/sysroot"
    cp -a /build/scripts "${TEST_BUILD}/scripts"
    cat > "${TEST_BUILD}/scripts/migration/script.d/99-test.sh" <<'SCRIPT'
#!/usr/bin/env bash
set -e
printf 'migration-created\n' > /etc/6dainas-os/test-reinstall-migration.conf
printf 'migration-db\n' > /var/lib/6dainas-os/db/test-reinstall-migration.sqlite
printf 'install-overwrote-config\n' >> /etc/6dainas-os/casaos.conf
SCRIPT
    {
        printf '#!/usr/bin/env bash\nset -e\n'
        printf "printf 'setup-created\\\\n' > /etc/6dainas-os/test-reinstall-setup.conf\n"
        printf "printf 'setup-db\\\\n' > /var/lib/6dainas-os/db/test-reinstall-setup.sqlite\n"
        printf '%s\n' "$1"
    } > "${TEST_BUILD}/scripts/setup/script.d/99-test.sh"
    chmod 0755 "${TEST_BUILD}/scripts/migration/script.d/99-test.sh" \
        "${TEST_BUILD}/scripts/setup/script.d/99-test.sh"
}

# Makes the installed release distinguishable from /build: a marker appended
# to the gateway binary and the manifest, and a known live config.
OLD_GATEWAY_HASH=""
OLD_MANIFEST_HASH=""
OLD_CONF_HASH=""
OLD_DB_HASH=""
mark_installed_release() {
    printf '\nold-release-gateway-marker\n' >> /usr/bin/6dainas-gateway
    printf 'var/lib/6dainas-os/www/old-release-manifest-marker\n' >> /var/lib/6dainas-os/manifest
    printf '\nold-release-config-marker=true\n' >> /etc/6dainas-os/casaos.conf
    mkdir -p /var/lib/6dainas-os/db
    printf 'old-release-db\n' > /var/lib/6dainas-os/db/test-existing.db
    OLD_GATEWAY_HASH=$(file_hash /usr/bin/6dainas-gateway)
    OLD_MANIFEST_HASH=$(file_hash /var/lib/6dainas-os/manifest)
    OLD_CONF_HASH=$(file_hash /etc/6dainas-os/casaos.conf)
    OLD_DB_HASH=$(file_hash /var/lib/6dainas-os/db/test-existing.db)
}

assert_old_release_restored() { # <label>
    assert_eq "$(file_hash /usr/bin/6dainas-gateway)" "${OLD_GATEWAY_HASH}" \
        "$1: old gateway binary restored byte-for-byte"
    assert_eq "$(file_hash /var/lib/6dainas-os/manifest)" "${OLD_MANIFEST_HASH}" \
        "$1: old manifest restored"
    assert_eq "$(file_hash /etc/6dainas-os/casaos.conf)" "${OLD_CONF_HASH}" \
        "$1: live config restored"
    assert_eq "$(file_hash /var/lib/6dainas-os/db/test-existing.db)" "${OLD_DB_HASH}" \
        "$1: database restored"
    assert_created_files_absent "$1"
}

# The killed installer's last child may still hold the lock for a moment.
wait_for_lock() {
    flock -w 10 /run/lock/6dainas-update.lock true
}

reset_mocks() {
    rm -f /tmp/mock-systemctl-failure-state /tmp/mock-systemctl-log
}

# ── Baseline: first install, then a clean reinstall ─────────────────────────
reset_mocks
bash /test/installer/install.sh -p /build > /tmp/install-first.log 2>&1
assert_exit_code "$?" 0 "first install exits 0"
assert_no_transactions "a first install creates no transaction"

printf "\n  1. clean reinstall...\n"
reset_mocks
bash /test/installer/install.sh -p /build > /tmp/install-again.log 2>&1
assert_exit_code "$?" 0 "reinstall exits 0"
assert_file_contains /tmp/install-again.log 'Saving the installed release' \
    "reinstall saves the installed release first"
assert_no_transactions "a successful reinstall removes its transaction"
assert_eq "$(file_hash /usr/bin/6dainas-gateway)" "$(file_hash /build/sysroot/usr/bin/6dainas-gateway)" \
    "reinstall installs the release gateway"
assert_all_services_active "after reinstall"

# ── 2. A setup script fails after the payload was copied ───────────────────
printf "\n  2. setup script failure...\n"
mark_installed_release
make_test_build 'exit 7'
reset_mocks
bash /test/installer/install.sh -p "${TEST_BUILD}" > /tmp/install-setup-fail.log 2>&1
assert_exit_code "$?" 1 "setup failure makes install.sh exit 1"
assert_file_contains /tmp/install-setup-fail.log 'previous 6DAiNAS-OS was restored' \
    "setup failure reports the restore"
assert_old_release_restored "setup failure"
assert_all_services_active "after setup-failure rollback"
assert_no_transactions "setup-failure rollback removes its transaction"

# ── 3. A service does not come up ───────────────────────────────────────────
printf "\n  3. service start failure...\n"
make_test_build ':'
reset_mocks
MOCK_SYSTEMCTL_FAIL_START_ONCE=6dainas-user-service.service \
    bash /test/installer/install.sh -p "${TEST_BUILD}" > /tmp/install-start-fail.log 2>&1
assert_exit_code "$?" 1 "start failure makes install.sh exit 1"
assert_file_contains /tmp/mock-systemctl-log '^start 6dainas-user-service.service failed$' \
    "mock injected the start failure"
assert_file_contains /tmp/mock-systemctl-log '^start 6dainas-user-service.service ok$' \
    "rollback started the service again"
assert_old_release_restored "start failure"
assert_all_services_active "after start-failure rollback"
assert_no_transactions "start-failure rollback removes its transaction"

# ── 4. Killed mid-install; the next install.sh undoes it ───────────────────
printf "\n  4. install killed mid-way, next install.sh recovers...\n"
make_test_build 'kill -9 "${PPID}"; exit 0'
reset_mocks
bash /test/installer/install.sh -p "${TEST_BUILD}" > /tmp/install-killed.log 2>&1
KILLED_EC=$?
assert_exit_code "${KILLED_EC}" 137 "installer was killed"
wait_for_lock
assert_file_exists /etc/6dainas-os/test-reinstall-setup.conf \
    "the killed install left its changes behind"
STALE=$(find "${TXN_ROOT}" -mindepth 1 -maxdepth 1 -name 'txn-*' -print -quit 2>/dev/null)
assert_eq "$(cat "${STALE}/phase" 2>/dev/null)" MUTATING "the killed install left a MUTATING transaction"
reset_mocks
bash /test/installer/install.sh -p /build > /tmp/install-recover.log 2>&1
assert_exit_code "$?" 0 "the next install exits 0"
assert_file_contains /tmp/install-recover.log 'Undoing an interrupted install or update' \
    "the next install undoes the killed one first"
assert_created_files_absent "after recovery"
assert_file_not_contains /etc/6dainas-os/casaos.conf 'install-overwrote-config' \
    "recovery restored the live config"
assert_eq "$(file_hash /usr/bin/6dainas-gateway)" "$(file_hash /build/sysroot/usr/bin/6dainas-gateway)" \
    "the next install then installs the release"
assert_all_services_active "after recovery and reinstall"
assert_no_transactions "recovery and reinstall leave no transaction"

# ── 5. Killed mid-install; update.sh is the next run ───────────────────────
printf "\n  5. install killed mid-way, update.sh recovers...\n"
mark_installed_release
make_test_build 'kill -9 "${PPID}"; exit 0'
reset_mocks
bash /test/installer/install.sh -p "${TEST_BUILD}" > /tmp/install-killed-2.log 2>&1
assert_exit_code "$?" 137 "installer was killed again"
wait_for_lock
reset_mocks
bash /test/installer/update.sh -p /build > /tmp/update-recover.log 2>&1
assert_exit_code "$?" 0 "update.sh exits 0"
assert_file_contains /tmp/update-recover.log 'Interrupted update recovered' \
    "update.sh undoes the killed install first"
assert_created_files_absent "after update.sh recovery"
assert_file_not_contains /etc/6dainas-os/casaos.conf 'install-overwrote-config' \
    "update.sh recovery restored the live config"
assert_all_services_active "after update.sh recovery"
assert_no_transactions "update.sh recovery leaves no transaction"

# ── 6. Unit policy survives a rollback ──────────────────────────────────────
printf "\n  6. disabled and masked units keep their policy...\n"
systemctl disable 6dainas-gateway.service
systemctl mask --now 6dainas-local-storage.service
mark_installed_release
make_test_build 'exit 7'
reset_mocks
bash /test/installer/install.sh -p "${TEST_BUILD}" > /tmp/install-policy.log 2>&1
assert_exit_code "$?" 1 "policy case install exits 1"
assert_eq "$(systemctl is-enabled 6dainas-gateway.service)" disabled \
    "gateway stays disabled at boot"
assert_eq "$(systemctl is-enabled 6dainas-local-storage.service)" masked \
    "local-storage stays masked"
if systemctl is-active 6dainas-gateway.service >/dev/null 2>&1; then
    _pass "the running (but disabled) gateway runs again"
else
    _fail "the running (but disabled) gateway was not restarted"
fi
if systemctl is-active 6dainas-local-storage.service >/dev/null 2>&1; then
    _fail "the masked local-storage was started"
else
    _pass "the masked local-storage stays stopped"
fi
assert_old_release_restored "policy case"
assert_no_transactions "policy case removes its transaction"

[[ -n "${TEST_BUILD}" && -d "${TEST_BUILD}" ]] && rm -rf "${TEST_BUILD}"
assert_summary
