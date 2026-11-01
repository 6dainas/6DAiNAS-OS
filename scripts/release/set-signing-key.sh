#!/usr/bin/env bash
# Configure the release signing public key (#12).
#
#   scripts/release/set-signing-key.sh <public key .pem>
#
# Writes the key (one line of base64 DER) into installer/release-signing.pub
# and as RELEASE_SIGNING_PUBKEY into installer/install.sh and update.sh. The
# release workflow builds it into core-api. Commit the result.
#
# One-time setup, on a trusted machine (keep the private key offline):
#   openssl genpkey -algorithm ed25519 -out release-signing.key
#   openssl pkey -in release-signing.key -pubout -out release-signing.pub.pem
#   gh secret set RELEASE_SIGNING_KEY --repo 6dainas/6DAiNAS-OS < release-signing.key
#   scripts/release/set-signing-key.sh release-signing.pub.pem
set -euo pipefail

pem="${1:?usage: $0 <public key .pem>}"
repo="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"

if ! openssl pkey -pubin -in "${pem}" -noout -text 2>/dev/null | grep -q 'ED25519 Public-Key'; then
    echo "${pem} is not an Ed25519 public key" >&2
    exit 1
fi
key="$(openssl pkey -pubin -in "${pem}" -outform DER | base64 -w0)"

{
    grep '^#' "${repo}/installer/release-signing.pub"
    printf '%s\n' "${key}"
} > "${repo}/installer/release-signing.pub.new"
mv "${repo}/installer/release-signing.pub.new" "${repo}/installer/release-signing.pub"

for script in install.sh update.sh; do
    sed -i "s|^RELEASE_SIGNING_PUBKEY=\".*\"$|RELEASE_SIGNING_PUBKEY=\"${key}\"|" "${repo}/installer/${script}"
    grep -q "^RELEASE_SIGNING_PUBKEY=\"${key}\"$" "${repo}/installer/${script}"
done
echo "release signing key set: ${key}"
