#!/usr/bin/env bash
# 6DAiNAS-OS Wiki Publisher
#
# Run this ONCE after clicking "Create the first page" on the GitHub wiki UI.
# It clones the wiki repo and pushes all pages from .wiki/ directory.
#
# Usage:
#   bash scripts/wiki-push.sh
#   GIT_TOKEN=<token> bash scripts/wiki-push.sh

set -euo pipefail

REPO="iampmpksamy/6dainas-os"
WIKI_DIR="$(cd "$(dirname "$0")/.." && pwd)/.wiki"
TMP_WIKI="/tmp/6dainas-wiki-$$"

if [[ -z "${GIT_TOKEN:-}" ]]; then
    echo "[wiki] Using git credential store..."
    REMOTE="https://github.com/${REPO}.wiki.git"
else
    REMOTE="https://iampmpksamy:${GIT_TOKEN}@github.com/${REPO}.wiki.git"
fi

echo "[wiki] Cloning wiki repo..."
git clone "${REMOTE}" "${TMP_WIKI}" || {
    echo "[wiki] ERROR: Could not clone wiki repo."
    echo "[wiki] Have you clicked 'Create the first page' on the GitHub wiki UI?"
    echo "[wiki] → https://github.com/${REPO}/wiki"
    exit 1
}

echo "[wiki] Copying pages from ${WIKI_DIR}..."
cp "${WIKI_DIR}"/*.md "${TMP_WIKI}/"

cd "${TMP_WIKI}"
git config user.email "iampmpksamy@gmail.com"
git config user.name "iampmpksamy"
git add -A
git commit -m "docs(wiki): publish 6DAiNAS-OS wiki pages (v2.0.0)" || {
    echo "[wiki] No changes to commit."
    exit 0
}
git push origin master

echo "[wiki] ✅ Wiki published successfully!"
echo "[wiki] → https://github.com/${REPO}/wiki"

rm -rf "${TMP_WIKI}"
