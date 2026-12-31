#!/usr/bin/env bash
# healthcheck.sh — 6DAiNAS-OS service health checker
# Checks process presence, URL file existence, and HTTP reachability for all services.
# Exit 0: all healthy. Exit 1: one or more services down.

set -euo pipefail

# shellcheck disable=SC1091
. "$(dirname "${BASH_SOURCE[0]}")/lib/paths.sh"
RUNDIR="${SIXDAINAS_RUNTIME_DIR}"

# --- color helpers ---
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
CYAN='\033[0;36m'
BOLD='\033[1m'
RESET='\033[0m'

ok()   { printf "${GREEN}%-10s${RESET}" "$1"; }
warn() { printf "${YELLOW}%-10s${RESET}" "$1"; }
fail() { printf "${RED}%-10s${RESET}" "$1"; }

# Read port from a URL file
url_port() {
  local file="$RUNDIR/$1"
  if [[ -f "$file" ]]; then
    python3 -c "import urllib.parse, sys; u=open('$file').read().strip(); print(urllib.parse.urlparse(u).port)" 2>/dev/null
  fi
}

# Build the service table from runtime URL files
build_service_table() {
  local gw_mgmt_port mb_port us_port ca_port st_port am_port

  gw_mgmt_port=$(url_port "management.url")
  mb_port=$(url_port "message-bus.url")
  us_port=$(url_port "user-service.url")
  ca_port=$(url_port "casaos.url")
  am_port=$(url_port "app-management.url")

  # storage-service writes local-storage.url; fall back to ss detection if missing
  local storage_port
  storage_port=$(url_port "local-storage.url")
  if [[ -z "$storage_port" ]]; then
    storage_port=$(ss -tlnp 2>/dev/null | grep 6dainas-local-st | grep -oP '127\.0\.0\.1:\K[0-9]+' | head -1) || true
  fi
  [[ -z "$storage_port" ]] && storage_port=36101

  # 401 is a healthy answer: the service runs and asks for a sign-in.
  echo "gateway|6dainas-gateway|management.url|http://127.0.0.1:${gw_mgmt_port:-40201}/v1/gateway/port|200"
  echo "message-bus|6dainas-message-bus|message-bus.url|http://127.0.0.1:${mb_port:-43529}/v2/message_bus/event_type|200:401"
  echo "user-service|6dainas-user-ser|user-service.url|http://127.0.0.1:${us_port:-45873}/v1/users/status|200"
  # core-api: /v2/casaos/* routes panic (index OOB at v2.go:122); use root as liveness probe
  echo "core-api|6dainas|casaos.url|http://127.0.0.1:${ca_port:-36863}/|200"
  echo "storage-service|6dainas-local-st|local-storage.url|http://127.0.0.1:${storage_port}/v2/local_storage/disks|200:400:401"
  echo "app-management|6dainas-app-mana|app-management.url|http://127.0.0.1:${am_port:-33933}/v2/app_management/web/appgrid|200:401"
}

# Check if a process matching the name pattern is running
check_process() {
  local pattern="$1"
  pgrep -f "$pattern" &>/dev/null && echo "running" || echo "stopped"
}

# Check if URL file exists and is non-empty
check_urlfile() {
  local file="$RUNDIR/$1"
  if [[ -f "$file" && -s "$file" ]]; then
    echo "present"
  else
    echo "missing"
  fi
}

# Make an HTTP request and return the status code
check_http() {
  local url="$1"
  local timeout=5
  local code
  code=$(curl -s -o /dev/null -w "%{http_code}" --max-time "$timeout" "$url" 2>/dev/null)
  echo "${code:-000}"
}

# Test if a status code is in the accepted list (colon-delimited)
code_ok() {
  local code="$1"
  local accepted="$2"
  IFS=':' read -ra parts <<< "$accepted"
  for c in "${parts[@]}"; do
    [[ "$code" == "$c" ]] && return 0
  done
  return 1
}

main() {
  local all_healthy=true

  printf "\n${BOLD}${CYAN}  6DAiNAS-OS Health Check — $(date '+%Y-%m-%d %H:%M:%S')${RESET}\n\n"
  printf "${BOLD}  %-18s %-12s %-10s %-12s %-8s  %s${RESET}\n" \
    "SERVICE" "PROCESS" "URL-FILE" "HTTP" "CODE" "ENDPOINT"
  printf "  %s\n" "$(printf '%.0s-' {1..80})"

  while IFS='|' read -r name proc urlfile health_url accepted_codes; do
    local proc_status urlfile_status http_code http_display overall_color

    proc_status=$(check_process "$proc")
    urlfile_status=$(check_urlfile "$urlfile")
    http_code=$(check_http "$health_url")

    # Determine per-column display
    if [[ "$proc_status" == "running" ]]; then
      proc_col=$(ok "running")
    else
      proc_col=$(fail "stopped")
      all_healthy=false
    fi

    if [[ "$urlfile_status" == "present" ]]; then
      url_col=$(ok "present")
    else
      url_col=$(warn "missing")
      # URL file missing is degraded but not necessarily fatal if process is up
    fi

    if code_ok "$http_code" "$accepted_codes"; then
      http_col=$(ok "healthy")
      code_col=$(ok "$http_code")
    elif [[ "$http_code" == "000" ]]; then
      http_col=$(fail "timeout")
      code_col=$(fail "$http_code")
      all_healthy=false
    else
      http_col=$(warn "degraded")
      code_col=$(warn "$http_code")
      # Non-zero unexpected code is degraded
    fi

    # Strip host+port from URL for display brevity
    local path_display
    path_display=$(echo "$health_url" | sed 's|http://[^/]*||')

    printf "  %-18s %b %-3s %b %-3s %b %-3s %b  %s\n" \
      "$name" \
      "$proc_col" "" \
      "$url_col" "" \
      "$http_col" "" \
      "$code_col" "" \
      "$path_display"
  done < <(build_service_table)

  printf "  %s\n\n" "$(printf '%.0s-' {1..80})"

  if $all_healthy; then
    printf "  ${GREEN}${BOLD}All services healthy.${RESET}\n\n"
    exit 0
  else
    printf "  ${RED}${BOLD}One or more services are DOWN.${RESET}\n\n"
    exit 1
  fi
}

main "$@"
