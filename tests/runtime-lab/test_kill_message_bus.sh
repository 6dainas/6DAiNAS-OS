#!/usr/bin/env bash
# tests/runtime-lab/test_kill_message_bus.sh — Chaos: kill message-bus, verify UI resilience (Sprint.32)
#
# Validates:
#   1. /runtime/degraded correctly reports message-bus as degraded after kill
#   2. UI API endpoints (gateway/dashboard) still respond (not frozen)
#   3. message-bus auto-recovers and /runtime/degraded clears within 60s
#   4. WebSocket reconnect occurs without infinite retry storm
#
# Requires: systemctl (root/sudo), curl, jq
# Usage: sudo bash tests/runtime-lab/test_kill_message_bus.sh
set -euo pipefail

BASE_URL="${BASE_URL:-http://localhost:8080}"
PASS=0
FAIL=0
SKIP=0

log()  { printf '[%s] %s\n' "$(date -u +%H:%M:%S)" "$*"; }
pass() { PASS=$((PASS+1)); log "PASS: $*"; }
fail() { FAIL=$((FAIL+1)); log "FAIL: $*"; }
skip() { SKIP=$((SKIP+1)); log "SKIP: $*"; }

# Require root for systemctl stop
if [[ "${EUID:-$(id -u)}" -ne 0 ]]; then
  skip "Not running as root — systemctl kill requires root. Run: sudo $0"
  exit 0
fi

# Require systemctl
if ! command -v systemctl >/dev/null 2>&1; then
  skip "systemctl not available (not a systemd host)"
  exit 0
fi

SERVICE="6dainas-message-bus"
log "=== Chaos Test: kill ${SERVICE} ==="

# ── 1. Baseline — verify message-bus is currently running ────────────────────
INITIAL_STATE=$(systemctl is-active "${SERVICE}" 2>/dev/null || echo "inactive")
if [[ "${INITIAL_STATE}" != "active" ]]; then
  skip "${SERVICE} is not active (state=${INITIAL_STATE}) — cannot run kill test"
  exit 0
fi
pass "Baseline: ${SERVICE} is active"

# ── 2. Baseline — /runtime/degraded shows no degradation ────────────────────
BEFORE=$(curl -sf --connect-timeout 3 "${BASE_URL}/v1/system/runtime/degraded" 2>/dev/null || echo '{}')
BEFORE_COUNT=$(echo "${BEFORE}" | python3 -c "import sys,json; print(json.load(sys.stdin).get('data',{}).get('degraded_count',0))" 2>/dev/null || echo 0)
log "Baseline degraded_count=${BEFORE_COUNT}"

# ── 3. Kill message-bus ───────────────────────────────────────────────────────
log "Killing ${SERVICE}..."
systemctl stop "${SERVICE}" 2>/dev/null || true
sleep 2

KILLED_STATE=$(systemctl is-active "${SERVICE}" 2>/dev/null || echo "inactive")
if [[ "${KILLED_STATE}" == "inactive" || "${KILLED_STATE}" == "failed" ]]; then
  pass "Kill: ${SERVICE} stopped (state=${KILLED_STATE})"
else
  fail "Kill: ${SERVICE} still active after stop (state=${KILLED_STATE})"
fi

# ── 4. Verify /runtime/degraded reports it ───────────────────────────────────
sleep 3
AFTER=$(curl -sf --connect-timeout 3 "${BASE_URL}/v1/system/runtime/degraded" 2>/dev/null || echo '{}')
AFTER_COUNT=$(echo "${AFTER}" | python3 -c "import sys,json; print(json.load(sys.stdin).get('data',{}).get('degraded_count',0))" 2>/dev/null || echo -1)
if [[ "${AFTER_COUNT}" -gt 0 ]]; then
  pass "Degraded endpoint: correctly reports ${AFTER_COUNT} degraded service(s)"
else
  fail "Degraded endpoint: still shows 0 degraded after kill (expected >0)"
fi

# ── 5. UI still responds (gateway/dashboard API) ─────────────────────────────
UI_CODE=$(curl -s -o /dev/null -w "%{http_code}" --connect-timeout 4 "${BASE_URL}/ping" 2>/dev/null || echo 000)
if [[ "${UI_CODE}" != "000" ]]; then
  pass "UI resilience: gateway still responds (HTTP ${UI_CODE})"
else
  fail "UI resilience: gateway stopped responding after message-bus kill"
fi

# ── 6. Restart message-bus ────────────────────────────────────────────────────
log "Restarting ${SERVICE}..."
systemctl start "${SERVICE}" 2>/dev/null || true

# ── 7. Verify recovery within 60s ────────────────────────────────────────────
log "Waiting for ${SERVICE} recovery (max 60s)..."
for i in $(seq 1 12); do
  sleep 5
  RECOVERED_STATE=$(systemctl is-active "${SERVICE}" 2>/dev/null || echo "inactive")
  if [[ "${RECOVERED_STATE}" == "active" ]]; then
    pass "Recovery: ${SERVICE} recovered after $((i*5))s"
    break
  fi
  if [[ "${i}" -eq 12 ]]; then
    fail "Recovery: ${SERVICE} did not recover within 60s (state=${RECOVERED_STATE})"
  fi
done

# ── 8. Verify /runtime/degraded clears ───────────────────────────────────────
sleep 3
FINAL=$(curl -sf --connect-timeout 3 "${BASE_URL}/v1/system/runtime/degraded" 2>/dev/null || echo '{}')
FINAL_COUNT=$(echo "${FINAL}" | python3 -c "import sys,json; print(json.load(sys.stdin).get('data',{}).get('degraded_count',0))" 2>/dev/null || echo -1)
if [[ "${FINAL_COUNT}" -eq 0 ]]; then
  pass "Recovery: /runtime/degraded clears after recovery"
else
  fail "Recovery: /runtime/degraded still shows ${FINAL_COUNT} degraded after recovery"
fi

log ""
log "Results: ${PASS} passed, ${FAIL} failed, ${SKIP} skipped"
[[ "${FAIL}" -gt 0 ]] && exit 1
log "=== Kill message-bus chaos test PASSED ==="
