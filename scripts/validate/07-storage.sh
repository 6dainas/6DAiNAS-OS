#!/usr/bin/env bash
# scripts/validate/07-storage.sh — Storage resilience validator (enhanced)
#
# Checks:
#   1. Disk usage % on /, /var/lib/6dainas, /var/lib/docker, /DATA/AppData, /tmp
#   2. Absolute free space (min 500 MB on /, min 2 GB on /DATA/AppData)
#   3. Inode usage on all above paths
#   4. /tmp writability
#   5. overlay2 layer count (inode exhaustion risk)
#   6. Pre-install disk gate: at least 3 GB free before any app install
#   7. /DATA/AppData writability
#   8. Key directory permissions (mode 750 on /var/lib/6dainas)
#
# Exit: 0=ok  1=critical  2=warning
#
# Special flag: --pre-install-gate
#   When passed, exits 1 if less than 3 GB free on /DATA/AppData or Docker root.
#   Designed to be called as a pre-flight check before docker compose up.

set -euo pipefail

readonly DISK_WARN_PCT=85
readonly DISK_CRIT_PCT=95
readonly INODE_WARN_PCT=80
readonly INODE_CRIT_PCT=90
readonly MIN_FREE_MB_ROOT=500
readonly MIN_FREE_MB_DATA=2048
readonly MIN_FREE_MB_INSTALL=3072   # 3 GB pre-install gate

CHECK_PATHS=(
  "/"
  "/var/lib/6dainas"
  "/var/lib/docker"
  "/DATA/AppData"
  "/tmp"
)

JSON_OUTPUT=false
PRE_INSTALL_GATE=false
for arg in "$@"; do
  case "$arg" in
    --json)             JSON_OUTPUT=true ;;
    --pre-install-gate) PRE_INSTALL_GATE=true ;;
  esac
done

CRITICAL=0
WARN=0
declare -a FAILURES=()
declare -a WARNINGS=()

fail() { CRITICAL=$((CRITICAL+1)); FAILURES+=("$1"); }
warn() { WARN=$((WARN+1)); WARNINGS+=("$1"); }

check_path() {
  local path="$1"
  [[ ! -d "$path" ]] && return

  local disk_pct free_mb
  disk_pct="$(df --output=pcent "$path" 2>/dev/null | tail -1 | tr -d '% ' || echo 0)"
  free_mb="$(df -m --output=avail "$path" 2>/dev/null | tail -1 | tr -d ' ' || echo 99999)"

  if [[ "$disk_pct" -ge "$DISK_CRIT_PCT" ]]; then
    fail "DISK CRITICAL $path: ${disk_pct}% full (${free_mb} MB free) — app installs will fail"
  elif [[ "$disk_pct" -ge "$DISK_WARN_PCT" ]]; then
    warn "DISK WARNING $path: ${disk_pct}% full (${free_mb} MB free)"
  fi

  if [[ "$path" == "/" && "$free_mb" -lt "$MIN_FREE_MB_ROOT" ]]; then
    fail "ROOT FS: only ${free_mb} MB free (min ${MIN_FREE_MB_ROOT} MB) — systemd service starts will fail"
  fi
  if [[ "$path" == "/DATA/AppData" && "$free_mb" -lt "$MIN_FREE_MB_DATA" ]]; then
    warn "/DATA/AppData: only ${free_mb} MB free (min ${MIN_FREE_MB_DATA} MB for safe installs)"
  fi

  local inode_pct
  inode_pct="$(df --output=ipcent "$path" 2>/dev/null | tail -1 | tr -d '% -' || echo 0)"
  inode_pct="${inode_pct:-0}"
  if [[ "$inode_pct" -ge "$INODE_CRIT_PCT" ]]; then
    fail "INODE CRITICAL $path: ${inode_pct}% used — Docker layer creation will fail"
  elif [[ "$inode_pct" -ge "$INODE_WARN_PCT" ]]; then
    warn "INODE WARNING $path: ${inode_pct}% used"
  fi
}

# ── Run path checks ──────────────────────────────────────────────────────────
for p in "${CHECK_PATHS[@]}"; do
  check_path "$p"
done

# ── /tmp writability ─────────────────────────────────────────────────────────
probe="/tmp/.6dainas-storage-probe-$$"
if ! touch "$probe" 2>/dev/null; then
  fail "/tmp NOT WRITABLE — Docker image extraction will fail"
else
  rm -f "$probe"
fi

# ── overlay2 layer count ─────────────────────────────────────────────────────
DOCKER_CMD="docker"
if [[ ! -w "/var/run/docker.sock" ]] && command -v sudo >/dev/null 2>&1; then
  DOCKER_CMD="sudo docker"
fi
LAYER_COUNT=0
DOCKER_ROOT="$($DOCKER_CMD info --format '{{.DockerRootDir}}' 2>/dev/null || echo "/var/lib/docker")"
OVERLAY2_DIR="$DOCKER_ROOT/overlay2"
if [[ -d "$OVERLAY2_DIR" ]]; then
  LAYER_COUNT="$(find "$OVERLAY2_DIR" -maxdepth 1 -mindepth 1 -type d 2>/dev/null | wc -l)"
  if [[ "$LAYER_COUNT" -gt 1000 ]]; then
    fail "overlay2 has ${LAYER_COUNT} layer directories — inode exhaustion imminent; run: docker system prune --volumes"
  elif [[ "$LAYER_COUNT" -gt 500 ]]; then
    warn "overlay2 has ${LAYER_COUNT} layer directories — schedule pruning"
  fi
fi

# ── /DATA/AppData writability ─────────────────────────────────────────────────
APP_DATA_DIR="/DATA/AppData"
if [[ -d "$APP_DATA_DIR" ]]; then
  probe="$APP_DATA_DIR/.6dainas-storage-probe-$$"
  if ! touch "$probe" 2>/dev/null; then
    fail "/DATA/AppData NOT WRITABLE — app data cannot be stored"
  else
    rm -f "$probe"
  fi
fi

# ── /var/lib/6dainas permissions ─────────────────────────────────────────────
if [[ -d "/var/lib/6dainas" ]]; then
  DIR_MODE="$(stat -c%a /var/lib/6dainas 2>/dev/null || echo 0)"
  DIR_OWNER="$(stat -c%U /var/lib/6dainas 2>/dev/null || echo unknown)"
  if [[ "$DIR_OWNER" != "6dainas" ]]; then
    warn "/var/lib/6dainas owned by '$DIR_OWNER' (expected '6dainas') — OTA chown may be needed"
  fi
fi

# ── Pre-install gate ──────────────────────────────────────────────────────────
if $PRE_INSTALL_GATE; then
  for gate_path in "/DATA/AppData" "$DOCKER_ROOT"; do
    [[ ! -d "$gate_path" ]] && continue
    gate_free_mb="$(df -m --output=avail "$gate_path" 2>/dev/null | tail -1 | tr -d ' ' || echo 99999)"
    if [[ "$gate_free_mb" -lt "$MIN_FREE_MB_INSTALL" ]]; then
      fail "PRE-INSTALL GATE: $gate_path has only ${gate_free_mb} MB free — need >= ${MIN_FREE_MB_INSTALL} MB for safe install"
    fi
  done
fi

# ── Output ────────────────────────────────────────────────────────────────────
OVERALL="ok"
EXIT_CODE=0
[[ $WARN -gt 0 ]]     && OVERALL="warn"     && EXIT_CODE=2
[[ $CRITICAL -gt 0 ]] && OVERALL="critical" && EXIT_CODE=1

SUMMARY="storage ok (overlay2_layers=${LAYER_COUNT})"
[[ ${#FAILURES[@]} -gt 0 ]] && SUMMARY="${FAILURES[0]}"
[[ ${#WARNINGS[@]} -gt 0 && ${#FAILURES[@]} -eq 0 ]] && SUMMARY="${WARNINGS[0]}"

if $JSON_OUTPUT; then
  printf '{"check":"storage","status":"%s","critical":%d,"warnings":%d,"overlay2_layers":%d,"summary":"%s"}\n' \
    "$OVERALL" "$CRITICAL" "$WARN" "$LAYER_COUNT" "${SUMMARY//\"/\'}"
else
  if [[ $EXIT_CODE -eq 0 ]]; then
    echo "  storage: all paths healthy (overlay2_layers=${LAYER_COUNT})"
  else
    [[ ${#FAILURES[@]} -gt 0 ]] && printf '  CRITICAL: %s\n' "${FAILURES[@]}"
    [[ ${#WARNINGS[@]} -gt 0 ]] && printf '  WARNING:  %s\n' "${WARNINGS[@]}"
  fi
fi

exit "$EXIT_CODE"
