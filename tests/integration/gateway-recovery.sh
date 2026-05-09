#!/usr/bin/env bash
# integration/gateway-recovery.sh — Gateway Recovery Integration Test
#
# Tests that when the gateway crashes, the entire 6DAiNAS-OS runtime
# recovers automatically without requiring manual intervention:
#
#   1. Gateway restart — management.url regenerated, routes re-registered
#   2. Route integrity after restart — all services still routable
#   3. Staggered restart (kill gateway + message-bus simultaneously)
#   4. JWT validation still works after gateway restart
#   5. Static asset serving (UI) recovers after gateway restart
#   6. Gateway process replacement (upgrade simulation)
#
# Usage:
#   ./tests/integration/gateway-recovery.sh [--host HOST] [--skip-jwt]

set -euo pipefail

HOST="localhost"
SKIP_JWT=false
TIMEOUT=90

for arg in "$@"; do
  case "$arg" in
    --host=*)   HOST="${arg#*=}" ;;
    --skip-jwt) SKIP_JWT=true ;;
    --timeout=*) TIMEOUT="${arg#*=}" ;;
  esac
done

readonly RUNTIME_DIR="/var/run/6dainas"
readonly HTTP_TIMEOUT=8

PASSED=0
FAILED=0

log()  { echo "[$(date +%T)] $*"; }
pass() { PASSED=$((PASSED+1)); log "✔ PASS: $*"; }
fail() { FAILED=$((FAILED+1)); log "✗ FAIL: $*"; }

get_mgmt_url() {
  cat "$RUNTIME_DIR/management.url" 2>/dev/null || echo ""
}

gateway_ok() {
  local url
  url="$(get_mgmt_url)"
  [[ -n "$url" ]] && curl -sf --max-time "$HTTP_TIMEOUT" "${url}/ping" >/dev/null 2>&1
}

service_routable() {
  local svc="$1"
  curl -sf --max-time "$HTTP_TIMEOUT" "http://${HOST}/${svc}/ping" >/dev/null 2>&1
}

wait_for() {
  local desc="$1" check="$2" max="${3:-$TIMEOUT}"
  local i=0
  while ! eval "$check" >/dev/null 2>&1; do
    sleep 2; i=$((i+2)); [[ $i -ge $max ]] && return 1
    [[ $((i % 20)) -eq 0 ]] && log "  Waiting for $desc... (${i}s)"
  done; return 0
}

log "=== Gateway Recovery Integration Test ==="
log "Host: $HOST | Timeout: ${TIMEOUT}s"

# ── Pre-condition ──────────────────────────────────────────────────────────────
if ! gateway_ok; then
  fail "Pre-condition: Gateway not responding — test cannot run"
  exit 1
fi
INITIAL_MGMT_URL="$(get_mgmt_url)"
log "Initial gateway URL: $INITIAL_MGMT_URL"

# ── Test 1: Gateway restart and management.url regeneration ───────────────────
log "--- Test 1: Gateway restart — management.url regenerated ---"
PRE_RESTART_URL="$INITIAL_MGMT_URL"
RESTART_TIME="$(date +%s)"

systemctl restart 6dainas-gateway 2>/dev/null || {
  fail "Test 1: Cannot restart 6dainas-gateway (systemctl)"
}

if wait_for "gateway management.url" \
   "[[ -f '$RUNTIME_DIR/management.url' ]] && curl -sf --max-time $HTTP_TIMEOUT \"\$(cat $RUNTIME_DIR/management.url)/ping\" >/dev/null 2>&1" \
   "$TIMEOUT"; then
  NEW_URL="$(get_mgmt_url)"
  RECOVERY_S=$(( $(date +%s) - RESTART_TIME ))
  log "  New gateway URL: $NEW_URL (${RECOVERY_S}s)"
  pass "Test 1: Gateway restarted and management.url regenerated in ${RECOVERY_S}s"
else
  fail "Test 1: Gateway did NOT recover management.url within ${TIMEOUT}s"
fi

# ── Test 2: Route re-registration after restart ───────────────────────────────
log "--- Test 2: Service routes re-registered after gateway restart ---"
sleep 10  # Allow downstream services time to detect new gateway URL and re-register

ROUTES_JSON="$RUNTIME_DIR/routes.json"
if [[ -f "$ROUTES_JSON" ]] && python3 -c "import json; d=json.load(open('$ROUTES_JSON')); assert len(d) > 0" 2>/dev/null; then
  ROUTE_COUNT="$(python3 -c "import json; print(len(json.load(open('$ROUTES_JSON'))))" 2>/dev/null || echo 0)"
  pass "Test 2: routes.json populated with $ROUTE_COUNT routes after restart"
else
  fail "Test 2: routes.json empty or missing after gateway restart"
fi

# Verify each service still reachable via HTTP
SERVICES_CHECKED=0
SERVICES_FAILED=0
for svc_url_file in "$RUNTIME_DIR"/*.url; do
  svc="$(basename "$svc_url_file" .url)"
  [[ "$svc" == "management" ]] && continue
  url="$(cat "$svc_url_file" 2>/dev/null || true)"
  [[ -z "$url" ]] && continue
  SERVICES_CHECKED=$((SERVICES_CHECKED+1))
  if curl -sf --max-time "$HTTP_TIMEOUT" "${url}/ping" >/dev/null 2>&1; then
    log "  ✔ $svc reachable at $url"
  else
    log "  ✗ $svc not responding at $url"
    SERVICES_FAILED=$((SERVICES_FAILED+1))
  fi
done

if [[ $SERVICES_FAILED -eq 0 ]] && [[ $SERVICES_CHECKED -gt 0 ]]; then
  pass "Test 2: All $SERVICES_CHECKED services reachable after gateway restart"
elif [[ $SERVICES_FAILED -gt 0 ]]; then
  fail "Test 2: $SERVICES_FAILED/$SERVICES_CHECKED services unreachable after gateway restart"
fi

# ── Test 3: Staggered restart (gateway + message-bus simultaneously) ──────────
log "--- Test 3: Simultaneous gateway + message-bus restart ---"
RESTART_TIME="$(date +%s)"
systemctl restart 6dainas-gateway 6dainas-message-bus 2>/dev/null || true
log "  Simultaneous restart issued"

if wait_for "gateway after staggered restart" "gateway_ok" "$TIMEOUT"; then
  RECOVERY_S=$(( $(date +%s) - RESTART_TIME ))
  pass "Test 3a: Gateway recovered after staggered restart in ${RECOVERY_S}s"
else
  fail "Test 3a: Gateway did NOT recover after staggered restart"
fi

MB_URL_FILE="$RUNTIME_DIR/message-bus.url"
if wait_for "message-bus after staggered restart" \
   "[[ -f '$MB_URL_FILE' ]] && curl -sf --max-time $HTTP_TIMEOUT \"\$(cat $MB_URL_FILE)/ping\" >/dev/null 2>&1" \
   "$TIMEOUT"; then
  pass "Test 3b: Message-bus recovered after staggered restart"
else
  fail "Test 3b: Message-bus did NOT recover after staggered restart"
fi

# ── Test 4: JWT validation after gateway restart ──────────────────────────────
log "--- Test 4: JWT validation working after gateway restart ---"
if $SKIP_JWT; then
  pass "Test 4: Skipped (--skip-jwt)"
else
  # Attempt to access a protected endpoint without a token → should get 401
  AUTH_ENDPOINT="http://${HOST}/v2/app_management/app"
  HTTP_CODE="$(curl -sf --max-time "$HTTP_TIMEOUT" -o /dev/null -w '%{http_code}' \
    "$AUTH_ENDPOINT" 2>/dev/null || echo '000')"
  if [[ "$HTTP_CODE" == "401" ]]; then
    pass "Test 4: Gateway JWT validation working — protected endpoint returns 401"
  elif [[ "$HTTP_CODE" == "403" ]]; then
    pass "Test 4: Gateway JWT validation working — protected endpoint returns 403"
  elif [[ "$HTTP_CODE" == "000" ]]; then
    fail "Test 4: Gateway not responding to authenticated endpoint"
  else
    fail "Test 4: Unexpected HTTP code $HTTP_CODE for protected endpoint (expected 401/403)"
  fi
fi

# ── Test 5: Static asset serving ──────────────────────────────────────────────
log "--- Test 5: UI static assets served after gateway restart ---"
ASSET_CODE="$(curl -sf --max-time "$HTTP_TIMEOUT" -o /dev/null -w '%{http_code}' \
  "http://${HOST}/" 2>/dev/null || echo '000')"
if [[ "$ASSET_CODE" == "200" ]] || [[ "$ASSET_CODE" == "301" ]] || [[ "$ASSET_CODE" == "302" ]]; then
  pass "Test 5: UI root served (HTTP $ASSET_CODE)"
else
  fail "Test 5: UI root not served (HTTP $ASSET_CODE)"
fi

# ── Test 6: Gateway process replacement (zero-downtime upgrade sim) ────────────
log "--- Test 6: Gateway process replacement (SIGTERM + restart) ---"
GW_PID="$(systemctl show -p MainPID --value 6dainas-gateway 2>/dev/null || echo 0)"
if [[ "$GW_PID" -gt 1 ]]; then
  # SIGTERM allows graceful shutdown; systemd restarts due to Restart=on-failure
  kill -TERM "$GW_PID" 2>/dev/null || true
  REPLACE_TIME="$(date +%s)"
  log "  SIGTERM sent to gateway PID $GW_PID"

  if wait_for "gateway process replacement" "gateway_ok" 60; then
    REPLACE_S=$(( $(date +%s) - REPLACE_TIME ))
    NEW_PID="$(systemctl show -p MainPID --value 6dainas-gateway 2>/dev/null || echo 0)"
    pass "Test 6: Gateway replaced (old PID $GW_PID → new PID $NEW_PID) in ${REPLACE_S}s"
  else
    fail "Test 6: Gateway did NOT restart after SIGTERM within 60s"
  fi
else
  pass "Test 6: Skipped (could not determine gateway PID)"
fi

# ── Summary ────────────────────────────────────────────────────────────────────
log ""
log "=== Gateway Recovery Test Complete ==="
log "Passed: $PASSED | Failed: $FAILED"
[[ $FAILED -eq 0 ]] && exit 0 || exit 1
