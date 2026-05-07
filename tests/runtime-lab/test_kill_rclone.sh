#!/usr/bin/env bash
# tests/runtime-lab/test_kill_rclone.sh — Chaos: kill rclone, verify graceful degradation (Sprint.32)
#
# Validates:
#   1. /runtime/degraded reports rclone as non-critical after kill
#   2. Gateway/UI continues responding — no cascade crash
#   3. rclone auto-recovers and /runtime/degraded clears within 90s
#   4. Cloud mount API returns graceful error (not panic) during outage
#
# Requires: systemctl (root/sudo), curl, jq
# Usage: sudo bash tests/runtime-lab/test_kill_rclone.sh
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

SERVICE="6dainas-rclone"
log "=== Chaos Test: kill ${SERVICE} ==="

# ── 1. Baseline — verify rclone is currently running ─────────────────────────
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

# ── 3. Kill rclone ────────────────────────────────────────────────────────────
log "Killing ${SERVICE}..."
systemctl stop "${SERVICE}" 2>/dev/null || true
sleep 2

KILLED_STATE=$(systemctl is-active "${SERVICE}" 2>/dev/null || echo "inactive")
if [[ "${KILLED_STATE}" == "inactive" || "${KILLED_STATE}" == "failed" ]]; then
  pass "Kill: ${SERVICE} stopped (state=${KILLED_STATE})"
else
  fail "Kill: ${SERVICE} still active after stop (state=${KILLED_STATE})"
fi

# ── 4. Verify /runtime/degraded reports rclone (non-critical) ────────────────
sleep 3
AFTER=$(curl -sf --connect-timeout 3 "${BASE_URL}/v1/system/runtime/degraded" 2>/dev/null || echo '{}')
AFTER_COUNT=$(echo "${AFTER}" | python3 -c "import sys,json; print(json.load(sys.stdin).get('data',{}).get('degraded_count',0))" 2>/dev/null || echo -1)
AFTER_HEALTH=$(echo "${AFTER}" | python3 -c "import sys,json; print(json.load(sys.stdin).get('data',{}).get('overall_health','unknown'))" 2>/dev/null || echo "unknown")

if [[ "${AFTER_COUNT}" -gt 0 ]]; then
  pass "Degraded endpoint: correctly reports ${AFTER_COUNT} degraded service(s)"
else
  fail "Degraded endpoint: still shows 0 degraded after rclone kill (expected >0)"
fi

# rclone is non-critical — system should be 'degraded', not 'critical'
if [[ "${AFTER_HEALTH}" == "degraded" ]]; then
  pass "Degraded endpoint: overall_health=degraded (correct — rclone is non-critical)"
elif [[ "${AFTER_HEALTH}" == "critical" ]]; then
  fail "Degraded endpoint: overall_health=critical (wrong — rclone should be non-critical)"
else
  log "INFO: overall_health=${AFTER_HEALTH} (unexpected but not failing)"
fi

# ── 5. UI/gateway still responds ─────────────────────────────────────────────
UI_CODE=$(curl -s -o /dev/null -w "%{http_code}" --connect-timeout 4 "${BASE_URL}/ping" 2>/dev/null || echo 000)
if [[ "${UI_CODE}" != "000" ]]; then
  pass "UI resilience: gateway still responds (HTTP ${UI_CODE}) after rclone kill"
else
  fail "UI resilience: gateway stopped responding after rclone kill (cascade failure)"
fi

# ── 6. Cloud mount API returns graceful error (not 5xx panic) ────────────────
CLOUD_CODE=$(curl -s -o /dev/null -w "%{http_code}" --connect-timeout 4 \
  "${BASE_URL}/v1/cloud/drives" 2>/dev/null || echo 000)
# Acceptable: 503 (Service Unavailable — rclone down), 200 (cached list), 401 (unauth)
# Not acceptable: 000 (hung), 500 (panic/crash), or any timeout
if [[ "${CLOUD_CODE}" == "000" ]]; then
  fail "Cloud API: no response after rclone kill (gateway hung on rclone dependency)"
elif [[ "${CLOUD_CODE}" == "500" ]]; then
  fail "Cloud API: returned 500 (panic) after rclone kill (expected graceful 503 or cached 200)"
else
  pass "Cloud API: graceful response (HTTP ${CLOUD_CODE}) during rclone outage"
fi

# ── 7. Restart rclone ────────────────────────────────────────────────────────
log "Restarting ${SERVICE}..."
systemctl start "${SERVICE}" 2>/dev/null || true

# ── 8. Verify recovery within 90s (rclone needs time to mount) ───────────────
log "Waiting for ${SERVICE} recovery (max 90s)..."
for i in $(seq 1 18); do
  sleep 5
  RECOVERED_STATE=$(systemctl is-active "${SERVICE}" 2>/dev/null || echo "inactive")
  if [[ "${RECOVERED_STATE}" == "active" ]]; then
    pass "Recovery: ${SERVICE} recovered after $((i*5))s"
    break
  fi
  if [[ "${i}" -eq 18 ]]; then
    fail "Recovery: ${SERVICE} did not recover within 90s (state=${RECOVERED_STATE})"
  fi
done

# ── 9. Verify /runtime/degraded clears ───────────────────────────────────────
sleep 5
FINAL=$(curl -sf --connect-timeout 3 "${BASE_URL}/v1/system/runtime/degraded" 2>/dev/null || echo '{}')
FINAL_COUNT=$(echo "${FINAL}" | python3 -c "import sys,json; print(json.load(sys.stdin).get('data',{}).get('degraded_count',0))" 2>/dev/null || echo -1)
if [[ "${FINAL_COUNT}" -eq 0 ]]; then
  pass "Recovery: /runtime/degraded clears after rclone recovery"
else
  fail "Recovery: /runtime/degraded still shows ${FINAL_COUNT} degraded after recovery"
fi

log ""
log "Results: ${PASS} passed, ${FAIL} failed, ${SKIP} skipped"
[[ "${FAIL}" -gt 0 ]] && exit 1
log "=== Kill rclone chaos test PASSED ==="
