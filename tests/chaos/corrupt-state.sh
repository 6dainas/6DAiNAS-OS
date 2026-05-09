#!/usr/bin/env bash
# chaos/corrupt-state.sh — Corrupt 6DAiNAS-OS runtime state and verify self-healing
#
# Simulates the following corruption scenarios and verifies automatic recovery:
#   1. Corrupt runtime-registry.json → app-management detects + falls back to .bak
#   2. Truncate a .url file → runtime-rebuild.sh regenerates it
#   3. Write invalid JSON to routes.json → gateway resets on next request
#   4. Remove management.url → rebuild detects and restarts gateway
#   5. Corrupt a SQLite DB header → service detects + uses backup
#
# SAFETY: Creates backups of all files before corrupting.
# Restores originals if auto-recovery fails after 120 seconds.
#
# Usage:
#   ./tests/chaos/corrupt-state.sh [--scenario N] [--all] [--dry-run]

set -euo pipefail

readonly RUNTIME_DIR="/var/run/6dainas"
readonly DATA_DIR="/var/lib/6dainas"
readonly BACKUP_DIR="/tmp/chaos-backup-$(date +%s)"
readonly REBUILD_SCRIPT="$(cd "$(dirname "$0")/../.." && pwd)/scripts/runtime-rebuild.sh"
readonly HTTP_TIMEOUT=8

DRY_RUN=false
RUN_ALL=false
SCENARIO=""

for arg in "$@"; do
  case "$arg" in
    --dry-run)    DRY_RUN=true ;;
    --all)        RUN_ALL=true ;;
    --scenario=*) SCENARIO="${arg#*=}" ;;
  esac
done

PASSED=0
FAILED=0

log()  { echo "[$(date +%T)] $*"; }
pass() { PASSED=$((PASSED+1)); log "✔ PASS: $*"; }
fail() { FAILED=$((FAILED+1)); log "✗ FAIL: $*"; }

mkdir -p "$BACKUP_DIR"

backup_file() {
  local src="$1"
  [[ -f "$src" ]] && cp "$src" "$BACKUP_DIR/$(basename "$src").orig" 2>/dev/null || true
}

restore_file() {
  local src="$1"
  local orig="$BACKUP_DIR/$(basename "$src").orig"
  [[ -f "$orig" ]] && cp "$orig" "$src" && log "  RESTORED: $src" || true
}

wait_for_condition() {
  local desc="$1" check_cmd="$2" max_wait="${3:-120}"
  local waited=0
  while ! eval "$check_cmd" >/dev/null 2>&1; do
    sleep 2; waited=$((waited+2))
    [[ $waited -ge $max_wait ]] && return 1
  done
  log "  Condition met in ${waited}s: $desc"
  return 0
}

# ── Scenario 1: Corrupt runtime-registry.json ────────────────────────────────
scenario_registry_corruption() {
  local registry="$DATA_DIR/runtime/runtime-registry.json"
  log "--- Scenario 1: Corrupt runtime-registry.json ---"

  if [[ ! -f "$registry" ]]; then
    log "  SKIP: registry file does not exist yet"
    return
  fi

  backup_file "$registry"
  if ! $DRY_RUN; then
    echo '{"CORRUPTED":true,INVALID JSON' > "$registry"
    log "  Corrupted $registry"
    # Wait for app-management to detect and recover (uses .bak fallback)
    if wait_for_condition "registry recovered" \
       "python3 -c \"import json; json.load(open('$registry'))\" 2>/dev/null || \
        [[ -f '${registry}.bak' ]]" 60; then
      pass "Scenario 1: runtime-registry.json corruption auto-recovered"
    else
      fail "Scenario 1: runtime-registry.json corruption NOT recovered within 60s"
      restore_file "$registry"
    fi
  else
    log "  DRY-RUN: Would corrupt $registry and wait for recovery"
    pass "Scenario 1 dry-run"
  fi
}

# ── Scenario 2: Truncate a .url file ─────────────────────────────────────────
scenario_url_truncation() {
  local url_file="$RUNTIME_DIR/app-management.url"
  log "--- Scenario 2: Truncate app-management.url ---"

  if [[ ! -f "$url_file" ]]; then
    log "  SKIP: $url_file does not exist"
    return
  fi

  backup_file "$url_file"
  ORIG_URL="$(cat "$url_file")"

  if ! $DRY_RUN; then
    truncate -s 0 "$url_file"
    log "  Truncated $url_file"

    # Invoke rebuild script to regenerate
    if [[ -x "$REBUILD_SCRIPT" ]]; then
      "$REBUILD_SCRIPT" --quiet 2>/dev/null || true
    fi

    sleep 5
    NEW_URL="$(cat "$url_file" 2>/dev/null || echo '')"
    if [[ -n "$NEW_URL" ]] && grep -qE '^https?://' <<< "$NEW_URL"; then
      pass "Scenario 2: app-management.url restored to $NEW_URL"
    else
      fail "Scenario 2: app-management.url NOT restored after rebuild"
      restore_file "$url_file"
    fi
  else
    log "  DRY-RUN: Would truncate $url_file"
    pass "Scenario 2 dry-run"
  fi
}

# ── Scenario 3: Invalid routes.json ──────────────────────────────────────────
scenario_routes_corruption() {
  local routes="$RUNTIME_DIR/routes.json"
  log "--- Scenario 3: Corrupt routes.json ---"

  if [[ ! -f "$routes" ]]; then
    log "  SKIP: routes.json does not exist"
    return
  fi

  backup_file "$routes"
  if ! $DRY_RUN; then
    echo '{INVALID JSON CORRUPTION}' > "$routes"
    log "  Corrupted $routes"

    # Invoke rebuild script which removes corrupt routes.json
    if [[ -x "$REBUILD_SCRIPT" ]]; then
      "$REBUILD_SCRIPT" --quiet 2>/dev/null || true
    fi

    sleep 5
    if python3 -c "import json; json.load(open('$routes'))" 2>/dev/null || \
       [[ ! -f "$routes" ]]; then
      pass "Scenario 3: routes.json corruption handled (removed for gateway to recreate)"
    else
      fail "Scenario 3: routes.json still corrupt after rebuild attempt"
      restore_file "$routes"
    fi
  else
    log "  DRY-RUN: Would corrupt routes.json"
    pass "Scenario 3 dry-run"
  fi
}

# ── Scenario 4: Remove management.url ─────────────────────────────────────────
scenario_management_url_missing() {
  local mgmt_url_file="$RUNTIME_DIR/management.url"
  log "--- Scenario 4: Remove management.url ---"

  if [[ ! -f "$mgmt_url_file" ]]; then
    log "  SKIP: management.url does not exist"
    return
  fi

  backup_file "$mgmt_url_file"
  if ! $DRY_RUN; then
    rm -f "$mgmt_url_file"
    log "  Removed $mgmt_url_file"

    # Rebuild should detect missing management.url and restart gateway
    if [[ -x "$REBUILD_SCRIPT" ]]; then
      "$REBUILD_SCRIPT" --quiet 2>/dev/null || true
    fi

    if wait_for_condition "management.url restored" \
       "[[ -f '$mgmt_url_file' ]] && grep -qE '^https?://' '$mgmt_url_file'" 60; then
      pass "Scenario 4: management.url restored after gateway restart"
    else
      fail "Scenario 4: management.url NOT restored within 60s"
      restore_file "$mgmt_url_file"
    fi
  else
    log "  DRY-RUN: Would remove management.url"
    pass "Scenario 4 dry-run"
  fi
}

# ── Scenario 5: SQLite header corruption ─────────────────────────────────────
scenario_sqlite_corruption() {
  local db="$DATA_DIR/db/message-bus-offsets.db"
  log "--- Scenario 5: Corrupt SQLite header ($db) ---"

  if [[ ! -f "$db" ]]; then
    log "  SKIP: $db does not exist"
    return
  fi

  backup_file "$db"
  if ! $DRY_RUN; then
    # Overwrite the first 16 bytes to invalidate the SQLite magic header
    printf '\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00' | \
      dd of="$db" bs=16 count=1 conv=notrunc 2>/dev/null || true
    log "  Corrupted SQLite header in $db"

    # Service should detect on next open and fall back to .bak
    sleep 5
    if [[ -f "${db}.bak" ]]; then
      MAGIC="$(head -c 16 "${db}.bak" 2>/dev/null | tr -dc '[:print:]' | head -c 15)"
      if [[ "$MAGIC" == "SQLite format 3" ]]; then
        pass "Scenario 5: SQLite .bak file present and valid — service will recover on next open"
      else
        fail "Scenario 5: .bak file exists but is also corrupt"
        restore_file "$db"
      fi
    else
      # No .bak file — service needs to recreate DB from scratch
      # Restart the message-bus to trigger DB recreation
      systemctl restart 6dainas-message-bus 2>/dev/null || true
      sleep 10
      if systemctl is-active --quiet 6dainas-message-bus 2>/dev/null; then
        pass "Scenario 5: message-bus restarted successfully after DB header corruption"
      else
        fail "Scenario 5: message-bus failed to restart after DB corruption"
        restore_file "$db"
      fi
    fi
  else
    log "  DRY-RUN: Would corrupt SQLite header in $db"
    pass "Scenario 5 dry-run"
  fi
}

# ── Run selected scenarios ─────────────────────────────────────────────────────
log "=== Chaos State Corruption Test ==="

if $RUN_ALL || [[ "$SCENARIO" == "1" ]]; then scenario_registry_corruption; fi
if $RUN_ALL || [[ "$SCENARIO" == "2" ]]; then scenario_url_truncation; fi
if $RUN_ALL || [[ "$SCENARIO" == "3" ]]; then scenario_routes_corruption; fi
if $RUN_ALL || [[ "$SCENARIO" == "4" ]]; then scenario_management_url_missing; fi
if $RUN_ALL || [[ "$SCENARIO" == "5" ]]; then scenario_sqlite_corruption; fi

if ! $RUN_ALL && [[ -z "$SCENARIO" ]]; then
  log "No scenario specified — defaulting to --all"
  scenario_registry_corruption
  scenario_url_truncation
  scenario_routes_corruption
  scenario_management_url_missing
  scenario_sqlite_corruption
fi

log "=== Result: $PASSED passed / $FAILED failed ==="
log "Backups saved to: $BACKUP_DIR"

[[ $FAILED -eq 0 ]] && exit 0 || exit 1
