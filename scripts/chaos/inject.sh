#!/usr/bin/env bash
# 6DAiNAS-OS Chaos Engineering: Fault Injector (v2.0.0 Sprint.27)
#
# Injects controllable failure modes into the 6DAiNAS-OS runtime for
# resilience testing. All injections are logged and auto-reversed after
# the specified duration.
#
# Supported fault types:
#   latency     — add artificial network delay (tc netem)
#   packetloss  — inject random packet loss
#   kill-svc    — SIGTERM a named service (it should restart via systemd)
#   oom         — eat memory until OOM killer fires (requires cgroups)
#   disk-full   — fill /tmp with a 1GB sparse file
#   cpu-stress  — spawn N CPU-burning workers
#
# Usage:
#   chaos/inject.sh <fault_type> [options]
#
# Examples:
#   chaos/inject.sh latency 200ms 30s eth0
#   chaos/inject.sh packetloss 5% 60s eth0
#   chaos/inject.sh kill-svc 6dainas-message-bus 5
#   chaos/inject.sh cpu-stress 4 30s
#   chaos/inject.sh disk-full 30s

set -euo pipefail

FAULT="${1:?Usage: $0 <fault_type> [options]}"
LOG_TAG="6dainas-chaos"

log()  { logger -t "${LOG_TAG}" "$*"; echo "[CHAOS] $*"; }
fail() { log "FATAL: $*"; exit 1; }

cleanup_latency() {
    local iface="$1"
    log "Reverting latency injection on ${iface}"
    tc qdisc del dev "${iface}" root netem 2>/dev/null || true
}

cleanup_disk() {
    local tmpfile="$1"
    log "Removing disk fill file ${tmpfile}"
    rm -f "${tmpfile}"
}

case "${FAULT}" in

latency)
    DELAY="${2:-100ms}"
    DURATION="${3:-30s}"
    IFACE="${4:-eth0}"
    log "Injecting ${DELAY} latency on ${IFACE} for ${DURATION}"
    trap "cleanup_latency ${IFACE}" EXIT
    tc qdisc add dev "${IFACE}" root netem delay "${DELAY}" || \
        fail "tc netem failed — is iproute2 installed and are you root?"
    sleep "$(echo "${DURATION}" | tr -d 's')"
    ;;

packetloss)
    LOSS="${2:-5%}"
    DURATION="${3:-30s}"
    IFACE="${4:-eth0}"
    log "Injecting ${LOSS} packet loss on ${IFACE} for ${DURATION}"
    trap "cleanup_latency ${IFACE}" EXIT
    tc qdisc add dev "${IFACE}" root netem loss "${LOSS}" || \
        fail "tc netem failed"
    sleep "$(echo "${DURATION}" | tr -d 's')"
    ;;

kill-svc)
    SVC="${2:?kill-svc requires service name}"
    WAIT_RESTART="${3:-5}"
    log "Killing service ${SVC} (expecting systemd restart within ${WAIT_RESTART}s)"
    systemctl kill --signal=SIGTERM "${SVC}" || fail "systemctl kill failed for ${SVC}"
    sleep "${WAIT_RESTART}"
    if systemctl is-active --quiet "${SVC}"; then
        log "Service ${SVC} recovered OK"
    else
        log "WARNING: ${SVC} did not restart within ${WAIT_RESTART}s"
        exit 1
    fi
    ;;

cpu-stress)
    WORKERS="${2:-2}"
    DURATION="${3:-30s}"
    log "Spawning ${WORKERS} CPU stress workers for ${DURATION}"
    for (( i=0; i<WORKERS; i++ )); do
        yes > /dev/null &
    done
    STRESS_PIDS=$(jobs -p)
    trap "kill ${STRESS_PIDS} 2>/dev/null || true" EXIT
    sleep "$(echo "${DURATION}" | tr -d 's')"
    kill ${STRESS_PIDS} 2>/dev/null || true
    log "CPU stress workers stopped"
    ;;

disk-full)
    DURATION="${2:-30s}"
    TMPFILE="/tmp/chaos-diskfill-$$"
    log "Filling disk with 1GB sparse file at ${TMPFILE} for ${DURATION}"
    trap "cleanup_disk ${TMPFILE}" EXIT
    dd if=/dev/zero of="${TMPFILE}" bs=1M count=1024 2>/dev/null || true
    sleep "$(echo "${DURATION}" | tr -d 's')"
    ;;

list)
    echo "Available fault types: latency, packetloss, kill-svc, cpu-stress, disk-full"
    ;;

*)
    fail "Unknown fault type '${FAULT}'. Run '$0 list' to see available types."
    ;;
esac

log "Chaos injection '${FAULT}' complete — runtime reverted"
