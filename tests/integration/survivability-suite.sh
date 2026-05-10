#!/usr/bin/env bash
# tests/integration/survivability-suite.sh — Full survivability integration test
#
# Runs all subsystem validators, gateway recovery, auth continuity,
# appstore accessibility, and basic Docker install checks.
# Designed to run on the EC2 test environment after fresh install.
#
# Usage:
#   sudo ./tests/integration/survivability-suite.sh [--host HOST] [--quick]
#
# Exit: 0=all pass  1=failures  2=prereq missing

set -euo pipefail

HOST="${INTEGRATION_HOST:-127.0.0.1}"
QUICK=false
SKIP_CHAOS=false

for arg in "$@"; do
  case "$arg" in
    --host=*)       HOST="${arg#*=}" ;;
    --quick)        QUICK=true ;;
    --skip-chaos)   SKIP_CHAOS=true ;;
  esac
done

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"
VALIDATE_DIR="$REPO_ROOT/scripts/validate"

GREEN='\033[0;32m'; YELLOW='\033[1;33m'; RED='\033[0;31m'; NC='\033[0m'; BOLD='\033[1m'

PASSED=0
FAILED=0
SKIPPED=0
FAILURES=()

ts() { date +%H:%M:%S; }
pass()  { PASSED=$((PASSED+1));   echo -e "  ${GREEN}PASS${NC}  $*"; }
fail()  { FAILED=$((FAILED+1));   echo -e "  ${RED}FAIL${NC}  $*"; FAILURES+=("$*"); }
skip()  { SKIPPED=$((SKIPPED+1)); echo -e "  ${YELLOW}SKIP${NC}  $*"; }
suite() { echo -e "\n${BOLD}>> $*${NC}"; }

http_code() {
  curl -sk -o /dev/null -w '%{http_code}' \
    --connect-timeout 5 --max-time 10 "$1" 2>/dev/null || echo "000"
}

http_body() {
  curl -sk --connect-timeout 5 --max-time 10 "$1" 2>/dev/null || echo ""
}

assert_http() {
  local label="$1" url="$2" expected="${3:-200}"
  local code; code="$(http_code "$url")"
  if [[ "$code" == "$expected" || ( "$expected" == "2xx" && "$code" =~ ^2 ) ]]; then
    pass "$label → HTTP $code"
  else
    fail "$label → expected HTTP $expected, got $code ($url)"
  fi
}

# ── Suite 1: Subsystem validators ────────────────────────────────────────────
suite "Suite 1: Subsystem Validators"

for v in 01-gateway 02-message-bus 03-auth 04-docker 05-sqlite 06-systemd 07-storage 08-appstore; do
  vpath="$VALIDATE_DIR/${v}.sh"
  if [[ ! -x "$vpath" ]]; then
    skip "Validator $v not found/executable"
    continue
  fi
  exit_code=0
  output="$("$vpath" --json 2>&1)" || exit_code=$?
  summary="$(echo "$output" | python3 -c "import json,sys; d=json.load(sys.stdin); print(d.get('summary',''))" 2>/dev/null || echo "$output" | head -c 60)"
  case "$exit_code" in
    0) pass "Validator $v: $summary" ;;
    2) pass "Validator $v (with warnings): $summary" ;;  # warnings don't fail suite
    *) fail "Validator $v CRITICAL: $summary" ;;
  esac
done

# ── Suite 2: Core API endpoints ───────────────────────────────────────────────
suite "Suite 2: Core API Endpoints (host=$HOST)"

assert_http "Gateway root"          "http://$HOST/"
assert_http "Web appgrid"           "http://$HOST/web/appgrid"
assert_http "Appstore apps API"     "http://$HOST/v2/app_management/appstore/apps"
assert_http "Protected → 401"      "http://$HOST/v2/app_management/app" "401"

# ── Suite 3: Appstore catalog ─────────────────────────────────────────────────
suite "Suite 3: Appstore Catalog"

CATALOG_BODY="$(http_body "http://$HOST/v2/app_management/appstore/apps")"
if [[ -n "$CATALOG_BODY" ]]; then
  APP_COUNT="$(echo "$CATALOG_BODY" | python3 -c "
import json,sys
try:
  d=json.load(sys.stdin)
  data=d.get('data') or d
  if isinstance(data,list): print(len(data))
  elif isinstance(data,dict): print(len(data))
  else: print(0)
except: print(0)
" 2>/dev/null || echo 0)"
  if [[ "$APP_COUNT" -ge 50 ]]; then
    pass "Appstore catalog has $APP_COUNT apps"
  elif [[ "$APP_COUNT" -gt 0 ]]; then
    pass "Appstore catalog has $APP_COUNT apps (partial — may still be loading)"
  else
    fail "Appstore catalog returned 0 apps (may not have finished downloading)"
  fi
else
  fail "Appstore catalog endpoint returned empty body"
fi

# ── Suite 4: App compose YAML endpoint ───────────────────────────────────────
suite "Suite 4: App Compose YAML"

COMPOSE_HEADERS="$(curl -sI --max-time 10 "http://$HOST/v2/app_management/appstore/apps/adguard-home/compose" 2>/dev/null || true)"
if echo "$COMPOSE_HEADERS" | grep -qi "content-type: application/yaml"; then
  pass "Compose YAML endpoint returns Content-Type: application/yaml"
else
  CT="$(echo "$COMPOSE_HEADERS" | grep -i content-type || echo 'not found')"
  fail "Compose YAML endpoint has wrong Content-Type: $CT"
fi

# Check x-casaos field is preserved (regression for v2.9.49/v2.9.51 bug)
COMPOSE_BODY="$(http_body "http://$HOST/v2/app_management/appstore/apps/adguard-home/compose")"
if echo "$COMPOSE_BODY" | grep -q "x-casaos"; then
  pass "adguard-home compose contains x-casaos field (v2.9.51 fix verified)"
else
  fail "adguard-home compose MISSING x-casaos field — custom install will show blank fields"
fi

# ── Suite 5: Service health after simulated restart ───────────────────────────
if ! $QUICK; then
  suite "Suite 5: Service Restart Recovery"

  for svc in 6dainas-message-bus 6dainas-user-service 6dainas-local-storage; do
    if ! systemctl is-active --quiet "$svc" 2>/dev/null; then
      skip "Suite 5: $svc not active — skipping restart test"
      continue
    fi
    log() { echo "  [$(ts)] $*"; }
    log "Restarting $svc..."
    systemctl restart "$svc" 2>/dev/null || { fail "Suite 5: could not restart $svc"; continue; }
    waited=0
    while ! systemctl is-active --quiet "$svc" 2>/dev/null; do
      sleep 2; waited=$((waited+2))
      [[ $waited -ge 60 ]] && break
    done
    if systemctl is-active --quiet "$svc" 2>/dev/null; then
      pass "Suite 5: $svc recovered after restart in ${waited}s"
    else
      fail "Suite 5: $svc did NOT recover within 60s after restart"
    fi
  done
fi

# ── Suite 6: Chaos validators ─────────────────────────────────────────────────
if ! $SKIP_CHAOS && ! $QUICK; then
  suite "Suite 6: Chaos State Corruption (dry-run)"
  CHAOS_SCRIPT="$REPO_ROOT/tests/chaos/corrupt-state.sh"
  if [[ -x "$CHAOS_SCRIPT" ]]; then
    if "$CHAOS_SCRIPT" --all --dry-run 2>/dev/null; then
      pass "Suite 6: Chaos corruption scripts (dry-run) all passed"
    else
      fail "Suite 6: Chaos corruption dry-run reported failures"
    fi
  else
    skip "Suite 6: chaos/corrupt-state.sh not found"
  fi
fi

# ── Summary ───────────────────────────────────────────────────────────────────
echo ""
echo -e "${BOLD}── Survivability Suite Results ──────────────────────────────${NC}"
echo -e "   ${GREEN}PASS${NC}  : $PASSED"
echo -e "   ${RED}FAIL${NC}  : $FAILED"
echo -e "   ${YELLOW}SKIP${NC}  : $SKIPPED"

if [[ ${#FAILURES[@]} -gt 0 ]]; then
  echo ""
  echo -e "${RED}Failures:${NC}"
  for f in "${FAILURES[@]}"; do
    echo "  - $f"
  done
fi

echo ""
[[ $FAILED -eq 0 ]] && echo -e "${GREEN}${BOLD}All survivability tests passed.${NC}" && exit 0
echo -e "${RED}${BOLD}$FAILED survivability test(s) failed.${NC}" && exit 1
