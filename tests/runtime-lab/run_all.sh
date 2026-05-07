#!/usr/bin/env bash
# 6DAiNAS-OS Runtime Test Lab — orchestrator (v2.2.0 Sprint.33)
#
# Runs all runtime-lab test suites and aggregates results.
# Each suite script exits 0 on pass, non-zero on failure.
# Sprint.32 chaos tests (kill-*) require root (sudo) to control systemctl.
#
# Usage:
#   tests/runtime-lab/run_all.sh [--verbose]
#   sudo tests/runtime-lab/run_all.sh [--verbose]   # to include chaos kill tests

set -euo pipefail

VERBOSE="${1:-}"
PASS=0
FAIL=0
SKIP=0
RESULTS=()

LAB_DIR="$(cd "$(dirname "$0")" && pwd)"

log() { echo "[lab] $*"; }

run_suite() {
    local name="$1"
    local script="$2"

    if [[ ! -x "${script}" ]]; then
        log "SKIP  ${name} (not executable)"
        SKIP=$(( SKIP + 1 ))
        RESULTS+=("SKIP  ${name}")
        return
    fi

    log "RUN   ${name}"
    if [[ "${VERBOSE}" == "--verbose" ]]; then
        if bash "${script}"; then
            log "PASS  ${name}"
            PASS=$(( PASS + 1 ))
            RESULTS+=("PASS  ${name}")
        else
            log "FAIL  ${name}"
            FAIL=$(( FAIL + 1 ))
            RESULTS+=("FAIL  ${name}")
        fi
    else
        local output
        if output=$(bash "${script}" 2>&1); then
            PASS=$(( PASS + 1 ))
            RESULTS+=("PASS  ${name}")
        else
            log "FAIL  ${name}"
            echo "${output}" | tail -5
            FAIL=$(( FAIL + 1 ))
            RESULTS+=("FAIL  ${name}")
        fi
    fi
}

log "6DAiNAS-OS Runtime Test Lab — starting"
log "======================================="

run_suite "event-dedup"         "${LAB_DIR}/test_event_dedup.sh"
run_suite "ws-reconnect"        "${LAB_DIR}/test_ws_reconnect.sh"
run_suite "ota-rollback"        "${LAB_DIR}/test_ota_rollback.sh"
run_suite "storage-graph"       "${LAB_DIR}/test_storage_graph.sh"
run_suite "observability"       "${LAB_DIR}/test_observability.sh"
run_suite "rbac-engine"         "${LAB_DIR}/test_rbac_engine.sh"
run_suite "kernel-lifecycle"    "${LAB_DIR}/test_kernel_lifecycle.sh"
run_suite "replay-durable"      "${LAB_DIR}/test_replay_durable.sh"

# Sprint.32 — Runtime Survivability chaos tests (require root for systemctl)
run_suite "chaos-kill-message-bus" "${LAB_DIR}/test_kill_message_bus.sh"
run_suite "chaos-kill-rclone"      "${LAB_DIR}/test_kill_rclone.sh"
run_suite "chaos-kill-gateway"     "${LAB_DIR}/test_kill_gateway.sh"
run_suite "sqlite-contention"      "${LAB_DIR}/test_sqlite_contention.sh"

# Sprint.33 — Frontend Runtime Hardening resilience tests (no root required)
run_suite "frontend-resilience"    "${LAB_DIR}/test_frontend_resilience.sh"

log "======================================="
log "Results:"
for r in "${RESULTS[@]}"; do
    log "  ${r}"
done
log "  PASS: ${PASS} | FAIL: ${FAIL} | SKIP: ${SKIP}"

if (( FAIL > 0 )); then
    log "Runtime Lab FAILED"
    exit 1
fi
log "Runtime Lab PASSED"
