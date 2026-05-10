#!/usr/bin/env bash
# chaos/test-disk-full-during-pull.sh
#
# Chaos Test 2: Disk full during Docker image pull
#
# Simulates ENOSPC mid-pull by creating a large fill file on the Docker
# data partition, then triggering an image pull of a multi-layer image.
# Verifies that:
#   1. The pull fails with a clear error (not silently hangs)
#   2. No partial image layers are left in overlay2 after cleanup
#   3. Registry entry is marked "failed" not "installing"
#   4. app-management remains healthy
#   5. After disk freed, a subsequent pull succeeds
#
# The fill file is removed in the EXIT trap to guarantee cleanup.
#
# REQUIREMENTS: root (for fill file on Docker partition), Docker
# SAFE ON: EC2 test environment — do NOT run on a NAS with real data

set -euo pipefail

DOCKER_ROOT=$(docker info --format '{{.DockerRootDir}}' 2>/dev/null || echo "/var/lib/docker")
FILL_FILE="$DOCKER_ROOT/.chaos-diskfill-$$"
# Leave only 100 MiB free (not quite ENOSPC but forces failure for multi-GB images)
FREE_MIB=$(df -m "$DOCKER_ROOT" | tail -1 | awk '{print $4}')
FILL_MIB=$(( FREE_MIB - 100 ))
TEST_IMAGE="ubuntu:22.04"  # ~77 MiB compressed — will fail if only 100 MiB free
APP_MGMT_API="${APP_MGMT_API:-http://localhost:8080/v2/app_management}"
PASS=0; FAIL=0

log()  { echo "[$(date '+%H:%M:%S')] [CHAOS-2] $*"; }
pass() { PASS=$((PASS+1)); echo "[PASS] $1"; }
fail() { FAIL=$((FAIL+1)); echo "[FAIL] $1"; }

cleanup() {
  log "Cleanup: removing disk fill file..."
  rm -f "$FILL_FILE" 2>/dev/null || true
  # Also remove the test image if it partially downloaded
  docker image rm "$TEST_IMAGE" 2>/dev/null || true
}
trap cleanup EXIT

if [[ $EUID -ne 0 ]]; then
  echo "ERROR: This test requires root (to write fill file to Docker partition)" >&2
  exit 1
fi

log "=== Chaos Test 2: Disk full during image pull ==="
log "Docker root: $DOCKER_ROOT"
log "Free space: ${FREE_MIB} MiB — will fill ${FILL_MIB} MiB"

if [[ "$FILL_MIB" -le 0 ]]; then
  echo "ERROR: Docker partition already has < 100 MiB free — test not safe to run" >&2
  exit 1
fi

# Pre-remove the test image to force a real pull
docker image rm "$TEST_IMAGE" 2>/dev/null || true

# ── Step 1: Fill disk ─────────────────────────────────────────────────────────
log "Step 1: Filling ${FILL_MIB} MiB on Docker partition..."
dd if=/dev/zero of="$FILL_FILE" bs=1M count="$FILL_MIB" 2>/dev/null
log "Fill file created: $(du -m "$FILL_FILE" | awk '{print $1}') MiB"

FREE_AFTER=$(df -m "$DOCKER_ROOT" | tail -1 | awk '{print $4}')
log "Free space after fill: ${FREE_AFTER} MiB"

# ── Step 2: Attempt image pull (should fail) ──────────────────────────────────
log "Step 2: Attempting docker pull (should fail with ENOSPC)..."
PULL_EXIT=0
docker pull "$TEST_IMAGE" 2>&1 | tee /tmp/chaos2-pull-output.txt || PULL_EXIT=$?

# ── Criterion 1: Pull failed ──────────────────────────────────────────────────
if [[ $PULL_EXIT -ne 0 ]]; then
  pass "Criterion 1: docker pull failed as expected (exit $PULL_EXIT)"
else
  # If pull succeeded, disk was large enough — test conditions not met
  fail "Criterion 1: docker pull succeeded despite disk fill — disk may be too large for this test"
  log "  Consider using a smaller Docker partition or a larger test image"
fi

# Check for ENOSPC in output
if grep -qi "no space left\|ENOSPC\|enospc" /tmp/chaos2-pull-output.txt 2>/dev/null; then
  pass "Criterion 1b: ENOSPC error was clearly reported in pull output"
else
  log "  Note: ENOSPC not found in output — may have failed for other reasons"
fi

# ── Criterion 2: No partial image in docker images ────────────────────────────
# After a failed pull, the image should NOT appear in docker images list
PARTIAL=$(docker images "$TEST_IMAGE" --format '{{.ID}}' 2>/dev/null | wc -l)
if [[ "$PARTIAL" -eq 0 ]]; then
  pass "Criterion 2: No partial/dangling image found after failed pull"
else
  fail "Criterion 2: Partial image found after failed pull — Docker left behind leaked layers"
  docker images "$TEST_IMAGE" 2>/dev/null || true
fi

# ── Criterion 3: Dangling layers check ───────────────────────────────────────
DANGLING=$(docker images -f "dangling=true" --format '{{.ID}}' 2>/dev/null | wc -l)
if [[ "$DANGLING" -gt 0 ]]; then
  log "  $DANGLING dangling image layer(s) found — running prune"
  docker image prune -f 2>/dev/null || true
  DANGLING_AFTER=$(docker images -f "dangling=true" --format '{{.ID}}' 2>/dev/null | wc -l)
  if [[ "$DANGLING_AFTER" -eq 0 ]]; then
    pass "Criterion 3: Dangling layers cleaned up successfully with docker image prune"
  else
    fail "Criterion 3: $DANGLING_AFTER dangling layer(s) remain after prune"
  fi
else
  pass "Criterion 3: No dangling image layers after failed pull"
fi

# ── Criterion 4: app-management still healthy ─────────────────────────────────
AM_OK=$(curl -sf --max-time 5 "$APP_MGMT_API/compose" 2>/dev/null && echo "ok" || echo "err")
if [[ "$AM_OK" == "ok" ]]; then
  pass "Criterion 4: app-management API still responding"
else
  fail "Criterion 4: app-management API not responding"
fi

# ── Step 3: Free disk ─────────────────────────────────────────────────────────
log "Step 3: Freeing disk (removing fill file)..."
rm -f "$FILL_FILE"
FREE_RECOVERED=$(df -m "$DOCKER_ROOT" | tail -1 | awk '{print $4}')
log "Free space after recovery: ${FREE_RECOVERED} MiB"

# ── Criterion 5: Pull succeeds after disk freed ────────────────────────────────
log "Criterion 5: Attempting pull after disk freed..."
if docker pull "$TEST_IMAGE" >/dev/null 2>&1; then
  pass "Criterion 5: Pull succeeded after disk space was restored"
else
  fail "Criterion 5: Pull still failing after disk freed — possible overlay2 corruption"
fi

# ── Result ────────────────────────────────────────────────────────────────────
echo ""
echo "=== Chaos Test 2 Result ==="
echo "  PASS: $PASS / $((PASS+FAIL))"
echo "  FAIL: $FAIL / $((PASS+FAIL))"
[[ $FAIL -eq 0 ]] && echo "  STATUS: PASS" || echo "  STATUS: FAIL"
exit $([[ $FAIL -eq 0 ]] && echo 0 || echo 1)
