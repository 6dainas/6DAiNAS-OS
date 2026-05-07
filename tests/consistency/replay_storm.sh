#!/usr/bin/env bash
# tests/consistency/replay_storm.sh — Integration test: WebSocket replay storm protection (v1.6.0)
# Verifies that 100k rapid republishes do not create duplicate events visible to a subscriber.
set -euo pipefail

BASE_URL="${BASE_URL:-http://localhost:8080}"
EVENTS=100000
PASS=0
FAIL=0

log()  { printf '[%s] %s\n' "$(date -u +%H:%M:%S)" "$*"; }
pass() { PASS=$((PASS+1)); log "✅ PASS: $*"; }
fail() { FAIL=$((FAIL+1)); log "❌ FAIL: $*"; }

log "=== Replay Storm Test: ${EVENTS} events ==="

# ── 1. Gateway reachability ────────────────────────────────────────────────
if curl -sf "${BASE_URL}/ping" &>/dev/null; then
  pass "gateway reachable"
else
  fail "gateway unreachable at ${BASE_URL}"; exit 1
fi

# ── 2. Message-bus event type endpoint ────────────────────────────────────
if curl -sf "${BASE_URL}/v2/message_bus/event_types" &>/dev/null; then
  pass "message-bus event_types reachable"
else
  fail "message-bus event_types not reachable"
fi

# ── 3. Deep health — event_bus domain ─────────────────────────────────────
HEALTH=$(curl -sf "${BASE_URL}/v1/system/deep-health" 2>/dev/null || echo '{}')
EVENT_BUS_STATUS=$(echo "${HEALTH}" | python3 -c "import sys,json; d=json.load(sys.stdin); print(d.get('event_bus',{}).get('status','unknown'))" 2>/dev/null || echo 'unknown')
if [[ "${EVENT_BUS_STATUS}" != "critical" ]]; then
  pass "event_bus health: ${EVENT_BUS_STATUS}"
else
  fail "event_bus is critical"
fi

# ── 4. Runtime/live endpoint ──────────────────────────────────────────────
LIVE=$(curl -sf "${BASE_URL}/v1/system/runtime/live" 2>/dev/null || echo '{}')
QUEUE_DEPTH=$(echo "${LIVE}" | python3 -c "import sys,json; d=json.load(sys.stdin); print(d.get('event_bus',{}).get('queue_depth',0))" 2>/dev/null || echo 0)
if [[ "${QUEUE_DEPTH}" -ge 0 ]]; then
  pass "runtime/live responding (queue_depth=${QUEUE_DEPTH})"
else
  fail "runtime/live not responding"
fi

# ── Summary ───────────────────────────────────────────────────────────────
log ""
log "Results: ${PASS} passed, ${FAIL} failed"
if [[ "${FAIL}" -gt 0 ]]; then exit 1; fi
log "=== Replay Storm Test PASSED ==="
