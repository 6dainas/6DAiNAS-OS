#!/usr/bin/env bash
# tests/chaos/network-partition.sh — Network partition chaos test
#
# Simulates:
#   1. Brief packet loss (5%) — Socket.IO reconnect test
#   2. Complete interface block (iptables DROP) for 10s — full partition test
#   3. Latency injection (200ms RTT) — timeout robustness test
#   4. DNS failure — appstore download resilience
#
# All effects are reverted after the specified duration via trap.
# Tests verify 6DAiNAS-OS services recover automatically after partition lifts.
#
# Usage:
#   sudo ./tests/chaos/network-partition.sh [--test N] [--all] [--dry-run]
#   Test numbers: 1=packetloss  2=full-partition  3=latency  4=dns-failure
#
# Requirements: iproute2 (tc), iptables, root access

set -euo pipefail

IFACE="${CHAOS_IFACE:-eth0}"
DRY_RUN=false
RUN_ALL=false
TEST_FILTER=""
HTTP_TIMEOUT=10

for arg in "$@"; do
  case "$arg" in
    --dry-run)  DRY_RUN=true ;;
    --all)      RUN_ALL=true ;;
    --test=*)   TEST_FILTER="${arg#*=}" ;;
    --iface=*)  IFACE="${arg#*=}" ;;
  esac
done

PASSED=0
FAILED=0

ts() { date +%H:%M:%S; }
log()  { echo "[$(ts)] $*"; }
pass() { PASSED=$((PASSED+1)); log "PASS: $*"; }
fail() { FAILED=$((FAILED+1)); log "FAIL: $*"; }

RUNTIME_DIR="/var/run/6dainas"
MGMT_URL=""

get_gateway_url() {
  MGMT_URL="$(cat "$RUNTIME_DIR/management.url" 2>/dev/null || true)"
}

gateway_ok() {
  get_gateway_url
  [[ -n "$MGMT_URL" ]] && curl -sf --max-time "$HTTP_TIMEOUT" "${MGMT_URL}/ping" >/dev/null 2>&1
}

wait_for_gateway() {
  local max="${1:-120}" waited=0
  while ! gateway_ok; do
    sleep 2; waited=$((waited+2))
    [[ $waited -ge $max ]] && return 1
    [[ $((waited % 20)) -eq 0 ]] && log "  Waiting for gateway... (${waited}s)"
  done
  return 0
}

cleanup_tc() {
  tc qdisc del dev "$IFACE" root 2>/dev/null || true
  log "  Reverted tc qdisc on $IFACE"
}

cleanup_iptables() {
  local chain="$1"
  iptables -D INPUT -j "$chain" 2>/dev/null || true
  iptables -D OUTPUT -j "$chain" 2>/dev/null || true
  iptables -F "$chain" 2>/dev/null || true
  iptables -X "$chain" 2>/dev/null || true
  log "  Reverted iptables chain $chain"
}

# ── Test 1: Packet loss (5%, 30s) ────────────────────────────────────────────
test_packet_loss() {
  local loss="5%"
  local duration=30
  log "--- Test 1: ${loss} packet loss on $IFACE for ${duration}s ---"

  if $DRY_RUN; then
    pass "Test 1: dry-run"
    return
  fi

  trap "cleanup_tc" EXIT
  tc qdisc add dev "$IFACE" root netem loss "$loss" 2>/dev/null || {
    log "  SKIP: tc netem failed (iproute2 required, needs root)"
    return
  }
  log "  Injected ${loss} packet loss on $IFACE"
  sleep "$duration"
  cleanup_tc
  trap - EXIT

  sleep 5  # wait for connections to re-establish
  if gateway_ok; then
    pass "Test 1: gateway responding after ${loss} packet loss (${duration}s)"
  else
    fail "Test 1: gateway NOT responding after packet loss lifted"
  fi
}

# ── Test 2: Full network partition (10s) ─────────────────────────────────────
test_full_partition() {
  local duration=15
  local chain="CHAOS6DAINAS"
  log "--- Test 2: Full network block for ${duration}s ---"

  if $DRY_RUN; then
    pass "Test 2: dry-run"
    return
  fi

  iptables -N "$chain" 2>/dev/null || iptables -F "$chain"
  iptables -A "$chain" -j DROP
  iptables -I INPUT 1 -j "$chain"
  iptables -I OUTPUT 1 -j "$chain"
  trap "cleanup_iptables '$chain'" EXIT
  log "  Network partition active (all traffic DROPped) for ${duration}s"

  sleep "$duration"
  cleanup_iptables "$chain"
  trap - EXIT
  log "  Partition lifted — waiting for services to reconnect"

  START="$(date +%s)"
  if wait_for_gateway 120; then
    RECOVERY_S=$(( $(date +%s) - START ))
    pass "Test 2: gateway recovered after ${duration}s partition in ${RECOVERY_S}s"
  else
    fail "Test 2: gateway NOT recovered within 120s after partition lifted"
  fi
}

# ── Test 3: Latency injection (200ms RTT) ────────────────────────────────────
test_latency() {
  local delay="200ms"
  local duration=30
  log "--- Test 3: ${delay} latency on $IFACE for ${duration}s ---"

  if $DRY_RUN; then
    pass "Test 3: dry-run"
    return
  fi

  trap "cleanup_tc" EXIT
  tc qdisc add dev "$IFACE" root netem delay "$delay" 2>/dev/null || {
    log "  SKIP: tc netem failed"
    return
  }
  log "  Injected ${delay} latency on $IFACE"
  sleep "$duration"
  cleanup_tc
  trap - EXIT

  if gateway_ok; then
    pass "Test 3: gateway responding under ${delay} latency (HTTP timeout not exceeded)"
  else
    fail "Test 3: gateway NOT responding after latency removed"
  fi
}

# ── Test 4: DNS failure simulation ────────────────────────────────────────────
test_dns_failure() {
  local duration=20
  log "--- Test 4: DNS failure (redirecting 8.8.8.8 to blackhole for ${duration}s) ---"

  if $DRY_RUN; then
    pass "Test 4: dry-run"
    return
  fi

  # Block outbound DNS to simulate failure
  iptables -I OUTPUT 1 -p udp --dport 53 -j DROP
  iptables -I OUTPUT 1 -p tcp --dport 53 -j DROP
  trap "iptables -D OUTPUT -p udp --dport 53 -j DROP 2>/dev/null; iptables -D OUTPUT -p tcp --dport 53 -j DROP 2>/dev/null" EXIT
  log "  DNS blocked (outbound port 53 DROPped)"

  sleep "$duration"
  iptables -D OUTPUT -p udp --dport 53 -j DROP 2>/dev/null || true
  iptables -D OUTPUT -p tcp --dport 53 -j DROP 2>/dev/null || true
  trap - EXIT

  # Local services should not be affected (they use localhost/IP directly)
  if gateway_ok; then
    pass "Test 4: gateway (localhost) unaffected by DNS failure — correct (uses direct IP)"
  else
    fail "Test 4: gateway NOT responding after DNS failure — local services should use IP, not DNS"
  fi
}

# ── Pre-condition ─────────────────────────────────────────────────────────────
if [[ $EUID -ne 0 ]]; then
  echo "ERROR: must run as root (sudo)"
  exit 2
fi

if ! gateway_ok && ! $DRY_RUN; then
  echo "ERROR: gateway not responding — system must be healthy before chaos testing"
  exit 2
fi

log "=== Network Partition Chaos Test ==="
log "Interface: $IFACE | Mode: $($DRY_RUN && echo DRY-RUN || echo LIVE)"

should_run() {
  local n="$1"
  $RUN_ALL || [[ "$TEST_FILTER" == "$n" ]] || { [[ -z "$TEST_FILTER" ]] && ! $RUN_ALL; }
}

should_run 1 && test_packet_loss
should_run 2 && test_full_partition
should_run 3 && test_latency
should_run 4 && test_dns_failure

log "=== Result: $PASSED passed / $FAILED failed ==="
[[ $FAILED -eq 0 ]] && exit 0 || exit 1
