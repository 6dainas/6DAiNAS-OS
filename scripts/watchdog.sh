#!/usr/bin/env bash
# watchdog.sh — 6DAiNAS-OS process watchdog
# Monitors all services, auto-restarts dead ones respecting dependency order.
# Usage: watchdog.sh [--once] [--interval N]
#   --once       Run a single check-and-repair cycle then exit
#   --interval N Loop interval in seconds (default: 30)

set -euo pipefail

# shellcheck disable=SC1091
. "$(dirname "${BASH_SOURCE[0]}")/lib/paths.sh"

BASEDIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SERVICES_DIR="$BASEDIR/services"
RUNDIR="${SIXDAINAS_RUNTIME_DIR}"
LOGDIR="${SIXDAINAS_LOG_DIR}"
WATCHDOG_LOG="$LOGDIR/watchdog.log"

INTERVAL=30
RUN_ONCE=false

# --- arg parsing ---
while [[ $# -gt 0 ]]; do
  case "$1" in
    --once)     RUN_ONCE=true; shift ;;
    --interval) INTERVAL="$2"; shift 2 ;;
    *) echo "Usage: $0 [--once] [--interval N]" >&2; exit 1 ;;
  esac
done

# --- logging ---
wlog() {
  local level="$1"; shift
  local ts; ts=$(date '+%Y-%m-%dT%H:%M:%S')
  printf '[%s] [%s] %s\n' "$ts" "$level" "$*" | tee -a "$WATCHDOG_LOG"
}

wlog_quiet() {
  local level="$1"; shift
  local ts; ts=$(date '+%Y-%m-%dT%H:%M:%S')
  printf '[%s] [%s] %s\n' "$ts" "$level" "$*" >> "$WATCHDOG_LOG"
}

# --- service table: name|binary|pid_file|url_file|log_file ---
# Order defines restart priority (dependencies first)
declare -a SERVICES=(
  "gateway|6dainas-gateway|gateway.pid|management.url|gateway.log"
  "message-bus|6dainas-message-bus|message-bus.pid|message-bus.url|message-bus.log"
  "user-service|6dainas-user-service|user-service.pid|user-service.url|user-service.log"
  "core-api|6dainas|casaos.pid|casaos.url|core-api.log"
  "storage-service|6dainas-local-storage|local-storage.pid|local-storage.url|storage-service.log"
  "app-management|6dainas-app-management|app-management.pid|app-management.url|app-management.log"
)

# Services that are infrastructure dependencies — restart triggers downstream re-checks
declare -A IS_DEPENDENCY=(
  [gateway]=1
  [message-bus]=1
)

get_pid() {
  local binary="$1"
  pgrep -f "^$SERVICES_DIR/[a-z-]*/bin/$binary( |\$)" 2>/dev/null | head -1 || true
}

is_alive() {
  local binary="$1"
  local pid_file="$RUNDIR/$2"
  local pid=""

  # Prefer PID file
  if [[ -f "$pid_file" ]]; then
    pid=$(cat "$pid_file" 2>/dev/null || true)
    if [[ -n "$pid" ]] && kill -0 "$pid" 2>/dev/null; then
      return 0
    fi
  fi

  # Fall back to pgrep
  pid=$(get_pid "$binary")
  if [[ -n "$pid" ]]; then
    return 0
  fi
  return 1
}

wait_for_url() {
  local url_file="$RUNDIR/$1"
  local timeout="${2:-30}"
  local elapsed=0
  while [[ ! -f "$url_file" || ! -s "$url_file" ]]; do
    (( elapsed >= timeout )) && return 1
    sleep 1
    elapsed=$(( elapsed + 1 ))
  done
  return 0
}

restart_service() {
  local name="$1" binary="$2" pid_file="$3" url_file="$4" log_file="$5"
  local bin_path="$SERVICES_DIR/$name/bin/$binary"

  if [[ ! -f "$bin_path" ]]; then
    wlog "ERROR" "$name: binary not found at $bin_path — run service-manager.sh build"
    return 1
  fi

  wlog "RESTART" "$name: starting..."

  # Clean stale artifacts
  rm -f "$RUNDIR/$pid_file" "$RUNDIR/$url_file"

  nohup "$bin_path" >> "$LOGDIR/$log_file" 2>&1 &
  local pid=$!
  echo "$pid" > "$RUNDIR/$pid_file"

  if wait_for_url "$url_file" 30; then
    wlog "OK" "$name: restarted (PID $pid, URL $(cat "$RUNDIR/$url_file" 2>/dev/null))"
    return 0
  else
    wlog "WARN" "$name: restarted (PID $pid) but URL file did not appear within 30s"
    return 1
  fi
}

run_check_cycle() {
  local restarted_deps=0
  local checked=0 healthy=0 restarted=0 failed=0

  wlog_quiet "INFO" "--- watchdog cycle start ---"

  for def in "${SERVICES[@]}"; do
    IFS='|' read -r name binary pid_file url_file log_file <<< "$def"
    checked=$(( checked + 1 ))

    if is_alive "$binary" "$pid_file"; then
      wlog_quiet "OK" "$name: alive"
      healthy=$(( healthy + 1 ))
    else
      wlog "DEAD" "$name: process not found — initiating restart"

      if restart_service "$name" "$binary" "$pid_file" "$url_file" "$log_file"; then
        restarted=$(( restarted + 1 ))
        if [[ -n "${IS_DEPENDENCY[$name]:-}" ]]; then
          # After restarting a dependency, pause briefly for downstream services to settle
          wlog "INFO" "$name is a dependency — waiting 5s for downstream services to reconnect"
          sleep 5
          restarted_deps=$(( restarted_deps + 1 ))
        fi
      else
        failed=$(( failed + 1 ))
      fi
    fi
  done

  wlog "INFO" "Cycle complete: checked=$checked healthy=$healthy restarted=$restarted failed=$failed"

  # Print summary to stdout when interactive
  if [[ -t 1 ]]; then
    printf '\n[Watchdog] %s | checked=%d healthy=%d restarted=%d failed=%d\n' \
      "$(date '+%Y-%m-%dT%H:%M:%S')" "$checked" "$healthy" "$restarted" "$failed"
  fi
}

# Ensure log dir exists
mkdir -p "$LOGDIR"

wlog "INFO" "Watchdog starting (interval=${INTERVAL}s, once=${RUN_ONCE}, PID=$$)"

if $RUN_ONCE; then
  run_check_cycle
  exit 0
fi

# Trap for clean shutdown
trap 'wlog "INFO" "Watchdog shutting down (PID=$$)"; exit 0' SIGTERM SIGINT

while true; do
  run_check_cycle
  sleep "$INTERVAL"
done
