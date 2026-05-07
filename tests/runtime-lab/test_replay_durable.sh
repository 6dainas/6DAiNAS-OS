#!/usr/bin/env bash
# Runtime Lab: EventEngineV3 durable replay build verify (v2.0.0 Sprint.27)

set -euo pipefail

REPO_ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
PKG="${REPO_ROOT}/services/message-bus"

if [[ ! -d "${PKG}" ]]; then
    echo "[replay] SKIP: ${PKG} not found"
    exit 0
fi

echo "[replay] Building message-bus service (includes EventEngineV3)"
cd "${PKG}"
if CGO_ENABLED=0 go build ./...; then
    echo "[replay] PASS"
else
    echo "[replay] FAIL: build error"
    exit 1
fi
