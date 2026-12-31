#!/usr/bin/env bash
# Shared release and invocation assertions for the managed 6D AI runtime. The
# caller must source tests/migration/lib/assert.sh first.

set -u

_ai_assert_literal() {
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

_ai_assert_copilot_setting() {
    local path="$1"
    local setting="$2"
    local label="$3"

    if [[ ! -f "${path}" ]]; then
        _fail "${label} (file missing: ${path})"
    elif awk -v expected="${setting}" '
        $0 == "[copilot]" { in_copilot=1; next }
        /^\[/ { in_copilot=0 }
        in_copilot && $0 == expected { found=1 }
        END { exit !found }
    ' "${path}"; then
        _pass "${label}"
    else
        _fail "${label}"
    fi
}

replace_ai_implementation_in_build() {
    local destination_build=$1
    local mock_implementation=$2
    local implementation_relative=sysroot/usr/share/6dainas-os/ai/provision-ollama-cpu.sh

    rm -f -- "${destination_build}/${implementation_relative}"
    install -m755 "${mock_implementation}" \
        "${destination_build}/${implementation_relative}"
}

assert_ai_provisioner_invoked_once() {
    local expected_mode=$1 count=0
    [[ ! -f /tmp/mock-ai-provisioner.log ]] \
        || count=$(grep -c "^call mode=${expected_mode} " /tmp/mock-ai-provisioner.log || true)
    assert_eq "${count}" 1 "AI provisioner invoked exactly once in ${expected_mode} mode"
}

# assert_ai_release_payload <installed prefix> [<unmodified release sysroot>]
# The scenarios replace provision-ollama-cpu.sh with a mock before installing,
# so its source contract is checked in the unmodified release payload.
assert_ai_release_payload() {
    local prefix=${1%/}
    local ai_root=${prefix}/usr/share/6dainas-os/ai
    local ai_impl_root=${2:-${prefix}}
    ai_impl_root=${ai_impl_root%/}/usr/share/6dainas-os/ai
    local file

    for file in provision-ollama.sh provision-ollama-cpu.sh run-ollama-cpu.sh; do
        assert_file_exists "${ai_root}/${file}" "AI runtime ${file} installed"
        if [[ -f ${ai_root}/${file} && ! -L ${ai_root}/${file} && -x ${ai_root}/${file} ]]; then
            _pass "AI runtime ${file} is a regular executable"
        else
            _fail "AI runtime ${file} is not a regular executable"
        fi
        if bash -n "${ai_root}/${file}" 2>/dev/null; then
            _pass "AI runtime ${file} has valid shell syntax"
        else
            _fail "AI runtime ${file} has invalid shell syntax"
        fi
    done
    assert_file_exists "${ai_root}/ollama-pins.env" "AI immutable pin file installed"
    _ai_assert_literal "${ai_root}/ollama-pins.env" \
        'SIXDAINAS_OLLAMA_IMAGE_VERSION="0.32.5"' \
        "AI runtime pins Ollama 0.32.5"
    _ai_assert_literal "${ai_root}/ollama-pins.env" \
        'SIXDAINAS_OLLAMA_MODEL="qwen3:0.6b"' \
        "AI runtime pins qwen3:0.6b"
    _ai_assert_literal "${ai_root}/ollama-pins.env" \
        'SIXDAINAS_OLLAMA_NETWORK="6dainas-ai-net"' \
        "AI runtime reserves its isolated network name"
    _ai_assert_literal "${ai_root}/run-ollama-cpu.sh" \
        '--publish "127.0.0.1:${SIXDAINAS_OLLAMA_HOST_PORT}:${SIXDAINAS_OLLAMA_CONTAINER_PORT}/tcp"' \
        "AI runtime publishes only on host loopback"
    _ai_assert_literal "${ai_root}/run-ollama-cpu.sh" '--cap-drop ALL' \
        "AI runtime drops every container capability"
    _ai_assert_literal "${ai_root}/run-ollama-cpu.sh" \
        '--network "${SIXDAINAS_OLLAMA_NETWORK}"' \
        "AI runtime joins only the managed bridge"
    _ai_assert_literal "${ai_impl_root}/provision-ollama-cpu.sh" \
        'com.docker.network.bridge.enable_icc=false' \
        "AI provisioner disables inter-container communication"
    _ai_assert_literal "${ai_impl_root}/provision-ollama-cpu.sh" \
        "'{{.HostConfig.NetworkMode}}'" \
        "AI boundary check validates exact Docker network mode"
    _ai_assert_literal "${ai_impl_root}/provision-ollama-cpu.sh" \
        'readonly phase_timeout_seconds=900' \
        "AI provisioning has a bounded whole-phase deadline"
    _ai_assert_literal "${ai_impl_root}/provision-ollama-cpu.sh" \
        'readonly image_pull_timeout_seconds=3600' \
        "AI runtime image download has its own bounded deadline"
    _ai_assert_literal "${ai_impl_root}/provision-ollama-cpu.sh" \
        'OLLAMA_MODEL_DIR=' \
        "AI runtime uses transactionally selected model generations"
    assert_file_not_contains "${ai_root}/run-ollama-cpu.sh" '--cpus 3.0' \
        "AI runtime CPU limit never exceeds the host CPU count"
    assert_file_not_contains "${ai_root}/run-ollama-cpu.sh" 'OLLAMA_LLM_LIBRARY' \
        "AI runtime retains optimized CPU runner selection"
    _ai_assert_literal "${ai_impl_root}/provision-ollama-cpu.sh" '\"num_gpu\":0' \
        "AI self-test explicitly disables GPU offload"
    _ai_assert_literal "${ai_impl_root}/provision-ollama-cpu.sh" '\"think\":false' \
        "AI self-test disables reasoning-only output"

    _ai_assert_literal "${prefix}/etc/6dainas-os/casaos.conf.sample" '[copilot]' \
        "core sample includes the Copilot section"
    _ai_assert_copilot_setting "${prefix}/etc/6dainas-os/casaos.conf.sample" 'Enabled = true' \
        "core sample enables Copilot"
    _ai_assert_literal "${prefix}/etc/6dainas-os/casaos.conf.sample" \
        'Endpoint = http://127.0.0.1:11435' \
        "core sample connects Copilot only to managed loopback Ollama"
    _ai_assert_literal "${prefix}/etc/6dainas-os/casaos.conf.sample" 'Model = qwen3:0.6b' \
        "core sample selects the provisioned compact model"

    assert_file_exists "${prefix}/usr/bin/6dainas-ai-retry" \
        "AI retry entrypoint installed"
    assert_file_exists "${prefix}/usr/bin/6dainas-uninstall" \
        "checksummed release uninstaller installed"
    if [[ -x "${prefix}/usr/bin/6dainas-uninstall" ]] \
        && bash -n "${prefix}/usr/bin/6dainas-uninstall" 2>/dev/null; then
        _pass "checksummed release uninstaller is executable and valid"
    else
        _fail "checksummed release uninstaller is not executable and valid"
    fi
    assert_file_exists "${prefix}/usr/lib/systemd/system/6dainas-ollama.service" \
        "managed Ollama systemd unit installed"
    assert_file_contains "${prefix}/usr/lib/systemd/system/6dainas-ollama.service" \
        '^NoNewPrivileges=yes$' "managed Ollama unit enables no-new-privileges"
    assert_file_contains "${prefix}/usr/lib/systemd/system/6dainas-ollama.service" \
        '^RestrictAddressFamilies=AF_UNIX$' \
        "managed Ollama supervisor can access only Docker's Unix socket"
    assert_file_contains "${prefix}/usr/lib/systemd/system/6dainas-ollama.service" \
        '^Wants=docker\.service network-online\.target$' \
        "managed Ollama retries independently across Docker restarts"
    assert_file_not_contains "${prefix}/usr/lib/systemd/system/6dainas-ollama.service" \
        '^Requires=docker\.service$' \
        "managed Ollama is not dependency-stopped with Docker"
    assert_file_contains "${prefix}/usr/lib/systemd/system/6dainas-ollama.service" \
        '^Restart=always$' "managed Ollama supervisor always retries"
}
