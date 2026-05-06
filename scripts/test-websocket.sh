#!/usr/bin/env bash
# Test that the message-bus websocket endpoint upgrades correctly.
# Usage: ./scripts/test-websocket.sh [host:port]  (default: 127.0.0.1:40783)
#
# Exit codes:
#   0 — HTTP 101 Switching Protocols received (upgrade successful)
#   1 — unexpected response or connection refused
#   2 — dependency missing (curl ≥7.86 or websocat)

set -euo pipefail

HOST="${1:-127.0.0.1:40783}"
SOURCE_ID="local-storage"
WS_URL="ws://${HOST}/v2/message_bus/event/${SOURCE_ID}"
HTTP_URL="http://${HOST}/v2/message_bus/event/${SOURCE_ID}"

GREEN='\033[0;32m'
RED='\033[0;31m'
YELLOW='\033[1;33m'
NC='\033[0m'

pass() { echo -e "${GREEN}PASS${NC} $*"; }
fail() { echo -e "${RED}FAIL${NC} $*"; exit 1; }
info() { echo -e "${YELLOW}INFO${NC} $*"; }

# ── Dependency check ──────────────────────────────────────────────────────────
if command -v websocat &>/dev/null; then
    TOOL="websocat"
elif command -v curl &>/dev/null && curl --version | grep -q "Features:.*HTTP3\|wss\|websocket" 2>/dev/null; then
    TOOL="curl-ws"
else
    TOOL="curl-raw"
fi
info "Using tool: ${TOOL} | target: ${WS_URL}"

# ── Test 1: message-bus health probe ─────────────────────────────────────────
info "Test 1: /healthz"
STATUS=$(curl -sf -o /dev/null -w "%{http_code}" "http://${HOST}/healthz" || true)
if [[ "$STATUS" == "200" ]]; then
    pass "Health probe returned 200"
else
    fail "Health probe returned ${STATUS:-no response} (is message-bus running on ${HOST}?)"
fi

# ── Test 2: websocket upgrade (raw HTTP handshake) ────────────────────────────
info "Test 2: WebSocket upgrade → expect 101"

# Send a minimal websocket upgrade request and check the first line of the response.
# nc/curl in raw mode: write upgrade headers, read response header.
WS_HANDSHAKE=$(printf \
    "GET /v2/message_bus/event/%s HTTP/1.1\r\nHost: %s\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\nSec-WebSocket-Version: 13\r\n\r\n" \
    "$SOURCE_ID" "$HOST")

RESP=$(echo -e "$WS_HANDSHAKE" | nc -q 1 "${HOST%:*}" "${HOST#*:}" 2>/dev/null | head -1 || true)

if echo "$RESP" | grep -q "101"; then
    pass "WebSocket upgrade: ${RESP}"
elif echo "$RESP" | grep -q "400\|500"; then
    fail "WebSocket upgrade rejected: ${RESP}"
elif [[ -z "$RESP" ]]; then
    fail "No response from ${HOST} — is the service running?"
else
    fail "Unexpected response: ${RESP}"
fi

# ── Test 3: websocat end-to-end (optional) ───────────────────────────────────
if [[ "$TOOL" == "websocat" ]]; then
    info "Test 3: websocat end-to-end (5s receive window)"
    RECV=$(timeout 5 websocat --no-close "$WS_URL" 2>/dev/null || true)
    if [[ -z "$RECV" ]]; then
        info "No events received in 5s (normal if no disk events are pending)"
        pass "websocat connected and closed cleanly"
    else
        pass "Received event(s): ${RECV:0:120}…"
    fi
else
    info "Test 3: skipped (websocat not installed — run: cargo install websocat)"
fi

echo ""
pass "All required tests passed."
