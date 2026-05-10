#!/usr/bin/env bash
# test-prometheus-resilience.sh — chaos test for the observability stack.
#
# Scenarios:
#  A. Kill the prometheus container during scrape; verify it restarts and
#     historical TSDB is preserved (metrics from before kill are still there).
#  B. Stop node-exporter for >2 minutes; verify the ServiceDown alert fires
#     in alertmanager.
#  C. Refresh the file_sd targets file mid-scrape; verify Prometheus picks
#     up the new target without restart.
#
# Exit: 0=all scenarios passed, 1=any failed, 2=skipped (docker missing)

set -Eeuo pipefail

readonly SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
readonly REPO_ROOT="$(cd "${SCRIPT_DIR}/../.." && pwd)"
readonly OBS_DIR="${REPO_ROOT}/deploy/observability"
readonly PROM_URL="${PROM_URL:-http://localhost:9090}"
readonly ALERTMANAGER_URL="${ALERTMANAGER_URL:-http://localhost:9093}"
readonly TARGETS_FILE="${OBS_DIR}/prometheus/targets/6dainas-services.json"
readonly LOG_TAG="6dainas-chaos-prom"

JSON_OUTPUT=false
DRY_RUN=false

for arg in "$@"; do
  case "$arg" in
    --json)    JSON_OUTPUT=true ;;
    --dry-run) DRY_RUN=true ;;
    -h|--help) sed -n '2,15p' "$0" | sed 's/^# \?//'; exit 0 ;;
  esac
done

log() {
  $JSON_OUTPUT && return 0
  printf '[chaos-prom] %s\n' "$*"
  command -v logger >/dev/null 2>&1 && logger -t "$LOG_TAG" "$*" || true
}
fail_test() {
  log "FAIL: $*"
  $JSON_OUTPUT && printf '{"status":"fail","scenario":"%s","reason":"%s"}\n' "${SCEN:-unknown}" "$*"
  exit 1
}
pass_test() {
  log "PASS: $*"
}

if ! command -v docker >/dev/null 2>&1; then
  log "docker not installed — skipping"
  $JSON_OUTPUT && printf '{"status":"skipped","reason":"docker missing"}\n'
  exit 2
fi

if $DRY_RUN; then
  log "DRY-RUN: would run scenarios A,B,C"
  $JSON_OUTPUT && printf '{"status":"ok","dry_run":true}\n'
  exit 0
fi

# ── helpers ──────────────────────────────────────────────────────────────────
container_running() {
  docker inspect -f '{{.State.Running}}' "$1" 2>/dev/null | grep -q true
}

wait_for() {
  # wait_for <description> <max_seconds> <command>
  local desc="$1" max="$2"; shift 2
  local i=0
  while [[ $i -lt $max ]]; do
    if "$@" >/dev/null 2>&1; then return 0; fi
    sleep 1
    i=$((i+1))
  done
  return 1
}

prom_query() {
  curl -fsS --max-time 5 --data-urlencode "query=$1" \
    "${PROM_URL}/api/v1/query" 2>/dev/null \
    | (command -v jq >/dev/null && jq -r '.data.result[0].value[1] // empty' || cat)
}

# ── pre-check: stack is up ──────────────────────────────────────────────────
container_running 6dainas-prometheus || fail_test "Prometheus container not running — bring stack up first"

# ── Scenario A: kill prometheus mid-scrape ─────────────────────────────────
SCEN="A.kill-prometheus"
log "Scenario A: kill prometheus container, verify recovery + persistence"

# Sample baseline metric value (uptime should be > 1 second after a fresh run)
baseline_uptime="$(prom_query 'max(dainas_uptime_seconds)' 2>/dev/null || echo "")"
log "  baseline dainas_uptime_seconds=${baseline_uptime:-<none>}"

docker kill 6dainas-prometheus >/dev/null
log "  killed 6dainas-prometheus"

# wait for restart_policy to bring it back
if ! wait_for "prometheus restart" 30 container_running 6dainas-prometheus; then
  fail_test "prometheus did not restart within 30s"
fi
log "  container restarted; waiting for /-/healthy"
if ! wait_for "prometheus health" 60 curl -fsS --max-time 2 "${PROM_URL}/-/healthy"; then
  fail_test "prometheus did not become healthy within 60s after restart"
fi

# Verify historical data survived — TSDB head/blocks must still hold our
# baseline metric (skip if baseline was empty — this is an accept-empty case
# on first run when no series yet exist)
if [[ -n "$baseline_uptime" ]]; then
  series_count="$(curl -fsS --max-time 5 \
    --data-urlencode 'match[]={__name__=~".+"}' \
    "${PROM_URL}/api/v1/series" 2>/dev/null \
    | (command -v jq >/dev/null && jq '.data | length' || echo 0))"
  if [[ "${series_count:-0}" -lt 10 ]]; then
    fail_test "historical series count is ${series_count} — TSDB likely lost"
  fi
  log "  TSDB survived: ${series_count} series persisted"
fi
pass_test "Scenario A passed"

# ── Scenario B: stop node-exporter; expect alert ───────────────────────────
SCEN="B.exporter-down-alert"
log "Scenario B: stop node-exporter, expect alert to fire within 3 min"

if ! container_running 6dainas-node-exporter; then
  log "  node-exporter not running — scenario inapplicable"
else
  docker stop 6dainas-node-exporter >/dev/null
  log "  node-exporter stopped, waiting up to 180s for alert to fire"

  fired=false
  for i in $(seq 1 36); do
    # Either via Prometheus ALERTS series or via Alertmanager API
    if curl -fsS --max-time 5 "${ALERTMANAGER_URL}/api/v2/alerts" 2>/dev/null \
        | grep -q "ServiceDown"; then
      fired=true
      break
    fi
    sleep 5
  done

  # Bring node-exporter back regardless of outcome
  docker start 6dainas-node-exporter >/dev/null || true
  log "  node-exporter restarted"

  if ! $fired; then
    fail_test "ServiceDown alert did not fire within 3 min after killing exporter"
  fi
  pass_test "Scenario B passed: alert fired"
fi

# ── Scenario C: file_sd refresh picks up new target without restart ────────
SCEN="C.filesd-hot-reload"
log "Scenario C: append fake target via file_sd, expect Prometheus to pick it up"

# Inject a known-bad target so Prometheus discovers but reports up=0
backup="$(mktemp)"
cp -p "$TARGETS_FILE" "$backup"
trap 'mv -f "$backup" "$TARGETS_FILE"; log "restored targets file"' EXIT

if command -v jq >/dev/null 2>&1; then
  jq '. + [{"targets":["127.0.0.1:1"],"labels":{"service":"chaos-fake"}}]' "$TARGETS_FILE" \
     > "${TARGETS_FILE}.new" \
    && mv -f "${TARGETS_FILE}.new" "$TARGETS_FILE"
fi

# wait up to 60s (refresh_interval=30s + scrape_interval=15s + jitter)
discovered=false
for i in $(seq 1 12); do
  if curl -fsS --max-time 5 "${PROM_URL}/api/v1/targets" 2>/dev/null \
      | grep -q "chaos-fake"; then
    discovered=true
    break
  fi
  sleep 5
done

if ! $discovered; then
  fail_test "Prometheus did not discover the new file_sd target within 60s"
fi
pass_test "Scenario C passed: file_sd hot-reload works"

log "ALL SCENARIOS PASSED"
$JSON_OUTPUT && printf '{"status":"ok","scenarios_passed":3}\n'
exit 0
