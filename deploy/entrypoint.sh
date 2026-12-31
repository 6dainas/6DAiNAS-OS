#!/usr/bin/env bash
# entrypoint.sh — 6DAiNAS-OS all-in-one container startup
#
# Startup order mirrors the systemd dependency graph:
#   gateway → message-bus → user-service → core-api
#                                        → storage-service → app-management
#
# Each service is started in the background and we poll its URL file before
# advancing to the next service. This replicates the file-based service
# discovery that the services rely on at runtime.
#
# Graceful shutdown: SIGTERM → SIGINT propagated to all child PIDs, then wait.

set -euo pipefail

# ── Directories ───────────────────────────────────────────────────────────────
# Sourced from shared lib so env-var overrides (SIXDAINAS_*_DIR) work in dev
# and future deploys without changing this file. Defaults to the 6dainas-os
# paths — see docs/Refactor-Planning.md.
# shellcheck disable=SC1091
if [[ -f /scripts/lib/paths.sh ]]; then
    . /scripts/lib/paths.sh
fi
RUNDIR="${SIXDAINAS_RUNTIME_DIR:-/var/run/6dainas-os}"
LOGDIR="${SIXDAINAS_LOG_DIR:-/var/log/6dainas-os}"
LIBDIR="${SIXDAINAS_DATA_DIR:-/var/lib/6dainas-os}"
CFGDIR="${SIXDAINAS_CONFIG_DIR:-/etc/6dainas-os}"

mkdir -p \
    "${RUNDIR}" \
    "${LOGDIR}" \
    "${LIBDIR}/db" \
    "${LIBDIR}/apps" \
    "${LIBDIR}/appstore" \
    "${LIBDIR}/conf" \
    "${LIBDIR}/www" \
    /usr/share/6dainas-os/shell

# ── Config bootstrap (sample → live, volume-mount safe) ──────────────────────
# Only copies when the live file is absent; preserves user-edited configs that
# arrive via the /var/lib/casaos volume mount or a bind-mounted /etc/casaos.

copy_sample() {
    local sample="$1"
    local target="$2"
    if [[ -f "${sample}" && ! -f "${target}" ]]; then
        echo "[entrypoint] Installing default config: ${target}"
        cp "${sample}" "${target}"
    fi
}

copy_sample "${CFGDIR}/gateway.ini.sample"          "${CFGDIR}/gateway.ini"
copy_sample "${CFGDIR}/message-bus.conf.sample"     "${CFGDIR}/message-bus.conf"
copy_sample "${CFGDIR}/user-service.conf.sample"    "${CFGDIR}/user-service.conf"
copy_sample "${CFGDIR}/casaos.conf.sample"          "${CFGDIR}/casaos.conf"
copy_sample "${CFGDIR}/local-storage.conf.sample"   "${CFGDIR}/local-storage.conf"
copy_sample "${CFGDIR}/app-management.conf.sample"  "${CFGDIR}/app-management.conf"

# ── PID tracking ─────────────────────────────────────────────────────────────
declare -a SERVICE_PIDS=()

# ── Graceful shutdown handler ─────────────────────────────────────────────────
shutdown() {
    echo ""
    echo "[entrypoint] Caught SIGTERM/SIGINT — stopping all services..."
    # Send SIGTERM to children in reverse start order (best-effort)
    local pid
    for pid in "${SERVICE_PIDS[@]}"; do
        if kill -0 "${pid}" 2>/dev/null; then
            echo "[entrypoint] Sending SIGTERM to PID ${pid}"
            kill -TERM "${pid}" 2>/dev/null || true
        fi
    done
    # Give services up to 10 s to exit cleanly
    local waited=0
    while [[ ${waited} -lt 10 ]]; do
        local still_running=0
        for pid in "${SERVICE_PIDS[@]}"; do
            kill -0 "${pid}" 2>/dev/null && still_running=$(( still_running + 1 )) || true
        done
        [[ ${still_running} -eq 0 ]] && break
        sleep 1
        waited=$(( waited + 1 ))
    done
    # Force-kill stragglers
    for pid in "${SERVICE_PIDS[@]}"; do
        kill -0 "${pid}" 2>/dev/null && kill -KILL "${pid}" 2>/dev/null || true
    done
    echo "[entrypoint] All services stopped."
    exit 0
}

trap shutdown SIGTERM SIGINT

# ── Helper: start a service ───────────────────────────────────────────────────
# Usage: start_service <label> <binary> [args...]
start_service() {
    local label="$1"; shift
    local binary="$1"; shift
    echo "[entrypoint] Starting ${label} ..."
    # Redirect stdout/stderr to per-service log file and also to our stdout
    "${binary}" "$@" >> "${LOGDIR}/${label}.log" 2>&1 &
    local pid=$!
    SERVICE_PIDS+=("${pid}")
    echo "[entrypoint] ${label} started (PID ${pid})"
}

# ── Helper: wait for a URL file ───────────────────────────────────────────────
# Usage: wait_urlfile <filename> [timeout_seconds]
wait_urlfile() {
    local filename="$1"
    local timeout="${2:-30}"
    local elapsed=0
    local filepath="${RUNDIR}/${filename}"
    echo "[entrypoint] Waiting for ${filepath} (timeout ${timeout}s)..."
    while [[ ! -s "${filepath}" ]]; do
        if [[ ${elapsed} -ge ${timeout} ]]; then
            echo "[entrypoint] ERROR: ${filepath} not created within ${timeout}s" >&2
            # The caller goes on: some services still work in degraded mode
            return 1
        fi
        sleep 1
        elapsed=$(( elapsed + 1 ))
    done
    echo "[entrypoint] ${filepath} ready ($(cat "${filepath}" 2>/dev/null || echo '?'))"
}

# ── Helper: wait for an HTTP probe ───────────────────────────────────────────
# Usage: wait_http <url> [timeout_seconds]
wait_http() {
    local url="$1"
    local timeout="${2:-30}"
    local elapsed=0
    echo "[entrypoint] Probing ${url} ..."
    while ! curl -sf -o /dev/null --max-time 2 "${url}" 2>/dev/null; do
        if [[ ${elapsed} -ge ${timeout} ]]; then
            echo "[entrypoint] WARN: ${url} not reachable within ${timeout}s" >&2
            return 1
        fi
        sleep 1
        elapsed=$(( elapsed + 1 ))
    done
    echo "[entrypoint] ${url} is up"
}

# ── Startup sequence ──────────────────────────────────────────────────────────

# 1. Gateway — binds port 80 and writes management.url to RUNDIR
start_service "gateway" /usr/bin/6dainas-gateway
wait_urlfile "management.url" 30 || true

# 2. Message-bus — inter-service event system; all other services subscribe to it
start_service "message-bus" /usr/bin/6dainas-message-bus -c "${CFGDIR}/message-bus.conf"
wait_urlfile "message-bus.url" 30 || true

# 3. User-service — authentication; core-api depends on it for session validation
start_service "user-service" /usr/bin/6dainas-user-service -c "${CFGDIR}/user-service.conf"
wait_urlfile "user-service.url" 30 || true

# 4. Core-api — main CasaOS API; depends on message-bus and user-service
start_service "core-api" /usr/bin/6dainas -c "${CFGDIR}/casaos.conf"
wait_urlfile "casaos.url" 30 || true

# 5. Storage-service — disk/mount management; depends on core-api being up
#    Run -init first (equivalent to casaos-local-storage-first.service) to
#    perform one-time DB migrations, then start the main process.
echo "[entrypoint] Running storage-service init migration..."
/usr/bin/6dainas-local-storage -init >> "${LOGDIR}/storage-service-init.log" 2>&1 || true
start_service "storage-service" /usr/bin/6dainas-local-storage -c "${CFGDIR}/local-storage.conf"
wait_urlfile "local-storage.url" 30 || true

# 6. App-management — app store and container lifecycle management
#    Requires Docker socket at /var/run/docker.sock; degrades gracefully if absent.
if [[ -S /var/run/docker.sock ]]; then
    start_service "app-management" /usr/bin/6dainas-app-management -c "${CFGDIR}/app-management.conf"
    wait_urlfile "app-management.url" 30 || true
else
    echo "[entrypoint] WARN: /var/run/docker.sock not found — app-management will not start"
    echo "[entrypoint] Mount the Docker socket with: -v /var/run/docker.sock:/var/run/docker.sock"
fi

echo ""
echo "[entrypoint] ==========================================="
echo "[entrypoint] 6DAiNAS-OS is up — http://localhost:80"
echo "[entrypoint] ==========================================="
echo ""

# ── Keep container alive and wait for any child to exit ──────────────────────
# If any service crashes, log it and continue (dev mode — don't exit the container).
while true; do
    for i in "${!SERVICE_PIDS[@]}"; do
        pid="${SERVICE_PIDS[$i]}"
        if ! kill -0 "${pid}" 2>/dev/null; then
            echo "[entrypoint] WARN: service PID ${pid} exited unexpectedly"
            unset 'SERVICE_PIDS[$i]'
        fi
    done
    # Compact the array after potential unsets
    SERVICE_PIDS=("${SERVICE_PIDS[@]+"${SERVICE_PIDS[@]}"}")
    sleep 5
done
