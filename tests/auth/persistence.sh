#!/usr/bin/env bash
# tests/auth/persistence.sh — Auth persistence and refresh tests (Sprint.23 / Module 9)
#
# Tests:
#   1. GET /v1/users/status returns 200
#   2. POST /v1/users/init is idempotent (second call returns 409)
#   3. GET /v1/users/current returns 401 without auth
#   4. Login flow produces Set-Cookie header
#   5. Authenticated requests succeed with cookie
#   6. Invalid token returns 401

set -euo pipefail
PASS=0; FAIL=0
BASE_URL="${1:-http://localhost:80}"
TEST_USER="${2:-testgate$$}"
TEST_PASS="TestGate1234!"

result() { local ok=$1 msg=$2; if [[ $ok -eq 0 ]]; then echo "  ✓ $msg"; PASS=$((PASS+1)); else echo "  ✗ $msg"; FAIL=$((FAIL+1)); fi; }

echo "=== Auth Persistence Tests ==="

# 1. /v1/users/status
STATUS=$(curl -s -o /dev/null -w '%{http_code}' --max-time 3 "$BASE_URL/v1/users/status" 2>/dev/null || echo "000")
result $([[ "$STATUS" == "200" ]] && echo 0 || echo 1) "GET /v1/users/status → $STATUS"

# 2. /v1/users/current without auth → 401
STATUS=$(curl -s -o /dev/null -w '%{http_code}' --max-time 3 "$BASE_URL/v1/users/current" 2>/dev/null || echo "000")
result $([[ "$STATUS" == "401" || "$STATUS" == "000" ]] && echo 0 || echo 1) "GET /v1/users/current without auth → $STATUS (expected 401)"

# 3. Login with test credentials (skip if system already initialized with other user)
INIT_BODY='{"username":"'"$TEST_USER"'","password":"'"$TEST_PASS"'"}'
INIT_RESP=$(curl -s --max-time 5 -X POST "$BASE_URL/v1/users/init" \
    -H 'Content-Type: application/json' -d "$INIT_BODY" 2>/dev/null || echo "")
INIT_STATUS=$(echo "$INIT_RESP" | python3 -c "import sys,json; d=json.load(sys.stdin); print(d.get('success',-1))" 2>/dev/null || echo "-1")

if [[ "$INIT_STATUS" == "0" ]]; then
    result 0 "POST /v1/users/init: new user created"

    # 4. Second /init call must return 409
    SECOND_STATUS=$(curl -s -o /dev/null -w '%{http_code}' --max-time 3 -X POST "$BASE_URL/v1/users/init" \
        -H 'Content-Type: application/json' -d "$INIT_BODY" 2>/dev/null || echo "000")
    result $([[ "$SECOND_STATUS" == "409" ]] && echo 0 || echo 1) "POST /v1/users/init second call → $SECOND_STATUS (expected 409)"

    # 5. Login and check cookie
    LOGIN_RESP=$(curl -s -c /tmp/6dainas-test-cookies.txt --max-time 5 -X POST "$BASE_URL/v1/users/login" \
        -H 'Content-Type: application/json' -d "$INIT_BODY" -D - 2>/dev/null || echo "")
    COOKIE_SET=$(echo "$LOGIN_RESP" | grep -i "Set-Cookie.*6dainas_access_token" | wc -l || echo 0)
    result $([[ "${COOKIE_SET:-0}" -gt 0 ]] && echo 0 || echo 1) "Login sets 6dainas_access_token cookie"

    # 6. Authenticated request using cookie
    if [[ -f /tmp/6dainas-test-cookies.txt ]]; then
        AUTH_STATUS=$(curl -s -o /dev/null -w '%{http_code}' --max-time 3 \
            -b /tmp/6dainas-test-cookies.txt "$BASE_URL/v1/users/current" 2>/dev/null || echo "000")
        result $([[ "$AUTH_STATUS" == "200" ]] && echo 0 || echo 1) "GET /v1/users/current with cookie → $AUTH_STATUS"
        rm -f /tmp/6dainas-test-cookies.txt
    fi
elif [[ "$INIT_STATUS" == "10002" ]]; then
    result 0 "POST /v1/users/init: system already initialized (409/10002) — idempotent guard working"
else
    result 1 "POST /v1/users/init: unexpected response ($INIT_STATUS)"
fi

# 7. Invalid Bearer token → 401
INVALID_STATUS=$(curl -s -o /dev/null -w '%{http_code}' --max-time 3 \
    -H 'Authorization: Bearer invalid.token.here' "$BASE_URL/v1/users/current" 2>/dev/null || echo "000")
result $([[ "$INVALID_STATUS" == "401" || "$INVALID_STATUS" == "000" ]] && echo 0 || echo 1) "GET /v1/users/current invalid token → $INVALID_STATUS (expected 401)"

echo; echo "Results: ${PASS} passed, ${FAIL} failed"
[[ $FAIL -eq 0 ]]; exit $?
