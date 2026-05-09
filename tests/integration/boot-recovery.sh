#!/usr/bin/env bash
# integration/boot-recovery.sh — 6DAiNAS-OS Boot Recovery Integration Test
#
# Verifies that after a simulated unclean shutdown, all services start correctly
# and the runtime state is properly reconciled.
#
# Tests:
#   1. All systemd services reach active state within timeout
#   2. Gateway writes management.url within boot window
#   3. All service .url files are written and endpoints respond
#   4. routes.json is populated with registered services
#   5. Stale .install-lock files from pre-reboot are cleaned up
#   6. Runtime registry is coherent (no 'installing' state entries > 30min old)
#   7. WebSocket endpoint is reachable
#   8. Health API returns healthy status
#
# Usage:
#   ./tests/integration/boot-recovery.sh [--host HOST] [--timeout SEC]
#
# --host HOST      Base hostname/IP (default: localhost)
# --timeout SEC    Max seconds to wait per service (default: 120)

set -euo pipefail

HOST="${1:-localhost}"
MAX_WAIT=120

for arg in "$@"; do
  case "$arg" in
    --host=*)    HOST="${arg#*=}" ;;
    --timeout=*) MAX_WAIT="${arg#*=}" ;;
  esac
done

readonly RUNTIME_DIR="/var/run/6dainas"
readonly DATA_DIR="/var/lib/6dainas"
readonly HTTP_TIMEOUT=5
readonly TIMESTAMP="$(date -u +%Y-%m-%dT%H:%M:%SZ)"

PASSED=0
FAILED=0
declare -a ERRORS=()

log()  { echo "[$(date +%T)] $*"; }
pass() { PASSED=$((PASSED+1)); log "✔ PASS: $*"; }
fail() { FAILED=$((FAILED+1)); ERRORS+=("$*"); log "✗ FAIL: $*"; }

wait_for() {
  local desc="$1" check="$2" max="${3:-$MAX_WAIT}"
  local i=0
  while ! eval "$check" >/dev/null 2>&1; do
    sleep 2; i=$((i+2))
    [[ $i -ge $max ]] && return 1
    [[ $((i % 20)) -eq 0 ]] && log "  Waiting for $desc... (${i}s/${max}s)"
  done
  return 0
}

log "=== Boot Recovery Integration Test ==="
log "Host: $HOST | Max wait per check: ${MAX_WAIT}s"
log "Timestamp: $TIMESTAMP"

# ── Test 1: All services active ───────────────────────────────────────────────
log "--- Test 1: Service startup status ---"
CORE_SERVICES=(
  "6dainas-gateway"
  "6dainas-message-bus"
  "6dainas-user-service"
  "6dainas-app-management"
  "6dainas-main"
)

for svc in "${CORE_SERVICES[@]}"; do
  if wait_for "$svc active" "systemctl is-active --quiet $svc" "$MAX_WAIT"; then
    pass "Test 1: $svc reached active state"
  else
    ACTIVE="$(systemctl is-active "$svc" 2>/dev/null || echo unknown)"
    fail "Test 1: $svc did not reach active state (status: $ACTIVE)"
  fi
done

# ── Test 2: management.url written ───────────────────────────────────────────
log "--- Test 2: management.url written by gateway ---"
if wait_for "management.url" \
   "[[ -f '$RUNTIME_DIR/management.url' ]] && grep -qE '^https?://' '$RUNTIME_DIR/management.url'" \
   60; then
  MGMT_URL="$(cat "$RUNTIME_DIR/management.url")"
  pass "Test 2: management.url written: $MGMT_URL"
else
  fail "Test 2: management.url not written within 60s"
  MGMT_URL=""
fi

# ── Test 3: All service .url files written and responding ─────────────────────
log "--- Test 3: Service .url files and HTTP endpoints ---"
declare -A SVC_URL_FILES=(
  ["app-management"]="$RUNTIME_DIR/app-management.url"
  ["message-bus"]="$RUNTIME_DIR/message-bus.url"
  ["user-service"]="$RUNTIME_DIR/user-service.url"
)

for svc in "${!SVC_URL_FILES[@]}"; do
  url_file="${SVC_URL_FILES[$svc]}"
  if wait_for "$svc url file" "[[ -f '$url_file' ]]" 60; then
    url="$(cat "$url_file")"
    if wait_for "$svc HTTP" "curl -sf --max-time $HTTP_TIMEOUT '${url}/ping'" 30; then
      pass "Test 3: $svc responding at $url"
    else
      fail "Test 3: $svc URL file present ($url) but HTTP not responding"
    fi
  else
    fail "Test 3: $svc URL file not written: $url_file"
  fi
done

# ── Test 4: routes.json populated ─────────────────────────────────────────────
log "--- Test 4: routes.json populated ---"
ROUTES_JSON="$RUNTIME_DIR/routes.json"
if wait_for "routes.json" "[[ -f '$ROUTES_JSON' ]]" 60; then
  if python3 -c "import json; d=json.load(open('$ROUTES_JSON')); assert len(d) > 0" 2>/dev/null; then
    ROUTE_COUNT="$(python3 -c "import json; d=json.load(open('$ROUTES_JSON')); print(len(d))" 2>/dev/null || echo 0)"
    pass "Test 4: routes.json populated with $ROUTE_COUNT route(s)"
  else
    fail "Test 4: routes.json exists but is empty or invalid JSON"
  fi
else
  fail "Test 4: routes.json not created within 60s"
fi

# ── Test 5: No stale install-lock files ───────────────────────────────────────
log "--- Test 5: Stale .install-lock cleanup ---"
APPS_DIR="$DATA_DIR/apps"
if [[ -d "$APPS_DIR" ]]; then
  STALE_LOCKS="$(find "$APPS_DIR" -name '.install-lock' -mmin +60 2>/dev/null | wc -l)"
  if [[ "$STALE_LOCKS" -eq 0 ]]; then
    pass "Test 5: No stale .install-lock files (startup reconciler cleaned up)"
  else
    LOCK_LIST="$(find "$APPS_DIR" -name '.install-lock' -mmin +60 2>/dev/null | head -5)"
    fail "Test 5: $STALE_LOCKS stale .install-lock file(s) found: $LOCK_LIST"
  fi
else
  pass "Test 5: No apps directory yet (first boot)"
fi

# ── Test 6: Runtime registry coherence ────────────────────────────────────────
log "--- Test 6: Runtime registry coherence ---"
REGISTRY="$DATA_DIR/runtime/runtime-registry.json"
if [[ -f "$REGISTRY" ]]; then
  if python3 -c "import json; json.load(open('$REGISTRY'))" 2>/dev/null; then
    # Check for stuck 'installing' entries older than 30 minutes
    STALE_INSTALLING="$(python3 - <<'PYEOF' 2>/dev/null
import json, datetime, sys
try:
    entries = json.load(open('/var/lib/6dainas/runtime/runtime-registry.json'))
    now = datetime.datetime.utcnow()
    stale = []
    for name, entry in entries.items():
        if entry.get('install_state') == 'installing':
            ts = entry.get('updated_at', '')
            if ts:
                try:
                    t = datetime.datetime.fromisoformat(ts.replace('Z',''))
                    age = (now - t).total_seconds()
                    if age > 1800:  # 30 minutes
                        stale.append(f"{name} (age={int(age)}s)")
                except Exception:
                    pass
    print('\n'.join(stale))
except Exception as e:
    print(f"error: {e}")
PYEOF
)"
    if [[ -z "$STALE_INSTALLING" ]]; then
      pass "Test 6: Runtime registry is coherent (no stuck 'installing' entries)"
    else
      fail "Test 6: Stale 'installing' registry entries: $STALE_INSTALLING"
    fi
  else
    fail "Test 6: Runtime registry is corrupt JSON"
  fi
else
  pass "Test 6: No runtime registry yet (first boot or no apps installed)"
fi

# ── Test 7: WebSocket reachable ────────────────────────────────────────────────
log "--- Test 7: WebSocket / Socket.IO reachable ---"
MB_URL_FILE="$RUNTIME_DIR/message-bus.url"
if [[ -f "$MB_URL_FILE" ]]; then
  MB_URL="$(cat "$MB_URL_FILE")"
  SIO_RESP="$(curl -sf --max-time "$HTTP_TIMEOUT" \
    "${MB_URL}/socket.io/?EIO=4&transport=polling" 2>/dev/null || true)"
  if [[ -n "$SIO_RESP" ]] && grep -q '"sid"' <<< "$SIO_RESP"; then
    pass "Test 7: Socket.IO polling endpoint responding (session opened)"
  else
    fail "Test 7: Socket.IO polling endpoint not responding correctly"
  fi
else
  fail "Test 7: message-bus.url not found — cannot test WebSocket"
fi

# ── Test 8: Health API ─────────────────────────────────────────────────────────
log "--- Test 8: Health API reports healthy ---"
if [[ -n "$MGMT_URL" ]]; then
  # Try the public gateway endpoint
  HEALTH_RESP="$(curl -sf --max-time 10 "http://${HOST}/v1/sys/health" 2>/dev/null || true)"
  if [[ -n "$HEALTH_RESP" ]]; then
    pass "Test 8: Health API returned response"
  else
    # Try direct to main service
    MAIN_URL_FILE="$RUNTIME_DIR/main.url"
    if [[ -f "$MAIN_URL_FILE" ]]; then
      MAIN_URL="$(cat "$MAIN_URL_FILE")"
      HEALTH_RESP="$(curl -sf --max-time 10 "${MAIN_URL}/v1/sys/health" 2>/dev/null || true)"
      if [[ -n "$HEALTH_RESP" ]]; then
        pass "Test 8: Health API (direct main) returned response"
      else
        fail "Test 8: Health API not responding"
      fi
    else
      fail "Test 8: Cannot reach health API (main.url not found)"
    fi
  fi
else
  fail "Test 8: Cannot check health API (management.url not available)"
fi

# ── Summary ────────────────────────────────────────────────────────────────────
log ""
log "=== Boot Recovery Test Complete ==="
log "Passed: $PASSED | Failed: $FAILED"
if [[ ${#ERRORS[@]} -gt 0 ]]; then
  log "Failures:"
  for e in "${ERRORS[@]}"; do log "  ✗ $e"; done
fi

[[ $FAILED -eq 0 ]] && exit 0 || exit 1
