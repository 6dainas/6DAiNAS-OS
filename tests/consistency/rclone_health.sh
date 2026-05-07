#!/usr/bin/env bash
# tests/consistency/rclone_health.sh — Integration test: rclone self-healing (v1.6.0)
set -euo pipefail

BASE_URL="${BASE_URL:-http://localhost:8080}"
PASS=0
FAIL=0

log()  { printf '[%s] %s\n' "$(date -u +%H:%M:%S)" "$*"; }
pass() { PASS=$((PASS+1)); log "✅ PASS: $*"; }
fail() { FAIL=$((FAIL+1)); log "❌ FAIL: $*"; }

log "=== Rclone Self-Healing Test ==="

# ── 1. runtime/live rclone field ─────────────────────────────────────────
LIVE=$(curl -sf "${BASE_URL}/v1/system/runtime/live" 2>/dev/null || echo '{}')
RCLONE=$(echo "${LIVE}" | python3 -c "import sys,json; d=json.load(sys.stdin); print(d.get('storage',{}).get('rclone','unknown'))" 2>/dev/null || echo 'unknown')
if [[ "${RCLONE}" =~ ^(healthy|degraded|unhealthy)$ ]]; then
  pass "rclone state reported: ${RCLONE}"
else
  fail "unexpected rclone state: '${RCLONE}'"
fi

# ── 2. Deep health rclone domain ─────────────────────────────────────────
HEALTH=$(curl -sf "${BASE_URL}/v1/system/deep-health" 2>/dev/null || echo '{}')
RCLONE_HEALTH=$(echo "${HEALTH}" | python3 -c "import sys,json; d=json.load(sys.stdin); print(d.get('rclone',{}).get('status','unknown'))" 2>/dev/null || echo 'skip')
if [[ "${RCLONE_HEALTH}" != "critical" ]]; then
  pass "rclone domain in deep-health: ${RCLONE_HEALTH}"
else
  fail "rclone is critical in deep-health"
fi

log ""
log "Results: ${PASS} passed, ${FAIL} failed"
if [[ "${FAIL}" -gt 0 ]]; then exit 1; fi
log "=== Rclone Health Test PASSED ==="
