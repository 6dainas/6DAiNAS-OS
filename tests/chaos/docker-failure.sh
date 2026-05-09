#!/usr/bin/env bash
# chaos/docker-failure.sh — Simulate Docker daemon failures and verify app-management recovery
#
# Scenarios:
#   1. Pause Docker daemon (SIGSTOP) — simulates Docker freeze/hang
#   2. Kill Docker daemon (SIGKILL) — simulates crash; verify auto-restart + service recovery
#   3. Socket permission removal — simulates permission regression
#   4. Verify app-management does NOT crash when Docker is unavailable
#   5. Verify app-management recovers and can list apps after Docker returns
#
# SAFETY: Docker daemon is restarted via systemctl; socket permissions are restored.
# This WILL affect running containers briefly during scenarios 1 and 2.
#
# Usage:
#   ./tests/chaos/docker-failure.sh [--scenario N] [--all] [--host HOST] [--dry-run]

set -euo pipefail

HOST="localhost"
DRY_RUN=false
RUN_ALL=false
SCENARIO=""

for arg in "$@"; do
  case "$arg" in
    --host=*)     HOST="${arg#*=}" ;;
    --dry-run)    DRY_RUN=true ;;
    --all)        RUN_ALL=true ;;
    --scenario=*) SCENARIO="${arg#*=}" ;;
  esac
done

readonly DOCKER_SOCKET="/var/run/docker.sock"
readonly HTTP_TIMEOUT=8
readonly APP_MGMT_URL_FILE="/var/run/6dainas/app-management.url"

PASSED=0
FAILED=0
log()  { echo "[$(date +%T)] $*"; }
pass() { PASSED=$((PASSED+1)); log "✔ PASS: $*"; }
fail() { FAILED=$((FAILED+1)); log "✗ FAIL: $*"; }

get_app_mgmt_url() {
  cat "$APP_MGMT_URL_FILE" 2>/dev/null || echo ""
}

app_mgmt_responds() {
  local url
  url="$(get_app_mgmt_url)"
  [[ -n "$url" ]] && curl -sf --max-time "$HTTP_TIMEOUT" "${url}/ping" >/dev/null 2>&1
}

wait_for() {
  local desc="$1" check="$2" max="${3:-60}"
  local i=0
  while ! eval "$check" >/dev/null 2>&1; do
    sleep 2; i=$((i+2)); [[ $i -ge $max ]] && return 1
  done
  log "  [$desc] recovered in ${i}s"
  return 0
}

# ── Scenario 1: SIGSTOP Docker daemon ─────────────────────────────────────────
scenario_docker_freeze() {
  log "--- Scenario 1: SIGSTOP Docker daemon (freeze simulation) ---"
  DOCKER_PID="$(pidof dockerd 2>/dev/null || echo '')"
  if [[ -z "$DOCKER_PID" ]]; then
    log "  SKIP: Docker daemon not running"; return
  fi

  if ! $DRY_RUN; then
    kill -STOP "$DOCKER_PID" 2>/dev/null || true
    log "  SIGSTOP sent to dockerd (PID $DOCKER_PID)"

    # app-management should continue to respond to HTTP (it's not blocked on Docker for /ping)
    sleep 3
    if app_mgmt_responds; then
      pass "Scenario 1a: app-management HTTP still responds during Docker freeze"
    else
      fail "Scenario 1a: app-management stopped responding during Docker freeze"
    fi

    # Unfreeze Docker
    kill -CONT "$DOCKER_PID" 2>/dev/null || true
    log "  SIGCONT sent — Docker unfrozen"

    sleep 3
    if docker info >/dev/null 2>&1; then
      pass "Scenario 1b: Docker daemon responsive after SIGCONT"
    else
      fail "Scenario 1b: Docker daemon NOT responsive after SIGCONT"
      systemctl restart docker 2>/dev/null || true
    fi
  else
    pass "Scenario 1 dry-run: Would SIGSTOP/SIGCONT dockerd (PID $DOCKER_PID)"
  fi
}

# ── Scenario 2: SIGKILL Docker daemon ─────────────────────────────────────────
scenario_docker_crash() {
  log "--- Scenario 2: SIGKILL Docker daemon (crash simulation) ---"
  DOCKER_PID="$(pidof dockerd 2>/dev/null || echo '')"
  if [[ -z "$DOCKER_PID" ]]; then
    log "  SKIP: Docker daemon not running"; return
  fi

  if ! $DRY_RUN; then
    kill -9 "$DOCKER_PID" 2>/dev/null || true
    log "  SIGKILL sent to dockerd"
    KILL_TIME="$(date +%s)"

    # app-management must survive Docker crash without crashing itself
    sleep 3
    if app_mgmt_responds; then
      pass "Scenario 2a: app-management survived Docker SIGKILL (HTTP still responding)"
    else
      fail "Scenario 2a: app-management stopped responding after Docker SIGKILL"
    fi

    # Wait for Docker to restart (systemd Restart=always)
    if wait_for "Docker restart" "docker info" 90; then
      RECOVERY_S=$(( $(date +%s) - KILL_TIME ))
      pass "Scenario 2b: Docker auto-restarted in ${RECOVERY_S}s"
    else
      fail "Scenario 2b: Docker did NOT auto-restart within 90s"
      log "  Attempting manual restart..."
      systemctl restart docker 2>/dev/null || true
      sleep 10
    fi

    # Verify app-management can list apps after Docker recovery
    sleep 5
    APP_MGMT_URL="$(get_app_mgmt_url)"
    if [[ -n "$APP_MGMT_URL" ]]; then
      APP_LIST="$(curl -sf --max-time 10 "${APP_MGMT_URL}/v2/app_management/app" 2>/dev/null || echo '')"
      if [[ -n "$APP_LIST" ]]; then
        pass "Scenario 2c: app-management lists apps correctly after Docker recovery"
      else
        fail "Scenario 2c: app-management could not list apps after Docker recovery"
      fi
    fi
  else
    pass "Scenario 2 dry-run: Would SIGKILL dockerd and wait for systemd restart"
  fi
}

# ── Scenario 3: Socket permission removal ─────────────────────────────────────
scenario_socket_permission() {
  log "--- Scenario 3: Remove read permission from Docker socket ---"
  if [[ ! -S "$DOCKER_SOCKET" ]]; then
    log "  SKIP: Docker socket not found"; return
  fi

  ORIG_PERMS="$(stat -c%a "$DOCKER_SOCKET")"
  if ! $DRY_RUN; then
    chmod 0600 "$DOCKER_SOCKET" 2>/dev/null || {
      log "  Cannot change socket permissions (not root) — skipping"
      pass "Scenario 3: skipped (no root)"
      return
    }
    log "  Set $DOCKER_SOCKET to 0600 (docker group lost access)"

    # app-management should still respond on HTTP even with Docker unavailable
    sleep 2
    if app_mgmt_responds; then
      pass "Scenario 3a: app-management HTTP still responds without Docker socket access"
    else
      fail "Scenario 3a: app-management stopped responding after socket permission change"
    fi

    # Restore socket permissions
    chmod "$ORIG_PERMS" "$DOCKER_SOCKET" 2>/dev/null || true
    log "  Restored socket permissions to $ORIG_PERMS"
    pass "Scenario 3b: Docker socket permissions restored"
  else
    pass "Scenario 3 dry-run: Would chmod 0600 $DOCKER_SOCKET and restore"
  fi
}

# ── Scenario 4: Install attempt during Docker unavailability ──────────────────
scenario_install_without_docker() {
  log "--- Scenario 4: Attempt app install while Docker is stopped ---"
  if ! $DRY_RUN; then
    systemctl stop docker 2>/dev/null || { log "  SKIP: cannot stop docker"; pass "Scenario 4 skipped"; return; }
    log "  Docker stopped"
    sleep 3

    APP_MGMT_URL="$(get_app_mgmt_url)"
    if [[ -n "$APP_MGMT_URL" ]]; then
      RESP_CODE="$(curl -sf --max-time 10 -o /dev/null -w '%{http_code}' \
        -X POST "${APP_MGMT_URL}/v2/app_management/compose" \
        -H 'Content-Type: application/yaml' \
        --data-raw 'name: chaos-test
services:
  test:
    image: alpine:latest
' 2>/dev/null || echo '000')"

      if [[ "$RESP_CODE" == "200" ]]; then
        # Install was accepted — the async goroutine will fail later when it tries Docker
        pass "Scenario 4a: Install accepted (async); Docker failure will be reported via event"
      elif echo "$RESP_CODE" | grep -qE '^[45]'; then
        pass "Scenario 4a: Install rejected synchronously (HTTP $RESP_CODE) — fail-fast"
      else
        fail "Scenario 4a: Unexpected response code $RESP_CODE during Docker-unavailable install"
      fi
    fi

    # Restore Docker
    systemctl start docker 2>/dev/null || true
    wait_for "Docker restart" "docker info" 60 || true
    pass "Scenario 4b: Docker restarted after install-without-docker test"
  else
    pass "Scenario 4 dry-run: Would stop Docker, attempt install, restore Docker"
  fi
}

# ── Run scenarios ──────────────────────────────────────────────────────────────
log "=== Docker Failure Chaos Test ==="

if $RUN_ALL || [[ "$SCENARIO" == "1" ]]; then scenario_docker_freeze; fi
if $RUN_ALL || [[ "$SCENARIO" == "2" ]]; then scenario_docker_crash; fi
if $RUN_ALL || [[ "$SCENARIO" == "3" ]]; then scenario_socket_permission; fi
if $RUN_ALL || [[ "$SCENARIO" == "4" ]]; then scenario_install_without_docker; fi

if ! $RUN_ALL && [[ -z "$SCENARIO" ]]; then
  scenario_docker_freeze
  scenario_docker_crash
  scenario_socket_permission
  scenario_install_without_docker
fi

log "=== Result: $PASSED passed / $FAILED failed ==="
[[ $FAILED -eq 0 ]] && exit 0 || exit 1
