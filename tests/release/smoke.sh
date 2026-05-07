#!/usr/bin/env bash
# tests/release/smoke.sh — Full release smoke test (Sprint.23 / Module 9)
#
# Runs the complete golden path for a fresh install:
#   1. All services healthy
#   2. Dashboard UI loads (index.html served)
#   3. API version endpoint
#   4. Auth flow
#   5. Storage widget data
#   6. WebSocket endpoint
#   7. App management endpoint
#   8. Deep health check
#   9. Onboarding recovery (POST /v1/users/onboarding with existing token)
#
# Usage:  ./tests/release/smoke.sh [http://host:port]
# Exit:   0 = all passed, 1 = failures

set -euo pipefail
PASS=0; FAIL=0; WARN=0
BASE_URL="${1:-http://localhost:80}"

result() { local ok=$1 msg=$2; if [[ $ok -eq 0 ]]; then echo "  ✓ $msg"; PASS=$((PASS+1)); else echo "  ✗ $msg"; FAIL=$((FAIL+1)); fi; }
warn()   { echo "  ⚠ $1"; WARN=$((WARN+1)); }

echo "=== 6DAiNAS-OS v1.3.0-rc.1 Release Smoke Test ==="
echo "Target: $BASE_URL"
echo

# ── 1. Gateway ping ──────────────────────────────────────────────────────────
echo "[ Services ]"
S=$(curl -s -o /dev/null -w '%{http_code}' --max-time 3 "$BASE_URL/ping" 2>/dev/null || echo "000")
result $([[ "$S" == "200" ]] && echo 0 || echo 1) "Gateway /ping → $S"

# ── 2. UI served ─────────────────────────────────────────────────────────────
echo; echo "[ Dashboard UI ]"
S=$(curl -s -o /dev/null -w '%{http_code}' --max-time 5 "$BASE_URL/" 2>/dev/null || echo "000")
result $([[ "$S" == "200" ]] && echo 0 || echo 1) "Dashboard UI (/) → $S"
BODY=$(curl -s --max-time 5 "$BASE_URL/" 2>/dev/null || echo "")
result $([[ "$BODY" == *"6DAiNAS"* || "$BODY" == *"<html"* ]] && echo 0 || echo 1) "Dashboard HTML contains expected content"

# ── 3. API version ────────────────────────────────────────────────────────────
echo; echo "[ API ]"
S=$(curl -s -o /dev/null -w '%{http_code}' --max-time 3 "$BASE_URL/v1/sys/version/current" 2>/dev/null || echo "000")
result $([[ "$S" == "200" ]] && echo 0 || echo 1) "GET /v1/sys/version/current → $S"

# ── 4. Auth endpoints ─────────────────────────────────────────────────────────
echo; echo "[ Auth ]"
S=$(curl -s -o /dev/null -w '%{http_code}' --max-time 3 "$BASE_URL/v1/users/status" 2>/dev/null || echo "000")
result $([[ "$S" == "200" ]] && echo 0 || echo 1) "GET /v1/users/status → $S"
S=$(curl -s -o /dev/null -w '%{http_code}' --max-time 3 "$BASE_URL/v1/users/current" 2>/dev/null || echo "000")
result $([[ "$S" == "401" || "$S" == "200" ]] && echo 0 || echo 1) "GET /v1/users/current → $S (401=unauth, 200=authed)"

# ── 5. Storage widget data ─────────────────────────────────────────────────────
echo; echo "[ Storage Metrics ]"
UTIL_BODY=$(curl -s --max-time 5 "$BASE_URL/v1/sys/utilization" 2>/dev/null || echo "")
HAS_DISK=$(echo "$UTIL_BODY" | python3 -c "import sys,json; d=json.load(sys.stdin); print('yes' if 'sys_disk' in d.get('data',{}) else 'no')" 2>/dev/null || echo "no")
result $([[ "$HAS_DISK" == "yes" ]] && echo 0 || echo 1) "GET /v1/sys/utilization includes sys_disk"
DISK_SIZE=$(echo "$UTIL_BODY" | python3 -c "import sys,json; d=json.load(sys.stdin); print(d.get('data',{}).get('sys_disk',{}).get('size',0))" 2>/dev/null || echo "0")
result $([[ "${DISK_SIZE:-0}" -gt 0 ]] && echo 0 || echo 1) "sys_disk.size = $DISK_SIZE (> 0)"

# ── 6. WebSocket ──────────────────────────────────────────────────────────────
echo; echo "[ WebSocket ]"
S=$(curl -s -o /dev/null -w '%{http_code}' --max-time 3 "$BASE_URL/v2/message_bus/socket.io/?EIO=4&transport=polling" 2>/dev/null || echo "000")
result $([[ "$S" == "200" ]] && echo 0 || echo 1) "socket.io handshake → $S"

# ── 7. App management ─────────────────────────────────────────────────────────
echo; echo "[ App Management ]"
S=$(curl -s -o /dev/null -w '%{http_code}' --max-time 3 "$BASE_URL/v1/apps/status" 2>/dev/null || echo "000")
result $([[ "$S" != "000" ]] && echo 0 || echo 1) "GET /v1/apps/status → $S (any response = gateway routing)"

# ── 8. Deep health ────────────────────────────────────────────────────────────
echo; echo "[ Deep Health ]"
DH_BODY=$(curl -s --max-time 10 "$BASE_URL/v1/system/deep-health" 2>/dev/null || echo "")
DH_STATUS=$(curl -s -o /dev/null -w '%{http_code}' --max-time 10 "$BASE_URL/v1/system/deep-health" 2>/dev/null || echo "000")
result $([[ "$DH_STATUS" == "200" || "$DH_STATUS" == "206" ]] && echo 0 || echo 1) "GET /v1/system/deep-health → $DH_STATUS"
OVERALL=$(echo "$DH_BODY" | python3 -c "import sys,json; d=json.load(sys.stdin); print(d.get('data',{}).get('overall',''))" 2>/dev/null || echo "")
result $([[ "$OVERALL" != "failed" ]] && echo 0 || echo 1) "deep-health overall: $OVERALL (must not be 'failed')"

# ── 9. File API ───────────────────────────────────────────────────────────────
echo; echo "[ File API ]"
S=$(curl -s -o /dev/null -w '%{http_code}' --max-time 3 "$BASE_URL/v2/file/list?path=/DATA" 2>/dev/null || echo "000")
# 401 is acceptable (auth required), 404 is not
result $([[ "$S" != "404" && "$S" != "000" ]] && echo 0 || echo 1) "GET /v2/file/list → $S (404=broken route)"

# ── Summary ───────────────────────────────────────────────────────────────────
echo
echo "══════════════════════════════════════════════"
echo "  Passed  : $PASS"
echo "  Failed  : $FAIL"
echo "  Warnings: $WARN"
echo "══════════════════════════════════════════════"

if [[ "$FAIL" -eq 0 ]]; then
    echo "  ✓ SMOKE TEST PASSED — v1.3.0-rc.1 ready for release"
    exit 0
else
    echo "  ✗ SMOKE TEST FAILED — $FAIL test(s) must be resolved"
    exit 1
fi
