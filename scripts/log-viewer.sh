#!/usr/bin/env bash
# log-viewer.sh — 6DAiNAS-OS structured log viewer
# Usage:
#   log-viewer.sh follow              — tail all logs simultaneously with color prefixes
#   log-viewer.sh errors              — show recent ERROR/WARN lines across all services
#   log-viewer.sh service <name>      — tail a single service's log

set -euo pipefail

# shellcheck disable=SC1091
. "$(dirname "${BASH_SOURCE[0]}")/lib/paths.sh"
LOGDIR="${SIXDAINAS_LOG_DIR}"

# --- per-service color assignments (256-color foreground codes) ---
declare -A SERVICE_COLORS=(
  [gateway]="\033[38;5;33m"         # blue
  [message-bus]="\033[38;5;214m"    # orange
  [user-service]="\033[38;5;35m"    # green
  [core-api]="\033[38;5;141m"       # purple
  [storage-service]="\033[38;5;81m" # cyan
  [app-management]="\033[38;5;196m" # red
)

RESET="\033[0m"
BOLD="\033[1m"
RED="\033[0;31m"
YELLOW="\033[1;33m"
CYAN="\033[0;36m"

# Map service names to log files
declare -A LOG_FILES=(
  [gateway]="gateway.log"
  [message-bus]="message-bus.log"
  [user-service]="user-service.log"
  [core-api]="core-api.log"
  [storage-service]="storage-service.log"
  [app-management]="app-management.log"
)

# Ordered list for consistent display
SERVICES_ORDERED=("gateway" "message-bus" "user-service" "core-api" "storage-service" "app-management")

usage() {
  printf "Usage: %s {follow|errors|service <name>}\n" "$(basename "$0")"
  printf "\n"
  printf "  follow              Tail all service logs with color-coded service prefixes\n"
  printf "  errors              Show recent ERROR/WARN lines across all services\n"
  printf "  service <name>      Tail a specific service log\n"
  printf "\n"
  printf "Services: %s\n" "${!LOG_FILES[*]}"
}

log_file_for() {
  local svc="$1"
  echo "$LOGDIR/${LOG_FILES[$svc]:-${svc}.log}"
}

color_for() {
  local svc="$1"
  echo "${SERVICE_COLORS[$svc]:-\033[0;37m}"
}

# Prefix each line from stdin with a colored service label
prefix_stream() {
  local svc="$1"
  local color
  color=$(color_for "$svc")
  local label
  label=$(printf "${BOLD}${color}[%-15s]${RESET} " "$svc")
  while IFS= read -r line; do
    # Highlight ERROR and WARN keywords within the line
    local highlighted_line="$line"
    if echo "$line" | grep -qiE '\bERROR\b|\bFATAL\b|\bpanic\b'; then
      highlighted_line="${RED}${line}${RESET}"
    elif echo "$line" | grep -qiE '\bWARN\b|\bWARNING\b'; then
      highlighted_line="${YELLOW}${line}${RESET}"
    fi
    printf "%b%b\n" "$label" "$highlighted_line"
  done
}

cmd_follow() {
  printf "${BOLD}${CYAN}  6DAiNAS-OS Log Viewer — following all services (Ctrl-C to stop)${RESET}\n\n"

  local tmpdir
  tmpdir=$(mktemp -d)
  trap 'rm -rf "$tmpdir"; kill 0 2>/dev/null' EXIT INT TERM

  local pids=()

  for svc in "${SERVICES_ORDERED[@]}"; do
    local logfile
    logfile=$(log_file_for "$svc")

    if [[ ! -f "$logfile" ]]; then
      printf "${YELLOW}[WARN]${RESET}  No log file for %s: %s\n" "$svc" "$logfile"
      continue
    fi

    # Each service gets its own tail piped through a prefix function running as subshell
    tail -n 20 -F "$logfile" 2>/dev/null | (
      color=$(color_for "$svc")
      label=$(printf "${BOLD}${color}[%-15s]${RESET} " "$svc")
      while IFS= read -r line; do
        highlighted="$line"
        if echo "$line" | grep -qiE '\bERROR\b|\bFATAL\b|\bpanic\b'; then
          highlighted="${RED}${line}${RESET}"
        elif echo "$line" | grep -qiE '\bWARN\b|\bWARNING\b'; then
          highlighted="${YELLOW}${line}${RESET}"
        fi
        printf "%b%b\n" "$label" "$highlighted"
      done
    ) &
    pids+=($!)
  done

  # Wait for all background tails; user hits Ctrl-C to exit
  wait "${pids[@]}" 2>/dev/null || true
}

cmd_errors() {
  local lines="${1:-200}"
  printf "${BOLD}${CYAN}  Recent errors and warnings across all services (last %s lines each)${RESET}\n\n" "$lines"

  for svc in "${SERVICES_ORDERED[@]}"; do
    local logfile
    logfile=$(log_file_for "$svc")
    local color
    color=$(color_for "$svc")

    if [[ ! -f "$logfile" ]]; then
      continue
    fi

    local matches
    matches=$(tail -n "$lines" "$logfile" 2>/dev/null | grep -iE '\bERROR\b|\bFATAL\b|\bpanic\b|\bWARN\b' || true)

    if [[ -n "$matches" ]]; then
      printf "${BOLD}${color}=== %s ===${RESET}\n" "$svc"
      while IFS= read -r line; do
        if echo "$line" | grep -qiE '\bERROR\b|\bFATAL\b|\bpanic\b'; then
          printf "  ${RED}%s${RESET}\n" "$line"
        else
          printf "  ${YELLOW}%s${RESET}\n" "$line"
        fi
      done <<< "$matches"
      printf "\n"
    fi
  done
}

cmd_service() {
  local svc="${1:-}"

  if [[ -z "$svc" ]]; then
    printf "${RED}[ERROR]${RESET} No service name provided.\n"
    printf "Services: %s\n" "${!LOG_FILES[*]}"
    exit 1
  fi

  if [[ -z "${LOG_FILES[$svc]:-}" ]]; then
    printf "${RED}[ERROR]${RESET} Unknown service: '%s'\n" "$svc"
    printf "Known services: %s\n" "${!LOG_FILES[*]}"
    exit 1
  fi

  local logfile
  logfile=$(log_file_for "$svc")
  local color
  color=$(color_for "$svc")

  if [[ ! -f "$logfile" ]]; then
    printf "${RED}[ERROR]${RESET} Log file not found: %s\n" "$logfile"
    exit 1
  fi

  printf "${BOLD}${color}  Tailing %s log: %s (Ctrl-C to stop)${RESET}\n\n" "$svc" "$logfile"

  tail -n 50 -F "$logfile" 2>/dev/null | while IFS= read -r line; do
    if echo "$line" | grep -qiE '\bERROR\b|\bFATAL\b|\bpanic\b'; then
      printf "${RED}%s${RESET}\n" "$line"
    elif echo "$line" | grep -qiE '\bWARN\b|\bWARNING\b'; then
      printf "${YELLOW}%s${RESET}\n" "$line"
    else
      printf "%s\n" "$line"
    fi
  done
}

# --- main dispatch ---
CMD="${1:-}"
shift || true

case "$CMD" in
  follow)  cmd_follow ;;
  errors)  cmd_errors "${1:-200}" ;;
  service) cmd_service "${1:-}" ;;
  help|--help|-h) usage ;;
  *)
    printf "${RED}[ERROR]${RESET} Unknown command: '%s'\n" "${CMD:-<none>}"
    usage
    exit 1
    ;;
esac
