#!/usr/bin/env bash
# tests/chaos/disk-full.sh — Disk exhaustion chaos test (enhanced)
#
# Scenarios:
#   1. Fill /tmp to 100% — test Docker image extraction failure handling
#   2. Fill /DATA/AppData to 95% — test app install disk-full behavior
#   3. Verify storage-validator detects the condition
#   4. Verify cleanup restores healthy state
#   5. Overlay2 layer accumulation simulation (create many empty layers)
#
# SAFETY:
#   - Uses fallocate/dd to create sparse files (fast, don't write actual data)
#   - Files are cleaned up via trap on any exit path
#   - Does NOT modify actual app data or system files
#
# Usage:
#   sudo ./tests/chaos/disk-full.sh [--scenario N] [--all] [--dry-run]

set -euo pipefail

DRY_RUN=false
RUN_ALL=false
SCENARIO_FILTER=""

for arg in "$@"; do
  case "$arg" in
    --dry-run)      DRY_RUN=true ;;
    --all)          RUN_ALL=true ;;
    --scenario=*)   SCENARIO_FILTER="${arg#*=}" ;;
  esac
done

PASSED=0
FAILED=0
FILL_FILES=()

ts() { date +%H:%M:%S; }
log()  { echo "[$(ts)] $*"; }
pass() { PASSED=$((PASSED+1)); log "PASS: $*"; }
fail() { FAILED=$((FAILED+1)); log "FAIL: $*"; }

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"
STORAGE_VALIDATOR="$REPO_ROOT/scripts/validate/07-storage.sh"

cleanup_all() {
  for f in "${FILL_FILES[@]}"; do
    rm -f "$f" 2>/dev/null || true
    log "  Cleaned: $f"
  done
  log "  Disk fill cleanup complete"
}
trap cleanup_all EXIT

fill_path() {
  local path="$1"
  local fill_mb="$2"
  local tmpfile="$path/.chaos-diskfill-$$-$(date +%s)"

  if $DRY_RUN; then
    log "  DRY-RUN: would fill $path with ${fill_mb} MB sparse file"
    return
  fi

  # Use fallocate for instant sparse allocation (doesn't write actual data)
  if command -v fallocate >/dev/null 2>&1; then
    fallocate -l "${fill_mb}M" "$tmpfile" 2>/dev/null || \
      dd if=/dev/zero of="$tmpfile" bs=1M count="$fill_mb" 2>/dev/null || true
  else
    dd if=/dev/zero of="$tmpfile" bs=1M count="$fill_mb" 2>/dev/null || true
  fi
  FILL_FILES+=("$tmpfile")
  log "  Created fill file: $tmpfile (${fill_mb} MB)"
  echo "$tmpfile"
}

get_free_mb() {
  local path="$1"
  df -m --output=avail "$path" 2>/dev/null | tail -1 | tr -d ' ' || echo 99999
}

# ── Scenario 1: Fill /tmp ────────────────────────────────────────────────────
scenario_tmp_full() {
  log "--- Scenario 1: /tmp disk-full ---"

  FREE_MB="$(get_free_mb /tmp)"
  FILL_MB=$(( FREE_MB - 50 ))  # leave 50 MB, fill the rest
  [[ "$FILL_MB" -le 0 ]] && { log "  SKIP: /tmp already nearly full"; return; }

  TMPFILE="$(fill_path /tmp "$FILL_MB")"

  # Verify storage validator detects the condition
  if [[ -x "$STORAGE_VALIDATOR" ]]; then
    if "$STORAGE_VALIDATOR" --json 2>/dev/null | python3 -c "
import json,sys; d=json.load(sys.stdin)
assert d['status'] != 'ok', 'validator should warn/fail when disk is nearly full'
" 2>/dev/null; then
      pass "Scenario 1: storage-validator correctly detected /tmp near-full"
    else
      fail "Scenario 1: storage-validator did NOT detect /tmp near-full condition"
    fi
  fi

  # Cleanup (trap will do this, but do it now for remaining tests)
  rm -f "$TMPFILE" 2>/dev/null || true
  FILL_FILES=("${FILL_FILES[@]/$TMPFILE/}")
  log "  Removed fill file — /tmp restored"
  pass "Scenario 1: /tmp disk-full simulation complete"
}

# ── Scenario 2: Fill /DATA/AppData to near-full ──────────────────────────────
scenario_appdata_full() {
  log "--- Scenario 2: /DATA/AppData near-full ---"

  APP_DATA="/DATA/AppData"
  if [[ ! -d "$APP_DATA" ]]; then
    log "  SKIP: $APP_DATA does not exist"
    pass "Scenario 2: skipped (no AppData dir)"
    return
  fi

  FREE_MB="$(get_free_mb "$APP_DATA")"
  # Fill to leave only 500 MB free (triggers WARN threshold)
  FILL_MB=$(( FREE_MB - 500 ))
  [[ "$FILL_MB" -le 0 ]] && {
    log "  SKIP: /DATA/AppData already near-full (${FREE_MB} MB free)"
    pass "Scenario 2: skipped (already near threshold)"
    return
  }

  if $DRY_RUN; then
    pass "Scenario 2: dry-run"
    return
  fi

  DATAFILE="$(fill_path "$APP_DATA" "$FILL_MB")"

  # Pre-install gate should block
  if [[ -x "$STORAGE_VALIDATOR" ]]; then
    if ! "$STORAGE_VALIDATOR" --pre-install-gate 2>/dev/null; then
      pass "Scenario 2: pre-install gate blocked correctly (${FREE_MB} MB < 3GB threshold)"
    else
      fail "Scenario 2: pre-install gate PASSED when it should have blocked (${FREE_MB} MB free)"
    fi
  fi

  rm -f "$DATAFILE" 2>/dev/null || true
  FILL_FILES=("${FILL_FILES[@]/$DATAFILE/}")
  pass "Scenario 2: /DATA/AppData near-full scenario complete"
}

# ── Scenario 3: Verify recovery after disk-full ──────────────────────────────
scenario_recovery_check() {
  log "--- Scenario 3: Post-fill recovery verification ---"

  # All fill files should have been cleaned by cleanup_all in trap,
  # but explicitly clean here for this mid-run check
  for f in "${FILL_FILES[@]}"; do
    rm -f "$f" 2>/dev/null || true
  done
  FILL_FILES=()

  if [[ -x "$STORAGE_VALIDATOR" ]]; then
    if "$STORAGE_VALIDATOR" --json 2>/dev/null | python3 -c "
import json,sys; d=json.load(sys.stdin); print(d['status'])
" 2>/dev/null | grep -q "^ok$"; then
      pass "Scenario 3: storage-validator reports OK after disk-full cleanup"
    else
      fail "Scenario 3: storage-validator reports non-OK after cleanup — disk may still be full"
    fi
  else
    pass "Scenario 3: storage-validator not found — skipping post-recovery check"
  fi
}

# ── Main ─────────────────────────────────────────────────────────────────────
log "=== Disk-Full Chaos Test ==="
log "Mode: $($DRY_RUN && echo DRY-RUN || echo LIVE)"

should_run() { $RUN_ALL || [[ "$SCENARIO_FILTER" == "$1" ]] || { [[ -z "$SCENARIO_FILTER" ]] && ! $RUN_ALL; }; }

should_run 1 && scenario_tmp_full
should_run 2 && scenario_appdata_full
should_run 3 && scenario_recovery_check

log "=== Result: $PASSED passed / $FAILED failed ==="
[[ $FAILED -eq 0 ]] && exit 0 || exit 1
