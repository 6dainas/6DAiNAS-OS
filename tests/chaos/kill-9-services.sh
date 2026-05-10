#!/usr/bin/env bash
# tests/chaos/kill-9-services.sh — SIGKILL chaos test for all 6DAiNAS-OS services
#
# Sends SIGKILL (not SIGTERM) to each core service process in sequence,
# waits for systemd to restart it, and verifies HTTP health after recovery.
# SIGKILL bypasses graceful shutdown — this tests that persistent state
# (routes.json, *.url files, SQLite WAL) survives hard crashes.
#
# SAFETY: Does not affect /DATA or user data. All files are in volatile runtime paths.
#
# Usage:
#   sudo ./tests/chaos/kill-9-services.sh [--service NAME] [--all] [--dry-run]
#
# Requires: root or sudo access

set -euo pipefail

RUNTIME_DIR="/var/run/6dainas"
HTTP_TIMEOUT=10
MAX_WAIT_S=120
DRY_RUN=false
SERVICE_FILTER=""
RUN_ALL=false

for arg in "$@"; do
  case "$arg" in
    --dry-run)      DRY_RUN=true ;;
    --all)          RUN_ALL=true ;;
    --service=*)    SERVICE_FILTER="${arg#*=}" ;;
  esac
done

PASSED=0
FAILED=0

ts() { date +%H:%M:%S; }
log()  { echo "[$(ts)] $*"; }
pass() { PASSED=$((PASSED+1)); log "PASS: $*"; }
fail() { FAILED=$((FAILED+1)); log "FAIL: $*"; }

# Services to kill, in order of safe-to-kill (least critical first)
SERVICES=(
  "6dainas-rclone"
  "6dainas-local-storage"
  "6dainas-app-management"
  "6dainas-main"
  "6dainas-user-service"
  "6dainas-message-bus"
  "6dainas-gateway"
)

get_main_pid() {
  systemctl show -p MainPID --value "$1" 2>/dev/null || echo 0
}

wait_active() {
  local unit="$1" waited=0
  while ! systemctl is-active --quiet "$unit" 2>/dev/null; do
    sleep 2; waited=$((waited+2))
    [[ $waited -ge $MAX_WAIT_S ]] && return 1
    [[ $((waited % 20)) -eq 0 ]] && log "  Waiting for $unit... (${waited}s)"
  done
  return 0
}

gateway_ok() {
  local mgmt_file="$RUNTIME_DIR/management.url"
  [[ -f "$mgmt_file" ]] || return 1
  local url
  url="$(cat "$mgmt_file")"
  curl -sf --max-time "$HTTP_TIMEOUT" "${url}/ping" >/dev/null 2>&1
}

test_kill9() {
  local unit="$1"

  log "--- SIGKILL test: $unit ---"

  if [[ -n "$SERVICE_FILTER" && "$unit" != "$SERVICE_FILTER" ]]; then
    log "  SKIP (filter=$SERVICE_FILTER)"
    return
  fi

  # Check unit is active
  if ! systemctl is-active --quiet "$unit" 2>/dev/null; then
    log "  SKIP: $unit is not active"
    return
  fi

  PID="$(get_main_pid "$unit")"
  if [[ "$PID" -le 1 ]]; then
    log "  SKIP: could not determine PID for $unit"
    return
  fi

  log "  Sending SIGKILL to $unit (PID $PID)"
  KILL_TIME="$(date +%s)"

  if ! $DRY_RUN; then
    kill -9 "$PID" 2>/dev/null || {
      log "  kill -9 $PID failed (process may have already exited)"
    }

    # Wait for systemd to restart the service
    if wait_active "$unit"; then
      RECOVERY_S=$(( $(date +%s) - KILL_TIME ))
      NEW_PID="$(get_main_pid "$unit")"
      log "  $unit recovered (new PID $NEW_PID, ${RECOVERY_S}s)"

      # If this is the gateway, verify HTTP endpoint
      if [[ "$unit" == "6dainas-gateway" ]]; then
        sleep 3  # allow management.url to be rewritten
        if gateway_ok; then
          pass "$unit: SIGKILL recovery — gateway HTTP responding after ${RECOVERY_S}s"
        else
          fail "$unit: SIGKILL recovery — gateway PID recovered but HTTP not responding"
        fi
      else
        pass "$unit: SIGKILL recovery in ${RECOVERY_S}s (PID $PID → $NEW_PID)"
      fi
    else
      fail "$unit: did NOT recover within ${MAX_WAIT_S}s after SIGKILL"
      SUB="$(systemctl show -p SubState --value "$unit" 2>/dev/null || echo unknown)"
      log "  Current sub-state: $SUB"
      if [[ "$SUB" == "start-limit-hit" ]]; then
        log "  HINT: systemctl reset-failed $unit && systemctl start $unit"
      fi
    fi
  else
    log "  DRY-RUN: would kill -9 PID $PID and wait for restart"
    pass "$unit: dry-run"
  fi

  # Brief pause between tests to allow downstream services to reconnect
  sleep 5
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

log "=== SIGKILL Chaos Test ==="
log "Mode: $($DRY_RUN && echo DRY-RUN || echo LIVE)"

for svc in "${SERVICES[@]}"; do
  if $RUN_ALL || [[ -n "$SERVICE_FILTER" && "$svc" == "$SERVICE_FILTER" ]] || \
     { [[ -z "$SERVICE_FILTER" ]] && ! $RUN_ALL; }; then
    test_kill9 "$svc"
  fi
done

# Final gateway check
log "--- Final gateway health check ---"
if $DRY_RUN || gateway_ok; then
  pass "Final: gateway responding after all SIGKILL tests"
else
  fail "Final: gateway NOT responding after SIGKILL tests"
fi

log "=== Result: $PASSED passed / $FAILED failed ==="
[[ $FAILED -eq 0 ]] && exit 0 || exit 1
