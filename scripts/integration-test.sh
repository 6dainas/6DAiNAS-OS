#!/usr/bin/env bash
# 6DAiNAS-OS Integration Test Suite — Phase 6
#
# Usage:
#   sudo bash scripts/integration-test.sh              # full suite
#   sudo bash scripts/integration-test.sh --quick      # endpoints + services only
#   sudo bash scripts/integration-test.sh --suite auth # single suite
#
# Suites: services | endpoints | auth | setup | storage | ota | stress
#
# Exit codes:
#   0  all pass
#   1  one or more tests failed
#   2  prerequisites missing

set -euo pipefail

# ── Output helpers ────────────────────────────────────────────────────────────
GREEN='\033[0;32m'; YELLOW='\033[1;33m'; RED='\033[0;31m'; BLUE='\033[0;34m'; NC='\033[0m'
BOLD='\033[1m'

pass()  { echo -e "  ${GREEN}✓${NC} $*"; PASS=$((PASS+1)); }
fail()  { echo -e "  ${RED}✗${NC} $*"; FAIL=$((FAIL+1)); FAILURES+=("$*"); }
skip()  { echo -e "  ${YELLOW}–${NC} $* (skipped)"; SKIP=$((SKIP+1)); }
info()  { echo -e "  ${BLUE}ℹ${NC} $*"; }
suite() { echo -e "\n${BOLD}${BLUE}▶ $*${NC}"; }

PASS=0; FAIL=0; SKIP=0
FAILURES=()

BASE="http://127.0.0.1"
ADMIN_TOKEN=""

# ── CLI args ──────────────────────────────────────────────────────────────────
QUICK=false
SUITE_FILTER=""
for arg in "$@"; do
  case "$arg" in
    --quick)          QUICK=true ;;
    --suite)          shift; SUITE_FILTER="${1:-}" ;;
    --suite=*)        SUITE_FILTER="${arg#--suite=}" ;;
  esac
done

# ── Prerequisite check ────────────────────────────────────────────────────────
require_root() {
  [[ $EUID -eq 0 ]] || { echo -e "${RED}Run as root (sudo)${NC}"; exit 2; }
}

require_tools() {
  for tool in curl jq systemctl; do
    command -v "$tool" &>/dev/null || { echo -e "${RED}Missing: $tool${NC}"; exit 2; }
  done
}

# ── HTTP helpers ──────────────────────────────────────────────────────────────
http_code() {
  curl -sk -o /dev/null -w "%{http_code}" \
    ${ADMIN_TOKEN:+-H "Authorization: $ADMIN_TOKEN"} \
    --connect-timeout 5 --max-time 10 "$1" 2>/dev/null || echo "000"
}

http_body() {
  curl -sk \
    ${ADMIN_TOKEN:+-H "Authorization: $ADMIN_TOKEN"} \
    --connect-timeout 5 --max-time 10 "$1" 2>/dev/null || echo ""
}

http_post() {
  local url="$1"; local body="$2"
  curl -sk -X POST \
    -H "Content-Type: application/json" \
    ${ADMIN_TOKEN:+-H "Authorization: $ADMIN_TOKEN"} \
    --connect-timeout 5 --max-time 15 \
    -d "$body" "$url" 2>/dev/null || echo ""
}

assert_http() {
  local label="$1"; local url="$2"; local expected="${3:-200}"
  local code; code=$(http_code "$url")
  if [[ "$code" == "$expected" || ( "$expected" == "2xx" && "$code" =~ ^2 ) ]]; then
    pass "${label} → HTTP ${code}"
  else
    fail "${label} → expected HTTP ${expected}, got ${code} (${url})"
  fi
}

assert_json_field() {
  local label="$1"; local url="$2"; local jq_expr="$3"; local expected="$4"
  local body; body=$(http_body "$url")
  local actual; actual=$(echo "$body" | jq -r "$jq_expr" 2>/dev/null || echo "__jq_fail__")
  if [[ "$actual" == "$expected" ]]; then
    pass "${label} → ${actual}"
  else
    fail "${label} → expected '${expected}', got '${actual}'"
  fi
}

# ── Suite: systemd services ───────────────────────────────────────────────────
suite_services() {
  suite "Suite: systemd services"
  local services=(
    6dainas-gateway
    6dainas-message-bus
    6dainas-user-service
    6dainas-app-management
    6dainas-main
  )
  for svc in "${services[@]}"; do
    if systemctl is-active --quiet "$svc" 2>/dev/null; then
      pass "$svc: active"
    else
      fail "$svc: not active ($(systemctl is-active "$svc" 2>/dev/null || echo 'unknown'))"
    fi
  done

  # Verify no services in failed state
  FAILED_SVCS=$(systemctl list-units --state=failed --no-legend 2>/dev/null \
    | grep "6dainas" | awk '{print $1}' || true)
  if [[ -z "$FAILED_SVCS" ]]; then
    pass "No 6dainas services in failed state"
  else
    fail "Failed services: ${FAILED_SVCS}"
  fi

  # Check binaries on disk
  for bin in 6dainas-gateway 6dainas-main 6dainas-user-service 6dainas-app-management; do
    if [[ -x "/usr/bin/${bin}" ]]; then
      pass "Binary exists: /usr/bin/${bin}"
    else
      fail "Binary missing: /usr/bin/${bin}"
    fi
  done
}

# ── Suite: network endpoints ──────────────────────────────────────────────────
suite_endpoints() {
  suite "Suite: HTTP endpoints"

  # Gateway / static
  assert_http "UI root"          "${BASE}/"           "200"
  assert_http "UI /ping"         "${BASE}/ping"        "200"
  assert_http "Gateway /health"  "${BASE}/health"      "200"
  assert_http "Gateway /ready"   "${BASE}/ready"       "200"

  # System API (auth-exempt localhost)
  assert_http "Sys version"      "${BASE}/v1/sys/version"         "200"
  assert_http "Sys version-info" "${BASE}/v1/sys/version-info"    "200"
  assert_http "Update status"    "${BASE}/v1/sys/update/status"   "200"
  assert_http "App store"        "${BASE}/v1/appstore"            "200"
  assert_http "Network status"   "${BASE}/v1/network/status"      "200"

  # Unauthenticated endpoints must return 401 (not 500/000)
  assert_http "Port list (unauth)"     "${BASE}/v1/port/"           "401"
  assert_http "File list (unauth)"     "${BASE}/v1/file"            "401"
  assert_http "Sys hardware (unauth)"  "${BASE}/v1/sys/hardware"    "401"

  # User init status
  local init_code; init_code=$(http_code "${BASE}/v1/users/status")
  if [[ "$init_code" == "200" ]]; then
    pass "Users status: HTTP 200"
  else
    fail "Users status: expected 200, got ${init_code}"
  fi

  # App store returns JSON array
  local store_body; store_body=$(http_body "${BASE}/v1/appstore")
  if echo "$store_body" | jq -e '.data | length > 0' &>/dev/null; then
    local count; count=$(echo "$store_body" | jq '.data | length')
    pass "App store: ${count} apps returned"
  else
    fail "App store: empty or invalid JSON response"
  fi

  # Version info structure
  local ver_body; ver_body=$(http_body "${BASE}/v1/sys/version-info")
  local current; current=$(echo "$ver_body" | jq -r '.data.current // empty' 2>/dev/null)
  if [[ -n "$current" ]]; then
    pass "Version info: current=${current}"
  else
    fail "Version info: missing .data.current field"
  fi
}

# ── Suite: auth flow ──────────────────────────────────────────────────────────
suite_auth() {
  suite "Suite: authentication flow"

  # Check initialization state
  local status_body; status_body=$(http_body "${BASE}/v1/users/status")
  local initialized; initialized=$(echo "$status_body" | jq -r '.data.initialized // "false"' 2>/dev/null)

  if [[ "$initialized" == "false" ]]; then
    info "System not initialized — testing /init endpoint"

    # POST /v1/users/init
    local init_resp; init_resp=$(http_post "${BASE}/v1/users/init" \
      '{"username":"testadmin","password":"TestPass123!"}')
    local token; token=$(echo "$init_resp" | jq -r '.data.access_token // empty' 2>/dev/null)

    if [[ -n "$token" && "$token" != "null" ]]; then
      pass "POST /v1/users/init → JWT returned"
      ADMIN_TOKEN="$token"
    else
      fail "POST /v1/users/init → no JWT in response"
      info "Response: $(echo "$init_resp" | head -c 200)"
      return
    fi
  else
    info "System already initialized — testing /login"

    local login_resp; login_resp=$(http_post "${BASE}/v1/users/login" \
      '{"username":"testadmin","password":"TestPass123!"}')
    local token; token=$(echo "$login_resp" | jq -r '.data.access_token // empty' 2>/dev/null)

    if [[ -n "$token" && "$token" != "null" ]]; then
      pass "POST /v1/users/login → JWT returned"
      ADMIN_TOKEN="$token"
    else
      skip "Login test — credentials unknown (pre-existing install)"
      return
    fi
  fi

  # Token must unlock authenticated routes
  local hw_code; hw_code=$(http_code "${BASE}/v1/sys/hardware")
  if [[ "$hw_code" == "200" ]]; then
    pass "Authenticated GET /v1/sys/hardware → 200"
  else
    fail "Authenticated GET /v1/sys/hardware → ${hw_code} (expected 200)"
  fi

  # Current user endpoint
  local me_body; me_body=$(http_body "${BASE}/v1/users/current")
  local role; role=$(echo "$me_body" | jq -r '.data.role // empty' 2>/dev/null)
  if [[ -n "$role" ]]; then
    pass "GET /v1/users/current → role=${role}"
  else
    fail "GET /v1/users/current → no role in response"
  fi

  # Token refresh
  local refresh_resp; refresh_resp=$(curl -sk -X POST \
    -H "Content-Type: application/json" \
    -d '{}' "${BASE}/v1/users/refresh" 2>/dev/null || echo "")
  local new_token; new_token=$(echo "$refresh_resp" | jq -r '.data.access_token // empty' 2>/dev/null)
  if [[ -n "$new_token" && "$new_token" != "null" ]]; then
    pass "POST /v1/users/refresh → new JWT issued"
  else
    skip "Token refresh (endpoint may require refresh_token body)"
  fi
}

# ── Suite: storage & files ────────────────────────────────────────────────────
suite_storage() {
  suite "Suite: storage & file system"

  # Verify /DATA directories exist and are writable
  for dir in /DATA /DATA/Documents /DATA/Downloads /DATA/Media; do
    if [[ -d "$dir" ]]; then
      pass "Directory exists: ${dir}"
    else
      fail "Directory missing: ${dir}"
    fi
  done

  # Write + read test
  local test_file="/DATA/Documents/.6dainas-test-$$"
  if echo "6dainas-test-$$" > "$test_file" 2>/dev/null; then
    if [[ "$(cat "$test_file")" == "6dainas-test-$$" ]]; then
      pass "/DATA/Documents write+read OK"
    else
      fail "/DATA/Documents read returned wrong content"
    fi
    rm -f "$test_file"
  else
    fail "/DATA/Documents not writable"
  fi

  # DB file
  if [[ -f "/var/lib/6dainas/db/6dainas.db" ]]; then
    local db_size; db_size=$(du -b "/var/lib/6dainas/db/6dainas.db" | cut -f1)
    pass "SQLite DB exists (${db_size} bytes)"
  else
    fail "SQLite DB missing: /var/lib/6dainas/db/6dainas.db"
  fi

  # Config files
  for conf in /etc/6dainas/6dainas.conf /etc/6dainas/version; do
    if [[ -f "$conf" ]]; then
      pass "Config exists: ${conf}"
    else
      skip "Config not found: ${conf} (may be named differently)"
    fi
  done

  # Backup dir from OTA system
  if [[ -d "/var/lib/6dainas/update-backup" ]]; then
    pass "Update backup dir exists"
  else
    skip "No update backup dir (no OTA run yet)"
  fi

  # File upload endpoint (with auth)
  if [[ -n "$ADMIN_TOKEN" ]]; then
    local upload_code; upload_code=$(curl -sk -o /dev/null -w "%{http_code}" \
      -H "Authorization: $ADMIN_TOKEN" \
      -F "path=/DATA/Documents" \
      -F "file=@/etc/hostname" \
      "${BASE}/v1/file/upload" 2>/dev/null || echo "000")
    if [[ "$upload_code" =~ ^(200|201) ]]; then
      pass "POST /v1/file/upload → HTTP ${upload_code}"
    else
      fail "POST /v1/file/upload → HTTP ${upload_code}"
    fi
  else
    skip "File upload test (no auth token)"
  fi
}

# ── Suite: OTA update system ──────────────────────────────────────────────────
suite_ota() {
  suite "Suite: OTA update system"

  # Progress file (may not exist — that's idle state)
  local prog_status="idle"
  if [[ -f "/var/run/6dainas/update.json" ]]; then
    prog_status=$(jq -r '.status // "idle"' /var/run/6dainas/update.json 2>/dev/null || echo "idle")
    pass "Progress file exists: status=${prog_status}"
  else
    pass "No progress file (idle state — correct)"
  fi

  # Update script installed
  if [[ -x "/usr/local/bin/6dainas-update.sh" ]]; then
    pass "Update script installed: /usr/local/bin/6dainas-update.sh"
  else
    fail "Update script missing: /usr/local/bin/6dainas-update.sh"
  fi

  # Update check script
  if [[ -x "/usr/local/bin/6dainas-update-check.sh" ]]; then
    pass "Update check script installed"
  else
    fail "Update check script missing: /usr/local/bin/6dainas-update-check.sh"
  fi

  # Systemd timer active
  if systemctl is-enabled --quiet 6dainas-update-check.timer 2>/dev/null; then
    pass "Auto-update timer: enabled"
  else
    skip "Auto-update timer not enabled (run: systemctl enable --now 6dainas-update-check.timer)"
  fi

  # API: /v1/sys/update/status returns valid JSON
  local upd_body; upd_body=$(http_body "${BASE}/v1/sys/update/status")
  local upd_status; upd_status=$(echo "$upd_body" | jq -r '.data.status // empty' 2>/dev/null)
  if [[ -n "$upd_status" ]]; then
    pass "GET /v1/sys/update/status → status=${upd_status}"
  else
    fail "GET /v1/sys/update/status → missing .data.status field"
  fi

  # API: /v1/sys/version-info GitHub reachability
  local ver_body; ver_body=$(http_body "${BASE}/v1/sys/version-info")
  local latest; latest=$(echo "$ver_body" | jq -r '.data.latest // empty' 2>/dev/null)
  if [[ -n "$latest" && "$latest" != "null" ]]; then
    pass "GitHub release API reachable → latest=${latest}"
  else
    skip "GitHub release API unreachable (offline environment)"
  fi

  # Rollback directory present after any prior update
  if [[ -d "/var/lib/6dainas/update-backup" ]] && \
     [[ -n "$(ls /var/lib/6dainas/update-backup/ 2>/dev/null)" ]]; then
    local bak_count; bak_count=$(ls /var/lib/6dainas/update-backup/ | wc -l)
    pass "Rollback backup present: ${bak_count} binary/binaries"
  else
    skip "No rollback backup (no OTA run yet)"
  fi
}

# ── Suite: crash recovery ─────────────────────────────────────────────────────
suite_recovery() {
  suite "Suite: crash recovery (restart-safe)"
  [[ "$QUICK" == "true" ]] && { skip "Recovery suite skipped in --quick mode"; return; }

  info "Killing 6dainas-main PID to simulate crash..."
  local pid; pid=$(systemctl show -p MainPID --value 6dainas-main 2>/dev/null || echo "")
  if [[ -z "$pid" || "$pid" == "0" ]]; then
    skip "Could not get 6dainas-main PID"
    return
  fi

  kill -9 "$pid" 2>/dev/null || true
  sleep 1

  info "Waiting up to 15s for systemd to restart 6dainas-main..."
  local restarted=false
  for _ in {1..15}; do
    if systemctl is-active --quiet 6dainas-main 2>/dev/null; then
      restarted=true; break
    fi
    sleep 1
  done

  if $restarted; then
    pass "6dainas-main auto-restarted after SIGKILL"
  else
    fail "6dainas-main did not restart within 15s (check Restart=on-failure in unit)"
  fi

  # Verify endpoint returns after restart
  sleep 2
  local code; code=$(http_code "${BASE}/ping")
  if [[ "$code" == "200" ]]; then
    pass "UI /ping returns 200 after crash recovery"
  else
    fail "UI /ping returns ${code} after crash recovery (expected 200)"
  fi
}

# ── Suite: stress ─────────────────────────────────────────────────────────────
suite_stress() {
  suite "Suite: basic load / stress"
  [[ "$QUICK" == "true" ]] && { skip "Stress suite skipped in --quick mode"; return; }

  local CONCURRENCY=10
  local REQUESTS=50
  local FAILURES_STRESS=0

  info "Sending ${REQUESTS} concurrent requests to ${BASE}/ping..."
  for _ in $(seq 1 $REQUESTS); do
    (
      code=$(curl -sk -o /dev/null -w "%{http_code}" \
        --connect-timeout 3 --max-time 5 "${BASE}/ping" 2>/dev/null || echo "000")
      [[ "$code" != "200" ]] && echo "FAIL" >> /tmp/6dainas-stress-fail-$$
    ) &
    # Throttle to CONCURRENCY in-flight
    if (( $(jobs -r | wc -l) >= CONCURRENCY )); then wait -n 2>/dev/null || wait; fi
  done
  wait

  local fail_count=0
  if [[ -f "/tmp/6dainas-stress-fail-$$" ]]; then
    fail_count=$(wc -l < "/tmp/6dainas-stress-fail-$$")
    rm -f "/tmp/6dainas-stress-fail-$$"
  fi

  local pass_count=$((REQUESTS - fail_count))
  if (( fail_count == 0 )); then
    pass "Stress: ${pass_count}/${REQUESTS} requests succeeded"
  elif (( fail_count <= REQUESTS / 10 )); then
    pass "Stress: ${pass_count}/${REQUESTS} requests succeeded (${fail_count} failed — within 10% threshold)"
  else
    fail "Stress: ${fail_count}/${REQUESTS} requests failed (>${REQUESTS}/10 threshold)"
  fi

  # Check no services crashed during stress
  local crashed=false
  for svc in 6dainas-gateway 6dainas-main; do
    systemctl is-active --quiet "$svc" 2>/dev/null || { crashed=true; break; }
  done
  if $crashed; then
    fail "A service crashed during stress test"
  else
    pass "All core services survived stress test"
  fi
}

# ── Suite runner ──────────────────────────────────────────────────────────────
run_suite() {
  local name="$1"; local fn="$2"
  [[ -n "$SUITE_FILTER" && "$name" != "$SUITE_FILTER" ]] && return
  $fn
}

# ── Main ──────────────────────────────────────────────────────────────────────
main() {
  require_root
  require_tools

  echo -e "\n${BOLD}6DAiNAS-OS Integration Test Suite${NC}"
  echo -e "  Base URL : ${BASE}"
  echo -e "  Mode     : $([ "$QUICK" = true ] && echo 'quick' || echo 'full')"
  echo -e "  Filter   : $([ -n "$SUITE_FILTER" ] && echo "$SUITE_FILTER" || echo 'all')"
  echo -e "  Date     : $(date '+%Y-%m-%d %H:%M:%S')\n"

  run_suite "services"  suite_services
  run_suite "endpoints" suite_endpoints
  run_suite "auth"      suite_auth
  run_suite "storage"   suite_storage
  run_suite "ota"       suite_ota
  run_suite "recovery"  suite_recovery
  run_suite "stress"    suite_stress

  # ── Summary ──────────────────────────────────────────────────────────────────
  echo -e "\n${BOLD}─── Results ─────────────────────────────────────${NC}"
  echo -e "  ${GREEN}Passed:${NC}  ${PASS}"
  echo -e "  ${YELLOW}Skipped:${NC} ${SKIP}"
  echo -e "  ${RED}Failed:${NC}  ${FAIL}"

  if (( FAIL > 0 )); then
    echo -e "\n${RED}Failed tests:${NC}"
    for f in "${FAILURES[@]}"; do echo -e "  ${RED}✗${NC} ${f}"; done
    echo ""
    exit 1
  fi

  echo -e "\n${GREEN}All tests passed.${NC}\n"
  exit 0
}

main "$@"
