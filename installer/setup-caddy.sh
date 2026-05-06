#!/usr/bin/env bash
# 6DAiNAS-OS — Caddy HTTPS Integration Setup
#
# Run AFTER the main installer has completed.
# Installs Caddy, moves the 6DAiNAS-OS gateway from port 80 → 8080,
# and configures Caddy as the TLS-terminating reverse proxy.
#
# Usage:
#   sudo bash installer/setup-caddy.sh
#   sudo bash installer/setup-caddy.sh --domain nas.example.com
#   sudo bash installer/setup-caddy.sh --domain 192.168.1.100 --tls-mode internal
#   sudo bash installer/setup-caddy.sh --domain :80 --tls-mode off
#   sudo bash installer/setup-caddy.sh --uninstall

set -euo pipefail

# ── Colors & helpers ────────────────────────────────────────────────────────────
RED='\033[0;31m'; GREEN='\033[0;32m'; YELLOW='\033[1;33m'; BLUE='\033[0;34m'; NC='\033[0m'
info()  { echo -e "${GREEN}[INFO]${NC}  $*"; }
warn()  { echo -e "${YELLOW}[WARN]${NC}  $*"; }
error() { echo -e "${RED}[ERROR]${NC} $*" >&2; exit 1; }
step()  { echo -e "\n${BLUE}▶ $*${NC}"; }
ok()    { echo -e "  ${GREEN}✓${NC} $*"; }

# ── Root check ──────────────────────────────────────────────────────────────────
[[ $EUID -ne 0 ]] && error "Run with sudo: sudo bash installer/setup-caddy.sh"

# ── Defaults ────────────────────────────────────────────────────────────────────
DOMAIN=""
TLS_MODE="auto"           # auto | internal | off
GATEWAY_PORT=8080         # Port gateway moves to (was 80)
CADDY_USER="caddy"
CONF_DIR="/etc/6dainas"
SYSTEMD_DIR="/etc/systemd/system"
CADDY_ENV_FILE="${CONF_DIR}/caddy.env"
CADDY_CONFIG="${CONF_DIR}/Caddyfile"
UNINSTALL=false
SKIP_PROMPT=false

# ── Gateway config key (update to match actual gateway ini section/key) ─────────
# The gateway reads its HTTP port from its ini config.
# Default install path for gateway ini:
GATEWAY_INI="${CONF_DIR}/gateway.ini"
GATEWAY_INI_PORT_KEY="HttpPort"   # The ini key that controls the gateway port

# ── Parse arguments ──────────────────────────────────────────────────────────────
while [[ $# -gt 0 ]]; do
    case "$1" in
        --domain)        DOMAIN="$2";       shift 2 ;;
        --tls-mode)      TLS_MODE="$2";     shift 2 ;;
        --gateway-port)  GATEWAY_PORT="$2"; shift 2 ;;
        --uninstall)     UNINSTALL=true;    shift ;;
        --yes|-y)        SKIP_PROMPT=true;  shift ;;
        *) error "Unknown argument: $1. Use --domain, --tls-mode, --gateway-port, --uninstall" ;;
    esac
done

# ─────────────────────────────────────────────────────────────────────────────────
# UNINSTALL
# ─────────────────────────────────────────────────────────────────────────────────
if [ "$UNINSTALL" = true ]; then
    step "Uninstalling Caddy integration..."

    systemctl stop 6dainas-caddy 2>/dev/null || true
    systemctl disable 6dainas-caddy 2>/dev/null || true

    # Restore gateway port to 80 in config
    if [ -f "$GATEWAY_INI" ]; then
        sed -i "s/^${GATEWAY_INI_PORT_KEY}.*=.*/${GATEWAY_INI_PORT_KEY} = 80/" "$GATEWAY_INI" || true
        info "Gateway config restored to port 80."
    fi

    # Restart gateway on port 80
    systemctl restart 6dainas-gateway 2>/dev/null || true

    info "Caddy service stopped and disabled. Gateway back on port 80."
    echo ""
    warn "Caddy binary and /etc/6dainas/Caddyfile were NOT removed."
    warn "To fully remove: apt remove caddy && rm -f $CADDY_CONFIG $CADDY_ENV_FILE"
    exit 0
fi

# ─────────────────────────────────────────────────────────────────────────────────
# INTERACTIVE DOMAIN SELECTION
# ─────────────────────────────────────────────────────────────────────────────────
if [ -z "$DOMAIN" ] && [ "$SKIP_PROMPT" = false ]; then
    echo ""
    echo -e "${BLUE}6DAiNAS-OS HTTPS Setup${NC}"
    echo ""
    echo " Choose your deployment mode:"
    echo "  1) Public domain with automatic HTTPS (Let's Encrypt)"
    echo "     Example: nas.example.com"
    echo ""
    echo "  2) Local LAN with self-signed HTTPS (no domain needed)"
    echo "     Example: 192.168.1.100 — trust the CA cert in your browser"
    echo ""
    echo "  3) HTTP-only (no TLS — LAN only, not safe for internet)"
    echo "     Example: 192.168.1.100 on port 80"
    echo ""
    read -r -p "Enter mode [1/2/3]: " mode_choice
    echo ""

    case "$mode_choice" in
        1)
            read -r -p "Enter your domain name (e.g. nas.example.com): " DOMAIN
            TLS_MODE="auto"
            ;;
        2)
            IP=$(hostname -I 2>/dev/null | awk '{print $1}')
            read -r -p "Enter your LAN IP (default: ${IP}): " input_ip
            DOMAIN="${input_ip:-$IP}"
            TLS_MODE="internal"
            ;;
        3)
            IP=$(hostname -I 2>/dev/null | awk '{print $1}')
            read -r -p "Enter your LAN IP (default: ${IP}): " input_ip
            DOMAIN="http://${input_ip:-$IP}"
            TLS_MODE="off"
            ;;
        *)
            error "Invalid choice."
            ;;
    esac
fi

# Set DOMAIN to detected IP if still empty
if [ -z "$DOMAIN" ]; then
    DOMAIN=$(hostname -I 2>/dev/null | awk '{print $1}')
    [ -z "$DOMAIN" ] && DOMAIN="localhost"
    warn "No domain specified — defaulting to ${DOMAIN} with mode: ${TLS_MODE}"
fi

# ─────────────────────────────────────────────────────────────────────────────────
# PRE-FLIGHT CHECKS
# ─────────────────────────────────────────────────────────────────────────────────
step "Pre-flight checks"

# Verify main installer ran first
[ -f "/usr/bin/6dainas-gateway" ] || error "6DAiNAS-OS gateway not installed. Run installer/install.sh first."
[ -f "$SYSTEMD_DIR/6dainas-gateway.service" ] || error "Gateway service file not found. Run installer/install.sh first."

# Check caddy binary
if ! command -v caddy >/dev/null 2>&1; then
    step "Installing Caddy..."
    if command -v apt-get >/dev/null 2>&1; then
        apt-get install -y debian-keyring debian-archive-keyring apt-transport-https 2>/dev/null || true
        curl -1sLf 'https://dl.cloudsmith.io/public/caddy/stable/gpg.key' \
            | gpg --dearmor -o /usr/share/keyrings/caddy-stable-archive-keyring.gpg
        curl -1sLf 'https://dl.cloudsmith.io/public/caddy/stable/debian.deb.txt' \
            | tee /etc/apt/sources.list.d/caddy-stable.list
        apt-get update -qq
        apt-get install -y caddy
    elif command -v yum >/dev/null 2>&1; then
        yum install -y yum-utils
        yum-config-manager --add-repo https://copr.fedorainfracloud.org/coprs/g/caddy/caddy/repo/epel-8/
        yum install -y caddy
    else
        # Fallback: direct binary download
        CADDY_VER=$(curl -fsSL https://api.github.com/repos/caddyserver/caddy/releases/latest \
            | grep '"tag_name"' | sed -E 's/.*"v([^"]+)".*/\1/' || echo "2.9.1")
        CADDY_ARCH=$(uname -m | sed 's/x86_64/amd64/;s/aarch64/arm64/;s/armv7l/armv7/')
        curl -fsSL "https://github.com/caddyserver/caddy/releases/download/v${CADDY_VER}/caddy_${CADDY_VER}_linux_${CADDY_ARCH}.tar.gz" \
            | tar -xzf - -C /usr/bin caddy
        chmod +x /usr/bin/caddy
    fi
fi

CADDY_VERSION=$(caddy version 2>/dev/null | head -1 || echo "unknown")
ok "Caddy installed: $CADDY_VERSION"

# Create caddy user if not exists
if ! id -u "$CADDY_USER" >/dev/null 2>&1; then
    useradd --system --no-create-home --shell /usr/sbin/nologin \
        --home-dir /var/lib/caddy --comment "Caddy web server" caddy
    ok "Created system user: caddy"
fi

# Create required directories
install -d -m 0755 -o caddy -g caddy /var/lib/caddy
install -d -m 0755 -o caddy -g caddy /var/log/6dainas 2>/dev/null || \
    chown caddy:caddy /var/log/6dainas 2>/dev/null || true

# ─────────────────────────────────────────────────────────────────────────────────
# CONFIGURE GATEWAY PORT
# ─────────────────────────────────────────────────────────────────────────────────
step "Moving gateway from port 80 → ${GATEWAY_PORT}"

# Update gateway ini config if it exists
if [ -f "$GATEWAY_INI" ]; then
    # Check if the port line exists
    if grep -q "^${GATEWAY_INI_PORT_KEY}" "$GATEWAY_INI" 2>/dev/null; then
        sed -i "s/^${GATEWAY_INI_PORT_KEY}.*=.*/${GATEWAY_INI_PORT_KEY} = ${GATEWAY_PORT}/" "$GATEWAY_INI"
        ok "Updated $GATEWAY_INI: HttpPort = ${GATEWAY_PORT}"
    else
        # Append to [server] section or file
        echo "" >> "$GATEWAY_INI"
        echo "${GATEWAY_INI_PORT_KEY} = ${GATEWAY_PORT}" >> "$GATEWAY_INI"
        ok "Appended ${GATEWAY_INI_PORT_KEY} = ${GATEWAY_PORT} to $GATEWAY_INI"
    fi
else
    warn "Gateway ini not found at $GATEWAY_INI"
    warn "Manually set the gateway HTTP port to ${GATEWAY_PORT}."
fi

# Update the gateway's CAP_NET_BIND_SERVICE — port 8080 doesn't need it
# but we keep the capability for safety (port could be changed back)
ok "Gateway port configuration updated."

# ─────────────────────────────────────────────────────────────────────────────────
# INSTALL CADDY CONFIGURATION
# ─────────────────────────────────────────────────────────────────────────────────
step "Installing Caddy configuration"

# Install Caddyfile from project repo (or bundled in release)
SCRIPT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
if [ -f "${SCRIPT_DIR}/caddy/Caddyfile" ]; then
    install -m 0644 "${SCRIPT_DIR}/caddy/Caddyfile" "$CADDY_CONFIG"
    ok "Caddyfile installed: $CADDY_CONFIG"
else
    warn "caddy/Caddyfile not found in $SCRIPT_DIR — creating minimal config."
    cat > "$CADDY_CONFIG" << 'CADDYFILE'
{$DAINAS_DOMAIN:http://:80} {
    reverse_proxy localhost:{$DAINAS_GATEWAY_PORT:8080}
    encode gzip zstd
}
CADDYFILE
fi

# Write environment file for the systemd unit
cat > "$CADDY_ENV_FILE" << EOF
# 6DAiNAS-OS Caddy environment configuration
# Edit this file and run: systemctl restart 6dainas-caddy

# Domain or IP to serve
DAINAS_DOMAIN=${DOMAIN}

# 6DAiNAS-OS gateway backend port (must match gateway.ini HttpPort)
DAINAS_GATEWAY_PORT=${GATEWAY_PORT}

# TLS mode: auto (Let's Encrypt) | internal (self-signed) | off
DAINAS_TLS_MODE=${TLS_MODE}

# Email for Let's Encrypt certificate expiry notifications
DAINAS_TLS_EMAIL=releases@6dainas.cloud
EOF
chmod 0640 "$CADDY_ENV_FILE"
ok "Environment file written: $CADDY_ENV_FILE"

# Install systemd service
if [ -f "${SCRIPT_DIR}/systemd/6dainas-caddy.service" ]; then
    install -m 0644 "${SCRIPT_DIR}/systemd/6dainas-caddy.service" \
        "${SYSTEMD_DIR}/6dainas-caddy.service"
    ok "Caddy service unit installed."
fi

# Validate config
if caddy validate --config "$CADDY_CONFIG" --adapter caddyfile 2>/dev/null; then
    ok "Caddyfile validated ✓"
else
    warn "Caddyfile validation had warnings — check logs if Caddy fails to start."
fi

# ─────────────────────────────────────────────────────────────────────────────────
# RESTART SERVICES
# ─────────────────────────────────────────────────────────────────────────────────
step "Restarting services"
systemctl daemon-reload

# Restart gateway on new port first
info "Restarting 6DAiNAS-OS gateway on port ${GATEWAY_PORT}..."
systemctl restart 6dainas-gateway || warn "Gateway restart failed — check: journalctl -u 6dainas-gateway"
sleep 3

# Enable and start Caddy
info "Starting Caddy..."
systemctl enable 6dainas-caddy
systemctl start 6dainas-caddy || {
    warn "Caddy failed to start. Check: journalctl -u 6dainas-caddy -n 50"
    warn "Common causes:"
    warn "  - Port 80/443 already in use (another service)"
    warn "  - Domain not pointing to this server (Let's Encrypt needs it)"
    warn "  - Invalid Caddyfile syntax"
    exit 1
}

sleep 2
CADDY_STATUS=$(systemctl is-active 6dainas-caddy 2>/dev/null || echo "unknown")
ok "Caddy status: $CADDY_STATUS"

# ─────────────────────────────────────────────────────────────────────────────────
# SUMMARY
# ─────────────────────────────────────────────────────────────────────────────────
echo ""
echo -e "${GREEN}══════════════════════════════════════════════════════════════${NC}"
echo -e "${GREEN} Caddy HTTPS Integration Complete${NC}"
echo -e "${GREEN}══════════════════════════════════════════════════════════════${NC}"
echo ""
echo " Mode:           ${TLS_MODE}"
echo " Domain:         ${DOMAIN}"
echo " Gateway port:   ${GATEWAY_PORT} (internal)"
echo " Caddy:          ports 80 + 443 (external)"
echo ""

case "$TLS_MODE" in
    auto)
        echo " Access your NAS at: https://${DOMAIN}"
        echo ""
        echo " Let's Encrypt will issue a certificate automatically."
        echo " Ensure port 80 and 443 are forwarded if behind NAT."
        echo " Cloudflare proxy: set SSL mode to 'Full (strict)'."
        ;;
    internal)
        echo " Access your NAS at: https://${DOMAIN}"
        echo ""
        echo " Self-signed certificate (internal CA)."
        echo " Trust the CA cert in your browser:"
        echo "   scp root@${DOMAIN}:/var/lib/caddy/.local/share/caddy/pki/authorities/local/root.crt ."
        echo "   Import 'root.crt' into your browser/OS trust store."
        ;;
    off)
        echo " Access your NAS at: http://${DOMAIN}"
        echo ""
        warn "HTTP-only mode. NOT safe for internet exposure."
        warn "Use --tls-mode auto or internal for HTTPS."
        ;;
esac

echo ""
echo " Logs:"
echo "   journalctl -u 6dainas-caddy -f"
echo "   tail -f /var/log/6dainas/caddy-error.log"
echo ""
echo " To reconfigure: edit $CADDY_ENV_FILE then: systemctl restart 6dainas-caddy"
echo " To uninstall:   sudo bash installer/setup-caddy.sh --uninstall"
echo ""
