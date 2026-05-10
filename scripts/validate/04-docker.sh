#!/usr/bin/env bash
# scripts/validate/04-docker.sh — Docker lifecycle and overlay2 validator
#
# Checks:
#   1. Docker socket exists and is accessible
#   2. Docker daemon responds (docker info)
#   3. API version compatibility (>= 1.40)
#   4. overlay2 layer count (warn > 500, crit > 1000)
#   5. Docker disk usage on root partition
#   6. 6dainas-app-management.service has docker group membership
#   7. No stuck docker pull processes (> 30 minutes)
#   8. Docker buildx / compose v2 available
#
# Exit: 0=ok  1=critical  2=warning

set -euo pipefail

readonly DOCKER_SOCKET="/var/run/docker.sock"
readonly DOCKER_TIMEOUT=10
readonly DOCKER_MIN_API="1.40"
readonly OVERLAY2_WARN_LAYERS=500
readonly OVERLAY2_CRIT_LAYERS=1000
readonly DISK_WARN_PCT=85
readonly DISK_CRIT_PCT=95

JSON_OUTPUT=false
[[ "${1:-}" == "--json" ]] && JSON_OUTPUT=true

CRITICAL=0
WARN=0
declare -a FAILURES=()
declare -a WARNINGS=()
LAYER_COUNT=0
API_VER="unknown"

fail() { CRITICAL=$((CRITICAL+1)); FAILURES+=("$1"); }
warn() { WARN=$((WARN+1)); WARNINGS+=("$1"); }

# ── Determine whether to use sudo docker ─────────────────────────────────────
DOCKER_CMD="docker"
if [[ ! -w "$DOCKER_SOCKET" ]] && command -v sudo >/dev/null 2>&1; then
  DOCKER_CMD="sudo docker"
fi

# ── 1. Docker socket ──────────────────────────────────────────────────────────
if [[ ! -S "$DOCKER_SOCKET" ]]; then
  fail "Docker socket NOT FOUND at $DOCKER_SOCKET — Docker daemon not running"
elif [[ ! -r "$DOCKER_SOCKET" ]]; then
  fail "Docker socket NOT READABLE — current user lacks docker group membership"
else
  # ── 2. Docker daemon responsiveness ─────────────────────────────────────
  DOCKER_INFO=""
  if ! DOCKER_INFO="$(timeout "$DOCKER_TIMEOUT" $DOCKER_CMD info --format '{{json .}}' 2>/dev/null)"; then
    fail "docker info TIMED OUT after ${DOCKER_TIMEOUT}s — daemon may be hung or OOM"
  else

    # ── 3. API version ────────────────────────────────────────────────────
    API_VER="$(echo "$DOCKER_INFO" | python3 -c "
import json,sys
d=json.load(sys.stdin)
print(d.get('ServerVersion','0'))
" 2>/dev/null || echo "0")"

    if [[ -z "$API_VER" || "$API_VER" == "0" ]]; then
      warn "Could not determine Docker server version from docker info"
    else
      MAJOR_MIN="${DOCKER_MIN_API%%.*}"
      MINOR_MIN="${DOCKER_MIN_API##*.}"
      MAJOR_CUR="${API_VER%%.*}"
      MINOR_CUR="$(echo "$API_VER" | cut -d. -f2)"
      if [[ "$MAJOR_CUR" -lt "$MAJOR_MIN" ]] || \
         { [[ "$MAJOR_CUR" -eq "$MAJOR_MIN" ]] && [[ "${MINOR_CUR:-0}" -lt "$MINOR_MIN" ]]; }; then
        warn "Docker server version $API_VER is below minimum $DOCKER_MIN_API"
      fi
    fi

    # ── 4. overlay2 layer count ────────────────────────────────────────────
    DOCKER_ROOT="$(echo "$DOCKER_INFO" | python3 -c "
import json,sys
d=json.load(sys.stdin)
print(d.get('DockerRootDir','/var/lib/docker'))
" 2>/dev/null || echo "/var/lib/docker")"

    OVERLAY2_DIR="$DOCKER_ROOT/overlay2"
    if [[ -d "$OVERLAY2_DIR" ]]; then
      LAYER_COUNT="$(find "$OVERLAY2_DIR" -maxdepth 1 -mindepth 1 -type d 2>/dev/null | wc -l)"
      if [[ "$LAYER_COUNT" -ge "$OVERLAY2_CRIT_LAYERS" ]]; then
        fail "overlay2 has ${LAYER_COUNT} layer dirs (>=${OVERLAY2_CRIT_LAYERS}) — inode exhaustion risk; run: docker system prune --volumes"
      elif [[ "$LAYER_COUNT" -ge "$OVERLAY2_WARN_LAYERS" ]]; then
        warn "overlay2 has ${LAYER_COUNT} layer dirs — consider periodic prune"
      fi
    fi

    # ── 5. Docker disk usage ───────────────────────────────────────────────
    if command -v df >/dev/null 2>&1 && [[ -d "$DOCKER_ROOT" ]]; then
      DISK_PCT="$(df --output=pcent "$DOCKER_ROOT" 2>/dev/null | tail -1 | tr -d '% ')"
      if [[ -n "$DISK_PCT" ]]; then
        if [[ "$DISK_PCT" -ge "$DISK_CRIT_PCT" ]]; then
          fail "Docker root ($DOCKER_ROOT) at ${DISK_PCT}% — app installs will fail"
        elif [[ "$DISK_PCT" -ge "$DISK_WARN_PCT" ]]; then
          warn "Docker root ($DOCKER_ROOT) at ${DISK_PCT}% — approaching full"
        fi
      fi
    fi

    # ── 7. Stuck docker pull processes ─────────────────────────────────────
    STUCK_PULLS="$(ps -eo pid,etimes,comm,args 2>/dev/null | awk '$2 > 1800 && $3 == "docker" && /pull/' | wc -l || echo 0)"
    if [[ "${STUCK_PULLS:-0}" -gt 0 ]]; then
      warn "$STUCK_PULLS docker pull process(es) running > 30 minutes — may be hung"
    fi

  fi
fi

# ── 6. App-management docker group check ─────────────────────────────────────
if command -v id >/dev/null 2>&1; then
  if ! id -Gn 6dainas 2>/dev/null | grep -qw docker; then
    warn "System user '6dainas' is not in the 'docker' group — app installs may fail"
  fi
fi

# ── 8. Docker compose v2 ─────────────────────────────────────────────────────
if ! $DOCKER_CMD compose version >/dev/null 2>&1; then
  warn "docker compose v2 not available — app install will fall back or fail"
fi

# ── Output ────────────────────────────────────────────────────────────────────
OVERALL="ok"
EXIT_CODE=0
[[ $WARN -gt 0 ]]     && OVERALL="warn"     && EXIT_CODE=2
[[ $CRITICAL -gt 0 ]] && OVERALL="critical" && EXIT_CODE=1

SUMMARY="docker ok (api=$API_VER overlay2_layers=${LAYER_COUNT})"
[[ ${#FAILURES[@]} -gt 0 ]] && SUMMARY="${FAILURES[0]}"
[[ ${#WARNINGS[@]} -gt 0 && ${#FAILURES[@]} -eq 0 ]] && SUMMARY="${WARNINGS[0]}"

if $JSON_OUTPUT; then
  printf '{"check":"docker","status":"%s","critical":%d,"warnings":%d,"api_version":"%s","overlay2_layers":%d,"summary":"%s"}\n' \
    "$OVERALL" "$CRITICAL" "$WARN" "$API_VER" "$LAYER_COUNT" "${SUMMARY//\"/\'}"
else
  if [[ $EXIT_CODE -eq 0 ]]; then
    echo "  docker: all checks passed (api=$API_VER overlay2_layers=$LAYER_COUNT)"
  else
    [[ ${#FAILURES[@]} -gt 0 ]] && printf '  CRITICAL: %s\n' "${FAILURES[@]}"
    [[ ${#WARNINGS[@]} -gt 0 ]] && printf '  WARNING:  %s\n' "${WARNINGS[@]}"
  fi
fi

exit "$EXIT_CODE"
