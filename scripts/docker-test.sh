#!/usr/bin/env bash
# docker-test.sh — 6DAiNAS-OS Docker integration health check
# Tests Docker daemon reachability and basic operations used by app-management.

set -euo pipefail

# shellcheck disable=SC1091
. "$(dirname "${BASH_SOURCE[0]}")/lib/paths.sh"
RUNDIR="${SIXDAINAS_RUNTIME_DIR}"

GREEN='\033[0;32m'
RED='\033[0;31m'
YELLOW='\033[1;33m'
CYAN='\033[0;36m'
BOLD='\033[1m'
RESET='\033[0m'

pass()  { printf "  ${GREEN}[PASS]${RESET} %s\n" "$*"; }
fail()  { printf "  ${RED}[FAIL]${RESET} %s\n" "$*"; }
warn()  { printf "  ${YELLOW}[WARN]${RESET} %s\n" "$*"; }
info()  { printf "  ${CYAN}[INFO]${RESET} %s\n" "$*"; }
header(){ printf "\n${BOLD}%s${RESET}\n" "$*"; }

TOTAL=0
PASSED=0
FAILED=0

check() {
  local label="$1"
  local result="$2"   # "pass", "fail", or "warn"
  local detail="${3:-}"
  TOTAL=$(( TOTAL + 1 ))
  case "$result" in
    pass) pass "$label${detail:+ — $detail}"; PASSED=$(( PASSED + 1 )) ;;
    warn) warn "$label${detail:+ — $detail}"; PASSED=$(( PASSED + 1 )) ;;  # warn counts as pass
    fail) fail "$label${detail:+ — $detail}"; FAILED=$(( FAILED + 1 )) ;;
  esac
}

# --- 1. Docker daemon reachability ---
header "1. Docker Daemon"

if command -v docker &>/dev/null; then
  check "docker CLI available" "pass" "$(docker --version 2>/dev/null)"
else
  check "docker CLI available" "fail" "docker not found in PATH"
fi

if docker info &>/dev/null 2>&1; then
  check "Docker daemon reachable" "pass"
else
  check "Docker daemon reachable" "fail" "cannot connect to Docker daemon"
fi

# --- 2. Basic Docker operations ---
header "2. Docker Operations"

# docker ps
if output=$(docker ps 2>&1); then
  container_count=$(docker ps -q 2>/dev/null | wc -l | tr -d ' ')
  check "docker ps" "pass" "$container_count running container(s)"
else
  check "docker ps" "fail" "$output"
fi

# docker pull hello-world
info "Pulling hello-world image (may take a moment)..."
if docker pull hello-world &>/dev/null 2>&1; then
  check "docker pull hello-world" "pass"
else
  check "docker pull hello-world" "fail" "pull failed"
fi

# docker run --rm hello-world
if run_out=$(docker run --rm hello-world 2>&1); then
  if echo "$run_out" | grep -q "Hello from Docker"; then
    check "docker run --rm hello-world" "pass" "Hello from Docker confirmed"
  else
    check "docker run --rm hello-world" "warn" "ran but unexpected output"
  fi
else
  check "docker run --rm hello-world" "fail" "run failed"
fi

# docker network ls
if net_count=$(docker network ls -q 2>/dev/null | wc -l | tr -d ' '); then
  check "docker network ls" "pass" "$net_count network(s) listed"
else
  check "docker network ls" "fail" "network ls failed"
fi

# --- 3. app-management API ---
header "3. app-management API (Docker app listing)"

# Resolve app-management port from URL file
am_url_file="$RUNDIR/app-management.url"
if [[ -f "$am_url_file" && -s "$am_url_file" ]]; then
  am_url=$(cat "$am_url_file")
  am_port=$(python3 -c "import urllib.parse; print(urllib.parse.urlparse('$am_url').port)" 2>/dev/null || echo "33933")
  info "app-management URL: $am_url"
else
  am_port="33933"
  warn "app-management.url not found — assuming port $am_port"
fi

# Direct port check
http_code=$(curl -s -o /dev/null -w "%{http_code}" --max-time 5 \
  "http://localhost:${am_port}/v2/app_management/web/appgrid" 2>/dev/null || echo "000")

if [[ "$http_code" == "200" ]]; then
  check "GET /v2/app_management/web/appgrid (direct)" "pass" "HTTP $http_code"
elif [[ "$http_code" =~ ^[45] ]]; then
  check "GET /v2/app_management/web/appgrid (direct)" "warn" "HTTP $http_code (service responded)"
else
  check "GET /v2/app_management/web/appgrid (direct)" "fail" "HTTP $http_code"
fi

# Via gateway on port 80
gw_code=$(curl -s -o /dev/null -w "%{http_code}" --max-time 5 \
  "http://localhost:80/v2/app_management/web/appgrid" 2>/dev/null || echo "000")

if [[ "$gw_code" == "200" ]]; then
  check "GET /v2/app_management/web/appgrid (via gateway :80)" "pass" "HTTP $gw_code"
elif [[ "$gw_code" =~ ^[45] ]]; then
  check "GET /v2/app_management/web/appgrid (via gateway :80)" "warn" "HTTP $gw_code (routed, non-200)"
else
  check "GET /v2/app_management/web/appgrid (via gateway :80)" "fail" "HTTP $gw_code"
fi

# --- Summary ---
header "Docker Health Summary"
printf "  Total: %d | Passed: ${GREEN}%d${RESET} | Failed: ${RED}%d${RESET}\n" \
  "$TOTAL" "$PASSED" "$FAILED"

if (( FAILED == 0 )); then
  printf "\n${GREEN}${BOLD}Docker integration: HEALTHY${RESET}\n\n"
  exit 0
elif (( FAILED <= 2 )); then
  printf "\n${YELLOW}${BOLD}Docker integration: DEGRADED (%d check(s) failed)${RESET}\n\n" "$FAILED"
  exit 1
else
  printf "\n${RED}${BOLD}Docker integration: UNHEALTHY (%d check(s) failed)${RESET}\n\n" "$FAILED"
  exit 2
fi
