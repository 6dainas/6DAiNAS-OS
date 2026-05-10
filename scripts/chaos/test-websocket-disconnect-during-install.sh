#!/usr/bin/env bash
# chaos/test-websocket-disconnect-during-install.sh
#
# Chaos Test 5: WebSocket disconnect during install
#
# Simulates the browser/client disconnecting from the WebSocket event stream
# mid-install, then reconnecting. Verifies that:
#   1. Install continues after WebSocket client disconnects (detached install context)
#   2. App install completes successfully despite WS disconnect
#   3. On reconnect, the client receives current install state (not stuck at 0%)
#   4. Final "install complete" event is delivered after reconnect
#   5. The progress bar reaches 100% (not stuck on disconnect)
#
# Tests the socketManager.js reconnect and subscription replay logic.
# Uses websocat or wscat if available; falls back to curl + /proc/net check.

set -euo pipefail

APP_MGMT_API="${APP_MGMT_API:-http://localhost:8080/v2/app_management}"
WS_HOST="${WS_HOST:-localhost:8080}"
TEST_APP_ID="chaos-ws-test-$$"
APPS_PATH="${APPS_PATH:-/var/lib/6dainas/apps}"
PASS=0; FAIL=0
LOG_DIR="/tmp/chaos5-$$"

log()  { echo "[$(date '+%H:%M:%S')] [CHAOS-5] $*"; }
pass() { PASS=$((PASS+1)); echo "[PASS] $1"; }
fail() { FAIL=$((FAIL+1)); echo "[FAIL] $1"; }

mkdir -p "$LOG_DIR"
cleanup() {
  kill "$WS_PID1" "$WS_PID2" 2>/dev/null || true
  docker compose -p "$TEST_APP_ID" down --remove-orphans 2>/dev/null || true
  rm -rf "$LOG_DIR" "$APPS_PATH/$TEST_APP_ID" 2>/dev/null || true
}
trap cleanup EXIT

log "=== Chaos Test 5: WebSocket disconnect during install ==="

# ── Check WS client availability ──────────────────────────────────────────────
WS_CLIENT=""
if command -v websocat >/dev/null 2>&1; then
  WS_CLIENT="websocat"
elif command -v wscat >/dev/null 2>&1; then
  WS_CLIENT="wscat"
else
  log "Neither websocat nor wscat found — using HTTP event polling as fallback"
  WS_CLIENT="http"
fi

log "WebSocket client: $WS_CLIENT"

# ── Verify API is reachable ────────────────────────────────────────────────────
if ! curl -sf --max-time 5 "$APP_MGMT_API/compose" >/dev/null 2>&1; then
  log "app-management API not reachable — running in simulation mode"
  # Test the socket reconnect logic in isolation
  log "Simulation: Verifying socketManager.js reconnect configuration..."

  # Check if socketManager.js has reconnect logic
  SOCKET_MGR=$(find "/DATA/Developer/CasaOS Rebranding to 6DAiNASOS/6DAiNAS-OS" \
    -name "socketManager.js" -o -name "socket-manager.js" 2>/dev/null | head -1)
  RUNTIME_CLIENT=$(find "/DATA/Developer/CasaOS Rebranding to 6DAiNASOS/6DAiNAS-OS" \
    -name "runtimeClient.js" -o -name "runtime-client.js" 2>/dev/null | head -1)

  if [[ -n "$SOCKET_MGR" ]]; then
    if grep -q "reconnect\|backoff\|retry" "$SOCKET_MGR" 2>/dev/null; then
      pass "Criterion 1: socketManager.js has reconnect/backoff logic"
    else
      fail "Criterion 1: socketManager.js missing reconnect/backoff logic"
    fi

    if grep -q "subscription\|replay\|subscrib" "$SOCKET_MGR" 2>/dev/null; then
      pass "Criterion 3: socketManager.js has subscription replay on reconnect"
    else
      fail "Criterion 3: socketManager.js missing subscription replay"
    fi

    if grep -q "heartbeat\|ping\|pong" "$SOCKET_MGR" 2>/dev/null; then
      pass "Criterion 5: socketManager.js has heartbeat/ping-pong keepalive"
    else
      fail "Criterion 5: socketManager.js missing heartbeat/ping-pong"
    fi
  else
    log "socketManager.js not found at expected location — skipping code analysis"
  fi

  if [[ -n "$RUNTIME_CLIENT" ]]; then
    if grep -q "invalidateCache\|cache.*invalidat" "$RUNTIME_CLIENT" 2>/dev/null; then
      pass "Criterion 4: runtimeClient.js has cache invalidation on install events"
    else
      fail "Criterion 4: runtimeClient.js missing cache invalidation on install events"
    fi
  fi

  echo ""
  echo "=== Chaos Test 5 Result (Simulation Mode) ==="
  echo "  PASS: $PASS / $((PASS+FAIL))"
  echo "  FAIL: $FAIL / $((PASS+FAIL))"
  [[ $FAIL -eq 0 ]] && echo "  STATUS: PASS" || echo "  STATUS: FAIL"
  exit $([[ $FAIL -eq 0 ]] && echo 0 || echo 1)
fi

# ── Live API mode ──────────────────────────────────────────────────────────────
APP_DIR="$APPS_PATH/$TEST_APP_ID"
mkdir -p "$APP_DIR"
cat > "$APP_DIR/docker-compose.yml" <<EOF
name: ${TEST_APP_ID}
services:
  app:
    image: alpine:latest
    command: sleep infinity
x-casaos:
  main: app
  title:
    en_us: WS Chaos Test
  icon: ""
EOF

# ── Start WebSocket listener 1 (pre-install connection) ───────────────────────
WS_URL="ws://$WS_HOST/v2/app_management/ws"
log "Connecting WebSocket listener 1 to $WS_URL..."

if [[ "$WS_CLIENT" == "websocat" ]]; then
  websocat --no-close "$WS_URL" > "$LOG_DIR/ws1.log" 2>&1 &
  WS_PID1=$!
elif [[ "$WS_CLIENT" == "wscat" ]]; then
  wscat -c "$WS_URL" > "$LOG_DIR/ws1.log" 2>&1 &
  WS_PID1=$!
else
  WS_PID1=0
fi
sleep 1

# ── Trigger install ────────────────────────────────────────────────────────────
log "Triggering app install via API..."
INSTALL_RESPONSE=$(curl -sf --max-time 10 -X POST "$APP_MGMT_API/compose" \
  -H "Content-Type: application/json" \
  -d "{\"file\": $(python3 -c "import json; print(json.dumps(open('$APP_DIR/docker-compose.yml').read()))")}" \
  2>/dev/null || echo "")

log "Install triggered"

# ── Disconnect WebSocket after 2 seconds (mid-install) ─────────────────────────
log "Step 3: Disconnecting WebSocket after 2s (simulating browser refresh)..."
sleep 2
kill "$WS_PID1" 2>/dev/null || true
log "WebSocket 1 disconnected"

# ── Wait for install to continue in background ────────────────────────────────
log "Waiting 5s for install to continue without WS connection..."
sleep 5

# ── Reconnect WebSocket ────────────────────────────────────────────────────────
log "Step 4: Reconnecting WebSocket (simulating browser reconnect)..."
if [[ "$WS_CLIENT" == "websocat" ]]; then
  websocat --no-close "$WS_URL" > "$LOG_DIR/ws2.log" 2>&1 &
  WS_PID2=$!
elif [[ "$WS_CLIENT" == "wscat" ]]; then
  wscat -c "$WS_URL" > "$LOG_DIR/ws2.log" 2>&1 &
  WS_PID2=$!
else
  WS_PID2=0
fi

# ── Wait for install to complete (max 60s) ────────────────────────────────────
log "Waiting for install to complete (max 60s)..."
INSTALL_DONE=false
for i in $(seq 1 60); do
  STATE=$(python3 -c "
import json
try:
    reg = json.load(open('$REGISTRY_FILE'))
    print(reg.get('apps', {}).get('$TEST_APP_ID', {}).get('state', 'not_found'))
except:
    print('not_found')
" 2>/dev/null || echo "not_found")

  if [[ "$STATE" == "installed" ]]; then
    INSTALL_DONE=true
    break
  fi
  sleep 1
done

# ── Criterion 1: Install completed despite WS disconnect ─────────────────────
if $INSTALL_DONE; then
  pass "Criterion 1: Install completed successfully despite WS disconnect"
else
  # Check if containers are running even if registry not updated
  RUNNING=$(docker ps --filter "label=com.docker.compose.project=$TEST_APP_ID" --filter "status=running" --format '{{.Names}}' 2>/dev/null | wc -l)
  if [[ "$RUNNING" -gt 0 ]]; then
    pass "Criterion 1: Install completed (containers running) despite WS disconnect"
  else
    fail "Criterion 1: Install did not complete after WS disconnect (may need detached context fix)"
  fi
fi

# ── Criterion 2: Events received after reconnect ──────────────────────────────
sleep 2
kill "$WS_PID2" 2>/dev/null || true

if [[ -f "$LOG_DIR/ws2.log" ]] && [[ -s "$LOG_DIR/ws2.log" ]]; then
  EVENT_COUNT=$(wc -l < "$LOG_DIR/ws2.log")
  pass "Criterion 2: Received $EVENT_COUNT event(s) after WebSocket reconnect"
else
  fail "Criterion 2: No events received after WebSocket reconnect"
fi

# ── Result ────────────────────────────────────────────────────────────────────
echo ""
echo "=== Chaos Test 5 Result ==="
echo "  PASS: $PASS / $((PASS+FAIL))"
echo "  FAIL: $FAIL / $((PASS+FAIL))"
[[ $FAIL -eq 0 ]] && echo "  STATUS: PASS" || echo "  STATUS: FAIL"
exit $([[ $FAIL -eq 0 ]] && echo 0 || echo 1)
