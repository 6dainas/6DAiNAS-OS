#!/usr/bin/env bash
# 6DAiNAS-OS Installer
# Usage:  sudo bash install.sh [version]
# Example: sudo bash install.sh v1.0.0   (specific version)
#          sudo bash install.sh           (latest release)

set -euo pipefail

# ── Colour output ────────────────────────────────────────────────────────────
RED='\033[0;31m'; GREEN='\033[0;32m'; YELLOW='\033[1;33m'; NC='\033[0m'
info()    { echo -e "${GREEN}[INFO]${NC}  $*"; }
warn()    { echo -e "${YELLOW}[WARN]${NC}  $*"; }
error()   { echo -e "${RED}[ERROR]${NC} $*" >&2; exit 1; }
step()    { echo -e "\n${GREEN}▶ $*${NC}"; }

# ── Root check ───────────────────────────────────────────────────────────────
[[ $EUID -ne 0 ]] && error "This installer must be run as root (sudo bash install.sh)"

# ── Parameters ───────────────────────────────────────────────────────────────
VERSION="${1:-latest}"
REPO="iampmpksamy/6dainas-os"
BASE_URL="https://github.com/${REPO}/releases"
TMP_DIR="/tmp/6dainas-install"

# ── Service definitions (startup order) ──────────────────────────────────────
SERVICES=(
  "6dainas-message-bus"
  "6dainas-user-service"
  "6dainas-app-management"
  "6dainas-main"
  "6dainas-gateway"
)

# ── Runtime paths ────────────────────────────────────────────────────────────
INSTALL_PREFIX="/"
BIN_DIR="/usr/bin"
CONF_DIR="/etc/6dainas"
SYSTEMD_DIR="/etc/systemd/system"
DATA_DIR="/var/lib/6dainas"
LOG_DIR="/var/log/6dainas"
RUN_DIR="/var/run/6dainas"

# ─────────────────────────────────────────────────────────────────────────────

step "6DAiNAS-OS Installer"
info "Version: ${VERSION}"
info "Repository: ${REPO}"

# ── Resolve download URL ─────────────────────────────────────────────────────
step "Resolving download URL"
if [ "${VERSION}" = "latest" ]; then
  DOWNLOAD_URL="${BASE_URL}/latest/download/6dainas-${VERSION}.tar.gz"
  # Use GitHub API to find the real latest tag
  LATEST_TAG=$(curl -fsSL "https://api.github.com/repos/${REPO}/releases/latest" \
    | grep '"tag_name"' | sed -E 's/.*"([^"]+)".*/\1/' 2>/dev/null || echo "")
  if [ -n "${LATEST_TAG}" ]; then
    DOWNLOAD_URL="${BASE_URL}/download/${LATEST_TAG}/6dainas-${LATEST_TAG}.tar.gz"
    info "Latest release: ${LATEST_TAG}"
  fi
else
  DOWNLOAD_URL="${BASE_URL}/download/${VERSION}/6dainas-${VERSION}.tar.gz"
fi
info "Download URL: ${DOWNLOAD_URL}"

# ── Download ─────────────────────────────────────────────────────────────────
step "Downloading release archive"
rm -rf "${TMP_DIR}"
mkdir -p "${TMP_DIR}"
curl -fL --progress-bar "${DOWNLOAD_URL}" -o "${TMP_DIR}/6dainas.tar.gz" \
  || error "Download failed. Check the version tag and your internet connection."

# ── Extract ──────────────────────────────────────────────────────────────────
step "Extracting archive"
tar -xzf "${TMP_DIR}/6dainas.tar.gz" -C "${TMP_DIR}"

# ── Create required directories ──────────────────────────────────────────────
step "Creating runtime directories"
install -d -m 0755 "${CONF_DIR}"
install -d -m 0755 "${DATA_DIR}"
install -d -m 0755 "${DATA_DIR}/db"
install -d -m 0755 "${DATA_DIR}/apps"
install -d -m 0755 "${DATA_DIR}/appstore"
install -d -m 0755 "${LOG_DIR}"
install -d -m 0755 "${RUN_DIR}"
info "Directories created under /var/{lib,log,run}/6dainas"

# ── Install files ────────────────────────────────────────────────────────────
step "Installing binaries"
if [ -d "${TMP_DIR}/usr/bin" ]; then
  install -m 0755 "${TMP_DIR}"/usr/bin/6dainas-* "${BIN_DIR}/" 2>/dev/null \
    || warn "No binaries found in archive — skipping"
  for bin in "${BIN_DIR}"/6dainas-*; do
    [ -f "$bin" ] && info "Installed: $bin"
  done
else
  warn "No usr/bin directory in archive"
fi

step "Installing systemd unit files"
if ls "${TMP_DIR}/etc/systemd/system/"*.service 2>/dev/null; then
  install -m 0644 "${TMP_DIR}"/etc/systemd/system/*.service "${SYSTEMD_DIR}/"
  for svc_file in "${SYSTEMD_DIR}"/6dainas-*.service; do
    [ -f "$svc_file" ] && info "Installed: $svc_file"
  done
else
  warn "No systemd unit files found in archive"
fi

step "Installing configuration samples"
# Only copy .sample files; never overwrite existing live configs
for sample in "${TMP_DIR}"/etc/6dainas/*.sample; do
  [ -f "$sample" ] || continue
  dest="${CONF_DIR}/$(basename "${sample}")"
  # Also seed the live config file if it doesn't exist yet
  live="${dest%.sample}"
  install -m 0644 "${sample}" "${dest}"
  if [ ! -f "${live}" ]; then
    install -m 0644 "${sample}" "${live}"
    info "Created config: ${live}"
  else
    info "Config exists (not overwritten): ${live}"
  fi
done

# env file for app-management (never overwrite)
if [ -f "${TMP_DIR}/etc/6dainas/env" ] && [ ! -f "${CONF_DIR}/env" ]; then
  install -m 0644 "${TMP_DIR}/etc/6dainas/env" "${CONF_DIR}/env"
  info "Created: ${CONF_DIR}/env"
fi

step "Installing UI and shell helpers"
if [ -d "${TMP_DIR}/usr/share/6dainas" ]; then
  mkdir -p /usr/share/6dainas
  cp -r "${TMP_DIR}"/usr/share/6dainas/. /usr/share/6dainas/
  find /usr/share/6dainas/shell -name "*.sh" -exec chmod +x {} \; 2>/dev/null || true
  info "Installed: /usr/share/6dainas/"
fi

# ── systemd reload ───────────────────────────────────────────────────────────
step "Reloading systemd daemon"
systemctl daemon-reload
info "systemd daemon reloaded"

# ── Enable all services ──────────────────────────────────────────────────────
step "Enabling services (auto-start on boot)"
for svc in "${SERVICES[@]}"; do
  if [ -f "${SYSTEMD_DIR}/${svc}.service" ]; then
    systemctl enable "${svc}.service" && info "Enabled: ${svc}"
  else
    warn "Service file not found, skipping enable: ${svc}"
  fi
done

# ── Start services in dependency order ───────────────────────────────────────
step "Starting services"
for svc in "${SERVICES[@]}"; do
  if [ -f "${SYSTEMD_DIR}/${svc}.service" ]; then
    info "Starting ${svc}..."
    systemctl start "${svc}.service" \
      && info "${svc} started" \
      || warn "${svc} failed to start — check: journalctl -u ${svc} -n 50"
    # Brief pause to let each service register with the message bus before
    # the next one comes up
    sleep 1
  fi
done

# ── Cleanup ──────────────────────────────────────────────────────────────────
step "Cleaning up"
rm -rf "${TMP_DIR}"

# ── Status summary ───────────────────────────────────────────────────────────
step "Installation complete"
echo ""
echo "  Service status:"
for svc in "${SERVICES[@]}"; do
  STATUS=$(systemctl is-active "${svc}.service" 2>/dev/null || echo "unknown")
  if [ "${STATUS}" = "active" ]; then
    echo -e "    ${GREEN}●${NC} ${svc}: ${STATUS}"
  else
    echo -e "    ${RED}●${NC} ${svc}: ${STATUS}"
  fi
done
echo ""
info "UI available at: http://$(hostname -I | awk '{print $1}' || echo localhost)"
info "Logs:  journalctl -u 6dainas-gateway -f"
info "Debug: journalctl -u 6dainas-<service> -n 100"
