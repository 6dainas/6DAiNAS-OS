#!/usr/bin/env bash
set -euo pipefail

repo_root=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
test_root=$(mktemp -d /tmp/6dainas-security-bootstrap-test-XXXXXX)
trap 'rm -rf -- "$test_root"' EXIT

export GOWORK="${repo_root}/go.work"

(
    cd "${repo_root}/services/core-api"
    go run "${repo_root}/tests/security-telemetry/runtime-bootstrap/main.go" "${test_root}"
)
