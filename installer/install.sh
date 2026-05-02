#!/usr/bin/env bash
# 6DAiNAS-OS Installer (Stable)
# Usage:
#   curl -fsSL https://get.6dainas.cloud | sudo bash
#   OR
#   sudo bash install.sh [version]

# ── Branding ────────────────────────────────────────────────────────────────
echo -e "\n Installing 6DAiNAS OS (by PMPKSAMY)\n"

set -euo pipefail

# ── Colors ──────────────────────────────────────────────────────────────────
RED='\033[0;31m'; GREEN='\033[0;32m'; YELLOW='\033[1;33m'; NC='\033[0m'
info()  { echo -e "${GREEN}[INFO]${NC}  $*"; }
warn()  { echo -e "${YELLOW}[WARN]${NC}  $*"; }
error() { echo -e "${RED}[ERROR]${NC} $*" >&2; exit 1; }
step()  { echo -e "\n${GREEN}▶ $*${NC}"; }

# ── Root check ──────────────────────────────────────────────────────────────
[[ $EUID -ne 0 ]] && error "Run with: sudo bash install.sh"

# ── Parameters ──────────────────────────────────────────────────────────────
VERSION="${1:-latest}"
REPO="iampmpksamy/6dainas-os"
BASE_URL="https://github.com/${REPO}/releases"
TMP_DIR="/tmp/6dainas-install"

# ── Services (startup order) ─────────────────────────────────────────────────
# Gateway MUST start first — it writes management.url which all other services
# read via external.NewManagementService(). Message-bus second for event routing.
SERVICES=(
  "6dainas-gateway"
  "6dainas-message-bus"
  "6dainas-user-service"
  "6dainas-app-management"
  "6dainas-main"
)

# ── Paths ───────────────────────────────────────────────────────────────────
BIN_DIR="/usr/bin"
CONF_DIR="/etc/6dainas"
SYSTEMD_DIR="/etc/systemd/system"
DATA_DIR="/var/lib/6dainas"
LOG_DIR="/var/log/6dainas"
RUN_DIR="/var/run/6dainas"

# ── User data storage ────────────────────────────────────────────────────────
USER_DATA_DIR="/DATA"

# ────────────────────────────────────────────────────────────────────────────

step "Resolving version"

if [ "$VERSION" = "latest" ]; then
  LATEST_TAG=$(curl -fsSL "https://api.github.com/repos/${REPO}/releases/latest" \
    2>/dev/null | grep '"tag_name"' | sed -E 's/.*"([^"]+)".*/\1/' || echo "")
  if [ -z "$LATEST_TAG" ]; then
    warn "Could not fetch latest version from GitHub — falling back to v1.0.0"
    VERSION="v1.0.0"
  else
    VERSION="$LATEST_TAG"
  fi
fi

DOWNLOAD_URL="${BASE_URL}/download/${VERSION}/6dainas-${VERSION}.tar.gz"
info "Using version: ${VERSION}"
info "Download: ${DOWNLOAD_URL}"

# ── Reinstall detection ─────────────────────────────────────────────────────
if [ -f "/usr/bin/6dainas-main" ]; then
  warn "6DAiNAS already installed. Reinstalling..."
fi

# ── Download ────────────────────────────────────────────────────────────────
step "Downloading package"
rm -rf "$TMP_DIR"
mkdir -p "$TMP_DIR"

curl -fL --progress-bar "$DOWNLOAD_URL" -o "$TMP_DIR/pkg.tar.gz" \
  || error "Download failed"

# ── Extract ─────────────────────────────────────────────────────────────────
step "Extracting"
tar -xzf "$TMP_DIR/pkg.tar.gz" -C "$TMP_DIR"

[ -d "$TMP_DIR/usr" ] || error "Invalid package: missing usr/"
[ -d "$TMP_DIR/etc" ] || warn "No etc/ found in package"

# ── Prepare system directories ───────────────────────────────────────────────
step "Preparing system directories"
install -d -m 0755 "$CONF_DIR"
install -d -m 0755 "$DATA_DIR"/{db,apps,appstore}
install -d -m 0755 "$LOG_DIR"
install -d -m 0755 "$RUN_DIR"

# ── Create user data storage directories ─────────────────────────────────────
step "Creating user data storage"
install -d -m 0755 "$USER_DATA_DIR"
install -d -m 0755 "$USER_DATA_DIR/Documents"
install -d -m 0755 "$USER_DATA_DIR/Downloads"
install -d -m 0755 "$USER_DATA_DIR/Media"
chmod -R 755 "$USER_DATA_DIR"
info "Storage directories created: $USER_DATA_DIR/{Documents,Downloads,Media}"

# ── Install binaries ────────────────────────────────────────────────────────
step "Installing binaries"
if [ -d "$TMP_DIR/usr/bin" ]; then
  install -m 0755 "$TMP_DIR"/usr/bin/6dainas-* "$BIN_DIR/" || warn "No binaries"
fi

# ── Install systemd ─────────────────────────────────────────────────────────
step "Installing systemd services"
if ls "$TMP_DIR/etc/systemd/system/"*.service >/dev/null 2>&1; then
  install -m 0644 "$TMP_DIR"/etc/systemd/system/*.service "$SYSTEMD_DIR/"
else
  warn "No systemd files found"
fi

# ── Configs (safe mode) ─────────────────────────────────────────────────────
step "Installing configs"

for sample in "$TMP_DIR"/etc/6dainas/*.sample; do
  [ -f "$sample" ] || continue
  dest="$CONF_DIR/$(basename "$sample")"
  live="${dest%.sample}"

  install -m 0644 "$sample" "$dest"

  if [ ! -f "$live" ]; then
    install -m 0644 "$sample" "$live"
    info "Created config: $live"
  else
    info "Config exists: $live"
  fi
done

if [ -f "$TMP_DIR/etc/6dainas/env" ] && [ ! -f "$CONF_DIR/env" ]; then
  install -m 0644 "$TMP_DIR/etc/6dainas/env" "$CONF_DIR/env"
fi

# ── UI ──────────────────────────────────────────────────────────────────────
step "Installing UI"
if [ -d "$TMP_DIR/usr/share/6dainas" ]; then
  mkdir -p /usr/share/6dainas
  cp -r "$TMP_DIR"/usr/share/6dainas/. /usr/share/6dainas/
  find /usr/share/6dainas/shell -name "*.sh" -exec chmod +x {} \; 2>/dev/null || true
fi

# ── Reload systemd ──────────────────────────────────────────────────────────
step "Reloading systemd"
systemctl daemon-reload

# ── Enable services ─────────────────────────────────────────────────────────
step "Enabling services"
for svc in "${SERVICES[@]}"; do
  if [ -f "$SYSTEMD_DIR/${svc}.service" ]; then
    systemctl enable "$svc"
    info "Enabled: $svc"
  fi
done

# ── Start services (ordered + stable) ───────────────────────────────────────
step "Starting services"

for svc in "${SERVICES[@]}"; do
  if [ -f "$SYSTEMD_DIR/${svc}.service" ]; then
    info "Starting $svc..."
    systemctl start "$svc" || warn "$svc failed"

    # Gateway and message-bus need extra time before dependents connect
    if [ "$svc" = "6dainas-gateway" ] || [ "$svc" = "6dainas-message-bus" ]; then
      sleep 3
    else
      sleep 1
    fi
  fi
done

# ── Cleanup ─────────────────────────────────────────────────────────────────
step "Cleaning up"
rm -rf "$TMP_DIR"

# ── Final status ────────────────────────────────────────────────────────────
step "Installation complete"

echo ""
for svc in "${SERVICES[@]}"; do
  STATUS=$(systemctl is-active "$svc" 2>/dev/null || echo "unknown")
  if [ "$STATUS" = "active" ]; then
    echo -e "  ${GREEN}●${NC} $svc: $STATUS"
  else
    echo -e "  ${RED}●${NC} $svc: $STATUS"
  fi
done

IP=$(hostname -I 2>/dev/null | awk '{print $1}')
[ -z "$IP" ] && IP="localhost"

# ── First-time setup check ──────────────────────────────────────────────────
echo ""
step "Checking system initialization"
sleep 5  # Allow services to fully start before querying

STATUS_HTTP=$(curl -s -o /dev/null -w "%{http_code}" "http://127.0.0.1/v1/users/status" 2>/dev/null || echo "000")
if [ "$STATUS_HTTP" = "200" ]; then
  STATUS_BODY=$(curl -s "http://127.0.0.1/v1/users/status" 2>/dev/null || echo "")
  if echo "$STATUS_BODY" | grep -q '"initialized":false'; then
    echo ""
    warn "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
    warn "  No users found. First-time setup required."
    warn "  Open your browser and navigate to:"
    warn "    http://$IP"
    warn "  You will be redirected to the setup page."
    warn "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
  else
    info "System already initialized — users exist."
  fi
else
  warn "Could not reach /v1/users/status (HTTP $STATUS_HTTP) — services may still be starting."
  warn "Open http://$IP after services are ready."
fi

echo ""
info "Access UI → http://$IP"
info "Storage  → $USER_DATA_DIR/{Documents,Downloads,Media}"
info "Logs     → journalctl -u 6dainas-* -f"

echo -e "\n6DAiNAS OS ${VERSION} installed successfully!\n"
