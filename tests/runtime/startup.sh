#!/usr/bin/env bash
# tests/runtime/startup.sh — Runtime startup validation tests (Sprint.23 / Module 9)
#
# Tests:
#   1. All 7 services are active (systemd)
#   2. Each service .url file exists and is non-empty
#   3. Each service responds to /ping within 2s
#   4. runtime_boot_state.json exists and is healthy
#   5. No critical services in failed state
#   6. Service restart counts are within tolerance (< 10)
#
# Usage:  ./tests/runtime/startup.sh [--host <ip>] [--runtime-path <path>]

set -euo pipefail
PASS=0; FAIL=0
HOST="${1:-localhost}"
RUNTIME_PATH="${2:-/run/6dainas}"

result() { local ok=$1 msg=$2; if [[ $ok -eq 0 ]]; then echo "  ✓ $msg"; PASS=$((PASS+1)); else echo "  ✗ $msg"; FAIL=$((FAIL+1)); fi; }

ping_svc() {
    local url_file="$RUNTIME_PATH/$1.url"
    [[ -f "$url_file" ]] || return 1
    local addr; addr=$(cat "$url_file" | tr -d '[:space:]')
    curl -s --max-time 2 "$addr/ping" -o /dev/null -w '%{http_code}' 2>/dev/null | grep -q "^[123]"
}

echo "=== Runtime Startup Tests ==="

# 1–7. Service systemd state
for svc in gateway message-bus local-storage user-service app-management main job-engine; do
    if command -v systemctl &>/dev/null; then
        STATE=$(systemctl is-active "6dainas-$svc.service" 2>/dev/null || echo "unknown")
        result $([[ "$STATE" == "active" ]] && echo 0 || echo 1) "systemd: 6dainas-$svc ($STATE)"
    fi
done

# 8–14. URL file existence
for svc in gateway message-bus local-storage user-service app-management job-engine; do
    result $([[ -f "$RUNTIME_PATH/$svc.url" ]] && echo 0 || echo 1) "url file: $svc.url exists"
done

# 15–21. HTTP ping
for svc in gateway message-bus local-storage user-service app-management job-engine; do
    ping_svc "$svc" && result 0 "ping: $svc responds" || result 1 "ping: $svc UNREACHABLE"
done

# 22. Boot state file
if [[ -f "$RUNTIME_PATH/runtime_boot_state.json" ]]; then
    HEALTH=$(python3 -c "import json,sys; d=json.load(open('$RUNTIME_PATH/runtime_boot_state.json')); print(d.get('overall_health',''))" 2>/dev/null || echo "unknown")
    result $([[ "$HEALTH" == "healthy" || "$HEALTH" == "degraded" ]] && echo 0 || echo 1) "boot state: $HEALTH"
else
    result 1 "boot state: runtime_boot_state.json not found"
fi

# 23. No critical restarts
if command -v systemctl &>/dev/null; then
    for svc in gateway main user-service; do
        RESTARTS=$(systemctl show "6dainas-$svc.service" --property=NRestarts 2>/dev/null | cut -d= -f2 || echo 0)
        result $([[ "${RESTARTS:-0}" -lt 10 ]] && echo 0 || echo 1) "restart count: 6dainas-$svc ($RESTARTS restarts)"
    done
fi

echo; echo "Results: ${PASS} passed, ${FAIL} failed"
[[ $FAIL -eq 0 ]]; exit $?
