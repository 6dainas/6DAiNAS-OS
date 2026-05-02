#!/usr/bin/env bash
# 6DAiNAS-OS — local build & run helper
# Usage:
#   ./build_all.sh            build all services + UI
#   ./build_all.sh services   build Go services only
#   ./build_all.sh ui         build UI only
#   ./build_all.sh run        build + install locally + start via systemd
#   ./build_all.sh stop       stop all services
#   ./build_all.sh status     show service status
#   ./build_all.sh logs       tail all service logs

set -euo pipefail
cd "$(dirname "$0")"

GREEN='\033[0;32m'; YELLOW='\033[1;33m'; RED='\033[0;31m'; NC='\033[0m'
step() { echo -e "\n${GREEN}▶ $*${NC}"; }
info() { echo -e "  ${GREEN}✓${NC} $*"; }
warn() { echo -e "  ${YELLOW}!${NC} $*"; }
fail() { echo -e "  ${RED}✗${NC} $*" >&2; }

OUT_DIR="$(pwd)/dist"
SERVICES=(gateway message-bus user-service app-management main)

# ── Build Go services ────────────────────────────────────────────────────────
build_services() {
  step "Building Go services → ${OUT_DIR}/bin/"
  mkdir -p "${OUT_DIR}/bin"

  # Sync workspace (ensures go.work.sum is up-to-date, no network auth needed)
  go work sync 2>/dev/null || true

  COMMIT=$(git rev-parse --short HEAD 2>/dev/null || echo dev)
  FAILED=()
  for svc in "${SERVICES[@]}"; do
    if [ ! -d "services/${svc}" ]; then
      warn "services/$svc not found, skipping"
      continue
    fi
    echo -n "  Building 6dainas-${svc}... "
    go build -trimpath \
      -ldflags="-s -w -X main.commit=${COMMIT}" \
      -o "${OUT_DIR}/bin/6dainas-${svc}" \
      "./services/${svc}" \
    && info "6dainas-${svc}" || { fail "6dainas-${svc} FAILED"; FAILED+=("$svc"); }
  done

  if [ ${#FAILED[@]} -gt 0 ]; then
    echo ""
    warn "Failed services: ${FAILED[*]}"
    warn "Run 'go build ./services/<svc>' from repo root for details"
    return 1
  fi
  step "All services built successfully"
  ls -lh "${OUT_DIR}/bin/"
}

# ── Build UI ─────────────────────────────────────────────────────────────────
build_ui() {
  step "Building UI → ui/dist/"
  cd ui
  if ! command -v pnpm &>/dev/null; then
    warn "pnpm not found — installing"
    npm install -g pnpm@9
  fi
  pnpm install
  pnpm build
  cd ..
  info "UI built: ui/dist/"
}

# ── Install locally (requires sudo) ──────────────────────────────────────────
install_local() {
  [[ $EUID -ne 0 ]] && { warn "Local install needs sudo — run: sudo ./build_all.sh run"; exit 1; }

  step "Installing binaries to /usr/bin/"
  for bin in "${OUT_DIR}"/bin/6dainas-*; do
    install -m 0755 "$bin" /usr/bin/
    info "$(basename "$bin")"
  done

  step "Installing systemd units"
  for f in systemd/*.service; do
    install -m 0644 "$f" /etc/systemd/system/
    info "$(basename "$f")"
  done

  step "Seeding config (first-time only)"
  mkdir -p /etc/6dainas /var/lib/6dainas /var/log/6dainas /var/run/6dainas
  for svc in "${SERVICES[@]}"; do
    find "services/${svc}/build/sysroot/etc" -name "*.sample" 2>/dev/null | while read -r sample; do
      dest="/etc/6dainas/$(basename "$sample")"
      live="${dest%.sample}"
      install -m 0644 "$sample" "$dest"
      [ ! -f "$live" ] && install -m 0644 "$sample" "$live" && info "Created $live"
    done
  done

  systemctl daemon-reload
}

# ── Start / stop / status / logs ─────────────────────────────────────────────
start_services() {
  step "Starting services"
  # gateway must start first — it writes management.url which all others read
  for svc in 6dainas-gateway 6dainas-message-bus 6dainas-user-service 6dainas-app-management 6dainas-main; do
    systemctl start "${svc}.service" && info "${svc}: started" || warn "${svc}: failed"
    sleep 1
  done
}

stop_services() {
  step "Stopping services"
  # stop in reverse dependency order
  for svc in 6dainas-main 6dainas-app-management 6dainas-user-service 6dainas-message-bus 6dainas-gateway; do
    systemctl stop "${svc}.service" 2>/dev/null && info "${svc}: stopped" || true
  done
}

show_status() {
  echo ""
  for svc in 6dainas-message-bus 6dainas-user-service 6dainas-app-management 6dainas-main 6dainas-gateway; do
    STATUS=$(systemctl is-active "${svc}.service" 2>/dev/null || echo "not-found")
    if   [ "$STATUS" = "active" ];    then echo -e "  ${GREEN}●${NC} ${svc}: ${STATUS}"
    elif [ "$STATUS" = "not-found" ]; then echo -e "  ${YELLOW}●${NC} ${svc}: ${STATUS}"
    else                                   echo -e "  ${RED}●${NC} ${svc}: ${STATUS}"
    fi
  done
  echo ""
}

tail_logs() {
  step "Tailing all 6dainas service logs (Ctrl+C to stop)"
  journalctl -f -u "6dainas-gateway" -u "6dainas-main" \
    -u "6dainas-user-service" -u "6dainas-app-management" \
    -u "6dainas-message-bus"
}

# ── Test endpoints ───────────────────────────────────────────────────────────
test_endpoints() {
  step "Smoke-testing API endpoints"
  BASE="http://localhost"
  check() {
    local label=$1; local url=$2
    code=$(curl -so /dev/null -w "%{http_code}" "$url" 2>/dev/null || echo "000")
    if [[ "$code" =~ ^(200|301|302|401) ]]; then
      info "${label}: HTTP ${code}"
    else
      warn "${label}: HTTP ${code} (expected 200/301/401)"
    fi
  }
  check "UI"             "${BASE}/"
  check "User API"       "${BASE}/v1/users/status"
  check "App Mgmt API"   "${BASE}/v2/app_management/info"
  check "Message Bus"    "${BASE}/v2/message_bus/socket.io/"
}

# ── Dispatch ─────────────────────────────────────────────────────────────────
CMD="${1:-all}"
case "$CMD" in
  all)
    build_services
    build_ui
    ;;
  services)
    build_services
    ;;
  ui)
    build_ui
    ;;
  run)
    build_services
    install_local
    start_services
    show_status
    ;;
  stop)
    stop_services
    ;;
  status)
    show_status
    ;;
  logs)
    tail_logs
    ;;
  test)
    test_endpoints
    ;;
  *)
    echo "Usage: $0 [all|services|ui|run|stop|status|logs|test]"
    exit 1
    ;;
esac
