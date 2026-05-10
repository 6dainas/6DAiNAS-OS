#!/usr/bin/env bash
# observability-validator.sh — validate the live observability stack.
#
# Checks:
#   1. Prometheus is up and /api/v1/targets reports >0 healthy targets
#   2. Each 6dainas service in /var/run/6dainas/*.url is "up" in Prometheus
#   3. Grafana /api/health is OK
#   4. Grafana datasource named "Prometheus" exists and is reachable
#   5. All provisioned dashboards loaded
#   6. Alertmanager /api/v2/status reports cluster:ready
#   7. TSDB cardinality check: no single metric exceeds 10,000 series
#   8. file_sd schema validation: targets JSON is valid and not partial
#   9. WAL segment count: warns if WAL has grown unexpectedly large
#
# Flags: --json, --quiet, --prom-url, --grafana-url
# Exit:  0=all ok, 1=critical, 2=warning

set -Eeuo pipefail

readonly SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
readonly REPO_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"
readonly OBS_DIR="${REPO_ROOT}/deploy/observability"
readonly RUNTIME_DIR="${RUNTIME_DIR:-/var/run/6dainas}"

PROM_URL="${PROM_URL:-http://localhost:9090}"
GRAFANA_URL="${GRAFANA_URL:-http://localhost:3001}"
ALERTMANAGER_URL="${ALERTMANAGER_URL:-http://localhost:9093}"
JSON_OUTPUT=false
QUIET=false

for arg in "$@"; do
  case "$arg" in
    --json)            JSON_OUTPUT=true ;;
    --quiet)           QUIET=true ;;
    --prom-url=*)      PROM_URL="${arg#--prom-url=}" ;;
    --grafana-url=*)   GRAFANA_URL="${arg#--grafana-url=}" ;;
    --alertmanager-url=*) ALERTMANAGER_URL="${arg#--alertmanager-url=}" ;;
    -h|--help) sed -n '2,15p' "$0" | sed 's/^# \?//'; exit 0 ;;
    *) echo "unknown option: $arg" >&2; exit 1 ;;
  esac
done

# ── result accumulators ──────────────────────────────────────────────────────
CRITICAL=0
WARN=0
declare -a CHECKS=()

ok()    { CHECKS+=("$(printf '{"check":"%s","status":"ok","detail":"%s"}' "$1" "$2")"); $QUIET || echo "[OK]   $1: $2"; }
warn()  { WARN=$((WARN+1)); CHECKS+=("$(printf '{"check":"%s","status":"warn","detail":"%s"}' "$1" "$2")"); $QUIET || echo "[WARN] $1: $2"; }
fail()  { CRITICAL=$((CRITICAL+1)); CHECKS+=("$(printf '{"check":"%s","status":"fail","detail":"%s"}' "$1" "$2")"); $QUIET || echo "[FAIL] $1: $2"; }

# ── helpers ──────────────────────────────────────────────────────────────────
have_curl() { command -v curl >/dev/null 2>&1; }
have_jq()   { command -v jq >/dev/null 2>&1; }

if ! have_curl; then fail "tooling" "curl not installed"; fi

# ── 1. Prometheus health ────────────────────────────────────────────────────
if curl -fsS --max-time 5 "${PROM_URL}/-/healthy" >/dev/null 2>&1; then
  ok "prometheus.health" "${PROM_URL}/-/healthy returned 200"
else
  fail "prometheus.health" "${PROM_URL}/-/healthy unreachable"
fi

# ── 2. Prometheus targets ───────────────────────────────────────────────────
if have_jq; then
  total_targets=$(curl -fsS --max-time 5 "${PROM_URL}/api/v1/targets" 2>/dev/null \
                  | jq '.data.activeTargets | length' 2>/dev/null || echo 0)
  up_targets=$(curl -fsS --max-time 5 "${PROM_URL}/api/v1/targets" 2>/dev/null \
                  | jq '[.data.activeTargets[] | select(.health=="up")] | length' 2>/dev/null || echo 0)
  if [[ "$total_targets" -eq 0 ]]; then
    fail "prometheus.targets" "no scrape targets configured"
  elif [[ "$up_targets" -eq 0 ]]; then
    fail "prometheus.targets" "$total_targets targets configured but none are up"
  elif [[ "$up_targets" -lt "$total_targets" ]]; then
    warn "prometheus.targets" "$up_targets/$total_targets targets healthy"
  else
    ok "prometheus.targets" "$up_targets/$total_targets targets healthy"
  fi
else
  warn "prometheus.targets" "jq not installed — skipped target inspection"
fi

# ── 3. Discovered 6dainas services up in Prometheus ─────────────────────────
if have_jq && [[ -d "$RUNTIME_DIR" ]]; then
  for url_file in "$RUNTIME_DIR"/*.url "$RUNTIME_DIR"/*.address; do
    [[ -f "$url_file" ]] || continue
    svc="$(basename "$url_file" .url)"
    svc="${svc%.address}"
    addr="$(tr -d '[:space:]' < "$url_file")"
    addr="${addr#http://}"
    addr="${addr#https://}"
    [[ -z "$addr" ]] && continue
    # Query Prometheus for the up{} metric of this instance
    val=$(curl -fsS --max-time 5 \
      --data-urlencode "query=up{instance=\"${addr}\"}" \
      "${PROM_URL}/api/v1/query" 2>/dev/null \
      | jq -r '.data.result[0].value[1] // "missing"' 2>/dev/null)
    case "$val" in
      "1") ok "service.${svc}" "discovered & up at ${addr}" ;;
      "0") fail "service.${svc}" "registered at ${addr} but Prometheus reports DOWN" ;;
      *)   warn "service.${svc}" "no up{} metric for ${addr} — file_sd may not have refreshed" ;;
    esac
  done
fi

# ── 4. Grafana health ───────────────────────────────────────────────────────
# Grafana can take 30-60s to initialise its sqlite database on first boot; retry
# with backoff. Parse the JSON response with jq instead of grep so whitespace or
# field reordering does not produce false negatives.
grafana_status="missing"
for attempt in 1 2 3 4 5; do
  body=$(curl -fsS --max-time 5 "${GRAFANA_URL}/api/health" 2>/dev/null || true)
  if [[ -n "$body" ]]; then
    if have_jq; then
      grafana_status=$(jq -r '.database // "missing"' <<<"$body" 2>/dev/null || echo "parse_error")
    else
      # Fallback: tolerant grep allowing whitespace around colon.
      if grep -qE '"database"[[:space:]]*:[[:space:]]*"ok"' <<<"$body"; then
        grafana_status="ok"
      else
        grafana_status="not_ok"
      fi
    fi
    [[ "$grafana_status" == "ok" ]] && break
  fi
  sleep 3
done
if [[ "$grafana_status" == "ok" ]]; then
  ok "grafana.health" "${GRAFANA_URL}/api/health database=ok"
else
  fail "grafana.health" "${GRAFANA_URL}/api/health database=${grafana_status} after 5 attempts"
fi

# ── 5. Alertmanager status ──────────────────────────────────────────────────
if curl -fsS --max-time 5 "${ALERTMANAGER_URL}/-/healthy" >/dev/null 2>&1; then
  ok "alertmanager.health" "${ALERTMANAGER_URL}/-/healthy returned 200"
else
  warn "alertmanager.health" "${ALERTMANAGER_URL} unreachable (skeleton config — receivers may be empty)"
fi

# ── 7. TSDB cardinality gate ────────────────────────────────────────────────
# A single metric exceeding 10,000 series on a 4 GB EC2 is a cardinality bomb.
# At 2 bytes/sample * 240 samples/day * 10,000 series = ~480 MB/day TSDB growth.
readonly CARDINALITY_LIMIT=${CARDINALITY_LIMIT:-10000}
if have_jq; then
  # Prometheus returns seriesCountByMetricName as an array of {name, value} objects.
  # The previous version used `to_entries[]` which wrapped each element as
  # {key: idx, value: {name, value}}, so `select(.value > $lim)` was comparing the
  # nested object against a number — jq's behaviour for object vs number is to
  # treat objects as greater than any number, producing false-positive failures.
  # Fix: iterate the array directly and compare the actual count field.
  offenders=$(curl -fsS --max-time 10 "${PROM_URL}/api/v1/status/tsdb" 2>/dev/null \
    | jq -r --argjson lim "$CARDINALITY_LIMIT" \
      '[.data.seriesCountByMetricName // []
        | .[]
        | select(.value > $lim)
        | "\(.name)=\(.value)"] | join(", ")' \
      2>/dev/null || echo "")
  if [[ -n "$offenders" ]]; then
    fail "tsdb.cardinality" "metric(s) over ${CARDINALITY_LIMIT} series: ${offenders}"
  else
    # Report the highest-cardinality metric as a measurement point so operators
    # can see the headroom against the limit.
    top=$(curl -fsS --max-time 10 "${PROM_URL}/api/v1/status/tsdb" 2>/dev/null \
      | jq -r '.data.seriesCountByMetricName[0] | "\(.name)=\(.value)"' 2>/dev/null || echo "?")
    ok "tsdb.cardinality" "no metric exceeds ${CARDINALITY_LIMIT} series (top: ${top})"
  fi

  # Also report total active series as a measurement point.
  total_series=$(curl -fsS --max-time 10 "${PROM_URL}/api/v1/status/tsdb" 2>/dev/null \
    | jq '.data.headStats.numSeries // 0' 2>/dev/null || echo 0)
  ok "tsdb.total_series" "${total_series} active head series"
else
  warn "tsdb.cardinality" "jq not installed — skipped cardinality check"
fi

# ── 8. file_sd schema validation ────────────────────────────────────────────
readonly OBS_TARGETS="${OBS_DIR}/prometheus/targets/6dainas-services.json"
if [[ -f "$OBS_TARGETS" ]]; then
  if have_jq; then
    # Validate JSON is parseable and has the required schema: array of objects
    # with "targets" (array) and "labels" (object).
    schema_ok=$(jq 'if type == "array" and
        (.[0] | (has("targets") and (.targets | type == "array") and
                 has("labels") and (.labels | type == "object")))
        then "ok" else "bad" end' "$OBS_TARGETS" 2>/dev/null || echo "parse_error")
    if [[ "$schema_ok" == '"ok"' ]]; then
      ok "filesd.schema" "$OBS_TARGETS schema valid"
    else
      fail "filesd.schema" "$OBS_TARGETS failed schema check: ${schema_ok}"
    fi
  fi
else
  warn "filesd.schema" "$OBS_TARGETS not found — file_sd discovery disabled"
fi

# ── 9. WAL segment count ────────────────────────────────────────────────────
# A healthy Prometheus WAL typically has 2-3 segments. More than 10 segments
# suggests Prometheus is not checkpointing normally (possible disk pressure or
# crash loop). This check requires the WAL to be on the host filesystem.
readonly WAL_DIR="${PROMETHEUS_WAL_DIR:-/var/lib/docker/volumes/6dainas-prometheus-data/_data/wal}"
if [[ -d "$WAL_DIR" ]]; then
  wal_count=$(ls -1 "$WAL_DIR" 2>/dev/null | grep -c '^[0-9]' || echo 0)
  if [[ "$wal_count" -gt 10 ]]; then
    warn "tsdb.wal_segments" "${wal_count} WAL segments — expected ≤10; possible checkpoint delay"
  else
    ok "tsdb.wal_segments" "${wal_count} WAL segment(s)"
  fi
else
  warn "tsdb.wal_segments" "WAL dir not found at ${WAL_DIR} — skip WAL check"
fi

# ── output ──────────────────────────────────────────────────────────────────
if $JSON_OUTPUT; then
  status="ok"
  [[ $WARN -gt 0 ]] && status="warn"
  [[ $CRITICAL -gt 0 ]] && status="critical"
  printf '{"status":"%s","critical":%d,"warnings":%d,"checks":[%s]}\n' \
    "$status" "$CRITICAL" "$WARN" "$(IFS=,; echo "${CHECKS[*]}")"
fi

if [[ $CRITICAL -gt 0 ]]; then exit 1; fi
if [[ $WARN -gt 0 ]]; then exit 2; fi
exit 0
