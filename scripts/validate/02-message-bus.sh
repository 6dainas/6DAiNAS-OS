#!/usr/bin/env bash
# scripts/validate/02-message-bus.sh — Message-bus reliability validator
#
# Checks:
#   1. 6dainas-message-bus.service is active
#   2. message-bus.url exists and is reachable
#   3. Socket.IO polling handshake succeeds (EIO=4)
#   4. systemd start-limit state (warns if service is at burst limit)
#   5. Event type subscription count (at least one subscriber = local-storage)
#
# Exit: 0=ok  1=critical  2=warning

set -euo pipefail

readonly RUNTIME_DIR="/var/run/6dainas"
readonly MB_URL_FILE="$RUNTIME_DIR/message-bus.url"
readonly HTTP_TIMEOUT=8

JSON_OUTPUT=false
[[ "${1:-}" == "--json" ]] && JSON_OUTPUT=true

CRITICAL=0
WARN=0
declare -a FAILURES=()
declare -a WARNINGS=()

fail() { CRITICAL=$((CRITICAL+1)); FAILURES+=("$1"); }
warn() { WARN=$((WARN+1)); WARNINGS+=("$1"); }

# ── 1. Service unit state ─────────────────────────────────────────────────────
if command -v systemctl >/dev/null 2>&1; then
  if ! systemctl is-active --quiet 6dainas-message-bus 2>/dev/null; then
    fail "6dainas-message-bus.service is not active"
  fi
  # Check start-limit state — if in "start-limit-hit" state the service is dead
  UNIT_STATE="$(systemctl show -p ActiveState --value 6dainas-message-bus 2>/dev/null || echo unknown)"
  SUB_STATE="$(systemctl show -p SubState --value 6dainas-message-bus 2>/dev/null || echo unknown)"
  if [[ "$SUB_STATE" == "start-limit-hit" ]]; then
    fail "message-bus.service hit systemd StartLimitBurst — service is permanently stopped until: systemctl reset-failed 6dainas-message-bus && systemctl start 6dainas-message-bus"
  fi
fi

# ── 2. message-bus.url ────────────────────────────────────────────────────────
if [[ ! -f "$MB_URL_FILE" ]]; then
  fail "message-bus.url MISSING at $MB_URL_FILE"
elif [[ ! -s "$MB_URL_FILE" ]]; then
  fail "message-bus.url is EMPTY"
else
  MB_URL="$(cat "$MB_URL_FILE")"
  if ! grep -qE '^https?://' <<< "$MB_URL"; then
    fail "message-bus.url MALFORMED: $MB_URL"
  else
    # ── 3. HTTP /ping ────────────────────────────────────────────────────────
    if ! curl -sf --max-time "$HTTP_TIMEOUT" "${MB_URL}/ping" >/dev/null 2>&1; then
      fail "message-bus HTTP UNREACHABLE at ${MB_URL}/ping"
    else
      # ── 4. Socket.IO polling handshake ──────────────────────────────────
      SIO_URL="${MB_URL}/socket.io/?EIO=4&transport=polling"
      POLL_RESP="$(curl -sf --max-time "$HTTP_TIMEOUT" "$SIO_URL" 2>/dev/null || true)"
      if [[ -z "$POLL_RESP" ]]; then
        fail "Socket.IO polling endpoint unreachable at $SIO_URL"
      elif ! grep -q '"sid"' <<< "$POLL_RESP"; then
        warn "Socket.IO polling response has unexpected format (got: ${POLL_RESP:0:80})"
      fi

      # ── 5. Event type count ───────────────────────────────────────────────
      EVENT_COUNT=0
      EVENT_RESP="$(curl -sf --max-time "$HTTP_TIMEOUT" "${MB_URL}/v1/message_bus/event?event_source=6dainas:local-storage:disk:0:change" 2>/dev/null || true)"
      if [[ -n "$EVENT_RESP" ]]; then
        EVENT_COUNT=1  # event source is registered
      fi
      # Try the event types listing endpoint (CasaOS pattern)
      TYPES_RESP="$(curl -sf --max-time "$HTTP_TIMEOUT" "${MB_URL}/v1/message_bus/event_types" 2>/dev/null || true)"
      if [[ -n "$TYPES_RESP" ]]; then
        EVENT_COUNT="$(echo "$TYPES_RESP" | python3 -c "import json,sys; d=json.load(sys.stdin); print(len(d.get('data',[])) if isinstance(d.get('data',[]),list) else 0)" 2>/dev/null || echo 0)"
        if [[ "$EVENT_COUNT" -eq 0 ]]; then
          warn "message-bus has 0 registered event types — local-storage may not have started yet"
        fi
      fi
    fi
  fi
fi

# ── Output ────────────────────────────────────────────────────────────────────
OVERALL="ok"
EXIT_CODE=0
[[ $WARN -gt 0 ]]     && OVERALL="warn"     && EXIT_CODE=2
[[ $CRITICAL -gt 0 ]] && OVERALL="critical" && EXIT_CODE=1

SUMMARY="message-bus ok"
[[ ${#FAILURES[@]} -gt 0 ]] && SUMMARY="${FAILURES[0]}"
[[ ${#WARNINGS[@]} -gt 0 && ${#FAILURES[@]} -eq 0 ]] && SUMMARY="${WARNINGS[0]}"

if $JSON_OUTPUT; then
  printf '{"check":"message-bus","status":"%s","critical":%d,"warnings":%d,"event_types":%d,"summary":"%s"}\n' \
    "$OVERALL" "$CRITICAL" "$WARN" "${EVENT_COUNT:-0}" "${SUMMARY//\"/\'}"
else
  if [[ $EXIT_CODE -eq 0 ]]; then
    echo "  message-bus: all checks passed"
  else
    [[ ${#FAILURES[@]} -gt 0 ]] && printf '  CRITICAL: %s\n' "${FAILURES[@]}"
    [[ ${#WARNINGS[@]} -gt 0 ]] && printf '  WARNING:  %s\n' "${WARNINGS[@]}"
  fi
fi

exit "$EXIT_CODE"
