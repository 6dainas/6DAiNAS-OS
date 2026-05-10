#!/usr/bin/env bash
# chaos/test-daemon-restart-during-install.sh
#
# Chaos Test 1: Docker daemon restart during app install
#
# Tests that an in-progress app install survives a Docker daemon restart:
#   - The installing goroutine uses a detached context (context.Background),
#     so a daemon restart mid-pull should cause a transient error that the
#     app-management service handles gracefully.
#   - After daemon restart, the install should be marked "failed" (not stuck
#     in "installing") and the partial image layers should be cleaned up.
#
# PASS criteria:
#   1. Docker daemon restarts without panicking app-management
#   2. Registry entry for test app is NOT stuck in "installing" after recovery
#   3. No orphaned "created" containers for the test app remain
#   4. app-management service is still responding to API calls
#   5. A subsequent install of the same app succeeds (idempotent)
#
# REQUIREMENTS: root, systemd, Docker, curl, jq
# SAFE TO RUN ON: EC2 test environment ONLY — restarts Docker daemon

set -euo pipefail

APP_MGMT_API="${APP_MGMT_API:-http://localhost:8080/v2/app_management}"
TEST_APP_NAME="chaos-daemon-restart-test-$$"
TEST_IMAGE="alpine:latest"
RESTART_DELAY_SECONDS=5
DOCKER_RESTART_WAIT=15
COMPOSE_DIR="/tmp/${TEST_APP_NAME}"
PASS=0; FAIL=0

log()  { echo "[$(date '+%H:%M:%S')] [CHAOS-1] $*"; }
pass() { PASS=$((PASS+1)); echo "[PASS] $1"; }
fail() { FAIL=$((FAIL+1)); echo "[FAIL] $1"; }
cleanup() {
  log "Cleanup..."
  docker compose -f "$COMPOSE_DIR/docker-compose.yml" -p "$TEST_APP_NAME" down --remove-orphans 2>/dev/null || true
  rm -rf "$COMPOSE_DIR" 2>/dev/null || true
}
trap cleanup EXIT

if [[ $EUID -ne 0 ]]; then
  echo "ERROR: This test requires root (it restarts Docker daemon)" >&2
  exit 1
fi

log "=== Chaos Test 1: Docker daemon restart during install ==="

# ── Setup: create a test compose file ────────────────────────────────────────
mkdir -p "$COMPOSE_DIR"
cat > "$COMPOSE_DIR/docker-compose.yml" <<EOF
name: ${TEST_APP_NAME}
services:
  app:
    image: ${TEST_IMAGE}
    command: sleep infinity
    restart: unless-stopped
x-casaos:
  main: app
  title:
    en_us: Chaos Daemon Restart Test
  icon: ""
  description:
    en_us: Chaos test app — safe to delete
  category: test
EOF

# ── Step 1: Start install via API ─────────────────────────────────────────────
log "Step 1: Submit install via API..."
HTTP_CODE=$(curl -sf -w '%{http_code}' -o /tmp/chaos1-install-response.json \
  -X POST "$APP_MGMT_API/compose" \
  -H "Content-Type: application/json" \
  -d "{\"file\": $(python3 -c "import json; print(json.dumps(open('$COMPOSE_DIR/docker-compose.yml').read()))")}" \
  2>/dev/null || echo "000")

if [[ "$HTTP_CODE" == "200" || "$HTTP_CODE" == "201" || "$HTTP_CODE" == "202" ]]; then
  log "Install submitted (HTTP $HTTP_CODE)"
else
  log "API install unavailable (HTTP $HTTP_CODE) — falling back to direct compose"
  # Direct install for testing without API
  docker compose -f "$COMPOSE_DIR/docker-compose.yml" -p "$TEST_APP_NAME" up -d --no-start 2>/dev/null &
  COMPOSE_PID=$!
fi

# ── Step 2: Restart Docker daemon mid-install ─────────────────────────────────
log "Step 2: Waiting ${RESTART_DELAY_SECONDS}s then restarting Docker daemon..."
sleep "$RESTART_DELAY_SECONDS"

log "Restarting Docker daemon (systemctl restart docker)..."
systemctl restart docker

log "Waiting ${DOCKER_RESTART_WAIT}s for daemon to come back..."
DAEMON_UP=false
for i in $(seq 1 $((DOCKER_RESTART_WAIT * 2))); do
  if docker info >/dev/null 2>&1; then
    DAEMON_UP=true
    log "Docker daemon responded after ${i}x500ms"
    break
  fi
  sleep 0.5
done

# ── Criterion 1: Daemon restarted successfully ────────────────────────────────
if $DAEMON_UP; then
  pass "Criterion 1: Docker daemon restarted and is responding"
else
  fail "Criterion 1: Docker daemon did NOT come back within ${DOCKER_RESTART_WAIT}s"
fi

# ── Criterion 2: app-management still responding ──────────────────────────────
sleep 2
AM_ALIVE=$(curl -sf --max-time 5 "$APP_MGMT_API/health" 2>/dev/null | python3 -c "import json,sys; print(json.load(sys.stdin).get('status',''))" 2>/dev/null || echo "")
if [[ "$AM_ALIVE" == "ok" || "$AM_ALIVE" == "running" ]]; then
  pass "Criterion 2: app-management API still responding after daemon restart"
else
  # app-management may not have /health — try any valid endpoint
  APPS_RESP=$(curl -sf --max-time 5 "$APP_MGMT_API/compose" 2>/dev/null || echo "")
  if [[ -n "$APPS_RESP" ]]; then
    pass "Criterion 2: app-management API still responding after daemon restart"
  else
    fail "Criterion 2: app-management API not responding after daemon restart"
  fi
fi

# ── Criterion 3: No orphaned "created" containers ─────────────────────────────
sleep 5  # Give app-management time to reconcile
CREATED=$(docker ps -aq --filter "label=com.docker.compose.project=$TEST_APP_NAME" --filter "status=created" 2>/dev/null | wc -l)
if [[ "$CREATED" -eq 0 ]]; then
  pass "Criterion 3: No containers stuck in 'created' state for test app"
else
  fail "Criterion 3: $CREATED container(s) still stuck in 'created' state"
  docker ps -a --filter "label=com.docker.compose.project=$TEST_APP_NAME" 2>/dev/null || true
fi

# ── Criterion 4: Registry entry not stuck in "installing" ────────────────────
REGISTRY_FILE="${REGISTRY_FILE:-/var/lib/6dainas/runtime/runtime-registry.json}"
if [[ -f "$REGISTRY_FILE" ]]; then
  STATE=$(python3 -c "
import json
try:
    reg = json.load(open('$REGISTRY_FILE'))
    print(reg.get('apps', {}).get('$TEST_APP_NAME', {}).get('state', 'not_found'))
except:
    print('not_found')
" 2>/dev/null || echo "not_found")

  if [[ "$STATE" != "installing" ]]; then
    pass "Criterion 4: Registry entry is NOT stuck in 'installing' (state: $STATE)"
  else
    fail "Criterion 4: Registry entry is still 'installing' after daemon restart"
  fi
else
  log "Criterion 4: Registry file not found — skipping registry check"
fi

# ── Criterion 5: Re-install succeeds (idempotency) ────────────────────────────
log "Criterion 5: Testing re-install idempotency..."
if docker compose -f "$COMPOSE_DIR/docker-compose.yml" -p "$TEST_APP_NAME" up -d 2>/dev/null; then
  RUNNING=$(docker ps --filter "label=com.docker.compose.project=$TEST_APP_NAME" --filter "status=running" --format '{{.Names}}' 2>/dev/null | wc -l)
  if [[ "$RUNNING" -gt 0 ]]; then
    pass "Criterion 5: Re-install succeeded, $RUNNING container(s) running"
  else
    fail "Criterion 5: docker compose up succeeded but no running containers"
  fi
else
  fail "Criterion 5: docker compose up failed on re-install"
fi

# ── Result ────────────────────────────────────────────────────────────────────
echo ""
echo "=== Chaos Test 1 Result ==="
echo "  PASS: $PASS / $((PASS+FAIL))"
echo "  FAIL: $FAIL / $((PASS+FAIL))"
[[ $FAIL -eq 0 ]] && echo "  STATUS: PASS" || echo "  STATUS: FAIL"
exit $([[ $FAIL -eq 0 ]] && echo 0 || echo 1)
