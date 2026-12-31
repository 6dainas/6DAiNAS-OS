#!/usr/bin/env bash
# Scenario 12 — install as a normal user with sudo.
#
# The documented command is `curl ... | bash`, run from a normal account;
# install.sh calls sudo itself (update.sh must run as root). The other scenarios run as root, which hides
# steps that only root can do: v0.6.0-beta.10 stopped for normal users with
#   pushd: /tmp/6dainas-installer/tmp.XXXXXXXXXX: Permission denied
#
# Verifies, as a non-root user going through the download path:
#   - install.sh completes: exit 0, binaries, banner
#   - it reports no permission errors
#   - the download directory is removed afterwards

set -uo pipefail

# shellcheck source=../../migration/lib/assert.sh
. /test/lib/assert.sh

printf "\n\033[1m═══ Scenario 12 — install as a normal user ═══\033[0m\n"

if [[ -z "${MOCK_RELEASE_DIR:-}" || ! -f "${MOCK_RELEASE_DIR}/checksums.txt" ]]; then
    printf "\033[0;31mFAIL: MOCK_RELEASE_DIR must point at a release directory with checksums.txt\033[0m\n" >&2
    exit 1
fi

TEST_USER=nasuser
# /usr/local/bin/useradd is a stub.
/usr/sbin/useradd -m "${TEST_USER}" || exit 1
cat > /etc/sudoers.d/install-validation <<EOF
Defaults env_keep += "MOCK_RELEASE_DIR SIXDAINAS_INSTALL_VALIDATION SIXDAINAS_REAL_SECURITY_PROVISIONER"
${TEST_USER} ALL=(ALL) NOPASSWD: ALL
EOF
chmod 0440 /etc/sudoers.d/install-validation

work="$(mktemp -d)"
chmod 0755 "${work}"
# shellcheck source=../lib/test-signing.sh
. /test/lib/test-signing.sh
test_signing_setup "${work}" || exit 1
cp -a "${MOCK_RELEASE_DIR}" "${work}/release"
chmod -R a+rX "${work}/release"
sign_release "${TEST_SIGNING_KEY}" "${work}/release" || exit 1

(cd "/home/${TEST_USER}" && MOCK_RELEASE_DIR="${work}/release" \
    setpriv --reuid "${TEST_USER}" --regid "${TEST_USER}" --init-groups \
    env HOME="/home/${TEST_USER}" USER="${TEST_USER}" bash "${TEST_SIGNED_INSTALLER}") \
    > /tmp/install.log 2>&1
EC=$?
assert_exit_code "${EC}" 0 "install.sh exit 0 as ${TEST_USER}"
[[ ${EC} -eq 0 ]] || tail -20 /tmp/install.log >&2
assert_eq "$(grep -c "Permission denied" /tmp/install.log)" "0" "install.sh has no permission errors"
assert_eq "$(find /var/cache/6dainas-installer -mindepth 1 | wc -l)" "0" "download directory removed"
for bin in 6dainas-gateway 6dainas-message-bus 6dainas-user-service \
           6dainas 6dainas-local-storage 6dainas-app-management; do
    assert_file_exists "/usr/bin/${bin}" "binary ${bin} installed"
done
assert_file_contains /tmp/install.log "6DAiNAS-OS v.* is running at" "welcome banner shown"

rm -rf "${work}"
assert_summary
