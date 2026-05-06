#!/usr/bin/env bash
# 6DAiNAS-OS Release Signing Key Setup
#
# Generates an Ed25519 GPG key pair for signing 6DAiNAS-OS release artifacts.
# Run this ONCE on a secure machine. The private key goes to GitHub Secrets.
# The public key is committed to the repo as installer/6dainas-signing-key.asc.
#
# Usage:
#   bash scripts/generate-signing-key.sh
#   bash scripts/generate-signing-key.sh --name "Your Name" --email "releases@example.com"
#   bash scripts/generate-signing-key.sh --passphrase "strong-passphrase"

set -euo pipefail

# ── Defaults ────────────────────────────────────────────────────────────────────
KEY_NAME="6DAiNAS-OS Releases"
KEY_EMAIL="releases@6dainas.cloud"
KEY_PASSPHRASE=""
KEY_EXPIRE="2y"   # Key expires in 2 years — rotate before expiry

# ── Parse arguments ──────────────────────────────────────────────────────────────
while [[ $# -gt 0 ]]; do
    case "$1" in
        --name)       KEY_NAME="$2";       shift 2 ;;
        --email)      KEY_EMAIL="$2";      shift 2 ;;
        --passphrase) KEY_PASSPHRASE="$2"; shift 2 ;;
        --expire)     KEY_EXPIRE="$2";     shift 2 ;;
        *) echo "Unknown argument: $1"; exit 1 ;;
    esac
done

if ! command -v gpg >/dev/null 2>&1; then
    echo "ERROR: gpg is required. Install with: sudo apt install gnupg2"
    exit 1
fi

REPO_ROOT="$(cd "$(dirname "$0")/.." && pwd)"
GPG_HOME=$(mktemp -d /tmp/6dainas-keygen-XXXXXX)
chmod 700 "$GPG_HOME"
export GNUPGHOME="$GPG_HOME"

cleanup() { rm -rf "$GPG_HOME"; }
trap cleanup EXIT

echo ""
echo "══════════════════════════════════════════════════════════════"
echo " 6DAiNAS-OS Release Signing Key Generator"
echo "══════════════════════════════════════════════════════════════"
echo ""
echo " Key UID:        ${KEY_NAME} <${KEY_EMAIL}>"
echo " Algorithm:      Ed25519 (EdDSA) — signing only"
echo " Expires:        ${KEY_EXPIRE}"
echo " Passphrase:     $([ -n "$KEY_PASSPHRASE" ] && echo 'set' || echo 'NONE (not recommended for production)')"
echo ""
read -r -p "Proceed? [y/N] " confirm
[[ "$confirm" =~ ^[Yy]$ ]] || { echo "Aborted."; exit 0; }
echo ""

# ── Generate the key pair ────────────────────────────────────────────────────────
echo "Generating Ed25519 key pair..."

cat > "$GPG_HOME/keygen-params" << EOF
%no-protection
Key-Type: EDDSA
Key-Curve: ed25519
Key-Usage: sign
Name-Real: ${KEY_NAME}
Name-Email: ${KEY_EMAIL}
Expire-Date: ${KEY_EXPIRE}
$([ -n "$KEY_PASSPHRASE" ] && echo "Passphrase: ${KEY_PASSPHRASE}" || echo "%no-protection")
%commit
EOF

gpg --batch --quiet --gen-key "$GPG_HOME/keygen-params"

KEY_FPR=$(gpg --batch --with-colons --fingerprint "${KEY_EMAIL}" \
    | awk -F: '/^fpr/{print $10; exit}')

echo ""
echo "Key generated:"
gpg --batch --list-keys --with-fingerprint "${KEY_EMAIL}"
echo ""

# ── Export public key → commit to repo ──────────────────────────────────────────
PUBLIC_KEY_FILE="${REPO_ROOT}/installer/6dainas-signing-key.asc"
gpg --batch --armor --export "${KEY_EMAIL}" > "$PUBLIC_KEY_FILE"
echo "✓ Public key exported to: $PUBLIC_KEY_FILE"
echo "  → Commit this file to the repository."

# ── Export private key → GitHub Secret ──────────────────────────────────────────
PRIVATE_KEY_B64=$(gpg --batch --armor --export-secret-keys "${KEY_EMAIL}" | base64 -w 0)

echo ""
echo "══════════════════════════════════════════════════════════════"
echo " GITHUB SECRETS — Add these to your repository settings:"
echo " Repository → Settings → Secrets and variables → Actions"
echo "══════════════════════════════════════════════════════════════"
echo ""
echo " Secret name: GPG_PRIVATE_KEY"
echo " Secret value (copy the entire block below):"
echo "─────────────────────────────────────────────"
echo "$PRIVATE_KEY_B64"
echo "─────────────────────────────────────────────"
if [ -n "$KEY_PASSPHRASE" ]; then
    echo ""
    echo " Secret name: GPG_PASSPHRASE"
    echo " Secret value: ${KEY_PASSPHRASE}"
fi

echo ""
echo "══════════════════════════════════════════════════════════════"
echo " KEY ROTATION PROCEDURE:"
echo "══════════════════════════════════════════════════════════════"
echo ""
echo " When rotating keys (before expiry):"
echo "   1. Generate a new key with this script."
echo "   2. Sign the new public key with the old private key:"
echo "      gpg --sign-key <new-key-fingerprint>"
echo "   3. Export the new public key to installer/6dainas-signing-key.asc"
echo "   4. Update GPG_PRIVATE_KEY in GitHub Secrets."
echo "   5. Tag a new release — the release tarball will contain the new key."
echo "   6. Existing installs will verify the new key was signed by the old"
echo "      key on next update (trust chain preserved)."
echo ""
echo " OFFLINE VERIFICATION:"
echo "   gpg --import installer/6dainas-signing-key.asc"
echo "   gpg --verify 6dainas-v1.x.x-linux-amd64.tar.gz.asc \\"
echo "               6dainas-v1.x.x-linux-amd64.tar.gz"
echo ""
echo " KEY FINGERPRINT: ${KEY_FPR}"
echo ""
echo "══════════════════════════════════════════════════════════════"
echo " NEXT STEPS:"
echo "   1. git add installer/6dainas-signing-key.asc"
echo "   2. git commit -m 'chore: add release signing public key'"
echo "   3. Add GPG_PRIVATE_KEY to GitHub Secrets (see above)"
echo "   4. Push and tag a new release — artifacts will be signed"
echo "══════════════════════════════════════════════════════════════"
echo ""
