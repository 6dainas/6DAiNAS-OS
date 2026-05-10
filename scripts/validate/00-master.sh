#!/usr/bin/env bash
# scripts/validate/00-master.sh — 6DAiNAS-OS Master Survivability Validator
#
# Runs all subsystem validators and produces a consolidated JSON or text report.
# This replaces/extends scripts/runtime-validator.sh with the full audit scope.
#
# Usage:
#   scripts/validate/00-master.sh [--json] [--quiet] [--auto-heal]
#
# Exit: 0=all ok  1=critical failure  2=warnings only
#
# Idempotent — safe to run at any time from watchdog or manual invocation.

set -Eeuo pipefail

readonly SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
readonly TIMESTAMP="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
readonly LOG_FILE="/var/log/6dainas/survivability-validator.log"

JSON_OUTPUT=false
QUIET=false
AUTO_HEAL=false

for arg in "$@"; do
  case "$arg" in
    --json)      JSON_OUTPUT=true ;;
    --quiet)     QUIET=true ;;
    --auto-heal) AUTO_HEAL=true ;;
  esac
done

if [[ -t 1 ]] && ! $JSON_OUTPUT; then
  RED='\033[0;31m'; GREEN='\033[0;32m'; YELLOW='\033[1;33m'
  CYAN='\033[0;36m'; BOLD='\033[1m'; NC='\033[0m'
else
  RED=''; GREEN=''; YELLOW=''; CYAN=''; BOLD=''; NC=''
fi

declare -A RESULTS
declare -A MESSAGES
CRITICAL_COUNT=0
WARN_COUNT=0
OK_COUNT=0

record() {
  local level="$1" name="$2" msg="$3"
  RESULTS["$name"]="$level"
  MESSAGES["$name"]="$msg"
  case "$level" in
    ok)   OK_COUNT=$((OK_COUNT+1))
          $QUIET || printf "  ${GREEN}OK${NC}   %-28s %s\n" "$name" "$msg" ;;
    warn) WARN_COUNT=$((WARN_COUNT+1))
          $QUIET || printf "  ${YELLOW}WARN${NC} %-28s %s\n" "$name" "$msg" ;;
    fail) CRITICAL_COUNT=$((CRITICAL_COUNT+1))
          $QUIET || printf "  ${RED}CRIT${NC} %-28s %s\n" "$name" "$msg" ;;
  esac
}

run_validator() {
  local script="$1" name="$2"
  local full_path="$SCRIPT_DIR/$script"

  if [[ ! -x "$full_path" ]]; then
    record warn "$name" "validator not found/executable: $full_path"
    return
  fi

  local output exit_code=0
  output=$("$full_path" --json 2>&1) || exit_code=$?

  local summary
  summary="$(echo "$output" | python3 -c "import json,sys; d=json.load(sys.stdin); print(d.get('summary','?'))" 2>/dev/null || echo "$output" | head -c 80)"

  case "$exit_code" in
    0) record ok   "$name" "$summary" ;;
    2) record warn "$name" "$summary" ;;
    *) record fail "$name" "$summary" ;;
  esac
}

# ── Header ────────────────────────────────────────────────────────────────────
$QUIET || printf "\n${BOLD}6DAiNAS-OS Survivability Validator${NC}  %s\n" "$TIMESTAMP"
$QUIET || printf "%-50s\n" "──────────────────────────────────────────────────"

# ── Run all sub-validators ────────────────────────────────────────────────────
run_validator "01-gateway.sh"    "gateway"
run_validator "02-message-bus.sh" "message-bus"
run_validator "03-auth.sh"       "auth/jwt"
run_validator "04-docker.sh"     "docker"
run_validator "05-sqlite.sh"     "sqlite"
run_validator "06-systemd.sh"    "systemd"
run_validator "07-storage.sh"    "storage"
run_validator "08-appstore.sh"   "appstore"

# ── Determine overall exit ────────────────────────────────────────────────────
OVERALL="ok"
EXIT_CODE=0
if [[ $CRITICAL_COUNT -gt 0 ]]; then
  OVERALL="fail"; EXIT_CODE=1
elif [[ $WARN_COUNT -gt 0 ]]; then
  OVERALL="warn"; EXIT_CODE=2
fi

# ── Auto-heal on failure ──────────────────────────────────────────────────────
if $AUTO_HEAL && [[ $EXIT_CODE -eq 1 ]]; then
  $QUIET || printf "\n${YELLOW}[AUTO-HEAL]${NC} Invoking runtime-rebuild.sh ...\n"
  REBUILD="$(cd "$SCRIPT_DIR/../.." && pwd)/scripts/runtime-rebuild.sh"
  if [[ -x "$REBUILD" ]]; then
    "$REBUILD" --quiet || true
    sleep 3
    run_validator "01-gateway.sh" "gateway_post_heal"
  fi
fi

# ── Log to file ───────────────────────────────────────────────────────────────
mkdir -p "$(dirname "$LOG_FILE")" 2>/dev/null || true
{
  printf '{"timestamp":"%s","overall":"%s","critical":%d,"warn":%d,"ok":%d}\n' \
    "$TIMESTAMP" "$OVERALL" "$CRITICAL_COUNT" "$WARN_COUNT" "$OK_COUNT"
} >> "$LOG_FILE" 2>/dev/null || true

# ── JSON output ───────────────────────────────────────────────────────────────
if $JSON_OUTPUT; then
  printf '{\n'
  printf '  "timestamp": "%s",\n' "$TIMESTAMP"
  printf '  "overall": "%s",\n' "$OVERALL"
  printf '  "critical": %d,\n' "$CRITICAL_COUNT"
  printf '  "warnings": %d,\n' "$WARN_COUNT"
  printf '  "ok": %d,\n' "$OK_COUNT"
  printf '  "checks": {\n'
  first=true
  for k in "${!RESULTS[@]}"; do
    $first || printf ',\n'
    printf '    "%s": {"status": "%s", "message": "%s"}' \
      "$k" "${RESULTS[$k]}" "${MESSAGES[$k]//\"/\'}"
    first=false
  done
  printf '\n  }\n}\n'
else
  printf "\n%-50s\n" "──────────────────────────────────────────────────"
  case "$OVERALL" in
    ok)   printf "${GREEN}${BOLD}All survivability checks passed${NC}  (critical=0 warn=0 ok=%d)\n" "$OK_COUNT" ;;
    warn) printf "${YELLOW}${BOLD}Warnings detected${NC}  (critical=0 warn=%d ok=%d)\n" "$WARN_COUNT" "$OK_COUNT" ;;
    fail) printf "${RED}${BOLD}CRITICAL failures${NC}  (critical=%d warn=%d ok=%d)\n" "$CRITICAL_COUNT" "$WARN_COUNT" "$OK_COUNT" ;;
  esac
  printf "\n"
fi

exit "$EXIT_CODE"
