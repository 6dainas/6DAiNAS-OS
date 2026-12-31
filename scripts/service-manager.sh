#!/usr/bin/env bash
# service-manager.sh — 6DAiNAS-OS service lifecycle manager
# Usage: service-manager.sh {build|start|stop|restart|status|logs [service]}

set -euo pipefail

# shellcheck disable=SC1091
. "$(dirname "${BASH_SOURCE[0]}")/lib/paths.sh"

BASEDIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SERVICES_DIR="$BASEDIR/services"
RUNDIR="${SIXDAINAS_RUNTIME_DIR}"
LOGDIR="${SIXDAINAS_LOG_DIR}"
DBDIR="${SIXDAINAS_DB_DIR}"
CONFDIR="${SIXDAINAS_CONFIG_DIR}"
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

# --- color helpers ---
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
CYAN='\033[0;36m'
BOLD='\033[1m'
RESET='\033[0m'

log_info()  { printf "${CYAN}[INFO]${RESET}  %s\n" "$*"; }
log_ok()    { printf "${GREEN}[OK]${RESET}    %s\n" "$*"; }
log_warn()  { printf "${YELLOW}[WARN]${RESET}  %s\n" "$*"; }
log_error() { printf "${RED}[ERROR]${RESET} %s\n" "$*" >&2; }

# --- service definitions (startup order matters) ---
# Format: "name|binary|pid-file|url-file|log-file|conf-sample"
declare -a SERVICE_DEFS=(
  "gateway|6dainas-gateway|gateway.pid|management.url|gateway.log|$SERVICES_DIR/gateway/build/sysroot/etc/6dainas-os/gateway.ini.sample"
  "message-bus|6dainas-message-bus|message-bus.pid|message-bus.url|message-bus.log|$SERVICES_DIR/message-bus/build/sysroot/etc/6dainas-os/message-bus.conf.sample"
  "user-service|6dainas-user-service|user-service.pid|user-service.url|user-service.log|$SERVICES_DIR/user-service/build/sysroot/etc/6dainas-os/user-service.conf.sample"
  "core-api|6dainas|casaos.pid|casaos.url|core-api.log|$SERVICES_DIR/core-api/build/sysroot/etc/6dainas-os/casaos.conf.sample"
  "storage-service|6dainas-local-storage|local-storage.pid|local-storage.url|storage-service.log|$SERVICES_DIR/storage-service/build/sysroot/etc/6dainas-os/local-storage.conf.sample"
  "app-management|6dainas-app-management|app-management.pid|app-management.url|app-management.log|$SERVICES_DIR/app-management/build/sysroot/etc/6dainas-os/app-management.conf.sample"
)

# Reverse order for shutdown
declare -a SERVICE_DEFS_REVERSED=(
  "app-management|6dainas-app-management|app-management.pid|app-management.url|app-management.log|"
  "storage-service|6dainas-local-storage|local-storage.pid|local-storage.url|storage-service.log|"
  "core-api|6dainas|casaos.pid|casaos.url|core-api.log|"
  "user-service|6dainas-user-service|user-service.pid|user-service.url|user-service.log|"
  "message-bus|6dainas-message-bus|message-bus.pid|message-bus.url|message-bus.log|"
  "gateway|6dainas-gateway|gateway.pid|management.url|gateway.log|"
)

# --- helpers ---

ensure_dirs() {
  log_info "Ensuring required directories exist..."
  local dirs=("$RUNDIR" "$LOGDIR" "$DBDIR" "$CONFDIR")
  for d in "${dirs[@]}"; do
    if [[ ! -d "$d" ]]; then
      mkdir -p "$d"
      log_ok "Created $d"
    fi
  done
}

copy_configs() {
  log_info "Checking configuration files..."
  local -A conf_map=(
    [gateway]="gateway.ini"
    [message-bus]="message-bus.conf"
    [user-service]="user-service.conf"
    [core-api]="casaos.conf"
    [storage-service]="local-storage.conf"
    [app-management]="app-management.conf"
  )

  for def in "${SERVICE_DEFS[@]}"; do
    IFS='|' read -r name binary pid_file url_file log_file conf_sample <<< "$def"
    local conf_file="$CONFDIR/${conf_map[$name]:-${name}.conf}"
    if [[ ! -f "$conf_file" && -f "$conf_sample" ]]; then
      cp "$conf_sample" "$conf_file"
      log_ok "Installed config: $conf_file"
    fi
  done
}

clean_stale_urls() {
  log_info "Cleaning stale URL files..."
  local url_files=("management.url" "message-bus.url" "user-service.url" "casaos.url" "local-storage.url" "app-management.url" "static.url" "routes.json" "message-bus.db")
  for f in "${url_files[@]}"; do
    if [[ -f "$RUNDIR/$f" ]]; then
      rm -f "$RUNDIR/$f"
      log_info "Removed stale: $RUNDIR/$f"
    fi
  done
}

# Wait for a URL file to appear (timeout in seconds)
wait_for_url() {
  local url_file="$RUNDIR/$1"
  local timeout="${2:-30}"
  local elapsed=0

  while [[ ! -f "$url_file" || ! -s "$url_file" ]]; do
    if (( elapsed >= timeout )); then
      return 1
    fi
    sleep 1
    elapsed=$(( elapsed + 1 ))
  done
  return 0
}

# Return PID for a running service binary (by process name match)
get_pid() {
  local binary="$1"
  pgrep -f "^$SERVICES_DIR/[a-z-]*/bin/$binary( |\$)" 2>/dev/null | head -1 || true
}

# Build one service from source into services/<name>/bin (not tracked in git)
build_service() {
  local name="$1"
  local binary="$2"

  if ! command -v go >/dev/null 2>&1; then
    log_error "Go is needed to build $name: install the version in go.work, then run '$(basename "$0") build'"
    return 1
  fi
  log_info "Building $name from source..."
  (cd "$BASEDIR" && CGO_ENABLED=0 go build -o "$SERVICES_DIR/$name/bin/$binary" "./services/$name") || return 1
  log_ok "Built $SERVICES_DIR/$name/bin/$binary"
}

# Start a single service
start_service() {
  local name="$1"
  local binary="$2"
  local pid_file="$3"
  local url_file="$4"
  local log_file="$5"

  local bin_path="$SERVICES_DIR/$name/bin/$binary"

  if [[ ! -f "$bin_path" ]]; then
    build_service "$name" "$binary" || return 1
  fi

  local existing_pid
  existing_pid=$(get_pid "$binary")
  if [[ -n "$existing_pid" ]]; then
    log_warn "$name already running (PID $existing_pid) — skipping"
    return 0
  fi

  log_info "Starting $name..."
  # Remove stale URL file for this service specifically
  [[ -f "$RUNDIR/$url_file" ]] && rm -f "$RUNDIR/$url_file"

  nohup "$bin_path" >> "$LOGDIR/$log_file" 2>&1 &
  local pid=$!
  echo "$pid" > "$RUNDIR/$pid_file"
  log_info "$name started with PID $pid, waiting for URL file..."

  if wait_for_url "$url_file" 30; then
    log_ok "$name is ready (URL: $(cat "$RUNDIR/$url_file" 2>/dev/null))"
  else
    log_warn "$name started but URL file ($url_file) did not appear within 30s"
    log_warn "Check logs: $LOGDIR/$log_file"
  fi
}

# Stop a single service by name
stop_service() {
  local name="$1"
  local binary="$2"
  local pid_file="$3"

  local pid=""

  # Try PID file first
  if [[ -f "$RUNDIR/$pid_file" ]]; then
    pid=$(cat "$RUNDIR/$pid_file" 2>/dev/null)
  fi

  # Fall back to pgrep if PID file missing or stale
  if [[ -z "$pid" ]] || ! kill -0 "$pid" 2>/dev/null; then
    pid=$(get_pid "$binary")
  fi

  if [[ -z "$pid" ]]; then
    log_warn "$name is not running"
    [[ -f "$RUNDIR/$pid_file" ]] && rm -f "$RUNDIR/$pid_file"
    return 0
  fi

  log_info "Stopping $name (PID $pid)..."
  kill -TERM "$pid" 2>/dev/null || true

  local elapsed=0
  while kill -0 "$pid" 2>/dev/null; do
    if (( elapsed >= 10 )); then
      log_warn "$name did not stop gracefully — sending SIGKILL"
      kill -KILL "$pid" 2>/dev/null || true
      break
    fi
    sleep 1
    elapsed=$(( elapsed + 1 ))
  done

  rm -f "$RUNDIR/$pid_file"
  log_ok "$name stopped"
}

cmd_build() {
  for def in "${SERVICE_DEFS[@]}"; do
    IFS='|' read -r name binary _rest <<< "$def"
    build_service "$name" "$binary"
  done
}

cmd_start() {
  ensure_dirs
  copy_configs
  clean_stale_urls
  printf "\n${BOLD}Starting 6DAiNAS-OS services...${RESET}\n\n"

  for def in "${SERVICE_DEFS[@]}"; do
    IFS='|' read -r name binary pid_file url_file log_file conf_sample <<< "$def"
    start_service "$name" "$binary" "$pid_file" "$url_file" "$log_file"
  done

  printf "\n"
  log_ok "All services started. Run 'status' to verify."
}

cmd_stop() {
  printf "\n${BOLD}Stopping 6DAiNAS-OS services...${RESET}\n\n"

  for def in "${SERVICE_DEFS_REVERSED[@]}"; do
    IFS='|' read -r name binary pid_file url_file log_file _rest <<< "$def"
    stop_service "$name" "$binary" "$pid_file"
  done

  # Clean up URL files after full stop
  clean_stale_urls 2>/dev/null || true
  printf "\n"
  log_ok "All services stopped."
}

cmd_restart() {
  cmd_stop
  sleep 1
  cmd_start
}

cmd_status() {
  exec "$SCRIPT_DIR/healthcheck.sh"
}

cmd_logs() {
  local service="${1:-}"

  if [[ -z "$service" ]]; then
    # Tail all service logs with prefixes via multitail or fallback
    log_info "Tailing all service logs (Ctrl-C to stop)..."
    exec "$SCRIPT_DIR/log-viewer.sh" follow
  else
    exec "$SCRIPT_DIR/log-viewer.sh" service "$service"
  fi
}

usage() {
  printf "Usage: %s {build|start|stop|restart|status|logs [service]}\n" "$(basename "$0")"
  printf "\n"
  printf "  build          Build all service binaries from source (needs Go)\n"
  printf "  start          Start all services in dependency order (builds missing binaries)\n"
  printf "  stop           Stop all services gracefully (reverse order)\n"
  printf "  restart        Stop then start all services\n"
  printf "  status         Show service health (runs healthcheck.sh)\n"
  printf "  logs           Tail all service logs with color prefixes\n"
  printf "  logs SERVICE   Tail a specific service log\n"
  printf "\n"
  printf "Services: gateway, message-bus, user-service, core-api, storage-service, app-management\n"
}

# --- main dispatch ---
CMD="${1:-}"
shift || true

case "$CMD" in
  build)   cmd_build ;;
  start)   cmd_start ;;
  stop)    cmd_stop ;;
  restart) cmd_restart ;;
  status)  cmd_status ;;
  logs)    cmd_logs "${1:-}" ;;
  help|--help|-h) usage ;;
  *)
    log_error "Unknown command: '${CMD:-<none>}'"
    usage
    exit 1
    ;;
esac
