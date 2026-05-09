#!/usr/bin/env bash
# docker-validator.sh — 6DAiNAS-OS Docker Health Validator
#
# Checks:
#   1. Docker socket exists and is writable by the current user
#   2. Docker daemon responds within timeout (docker info)
#   3. Docker API version is compatible (>= 1.40)
#   4. Docker disk usage is not critically high (overlay2)
#   5. No runaway docker pull processes stuck > 30 minutes
#
# Exit: 0=ok, 1=critical, 2=warning

set -euo pipefail

readonly DOCKER_SOCKET="/var/run/docker.sock"
readonly DOCKER_TIMEOUT=10
readonly DOCKER_MIN_API="1.40"
readonly OVERLAY2_CRITICAL_PCT=90

JSON_OUTPUT=false
[[ "${1:-}" == "--json" ]] && JSON_OUTPUT=true

CRITICAL=0
WARN=0
declare -a FAILURES=()
declare -a WARNINGS=()

fail() { CRITICAL=$((CRITICAL+1)); FAILURES+=("$1"); }
warn() { WARN=$((WARN+1));     WARNINGS+=("$1"); }

# ── 1. Docker socket ──────────────────────────────────────────────────────────
if [[ ! -S "$DOCKER_SOCKET" ]]; then
  fail "Docker socket not found at $DOCKER_SOCKET — Docker daemon not running"
  # Cannot proceed with further checks
elif [[ ! -w "$DOCKER_SOCKET" ]]; then
  fail "Docker socket not writable — check group membership (docker group required)"
else

  # ── 2. Docker daemon responsiveness ─────────────────────────────────────────
  DOCKER_INFO=""
  if ! DOCKER_INFO="$(timeout "$DOCKER_TIMEOUT" docker info --format '{{json .}}' 2>/dev/null)"; then
    fail "docker info timed out after ${DOCKER_TIMEOUT}s — daemon may be hung"
  else

    # ── 3. API version ─────────────────────────────────────────────────────────
    API_VER="$(echo "$DOCKER_INFO" | python3 -c "import json,sys; d=json.load(sys.stdin); print(d.get('ServerVersion','0'))" 2>/dev/null || echo "0")"
    if [[ -z "$API_VER" || "$API_VER" == "0" ]]; then
      warn "Could not determine Docker server version"
    else
      # Compare versions (simple numeric comparison on major.minor)
      MAJOR_MIN="${DOCKER_MIN_API%%.*}"
      MINOR_MIN="${DOCKER_MIN_API##*.}"
      MAJOR_CUR="${API_VER%%.*}"
      MINOR_CUR="$(echo "$API_VER" | cut -d. -f2)"
      if [[ "$MAJOR_CUR" -lt "$MAJOR_MIN" ]] || \
         { [[ "$MAJOR_CUR" -eq "$MAJOR_MIN" ]] && [[ "${MINOR_CUR:-0}" -lt "$MINOR_MIN" ]]; }; then
        warn "Docker server version $API_VER is below minimum $DOCKER_MIN_API"
      fi
    fi

    # ── 4. Overlay2 disk usage ─────────────────────────────────────────────────
    DOCKER_ROOT="$(echo "$DOCKER_INFO" | python3 -c "import json,sys; d=json.load(sys.stdin); print(d.get('DockerRootDir','/var/lib/docker'))" 2>/dev/null || echo "/var/lib/docker")"
    if command -v df >/dev/null 2>&1; then
      DISK_PCT="$(df --output=pcent "$DOCKER_ROOT" 2>/dev/null | tail -1 | tr -d '% ')"
      if [[ -n "$DISK_PCT" ]] && [[ "$DISK_PCT" -ge "$OVERLAY2_CRITICAL_PCT" ]]; then
        fail "Docker root ($DOCKER_ROOT) disk usage ${DISK_PCT}% >= critical threshold ${OVERLAY2_CRITICAL_PCT}%"
      fi
    fi

    # ── 5. Stuck docker pull processes ─────────────────────────────────────────
    STUCK_PULLS="$(ps -eo pid,etimes,comm,args 2>/dev/null | awk '$2 > 1800 && $3 == "docker" && /pull/' | wc -l)"
    if [[ "$STUCK_PULLS" -gt 0 ]]; then
      warn "$STUCK_PULLS docker pull process(es) running > 30 minutes — may be stuck"
    fi

  fi
fi

# ── Output ────────────────────────────────────────────────────────────────────
OVERALL="ok"
EXIT_CODE=0
[[ $WARN -gt 0 ]]     && OVERALL="warn"     && EXIT_CODE=2
[[ $CRITICAL -gt 0 ]] && OVERALL="critical" && EXIT_CODE=1

SUMMARY="docker ok"
[[ ${#FAILURES[@]} -gt 0 ]] && SUMMARY="${FAILURES[0]}"
[[ ${#WARNINGS[@]} -gt 0 ]] && SUMMARY="${WARNINGS[0]}"

if $JSON_OUTPUT; then
  printf '{"check":"docker","status":"%s","critical":%d,"warnings":%d,"summary":"%s"}\n' \
    "$OVERALL" "$CRITICAL" "$WARN" "${SUMMARY//\"/\'}"
else
  if [[ $EXIT_CODE -eq 0 ]]; then
    echo "✔ Docker: all checks passed (API $API_VER)"
  else
    [[ ${#FAILURES[@]} -gt 0 ]] && printf '✗ CRITICAL: %s\n' "${FAILURES[@]}"
    [[ ${#WARNINGS[@]} -gt 0 ]] && printf '⚠ WARNING:  %s\n' "${WARNINGS[@]}"
  fi
fi

exit "$EXIT_CODE"
