#!/usr/bin/env bash
# scripts/overlay2-validator.sh — overlay2 storage driver deep health validator
#
# Checks:
#   1.  Docker is using overlay2 storage driver
#   2.  Backing filesystem supports d_type (ftype=1 on XFS, ext4 always ok)
#   3.  Docker root dir mount is not on tmpfs or ramfs (not persistent)
#   4.  Free disk space on overlay2 partition >= 2 GiB
#   5.  Free inodes >= 50 000
#   6.  No stale overlay2 layer directories (merged/ present without a container)
#   7.  overlay2 directory count reasonable (warn if > 2000 layers)
#   8.  No zero-byte layer diff directories (sign of failed extraction)
#   9.  kernel module overlay is loaded
#  10.  /proc/filesystems confirms overlay support
#  11.  No dangling image layers (docker system df vs actual directory count discrepancy)
#  12.  Stale 'removing' container directories (container gone but overlay dir remains)
#
# Exit: 0=ok  1=critical  2=warning

set -euo pipefail

JSON=false
[[ "${1:-}" == "--json" ]] && JSON=true

CRIT=0; WARN=0
declare -a FAILS=() WARNS=()
fail() { CRIT=$((CRIT+1)); FAILS+=("$1"); }
warn() { WARN=$((WARN+1)); WARNS+=("$1"); }

MIN_FREE_MIB=2048
MIN_FREE_INODES=50000
LAYER_COUNT_WARN=2000

# ── Pre-flight: Docker daemon ─────────────────────────────────────────────────
if ! docker info >/dev/null 2>&1; then
  fail "Docker daemon not responding — cannot validate overlay2"
  if $JSON; then
    printf '{"check":"overlay2-validator","status":"critical","critical":1,"warnings":0,"summary":"Docker daemon not responding"}\n'
  else
    echo "CRITICAL: Docker daemon not responding"
  fi
  exit 1
fi

# ── 1. Storage driver ─────────────────────────────────────────────────────────
DRIVER=$(docker info --format '{{.Driver}}' 2>/dev/null || echo "unknown")
if [[ "$DRIVER" != "overlay2" ]]; then
  fail "Docker is using '$DRIVER' storage driver, not overlay2 — overlay2 checks skipped"
  if $JSON; then
    printf '{"check":"overlay2-validator","status":"critical","critical":1,"warnings":0,"driver":"%s","summary":"Not using overlay2"}\n' "$DRIVER"
  else
    echo "CRITICAL: Docker storage driver is '$DRIVER', not overlay2"
  fi
  exit 1
fi

DOCKER_ROOT=$(docker info --format '{{.DockerRootDir}}' 2>/dev/null || echo "/var/lib/docker")
OVERLAY_PATH="$DOCKER_ROOT/overlay2"

# ── 9. Kernel overlay module ──────────────────────────────────────────────────
if ! lsmod 2>/dev/null | grep -q '^overlay'; then
  warn "kernel module 'overlay' not listed in lsmod — may be built-in (check /proc/filesystems)"
fi

# ── 10. /proc/filesystems ─────────────────────────────────────────────────────
if ! grep -q '\boverlay\b' /proc/filesystems 2>/dev/null; then
  fail "overlay filesystem not listed in /proc/filesystems — kernel does not support overlayfs"
fi

# ── 2. d_type / ftype check ───────────────────────────────────────────────────
FS_TYPE=$(df -T "$DOCKER_ROOT" 2>/dev/null | tail -1 | awk '{print $2}')
FTYPE_OK=true

case "$FS_TYPE" in
  xfs)
    if command -v xfs_info >/dev/null 2>&1; then
      FTYPE=$(xfs_info "$DOCKER_ROOT" 2>/dev/null | grep -o 'ftype=[0-9]' | head -1 | cut -d= -f2 || echo "1")
      if [[ "${FTYPE:-1}" == "0" ]]; then
        fail "XFS at $DOCKER_ROOT has ftype=0 — overlay2 REQUIRES ftype=1. Reformat with: mkfs.xfs -n ftype=1"
        FTYPE_OK=false
      fi
    else
      warn "xfs_info not available — cannot verify ftype on XFS filesystem"
    fi
    ;;
  ext4|btrfs|zfs)
    : # These always support d_type
    ;;
  tmpfs|ramfs)
    fail "Docker root $DOCKER_ROOT is on $FS_TYPE — not persistent, all data lost on reboot"
    ;;
  *)
    warn "Unknown filesystem type '$FS_TYPE' for $DOCKER_ROOT — d_type support unverified"
    ;;
esac

# ── 3. Not on tmpfs/ramfs (belt-and-suspenders via /proc/mounts) ──────────────
if grep -qE '\s(tmpfs|ramfs)\s' /proc/mounts 2>/dev/null; then
  MOUNT_LINE=$(grep " $DOCKER_ROOT " /proc/mounts 2>/dev/null | tail -1 || true)
  if echo "$MOUNT_LINE" | grep -qE '\s(tmpfs|ramfs)\s'; then
    fail "Docker root $DOCKER_ROOT is mounted as tmpfs/ramfs — data will not survive reboot"
  fi
fi

# ── 4. Free disk space ────────────────────────────────────────────────────────
FREE_MIB=$(df -m "$DOCKER_ROOT" 2>/dev/null | tail -1 | awk '{print $4}' || echo 99999)
USED_PCT=$(df "$DOCKER_ROOT" 2>/dev/null | tail -1 | awk '{gsub(/%/,""); print $5}' || echo 0)

if [[ "${FREE_MIB:-0}" -lt "$MIN_FREE_MIB" ]]; then
  fail "Only ${FREE_MIB} MiB free on overlay2 partition (minimum ${MIN_FREE_MIB} MiB) — pulls will fail with ENOSPC"
elif [[ "${USED_PCT:-0}" -ge 95 ]]; then
  fail "Overlay2 partition is ${USED_PCT}% full — ENOSPC imminent. Run: docker system prune -a"
elif [[ "${USED_PCT:-0}" -ge 85 ]]; then
  warn "Overlay2 partition is ${USED_PCT}% full — consider pruning unused images"
fi

# ── 5. Free inodes ────────────────────────────────────────────────────────────
FREE_INODES=$(stat -f --format="%f" "$DOCKER_ROOT" 2>/dev/null || echo 999999)
TOTAL_INODES=$(stat -f --format="%c" "$DOCKER_ROOT" 2>/dev/null || echo 999999)

if [[ "${FREE_INODES:-999999}" -lt 10000 ]]; then
  fail "Only ${FREE_INODES} inodes free on overlay2 partition — layer writes WILL fail"
elif [[ "${FREE_INODES:-999999}" -lt "$MIN_FREE_INODES" ]]; then
  warn "Low inode count: ${FREE_INODES} free / ${TOTAL_INODES} total on overlay2 partition"
fi

# ── 6 & 7. Layer directory analysis ───────────────────────────────────────────
LAYER_COUNT=0
STALE_MERGED_COUNT=0
ZERO_DIFF_COUNT=0

if [[ -d "$OVERLAY_PATH" ]]; then
  LAYER_COUNT=$(find "$OVERLAY_PATH" -maxdepth 1 -type d 2>/dev/null | wc -l)
  # Subtract 1 for the overlay2 directory itself
  LAYER_COUNT=$((LAYER_COUNT - 1))

  if [[ "$LAYER_COUNT" -gt "$LAYER_COUNT_WARN" ]]; then
    warn "$LAYER_COUNT overlay2 layer directories found — consider running: docker system prune to reclaim space"
  fi

  # 6. Stale merged/ directories (container is gone but merged dir remains)
  # A merged/ dir present without an active container using it is a sign of incomplete cleanup
  STALE_MERGED_COUNT=0
  while IFS= read -r merged_dir; do
    layer_id=$(basename "$(dirname "$merged_dir")")
    # Check if any container uses this layer as its RW layer
    if ! docker inspect $(docker ps -aq 2>/dev/null) --format '{{.GraphDriver.Data.MergedDir}}' 2>/dev/null | grep -q "$layer_id"; then
      STALE_MERGED_COUNT=$((STALE_MERGED_COUNT+1))
    fi
  done < <(find "$OVERLAY_PATH" -maxdepth 2 -type d -name "merged" 2>/dev/null | head -50)

  if [[ "$STALE_MERGED_COUNT" -gt 5 ]]; then
    warn "$STALE_MERGED_COUNT stale overlay2 merged/ directories found — possible leaked RW layers from failed containers"
  fi

  # 8. Zero-byte diff directories (sign of failed image extraction)
  while IFS= read -r diff_dir; do
    # Count files in diff — if zero files and zero dirs (empty), it may be corrupt
    item_count=$(find "$diff_dir" -maxdepth 0 -empty 2>/dev/null | wc -l)
    if [[ "$item_count" -gt 0 ]]; then
      ZERO_DIFF_COUNT=$((ZERO_DIFF_COUNT+1))
    fi
  done < <(find "$OVERLAY_PATH" -maxdepth 2 -type d -name "diff" 2>/dev/null | head -200)

  if [[ "$ZERO_DIFF_COUNT" -gt 0 ]]; then
    warn "$ZERO_DIFF_COUNT empty overlay2/diff directories found — may indicate interrupted image pulls. Run: docker system prune"
  fi
fi

# ── 11. Layer count vs docker system df discrepancy ──────────────────────────
if $DOCKER_OK 2>/dev/null || docker info >/dev/null 2>&1; then
  IMAGE_LAYER_COUNT=$(docker system df -v 2>/dev/null | grep -c '^sha256:' || echo 0)
  if [[ "$LAYER_COUNT" -gt 0 && "$IMAGE_LAYER_COUNT" -gt 0 ]]; then
    # A huge discrepancy (overlay dirs >> image layers) suggests leaked layers
    RATIO=0
    if [[ "$IMAGE_LAYER_COUNT" -gt 0 ]]; then
      RATIO=$((LAYER_COUNT / IMAGE_LAYER_COUNT))
    fi
    if [[ "$RATIO" -gt 20 ]]; then
      warn "overlay2 directory count ($LAYER_COUNT) is ${RATIO}x image layer count ($IMAGE_LAYER_COUNT) — leaked layers probable, run: docker system prune -a"
    fi
  fi
fi

# ── 12. Stale container overlay dirs ─────────────────────────────────────────
# Container writable layers live at OVERLAY_PATH/<hash>-init and OVERLAY_PATH/<hash> (rw layer)
# If a container was force-removed but overlay not cleaned up, these are orphaned.
# We detect: directories with a 'merged' subdir where the parent hash matches no live container.
RUNNING_HASHES=""
if docker ps -aq >/dev/null 2>&1; then
  RUNNING_HASHES=$(docker inspect $(docker ps -aq 2>/dev/null || true) \
    --format '{{.GraphDriver.Data.MergedDir}}' 2>/dev/null | \
    grep -oE '[a-f0-9]{64}' | sort -u || true)
fi

ORPHAN_RW=0
while IFS= read -r rw_dir; do
  dir_hash=$(basename "$rw_dir")
  if [[ -n "$RUNNING_HASHES" ]] && ! echo "$RUNNING_HASHES" | grep -q "$dir_hash"; then
    ORPHAN_RW=$((ORPHAN_RW+1))
  fi
done < <(find "$OVERLAY_PATH" -maxdepth 2 -name "merged" -type d 2>/dev/null | xargs -I{} dirname {} 2>/dev/null | head -100)

if [[ "$ORPHAN_RW" -gt 5 ]]; then
  warn "$ORPHAN_RW possible orphaned overlay2 RW layers (container gone but dirs remain) — run: docker system prune"
fi

# ── Output ────────────────────────────────────────────────────────────────────
STATUS="ok"; EXIT=0
[[ $WARN -gt 0 ]] && STATUS="warn"     && EXIT=2
[[ $CRIT -gt 0 ]] && STATUS="critical" && EXIT=1

SUMMARY="overlay2 ok: ${LAYER_COUNT} layers, ${FREE_MIB}MiB free, ${FREE_INODES} inodes free"
[[ ${#FAILS[@]} -gt 0 ]] && SUMMARY="${FAILS[0]}"

if $JSON; then
  printf '{"check":"overlay2-validator","status":"%s","critical":%d,"warnings":%d,"driver":"%s","fs_type":"%s","layers":%d,"free_mib":%s,"used_pct":%s,"free_inodes":%s,"summary":"%s"}\n' \
    "$STATUS" "$CRIT" "$WARN" "$DRIVER" "${FS_TYPE:-unknown}" "$LAYER_COUNT" \
    "${FREE_MIB:-0}" "${USED_PCT:-0}" "${FREE_INODES:-0}" \
    "${SUMMARY//\"/\'}"
else
  if [[ $EXIT -eq 0 ]]; then
    echo "overlay2-validator: OK — ${LAYER_COUNT} layers, ${FREE_MIB}MiB free, ${FREE_INODES} inodes free (fs: ${FS_TYPE:-?})"
  else
    [[ ${#FAILS[@]} -gt 0 ]] && printf 'CRITICAL: %s\n' "${FAILS[@]}"
    [[ ${#WARNS[@]} -gt 0 ]] && printf 'WARNING:  %s\n' "${WARNS[@]}"
  fi
fi

exit "$EXIT"
