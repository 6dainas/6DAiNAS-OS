#!/usr/bin/env bash
# observability-down.sh — gracefully stop the observability stack.
#
# Preserves named volumes (prometheus-data, grafana-data, alertmanager-data,
# promtail-data) so historical metrics and dashboards survive restarts.
#
# Flags:
#   --dry-run     print what would run and exit
#   --json        emit JSON status report
#   --purge       ALSO remove the persistent volumes (DESTRUCTIVE)
#
# Exit: 0=ok, 1=critical, 2=warning

set -Eeuo pipefail

readonly SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
readonly REPO_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"
readonly OBS_DIR="${REPO_ROOT}/deploy/observability"
readonly COMPOSE_FILE="${OBS_DIR}/docker-compose.observability.yml"

DRY_RUN=false
JSON_OUTPUT=false
PURGE=false

for arg in "$@"; do
  case "$arg" in
    --dry-run) DRY_RUN=true ;;
    --json)    JSON_OUTPUT=true ;;
    --purge)   PURGE=true ;;
    -h|--help)
      sed -n '2,15p' "$0" | sed 's/^# \?//'
      exit 0
      ;;
    *) echo "unknown option: $arg" >&2; exit 1 ;;
  esac
done

log() {
  $JSON_OUTPUT && return 0
  printf '[observability-down] %s\n' "$*"
}
fail() {
  log "FATAL: $*"
  $JSON_OUTPUT && printf '{"status":"error","message":"%s"}\n' "$*"
  exit 1
}

[[ -f "$COMPOSE_FILE" ]] || fail "compose file missing: $COMPOSE_FILE"

if ! command -v docker >/dev/null 2>&1; then
  log "docker not installed — nothing to do"
  $JSON_OUTPUT && printf '{"status":"ok","action":"noop"}\n'
  exit 0
fi

DOWN_FLAGS=()
$PURGE && DOWN_FLAGS+=(-v)

if $DRY_RUN; then
  log "DRY-RUN: would invoke docker compose -f $COMPOSE_FILE down ${DOWN_FLAGS[*]:-}"
  $JSON_OUTPUT && printf '{"status":"ok","dry_run":true,"purge":%s}\n' "$PURGE"
  exit 0
fi

log "stopping observability stack (purge=${PURGE})"
( cd "$OBS_DIR" && docker compose -f "$COMPOSE_FILE" --profile logs down "${DOWN_FLAGS[@]}" ) \
  || fail "docker compose down failed"

log "observability stack stopped"
$JSON_OUTPUT && printf '{"status":"ok","action":"down","purge":%s}\n' "$PURGE"
