#!/usr/bin/env bash
# Shared release-payload assertions for the Cyber Attack Map. The caller must
# source tests/migration/lib/assert.sh first so _pass/_fail are available.

set -u

_security_assert_literal() {
    local path="$1"
    local literal="$2"
    local label="$3"

    if [[ ! -f "${path}" ]]; then
        _fail "${label} (file missing: ${path})"
    elif grep -aFq -- "${literal}" "${path}"; then
        _pass "${label}"
    else
        _fail "${label}"
    fi
}

assert_security_provisioner_payload() {
    local prefix="${1%/}"
    local provisioner_dir="${prefix}/usr/share/6dainas-os/security"
    local provisioner

    for provisioner in provision-security.sh provision-security-sensors.sh; do
        assert_file_exists "${provisioner_dir}/${provisioner}" \
            "security provisioner ${provisioner} installed"
        if [[ -f "${provisioner_dir}/${provisioner}" && \
              ! -L "${provisioner_dir}/${provisioner}" && \
              -x "${provisioner_dir}/${provisioner}" ]]; then
            _pass "security provisioner ${provisioner} is a regular executable"
        else
            _fail "security provisioner ${provisioner} is not a regular executable"
        fi
        if bash -n "${provisioner_dir}/${provisioner}" 2>/dev/null; then
            _pass "security provisioner ${provisioner} has valid shell syntax"
        else
            _fail "security provisioner ${provisioner} has invalid shell syntax"
        fi
    done
    _security_assert_literal "${provisioner_dir}/provision-security.sh" \
        "provision-security-sensors.sh" \
        "stable security provisioner dispatches to the packaged implementation"
}

prepare_mocked_security_install_build() {
    local source_build="$1"
    local destination_build="$2"
    local mock_implementation="$3"
    local implementation_relative="sysroot/usr/share/6dainas-os/security/provision-security-sensors.sh"

    mkdir -p "${destination_build}"
    # /build is a bind mount in the container harness and may be on a different
    # filesystem from /tmp, so hard links are not portable here.
    cp -a "${source_build}/." "${destination_build}/"
    rm -f -- "${destination_build}/${implementation_relative}"
    install -m755 "${mock_implementation}" "${destination_build}/${implementation_relative}"
}

assert_security_provisioner_invoked_once() {
    local invocation_log="$1"
    local invocation_count=0

    if [[ -f "${invocation_log}" ]]; then
        invocation_count=$(grep -c '^invoked$' "${invocation_log}" || true)
    fi
    if [[ ${invocation_count} -eq 1 ]]; then
        _pass "security sensor provisioner invoked exactly once"
    else
        _fail "security sensor provisioner invocation count is ${invocation_count} (expected 1)"
    fi
}

assert_security_release_payload() {
    local prefix="${1%/}"
    local www_root="${prefix}/var/lib/6dainas-os/www"
    local ui_root="${www_root}/ui-v2"
    local ui_index="${ui_root}/index.html"
    local core_binary="${prefix}/usr/bin/6dainas"
    local config_sample="${prefix}/etc/6dainas-os/casaos.conf.sample"
    local module_url stylesheet_url module_file stylesheet_file version_output

    assert_file_exists "${ui_index}" "UI 2.0 entry document installed"
    _security_assert_literal "${ui_index}" "<title>6DAiNAS-OS UI 2.0</title>" \
        "UI 2.0 entry document identifies the production application"
    _security_assert_literal "${ui_index}" "<div id=\"app\"></div>" \
        "UI 2.0 entry document contains the application mount"

    module_url=$(grep -oE 'src="/ui-v2/assets/[^"?]+\.js"' "${ui_index}" 2>/dev/null | head -n 1 | cut -d '"' -f 2 || true)
    stylesheet_url=$(grep -oE 'href="/ui-v2/assets/[^"?]+\.css"' "${ui_index}" 2>/dev/null | head -n 1 | cut -d '"' -f 2 || true)
    module_file="${www_root}${module_url}"
    stylesheet_file="${www_root}${stylesheet_url}"

    if [[ -n "${module_url}" && -s "${module_file}" ]]; then
        _pass "UI 2.0 hashed JavaScript entry asset installed"
    else
        _fail "UI 2.0 hashed JavaScript entry asset missing or empty (${module_url:-no reference})"
    fi
    if [[ -n "${stylesheet_url}" && -s "${stylesheet_file}" ]]; then
        _pass "UI 2.0 hashed stylesheet entry asset installed"
    else
        _fail "UI 2.0 hashed stylesheet entry asset missing or empty (${stylesheet_url:-no reference})"
    fi

    if find "${ui_root}/assets" -maxdepth 1 -type f -name 'SecurityPage-*.js' -size +0c -print -quit 2>/dev/null | grep -q .; then
        _pass "Cyber Attack Map security-page chunk installed"
    else
        _fail "Cyber Attack Map security-page chunk missing from UI 2.0 payload"
    fi
    if grep -R -aFq --include='*.js' "/v1/security/attack-map" "${ui_root}/assets" 2>/dev/null; then
        _pass "UI 2.0 payload is wired to the Cyber Attack Map backend endpoint"
    else
        _fail "UI 2.0 payload does not reference /v1/security/attack-map"
    fi

    assert_file_exists "${core_binary}" "core API binary carrying security telemetry installed"
    if [[ -x "${core_binary}" ]]; then
        _pass "core API binary is executable"
    else
        _fail "core API binary is not executable"
    fi
    if version_output=$("${core_binary}" -v 2>&1); then
        _pass "core API binary initializes and reports its version"
    else
        _fail "core API binary cannot initialize: ${version_output%%$'\n'*}"
    fi
    _security_assert_literal "${core_binary}" "/v1/security" \
        "core API binary registers the security gateway prefix"
    _security_assert_literal "${core_binary}" "/attack-map" \
        "core API binary contains the Cyber Attack Map route"
    _security_assert_literal "${core_binary}" "Security telemetry is unavailable." \
        "core API binary contains the truthful unavailable contract"

    assert_file_contains "${prefix}/usr/lib/systemd/system/6dainas.service" "/usr/bin/6dainas" \
        "core service unit starts the packaged security-capable binary"
    assert_file_contains "${prefix}/usr/lib/systemd/system/6dainas.service" "/etc/6dainas-os/casaos.conf" \
        "core service unit loads the installed security configuration"

    assert_file_exists "${config_sample}" "core security configuration sample installed"
    for setting in \
        "[security]" \
        "Enabled = true" \
        "SuricataEVEPath = /var/log/suricata/eve.json" \
        "Fail2BanLogPath = /var/log/fail2ban.log" \
        "Fail2BanJournal = true" \
        "GeoPrecision = region" \
        "RetentionHours = 168" \
        "MaxObservations = 20000" \
        "MaxDatabaseBytes = 67108864" \
        "MaxIngestPerSensorMinute = 6000" \
        "QueryRequestsPerUserMinute = 120" \
        "MaxReadBytesPerPoll = 2097152" \
        "MaxLineBytes = 262144"; do
        _security_assert_literal "${config_sample}" "${setting}" \
            "security sample includes ${setting}"
    done

    assert_security_provisioner_payload "${prefix}"
}

assert_security_live_config() {
    local config_file="$1"

    _security_assert_literal "${config_file}" "[security]" \
        "fresh live configuration enables the security producer section"
    _security_assert_literal "${config_file}" "Enabled = true" \
        "fresh live configuration enables bounded security telemetry"
    _security_assert_literal "${config_file}" "RetentionHours = 168" \
        "fresh live configuration applies security retention"
    _security_assert_literal "${config_file}" "MaxDatabaseBytes = 67108864" \
        "fresh live configuration applies the security database cap"
}
