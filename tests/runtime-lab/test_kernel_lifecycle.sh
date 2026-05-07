#!/usr/bin/env bash
# Runtime Lab: Runtime kernel build verify (v2.0.0 Sprint.27)

set -euo pipefail

REPO_ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
PKG="${REPO_ROOT}/common/runtime-kernel"

if [[ ! -d "${PKG}" ]]; then
    echo "[kernel] SKIP: ${PKG} not found"
    exit 0
fi

echo "[kernel] Building runtime kernel package"
cd "${PKG}"
if go build ./...; then
    echo "[kernel] PASS"
else
    echo "[kernel] FAIL: build error"
    exit 1
fi
