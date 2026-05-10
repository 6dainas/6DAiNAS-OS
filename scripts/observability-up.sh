#!/usr/bin/env bash
# observability-up.sh — bring the 6DAiNAS-OS observability stack online.
#
# Idempotent: safe to re-run.  Generates the Prometheus file_sd targets file
# from /var/run/6dainas/*.url, validates configs, then `docker compose up -d`.
#
# Flags:
#   --dry-run        do not touch Docker; only validate & print what would run
#   --json           emit a JSON status report on stdout
#   --refresh-targets refresh the file_sd targets file and exit (no compose op)
#   --logs-profile   bring up promtail (the optional `logs` profile)
#
# Exit codes: 0=ok, 1=critical failure, 2=warning (e.g., partial discovery)

set -Eeuo pipefail

readonly SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
readonly REPO_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"
readonly OBS_DIR="${REPO_ROOT}/deploy/observability"
readonly RUNTIME_DIR="${RUNTIME_DIR:-/var/run/6dainas}"
readonly TARGETS_FILE="${OBS_DIR}/prometheus/targets/6dainas-services.json"
readonly COMPOSE_FILE="${OBS_DIR}/docker-compose.observability.yml"

DRY_RUN=false
JSON_OUTPUT=false
REFRESH_ONLY=false
LOGS_PROFILE=false

for arg in "$@"; do
  case "$arg" in
    --dry-run)         DRY_RUN=true ;;
    --json)            JSON_OUTPUT=true ;;
    --refresh-targets) REFRESH_ONLY=true ;;
    --logs-profile)    LOGS_PROFILE=true ;;
    -h|--help)
      sed -n '2,15p' "$0" | sed 's/^# \?//'
      exit 0
      ;;
    *) echo "unknown option: $arg" >&2; exit 1 ;;
  esac
done

# ── helpers ──────────────────────────────────────────────────────────────────
log() {
  $JSON_OUTPUT && return 0
  printf '[observability-up] %s\n' "$*"
}
fail() {
  log "FATAL: $*"
  $JSON_OUTPUT && printf '{"status":"error","message":"%s"}\n' "$*"
  exit 1
}

# ── targets file generation ──────────────────────────────────────────────────
# Reads each /var/run/6dainas/<svc>.url and translates http://127.0.0.1:<port>
# into a Prometheus file_sd target. Writes atomically (temp + rename).
generate_targets() {
  local tmp
  tmp="$(mktemp "${TARGETS_FILE}.XXXXXX")"
  trap 'rm -f "$tmp"' RETURN

  if ! command -v jq >/dev/null 2>&1; then
    fail "jq is required to generate targets file"
  fi

  local entries='[]'
  if [[ -d "$RUNTIME_DIR" ]]; then
    while IFS= read -r -d '' url_file; do
      local svc url addr
      svc="$(basename "$url_file" .url)"
      svc="${svc%.address}"
      url="$(tr -d '[:space:]' < "$url_file")"
      [[ -z "$url" ]] && continue
      addr="${url#http://}"
      addr="${addr#https://}"
      [[ -z "$addr" ]] && continue
      entries="$(jq --arg t "$addr" --arg s "$svc" '. + [{"targets":[$t],"labels":{"service":$s}}]' <<<"$entries")"
    done < <(find "$RUNTIME_DIR" -maxdepth 1 \( -name "*.url" -o -name "*.address" \) -print0 2>/dev/null)
  fi

  # If runtime dir was empty, keep the placeholder to avoid Prometheus errors.
  if [[ "$(jq 'length' <<<"$entries")" == "0" ]]; then
    entries='[{"targets":[],"labels":{"service":"placeholder","note":"runtime dir empty"}}]'
  fi

  printf '%s\n' "$entries" > "$tmp"
  # mktemp creates 0600 by default; the file is bind-mounted into the prom/prometheus
  # container which runs as nobody (UID 65534) and would get permission denied. The
  # targets file contains only target addresses (no secrets), so 0644 is appropriate.
  chmod 0644 "$tmp"
  mv -f "$tmp" "$TARGETS_FILE"
  log "wrote $(jq 'length' "$TARGETS_FILE") target group(s) to $TARGETS_FILE"
}

# ── validation ───────────────────────────────────────────────────────────────
validate_yaml() {
  local file="$1"
  if command -v python3 >/dev/null 2>&1; then
    python3 -c "import yaml,sys; yaml.safe_load(open('$file'))" \
      || fail "YAML invalid: $file"
  else
    log "WARN: python3 not available — skipping YAML lint for $file"
  fi
}

validate_json() {
  local file="$1"
  if command -v jq >/dev/null 2>&1; then
    jq empty "$file" >/dev/null || fail "JSON invalid: $file"
  fi
}

# ── main flow ────────────────────────────────────────────────────────────────
[[ -f "$COMPOSE_FILE" ]] || fail "compose file missing: $COMPOSE_FILE"
[[ -f "${OBS_DIR}/.env" ]] || cp "${OBS_DIR}/.env.example" "${OBS_DIR}/.env" 2>/dev/null || true

generate_targets
validate_json "$TARGETS_FILE"
validate_yaml "${OBS_DIR}/prometheus/prometheus.yml"
validate_yaml "${OBS_DIR}/prometheus/recording-rules.yml"
validate_yaml "${OBS_DIR}/prometheus/alert-rules.yml"
validate_yaml "${OBS_DIR}/alertmanager/alertmanager.yml"

if $REFRESH_ONLY; then
  $JSON_OUTPUT && printf '{"status":"ok","action":"refresh-targets","targets_file":"%s"}\n' "$TARGETS_FILE"
  exit 0
fi

if $DRY_RUN; then
  log "DRY-RUN: would invoke docker compose -f $COMPOSE_FILE up -d"
  $JSON_OUTPUT && printf '{"status":"ok","dry_run":true}\n'
  exit 0
fi

if ! command -v docker >/dev/null 2>&1; then
  fail "docker not installed; install Docker engine first"
fi

PROFILE_FLAGS=()
$LOGS_PROFILE && PROFILE_FLAGS=(--profile logs)

log "bringing up observability stack..."
( cd "$OBS_DIR" && docker compose "${PROFILE_FLAGS[@]}" -f "$COMPOSE_FILE" up -d ) \
  || fail "docker compose up failed"

log "observability stack up. Prometheus → http://localhost:${PROMETHEUS_PORT:-9090}, Grafana → http://localhost:${GRAFANA_PORT:-3001}"

if $JSON_OUTPUT; then
  printf '{"status":"ok","prometheus":"http://localhost:%s","grafana":"http://localhost:%s","alertmanager":"http://localhost:%s"}\n' \
    "${PROMETHEUS_PORT:-9090}" "${GRAFANA_PORT:-3001}" "${ALERTMANAGER_PORT:-9093}"
fi
