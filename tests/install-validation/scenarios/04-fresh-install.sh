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

printf "\n\033[1m═══ Scenario 04 — fresh install on clean container ═══\033[0m\n"

# Pre-flight: build dir mounted?
if [[ ! -d /build ]]; then
    printf "\033[0;31mFAIL: /build not mounted. Run with: docker run -v /tmp/6dainas-build-v0.6.0/build:/build ...\033[0m\n" >&2
    exit 1
fi
printf "  build dir mounted: %s files, %s\n" "$(find /build -type f | wc -l)" "$(du -sh /build | cut -f1)"

# Run install.sh -p — no interactive prompts hit on bookworm + sufficient disk
printf "\n  running install.sh -p /build ...\n"
bash /test/installer/install.sh -p /build > /tmp/install.log 2>&1
INSTALL_EC=$?
assert_exit_code "${INSTALL_EC}" 0 "install.sh exit 0"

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
