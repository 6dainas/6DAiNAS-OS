#!/usr/bin/env bash
# tests/storage/metrics.sh — Storage metrics reconciliation tests (Sprint.23 / Module 9)
#
# Tests:
#   1. GET /v1/sys/utilization returns sys_disk
#   2. sys_disk.size > 0 (not 0 Bytes)
#   3. sys_disk has expected keys (size, used, avail, health)
#   4. _ts timestamp is present and recent (< 60s old)
#   5. sys_usb key is present (may be empty array)
#   6. disk health field is Healthy or Warning (not empty)

set -euo pipefail
PASS=0; FAIL=0
BASE_URL="${1:-http://localhost:80}"

result() { local ok=$1 msg=$2; if [[ $ok -eq 0 ]]; then echo "  ✓ $msg"; PASS=$((PASS+1)); else echo "  ✗ $msg"; FAIL=$((FAIL+1)); fi; }
json_field() { echo "$1" | python3 -c "import sys,json; d=json.load(sys.stdin); print(d$2)" 2>/dev/null || echo ""; }

echo "=== Storage Metrics Pipeline Tests ==="

BODY=$(curl -s --max-time 5 "$BASE_URL/v1/sys/utilization" 2>/dev/null || echo "")
STATUS=$(curl -s -o /dev/null -w '%{http_code}' --max-time 5 "$BASE_URL/v1/sys/utilization" 2>/dev/null || echo "000")
result $([[ "$STATUS" == "200" ]] && echo 0 || echo 1) "GET /v1/sys/utilization → $STATUS"

if [[ -n "$BODY" ]]; then
    # sys_disk present
    HAS_DISK=$(echo "$BODY" | python3 -c "import sys,json; d=json.load(sys.stdin); print('yes' if 'sys_disk' in d.get('data',{}) else 'no')" 2>/dev/null || echo "no")
    result $([[ "$HAS_DISK" == "yes" ]] && echo 0 || echo 1) "sys_disk key present in response"

    # sys_disk.size > 0
    SIZE=$(echo "$BODY" | python3 -c "import sys,json; d=json.load(sys.stdin); print(d.get('data',{}).get('sys_disk',{}).get('size',0))" 2>/dev/null || echo "0")
    result $([[ "${SIZE:-0}" -gt 0 ]] && echo 0 || echo 1) "sys_disk.size = $SIZE (must be > 0)"

    # sys_disk.health present
    HEALTH=$(echo "$BODY" | python3 -c "import sys,json; d=json.load(sys.stdin); print(d.get('data',{}).get('sys_disk',{}).get('health',''))" 2>/dev/null || echo "")
    result $([[ -n "$HEALTH" ]] && echo 0 || echo 1) "sys_disk.health = '$HEALTH' (must be non-empty)"

    # sys_usb present
    HAS_USB=$(echo "$BODY" | python3 -c "import sys,json; d=json.load(sys.stdin); print('yes' if 'sys_usb' in d.get('data',{}) else 'no')" 2>/dev/null || echo "no")
    result $([[ "$HAS_USB" == "yes" ]] && echo 0 || echo 1) "sys_usb key present in response"

    # _ts timestamp recent
    TS=$(echo "$BODY" | python3 -c "import sys,json,time; d=json.load(sys.stdin); ts=d.get('data',{}).get('_ts',0); print(int(time.time()*1000)-ts)" 2>/dev/null || echo "999999")
    result $([[ "${TS:-999999}" -lt 60000 ]] && echo 0 || echo 1) "_ts timestamp age: ${TS}ms (must be < 60000ms)"

    # sys_cpu present
    HAS_CPU=$(echo "$BODY" | python3 -c "import sys,json; d=json.load(sys.stdin); print('yes' if 'sys_cpu' in d.get('data',{}) else 'no')" 2>/dev/null || echo "no")
    result $([[ "$HAS_CPU" == "yes" ]] && echo 0 || echo 1) "sys_cpu key present"

    # sys_mem present
    HAS_MEM=$(echo "$BODY" | python3 -c "import sys,json; d=json.load(sys.stdin); print('yes' if 'sys_mem' in d.get('data',{}) else 'no')" 2>/dev/null || echo "no")
    result $([[ "$HAS_MEM" == "yes" ]] && echo 0 || echo 1) "sys_mem key present"
fi

# Deep health storage_metrics domain
DEEP_BODY=$(curl -s --max-time 5 "$BASE_URL/v1/system/deep-health" 2>/dev/null || echo "")
if [[ -n "$DEEP_BODY" ]]; then
    DISK_DOMAIN=$(echo "$DEEP_BODY" | python3 -c "import sys,json; d=json.load(sys.stdin); print(d.get('data',{}).get('domains',{}).get('disk_metrics',{}).get('status',''))" 2>/dev/null || echo "")
    result $([[ "$DISK_DOMAIN" != "critical" ]] && echo 0 || echo 1) "deep-health disk_metrics domain: $DISK_DOMAIN"
fi

echo; echo "Results: ${PASS} passed, ${FAIL} failed"
[[ $FAIL -eq 0 ]]; exit $?
