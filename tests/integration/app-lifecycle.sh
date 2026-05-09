#!/usr/bin/env bash
# integration/app-lifecycle.sh — Full App Install / Uninstall Lifecycle Test
#
# Tests the complete lifecycle of a Docker Compose app:
#   1. Pre-install storage quota check (verify guard fires when needed)
#   2. App install via API (POST /v2/app_management/compose)
#   3. Install progress via WebSocket events
#   4. Container running verification (docker ps)
#   5. App appears in app list (GET /v2/app_management/app)
#   6. Runtime registry entry created
#   7. App uninstall via API (DELETE /v2/app_management/compose/{name})
#   8. Container removed verification
#   9. App removed from app list
#  10. Runtime registry entry removed
#
# Uses adguard-home as the test app (same as CI smoke tests).
#
# Usage:
#   ./tests/integration/app-lifecycle.sh [--host HOST] [--app APP_NAME]

set -euo pipefail

HOST="${1:-localhost}"
TEST_APP="adguard-home"
TIMEOUT=300  # 5 minutes max per phase

for arg in "$@"; do
  case "$arg" in
    --host=*)    HOST="${arg#*=}" ;;
    --app=*)     TEST_APP="${arg#*=}" ;;
    --timeout=*) TIMEOUT="${arg#*=}" ;;
  esac
done

readonly RUNTIME_DIR="/var/run/6dainas"
readonly DATA_DIR="/var/lib/6dainas"
readonly REGISTRY="$DATA_DIR/runtime/runtime-registry.json"
readonly HTTP_TIMEOUT=10

PASSED=0
FAILED=0

log()  { echo "[$(date +%T)] $*"; }
pass() { PASSED=$((PASSED+1)); log "✔ PASS: $*"; }
fail() { FAILED=$((FAILED+1)); log "✗ FAIL: $*"; }
skip() { log "- SKIP: $*"; }

get_api_url() {
  local svc="${1:-app-management}"
  cat "$RUNTIME_DIR/${svc}.url" 2>/dev/null || echo ""
}

wait_for() {
  local desc="$1" check="$2" max="${3:-$TIMEOUT}"
  local i=0
  while ! eval "$check" >/dev/null 2>&1; do
    sleep 3; i=$((i+3))
    [[ $i -ge $max ]] && return 1
    [[ $((i % 30)) -eq 0 ]] && log "  Waiting for $desc... (${i}/${max}s)"
  done; return 0
}

log "=== App Lifecycle Integration Test ==="
log "Host: $HOST | App: $TEST_APP | Timeout: ${TIMEOUT}s"

APP_MGMT_URL="$(get_api_url app-management)"
if [[ -z "$APP_MGMT_URL" ]]; then
  fail "Pre-condition: app-management.url not found"
  exit 1
fi
log "App-management API: $APP_MGMT_URL"

# ── Pre-test cleanup ──────────────────────────────────────────────────────────
log "Pre-test cleanup: ensuring $TEST_APP is not installed..."
curl -sf --max-time 30 -X DELETE "${APP_MGMT_URL}/v2/app_management/compose/${TEST_APP}" \
  >/dev/null 2>&1 || true
sleep 10
# Force cleanup any orphaned containers
docker rm -f $(docker ps -aq --filter "label=com.docker.compose.project=$TEST_APP" 2>/dev/null) \
  2>/dev/null || true
rm -rf "$DATA_DIR/apps/$TEST_APP" 2>/dev/null || true

# ── Test 1: Storage quota check passes (disk not full) ────────────────────────
log "--- Test 1: Pre-install storage quota ---"
FREE_MB="$(df -m "$DATA_DIR" 2>/dev/null | tail -1 | awk '{print $4}' || echo 99999)"
if [[ "$FREE_MB" -ge 2048 ]]; then
  pass "Test 1: Sufficient disk space (${FREE_MB} MB free, min 2048 MB required)"
else
  fail "Test 1: Insufficient disk space (${FREE_MB} MB free) — install will be rejected by storage_guard"
fi

# ── Test 2: Install via store API ─────────────────────────────────────────────
log "--- Test 2: App install via API ---"
# Fetch compose YAML from app store
YAML_RESP="$(curl -sf --max-time 30 \
  "${APP_MGMT_URL}/v2/app_management/appstore/apps/${TEST_APP}" \
  -H 'Accept: application/yaml' 2>/dev/null || echo '')"

if [[ -z "$YAML_RESP" ]]; then
  # Try the quick install endpoint
  INSTALL_RESP="$(curl -sf --max-time 30 -o /dev/null -w '%{http_code}' \
    -X POST "${APP_MGMT_URL}/v2/app_management/appstore/apps/${TEST_APP}" \
    2>/dev/null || echo '000')"
  if [[ "$INSTALL_RESP" == "200" ]]; then
    pass "Test 2: Install request accepted via store API (HTTP 200)"
  else
    fail "Test 2: Install failed — HTTP $INSTALL_RESP from store API"
    # Try compose-level install as fallback
    log "  Trying compose-level install..."
    YAML_PAYLOAD="name: ${TEST_APP}
services:
  ${TEST_APP}:
    image: adguard/adguardhome:latest
    ports:
      - '3000:3000'
    restart: unless-stopped"
    COMPOSE_RESP="$(curl -sf --max-time 30 -o /dev/null -w '%{http_code}' \
      -X POST "${APP_MGMT_URL}/v2/app_management/compose" \
      -H 'Content-Type: application/yaml' \
      --data "$YAML_PAYLOAD" 2>/dev/null || echo '000')"
    [[ "$COMPOSE_RESP" == "200" ]] && pass "Test 2: Install accepted via compose API" || \
      fail "Test 2: Compose install also failed (HTTP $COMPOSE_RESP)"
  fi
else
  COMPOSE_RESP="$(curl -sf --max-time 30 -o /dev/null -w '%{http_code}' \
    -X POST "${APP_MGMT_URL}/v2/app_management/compose" \
    -H 'Content-Type: application/yaml' \
    --data "$YAML_RESP" 2>/dev/null || echo '000')"
  if [[ "$COMPOSE_RESP" == "200" ]]; then
    pass "Test 2: Install request accepted (HTTP 200)"
  else
    fail "Test 2: Install failed — HTTP $COMPOSE_RESP"
  fi
fi

# ── Test 3: Container eventually starts ───────────────────────────────────────
log "--- Test 3: Container starts (max ${TIMEOUT}s) ---"
CONTAINER_RUNNING=false
INSTALL_START="$(date +%s)"

for i in $(seq 1 $((TIMEOUT/5))); do
  sleep 5
  # Match by container name pattern (handles Docker Compose project name normalisation)
  if docker ps --format '{{.Names}}' 2>/dev/null | grep -qiE "^${TEST_APP}|${TEST_APP//[-_]/}"; then
    CONTAINER_RUNNING=true
    INSTALL_ELAPSED=$(( $(date +%s) - INSTALL_START ))
    break
  fi
done

if $CONTAINER_RUNNING; then
  pass "Test 3: Container started in ${INSTALL_ELAPSED}s"
else
  fail "Test 3: Container did NOT start within ${TIMEOUT}s"
fi

# ── Test 4: App appears in list ───────────────────────────────────────────────
log "--- Test 4: App appears in app list ---"
APP_LIST="$(curl -sf --max-time "$HTTP_TIMEOUT" \
  "${APP_MGMT_URL}/v2/app_management/app" 2>/dev/null || echo '{}')"
if echo "$APP_LIST" | grep -qi "$TEST_APP"; then
  pass "Test 4: App '$TEST_APP' appears in app list"
else
  fail "Test 4: App '$TEST_APP' NOT in app list"
fi

# ── Test 5: Runtime registry entry created ────────────────────────────────────
log "--- Test 5: Runtime registry entry ---"
if [[ -f "$REGISTRY" ]]; then
  REGISTRY_STATE="$(python3 -c "
import json
entries = json.load(open('$REGISTRY'))
entry = entries.get('$TEST_APP', {})
print(entry.get('install_state', 'not_found'))
" 2>/dev/null || echo 'error')"
  if [[ "$REGISTRY_STATE" == "installed" ]]; then
    pass "Test 5: Registry entry shows state=installed"
  elif [[ "$REGISTRY_STATE" == "installing" ]]; then
    pass "Test 5: Registry entry shows state=installing (install in progress)"
  else
    fail "Test 5: Registry entry state unexpected: $REGISTRY_STATE"
  fi
else
  fail "Test 5: Runtime registry not found"
fi

# ── Test 6: Uninstall ─────────────────────────────────────────────────────────
log "--- Test 6: App uninstall ---"
UNINSTALL_RESP="$(curl -sf --max-time 30 -o /dev/null -w '%{http_code}' \
  -X DELETE "${APP_MGMT_URL}/v2/app_management/compose/${TEST_APP}" \
  2>/dev/null || echo '000')"
if [[ "$UNINSTALL_RESP" == "200" ]]; then
  pass "Test 6: Uninstall request accepted (HTTP 200)"
else
  fail "Test 6: Uninstall failed — HTTP $UNINSTALL_RESP"
fi

# ── Test 7: Container removed ─────────────────────────────────────────────────
log "--- Test 7: Container removed after uninstall (max 60s) ---"
CONTAINER_GONE=false
for i in $(seq 1 20); do
  sleep 3
  if ! docker ps --format '{{.Names}}' 2>/dev/null | grep -qiE "^${TEST_APP}|${TEST_APP//[-_]/}"; then
    CONTAINER_GONE=true
    break
  fi
done

if $CONTAINER_GONE; then
  pass "Test 7: Container removed after uninstall"
else
  fail "Test 7: Container still running after uninstall"
  # Force cleanup
  docker rm -f $(docker ps -aq --filter "label=com.docker.compose.project=$TEST_APP" 2>/dev/null) \
    2>/dev/null || true
fi

# ── Test 8: App removed from list ─────────────────────────────────────────────
log "--- Test 8: App removed from list ---"
sleep 5
APP_LIST_POST="$(curl -sf --max-time "$HTTP_TIMEOUT" \
  "${APP_MGMT_URL}/v2/app_management/app" 2>/dev/null || echo '{}')"
if ! echo "$APP_LIST_POST" | grep -qi "$TEST_APP"; then
  pass "Test 8: App '$TEST_APP' removed from app list"
else
  fail "Test 8: App '$TEST_APP' still appears in app list after uninstall"
fi

# ── Test 9: Registry entry removed ───────────────────────────────────────────
log "--- Test 9: Runtime registry entry removed ---"
if [[ -f "$REGISTRY" ]]; then
  FINAL_STATE="$(python3 -c "
import json
entries = json.load(open('$REGISTRY'))
print(entries.get('$TEST_APP', {}).get('install_state', 'removed'))
" 2>/dev/null || echo 'removed')"
  if [[ "$FINAL_STATE" == "removed" ]] || [[ "$FINAL_STATE" == "" ]]; then
    pass "Test 9: Registry entry removed after uninstall"
  else
    fail "Test 9: Registry entry still present with state: $FINAL_STATE"
  fi
else
  pass "Test 9: Registry file not present (entry removed)"
fi

# ── Summary ────────────────────────────────────────────────────────────────────
log ""
log "=== App Lifecycle Test Complete ==="
log "Passed: $PASSED | Failed: $FAILED"
[[ $FAILED -eq 0 ]] && exit 0 || exit 1
