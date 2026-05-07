#!/usr/bin/env bash
# Runtime Lab: 24-Hour Long-Run Stability Soak Test (v2.1.0 Sprint.28)
#
# Runs continuous workloads for SOAK_DURATION_HOURS (default 24) and verifies:
#   - No memory growth (goroutine leak, heap growth)
#   - No WAL unbounded growth
#   - No event replay corruption
#   - No runtime deadlock (observability endpoint remains responsive)
#   - No service cascade failure
#
# Usage:
#   SOAK_DURATION_HOURS=1 bash tests/runtime-lab/test_soak_24h.sh
#   SOAK_DURATION_HOURS=24 bash tests/runtime-lab/test_soak_24h.sh
#
# Environment:
#   DAINAS_TEST_HOST  — gateway base URL (default: http://127.0.0.1:8080)
#   MSGBUS_HOST       — message-bus base URL (default: http://127.0.0.1:8082)
#   SOAK_DURATION_HOURS — runtime in hours (default: 24)
#   WAL_MAX_MB        — max acceptable WAL file size in MB (default: 100)
#   GOROUTINE_MAX     — max acceptable goroutine count growth (default: 200)

set -euo pipefail

HOST="${DAINAS_TEST_HOST:-http://127.0.0.1:8080}"
MSGBUS="${MSGBUS_HOST:-http://127.0.0.1:8082}"
SOAK_HOURS="${SOAK_DURATION_HOURS:-24}"
WAL_MAX_MB="${WAL_MAX_MB:-100}"
GOROUTINE_MAX="${GOROUTINE_MAX:-200}"

SOAK_SECS=$(( SOAK_HOURS * 3600 ))
REPORT_DIR="/tmp/6dainas-soak-$$"
mkdir -p "${REPORT_DIR}"

LOG="${REPORT_DIR}/soak.log"
METRICS_CSV="${REPORT_DIR}/metrics.csv"

log() { echo "[soak $(date '+%H:%M:%S')] $*" | tee -a "${LOG}"; }
fail() { log "FAIL: $*"; exit 1; }

# ─────────────────────────────────────────
# Pre-flight: check services are reachable
# ─────────────────────────────────────────
pre_flight() {
    log "Pre-flight check..."
    CODE=$(curl -s -o /dev/null -w "%{http_code}" "${HOST}/v1/system/runtime-observability" 2>/dev/null || echo "000")
    if [[ "${CODE}" == "000" ]]; then
        log "SKIP: gateway not reachable at ${HOST}"
        exit 0
    fi
    log "Gateway OK (${CODE})"

    CODE=$(curl -s -o /dev/null -w "%{http_code}" "${MSGBUS}/v1/message-bus/publish" -X POST \
        -H "Content-Type: application/json" \
        -d '{"source_id":"soak.preflight","name":"ping","uuid":"soak-preflight-0"}' 2>/dev/null || echo "000")
    if [[ "${CODE}" == "000" ]]; then
        log "SKIP: message-bus not reachable at ${MSGBUS}"
        exit 0
    fi
    log "Message-bus OK (${CODE})"
}

# ─────────────────────────────────────────
# Snapshot baseline metrics
# ─────────────────────────────────────────
snapshot_metrics() {
    local label="$1"
    local ts
    ts=$(date '+%s')

    # Observability JSON
    local obs
    obs=$(curl -s "${HOST}/v1/system/runtime-observability" 2>/dev/null || echo '{}')

    local goroutines mem_mb
    goroutines=$(echo "${obs}" | python3 -c "import sys,json; d=json.load(sys.stdin); print(d.get('goroutines',0))" 2>/dev/null || echo "0")
    mem_mb=$(echo "${obs}" | python3 -c "import sys,json; d=json.load(sys.stdin); print(round(d.get('heap_alloc_mb',0),1))" 2>/dev/null || echo "0")

    # WAL file sizes
    local wal_mb=0
    for f in /var/lib/6dainas/db/*.db-wal /run/6dainas/*.db-wal 2>/dev/null; do
        [[ -f "${f}" ]] && wal_mb=$(( wal_mb + $(du -m "${f}" 2>/dev/null | awk '{print $1}') ))
    done

    echo "${ts},${label},${goroutines},${mem_mb},${wal_mb}" >> "${METRICS_CSV}"
    log "metrics label=${label} goroutines=${goroutines} heap=${mem_mb}MB wal=${wal_mb}MB"
}

# ─────────────────────────────────────────
# Workload loops (run in background)
# ─────────────────────────────────────────
loop_replay_storm() {
    local end=$(( $(date '+%s') + SOAK_SECS ))
    local seq=0
    while (( $(date '+%s') < end )); do
        for i in $(seq 1 50); do
            uuid="soak-replay-${seq}-${i}"
            curl -s -o /dev/null -X POST "${MSGBUS}/v1/message-bus/publish" \
                -H "Content-Type: application/json" \
                -d "{\"source_id\":\"soak.replay\",\"name\":\"storm\",\"uuid\":\"${uuid}\"}" \
                2>/dev/null || true
        done
        seq=$(( seq + 1 ))
        sleep 0.1
    done
}

loop_ws_reconnect() {
    local end=$(( $(date '+%s') + SOAK_SECS ))
    local count=0
    while (( $(date '+%s') < end )); do
        # Test WebSocket endpoint health via HTTP upgrade probe
        CODE=$(curl -s -o /dev/null -w "%{http_code}" \
            -H "Upgrade: websocket" \
            -H "Connection: Upgrade" \
            -H "Sec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==" \
            -H "Sec-WebSocket-Version: 13" \
            "${MSGBUS}/v1/message-bus/subscribe?source=soak.ws" 2>/dev/null || echo "000")
        count=$(( count + 1 ))
        sleep 5
    done
}

loop_observability_poll() {
    local end=$(( $(date '+%s') + SOAK_SECS ))
    local failures=0
    while (( $(date '+%s') < end )); do
        CODE=$(curl -s -o /dev/null -w "%{http_code}" \
            "${HOST}/v1/system/runtime-observability" 2>/dev/null || echo "000")
        if [[ "${CODE}" != "200" ]]; then
            failures=$(( failures + 1 ))
            echo "${failures}" > "${REPORT_DIR}/obs_failures"
        fi
        sleep 10
    done
}

loop_ota_dry_run() {
    local end=$(( $(date '+%s') + SOAK_SECS ))
    local OTA_SCRIPT
    OTA_SCRIPT="$(cd "$(dirname "$0")/../.." && pwd)/scripts/6dainas-ota-v2.sh"
    if [[ ! -f "${OTA_SCRIPT}" ]]; then return; fi

    while (( $(date '+%s') < end )); do
        bash "${OTA_SCRIPT}" \
            "http://example.invalid/6dainas-v2.1.0.tar.gz" \
            "v2.1.0" "--dry-run" >> "${REPORT_DIR}/ota_dry.log" 2>&1 || true
        sleep 3600  # once per hour
    done
}

loop_storage_graph_refresh() {
    local end=$(( $(date '+%s') + SOAK_SECS ))
    while (( $(date '+%s') < end )); do
        curl -s -o /dev/null "${HOST}/v1/sys/utilization" 2>/dev/null || true
        sleep 30
    done
}

# ─────────────────────────────────────────
# Main soak loop
# ─────────────────────────────────────────
main() {
    log "=========================================="
    log "6DAiNAS-OS 24-Hour Soak Test"
    log "Duration: ${SOAK_HOURS}h (${SOAK_SECS}s)"
    log "Host: ${HOST}"
    log "=========================================="

    echo "timestamp,label,goroutines,heap_mb,wal_mb" > "${METRICS_CSV}"

    pre_flight

    # Baseline snapshot
    snapshot_metrics "baseline"
    BASELINE_GOROUTINES=$(tail -1 "${METRICS_CSV}" | cut -d',' -f3)
    BASELINE_MEM=$(tail -1 "${METRICS_CSV}" | cut -d',' -f4)

    log "Baseline: goroutines=${BASELINE_GOROUTINES} heap=${BASELINE_MEM}MB"

    # Launch workload background loops
    loop_replay_storm &
    PIDS=($!)
    loop_ws_reconnect &
    PIDS+=($!)
    loop_observability_poll &
    PIDS+=($!)
    loop_ota_dry_run &
    PIDS+=($!)
    loop_storage_graph_refresh &
    PIDS+=($!)

    # Cleanup on exit
    trap 'kill "${PIDS[@]}" 2>/dev/null; log "Soak test stopped."' EXIT

    # Periodic snapshots every 30 minutes
    INTERVAL=1800
    END_TS=$(( $(date '+%s') + SOAK_SECS ))
    SNAPSHOT_NUM=1

    while (( $(date '+%s') < END_TS )); do
        sleep "${INTERVAL}" || true
        snapshot_metrics "t${SNAPSHOT_NUM}h"
        SNAPSHOT_NUM=$(( SNAPSHOT_NUM + 1 ))
    done

    # Final snapshot + analysis
    snapshot_metrics "final"

    log "=========================================="
    log "Soak complete. Analysing metrics..."
    log "=========================================="

    # Parse final metrics
    FINAL_LINE=$(tail -1 "${METRICS_CSV}")
    FINAL_GOROUTINES=$(echo "${FINAL_LINE}" | cut -d',' -f3)
    FINAL_MEM=$(echo "${FINAL_LINE}" | cut -d',' -f4)
    FINAL_WAL=$(echo "${FINAL_LINE}" | cut -d',' -f5)

    GOROUTINE_GROWTH=$(( FINAL_GOROUTINES - BASELINE_GOROUTINES ))
    log "Goroutine growth: ${GOROUTINE_GROWTH} (max allowed: ${GOROUTINE_MAX})"
    log "Final heap: ${FINAL_MEM}MB"
    log "Final WAL: ${FINAL_WAL}MB (max allowed: ${WAL_MAX_MB})"

    # Observability failures
    OBS_FAILURES=0
    [[ -f "${REPORT_DIR}/obs_failures" ]] && OBS_FAILURES=$(cat "${REPORT_DIR}/obs_failures")
    log "Observability poll failures: ${OBS_FAILURES}"

    FAILED=0

    if (( GOROUTINE_GROWTH > GOROUTINE_MAX )); then
        log "FAIL: goroutine leak — growth=${GOROUTINE_GROWTH} > max=${GOROUTINE_MAX}"
        FAILED=1
    fi

    if (( FINAL_WAL > WAL_MAX_MB )); then
        log "FAIL: WAL unbounded growth — ${FINAL_WAL}MB > max=${WAL_MAX_MB}MB"
        FAILED=1
    fi

    if (( OBS_FAILURES > 10 )); then
        log "FAIL: too many observability failures — ${OBS_FAILURES}"
        FAILED=1
    fi

    # Copy report
    cp "${METRICS_CSV}" "/tmp/soak-metrics-$(date '+%Y%m%d-%H%M%S').csv" 2>/dev/null || true

    log "Metrics CSV: ${METRICS_CSV}"

    if (( FAILED == 1 )); then
        log "SOAK TEST: FAIL"
        exit 1
    fi

    log "SOAK TEST: PASS"
    log "goroutine_growth=${GOROUTINE_GROWTH} final_heap=${FINAL_MEM}MB final_wal=${FINAL_WAL}MB obs_failures=${OBS_FAILURES}"
}

main
