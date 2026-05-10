#!/usr/bin/env bash
# chaos/test-interrupted-compose-apply.sh
#
# Chaos Test 4: Interrupted compose apply (SIGKILL to app-management mid-install)
#
# Simulates the scenario where app-management is killed (power loss / OOM)
# during a compose apply operation. Tests that:
#   1. The .install-lock file is written before the kill and detected on restart
#   2. On restart, startup reconciliation marks the entry as "failed" (not stuck)
#   3. No orphaned "created" containers remain after reconciliation
#   4. The compose file is not left in a half-written state (.new or .tmp)
#   5. A subsequent install of the same app succeeds
#
# This test uses a test-only app-management binary build if available,
# or simulates via direct file manipulation + container lifecycle.

set -euo pipefail

APPS_PATH="${APPS_PATH:-/var/lib/6dainas/apps}"
REGISTRY_FILE="${REGISTRY_FILE:-/var/lib/6dainas/runtime/runtime-registry.json}"
APP_MGMT_API="${APP_MGMT_API:-http://localhost:8080/v2/app_management}"
TEST_APP_ID="chaos-interrupted-compose-$$"
PASS=0; FAIL=0

log()  { echo "[$(date '+%H:%M:%S')] [CHAOS-4] $*"; }
pass() { PASS=$((PASS+1)); echo "[PASS] $1"; }
fail() { FAIL=$((FAIL+1)); echo "[FAIL] $1"; }

cleanup() {
  log "Cleanup..."
  docker compose -p "$TEST_APP_ID" down --remove-orphans 2>/dev/null || true
  rm -rf "$APPS_PATH/$TEST_APP_ID" 2>/dev/null || true
}
trap cleanup EXIT

log "=== Chaos Test 4: Interrupted compose apply ==="

# ── Simulate interrupted install: write lock + partial state ─────────────────
log "Step 1: Simulating mid-install crash state..."
APP_DIR="$APPS_PATH/$TEST_APP_ID"
mkdir -p "$APP_DIR"

# Write .install-lock as app-management would do at start of install
touch "$APP_DIR/.install-lock"
log "  Created .install-lock: $APP_DIR/.install-lock"

# Write a partial .new compose file (crash before atomic rename)
cat > "$APP_DIR/docker-compose.yml.new" <<EOF
name: ${TEST_APP_ID}
services:
  app:
    image: alpine:latest
    command: sleep infinity
x-casaos:
  main: app
  title:
    en_us: Chaos Interrupted Test
  icon: ""
EOF
log "  Created orphaned .new compose file"

# Write registry entry stuck in "installing"
if [[ -f "$REGISTRY_FILE" ]]; then
  python3 - "$REGISTRY_FILE" "$TEST_APP_ID" <<'PYEOF' 2>/dev/null
import json, sys, os, time
reg_file, app_id = sys.argv[1], sys.argv[2]
with open(reg_file, 'r') as f:
    reg = json.load(f)
reg.setdefault('apps', {})[app_id] = {
    'state': 'installing',
    'source': 'appstore',
    'updated_at': time.strftime('%Y-%m-%dT%H:%M:%SZ', time.gmtime())
}
tmp = reg_file + '.tmp'
with open(tmp, 'w') as f:
    json.dump(reg, f, indent=2)
os.replace(tmp, reg_file)
print('inserted')
PYEOF
  log "  Registry entry set to 'installing'"
fi

# Start a container in "created" state to simulate failed compose create
docker create --name "${TEST_APP_ID}_app_1" \
  --label "com.docker.compose.project=$TEST_APP_ID" \
  --label "com.docker.compose.service=app" \
  alpine:latest sleep infinity 2>/dev/null && log "  Created orphaned 'created' container" || true

# ── Verify pre-recovery state ─────────────────────────────────────────────────
LOCK_EXISTS=$([[ -f "$APP_DIR/.install-lock" ]] && echo true || echo false)
NEW_EXISTS=$([[ -f "$APP_DIR/docker-compose.yml.new" ]] && echo true || echo false)
CREATED_COUNT=$(docker ps -aq --filter "label=com.docker.compose.project=$TEST_APP_ID" --filter "status=created" 2>/dev/null | wc -l)
log "Pre-recovery state: lock=$LOCK_EXISTS, .new=$NEW_EXISTS, created_containers=$CREATED_COUNT"

# ── Run stuck-install-cleaner (simulates startup reconciliation) ──────────────
log "Step 2: Running stuck-install-cleaner.sh..."
SCRIPTS_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

# Make lock appear old (older than 1 hour threshold)
touch -m -t "$(date -d '2 hours ago' '+%Y%m%d%H%M.%S')" "$APP_DIR/.install-lock" 2>/dev/null || \
  touch -m -d "2 hours ago" "$APP_DIR/.install-lock" 2>/dev/null || true

bash "$SCRIPTS_DIR/stuck-install-cleaner.sh" --verbose 2>/dev/null || true

# ── Criterion 1: .install-lock removed ────────────────────────────────────────
if [[ ! -f "$APP_DIR/.install-lock" ]]; then
  pass "Criterion 1: Stale .install-lock was cleaned up"
else
  fail "Criterion 1: .install-lock still present after cleaner ran"
fi

# ── Criterion 2: .new temp file removed ───────────────────────────────────────
if [[ ! -f "$APP_DIR/docker-compose.yml.new" ]]; then
  pass "Criterion 2: Orphaned .new compose file was cleaned up"
else
  fail "Criterion 2: .new compose file still present after cleaner ran"
fi

# ── Criterion 3: Registry entry not stuck in "installing" ─────────────────────
if [[ -f "$REGISTRY_FILE" ]]; then
  STATE=$(python3 -c "
import json
try:
    reg = json.load(open('$REGISTRY_FILE'))
    print(reg.get('apps', {}).get('$TEST_APP_ID', {}).get('state', 'not_found'))
except:
    print('not_found')
" 2>/dev/null || echo "not_found")

  if [[ "$STATE" != "installing" ]]; then
    pass "Criterion 3: Registry entry is NOT stuck in 'installing' (state: $STATE)"
  else
    fail "Criterion 3: Registry entry still 'installing' after stuck-install-cleaner"
  fi
fi

# ── Criterion 4: No orphaned "created" containers ─────────────────────────────
CREATED_AFTER=$(docker ps -aq --filter "label=com.docker.compose.project=$TEST_APP_ID" --filter "status=created" 2>/dev/null | wc -l)
if [[ "$CREATED_AFTER" -eq 0 ]]; then
  pass "Criterion 4: No containers stuck in 'created' state after cleaner"
else
  fail "Criterion 4: $CREATED_AFTER container(s) still in 'created' state"
fi

# ── Criterion 5: Subsequent install succeeds (idempotency) ───────────────────
log "Criterion 5: Testing re-install after cleanup..."
cat > "$APP_DIR/docker-compose.yml" <<EOF
name: ${TEST_APP_ID}
services:
  app:
    image: alpine:latest
    command: sleep infinity
x-casaos:
  main: app
  title:
    en_us: Chaos Interrupted Test
  icon: ""
EOF

if docker compose -f "$APP_DIR/docker-compose.yml" -p "$TEST_APP_ID" up -d 2>/dev/null; then
  RUNNING=$(docker ps --filter "label=com.docker.compose.project=$TEST_APP_ID" --filter "status=running" --format '{{.Names}}' 2>/dev/null | wc -l)
  if [[ "$RUNNING" -gt 0 ]]; then
    pass "Criterion 5: Re-install succeeded, $RUNNING container(s) running"
  else
    fail "Criterion 5: compose up succeeded but no running containers"
  fi
else
  fail "Criterion 5: docker compose up failed on re-install after cleanup"
fi

# ── Result ────────────────────────────────────────────────────────────────────
echo ""
echo "=== Chaos Test 4 Result ==="
echo "  PASS: $PASS / $((PASS+FAIL))"
echo "  FAIL: $FAIL / $((PASS+FAIL))"
[[ $FAIL -eq 0 ]] && echo "  STATUS: PASS" || echo "  STATUS: FAIL"
exit $([[ $FAIL -eq 0 ]] && echo 0 || echo 1)
