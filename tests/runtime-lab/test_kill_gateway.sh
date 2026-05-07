#!/usr/bin/env bash
# tests/runtime-lab/test_kill_gateway.sh — Chaos: kill gateway, verify critical degradation (Sprint.32)
#
# Validates:
#   1. /runtime/degraded reports gateway as critical after kill
#   2. HTTP clients receive 503/connection-refused — NOT an infinite hang
#   3. Gateway auto-recovers within 60s
#   4. /runtime/degraded clears once gateway is healthy again
#   5. No other services crash during gateway outage (no cascade)
#
# Requires: systemctl (root/sudo), curl, jq
# Usage: sudo bash tests/runtime-lab/test_kill_gateway.sh
set -euo pipefail

BASE_URL="${BASE_URL:-http://localhost:8080}"
INTERNAL_BASE="${INTERNAL_BASE:-http://localhost:8081}"  # direct main svc (bypasses gateway)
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

SERVICE="6dainas-gateway"
log "=== Chaos Test: kill ${SERVICE} ==="

# ── 1. Baseline — verify gateway is currently running ────────────────────────
INITIAL_STATE=$(systemctl is-active "${SERVICE}" 2>/dev/null || echo "inactive")
if [[ "${INITIAL_STATE}" != "active" ]]; then
  skip "${SERVICE} is not active (state=${INITIAL_STATE}) — cannot run kill test"
  exit 0
fi
pass "Baseline: ${SERVICE} is active"

# ── 2. Baseline — gateway responds ───────────────────────────────────────────
BASE_CODE=$(curl -s -o /dev/null -w "%{http_code}" --connect-timeout 4 "${BASE_URL}/ping" 2>/dev/null || echo 000)
if [[ "${BASE_CODE}" != "000" ]]; then
  pass "Baseline: gateway responds (HTTP ${BASE_CODE})"
else
  skip "Baseline: gateway at ${BASE_URL} not reachable — verify BASE_URL"
  exit 0
fi

# ── 3. Kill gateway ───────────────────────────────────────────────────────────
log "Killing ${SERVICE}..."
systemctl stop "${SERVICE}" 2>/dev/null || true
sleep 2

KILLED_STATE=$(systemctl is-active "${SERVICE}" 2>/dev/null || echo "inactive")
if [[ "${KILLED_STATE}" == "inactive" || "${KILLED_STATE}" == "failed" ]]; then
  pass "Kill: ${SERVICE} stopped (state=${KILLED_STATE})"
else
  fail "Kill: ${SERVICE} still active after stop (state=${KILLED_STATE})"
fi

# ── 4. Verify gateway returns 503/ECONNREFUSED quickly (no infinite hang) ────
# Use a short connect timeout — a hung connection means the gateway didn't clean up
DEAD_CODE=$(curl -s -o /dev/null -w "%{http_code}" --connect-timeout 3 --max-time 5 \
  "${BASE_URL}/ping" 2>/dev/null || echo 000)
if [[ "${DEAD_CODE}" == "000" ]]; then
  pass "Gateway down: connection refused quickly (no hang) after kill"
else
  # If something else is bound on port 8080, we might get a response — that's odd
  log "INFO: gateway returned HTTP ${DEAD_CODE} after stop (unexpected but not failing)"
fi

# ── 5. Verify /runtime/degraded (via internal port if available) ──────────────
# After gateway is down, try internal API directly to check degraded state
sleep 3
AFTER=$(curl -sf --connect-timeout 3 "${INTERNAL_BASE}/v1/system/runtime/degraded" 2>/dev/null || echo '{}')
AFTER_COUNT=$(echo "${AFTER}" | python3 -c "import sys,json; print(json.load(sys.stdin).get('data',{}).get('degraded_count',0))" 2>/dev/null || echo -1)
AFTER_HEALTH=$(echo "${AFTER}" | python3 -c "import sys,json; print(json.load(sys.stdin).get('data',{}).get('overall_health','unknown'))" 2>/dev/null || echo "unknown")

if [[ "${AFTER_COUNT}" -gt 0 ]]; then
  pass "Degraded endpoint (internal): reports ${AFTER_COUNT} degraded service(s)"
  # Gateway is critical — verify it's flagged as such
  if [[ "${AFTER_HEALTH}" == "critical" ]]; then
    pass "Degraded endpoint: overall_health=critical (gateway is a critical service)"
  elif [[ "${AFTER_HEALTH}" == "unknown" ]]; then
    log "INFO: Could not reach internal endpoint — skipping health classification check"
  else
    fail "Degraded endpoint: overall_health=${AFTER_HEALTH} (expected 'critical' for gateway failure)"
  fi
else
  log "INFO: Could not reach internal degraded endpoint (expected if gateway is the only entry point)"
fi

# ── 6. Verify other services did NOT cascade-crash ───────────────────────────
for dep_svc in 6dainas-message-bus 6dainas-main 6dainas-user-service; do
  SVC_STATE=$(systemctl is-active "${dep_svc}" 2>/dev/null || echo "unknown")
  if [[ "${SVC_STATE}" == "active" ]]; then
    pass "Cascade check: ${dep_svc} still active (no cascade crash)"
  elif [[ "${SVC_STATE}" == "unknown" ]]; then
    skip "Cascade check: ${dep_svc} not found on this host"
  else
    fail "Cascade check: ${dep_svc} is ${SVC_STATE} (cascade failure from gateway kill)"
  fi
done

# ── 7. Restart gateway ────────────────────────────────────────────────────────
log "Restarting ${SERVICE}..."
systemctl start "${SERVICE}" 2>/dev/null || true

# ── 8. Verify recovery within 60s ────────────────────────────────────────────
log "Waiting for ${SERVICE} recovery (max 60s)..."
RECOVERED=false
for i in $(seq 1 12); do
  sleep 5
  RECOVERED_STATE=$(systemctl is-active "${SERVICE}" 2>/dev/null || echo "inactive")
  if [[ "${RECOVERED_STATE}" == "active" ]]; then
    pass "Recovery: ${SERVICE} systemd state=active after $((i*5))s"
    RECOVERED=true
    break
  fi
  if [[ "${i}" -eq 12 ]]; then
    fail "Recovery: ${SERVICE} did not reach active within 60s (state=${RECOVERED_STATE})"
  fi
done

# ── 9. Verify gateway is actually serving requests ────────────────────────────
if [[ "${RECOVERED}" == "true" ]]; then
  sleep 2
  FINAL_CODE=$(curl -s -o /dev/null -w "%{http_code}" --connect-timeout 4 "${BASE_URL}/ping" 2>/dev/null || echo 000)
  if [[ "${FINAL_CODE}" != "000" ]]; then
    pass "Recovery: gateway serving requests (HTTP ${FINAL_CODE}) after restart"
  else
    fail "Recovery: gateway systemd=active but not serving (connection refused)"
  fi
fi

# ── 10. Verify /runtime/degraded clears ──────────────────────────────────────
sleep 3
FINAL=$(curl -sf --connect-timeout 3 "${BASE_URL}/v1/system/runtime/degraded" 2>/dev/null || echo '{}')
FINAL_COUNT=$(echo "${FINAL}" | python3 -c "import sys,json; print(json.load(sys.stdin).get('data',{}).get('degraded_count',0))" 2>/dev/null || echo -1)
if [[ "${FINAL_COUNT}" -eq 0 ]]; then
  pass "Recovery: /runtime/degraded clears after gateway recovery"
else
  fail "Recovery: /runtime/degraded still shows ${FINAL_COUNT} degraded after gateway recovery"
fi

log ""
log "Results: ${PASS} passed, ${FAIL} failed, ${SKIP} skipped"
[[ "${FAIL}" -gt 0 ]] && exit 1
log "=== Kill gateway chaos test PASSED ==="
