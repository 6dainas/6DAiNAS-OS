#!/usr/bin/env bash
# runtime-validator.sh — 6DAiNAS-OS Master Runtime Health Validator
#
# Orchestrates all sub-validators and produces a single structured JSON report.
# Exit codes:
#   0 — all checks passed
#   1 — one or more CRITICAL checks failed
#   2 — one or more WARNING checks triggered (non-fatal)
#
# Usage:
#   ./scripts/runtime-validator.sh [--json] [--quiet] [--auto-heal]
#
# --json       Output a single JSON object (implies no colour)
# --quiet      Suppress per-check progress lines; only print final summary
# --auto-heal  On failure, invoke runtime-rebuild.sh automatically

set -Eeuo pipefail

readonly SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
readonly TIMESTAMP="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
readonly RUNTIME_DIR="/var/run/6dainas"
readonly VALIDATOR_LOG="/var/log/6dainas/runtime-validator.log"

# ── Option parsing ─────────────────────────────────────────────────────────────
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

# ── Colour (suppressed in JSON mode) ──────────────────────────────────────────
if [[ -t 1 ]] && ! $JSON_OUTPUT; then
  RED='\033[0;31m'; GREEN='\033[0;32m'; YELLOW='\033[1;33m'
  CYAN='\033[0;36m'; BOLD='\033[1m'; NC='\033[0m'
else
  RED=''; GREEN=''; YELLOW=''; CYAN=''; BOLD=''; NC=''
fi

# ── Result accumulator ────────────────────────────────────────────────────────
declare -A RESULTS   # check_name → "ok|warn|fail"
declare -A MESSAGES  # check_name → human message
CRITICAL_COUNT=0
WARN_COUNT=0
OK_COUNT=0

record() {
  local level="$1" name="$2" msg="$3"
  RESULTS["$name"]="$level"
  MESSAGES["$name"]="$msg"
  case "$level" in
    ok)   OK_COUNT=$((OK_COUNT+1))
          $QUIET || printf "  ${GREEN}✔${NC} %-40s %s\n" "$name" "$msg" ;;
    warn) WARN_COUNT=$((WARN_COUNT+1))
          $QUIET || printf "  ${YELLOW}⚠${NC} %-40s %s\n" "$name" "$msg" ;;
    fail) CRITICAL_COUNT=$((CRITICAL_COUNT+1))
          $QUIET || printf "  ${RED}✗${NC} %-40s %s\n" "$name" "$msg" ;;
  esac
}

run_validator() {
  local script="$1"
  local name="$2"
  local full_path="$SCRIPT_DIR/$script"

  if [[ ! -x "$full_path" ]]; then
    record warn "$name" "validator script not found or not executable: $full_path"
    return
  fi

  local output exit_code
  output=$("$full_path" --json 2>&1) || exit_code=$?
  exit_code="${exit_code:-0}"

  case "$exit_code" in
    0) record ok   "$name" "passed" ;;
    2) record warn "$name" "$(echo "$output" | grep '"summary"' | head -1 || echo 'warning')" ;;
    *) record fail "$name" "$(echo "$output" | grep '"summary"' | head -1 || echo 'failed')" ;;
  esac
}

# ── Header ────────────────────────────────────────────────────────────────────
$QUIET || printf "\n${BOLD}6DAiNAS-OS Runtime Validator${NC}  %s\n" "$TIMESTAMP"
$QUIET || printf "%s\n" "──────────────────────────────────────────────────"

# ── Run all sub-validators ────────────────────────────────────────────────────
run_validator "gateway-validator.sh"    "gateway"
run_validator "docker-validator.sh"     "docker"
run_validator "sqlite-validator.sh"     "sqlite"
run_validator "storage-validator.sh"    "storage"
run_validator "websocket-validator.sh"  "websocket"

# ── Determine overall exit code ───────────────────────────────────────────────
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
  if [[ -x "$SCRIPT_DIR/runtime-rebuild.sh" ]]; then
    "$SCRIPT_DIR/runtime-rebuild.sh" --quiet || true
    # Re-run gateway validator after rebuild
    sleep 2
    run_validator "gateway-validator.sh" "gateway_post_heal"
  fi
fi

# ── Log to file ───────────────────────────────────────────────────────────────
mkdir -p "$(dirname "$VALIDATOR_LOG")" 2>/dev/null || true
{
  printf '[%s] overall=%s critical=%d warn=%d ok=%d\n' \
    "$TIMESTAMP" "$OVERALL" "$CRITICAL_COUNT" "$WARN_COUNT" "$OK_COUNT"
  for k in "${!RESULTS[@]}"; do
    printf '  %-40s %s: %s\n' "$k" "${RESULTS[$k]}" "${MESSAGES[$k]}"
  done
} >> "$VALIDATOR_LOG" 2>/dev/null || true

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
  printf "\n%s\n" "──────────────────────────────────────────────────"
  case "$OVERALL" in
    ok)   printf "${GREEN}${BOLD}✔ All runtime checks passed${NC}\n" ;;
    warn) printf "${YELLOW}${BOLD}⚠ Runtime warnings detected (%d)${NC}\n" "$WARN_COUNT" ;;
    fail) printf "${RED}${BOLD}✗ Runtime CRITICAL failures (%d)${NC}\n" "$CRITICAL_COUNT" ;;
  esac
  printf "%s\n\n" "──────────────────────────────────────────────────"
fi

exit "$EXIT_CODE"
