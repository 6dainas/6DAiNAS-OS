#!/usr/bin/env bash
# Runtime Lab: OTA V2 rollback simulation (v2.0.0 Sprint.27)
#
# Runs the OTA V2 script in dry-run mode and verifies all 7 stage log
# messages appear in the output.

set -euo pipefail

OTA_SCRIPT="$(cd "$(dirname "$0")/../.." && pwd)/scripts/6dainas-ota-v2.sh"

if [[ ! -f "${OTA_SCRIPT}" ]]; then
    echo "[ota-rollback] SKIP: ${OTA_SCRIPT} not found"
    exit 0
fi

EXPECTED_STAGES=(
    "Stage 1: STAGE"
    "Stage 2: VERIFY"
    "Stage 3: EXTRACT"
    "Stage 4: SNAPSHOT"
    "Stage 5: COMMIT"
    "Stage 6: HEALTHGATE"
    "Stage 7:"
)

echo "[ota-rollback] Running OTA V2 dry-run..."
OUTPUT=$(bash "${OTA_SCRIPT}" "http://example.invalid/6dainas-v2.0.0.tar.gz" "v2.0.0" "--dry-run" 2>&1 || true)

MISSING=()
for stage in "${EXPECTED_STAGES[@]}"; do
    echo "${OUTPUT}" | grep -q "${stage}" || MISSING+=("${stage}")
done

if (( ${#MISSING[@]} > 0 )); then
    echo "[ota-rollback] FAIL: missing stage output: ${MISSING[*]}"
    echo "${OUTPUT}"
    exit 1
fi

echo "[ota-rollback] PASS: all 7 OTA stages executed in dry-run"
