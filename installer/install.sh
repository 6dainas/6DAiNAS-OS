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

# ── Arch detection ───────────────────────────────────────────────────────────
ARCH=$(uname -m)
case "$ARCH" in
  x86_64)          ARCH_SUFFIX="amd64" ;;
  aarch64|arm64)   ARCH_SUFFIX="arm64" ;;
  armv7l|armv7*)   ARCH_SUFFIX="armv7" ;;
  *)               error "Unsupported architecture: $ARCH" ;;
esac
info "Detected architecture: ${ARCH} → ${ARCH_SUFFIX}"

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

DOWNLOAD_URL="${BASE_URL}/download/${VERSION}/6dainas-${VERSION}-linux-${ARCH_SUFFIX}.tar.gz"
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

# ── Verify SHA256 (if checksum file is available) ────────────────────────────
CHECKSUM_URL="${BASE_URL}/download/${VERSION}/6dainas-${VERSION}-linux-${ARCH_SUFFIX}.tar.gz.sha256"
step "Verifying checksum"
EXPECTED_SHA256=$(curl -fsSL --connect-timeout 10 "$CHECKSUM_URL" 2>/dev/null | awk '{print $1}' || true)
if [ -n "$EXPECTED_SHA256" ]; then
  ACTUAL_SHA256=$(sha256sum "$TMP_DIR/pkg.tar.gz" | awk '{print $1}')
  if [ "$EXPECTED_SHA256" != "$ACTUAL_SHA256" ]; then
    error "SHA256 checksum mismatch — download may be corrupted.\nExpected: $EXPECTED_SHA256\nGot:      $ACTUAL_SHA256"
  fi
  info "SHA256 verified ✓"
else
  warn "No .sha256 file found — skipping checksum verification."
fi

# ── Safe extraction (path traversal protection) ──────────────────────────────
step "Validating and extracting package"

REAL_TMP=$(realpath -m "$TMP_DIR")

# Pre-extraction: audit every entry for path traversal and absolute paths
UNSAFE=0
ENTRIES=0
while IFS= read -r entry; do
  ENTRIES=$((ENTRIES + 1))
  clean="${entry#./}"

  # Reject absolute paths
  if [[ "$entry" == /* ]]; then
    warn "SECURITY: Absolute path in archive rejected: $entry"
    UNSAFE=$((UNSAFE + 1))
    continue
  fi

  # Reject path traversal (any '..' component)
  if [[ "$clean" == *"/../"* ]] || [[ "$clean" == *"/.." ]] || \
     [[ "$clean" == "../"* ]] || [[ "$clean" == ".." ]]; then
    warn "SECURITY: Path traversal in archive rejected: $entry"
    UNSAFE=$((UNSAFE + 1))
    continue
  fi

  # Reject paths that resolve outside TMP_DIR
  resolved=$(realpath -m "${REAL_TMP}/${clean}" 2>/dev/null || echo "")
  if [ -z "$resolved" ] || [[ "$resolved" != "$REAL_TMP"* ]]; then
    warn "SECURITY: Escape path in archive rejected: $entry"
    UNSAFE=$((UNSAFE + 1))
  fi
done < <(tar -tzf "$TMP_DIR/pkg.tar.gz" 2>/dev/null)

if [ "$UNSAFE" -gt 0 ]; then
  error "Package rejected: $UNSAFE unsafe entries detected. Aborting install."
fi
info "Archive audit passed: $ENTRIES entries validated."

# Extract with safe flags
tar -xzf "$TMP_DIR/pkg.tar.gz" \
  --no-overwrite-dir \
  --no-same-owner \
  --no-same-permissions \
  -C "$TMP_DIR"

# Post-extraction: remove any symlinks that escaped TMP_DIR
while IFS= read -r symlink; do
  target=$(readlink -f "$symlink" 2>/dev/null || echo "DEAD")
  if [ "$target" = "DEAD" ] || [[ "$target" != "$REAL_TMP"* ]]; then
    warn "SECURITY: Removed escaping symlink: $symlink"
    rm -f "$symlink"
  fi
done < <(find "$TMP_DIR" -type l 2>/dev/null)

[ -d "$TMP_DIR/usr" ] || error "Invalid package: missing usr/"
[ -d "$TMP_DIR/etc" ] || warn "No etc/ found in package"

# ── Create 6dainas system user ────────────────────────────────────────────────
step "Creating 6dainas system user"
if ! id -u 6dainas >/dev/null 2>&1; then
  useradd --system --no-create-home --shell /usr/sbin/nologin \
    --home-dir /var/lib/6dainas \
    --comment "6DAiNAS-OS service account" \
    6dainas
  info "Created system user: 6dainas"
else
  info "System user 6dainas already exists"
fi

# Ensure docker group exists — required for app-management SupplementaryGroups=docker.
# If Docker is not installed, we create the group empty so the unit can start.
# When Docker is later installed, it uses this existing group.
if ! getent group docker >/dev/null 2>&1; then
  groupadd --system docker
  info "Created docker system group (Docker not yet installed)"
fi

# Add 6dainas to docker group for non-systemd access paths (scripts, shells)
usermod -aG docker 6dainas
info "Added 6dainas to docker group"

# ── Prepare system directories (set correct ownership at creation time) ───────
step "Preparing system directories"
install -d -o 6dainas -g 6dainas -m 0750 "$CONF_DIR"
install -d -o 6dainas -g 6dainas -m 0750 "$DATA_DIR"
install -d -o 6dainas -g 6dainas -m 0750 "$DATA_DIR/db"
install -d -o 6dainas -g 6dainas -m 0750 "$DATA_DIR/apps"
install -d -o 6dainas -g 6dainas -m 0750 "$DATA_DIR/appstore"
install -d -o 6dainas -g 6dainas -m 0750 "$LOG_DIR"
install -d -o 6dainas -g 6dainas -m 0750 "$RUN_DIR"

# ── Create user data storage directories ─────────────────────────────────────
step "Creating user data storage"
install -d -o 6dainas -g 6dainas -m 0755 "$USER_DATA_DIR"
install -d -o 6dainas -g 6dainas -m 0755 "$USER_DATA_DIR/Documents"
install -d -o 6dainas -g 6dainas -m 0755 "$USER_DATA_DIR/Downloads"
install -d -o 6dainas -g 6dainas -m 0755 "$USER_DATA_DIR/Media"
info "Storage directories created: $USER_DATA_DIR/{Documents,Downloads,Media}"

# ── Install binaries ────────────────────────────────────────────────────────
step "Installing binaries"
if [ -d "$TMP_DIR/usr/bin" ]; then
  # Binaries are root:root mode 0755 — intentional (executables owned by root)
  install -o root -g root -m 0755 "$TMP_DIR"/usr/bin/6dainas-* "$BIN_DIR/" || warn "No binaries"
fi

# ── Install OTA scripts ──────────────────────────────────────────────────────
step "Installing OTA scripts"
if [ -d "$TMP_DIR/usr/local/bin" ]; then
  for script in "$TMP_DIR/usr/local/bin/6dainas-"*.sh; do
    [ -f "$script" ] || continue
    install -o root -g root -m 0755 "$script" /usr/local/bin/
    info "Installed OTA script: $(basename "$script")"
  done
fi

# ── Install systemd ─────────────────────────────────────────────────────────
step "Installing systemd services"
if ls "$TMP_DIR/etc/systemd/system/"*.service >/dev/null 2>&1; then
  install -o root -g root -m 0644 "$TMP_DIR"/etc/systemd/system/*.service "$SYSTEMD_DIR/"
  # Install timer units if present
  for timer in "$TMP_DIR/etc/systemd/system/"*.timer; do
    [ -f "$timer" ] && install -o root -g root -m 0644 "$timer" "$SYSTEMD_DIR/"
  done
else
  warn "No systemd files found"
fi

# ── Configs (safe mode, correct ownership) ───────────────────────────────────
step "Installing configs"

for sample in "$TMP_DIR"/etc/6dainas/*.sample; do
  [ -f "$sample" ] || continue
  dest="$CONF_DIR/$(basename "$sample")"
  live="${dest%.sample}"

  # Install sample with correct ownership — 6dainas must be able to write
  # back auto-detected values (e.g. gateway writes its port to gateway.ini).
  install -o 6dainas -g 6dainas -m 0640 "$sample" "$dest"

  if [ ! -f "$live" ]; then
    install -o 6dainas -g 6dainas -m 0640 "$sample" "$live"
    info "Created config: $live"
  else
    info "Config exists: $live"
  fi
done

if [ -f "$TMP_DIR/etc/6dainas/env" ] && [ ! -f "$CONF_DIR/env" ]; then
  install -o 6dainas -g 6dainas -m 0640 "$TMP_DIR/etc/6dainas/env" "$CONF_DIR/env"
fi

# ── Install signing public key (TOFU: enables mandatory GPG verification on next update)
if [ -f "$TMP_DIR/etc/6dainas/signing.pub" ]; then
  install -o 6dainas -g 6dainas -m 0640 "$TMP_DIR/etc/6dainas/signing.pub" "$CONF_DIR/signing.pub"
  info "Release signing key installed — future OTA updates will be GPG-verified."
else
  warn "No signing.pub in package — OTA updates will run in TOFU mode (SHA256 only)."
fi

# Write version file with correct ownership
echo "${VERSION#v}" | install -o 6dainas -g 6dainas -m 0640 /dev/stdin "$CONF_DIR/version"
info "Version file written: $CONF_DIR/version → ${VERSION#v}"

# ── Final permission audit — catch any stragglers left as root:root ───────────
step "Auditing and hardening permissions"
# Belt-and-suspenders: ensure every file under /etc/6dainas is owned by 6dainas
# regardless of how it got there. install(1) with explicit -o/-g above should
# have set this correctly, but we verify to catch edge cases.
chown -R 6dainas:6dainas "$CONF_DIR"
find "$CONF_DIR" -type d -exec chmod 750 {} \;
find "$CONF_DIR" -type f -exec chmod 640 {} \;
# State and log dirs
chown -R 6dainas:6dainas "$DATA_DIR" "$LOG_DIR"
chmod 750 "$DATA_DIR" "$LOG_DIR"
# Runtime dir (may not exist yet if services haven't started)
[ -d "$RUN_DIR" ] && chown -R 6dainas:6dainas "$RUN_DIR" && chmod 750 "$RUN_DIR" || true
info "Permission audit complete — all managed paths owned by 6dainas:6dainas"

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

# ── Enable boot recovery service (runs before all 6dainas services on boot) ──
if [ -f "$SYSTEMD_DIR/6dainas-recovery.service" ]; then
  systemctl enable 6dainas-recovery
  info "Boot recovery service enabled."
fi

# ── Enable OTA timer (auto-check for updates every 6h) ──────────────────────
if [ -f "$SYSTEMD_DIR/6dainas-update-check.timer" ]; then
  systemctl enable 6dainas-update-check.timer
  info "OTA auto-update timer enabled."
fi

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
