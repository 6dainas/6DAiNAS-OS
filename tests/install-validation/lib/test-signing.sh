#!/usr/bin/env bash
# Release signing for the download-path scenarios.
#
# install.sh trusts only the project's release key, and test releases are
# never signed with it. These helpers make a throwaway key, write a copy of
# install.sh that trusts it, and sign release directories with it.
#
#   . /test/lib/test-signing.sh
#   test_signing_setup <work dir>   # sets TEST_SIGNING_KEY, TEST_SIGNING_PUBKEY,
#                                   # TEST_SIGNED_INSTALLER
#   sign_release <private key> <release dir>

test_signing_setup() { # <work dir>
    TEST_SIGNING_KEY="$1/test-release.key"
    openssl genpkey -algorithm ed25519 -out "${TEST_SIGNING_KEY}" 2>/dev/null || return 1
    TEST_SIGNING_PUBKEY="$(openssl pkey -in "${TEST_SIGNING_KEY}" -pubout -outform DER | base64 -w0)"
    TEST_SIGNED_INSTALLER="$1/install-test-key.sh"
    sed "s|^RELEASE_SIGNING_PUBKEY=\"[^\"]*\"$|RELEASE_SIGNING_PUBKEY=\"${TEST_SIGNING_PUBKEY}\"|" \
        /test/installer/install.sh > "${TEST_SIGNED_INSTALLER}"
    if ! grep -q "^RELEASE_SIGNING_PUBKEY=\"${TEST_SIGNING_PUBKEY}\"$" "${TEST_SIGNED_INSTALLER}"; then
        echo "test-signing: could not set the test key in install.sh" >&2
        return 1
    fi
}

sign_release() { # <private key> <release dir>
    local sig
    sig="$(mktemp)"
    openssl pkeyutl -sign -inkey "$1" -rawin -in "$2/checksums.txt" -out "${sig}" || return 1
    { base64 -w0 "${sig}"; echo; } > "$2/checksums.txt.sig"
    rm -f "${sig}"
}
