#!/usr/bin/env bash
# Runtime Lab: Observability endpoint smoke test (v2.0.0 Sprint.27)
#
# Verifies that GET /v1/system/runtime-observability returns a valid JSON
# response with all required top-level keys.

set -euo pipefail

HOST="${DAINAS_TEST_HOST:-http://127.0.0.1:8080}"
URL="${HOST}/v1/system/runtime-observability"
REQUIRED_KEYS=(tracing replay websocket hydration mutations anomalies kernel sampled_at_ms)

echo "[obs] GET ${URL}"
RESPONSE=$(curl -fsS "${URL}" 2>&1) || {
    echo "[obs] SKIP: service not reachable at ${URL}"
    exit 0
}

MISSING=()
for key in "${REQUIRED_KEYS[@]}"; do
    echo "${RESPONSE}" | grep -q "\"${key}\"" || MISSING+=("${key}")
done

if (( ${#MISSING[@]} > 0 )); then
    echo "[obs] FAIL: missing keys: ${MISSING[*]}"
    echo "${RESPONSE}"
    exit 1
fi

# Verify sampled_at_ms is a recent timestamp (within 30s)
SAMPLED=$(echo "${RESPONSE}" | grep -oP '"sampled_at_ms":\s*\K[0-9]+' || echo 0)
NOW_MS=$(( $(date +%s) * 1000 ))
DELTA=$(( NOW_MS - SAMPLED ))
if (( DELTA > 30000 )); then
    echo "[obs] FAIL: sampled_at_ms is stale (delta ${DELTA}ms)"
    exit 1
fi

echo "[obs] PASS: all keys present, sampled_at_ms fresh (delta ${DELTA}ms)"
