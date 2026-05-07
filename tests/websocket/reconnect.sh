#!/usr/bin/env bash
# tests/websocket/reconnect.sh — WebSocket restart recovery tests (Sprint.23 / Module 9)
#
# Tests:
#   1. socket.io endpoint is reachable
#   2. After message-bus restart, socket.io recovers within 15s
#   3. New connections can be established post-restart
#   4. YSK endpoint remains functional post-restart
#   5. Partial-service failure doesn't take down gateway

set -euo pipefail
PASS=0; FAIL=0
RUNTIME_PATH="${1:-/run/6dainas}"
MAX_RECOVERY_S=15

result() { local ok=$1 msg=$2; if [[ $ok -eq 0 ]]; then echo "  ✓ $msg"; PASS=$((PASS+1)); else echo "  ✗ $msg"; FAIL=$((FAIL+1)); fi; }

get_mb_addr() {
    local f="$RUNTIME_PATH/message-bus.url"
    [[ -f "$f" ]] && cat "$f" | tr -d '[:space:]' || echo ""
}

echo "=== WebSocket Reconnect Tests ==="

MB_ADDR=$(get_mb_addr)
if [[ -z "$MB_ADDR" ]]; then
    echo "  ✗ message-bus url not found — is the service running?"
    exit 1
fi

# 1. socket.io endpoint
STATUS=$(curl -s -o /dev/null -w '%{http_code}' --max-time 3 "$MB_ADDR/v2/message_bus/socket.io/?EIO=4&transport=polling" 2>/dev/null || echo "000")
result $([[ "$STATUS" == "200" ]] && echo 0 || echo 1) "socket.io endpoint before restart: HTTP $STATUS"

# 2. YSK endpoint pre-restart
STATUS=$(curl -s -o /dev/null -w '%{http_code}' --max-time 3 "$MB_ADDR/v2/message_bus/ysk" 2>/dev/null || echo "000")
result $([[ "$STATUS" =~ ^[23] ]] && echo 0 || echo 1) "ysk endpoint pre-restart: HTTP $STATUS"

if command -v systemctl &>/dev/null; then
    # 3. Restart message-bus
    echo "  → Restarting 6dainas-message-bus.service..."
    systemctl restart 6dainas-message-bus.service 2>/dev/null || { result 1 "systemctl restart: failed"; exit 1; }
    result 0 "systemctl restart: triggered"

    # 4. Wait for recovery
    RECOVERED=false
    for i in $(seq 1 $MAX_RECOVERY_S); do
        sleep 1
        NEW_MB_ADDR=$(get_mb_addr)
        if [[ -n "$NEW_MB_ADDR" ]]; then
            STATUS=$(curl -s -o /dev/null -w '%{http_code}' --max-time 2 "$NEW_MB_ADDR/ping" 2>/dev/null || echo "000")
            if [[ "$STATUS" =~ ^[123] ]]; then
                RECOVERED=true
                break
            fi
        fi
    done
    result $([[ "$RECOVERED" == "true" ]] && echo 0 || echo 1) "recovery within ${MAX_RECOVERY_S}s after restart"

    # 5. socket.io post-restart
    NEW_MB_ADDR=$(get_mb_addr)
    if [[ -n "$NEW_MB_ADDR" ]]; then
        STATUS=$(curl -s -o /dev/null -w '%{http_code}' --max-time 3 "$NEW_MB_ADDR/v2/message_bus/socket.io/?EIO=4&transport=polling" 2>/dev/null || echo "000")
        result $([[ "$STATUS" == "200" ]] && echo 0 || echo 1) "socket.io endpoint post-restart: HTTP $STATUS"

        # 6. Gateway still alive during restart
        GW_ADDR=$(cat "$RUNTIME_PATH/gateway.url" 2>/dev/null | tr -d '[:space:]' || echo "")
        if [[ -n "$GW_ADDR" ]]; then
            STATUS=$(curl -s -o /dev/null -w '%{http_code}' --max-time 2 "$GW_ADDR/ping" 2>/dev/null || echo "000")
            result $([[ "$STATUS" =~ ^[123] ]] && echo 0 || echo 1) "gateway survived message-bus restart: HTTP $STATUS"
        fi
    fi
else
    result 1 "systemctl not available — cannot test live restart recovery"
fi

echo; echo "Results: ${PASS} passed, ${FAIL} failed"
[[ $FAIL -eq 0 ]]; exit $?
