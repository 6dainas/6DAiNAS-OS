#!/usr/bin/env bash
# chaos/kill-random.sh — Randomly kill 6DAiNAS-OS service processes and verify auto-recovery
#
# SAFETY: This script is designed for use on TEST instances only.
# It will NOT target the gateway (primary recovery dependency) on the first kill,
# and it always verifies recovery before calling the test a success.
#
# Usage:
#   ./tests/chaos/kill-random.sh [--rounds N] [--interval SECONDS] [--host HOST] [--dry-run]
#
# --rounds N       Number of kill/recovery cycles (default: 3)
# --interval SEC   Seconds to wait between kills (default: 30)
# --host HOST      Target host for health checks (default: localhost)
# --dry-run        Print what would be killed without actually killing

set -euo pipefail

readonly SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
readonly REPORT_FILE="/tmp/chaos-kill-$(date +%s).json"

# ── Defaults ──────────────────────────────────────────────────────────────────
ROUNDS=3
INTERVAL=30
HOST="localhost"
DRY_RUN=false

for i in "$@"; do
  case "$i" in
    --rounds=*)   ROUNDS="${i#*=}" ;;
    --interval=*) INTERVAL="${i#*=}" ;;
    --host=*)     HOST="${i#*=}" ;;
    --dry-run)    DRY_RUN=true ;;
  esac
done

readonly SERVICES=(
  "6dainas-app-management"
  "6dainas-message-bus"
  "6dainas-user-service"
  "6dainas-main"
  "6dainas-local-storage"
  "6dainas-job-engine"
  # Gateway is included but killed last to test worst-case recovery
  "6dainas-gateway"
)

readonly HTTP_TIMEOUT=5
PASSED=0
FAILED=0
declare -a RESULTS=()

log()  { echo "[$(date +%T)] $*"; }
pass() { PASSED=$((PASSED+1)); RESULTS+=("PASS: $*"); log "✔ PASS: $*"; }
fail() { FAILED=$((FAILED+1)); RESULTS+=("FAIL: $*"); log "✗ FAIL: $*"; }

# ── Helper: check that a service's /ping endpoint responds ─────────────────────
service_healthy() {
  local svc="$1"
  local url_file="/var/run/6dainas/${svc#6dainas-}.url"
  [[ -f "$url_file" ]] || return 1
  local url
  url="$(cat "$url_file")"
  curl -sf --max-time "$HTTP_TIMEOUT" "${url}/ping" >/dev/null 2>&1
}

# ── Helper: wait for service to recover after kill ─────────────────────────────
wait_for_recovery() {
  local svc="$1" max_wait="${2:-60}"
  local waited=0
  while ! systemctl is-active --quiet "$svc" 2>/dev/null; do
    sleep 2
    waited=$((waited+2))
    [[ $waited -ge $max_wait ]] && return 1
  done
  # Extra wait for the service to write its URL file and register
  sleep 3
  service_healthy "$svc" || return 1
  return 0
}

# ── Chaos rounds ──────────────────────────────────────────────────────────────
log "=== Chaos Kill Test: $ROUNDS rounds, ${INTERVAL}s interval ==="
log "Target host: $HOST | Dry-run: $DRY_RUN"

for round in $(seq 1 "$ROUNDS"); do
  # Pick a random service (avoid gateway on rounds < ROUNDS to keep HTTP checks possible)
  if [[ $round -lt $ROUNDS ]]; then
    svc="${SERVICES[$((RANDOM % (${#SERVICES[@]} - 1)))]}";
  else
    svc="${SERVICES[$((RANDOM % ${#SERVICES[@]}))]}";
  fi

  svc_short="${svc#6dainas-}"
  log "--- Round $round/$ROUNDS: Targeting $svc ---"

  # Pre-condition: service must be running before we kill it
  if ! systemctl is-active --quiet "$svc" 2>/dev/null; then
    log "  $svc not running — skipping this round"
    continue
  fi

  if $DRY_RUN; then
    log "  DRY-RUN: Would kill $svc (SIGKILL to main process)"
    pass "Round $round dry-run: would kill $svc"
    continue
  fi

  # Kill the main service process (simulates OOM kill / kernel panic recovery)
  MAIN_PID="$(systemctl show -p MainPID --value "$svc" 2>/dev/null || echo 0)"
  if [[ "$MAIN_PID" -gt 1 ]]; then
    log "  Sending SIGKILL to $svc (PID $MAIN_PID)..."
    kill -9 "$MAIN_PID" 2>/dev/null || true
  else
    log "  Using systemctl kill (SIGKILL)..."
    systemctl kill -s SIGKILL "$svc" 2>/dev/null || true
  fi

  KILL_TIME="$(date +%s)"

  log "  Waiting up to 60s for $svc to auto-recover (systemd Restart=on-failure)..."
  if wait_for_recovery "$svc" 60; then
    RECOVERY_TIME=$(( $(date +%s) - KILL_TIME ))
    pass "Round $round: $svc recovered in ${RECOVERY_TIME}s after SIGKILL"
  else
    fail "Round $round: $svc did NOT recover within 60s after SIGKILL"
    # Attempt manual recovery
    log "  Manual recovery attempt: systemctl restart $svc"
    systemctl restart "$svc" 2>/dev/null || true
    sleep 5
  fi

  # Inter-round pause to let the system stabilise
  [[ $round -lt $ROUNDS ]] && sleep "$INTERVAL"
done

# ── Final health check ─────────────────────────────────────────────────────────
log "=== Final health check after all chaos rounds ==="
ALL_HEALTHY=true
for svc in "${SERVICES[@]}"; do
  if systemctl is-active --quiet "$svc" 2>/dev/null; then
    log "  ✔ $svc is running"
  else
    log "  ✗ $svc is NOT running"
    ALL_HEALTHY=false
    fail "Final: $svc not running after chaos rounds"
  fi
done

# ── JSON report ───────────────────────────────────────────────────────────────
{
  printf '{\n'
  printf '  "test": "chaos-kill-random",\n'
  printf '  "timestamp": "%s",\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)"
  printf '  "rounds": %d,\n' "$ROUNDS"
  printf '  "passed": %d,\n' "$PASSED"
  printf '  "failed": %d,\n' "$FAILED"
  printf '  "all_healthy_at_end": %s,\n' "$ALL_HEALTHY"
  printf '  "results": [\n'
  for i in "${!RESULTS[@]}"; do
    printf '    "%s"' "${RESULTS[$i]//\"/\'}"
    [[ $i -lt $((${#RESULTS[@]}-1)) ]] && printf ','
    printf '\n'
  done
  printf '  ]\n}\n'
} > "$REPORT_FILE"

log "=== Report saved to $REPORT_FILE ==="
log "=== Result: $PASSED passed / $FAILED failed ==="

[[ $FAILED -eq 0 ]] && exit 0 || exit 1
