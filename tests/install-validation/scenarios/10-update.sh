#!/usr/bin/env bash

set -uo pipefail

# shellcheck source=../../migration/lib/assert.sh
. /test/lib/assert.sh
# shellcheck source=../lib/security-release-assertions.sh
. /test/lib/security-release-assertions.sh
# shellcheck source=../lib/ai-release-assertions.sh
. /test/lib/ai-release-assertions.sh

printf "\n\033[1m═══ Scenario 10 — in-place update payload ═══\033[0m\n"

UPDATE_SERVICES=(
    6dainas-gateway.service
    6dainas-message-bus.service
    6dainas-user-service.service
    6dainas-local-storage.service
    6dainas-app-management.service
    6dainas.service
)
DISABLED_REQUIRED_SERVICE=6dainas-gateway.service
MASKED_REQUIRED_SERVICE=6dainas-local-storage.service
RCLONE_SERVICE=rclone.service
RCLONE_EXECUTABLE=""
RCLONE_UNIT_FILE=/usr/lib/systemd/system/rclone.service
RCLONE_EXPECTED_HASH=""
RCLONE_EXPECTED_UNIT_HASH=""
RCLONE_EXPECTED_ACTIVE=active
RCLONE_EXPECTED_UNIT_FILE_STATE=disabled
UPDATE_TRANSACTION_ROOT=/var/lib/6dainas-update/transactions
UPDATE_TEST_BUILD=""
MOCK_SECURITY_PROVISIONER_LOG=/tmp/mock-security-provisioner.log
MOCK_SECURITY_PROVISIONER_FAIL=/tmp/mock-security-provisioner-fail
MOCK_SECURITY_SENSOR_STATE=/var/lib/6dainas-os/security/mock-sensor-state
MOCK_AI_PROVISIONER_LOG=/tmp/mock-ai-provisioner.log
MOCK_AI_PROVISIONER_FAIL=/tmp/mock-ai-provisioner-fail
ROLLBACK_MUTATION_BUILD=""
ROLLBACK_CREATED_FILES=(
    /etc/6dainas-os/test-update-migration-created.conf
    /var/lib/6dainas-os/db/test-update-migration.sqlite
    /var/lib/6dainas-os/db/test-update-migration.sqlite-wal
    /var/lib/6dainas-os/db/test-update-migration.sqlite-shm
    /etc/6dainas-os/test-update-setup-created.conf
    /var/lib/6dainas-os/db/test-update-setup.sqlite
    /var/lib/6dainas-os/db/test-update-setup.sqlite-wal
    /var/lib/6dainas-os/db/test-update-setup.sqlite-shm
)

prepare_update_test_build() {
    local mock_implementation provisioner provisioner_copy

    UPDATE_TEST_BUILD=$(mktemp -d /tmp/6dainas-update-security-build.XXXXXXXX)
    mock_implementation="${UPDATE_TEST_BUILD}.provisioner"
    provisioner="${UPDATE_TEST_BUILD}/sysroot/usr/share/6dainas-os/security/provision-security.sh"
    cat > "${mock_implementation}" <<'SCRIPT'
#!/usr/bin/env bash
set -u

log=/tmp/mock-security-provisioner.log
failure=/tmp/mock-security-provisioner-fail
state=/var/lib/6dainas-os/security/mock-sensor-state
health=missing
manifest=uncommitted
transaction=open
lock=released

grep -q '^gateway-health success$' /tmp/mock-curl-log 2>/dev/null && health=passed
grep -qx 'usr/share/6dainas-os/security/provision-security.sh' \
    /var/lib/6dainas-os/manifest 2>/dev/null && manifest=committed
if ! find /var/lib/6dainas-update/transactions -mindepth 1 -maxdepth 1 \
    -type d -name 'txn-*' -print -quit 2>/dev/null | grep -q .; then
    transaction=closed
fi
exec 8>/run/lock/6dainas-update.lock
if ! flock --nonblock 8; then
    lock=held
fi
exec 8>&-

printf 'call health=%s manifest=%s transaction=%s lock=%s\n' \
    "$health" "$manifest" "$transaction" "$lock" >> "$log"

if [[ -f "$failure" ]]; then
    exit 42
fi
mkdir -p "${state%/*}"
printf 'provisioned\n' > "$state"
SCRIPT
    chmod 0755 "${mock_implementation}"
    prepare_mocked_security_install_build /build "${UPDATE_TEST_BUILD}" \
        "${mock_implementation}"
    replace_ai_implementation_in_build "${UPDATE_TEST_BUILD}" \
        /test/lib/mock-ai-provisioner.sh
    rm -f -- "${mock_implementation}"
    # The shared fixture uses hard links for speed. Give the wrapper its own
    # inode so negative-mode tests cannot chmod the read-only source build.
    provisioner_copy="${provisioner}.fixture.$$"
    install -m755 -- "${provisioner}" "${provisioner_copy}"
    mv -T -- "${provisioner_copy}" "${provisioner}"
    [[ -x "${provisioner}" ]] || {
        printf 'Update fixture lost the stable security provisioner.\n' >&2
        return 1
    }
}

reset_security_provisioner_fixture() {
    rm -f "${MOCK_SECURITY_PROVISIONER_LOG}" "${MOCK_SECURITY_PROVISIONER_FAIL}"
}

reset_ai_provisioner_fixture() {
    rm -f "${MOCK_AI_PROVISIONER_LOG}" "${MOCK_AI_PROVISIONER_FAIL}"
}

assert_security_provisioner_called_once_after_commit() {
    local label_prefix="$1" calls

    calls=$(grep -c '^call ' "${MOCK_SECURITY_PROVISIONER_LOG}" 2>/dev/null || true)
    assert_eq "${calls}" 1 "${label_prefix}: provisioner is invoked exactly once"
    assert_file_contains "${MOCK_SECURITY_PROVISIONER_LOG}" \
        '^call health=passed manifest=committed transaction=closed lock=held$' \
        "${label_prefix}: invocation follows health and commit while holding the update lock"
}

assert_ai_provisioner_called_once_after_commit() {
    local label_prefix="$1" calls

    calls=$(grep -c '^call mode=update ' "${MOCK_AI_PROVISIONER_LOG}" 2>/dev/null || true)
    assert_eq "${calls}" 1 "${label_prefix}: AI provisioner is invoked exactly once"
    assert_file_contains "${MOCK_AI_PROVISIONER_LOG}" \
        '^call mode=update health=passed manifest=committed transaction=closed lock=held$' \
        "${label_prefix}: AI invocation follows health and commit while holding the update lock"
}

assert_update_security_preflight_rejected() {
    local label="$1" output="$2" expected_pattern="$3"
    local gateway_hash manifest_hash update_status

    gateway_hash=$(sha256sum /usr/bin/6dainas-gateway | awk '{print $1}')
    manifest_hash=$(sha256sum /var/lib/6dainas-os/manifest | awk '{print $1}')
    reset_failure_injection
    reset_security_provisioner_fixture
    reset_ai_provisioner_fixture
    : > /tmp/mock-systemctl-log
    bash /test/installer/update.sh -p "${UPDATE_TEST_BUILD}" > "${output}" 2>&1
    update_status=$?

    assert_exit_code "${update_status}" 1 "${label} fails release preflight"
    assert_file_contains "${output}" "${expected_pattern}" \
        "${label} reports the explicit provisioner preflight failure"
    assert_file_sha256 /usr/bin/6dainas-gateway "${gateway_hash}" \
        "${label} does not mutate the gateway"
    assert_file_sha256 /var/lib/6dainas-os/manifest "${manifest_hash}" \
        "${label} does not mutate the manifest"
    assert_file_not_contains /tmp/mock-systemctl-log \
        '^(stop|start|restart|enable|disable|mask|unmask) ' \
        "${label} does not mutate service state"
    assert_not_exists "${MOCK_SECURITY_PROVISIONER_LOG}" \
        "${label} never invokes the installed provisioner"
    assert_not_exists "${MOCK_AI_PROVISIONER_LOG}" \
        "${label} never invokes the installed AI provisioner"
    assert_no_update_transactions "${label} creates no release transaction"
}

reset_failure_injection() {
    rm -f /tmp/mock-systemctl-failure-state /tmp/mock-systemctl-log \
        /tmp/mock-curl-gateway-health-failures /tmp/mock-curl-log
}

activate_all_update_services() {
    systemctl start "${UPDATE_SERVICES[@]}"
}

assert_unit_state() {
    local unit="$1"
    local expected="$2"
    local actual=inactive

    if systemctl is-active "${unit}" >/dev/null 2>&1; then
        actual=active
    fi
    assert_eq "${actual}" "${expected}" "${unit} is ${expected}"
}

assert_unit_file_state() {
    local unit="$1"
    local expected="$2"
    local actual

    actual=$(systemctl is-enabled "${unit}" 2>/dev/null)
    assert_eq "${actual}" "${expected}" "${unit} unit-file state is ${expected}"
}

assert_file_sha256() {
    local path="$1"
    local expected="$2"
    local label="$3"
    local actual

    if [[ ! -f "${path}" ]]; then
        _fail "${label} (file missing: ${path})"
        return
    fi
    actual=$(sha256sum "${path}" | awk '{print $1}')
    assert_eq "${actual}" "${expected}" "${label}"
}

prepare_rclone_invariants() {
    RCLONE_EXECUTABLE=$(command -v rclone)
    systemctl start "${RCLONE_SERVICE}"
    # Keep it running but disabled at boot so an updater that merely forces a
    # conventional enabled state is detected.
    systemctl disable "${RCLONE_SERVICE}"
    RCLONE_EXPECTED_HASH=$(sha256sum "${RCLONE_EXECUTABLE}" | awk '{print $1}')
    RCLONE_EXPECTED_UNIT_HASH=$(sha256sum "${RCLONE_UNIT_FILE}" | awk '{print $1}')
}

assert_rclone_unchanged() {
    assert_file_sha256 "${RCLONE_EXECUTABLE}" "${RCLONE_EXPECTED_HASH}" \
        "Rclone executable is byte-identical"
    assert_file_sha256 "${RCLONE_UNIT_FILE}" "${RCLONE_EXPECTED_UNIT_HASH}" \
        "Rclone service unit is byte-identical"
    assert_unit_state "${RCLONE_SERVICE}" "${RCLONE_EXPECTED_ACTIVE}"
    assert_unit_file_state "${RCLONE_SERVICE}" "${RCLONE_EXPECTED_UNIT_FILE_STATE}"
}

prepare_nondefault_unit_file_policy() {
    activate_all_update_services
    # Disabled does not imply stopped: keep this unit running to verify that
    # runtime and boot policy are captured/restored independently.
    systemctl disable "${DISABLED_REQUIRED_SERVICE}"
    systemctl mask --now "${MASKED_REQUIRED_SERVICE}"
}

assert_nondefault_unit_file_policy() {
    assert_unit_file_state "${DISABLED_REQUIRED_SERVICE}" disabled
    assert_unit_state "${DISABLED_REQUIRED_SERVICE}" active
    assert_unit_file_state "${MASKED_REQUIRED_SERVICE}" masked
    assert_unit_state "${MASKED_REQUIRED_SERVICE}" inactive
}

assert_all_update_services_active() {
    local unit
    for unit in "${UPDATE_SERVICES[@]}"; do
        assert_unit_state "${unit}" active
    done
}

assert_no_update_transactions() {
    local label="$1"
    local remaining=""

    if [[ -d "${UPDATE_TRANSACTION_ROOT}" ]]; then
        remaining=$(find "${UPDATE_TRANSACTION_ROOT}" -mindepth 1 -maxdepth 1 \
            -type d -name 'txn-*' -print -quit)
    fi
    if [[ -z "${remaining}" ]]; then
        _pass "${label}"
    else
        _fail "${label} (left behind ${remaining})"
    fi
}

create_initialized_stale_transaction() {
    local unit active state

    mkdir -p -m 0700 "${UPDATE_TRANSACTION_ROOT}"
    STALE_TRANSACTION_DIR=$(mktemp -d "${UPDATE_TRANSACTION_ROOT}/txn-test-XXXXXXXX")
    chmod 0700 "${STALE_TRANSACTION_DIR}"
    : > "${STALE_TRANSACTION_DIR}/service-state.tsv"
    for unit in "${UPDATE_SERVICES[@]}"; do
        active=0
        systemctl is-active "${unit}" >/dev/null 2>&1 && active=1
        state=$(systemctl is-enabled "${unit}" 2>/dev/null || true)
        printf '%s\t%s\t%s\n' "${unit}" "${active}" "${state}" \
            >> "${STALE_TRANSACTION_DIR}/service-state.tsv"
    done
    printf 'INITIALIZED\n' > "${STALE_TRANSACTION_DIR}/phase"
}

assert_rollback_created_files_absent() {
    local label_prefix="$1"
    local path

    for path in "${ROLLBACK_CREATED_FILES[@]}"; do
        assert_not_exists "${path}" "${label_prefix}: ${path}"
    done
}

prepare_rollback_mutation_build() {
    ROLLBACK_MUTATION_BUILD=$(mktemp -d /tmp/6dainas-update-rollback-build.XXXXXXXX)
    ln -s "${UPDATE_TEST_BUILD}/sysroot" "${ROLLBACK_MUTATION_BUILD}/sysroot"
    cp -a "${UPDATE_TEST_BUILD}/scripts" "${ROLLBACK_MUTATION_BUILD}/scripts"

    cat > "${ROLLBACK_MUTATION_BUILD}/scripts/migration/script.d/99-test-rollback-mutations.sh" <<'SCRIPT'
#!/usr/bin/env bash
set -e
mkdir -p /etc/6dainas-os /var/lib/6dainas-os/db
printf 'migration-created\n' > /etc/6dainas-os/test-update-migration-created.conf
printf 'migration-db\n' > /var/lib/6dainas-os/db/test-update-migration.sqlite
printf 'migration-wal\n' > /var/lib/6dainas-os/db/test-update-migration.sqlite-wal
printf 'migration-shm\n' > /var/lib/6dainas-os/db/test-update-migration.sqlite-shm
printf 'test fixture created migration live files\n'
SCRIPT

    cat > "${ROLLBACK_MUTATION_BUILD}/scripts/setup/script.d/99-test-rollback-mutations.sh" <<'SCRIPT'
#!/usr/bin/env bash
set -e
mkdir -p /etc/6dainas-os /var/lib/6dainas-os/db
printf 'setup-created\n' > /etc/6dainas-os/test-update-setup-created.conf
printf 'setup-db\n' > /var/lib/6dainas-os/db/test-update-setup.sqlite
printf 'setup-wal\n' > /var/lib/6dainas-os/db/test-update-setup.sqlite-wal
printf 'setup-shm\n' > /var/lib/6dainas-os/db/test-update-setup.sqlite-shm
printf 'test fixture created setup live files\n'
SCRIPT

    chmod 0755 \
        "${ROLLBACK_MUTATION_BUILD}/scripts/migration/script.d/99-test-rollback-mutations.sh" \
        "${ROLLBACK_MUTATION_BUILD}/scripts/setup/script.d/99-test-rollback-mutations.sh"
}

prepare_update_test_build
reset_ai_provisioner_fixture
bash /test/installer/install.sh -p "${UPDATE_TEST_BUILD}" >/tmp/install.log 2>&1
assert_exit_code "$?" 0 "baseline install exits 0"
assert_ai_provisioner_invoked_once install
assert_file_contains /var/lib/6dainas-os/ai/status.json \
    '"state":"ready"' "baseline install records local AI ready"
printf '\nupdate-preserved-marker=true\n' >> /etc/6dainas-os/casaos.conf
prepare_rclone_invariants

# An executable release provisioner is a fail-fast release invariant. Prove
# that this check runs before any service, manifest, or payload mutation.
printf "\n  testing security provisioner release preflight...\n"
SECURITY_WRAPPER="${UPDATE_TEST_BUILD}/sysroot/usr/share/6dainas-os/security/provision-security.sh"
SECURITY_IMPLEMENTATION="${UPDATE_TEST_BUILD}/sysroot/usr/share/6dainas-os/security/provision-security-sensors.sh"

chmod 0644 "${SECURITY_WRAPPER}"
assert_update_security_preflight_rejected \
    "non-executable stable security provisioner" \
    /tmp/update-security-preflight-wrapper.log \
    'security provisioner is missing, non-regular, or not executable \(/usr/share/6dainas-os/security/provision-security\.sh\)'
chmod 0755 "${SECURITY_WRAPPER}"

mv -- "${SECURITY_IMPLEMENTATION}" "${SECURITY_IMPLEMENTATION}.saved"
assert_update_security_preflight_rejected \
    "missing security provisioner implementation" \
    /tmp/update-security-preflight-implementation-missing.log \
    'security provisioner is missing, non-regular, or not executable \(/usr/share/6dainas-os/security/provision-security-sensors\.sh\)'
mv -- "${SECURITY_IMPLEMENTATION}.saved" "${SECURITY_IMPLEMENTATION}"

chmod 0644 "${SECURITY_IMPLEMENTATION}"
assert_update_security_preflight_rejected \
    "non-executable security provisioner implementation" \
    /tmp/update-security-preflight-implementation-mode.log \
    'security provisioner is missing, non-regular, or not executable \(/usr/share/6dainas-os/security/provision-security-sensors\.sh\)'
chmod 0755 "${SECURITY_IMPLEMENTATION}"

cp -p -- "${SECURITY_IMPLEMENTATION}" "${SECURITY_IMPLEMENTATION}.saved"
printf '#!/usr/bin/env bash\nif then\n' > "${SECURITY_IMPLEMENTATION}"
chmod 0755 "${SECURITY_IMPLEMENTATION}"
assert_update_security_preflight_rejected \
    "syntactically invalid security provisioner implementation" \
    /tmp/update-security-preflight-implementation-syntax.log \
    'security provisioner has invalid shell syntax \(/usr/share/6dainas-os/security/provision-security-sensors\.sh\)'
mv -f -- "${SECURITY_IMPLEMENTATION}.saved" "${SECURITY_IMPLEMENTATION}"

AI_IMPLEMENTATION="${UPDATE_TEST_BUILD}/sysroot/usr/share/6dainas-os/ai/provision-ollama-cpu.sh"
chmod 0644 "${AI_IMPLEMENTATION}"
assert_update_security_preflight_rejected \
    "non-executable AI provisioner implementation" \
    /tmp/update-ai-preflight-implementation-mode.log \
    'AI runtime file is missing, non-regular, or not executable \(/usr/share/6dainas-os/ai/provision-ollama-cpu\.sh\)'
chmod 0755 "${AI_IMPLEMENTATION}"

reset_failure_injection
reset_security_provisioner_fixture
reset_ai_provisioner_fixture
bash /test/installer/update.sh -p "${UPDATE_TEST_BUILD}" >/tmp/update.log 2>&1
assert_exit_code "$?" 0 "update.sh exits 0"
assert_security_provisioner_called_once_after_commit "successful update"
assert_ai_provisioner_called_once_after_commit "successful update"
assert_file_contains /tmp/update.log \
    '^- OK Cyber Attack Map security sensor provisioning completed$' \
    "successful security provisioning emits the stable completion marker"
assert_file_not_contains /tmp/update.log \
    'security provisioning pending|update partial success' \
    "successful security provisioning emits no partial-success warning"
assert_file_contains /etc/6dainas-os/casaos.conf 'update-preserved-marker=true' \
    "update preserves the administrator live config"
assert_file_exists /var/lib/6dainas-os/manifest "update installs an uninstall manifest"
assert_security_release_payload "/"
assert_ai_release_payload "/" /build/sysroot
assert_all_update_services_active
assert_rclone_unchanged
assert_no_update_transactions "successful update removes its transaction directory"

# Sensor provisioning owns a transaction separate from the now-committed OS.
# Inject a provisioner failure and prove the updater reports partial success,
# leaves the new healthy OS committed, and does not alter prior sensor state.
printf "\n  testing post-commit security provisioning partial success...\n"
printf 'previous-security-state\n' > "${MOCK_SECURITY_SENSOR_STATE}"
PARTIAL_SENSOR_HASH=$(sha256sum "${MOCK_SECURITY_SENSOR_STATE}" | awk '{print $1}')
printf '\npre-security-partial-old-gateway-marker\n' >> /usr/bin/6dainas-gateway
PARTIAL_RELEASE_GATEWAY_HASH=$(sha256sum \
    "${UPDATE_TEST_BUILD}/sysroot/usr/bin/6dainas-gateway" | awk '{print $1}')
# Exercise the legacy/fallback log path: the committed release must promote
# its temporary updater log before writing the post-commit warning.
if [[ -d /var/log/6dainas-os ]]; then
    find /var/log/6dainas-os -depth -delete
fi
reset_failure_injection
reset_security_provisioner_fixture
reset_ai_provisioner_fixture
: > "${MOCK_SECURITY_PROVISIONER_FAIL}"
bash /test/installer/update.sh -p "${UPDATE_TEST_BUILD}" \
    >/tmp/update-security-partial.log 2>&1
SECURITY_PARTIAL_EC=$?
assert_exit_code "${SECURITY_PARTIAL_EC}" 0 \
    "security provisioning failure preserves the successful OS update result"
assert_security_provisioner_called_once_after_commit "partial security update"
assert_ai_provisioner_called_once_after_commit "partial security update"
assert_file_sha256 /usr/bin/6dainas-gateway "${PARTIAL_RELEASE_GATEWAY_HASH}" \
    "security provisioning failure leaves the new OS payload committed"
assert_file_sha256 "${MOCK_SECURITY_SENSOR_STATE}" "${PARTIAL_SENSOR_HASH}" \
    "security provisioning failure preserves the previous sensor state"
assert_file_contains /tmp/update-security-partial.log \
    '^- NOTICE 6DAiNAS-OS update partial success: the OS is installed and healthy, but security sensor provisioning failed \(exit 42\)\.$' \
    "security provisioning failure reports a distinguishable partial success"
assert_file_contains /tmp/update-security-partial.log \
    'Retry command: sudo /usr/share/6dainas-os/security/provision-security\.sh$' \
    "security provisioning failure reports the exact retry command"
assert_file_contains /var/log/6dainas-os/upgrade.log \
    '^- NOTICE 6DAiNAS-OS update partial success:' \
    "security provisioning warning is durable"
assert_file_contains /var/log/6dainas-os/upgrade.log \
    'Retry command: sudo /usr/share/6dainas-os/security/provision-security\.sh$' \
    "durable warning preserves the exact retry command"
assert_file_not_contains /tmp/update-security-partial.log \
    '^- OK Cyber Attack Map security sensor provisioning completed$' \
    "failed security provisioning never claims sensor readiness"
assert_file_contains /tmp/update-security-partial.log \
    '^- OK 6DAiNAS-OS upgrade successfully \(feature provisioning pending\)$' \
    "partial result accurately marks the OS update successful with feature work pending"
assert_all_update_services_active
assert_rclone_unchanged
assert_no_update_transactions \
    "security provisioning partial success leaves no OS transaction"
reset_security_provisioner_fixture
reset_ai_provisioner_fixture

# A model/image/network failure is recoverable after the OS transaction has
# committed. Prove the updater preserves its successful result and leaves a
# machine-readable status plus exact retry command for the UI/operator.
printf "\n  testing post-commit local AI provisioning partial success...\n"
printf '\npre-ai-partial-old-gateway-marker\n' >> /usr/bin/6dainas-gateway
AI_PARTIAL_RELEASE_GATEWAY_HASH=$(sha256sum \
    "${UPDATE_TEST_BUILD}/sysroot/usr/bin/6dainas-gateway" | awk '{print $1}')
reset_failure_injection
reset_security_provisioner_fixture
reset_ai_provisioner_fixture
: > "${MOCK_AI_PROVISIONER_FAIL}"
bash /test/installer/update.sh -p "${UPDATE_TEST_BUILD}" \
    >/tmp/update-ai-partial.log 2>&1
AI_PARTIAL_EC=$?
assert_exit_code "${AI_PARTIAL_EC}" 0 \
    "local AI provisioning failure preserves the successful OS update result"
assert_security_provisioner_called_once_after_commit "partial local AI update"
assert_ai_provisioner_called_once_after_commit "partial local AI update"
assert_file_sha256 /usr/bin/6dainas-gateway "${AI_PARTIAL_RELEASE_GATEWAY_HASH}" \
    "local AI provisioning failure leaves the new OS payload committed"
assert_file_contains /var/lib/6dainas-os/ai/status.json \
    '"state":"model_missing"' \
    "local AI failure records a truthful model-missing state"
assert_file_contains /tmp/update-ai-partial.log \
    '^- NOTICE 6DAiNAS-OS update partial success: the OS is installed and healthy, but local AI provisioning is pending \(exit 43\)\.$' \
    "local AI failure reports distinguishable partial success"
assert_file_contains /tmp/update-ai-partial.log \
    'Copilot will report offline/model-missing\. Retry command: sudo 6dainas-ai-retry$' \
    "local AI failure reports its exact retry command"
assert_file_contains /tmp/update-ai-partial.log \
    '^- OK 6DAiNAS-OS upgrade successfully \(feature provisioning pending\)$' \
    "local AI partial result accurately marks feature provisioning pending"
assert_all_update_services_active
assert_rclone_unchanged
assert_no_update_transactions \
    "local AI provisioning partial success leaves no OS transaction"
reset_security_provisioner_fixture
reset_ai_provisioner_fixture

# Force the final, post-mutation HTTP gate to fail after both migration and
# setup fixtures have created live files. The ten failed probes match the
# updater's ten attempts against this explicitly configured single port; the
# recovery probe then succeeds so rollback can complete normally.
printf "\n  testing post-mutation HTTP health failure rollback...\n"
assert_rollback_created_files_absent "health rollback precondition"
prepare_rollback_mutation_build
sed -i 's/^[[:space:]]*port[[:space:]]*=.*/port=18080/' \
    /etc/6dainas-os/gateway.ini
assert_file_contains /etc/6dainas-os/gateway.ini '^port=18080$' \
    "health fixture uses one deterministic gateway port"
HEALTH_GATEWAY_CONFIG_HASH=$(sha256sum /etc/6dainas-os/gateway.ini | awk '{print $1}')
HEALTH_ROLLBACK_GATEWAY_MARKER=health-rollback-old-gateway-marker
printf '\n%s\n' "${HEALTH_ROLLBACK_GATEWAY_MARKER}" >> /usr/bin/6dainas-gateway
HEALTH_ROLLBACK_GATEWAY_HASH=$(sha256sum /usr/bin/6dainas-gateway | awk '{print $1}')
reset_failure_injection
printf '10\n' > /tmp/mock-curl-gateway-health-failures
bash /test/installer/update.sh -p "${ROLLBACK_MUTATION_BUILD}" \
    >/tmp/update-health-failure.log 2>&1
HEALTH_FAILURE_EC=$?
assert_exit_code "${HEALTH_FAILURE_EC}" 1 \
    "post-mutation gateway HTTP failure makes update.sh exit nonzero"
assert_file_contains /tmp/update-health-failure.log \
    'test fixture created migration live files' \
    "migration fixture ran before the health failure"
assert_file_contains /tmp/update-health-failure.log \
    'test fixture created setup live files' \
    "setup fixture ran before the health failure"
assert_file_contains /tmp/update-health-failure.log \
    'Gateway HTTP health check failed after the update' \
    "post-mutation gateway HTTP failure is reported"
HEALTH_FORCED_FAILURES=$(grep -c '^gateway-health forced-failure$' \
    /tmp/mock-curl-log 2>/dev/null || true)
assert_eq "${HEALTH_FORCED_FAILURES}" 10 \
    "health fixture rejects every post-mutation gateway probe"
assert_file_contains /tmp/mock-curl-log '^gateway-health success$' \
    "rollback gateway health probe succeeds"
assert_file_sha256 /usr/bin/6dainas-gateway "${HEALTH_ROLLBACK_GATEWAY_HASH}" \
    "HTTP failure rollback restores the old gateway binary byte-for-byte"
if grep -aFq "${HEALTH_ROLLBACK_GATEWAY_MARKER}" /usr/bin/6dainas-gateway; then
    _pass "HTTP failure rollback restores the old gateway content marker"
else
    _fail "HTTP failure rollback lost the old gateway content marker"
fi
assert_file_sha256 /etc/6dainas-os/gateway.ini "${HEALTH_GATEWAY_CONFIG_HASH}" \
    "HTTP failure rollback restores the live gateway config byte-for-byte"
assert_rollback_created_files_absent \
    "HTTP failure rollback removes newly created live file"
assert_all_update_services_active
assert_rclone_unchanged
assert_no_update_transactions \
    "HTTP failure rollback removes its transaction directory"
if [[ "${ROLLBACK_MUTATION_BUILD}" == /tmp/6dainas-update-rollback-build.* ]]; then
    rm -rf -- "${ROLLBACK_MUTATION_BUILD}"
fi

# The updater lock is acquired before dependency checks, service stops, or
# payload mutation. Hold it from this parent shell and prove a second updater
# cannot change either release state or service state.
printf "\n  testing update lock contention...\n"
LOCK_GATEWAY_HASH=$(sha256sum /usr/bin/6dainas-gateway | awk '{print $1}')
LOCK_UI_HASH=$(sha256sum /var/lib/6dainas-os/www/ui-v2/index.html | awk '{print $1}')
LOCK_MANIFEST_HASH=$(sha256sum /var/lib/6dainas-os/manifest | awk '{print $1}')
reset_failure_injection
: > /tmp/mock-systemctl-log
mkdir -p /run/lock
exec 8>/run/lock/6dainas-update.lock
flock --exclusive 8
bash /test/installer/update.sh -p "${UPDATE_TEST_BUILD}" 8>&- >/tmp/update-lock-contention.log 2>&1
LOCK_CONTENTION_EC=$?
flock --unlock 8
exec 8>&-
assert_exit_code "${LOCK_CONTENTION_EC}" 1 \
    "second updater exits nonzero while the global update lock is held"
assert_file_contains /tmp/update-lock-contention.log \
    'Another 6DAiNAS-OS update is already running' \
    "lock contention is reported"
assert_file_sha256 /usr/bin/6dainas-gateway "${LOCK_GATEWAY_HASH}" \
    "lock refusal does not mutate the gateway binary"
assert_file_sha256 /var/lib/6dainas-os/www/ui-v2/index.html "${LOCK_UI_HASH}" \
    "lock refusal does not mutate UI 2.0"
assert_file_sha256 /var/lib/6dainas-os/manifest "${LOCK_MANIFEST_HASH}" \
    "lock refusal does not mutate the release manifest"
assert_file_not_contains /tmp/mock-systemctl-log \
    '^(stop|start|restart|enable|disable|mask|unmask) ' \
    "lock refusal does not mutate service state"
assert_all_update_services_active
assert_rclone_unchanged
assert_no_update_transactions "lock refusal leaves no update transaction"

# Model a process death after the updater persisted its service-state snapshot
# and stopped one unit, but before it prepared or changed the release payload.
# The next unmodified updater invocation must recover that durable transaction
# before it begins a fresh update of its own.
printf "\n  testing next-invocation stale transaction recovery...\n"
activate_all_update_services
reset_failure_injection
create_initialized_stale_transaction
STALE_TRANSACTION_NAME=${STALE_TRANSACTION_DIR##*/}
systemctl stop 6dainas-message-bus.service
assert_unit_state 6dainas-message-bus.service inactive
reset_failure_injection
bash /test/installer/update.sh -p "${UPDATE_TEST_BUILD}" >/tmp/update-stale-recovery.log 2>&1
STALE_RECOVERY_EC=$?
assert_exit_code "${STALE_RECOVERY_EC}" 0 \
    "next updater invocation recovers an initialized stale transaction"
assert_file_contains /tmp/update-stale-recovery.log \
    "Recovering interrupted update transaction ${STALE_TRANSACTION_NAME} \\(INITIALIZED\\)" \
    "next invocation detects the durable stale transaction"
assert_file_contains /tmp/update-stale-recovery.log \
    'Interrupted update recovered.' \
    "next invocation reports successful stale recovery"
assert_file_contains /tmp/mock-systemctl-log \
    '^start 6dainas-message-bus.service ok$' \
    "stale recovery restores the service stopped before interruption"
assert_all_update_services_active
assert_rclone_unchanged
assert_no_update_transactions \
    "stale recovery and the following successful update remove all transactions"

# A stop failure after an earlier unit was stopped must fail the update and
# restore the exact pre-update active set. The mock failure is consumed once,
# allowing the EXIT recovery path to start the service successfully.
printf "\n  testing stop failure recovery...\n"
activate_all_update_services
reset_failure_injection
MOCK_SYSTEMCTL_FAIL_STOP_ONCE=6dainas-message-bus.service \
    bash /test/installer/update.sh -p "${UPDATE_TEST_BUILD}" >/tmp/update-stop-failure.log 2>&1
STOP_FAILURE_EC=$?
assert_exit_code "${STOP_FAILURE_EC}" 1 "stop failure makes update.sh exit nonzero"
assert_file_contains /tmp/update-stop-failure.log \
    'Failed to stop required service 6dainas-message-bus.service' \
    "stop failure is reported"
assert_file_contains /tmp/mock-systemctl-log \
    '^stop 6dainas-message-bus.service failed$' \
    "mock injected the requested stop failure"
assert_file_contains /tmp/mock-systemctl-log \
    '^start 6dainas-gateway.service ok$' \
    "EXIT recovery restarted the service stopped before the failure"
assert_all_update_services_active
assert_rclone_unchanged
assert_no_update_transactions "stop-failure rollback removes its transaction directory"

# A start failure happens after the payload has been replaced. It must still
# produce a nonzero updater result while the one-shot failure lets EXIT
# recovery restore every service that was active before the transaction.
printf "\n  testing start failure recovery...\n"
activate_all_update_services
reset_failure_injection
# Model an older installed payload. Appending to the ELF preserves its ability
# to answer migration version probes while giving rollback a byte-level marker.
ROLLBACK_GATEWAY_MARKER=rollback-old-gateway-marker
ROLLBACK_MANIFEST_MARKER=var/lib/6dainas-os/www/rollback-old-manifest-marker
printf '\n%s\n' "${ROLLBACK_GATEWAY_MARKER}" >> /usr/bin/6dainas-gateway
rm -f /var/lib/6dainas-os/www/ui-v2/index.html
printf '%s\n' "${ROLLBACK_MANIFEST_MARKER}" >> /var/lib/6dainas-os/manifest
ROLLBACK_GATEWAY_HASH=$(sha256sum /usr/bin/6dainas-gateway | awk '{print $1}')
ROLLBACK_MANIFEST_HASH=$(sha256sum /var/lib/6dainas-os/manifest | awk '{print $1}')
MOCK_SYSTEMCTL_FAIL_START_ONCE=6dainas-user-service.service \
    bash /test/installer/update.sh -p "${UPDATE_TEST_BUILD}" >/tmp/update-start-failure.log 2>&1
START_FAILURE_EC=$?
assert_exit_code "${START_FAILURE_EC}" 1 "start failure makes update.sh exit nonzero"
assert_file_contains /tmp/update-start-failure.log \
    'Failed to start required service 6dainas-user-service.service' \
    "start failure is reported"
assert_file_contains /tmp/mock-systemctl-log \
    '^start 6dainas-user-service.service failed$' \
    "mock injected the requested start failure"
assert_file_contains /tmp/mock-systemctl-log \
    '^start 6dainas-user-service.service ok$' \
    "EXIT recovery retried the failed service successfully"
assert_file_sha256 /usr/bin/6dainas-gateway "${ROLLBACK_GATEWAY_HASH}" \
    "failure rollback restores the old gateway binary byte-for-byte"
if grep -aFq "${ROLLBACK_GATEWAY_MARKER}" /usr/bin/6dainas-gateway; then
    _pass "failure rollback restores the old gateway content marker"
else
    _fail "failure rollback lost the old gateway content marker"
fi
assert_file_sha256 /var/lib/6dainas-os/manifest "${ROLLBACK_MANIFEST_HASH}" \
    "failure rollback restores the old manifest byte-for-byte"
assert_file_contains /var/lib/6dainas-os/manifest \
    "^${ROLLBACK_MANIFEST_MARKER}$" \
    "failure rollback restores the old manifest marker"
assert_not_exists /var/lib/6dainas-os/www/ui-v2/index.html \
    "failure rollback removes the new-only UI 2.0 entry"
assert_all_update_services_active
assert_rclone_unchanged
assert_no_update_transactions "payload rollback removes its transaction directory"

# The failed transaction deliberately restored an older/partial release. A
# clean update must now install the current release and atomically commit its
# manifest before subsequent update-policy cases run.
reset_failure_injection
bash /test/installer/update.sh -p "${UPDATE_TEST_BUILD}" >/tmp/update-after-rollback.log 2>&1
POST_ROLLBACK_UPDATE_EC=$?
assert_exit_code "${POST_ROLLBACK_UPDATE_EC}" 0 \
    "successful retry restores the current release after rollback"
RELEASE_GATEWAY_HASH=$(sha256sum "${UPDATE_TEST_BUILD}/sysroot/usr/bin/6dainas-gateway" | awk '{print $1}')
assert_file_sha256 /usr/bin/6dainas-gateway "${RELEASE_GATEWAY_HASH}" \
    "successful retry installs the release gateway binary"
assert_file_exists /var/lib/6dainas-os/www/ui-v2/index.html \
    "successful retry restores the UI 2.0 entry"
assert_file_not_contains /var/lib/6dainas-os/manifest \
    "^${ROLLBACK_MANIFEST_MARKER}$" \
    "successful retry removes the obsolete manifest marker"
assert_security_release_payload "/"
assert_all_update_services_active
assert_rclone_unchanged
assert_no_update_transactions "successful retry removes its transaction directory"

# Administrators may intentionally leave a required unit inactive while
# troubleshooting. A successful update must preserve that choice rather than
# silently activating the unit.
printf "\n  testing preservation of an intentionally inactive service...\n"
activate_all_update_services
systemctl stop 6dainas-local-storage.service
reset_failure_injection
assert_unit_state 6dainas-local-storage.service inactive
bash /test/installer/update.sh -p "${UPDATE_TEST_BUILD}" >/tmp/update-inactive-service.log 2>&1
INACTIVE_SERVICE_EC=$?
assert_exit_code "${INACTIVE_SERVICE_EC}" 0 \
    "update succeeds with an intentionally inactive required service"
assert_unit_state 6dainas-local-storage.service inactive
for unit in "${UPDATE_SERVICES[@]}"; do
    [[ "${unit}" == 6dainas-local-storage.service ]] && continue
    assert_unit_state "${unit}" active
done
assert_file_not_contains /tmp/mock-systemctl-log \
    '^(stop|start|restart) 6dainas-local-storage.service ' \
    "update does not change the intentionally inactive service"
assert_no_update_transactions \
    "inactive-service update removes its transaction directory"

# Unit-file policy is separate from runtime activity. Setup scripts enable
# required units while refreshing the payload, but the updater must restore an
# administrator's disabled/masked choices after both success and recovery.
printf "\n  testing disabled and masked unit-file policy preservation...\n"
prepare_nondefault_unit_file_policy
reset_failure_injection
assert_nondefault_unit_file_policy
assert_rclone_unchanged
bash /test/installer/update.sh -p "${UPDATE_TEST_BUILD}" >/tmp/update-unit-policy.log 2>&1
UNIT_POLICY_EC=$?
assert_exit_code "${UNIT_POLICY_EC}" 0 \
    "update succeeds with disabled and masked required services"
assert_nondefault_unit_file_policy
assert_no_update_transactions \
    "unit-policy update removes its transaction directory"

printf "\n  testing unit-file policy preservation during failure recovery...\n"
prepare_nondefault_unit_file_policy
reset_failure_injection
MOCK_SYSTEMCTL_FAIL_START_ONCE=6dainas-user-service.service \
    bash /test/installer/update.sh -p "${UPDATE_TEST_BUILD}" >/tmp/update-unit-policy-failure.log 2>&1
UNIT_POLICY_FAILURE_EC=$?
assert_exit_code "${UNIT_POLICY_FAILURE_EC}" 1 \
    "start failure makes the policy-preservation update exit nonzero"
assert_file_contains /tmp/update-unit-policy-failure.log \
    'Failed to start required service 6dainas-user-service.service' \
    "policy-preservation failure is reported"
assert_nondefault_unit_file_policy
for unit in "${UPDATE_SERVICES[@]}"; do
    [[ "${unit}" == "${MASKED_REQUIRED_SERVICE}" ]] && continue
    assert_unit_state "${unit}" active
done
assert_rclone_unchanged
assert_no_update_transactions \
    "unit-policy failure rollback removes its transaction directory"

if find /tmp -maxdepth 1 -name '6dainas-manifest-*' -print -quit | grep -q .; then
    _fail "update left a temporary manifest behind"
else
    _pass "update removes its temporary manifest"
fi

assert_summary
