#!/usr/bin/env bash
# Scenario 06 — fresh install through the download path.
#
# Runs install.sh WITHOUT -p, so it downloads the release packages and
# checksums.txt and verifies them exactly as on a real machine. The curl mock
# serves https://install.6dainas.cloud/releases/<tag>/<file> from
# MOCK_RELEASE_DIR (a directory of packaged release files plus checksums.txt).
#
# Verifies:
#   - a package whose bytes don't match checksums.txt aborts the install
#     before anything is installed
#   - a package missing from checksums.txt aborts the install
#   - the untouched release installs: exit 0, binaries, units, UI, banner

set -uo pipefail

# shellcheck source=../../migration/lib/assert.sh
. /test/lib/assert.sh

printf "\n\033[1m═══ Scenario 06 — install through the download path ═══\033[0m\n"

if [[ -z "${MOCK_RELEASE_DIR:-}" || ! -f "${MOCK_RELEASE_DIR}/checksums.txt" ]]; then
    printf "\033[0;31mFAIL: MOCK_RELEASE_DIR must point at a release directory with checksums.txt\033[0m\n" >&2
    exit 1
fi
work="$(mktemp -d)"
# install.sh checks the release signature before the checksums, so every
# release here is signed with a throwaway key that a copy of install.sh
# trusts (scenario 09 covers the signature cases themselves).
# shellcheck source=../lib/test-signing.sh
. /test/lib/test-signing.sh
test_signing_setup "${work}" || exit 1
RELEASE_SRC="${work}/release"
cp -a "${MOCK_RELEASE_DIR}" "${RELEASE_SRC}"
sign_release "${TEST_SIGNING_KEY}" "${RELEASE_SRC}" || exit 1

# Run install.sh against a release directory.
run_install() { # <release dir> <log>
    MOCK_RELEASE_DIR="$1" bash "${TEST_SIGNED_INSTALLER}" > "$2" 2>&1
}

# ── 1. tampered package ────────────────────────────────────────────────────
printf "\n  case 1: one package's bytes changed after checksums.txt was written\n"
cp -a "${RELEASE_SRC}" "${work}/tampered"
victim=$(find "${work}/tampered" -name 'linux-*-6dainas-gateway-*.tar.gz' | head -1)
printf 'tampered' >> "${victim}"
run_install "${work}/tampered" /tmp/install-tampered.log
EC=$?
assert_eq "$([[ ${EC} -ne 0 ]] && echo refused || echo accepted)" "refused" "install.sh refuses a tampered package (exit ${EC})"
assert_file_contains /tmp/install-tampered.log "Checksum verification failed for $(basename "${victim}")" \
    "log names the tampered package"
assert_not_exists /usr/bin/6dainas-gateway "nothing installed from the tampered release"

# ── 2. package without a checksum entry ───────────────────────────────────
printf "\n  case 2: checksums.txt has no entry for one package\n"
cp -a "${RELEASE_SRC}" "${work}/unlisted"
grep -v -- '-6dainas-user-service-' "${RELEASE_SRC}/checksums.txt" > "${work}/unlisted/checksums.txt"
sign_release "${TEST_SIGNING_KEY}" "${work}/unlisted" || exit 1
run_install "${work}/unlisted" /tmp/install-unlisted.log
EC=$?
assert_eq "$([[ ${EC} -ne 0 ]] && echo refused || echo accepted)" "refused" "install.sh refuses a package with no checksum (exit ${EC})"
assert_file_contains /tmp/install-unlisted.log "No checksum published for linux-.*-6dainas-user-service-" \
    "log names the unlisted package"
assert_not_exists /usr/bin/6dainas-user-service "nothing installed from the incomplete release"

# ── 3. untouched release ──────────────────────────────────────────────────
printf "\n  case 3: untouched release\n"
run_install "${RELEASE_SRC}" /tmp/install.log
EC=$?
assert_exit_code "${EC}" 0 "install.sh exit 0"
for bin in 6dainas-gateway 6dainas-message-bus 6dainas-user-service \
           6dainas 6dainas-local-storage 6dainas-app-management; do
    assert_file_exists "/usr/bin/${bin}" "binary ${bin} installed"
done
assert_file_exists "/usr/lib/systemd/system/6dainas-gateway.service" "gateway unit installed"
assert_file_exists "/var/lib/6dainas-os/www/index.html" "UI installed"
if grep -q "6DAiNAS-OS v.* is running at" /tmp/install.log; then
    _pass "welcome banner shown (install completed)"
else
    _fail "banner missing — install incomplete"
    tail -20 /tmp/install.log >&2
fi

rm -rf "${work}"
assert_summary
