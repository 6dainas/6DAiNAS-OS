#!/usr/bin/env bash
# Scenario 04 — Fresh install validation for v0.6.0.
#
# Starts from a clean container, no /etc/casaos pre-existing. Runs
# install.sh -p /build (where /build is the assembled v0.6.0 release
# tree, mounted from /tmp/6dainas-build-v0.6.0/build on the host).
#
# Verifies:
#   - install.sh exits 0
#   - migration HOOK does NOT trigger (no legacy /etc/casaos to migrate)
#   - all expected paths land at /etc/6dainas-os, /var/lib/6dainas-os,
#     /var/run/6dainas-os, /var/log/6dainas-os, /usr/share/6dainas-os
#   - binaries at /usr/bin/6dainas-*
#   - systemd units at /usr/lib/systemd/system/6dainas-*.service
#   - sample configs deployed; live .conf files created by setup scripts
#   - UI assets at /var/lib/6dainas-os/www/
#   - shell helpers at /usr/share/6dainas-os/shell/
#   - cleanup scripts at /usr/share/6dainas-os/cleanup/
#
# Does NOT verify (out of scope for static-state harness):
#   - services actually starting (systemctl is mocked → no-op)
#   - HTTP reachability (no real binaries running)
#   - Docker apps installing
# Those are covered by the production EC2 upgrade test.

set -uo pipefail

# shellcheck source=../../migration/lib/assert.sh
. /test/lib/assert.sh
# shellcheck source=../lib/security-release-assertions.sh
. /test/lib/security-release-assertions.sh
# shellcheck source=../lib/ai-release-assertions.sh
. /test/lib/ai-release-assertions.sh

printf "\n\033[1m═══ Scenario 04 — fresh install on clean container ═══\033[0m\n"

# Pre-flight: build dir mounted?
if [[ ! -d /build ]]; then
    printf "\033[0;31mFAIL: /build not mounted. Run with: docker run -v /tmp/6dainas-build-v0.6.0/build:/build ...\033[0m\n" >&2
    exit 1
fi
printf "  build dir mounted: %s files, %s\n" "$(find /build -type f | wc -l)" "$(du -sh /build | cut -f1)"

# Exercise the packaged implementation itself with deterministic Docker,
# systemd, Ollama API, RAM, and storage mocks. Installer integration below
# swaps only the implementation so it can focus on phase ordering.
printf "\n  validating managed Ollama provisioner contract...\n"
rm -f /tmp/mock-ai-docker-image /tmp/mock-ai-docker-container \
    /tmp/mock-ai-docker-owner /tmp/mock-ai-docker.log \
    /tmp/mock-ai-docker-network /tmp/mock-ai-docker-network-owner \
    /tmp/mock-ai-model-installed /tmp/mock-ai-curl.log \
    /tmp/mock-systemctl-state /tmp/mock-systemctl-unit-file-state \
    /tmp/mock-systemctl-all-units /tmp/mock-systemctl-failure-state \
    /tmp/mock-systemctl-log
REAL_AI_STATE=/tmp/real-ai-provisioner-state
REAL_AI_LOCK=/tmp/real-ai-provisioner.lock
rm -rf -- "${REAL_AI_STATE}"
rm -f -- "${REAL_AI_LOCK}"
SIXDAINAS_AI_RUNTIME_TEST=1 \
SIXDAINAS_AI_PINS_FILE=/build/sysroot/usr/share/6dainas-os/ai/ollama-pins.env \
SIXDAINAS_AI_STATE_DIR="${REAL_AI_STATE}" \
SIXDAINAS_AI_LOCK_FILE="${REAL_AI_LOCK}" \
    bash /build/sysroot/usr/share/6dainas-os/ai/provision-ollama-cpu.sh \
        --mode install > /tmp/real-ai-install.log 2>&1
assert_exit_code "$?" 0 "real AI provisioner completes with healthy mocked dependencies"
assert_file_contains "${REAL_AI_STATE}/status.json" '"state": "ready"' \
    "real AI provisioner records ready state"
assert_file_contains /tmp/mock-ai-docker.log \
    '^image pull docker\.io/ollama/ollama:0\.32\.5@sha256:98c19ced6600f2924e80b92d701cd867d8f7ef0c4dde516c619484e31e47f103$' \
    "real AI provisioner pulls the exact amd64 image digest"
assert_file_contains /tmp/mock-ai-docker.log \
    '^network create --driver bridge --label io\.6dainas\.managed=true --label io\.6dainas\.component=ollama-cpu-network --opt com\.docker\.network\.bridge\.enable_icc=false 6dainas-ai-net$' \
    "real AI provisioner creates an ICC-disabled managed bridge"
assert_file_contains /tmp/mock-ai-curl.log \
    '^ai-model-pull .*"model":"qwen3:0\.6b"' \
    "real AI provisioner pulls the release model"
assert_file_contains /tmp/mock-ai-curl.log 'ai-chat .*"think":false' \
    "real AI provisioner disables thinking in its CPU validation"
assert_file_contains /tmp/mock-ai-curl.log 'ai-chat .*"num_gpu":0' \
    "real AI provisioner disables GPU offload in its validation"

SIXDAINAS_AI_RUNTIME_TEST=1 \
SIXDAINAS_AI_PINS_FILE=/build/sysroot/usr/share/6dainas-os/ai/ollama-pins.env \
SIXDAINAS_AI_STATE_DIR="${REAL_AI_STATE}" \
SIXDAINAS_AI_LOCK_FILE="${REAL_AI_LOCK}" \
    bash /build/sysroot/usr/share/6dainas-os/ai/provision-ollama-cpu.sh \
        --mode retry > /tmp/real-ai-retry.log 2>&1
assert_exit_code "$?" 0 "real AI provisioner is idempotent on retry"
AI_IMAGE_PULL_COUNT=$(grep -c '^image pull ' /tmp/mock-ai-docker.log || true)
AI_MODEL_PULL_COUNT=$(grep -c '^ai-model-pull ' /tmp/mock-ai-curl.log || true)
assert_eq "${AI_IMAGE_PULL_COUNT}" 1 "idempotent retry does not repull the pinned image"
assert_eq "${AI_MODEL_PULL_COUNT}" 1 "idempotent retry does not repull the verified model"

printf 'administrator\n' > /tmp/mock-ai-docker-owner
if SIXDAINAS_AI_RUNTIME_TEST=1 \
    SIXDAINAS_AI_PINS_FILE=/build/sysroot/usr/share/6dainas-os/ai/ollama-pins.env \
    SIXDAINAS_AI_STATE_DIR="${REAL_AI_STATE}" \
    SIXDAINAS_AI_LOCK_FILE="${REAL_AI_LOCK}" \
        bash /build/sysroot/usr/share/6dainas-os/ai/provision-ollama-cpu.sh \
            --mode retry > /tmp/real-ai-name-conflict.log 2>&1; then
    _fail "real AI provisioner accepted an administrator-owned name conflict"
else
    assert_exit_code "$?" 73 \
        "real AI provisioner refuses an administrator-owned container name"
fi
assert_file_contains "${REAL_AI_STATE}/status.json" '"state": "name_conflict"' \
    "container-name conflict remains truthful and retryable"
assert_file_not_contains /tmp/mock-ai-docker.log '^container (rm|stop) ' \
    "name-conflict handling never modifies the administrator container"

rm -f /tmp/mock-ai-docker-owner /tmp/mock-ai-docker-container
printf 'administrator\n' > /tmp/mock-ai-docker-network-owner
if SIXDAINAS_AI_RUNTIME_TEST=1 \
    SIXDAINAS_AI_PINS_FILE=/build/sysroot/usr/share/6dainas-os/ai/ollama-pins.env \
    SIXDAINAS_AI_STATE_DIR="${REAL_AI_STATE}" \
    SIXDAINAS_AI_LOCK_FILE="${REAL_AI_LOCK}" \
        bash /build/sysroot/usr/share/6dainas-os/ai/provision-ollama-cpu.sh \
            --mode retry > /tmp/real-ai-network-conflict.log 2>&1; then
    _fail "real AI provisioner accepted an administrator-owned network conflict"
else
    assert_exit_code "$?" 73 \
        "real AI provisioner refuses an administrator-owned network name"
fi
assert_file_contains "${REAL_AI_STATE}/status.json" '"state": "network_conflict"' \
    "network-name conflict remains truthful and retryable"
assert_file_not_contains /tmp/mock-ai-docker.log '^network rm ' \
    "network-conflict handling never modifies the administrator network"

rm -f /tmp/mock-ai-docker-owner /tmp/mock-ai-docker-container \
    /tmp/mock-ai-docker-network /tmp/mock-ai-docker-network-owner \
    /tmp/mock-systemctl-state /tmp/mock-systemctl-unit-file-state \
    /tmp/mock-systemctl-all-units /tmp/mock-systemctl-failure-state \
    /tmp/mock-systemctl-log

# Reject absent and non-executable stable provisioners before touching service
# or installation state. Minimal fixtures keep this check independent of the
# later full installation.
make_preflight_fixture() {
    local fixture="$1"
    mkdir -p \
        "${fixture}/sysroot/var/lib/6dainas-os/www/ui-v2" \
        "${fixture}/sysroot/usr/bin" \
        "${fixture}/sysroot/etc/6dainas-os" \
        "${fixture}/sysroot/usr/share/6dainas-os/security" \
        "${fixture}/sysroot/usr/share/6dainas-os/ai" \
        "${fixture}/sysroot/usr/lib/systemd/system"
    ln -s /build/sysroot/var/lib/6dainas-os/www/ui-v2/index.html \
        "${fixture}/sysroot/var/lib/6dainas-os/www/ui-v2/index.html"
    ln -s /build/sysroot/usr/bin/6dainas "${fixture}/sysroot/usr/bin/6dainas"
    ln -s /build/sysroot/etc/6dainas-os/casaos.conf.sample \
        "${fixture}/sysroot/etc/6dainas-os/casaos.conf.sample"
    install -m755 /build/sysroot/usr/share/6dainas-os/security/provision-security-sensors.sh \
        "${fixture}/sysroot/usr/share/6dainas-os/security/provision-security-sensors.sh"
    for ai_file in provision-ollama.sh provision-ollama-cpu.sh run-ollama-cpu.sh; do
        install -m755 "/build/sysroot/usr/share/6dainas-os/ai/${ai_file}" \
            "${fixture}/sysroot/usr/share/6dainas-os/ai/${ai_file}"
    done
    install -m644 /build/sysroot/usr/share/6dainas-os/ai/ollama-pins.env \
        "${fixture}/sysroot/usr/share/6dainas-os/ai/ollama-pins.env"
    install -m755 /build/sysroot/usr/bin/6dainas-ai-retry \
        "${fixture}/sysroot/usr/bin/6dainas-ai-retry"
    install -m755 /build/sysroot/usr/bin/6dainas-uninstall \
        "${fixture}/sysroot/usr/bin/6dainas-uninstall"
    install -m644 /build/sysroot/usr/lib/systemd/system/6dainas-ollama.service \
        "${fixture}/sysroot/usr/lib/systemd/system/6dainas-ollama.service"
}

assert_preflight_rejected_without_mutation() {
    local fixture="$1"
    local label="$2"
    local output="$3"

    rm -f /tmp/mock-systemctl-log
    if bash /test/installer/install.sh -p "${fixture}" > "${output}" 2>&1; then
        _fail "${label} was accepted"
    else
        _pass "${label} was rejected"
    fi
    if grep -q 'security provisioner provision-security.sh is missing or not executable' "${output}"; then
        _pass "${label} reports the stable provisioner preflight failure"
    else
        _fail "${label} did not report the stable provisioner preflight failure"
    fi
    assert_not_exists /etc/6dainas-os "${label} made no configuration mutation"
    assert_not_exists /var/lib/6dainas-os "${label} made no state mutation"
    if [[ ! -s /tmp/mock-systemctl-log ]]; then
        _pass "${label} made no service mutation"
    else
        _fail "${label} mutated service state before rejection"
    fi
}

MISSING_FIXTURE=/tmp/security-preflight-missing
make_preflight_fixture "${MISSING_FIXTURE}"
assert_preflight_rejected_without_mutation "${MISSING_FIXTURE}" \
    "release with missing security provisioner" /tmp/preflight-missing.log

NONEXEC_FIXTURE=/tmp/security-preflight-nonexec
make_preflight_fixture "${NONEXEC_FIXTURE}"
install -m644 /build/sysroot/usr/share/6dainas-os/security/provision-security.sh \
    "${NONEXEC_FIXTURE}/sysroot/usr/share/6dainas-os/security/provision-security.sh"
assert_preflight_rejected_without_mutation "${NONEXEC_FIXTURE}" \
    "release with non-executable security provisioner" /tmp/preflight-nonexec.log

LOW_MEMORY_FIXTURE=/tmp/security-preflight-low-memory
make_preflight_fixture "${LOW_MEMORY_FIXTURE}"
install -m755 /build/sysroot/usr/share/6dainas-os/security/provision-security.sh \
    "${LOW_MEMORY_FIXTURE}/sysroot/usr/share/6dainas-os/security/provision-security.sh"
mkdir -p /tmp/low-memory-bin
cat > /tmp/low-memory-bin/free <<'EOF'
#!/usr/bin/env bash
printf '              total        used        free\n'
printf 'Mem:           2047         256        1791\n'
EOF
chmod 0755 /tmp/low-memory-bin/free
rm -f /tmp/mock-systemctl-log
if PATH="/tmp/low-memory-bin:${PATH}" \
    bash /test/installer/install.sh -p "${LOW_MEMORY_FIXTURE}" \
        > /tmp/preflight-low-memory.log 2>&1; then
    _fail "release install below the 2GB memory floor was accepted"
else
    _pass "release install below the 2GB memory floor was rejected"
fi
if grep -q 'requires at least 2GB physical memory' /tmp/preflight-low-memory.log; then
    _pass "low-memory rejection reports the security-ready 2GB floor"
else
    _fail "low-memory rejection did not report the security-ready 2GB floor"
fi
assert_not_exists /etc/6dainas-os "low-memory rejection made no configuration mutation"
assert_not_exists /var/lib/6dainas-os "low-memory rejection made no state mutation"
if [[ ! -s /tmp/mock-systemctl-log ]]; then
    _pass "low-memory rejection made no service mutation"
else
    _fail "low-memory rejection mutated service state"
fi

INSTALL_BUILD=/tmp/security-install-build
prepare_mocked_security_install_build /build "${INSTALL_BUILD}" \
    /test/lib/mock-security-provisioner.sh
replace_ai_implementation_in_build "${INSTALL_BUILD}" \
    /test/lib/mock-ai-provisioner.sh
rm -f /tmp/security-provisioner-invocations.log /tmp/mock-ai-provisioner.log \
    /tmp/mock-ai-provisioner-fail /tmp/mock-systemctl-log

# Run install.sh -p — no interactive prompts hit on bookworm + sufficient disk
printf "\n  running install.sh -p /build ...\n"
SIXDAINAS_INSTALL_VALIDATION=1 \
SIXDAINAS_REAL_SECURITY_PROVISIONER=/build/sysroot/usr/share/6dainas-os/security/provision-security-sensors.sh \
    bash /test/installer/install.sh -p "${INSTALL_BUILD}" > /tmp/install.log 2>&1
INSTALL_EC=$?
assert_exit_code "${INSTALL_EC}" 0 "install.sh exit 0"
assert_security_provisioner_invoked_once /tmp/security-provisioner-invocations.log
assert_ai_provisioner_invoked_once install
assert_file_contains /var/lib/6dainas-os/ai/status.json \
    '"state":"ready"' "fresh install records local AI ready"
_ai_assert_literal /test/installer/install.sh \
    'if ${sudo_cmd} "${AI_PROVISIONER}" --mode install; then' \
    "fresh installer invokes the root-only AI provisioner through sudo_cmd"

# ── Migration hook should NOT trigger (no legacy /etc/casaos) ─────────────
if grep -q "Detected v0.5.x install" /tmp/install.log; then
    _fail "migration hook DID trigger (should have skipped on fresh)"
else
    _pass "migration hook correctly skipped (no legacy /etc/casaos)"
fi

# ── New-path file layout ────────────────────────────────────────────────────
assert_dir_exists  "/etc/6dainas-os"                              "/etc/6dainas-os created"
assert_dir_exists  "/usr/share/6dainas-os"                        "/usr/share/6dainas-os created"
assert_dir_exists  "/usr/share/6dainas-os/shell"                  "/usr/share/6dainas-os/shell exists"
assert_dir_exists  "/usr/share/6dainas-os/cleanup"                "/usr/share/6dainas-os/cleanup exists"
assert_dir_exists  "/var/lib/6dainas-os"                          "/var/lib/6dainas-os created"
assert_dir_exists  "/var/lib/6dainas-os/www"                      "/var/lib/6dainas-os/www exists"

# ── Sample + live configs ──────────────────────────────────────────────────
for svc in gateway.ini message-bus.conf user-service.conf casaos.conf \
           local-storage.conf app-management.conf; do
    assert_file_exists "/etc/6dainas-os/${svc}.sample" "${svc}.sample landed"
    # Setup scripts copy .sample → live on first install
    assert_file_exists "/etc/6dainas-os/${svc}"        "${svc} live config created"
done

# ── Sample configs reference new paths internally ─────────────────────────
assert_file_contains "/etc/6dainas-os/casaos.conf.sample" "/var/lib/6dainas-os" \
    "casaos.conf.sample references /var/lib/6dainas-os"
assert_file_not_contains "/etc/6dainas-os/casaos.conf.sample" "/var/lib/casaos" \
    "casaos.conf.sample has no /var/lib/casaos refs"
# ── Binaries ────────────────────────────────────────────────────────────────
for bin in 6dainas-gateway 6dainas-message-bus 6dainas-user-service \
           6dainas 6dainas-local-storage 6dainas-app-management; do
    assert_file_exists "/usr/bin/${bin}" "binary ${bin} installed"
done

# ── Systemd units present + reference new paths ────────────────────────────
for unit in 6dainas-gateway.service 6dainas-message-bus.service \
            6dainas-user-service.service 6dainas.service \
            6dainas-local-storage.service 6dainas-app-management.service; do
    assert_file_exists "/usr/lib/systemd/system/${unit}" "unit ${unit} installed"
done

# Sample sanity: ExecStart in gateway unit points at /etc/6dainas-os
assert_file_contains "/usr/lib/systemd/system/6dainas.service" "/etc/6dainas-os/casaos.conf" \
    "6dainas.service ExecStart references /etc/6dainas-os"
assert_file_not_contains "/usr/lib/systemd/system/6dainas.service" "/etc/casaos/casaos.conf" \
    "6dainas.service ExecStart no longer references /etc/casaos"
assert_file_contains "/usr/lib/systemd/system/6dainas-message-bus.service" "/var/run/6dainas-os/" \
    "message-bus PIDFile under /var/run/6dainas-os"

# ── UI assets ──────────────────────────────────────────────────────────────
assert_file_exists "/var/lib/6dainas-os/www/index.html" "UI index.html installed"
assert_security_release_payload "/"
assert_ai_release_payload "/" /build/sysroot
assert_security_live_config "/etc/6dainas-os/casaos.conf"
WWW_COUNT=$(find /var/lib/6dainas-os/www -type f | wc -l)
if [[ ${WWW_COUNT} -ge 100 ]]; then
    _pass "UI has ${WWW_COUNT} files (>=100)"
else
    _fail "UI has only ${WWW_COUNT} files (expected >=100)"
fi

# ── No legacy /etc/casaos (and no compat symlinks — that only happens on upgrade) ─
assert_not_exists "/etc/casaos" "no legacy /etc/casaos present"
assert_not_exists "/var/lib/casaos" "no legacy /var/lib/casaos present"

# ── Migration script bundled into release tarball ──────────────────────────
assert_file_exists "/build/scripts/6dainas-migrate-paths.sh"          "migration script bundled in build/scripts"
assert_file_exists "/build/scripts/6dainas-migrate-paths-rollback.sh" "rollback script bundled in build/scripts"

assert_summary
