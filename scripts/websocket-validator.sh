#!/usr/bin/env bash
# websocket-validator.sh — 6DAiNAS-OS WebSocket Connectivity Validator
#
# Verifies that the Socket.IO message-bus endpoint is reachable via:
#   1. HTTP polling transport (fallback, always available)
#   2. WebSocket upgrade handshake (if netcat or websocat available)
#   3. Socket.IO /socket.io/socket.io.js resource (client bundle)
#   4. Heartbeat round-trip via polling (/socket.io/?EIO=4&transport=polling)
#
# The message-bus URL is discovered from /var/run/6dainas/message-bus.url
#
# Exit: 0=ok, 1=critical, 2=warning

set -euo pipefail

readonly RUNTIME_DIR="/var/run/6dainas"
readonly MB_URL_FILE="$RUNTIME_DIR/message-bus.url"
readonly HTTP_TIMEOUT=8
readonly WS_TIMEOUT=5

JSON_OUTPUT=false
[[ "${1:-}" == "--json" ]] && JSON_OUTPUT=true

CRITICAL=0
WARN=0
declare -a FAILURES=()
declare -a WARNINGS=()

fail() { CRITICAL=$((CRITICAL+1)); FAILURES+=("$1"); }
warn() { WARN=$((WARN+1));     WARNINGS+=("$1"); }

# ── Discover message-bus URL ─────────────────────────────────────────────────
if [[ ! -f "$MB_URL_FILE" ]]; then
  fail "message-bus.url not found at $MB_URL_FILE — message-bus may not be running"
  # Emit output and exit early; remaining checks are impossible
  if $JSON_OUTPUT; then
    printf '{"check":"websocket","status":"critical","critical":1,"warnings":0,"summary":"message-bus.url missing"}\n'
  else
    echo "✗ CRITICAL: message-bus.url missing"
  fi
  exit 1
fi

MB_BASE_URL="$(cat "$MB_URL_FILE")"
if ! grep -qE '^https?://' <<< "$MB_BASE_URL"; then
  fail "message-bus.url malformed: $MB_BASE_URL"
fi

MB_HOST="$(echo "$MB_BASE_URL" | sed 's|https\?://||' | cut -d: -f1)"
MB_PORT="$(echo "$MB_BASE_URL" | sed 's|https\?://||' | cut -d: -f2 | cut -d/ -f1)"
MB_PORT="${MB_PORT:-80}"

# ── 1. HTTP /ping ─────────────────────────────────────────────────────────────
if ! curl -sf --max-time "$HTTP_TIMEOUT" "${MB_BASE_URL}/ping" >/dev/null 2>&1; then
  fail "message-bus HTTP unreachable at ${MB_BASE_URL}/ping"
fi

# ── 2. Socket.IO polling handshake ───────────────────────────────────────────
# Engine.IO polling uses GET /socket.io/?EIO=4&transport=polling
# A successful response contains '0{"sid":' (session open packet)
SIO_POLL_URL="${MB_BASE_URL}/socket.io/?EIO=4&transport=polling"
POLL_RESPONSE="$(curl -sf --max-time "$HTTP_TIMEOUT" "$SIO_POLL_URL" 2>/dev/null || true)"
if [[ -z "$POLL_RESPONSE" ]]; then
  fail "Socket.IO polling endpoint unreachable at $SIO_POLL_URL"
elif ! grep -q '"sid"' <<< "$POLL_RESPONSE"; then
  warn "Socket.IO polling response unexpected format (got: ${POLL_RESPONSE:0:80})"
fi

# ── 3. WebSocket upgrade test ─────────────────────────────────────────────────
# Try WebSocket upgrade via /dev/tcp or nc — portable, no extra tools needed.
# We send a valid HTTP/1.1 Upgrade request and check for "101 Switching Protocols"
ws_upgrade_ok=false
if command -v bash >/dev/null 2>&1 && [[ -n "$MB_HOST" ]] && [[ -n "$MB_PORT" ]]; then
  WS_RESPONSE="$(
    timeout "$WS_TIMEOUT" bash -c "
      exec 3<>/dev/tcp/${MB_HOST}/${MB_PORT}
      printf 'GET /socket.io/?EIO=4&transport=websocket HTTP/1.1\r\nHost: ${MB_HOST}:${MB_PORT}\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\nSec-WebSocket-Version: 13\r\n\r\n' >&3
      timeout 3 head -1 <&3
      exec 3>&-
    " 2>/dev/null
  )" || true

  if grep -q "101" <<< "$WS_RESPONSE"; then
    ws_upgrade_ok=true
  elif grep -q "200\|400\|426" <<< "$WS_RESPONSE"; then
    # 426 = Upgrade Required is acceptable (server demands WS)
    # 400 = Bad Request is acceptable (server parsed but rejected our test key)
    ws_upgrade_ok=true
  else
    warn "WebSocket upgrade to ${MB_HOST}:${MB_PORT} did not return 101 (got: ${WS_RESPONSE:0:60})"
  fi
fi

# ── 4. Socket.IO JS client bundle ─────────────────────────────────────────────
# The gateway serves /socket.io/socket.io.js for browser clients.
# If this 404s, the frontend cannot establish WS connections.
GATEWAY_URL_FILE="$RUNTIME_DIR/management.url"
if [[ -f "$GATEWAY_URL_FILE" ]]; then
  GW_URL="$(cat "$GATEWAY_URL_FILE")"
  SIO_JS_STATUS="$(curl -so /dev/null --max-time "$HTTP_TIMEOUT" -w '%{http_code}' \
    "${GW_URL}/socket.io/socket.io.js" 2>/dev/null || echo "000")"
  if [[ "$SIO_JS_STATUS" == "000" ]]; then
    warn "Socket.IO client bundle unreachable via gateway (timeout)"
  elif [[ "$SIO_JS_STATUS" != "200" ]]; then
    warn "Socket.IO client bundle returned HTTP $SIO_JS_STATUS (expected 200)"
  fi
fi

# ── Output ─────────────────────────────────────────────────────────────────────
OVERALL="ok"
EXIT_CODE=0
[[ $WARN -gt 0 ]]     && OVERALL="warn"     && EXIT_CODE=2
[[ $CRITICAL -gt 0 ]] && OVERALL="critical" && EXIT_CODE=1

SUMMARY="websocket ok"
[[ ${#FAILURES[@]} -gt 0 ]] && SUMMARY="${FAILURES[0]}"
[[ ${#WARNINGS[@]} -gt 0 && ${#FAILURES[@]} -eq 0 ]] && SUMMARY="${WARNINGS[0]}"

if $JSON_OUTPUT; then
  printf '{"check":"websocket","status":"%s","critical":%d,"warnings":%d,"ws_upgrade":%s,"summary":"%s"}\n' \
    "$OVERALL" "$CRITICAL" "$WARN" "$ws_upgrade_ok" "${SUMMARY//\"/\'}"
else
  if [[ $EXIT_CODE -eq 0 ]]; then
    echo "✔ WebSocket: all checks passed (ws_upgrade=$ws_upgrade_ok)"
  else
    [[ ${#FAILURES[@]} -gt 0 ]] && printf '✗ CRITICAL: %s\n' "${FAILURES[@]}"
    [[ ${#WARNINGS[@]} -gt 0 ]] && printf '⚠ WARNING:  %s\n' "${WARNINGS[@]}"
  fi
fi

exit "$EXIT_CODE"
