#!/usr/bin/env bash
# Scenario 09 — signed releases through the download path (#12).
#
# Uses a throwaway Ed25519 key: the release in MOCK_RELEASE_DIR is signed
# with it the way the release workflow signs (checksums.txt.sig, base64), and
# a copy of install.sh gets its public key, as scripts/release/set-signing-key.sh
# would write it. Verifies that this installer:
#   - refuses an unsigned release
#   - refuses a release whose checksums.txt changed after signing
#   - refuses a release signed by another key
#   - installs a correctly signed release, uninstall script included
# and that nothing is installed in the refused cases.

set -uo pipefail

# shellcheck source=../../migration/lib/assert.sh
. /test/lib/assert.sh

printf "\n\033[1m═══ Scenario 09 — signed releases ═══\033[0m\n"

if [[ -z "${MOCK_RELEASE_DIR:-}" || ! -f "${MOCK_RELEASE_DIR}/checksums.txt" ]]; then
    printf "\033[0;31mFAIL: MOCK_RELEASE_DIR must point at a release directory with checksums.txt\033[0m\n" >&2
    exit 1
fi
work="$(mktemp -d)"
cd "${work}" || exit 1

openssl genpkey -algorithm ed25519 -out release.key 2>/dev/null
openssl genpkey -algorithm ed25519 -out other.key 2>/dev/null
KEY="$(openssl pkey -in release.key -pubout -outform DER | base64 -w0)"
sign() { # <private key> <release dir>
    openssl pkeyutl -sign -inkey "$1" -rawin -in "$2/checksums.txt" -out sig.bin
    base64 -w0 sig.bin > "$2/checksums.txt.sig"; echo >> "$2/checksums.txt.sig"
}
sed "s|^RELEASE_SIGNING_PUBKEY=\"[^\"]*\"$|RELEASE_SIGNING_PUBKEY=\"${KEY}\"|" /test/installer/install.sh > install-signed.sh
grep -q "^RELEASE_SIGNING_PUBKEY=\"${KEY}\"$" install-signed.sh || { echo "could not set the key" >&2; exit 1; }

run_install() { # <release dir> <log>
    MOCK_RELEASE_DIR="${work}/$1" bash install-signed.sh > "$2" 2>&1
}
refused() { # <exit code> <log> <expected message> <label>
    assert_eq "$([[ $1 -ne 0 ]] && echo refused || echo accepted)" "refused" "$4 (exit $1)"
    assert_file_contains "$2" "$3" "log: $3"
    assert_not_exists /usr/bin/6dainas-gateway "nothing installed"
}

printf "\n  case 1: unsigned release\n"
cp -a "${MOCK_RELEASE_DIR}" unsigned
rm -f unsigned/checksums.txt.sig
run_install unsigned /tmp/install-unsigned.log
refused $? /tmp/install-unsigned.log "This release has no signature" "unsigned release refused"

printf "\n  case 2: checksums.txt changed after it was signed\n"
cp -a "${MOCK_RELEASE_DIR}" tampered
sign release.key tampered
victim=$(find tampered -name 'linux-*-6dainas-gateway-*.tar.gz' | head -1)
printf 'tampered' >> "${victim}"
# The attacker also fixes up the checksum, so only the signature can tell.
sed -i "s|^[0-9a-f]\{64\}  $(basename "${victim}")$|$(sha256sum "${victim}" | cut -d' ' -f1)  $(basename "${victim}")|" tampered/checksums.txt
run_install tampered /tmp/install-tampered.log
refused $? /tmp/install-tampered.log "signature does not match" "re-checksummed tampered release refused"

printf "\n  case 3: signed by another key\n"
cp -a "${MOCK_RELEASE_DIR}" otherkey
sign other.key otherkey
run_install otherkey /tmp/install-otherkey.log
refused $? /tmp/install-otherkey.log "signature does not match" "foreign signature refused"

printf "\n  case 4: correctly signed release\n"
cp -a "${MOCK_RELEASE_DIR}" signed
sign release.key signed
run_install signed /tmp/install-signed.log
assert_exit_code $? 0 "install.sh exit 0"
assert_file_contains /tmp/install-signed.log "Release signature verified" "signature checked"
assert_file_exists /usr/bin/6dainas-gateway "binaries installed"
if cmp -s signed/6dainas-uninstall.sh /usr/bin/6dainas-uninstall; then
    _pass "uninstall script is the release's own, checksum-verified copy"
else
    _fail "uninstall script differs from the release copy"
fi

cd / && rm -rf "${work}"
assert_summary
