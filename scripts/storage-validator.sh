#!/usr/bin/env bash
# storage-validator.sh — 6DAiNAS-OS Storage Health Validator
#
# Checks critical filesystem paths for disk and inode availability:
#   1. System root (/)
#   2. 6DAiNAS data directory (/var/lib/6dainas)
#   3. App data directory (/DATA/AppData)
#   4. Docker root (/var/lib/docker)
#   5. Inode exhaustion on all above paths
#   6. /tmp writability
#
# Thresholds:
#   WARN  at 85% disk used, 80% inodes used
#   CRIT  at 95% disk used, 90% inodes used
#
# Exit: 0=ok, 1=critical, 2=warning

set -euo pipefail

readonly DISK_WARN_PCT=85
readonly DISK_CRIT_PCT=95
readonly INODE_WARN_PCT=80
readonly INODE_CRIT_PCT=90
readonly MIN_FREE_MB_ROOT=500     # At least 500 MB free on /
readonly MIN_FREE_MB_DATA=2048    # At least 2 GB free on data partition

CHECK_PATHS=(
  "/"
  "/var/lib/6dainas"
  "/var/lib/docker"
  "/DATA/AppData"
  "/tmp"
)

JSON_OUTPUT=false
[[ "${1:-}" == "--json" ]] && JSON_OUTPUT=true

CRITICAL=0
WARN=0
declare -a FAILURES=()
declare -a WARNINGS=()

fail() { CRITICAL=$((CRITICAL+1)); FAILURES+=("$1"); }
warn() { WARN=$((WARN+1));     WARNINGS+=("$1"); }

check_path() {
  local path="$1"

  # Skip paths that don't exist (e.g. /DATA on non-data-disk systems)
  if [[ ! -d "$path" ]]; then
    return
  fi

  # ── Disk % ────────────────────────────────────────────────────────────────
  local disk_pct free_mb
  disk_pct="$(df --output=pcent "$path" 2>/dev/null | tail -1 | tr -d '% ' || echo 0)"
  free_mb="$(df -m --output=avail "$path" 2>/dev/null | tail -1 | tr -d ' ' || echo 99999)"

  if [[ "$disk_pct" -ge "$DISK_CRIT_PCT" ]]; then
    fail "DISK CRITICAL: $path is ${disk_pct}% full (${free_mb} MB free)"
  elif [[ "$disk_pct" -ge "$DISK_WARN_PCT" ]]; then
    warn "DISK WARNING: $path is ${disk_pct}% full (${free_mb} MB free)"
  fi

  # Absolute free space checks for specific critical paths
  if [[ "$path" == "/" ]] && [[ "$free_mb" -lt "$MIN_FREE_MB_ROOT" ]]; then
    fail "DISK CRITICAL: root filesystem has only ${free_mb} MB free (min ${MIN_FREE_MB_ROOT} MB)"
  fi
  if [[ "$path" == "/DATA/AppData" ]] && [[ "$free_mb" -lt "$MIN_FREE_MB_DATA" ]]; then
    warn "DISK WARNING: /DATA/AppData has only ${free_mb} MB free (min ${MIN_FREE_MB_DATA} MB for safe installs)"
  fi

  # ── Inode % ───────────────────────────────────────────────────────────────
  local inode_pct
  inode_pct="$(df --output=ipcent "$path" 2>/dev/null | tail -1 | tr -d '% -' || echo 0)"
  inode_pct="${inode_pct:-0}"

  if [[ "$inode_pct" -ge "$INODE_CRIT_PCT" ]]; then
    fail "INODE CRITICAL: $path inode usage ${inode_pct}%"
  elif [[ "$inode_pct" -ge "$INODE_WARN_PCT" ]]; then
    warn "INODE WARNING: $path inode usage ${inode_pct}%"
  fi
}

# ── /tmp writability ─────────────────────────────────────────────────────────
check_tmp_writable() {
  local probe="/tmp/.6dainas-storage-validator-$$"
  if ! touch "$probe" 2>/dev/null; then
    fail "/tmp is not writable — Docker image extraction will fail"
  else
    rm -f "$probe"
  fi
}

# ── Run all checks ────────────────────────────────────────────────────────────
for p in "${CHECK_PATHS[@]}"; do
  check_path "$p"
done
check_tmp_writable

# ── Docker overlay2 specific check ───────────────────────────────────────────
# Docker overlay2 uses upper/lower/work directories per layer; inode exhaustion
# here causes cryptic "no space left on device" even with GB of disk free.
DOCKER_ROOT="$(docker info --format '{{.DockerRootDir}}' 2>/dev/null || echo "/var/lib/docker")"
OVERLAY2_DIR="$DOCKER_ROOT/overlay2"
if [[ -d "$OVERLAY2_DIR" ]]; then
  LAYER_COUNT="$(find "$OVERLAY2_DIR" -maxdepth 1 -mindepth 1 -type d 2>/dev/null | wc -l)"
  if [[ "$LAYER_COUNT" -gt 500 ]]; then
    warn "Docker overlay2 has ${LAYER_COUNT} layer directories — consider pruning with: docker system prune --volumes"
  fi
fi

# ── Output ─────────────────────────────────────────────────────────────────────
OVERALL="ok"
EXIT_CODE=0
[[ $WARN -gt 0 ]]     && OVERALL="warn"     && EXIT_CODE=2
[[ $CRITICAL -gt 0 ]] && OVERALL="critical" && EXIT_CODE=1

SUMMARY="storage ok"
[[ ${#FAILURES[@]} -gt 0 ]] && SUMMARY="${FAILURES[0]}"
[[ ${#WARNINGS[@]} -gt 0 && ${#FAILURES[@]} -eq 0 ]] && SUMMARY="${WARNINGS[0]}"

if $JSON_OUTPUT; then
  printf '{"check":"storage","status":"%s","critical":%d,"warnings":%d,"summary":"%s"}\n' \
    "$OVERALL" "$CRITICAL" "$WARN" "${SUMMARY//\"/\'}"
else
  if [[ $EXIT_CODE -eq 0 ]]; then
    echo "✔ Storage: all paths healthy"
  else
    [[ ${#FAILURES[@]} -gt 0 ]] && printf '✗ CRITICAL: %s\n' "${FAILURES[@]}"
    [[ ${#WARNINGS[@]} -gt 0 ]] && printf '⚠ WARNING:  %s\n' "${WARNINGS[@]}"
  fi
fi

exit "$EXIT_CODE"
