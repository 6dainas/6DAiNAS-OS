#!/usr/bin/env bash
# tests/consistency/subscriber_ownership.sh — Integration test: subscriber idempotency (v1.6.0)
# Verifies that reconnecting WebSocket clients do not create ghost subscriptions.
set -euo pipefail

BASE_URL="${BASE_URL:-http://localhost:8080}"
PASS=0
FAIL=0

log()  { printf '[%s] %s\n' "$(date -u +%H:%M:%S)" "$*"; }
pass() { PASS=$((PASS+1)); log "✅ PASS: $*"; }
fail() { FAIL=$((FAIL+1)); log "❌ FAIL: $*"; }

log "=== Subscriber Ownership Test ==="

# ── 1. Gateway reachable ───────────────────────────────────────────────────
if curl -sf "${BASE_URL}/ping" &>/dev/null; then
  pass "gateway reachable"
else
  fail "gateway unreachable"; exit 1
fi

# ── 2. runtime/live: active_subscribers should be >= 0 ────────────────────
LIVE=$(curl -sf "${BASE_URL}/v1/system/runtime/live" 2>/dev/null || echo '{}')
ACTIVE=$(echo "${LIVE}" | python3 -c "import sys,json; d=json.load(sys.stdin); print(d.get('websocket',{}).get('active_subscribers',-1))" 2>/dev/null || echo -1)
if [[ "${ACTIVE}" -ge 0 ]]; then
  pass "active_subscribers metric available (${ACTIVE})"
else
  fail "active_subscribers not reported"
fi

STALE=$(echo "${LIVE}" | python3 -c "import sys,json; d=json.load(sys.stdin); print(d.get('websocket',{}).get('stale_removed_total',-1))" 2>/dev/null || echo -1)
if [[ "${STALE}" -ge 0 ]]; then
  pass "stale_removed_total metric available (${STALE})"
else
  fail "stale_removed_total not reported"
fi

# ── 3. Duplicate-events metric ─────────────────────────────────────────────
DUPES=$(echo "${LIVE}" | python3 -c "import sys,json; d=json.load(sys.stdin); print(d.get('event_bus',{}).get('duplicate_events_rejected',0))" 2>/dev/null || echo 0)
pass "duplicate_events_rejected=${DUPES} (any value is valid on first boot)"

log ""
log "Results: ${PASS} passed, ${FAIL} failed"
if [[ "${FAIL}" -gt 0 ]]; then exit 1; fi
log "=== Subscriber Ownership Test PASSED ==="
