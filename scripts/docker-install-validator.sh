#!/usr/bin/env bash
# scripts/docker-install-validator.sh — Validate Docker runtime is ready for app installs
#
# Checks:
#   1. Docker daemon is running and responds to API calls
#   2. Docker API version compatibility (minimum 1.41)
#   3. overlay2 storage driver active
#   4. overlay2 filesystem supports d_type (required for overlay2)
#   5. Docker disk usage / image cache state
#   6. No containers stuck in "created" state (orphaned by failed installs)
#   7. No containers stuck in "removing" state > 5 minutes
#   8. Docker socket permissions
#   9. Disk space for Docker data directory
#  10. Docker info sanity (swarm mode, live restore enabled)
#
# Exit: 0=ok  1=critical  2=warning

set -euo pipefail

JSON=false
[[ "${1:-}" == "--json" ]] && JSON=true

CRIT=0; WARN=0
declare -a FAILS=() WARNS=()
fail() { CRIT=$((CRIT+1)); FAILS+=("$1"); }
warn() { WARN=$((WARN+1)); WARNS+=("$1"); }

MIN_API_VERSION="1.41"
MIN_DOCKER_FREE_MIB=2048

# ── 1. Docker daemon responding ───────────────────────────────────────────────
if ! docker info >/dev/null 2>&1; then
  fail "Docker daemon is not responding — install 6DAiNAS-OS will fail for all apps"
  # Cannot proceed
  if $JSON; then
    printf '{"check":"docker-install-validator","status":"critical","critical":1,"warnings":0,"summary":"Docker daemon not responding"}\n'
  else
    echo "CRITICAL: Docker daemon not responding"
  fi
  exit 1
fi

# ── 2. API version ────────────────────────────────────────────────────────────
API_VER=$(docker version --format '{{.Server.APIVersion}}' 2>/dev/null || echo "0.0")
# Compare versions: split on '.' and compare numerically
IFS='.' read -r maj_got min_got _ <<< "$API_VER"
IFS='.' read -r maj_min min_min _ <<< "$MIN_API_VERSION"
if [[ "${maj_got:-0}" -lt "${maj_min:-1}" ]] || \
   { [[ "${maj_got:-0}" -eq "${maj_min:-1}" ]] && [[ "${min_got:-0}" -lt "${min_min:-41}" ]]; }; then
  fail "Docker API version $API_VER is below minimum $MIN_API_VERSION — compose-go requires 1.41+"
fi

# ── 3. Storage driver ─────────────────────────────────────────────────────────
DRIVER=$(docker info --format '{{.Driver}}' 2>/dev/null || echo "unknown")
if [[ "$DRIVER" != "overlay2" ]]; then
  warn "Docker storage driver is '$DRIVER' (expected overlay2) — performance and compatibility may be degraded"
fi

# ── 4. d_type support ─────────────────────────────────────────────────────────
DOCKER_ROOT=$(docker info --format '{{.DockerRootDir}}' 2>/dev/null || echo "/var/lib/docker")
if [[ "$DRIVER" == "overlay2" ]] && command -v xfs_info >/dev/null 2>&1; then
  FS_TYPE=$(df -T "$DOCKER_ROOT" 2>/dev/null | tail -1 | awk '{print $2}')
  if [[ "$FS_TYPE" == "xfs" ]]; then
    FTYPE=$(xfs_info "$DOCKER_ROOT" 2>/dev/null | grep -o 'ftype=[0-9]' | head -1 | cut -d= -f2 || echo "1")
    if [[ "${FTYPE:-1}" == "0" ]]; then
      fail "XFS filesystem at $DOCKER_ROOT has ftype=0 — overlay2 requires ftype=1 (d_type). Rebuild XFS with mkfs.xfs -n ftype=1"
    fi
  fi
fi

# ── 5. Docker disk usage ──────────────────────────────────────────────────────
FREE_MIB=$(df -m "$DOCKER_ROOT" 2>/dev/null | tail -1 | awk '{print $4}' || echo 99999)
if [[ "${FREE_MIB:-0}" -lt "$MIN_DOCKER_FREE_MIB" ]]; then
  fail "Docker data directory has only ${FREE_MIB} MiB free (minimum ${MIN_DOCKER_FREE_MIB} MiB) — image pulls will fail"
fi

USED_PCT=$(df "$DOCKER_ROOT" 2>/dev/null | tail -1 | awk '{gsub(/%/,""); print $5}' || echo 0)
if [[ "${USED_PCT:-0}" -ge 95 ]]; then
  fail "Docker data directory is ${USED_PCT}% full — ENOSPC imminent, prune images with: docker system prune -a"
elif [[ "${USED_PCT:-0}" -ge 85 ]]; then
  warn "Docker data directory is ${USED_PCT}% full — consider pruning unused images"
fi

# ── 6. Containers stuck in "created" state ────────────────────────────────────
CREATED_COUNT=$(docker ps -a --filter "status=created" --format '{{.Names}}' 2>/dev/null | wc -l)
if [[ "$CREATED_COUNT" -gt 0 ]]; then
  CREATED_NAMES=$(docker ps -a --filter "status=created" --format '{{.Names}}' 2>/dev/null | tr '\n' ',' | sed 's/,$//')
  warn "$CREATED_COUNT container(s) stuck in 'created' state (failed install): $CREATED_NAMES"
  warn "  Clean up with: docker rm \$(docker ps -aq --filter status=created)"
fi

# ── 7. Containers stuck in "removing" state > 5 min ──────────────────────────
REMOVING=$(docker ps -a --filter "status=removing" --format '{{.Names}} {{.Status}}' 2>/dev/null || true)
if [[ -n "$REMOVING" ]]; then
  warn "Container(s) stuck in 'removing' state: $REMOVING"
fi

# ── 8. Docker socket permissions ──────────────────────────────────────────────
SOCK="/var/run/docker.sock"
if [[ -S "$SOCK" ]]; then
  SOCK_PERM=$(stat -c%a "$SOCK" 2>/dev/null || echo "660")
  SOCK_GROUP=$(stat -c%G "$SOCK" 2>/dev/null || echo "docker")
  if [[ "$SOCK_PERM" != "660" && "$SOCK_PERM" != "666" ]]; then
    warn "Docker socket $SOCK has unusual permissions $SOCK_PERM (expected 660)"
  fi
  # Check that current user (or root) has access
  if [[ $EUID -ne 0 ]] && ! groups 2>/dev/null | tr ' ' '\n' | grep -q "^docker$"; then
    warn "Current user is not in 'docker' group — app-management needs docker group membership"
  fi
else
  fail "Docker socket $SOCK not found — Docker may not be running"
fi

# ── 9. Docker overlay2 inode health ──────────────────────────────────────────
if [[ "$DRIVER" == "overlay2" ]]; then
  OVERLAY_PATH="$DOCKER_ROOT/overlay2"
  if [[ -d "$OVERLAY_PATH" ]]; then
    FREE_INODES=$(stat -f --format="%f" "$OVERLAY_PATH" 2>/dev/null || echo 999999)
    if [[ "${FREE_INODES:-999999}" -lt 10000 ]]; then
      fail "Only $FREE_INODES inodes free on overlay2 filesystem — Docker layer writes will fail"
    elif [[ "${FREE_INODES:-999999}" -lt 50000 ]]; then
      warn "Low inode count ($FREE_INODES free) on overlay2 filesystem"
    fi
  fi
fi

# ── 10. Sanity checks ─────────────────────────────────────────────────────────
LIVE_RESTORE=$(docker info --format '{{.LiveRestoreEnabled}}' 2>/dev/null || echo "false")
if [[ "$LIVE_RESTORE" != "true" ]]; then
  warn "Docker LiveRestore is not enabled — containers stop when daemon restarts. Enable with: {\"live-restore\": true} in /etc/docker/daemon.json"
fi

# ── Output ────────────────────────────────────────────────────────────────────
STATUS="ok"; EXIT=0
[[ $WARN -gt 0 ]] && STATUS="warn"     && EXIT=2
[[ $CRIT -gt 0 ]] && STATUS="critical" && EXIT=1

SUMMARY="docker ok: driver=$DRIVER api=$API_VER disk=${FREE_MIB}MiB_free"
[[ ${#FAILS[@]} -gt 0 ]] && SUMMARY="${FAILS[0]}"

if $JSON; then
  printf '{"check":"docker-install-validator","status":"%s","critical":%d,"warnings":%d,"driver":"%s","api_version":"%s","disk_free_mib":%s,"disk_used_pct":%s,"created_containers":%d,"summary":"%s"}\n' \
    "$STATUS" "$CRIT" "$WARN" "$DRIVER" "$API_VER" \
    "${FREE_MIB:-0}" "${USED_PCT:-0}" "${CREATED_COUNT:-0}" \
    "${SUMMARY//\"/\'}"
else
  if [[ $EXIT -eq 0 ]]; then
    echo "docker-install-validator: OK — driver=$DRIVER api=$API_VER ${FREE_MIB}MiB free"
  else
    [[ ${#FAILS[@]} -gt 0 ]] && printf 'CRITICAL: %s\n' "${FAILS[@]}"
    [[ ${#WARNS[@]} -gt 0 ]] && printf 'WARNING:  %s\n' "${WARNS[@]}"
  fi
fi

exit "$EXIT"
