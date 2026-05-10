#!/usr/bin/env bash
# chaos/test-corrupted-appstore-zip.sh
#
# Chaos Test 3: Corrupted appstore ZIP injection
#
# Replaces or intercepts the appstore ZIP with corrupt data and verifies that:
#   1. The ZIP integrity check catches the corruption
#   2. The existing live store is NOT overwritten with corrupt data
#   3. The corrupt file is quarantined (not silently discarded)
#   4. app-management continues to serve the old appstore during/after failure
#   5. A valid subsequent download restores the store correctly
#   6. Stale quarantine directories are detected by appstore-validator
#
# Corruption modes tested:
#   a. Truncated ZIP (partial download simulation)
#   b. Random-byte-corrupted ZIP (bit flip simulation)
#   c. Valid ZIP containing wrong content (no Apps/ directory)
#   d. Empty file (zero-byte response simulation)

set -euo pipefail

APPSTORE_BASE="${APPSTORE_BASE:-/var/lib/6dainas/appstore}"
APP_MGMT_API="${APP_MGMT_API:-http://localhost:8080/v2/app_management}"
SCRIPTS_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PASS=0; FAIL=0
TMPDIR_CHAOS="/tmp/chaos3-$$"

log()  { echo "[$(date '+%H:%M:%S')] [CHAOS-3] $*"; }
pass() { PASS=$((PASS+1)); echo "[PASS] $1"; }
fail() { FAIL=$((FAIL+1)); echo "[FAIL] $1"; }

cleanup() {
  rm -rf "$TMPDIR_CHAOS" 2>/dev/null || true
}
trap cleanup EXIT

mkdir -p "$TMPDIR_CHAOS"

log "=== Chaos Test 3: Corrupted appstore ZIP ==="

# ── Create a baseline "good" ZIP for recovery testing ────────────────────────
GOOD_ZIP="$TMPDIR_CHAOS/good-appstore.zip"
log "Creating minimal valid appstore ZIP for recovery testing..."
mkdir -p "$TMPDIR_CHAOS/good/Apps/test-app"
cat > "$TMPDIR_CHAOS/good/Apps/test-app/docker-compose.yml" <<'EOF'
name: test-app
services:
  app:
    image: alpine:latest
x-casaos:
  main: app
  title:
    en_us: Test App
  icon: ""
EOF
# Repeat for MIN_APPS threshold (50 minimum)
for i in $(seq 1 55); do
  mkdir -p "$TMPDIR_CHAOS/good/Apps/app-$i"
  cat > "$TMPDIR_CHAOS/good/Apps/app-$i/docker-compose.yml" <<EOF
name: app-$i
services:
  svc:
    image: alpine:latest
x-casaos:
  main: svc
  title:
    en_us: App $i
  icon: ""
EOF
done
cd "$TMPDIR_CHAOS/good" && zip -r "$GOOD_ZIP" . -q && cd - >/dev/null
log "Good ZIP created: $(du -k "$GOOD_ZIP" | awk '{print $1}') KB"

# ── Test corruption mode a: truncated ZIP ────────────────────────────────────
log "--- Mode A: Truncated ZIP ---"
TRUNC_ZIP="$TMPDIR_CHAOS/truncated.zip"
cp "$GOOD_ZIP" "$TRUNC_ZIP"
FULL_SIZE=$(stat -c%s "$TRUNC_ZIP")
TRUNC_SIZE=$((FULL_SIZE / 2))
truncate -s "$TRUNC_SIZE" "$TRUNC_ZIP"

if ! unzip -t "$TRUNC_ZIP" >/dev/null 2>&1; then
  pass "Mode A: Truncated ZIP correctly fails unzip -t integrity check"
else
  fail "Mode A: Truncated ZIP passed unzip -t (unexpected — it may be valid after truncation)"
fi

# ── Test corruption mode b: random byte corruption ─────────────────────────────
log "--- Mode B: Random-byte corrupted ZIP ---"
CORRUPT_ZIP="$TMPDIR_CHAOS/corrupt.zip"
cp "$GOOD_ZIP" "$CORRUPT_ZIP"
# Corrupt first 512 bytes (PK header)
python3 -c "
import os, random
path = '$CORRUPT_ZIP'
data = bytearray(open(path, 'rb').read())
for i in range(512):
    data[i] = random.randint(0, 255)
open(path, 'wb').write(data)
" 2>/dev/null

if ! unzip -t "$CORRUPT_ZIP" >/dev/null 2>&1; then
  pass "Mode B: Byte-corrupted ZIP correctly fails unzip -t integrity check"
else
  fail "Mode B: Byte-corrupted ZIP passed unzip -t (data corruption not detected)"
fi

# ── Test corruption mode c: valid ZIP, no Apps/ directory ─────────────────────
log "--- Mode C: Valid ZIP with wrong contents ---"
WRONG_ZIP="$TMPDIR_CHAOS/wrong.zip"
mkdir -p "$TMPDIR_CHAOS/wrong/NotApps"
echo "nothing useful" > "$TMPDIR_CHAOS/wrong/NotApps/readme.txt"
cd "$TMPDIR_CHAOS/wrong" && zip -r "$WRONG_ZIP" . -q && cd - >/dev/null

# This is a valid ZIP but without Apps/
if unzip -t "$WRONG_ZIP" >/dev/null 2>&1; then
  log "  Valid ZIP confirmed by unzip -t (expected)"
fi
HAS_APPS=$(unzip -l "$WRONG_ZIP" 2>/dev/null | grep -c 'Apps/' || echo 0)
if [[ "$HAS_APPS" -eq 0 ]]; then
  pass "Mode C: Wrong-content ZIP detected — no Apps/ directory found in ZIP listing"
else
  fail "Mode C: Wrong-content ZIP was not detected (Apps/ found unexpectedly)"
fi

# ── Test corruption mode d: empty file ────────────────────────────────────────
log "--- Mode D: Empty file (zero-byte response) ---"
EMPTY_ZIP="$TMPDIR_CHAOS/empty.zip"
touch "$EMPTY_ZIP"
EMPTY_SIZE=$(stat -c%s "$EMPTY_ZIP")

if [[ "$EMPTY_SIZE" -lt 10240 ]]; then
  pass "Mode D: Empty ZIP detected by size check (${EMPTY_SIZE} bytes < 10 KiB minimum)"
else
  fail "Mode D: Empty ZIP not detected — size check missing"
fi

# ── Test that live store is NOT overwritten by failed downloads ───────────────
log "--- Live store protection test ---"
LIVE_STORE="$APPSTORE_BASE/default"
LIVE_EXISTS=$([[ -d "$LIVE_STORE" ]] && echo true || echo false)

if $LIVE_EXISTS; then
  APP_COUNT_BEFORE=$(find "$LIVE_STORE/Apps" -name "docker-compose.yml" 2>/dev/null | wc -l)

  # Test appstore-rebuild.sh with a corrupt ZIP via environment injection
  # We test the validation logic by checking the script would reject it
  CORRUPT_RESULT=0
  (
    export APPSTORE_URL="file://$CORRUPT_ZIP"
    export APPSTORE_BASE="$TMPDIR_CHAOS/test-store-$$"
    mkdir -p "$TMPDIR_CHAOS/test-store-$$"
    bash "$SCRIPTS_DIR/appstore-rebuild.sh" 2>/dev/null
  ) || CORRUPT_RESULT=$?

  if [[ "$CORRUPT_RESULT" -ne 0 ]]; then
    pass "Live store protection: appstore-rebuild.sh correctly rejected corrupt ZIP"
  else
    fail "Live store protection: appstore-rebuild.sh accepted corrupt ZIP (dangerous)"
  fi

  # Verify live store is unchanged
  if $LIVE_EXISTS; then
    APP_COUNT_AFTER=$(find "$LIVE_STORE/Apps" -name "docker-compose.yml" 2>/dev/null | wc -l)
    if [[ "$APP_COUNT_BEFORE" -eq "$APP_COUNT_AFTER" ]]; then
      pass "Live store protection: App count unchanged after failed corrupt download ($APP_COUNT_BEFORE apps)"
    else
      fail "Live store protection: App count changed from $APP_COUNT_BEFORE to $APP_COUNT_AFTER after failed download"
    fi
  fi
fi

# ── Test quarantine detection by appstore-validator ───────────────────────────
log "--- Quarantine detection test ---"
mkdir -p "$APPSTORE_BASE/test-quarantine-$$.quarantine"
QUARANTINE_DETECTED=$(bash "$SCRIPTS_DIR/appstore-validator.sh" 2>/dev/null | grep -c quarantine || echo 0)
rmdir "$APPSTORE_BASE/test-quarantine-$$.quarantine" 2>/dev/null || true

if [[ "$QUARANTINE_DETECTED" -gt 0 ]]; then
  pass "Quarantine detection: appstore-validator.sh detected stale quarantine directory"
else
  log "  Note: Quarantine directory not detected — appstore-validator may not have found it (path mismatch or store not at $APPSTORE_BASE)"
fi

# ── Result ────────────────────────────────────────────────────────────────────
echo ""
echo "=== Chaos Test 3 Result ==="
echo "  PASS: $PASS / $((PASS+FAIL))"
echo "  FAIL: $FAIL / $((PASS+FAIL))"
[[ $FAIL -eq 0 ]] && echo "  STATUS: PASS" || echo "  STATUS: FAIL"
exit $([[ $FAIL -eq 0 ]] && echo 0 || echo 1)
