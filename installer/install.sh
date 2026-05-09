#!/usr/bin/env bash
# ================================================================
#  6DAiNAS-OS — Production Installer v2.0
# ================================================================
#  Usage:
#    curl -fsSL https://install.6dainas.cloud | sudo bash
#    curl -fsSL https://install.6dainas.cloud | sudo bash -s -- --dev
#    curl -fsSL https://install.6dainas.cloud | sudo bash -s -- --version v1.0.3
#
#  Options:
#    --stable          Latest stable release (default)
#    --dev             Latest development build
#    --version <tag>   Specific version, e.g. v1.0.3
#    --no-docker       Skip Docker installation
#    --no-rclone       Skip Rclone installation
# ================================================================
set -euo pipefail

# ── Internal state ────────────────────────────────────────────────
REPO="iampmpksamy/6DAiNAS-OS"
BASE_GITHUB="https://github.com/${REPO}"
BASE_API="https://api.github.com/repos/${REPO}"
TMP_DIR="/tmp/6dainas-install-$$"
BIN_DIR="/usr/bin"
CONF_DIR="/etc/6dainas"
SYSTEMD_DIR="/etc/systemd/system"
DATA_DIR="/var/lib/6dainas"
LOG_DIR="/var/log/6dainas"
RUN_DIR="/run/6dainas"
SHARE_DIR="/usr/share/6dainas"
OTA_DIR="/usr/local/bin"
USER_DATA="/DATA"
SVC_USER="6dainas"

CHANNEL="stable"
INSTALL_VERSION=""
INSTALL_DOCKER=true
INSTALL_RCLONE=true

SERVICES=(
  "6dainas-gateway"
  "6dainas-message-bus"
  "6dainas-local-storage"
  "6dainas-user-service"
  "6dainas-app-management"
  "6dainas-main"
)

# ── Colors ────────────────────────────────────────────────────────
BOLD='\033[1m'
DIM='\033[2m'
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
CYAN='\033[0;36m'
BLUE='\033[0;34m'
MAGENTA='\033[0;35m'
WHITE='\033[1;37m'
NC='\033[0m'

# ── Logging ───────────────────────────────────────────────────────
info()    { echo -e "  ${CYAN}[ INFO  ]${NC}  $*"; }
success() { echo -e "  ${GREEN}[  OK   ]${NC}  $*"; }
warn()    { echo -e "  ${YELLOW}[ WARN  ]${NC}  $*"; }
error()   { echo -e "  ${RED}[ ERROR ]${NC}  $*" >&2; exit 1; }
step()    { echo -e "\n${BOLD}${BLUE}▶▶ $*${NC}"; }
dim()     { echo -e "  ${DIM}$*${NC}"; }

# ── Banner ────────────────────────────────────────────────────────
print_banner() {
  echo ""
  echo -e "${BOLD}${CYAN}"
  cat <<'BANNER'
   __   ____    _    _ _   _    _    ____
  / /_ |  _ \  / \  | | \ | |  / \  / ___|
 | '_ \| | | |/ _ \ | |  \| | / _ \ \___ \
 | (_) | |_| / ___ \| | |\  |/ ___ \ ___) |
  \___/|____/_/   \_\_|_| \_/_/   \_\____/
BANNER
  echo -e "${NC}"
  echo -e "${BOLD}  ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━${NC}"
  echo -e "       ${WHITE}Powered by 6D AI NAS — INDIA ${NC}"
  echo -e "       ${WHITE}Developed by IAMPMPKSAMY ${NC}"
  echo -e "${BOLD}  ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━${NC}"
  echo ""
}

# ── Cleanup trap ──────────────────────────────────────────────────
cleanup() {
  local code=$?
  rm -rf "$TMP_DIR" 2>/dev/null || true
  if [ $code -ne 0 ]; then
    echo ""
    echo -e "${RED}━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━${NC}"
    echo -e "${RED}  Installation failed. Check output above for details.${NC}"
    echo -e "${RED}  Logs: journalctl -u 6dainas-* --no-pager -n 50${NC}"
    echo -e "${RED}━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━${NC}"
  fi
}
trap cleanup EXIT

# ── Argument parsing ──────────────────────────────────────────────
while [[ $# -gt 0 ]]; do
  case "$1" in
    --stable)              CHANNEL="stable";             shift ;;
    --dev)                 CHANNEL="dev";                shift ;;
    --version)             INSTALL_VERSION="$2";         shift 2 ;;
    --version=*)           INSTALL_VERSION="${1#*=}";    shift ;;
    --no-docker)           INSTALL_DOCKER=false;         shift ;;
    --no-rclone)           INSTALL_RCLONE=false;         shift ;;
    -h|--help)
      echo "Usage: sudo bash install.sh [--stable|--dev|--version <tag>] [--no-docker] [--no-rclone]"
      exit 0 ;;
    *) shift ;;
  esac
done

# ── Root check ────────────────────────────────────────────────────
[[ $EUID -ne 0 ]] && error "Run as root: curl -fsSL https://install.6dainas.cloud | sudo bash"

# ── OS detection ──────────────────────────────────────────────────
detect_os() {
  step "Detecting system"
  if [ ! -f /etc/os-release ]; then
    error "Cannot detect OS — /etc/os-release not found."
  fi
  # shellcheck disable=SC1091
  source /etc/os-release
  OS_ID="${ID:-unknown}"
  OS_VERSION="${VERSION_ID:-unknown}"
  OS_CODENAME="${VERSION_CODENAME:-${UBUNTU_CODENAME:-}}"

  case "$OS_ID" in
    ubuntu)
      if [[ "${OS_VERSION%%.*}" -lt 20 ]]; then
        error "Ubuntu 20.04+ required. Found: Ubuntu ${OS_VERSION}"
      fi
      PKG_MGR="apt-get"
      DOCKER_DISTRO="ubuntu"
      ;;
    debian)
      if [[ "${OS_VERSION%%.*}" -lt 11 ]]; then
        error "Debian 11+ required. Found: Debian ${OS_VERSION}"
      fi
      PKG_MGR="apt-get"
      DOCKER_DISTRO="debian"
      ;;
    raspbian)
      PKG_MGR="apt-get"
      DOCKER_DISTRO="debian"
      ;;
    *)
      warn "Untested OS: ${OS_ID} ${OS_VERSION} — proceeding with apt-get. May fail."
      PKG_MGR="apt-get"
      DOCKER_DISTRO="ubuntu"
      ;;
  esac
  success "OS: ${PRETTY_NAME:-${OS_ID} ${OS_VERSION}}"
}

# ── Architecture detection ────────────────────────────────────────
detect_arch() {
  ARCH_RAW=$(uname -m)
  case "$ARCH_RAW" in
    x86_64)        ARCH="amd64";  DOCKER_ARCH="x86_64";  RCLONE_ARCH="amd64" ;;
    aarch64|arm64) ARCH="arm64";  DOCKER_ARCH="aarch64"; RCLONE_ARCH="arm64" ;;
    armv7l|armv7*) ARCH="armv7";  DOCKER_ARCH="armhf";   RCLONE_ARCH="arm-v7" ;;
    *) error "Unsupported architecture: ${ARCH_RAW}" ;;
  esac
  success "Architecture: ${ARCH_RAW} → ${ARCH}"
}

# ── System requirements ───────────────────────────────────────────
check_requirements() {
  step "Checking system requirements"

  # RAM — minimum 512 MB, recommend 1 GB
  RAM_MB=$(awk '/MemTotal/ {printf "%d", $2/1024}' /proc/meminfo 2>/dev/null || echo 0)
  if [[ $RAM_MB -lt 512 ]]; then
    error "Insufficient RAM: ${RAM_MB}MB found, 512MB minimum required."
  elif [[ $RAM_MB -lt 1024 ]]; then
    warn "Low RAM: ${RAM_MB}MB — 1GB+ recommended for best performance."
  else
    success "RAM: ${RAM_MB}MB"
  fi

  # Disk — minimum 5 GB free in /
  DISK_FREE_MB=$(df / --output=avail -m | tail -1 | tr -d ' ')
  if [[ ${DISK_FREE_MB:-0} -lt 2048 ]]; then
    error "Insufficient disk space: ${DISK_FREE_MB}MB free, 2GB minimum required."
  elif [[ ${DISK_FREE_MB:-0} -lt 5120 ]]; then
    warn "Low disk space: ${DISK_FREE_MB}MB free — 5GB+ recommended."
  else
    success "Disk: ${DISK_FREE_MB}MB free"
  fi

  # Systemd
  if ! command -v systemctl >/dev/null 2>&1; then
    error "systemd is required but not found."
  fi
  success "systemd: $(systemctl --version | head -1)"
}

# ── Dependencies ──────────────────────────────────────────────────
install_dependencies() {
  step "Installing system dependencies"

  # Update package list (suppress large output)
  info "Updating package list..."
  $PKG_MGR update -qq 2>&1 | tail -1 || true

  PKGS=(
    curl wget ca-certificates gnupg lsb-release
    jq net-tools smartmontools unzip
    avahi-daemon udisks2 cifs-utils
  )

  MISSING=()
  for pkg in "${PKGS[@]}"; do
    if ! dpkg -l "$pkg" 2>/dev/null | grep -q "^ii"; then
      MISSING+=("$pkg")
    fi
  done

  if [[ ${#MISSING[@]} -gt 0 ]]; then
    info "Installing: ${MISSING[*]}"
    DEBIAN_FRONTEND=noninteractive $PKG_MGR install -y -qq "${MISSING[@]}" 2>&1 | \
      grep -v "^$\|Reading\|Building\|Unpacking\|Selecting\|Preparing" || true
    success "Dependencies installed."
  else
    success "All base dependencies already installed."
  fi

  # Samba (optional)
  if ! command -v smbd >/dev/null 2>&1; then
    info "Installing Samba (SMB/CIFS file sharing)..."
    DEBIAN_FRONTEND=noninteractive $PKG_MGR install -y -qq samba samba-common-bin 2>&1 | tail -3 || \
      warn "Samba installation failed — file sharing features disabled."
  else
    success "Samba: already installed"
  fi

  # mergerfs (union filesystem for storage pooling)
  if ! command -v mergerfs >/dev/null 2>&1; then
    info "Installing mergerfs (storage pooling)..."
    DEBIAN_FRONTEND=noninteractive $PKG_MGR install -y -qq mergerfs 2>&1 | tail -2 || {
      warn "mergerfs not in apt — trying GitHub release..."
      _install_mergerfs_from_github || warn "mergerfs unavailable — storage pooling disabled."
    }
  else
    success "mergerfs: already installed"
  fi
}

_install_mergerfs_from_github() {
  local tag
  tag=$(curl -fsSL --connect-timeout 10 \
    "https://api.github.com/repos/trapexit/mergerfs/releases/latest" \
    2>/dev/null | grep '"tag_name"' | sed -E 's/.*"([^"]+)".*/\1/' || echo "")
  [ -z "$tag" ] && return 1

  local pkg="mergerfs_${tag/v/}.${OS_ID}-${OS_CODENAME}_${ARCH_RAW}.deb"
  local url="https://github.com/trapexit/mergerfs/releases/download/${tag}/${pkg}"
  curl -fsSL --connect-timeout 20 -o "/tmp/${pkg}" "$url" 2>/dev/null && \
    dpkg -i "/tmp/${pkg}" 2>/dev/null && \
    rm -f "/tmp/${pkg}" && \
    return 0
  return 1
}

# ── Docker ────────────────────────────────────────────────────────
install_docker() {
  if [ "$INSTALL_DOCKER" = false ]; then
    info "Skipping Docker installation (--no-docker)"
    return 0
  fi

  step "Setting up Docker"

  if docker version >/dev/null 2>&1; then
    success "Docker already installed: $(docker version --format '{{.Server.Version}}' 2>/dev/null || echo 'unknown')"
    _ensure_docker_compose
    return 0
  fi

  info "Installing Docker CE..."

  # Remove legacy packages
  for pkg in docker docker-engine docker.io containerd runc; do
    $PKG_MGR remove -y "$pkg" 2>/dev/null || true
  done

  # Install prerequisites
  DEBIAN_FRONTEND=noninteractive $PKG_MGR install -y -qq \
    ca-certificates curl gnupg lsb-release 2>/dev/null | tail -1 || true

  # Add Docker GPG key
  install -m 0755 -d /etc/apt/keyrings
  curl -fsSL "https://download.docker.com/linux/${DOCKER_DISTRO}/gpg" \
    | gpg --dearmor -o /etc/apt/keyrings/docker.gpg
  chmod a+r /etc/apt/keyrings/docker.gpg

  # Add Docker repository
  local codename="${OS_CODENAME}"
  # Raspberry Pi OS uses Debian codename
  [ -z "$codename" ] && codename=$(lsb_release -cs 2>/dev/null || echo "bookworm")

  echo "deb [arch=$(dpkg --print-architecture) signed-by=/etc/apt/keyrings/docker.gpg] \
https://download.docker.com/linux/${DOCKER_DISTRO} ${codename} stable" \
    | tee /etc/apt/sources.list.d/docker.list >/dev/null

  $PKG_MGR update -qq 2>/dev/null | tail -1 || true
  DEBIAN_FRONTEND=noninteractive $PKG_MGR install -y -qq \
    docker-ce docker-ce-cli containerd.io \
    docker-buildx-plugin docker-compose-plugin 2>&1 | tail -5 || \
    error "Docker installation failed. Check network or try: sudo apt-get install docker-ce"

  systemctl enable --now docker
  success "Docker installed: $(docker version --format '{{.Server.Version}}' 2>/dev/null || echo 'done')"
  _ensure_docker_compose
}

_ensure_docker_compose() {
  if docker compose version >/dev/null 2>&1; then
    success "Docker Compose: $(docker compose version --short 2>/dev/null || echo 'ok')"
    return 0
  fi
  info "Installing Docker Compose plugin..."
  # Try apt first (works when Docker's official repo is configured)
  if DEBIAN_FRONTEND=noninteractive $PKG_MGR install -y -qq docker-compose-plugin 2>/dev/null && docker compose version >/dev/null 2>&1; then
    success "Docker Compose: $(docker compose version --short 2>/dev/null || echo 'ok')"
    return 0
  fi
  # Fallback: download binary directly from GitHub (handles Ubuntu-packaged Docker)
  info "apt docker-compose-plugin unavailable — downloading binary directly..."
  local compose_ver="v2.35.1"
  # Compose binary names use x86_64/aarch64/armv7, not amd64/arm64
  local compose_arch
  case "${ARCH:-amd64}" in
    amd64) compose_arch="x86_64" ;;
    arm64) compose_arch="aarch64" ;;
    *)     compose_arch="${ARCH:-x86_64}" ;;
  esac
  local compose_url="https://github.com/docker/compose/releases/download/${compose_ver}/docker-compose-linux-${compose_arch}"
  local compose_dst="/usr/local/lib/docker/cli-plugins/docker-compose"
  mkdir -p /usr/local/lib/docker/cli-plugins
  if curl -fsSL "$compose_url" -o "$compose_dst" 2>/dev/null && chmod +x "$compose_dst" && docker compose version >/dev/null 2>&1; then
    success "Docker Compose: $(docker compose version --short 2>/dev/null || echo 'ok') (binary)"
  else
    warn "Docker Compose unavailable — app containers may not function."
  fi
}

# ── Rclone ────────────────────────────────────────────────────────
install_rclone() {
  if [ "$INSTALL_RCLONE" = false ]; then
    info "Skipping Rclone installation (--no-rclone)"
    return 0
  fi

  step "Setting up Rclone"

  if command -v rclone >/dev/null 2>&1; then
    success "Rclone already installed: $(rclone version 2>/dev/null | head -1 | awk '{print $2}')"
    return 0
  fi

  info "Installing Rclone (cloud storage sync)..."
  curl -fsSL https://rclone.org/install.sh > /tmp/6dainas-rclone-install.sh 2>/dev/null && \
    bash /tmp/6dainas-rclone-install.sh </dev/null 2>&1 | tail -5 && \
    rm -f /tmp/6dainas-rclone-install.sh || {
    warn "Rclone installation failed — cloud storage features disabled."
    rm -f /tmp/6dainas-rclone-install.sh 2>/dev/null || true
    return 0
  }
  success "Rclone: $(rclone version 2>/dev/null | head -1 | awk '{print $2}')"
}

# ── Version resolution ────────────────────────────────────────────
resolve_version() {
  step "Resolving version"
  # Reset VERSION — /etc/os-release sourced in detect_os() leaks VERSION into scope
  VERSION=""

  if [ -n "$INSTALL_VERSION" ]; then
    VERSION="$INSTALL_VERSION"
    info "Requested version: ${VERSION}"
    return 0
  fi

  if [ "$CHANNEL" = "dev" ]; then
    # Fetch latest pre-release (includes tags like v1.0.x-Dev)
    VERSION=$(curl -fsSL --connect-timeout 15 \
      "${BASE_API}/releases" 2>/dev/null \
      | grep -o '"tag_name": *"[^"]*"' | head -1 \
      | sed -E 's/.*"([^"]+)".*/\1/' || echo "")
    [ -z "$VERSION" ] && warn "Could not fetch dev release — falling back to stable."
  fi

  if [ -z "$VERSION" ]; then
    # Stable: latest non-prerelease
    VERSION=$(curl -fsSL --connect-timeout 15 \
      "${BASE_API}/releases/latest" 2>/dev/null \
      | grep '"tag_name"' \
      | sed -E 's/.*"([^"]+)".*/\1/' || echo "")
  fi

  if [ -z "$VERSION" ]; then
    warn "GitHub API unreachable — falling back to v1.0.3"
    VERSION="v1.0.3"
  fi

  success "Version: ${VERSION} (channel: ${CHANNEL})"
}

# ── Download & verify ─────────────────────────────────────────────
download_and_verify() {
  step "Downloading 6DAiNAS-OS ${VERSION}"

  TARBALL="6dainas-${VERSION}-linux-${ARCH}.tar.gz"
  BASE_DL="${BASE_GITHUB}/releases/download/${VERSION}"
  DOWNLOAD_URL="${BASE_DL}/${TARBALL}"
  SHA256_URL="${BASE_DL}/${TARBALL}.sha256"

  rm -rf "$TMP_DIR"
  mkdir -p "$TMP_DIR"

  info "From: ${DOWNLOAD_URL}"
  curl -fL --progress-bar --connect-timeout 30 --max-time 300 \
    "$DOWNLOAD_URL" -o "${TMP_DIR}/pkg.tar.gz" \
    || error "Download failed. Check network or verify the release exists at: ${BASE_DL}"

  # SHA256 verification
  info "Verifying integrity..."
  EXPECTED_SHA256=$(curl -fsSL --connect-timeout 10 "$SHA256_URL" 2>/dev/null | awk '{print $1}' || true)
  if [ -n "$EXPECTED_SHA256" ]; then
    ACTUAL_SHA256=$(sha256sum "${TMP_DIR}/pkg.tar.gz" | awk '{print $1}')
    if [ "$EXPECTED_SHA256" != "$ACTUAL_SHA256" ]; then
      error "SHA256 mismatch — package may be corrupted.\n  Expected: ${EXPECTED_SHA256}\n  Got:      ${ACTUAL_SHA256}"
    fi
    success "SHA256 verified ✓"
  else
    warn "No .sha256 file found — skipping checksum verification."
  fi

  # Path traversal audit before extraction
  _audit_archive "${TMP_DIR}/pkg.tar.gz" "$TMP_DIR"

  # Safe extraction
  tar -xzf "${TMP_DIR}/pkg.tar.gz" \
    --no-overwrite-dir \
    --no-same-owner \
    --no-same-permissions \
    -C "$TMP_DIR"

  # Post-extraction symlink audit
  local real_tmp
  real_tmp=$(realpath -m "$TMP_DIR")
  while IFS= read -r sym; do
    local tgt
    tgt=$(readlink -f "$sym" 2>/dev/null || echo "DEAD")
    if [ "$tgt" = "DEAD" ] || [[ "$tgt" != "$real_tmp"* ]]; then
      warn "Security: removed escaping symlink: ${sym}"
      rm -f "$sym"
    fi
  done < <(find "$TMP_DIR" -type l 2>/dev/null)

  [ -d "${TMP_DIR}/usr" ] || error "Invalid package: missing usr/ directory."
  success "Package extracted and validated."
}

_audit_archive() {
  local archive="$1" dest="$2"
  local real_dest unsafe=0 entries=0
  real_dest=$(realpath -m "$dest")

  while IFS= read -r entry; do
    entries=$((entries + 1))
    local clean="${entry#./}"
    [[ "$entry" == /* ]] && { warn "SECURITY: absolute path rejected: ${entry}"; unsafe=$((unsafe+1)); continue; }
    if [[ "$clean" == *"/../"* ]] || [[ "$clean" == *"/.." ]] || \
       [[ "$clean" == "../"* ]] || [[ "$clean" == ".." ]]; then
      warn "SECURITY: path traversal rejected: ${entry}"; unsafe=$((unsafe+1)); continue
    fi
    local resolved
    resolved=$(realpath -m "${real_dest}/${clean}" 2>/dev/null || echo "")
    if [ -z "$resolved" ] || [[ "$resolved" != "$real_dest"* ]]; then
      warn "SECURITY: escape path rejected: ${entry}"; unsafe=$((unsafe+1))
    fi
  done < <(tar -tzf "$archive" 2>/dev/null)

  [ "$unsafe" -gt 0 ] && error "Package rejected: ${unsafe} unsafe entries. Aborting."
  success "Archive audit passed: ${entries} entries validated."
}

# ── System user + groups ──────────────────────────────────────────
setup_user() {
  step "Configuring system user"

  if ! id -u "${SVC_USER}" >/dev/null 2>&1; then
    useradd --system --no-create-home --shell /usr/sbin/nologin \
      --home-dir "${DATA_DIR}" \
      --comment "6DAiNAS-OS service account" \
      "${SVC_USER}"
    success "Created system user: ${SVC_USER}"
  else
    success "System user ${SVC_USER} already exists."
  fi

  # Ensure docker group exists (needed for SupplementaryGroups=docker)
  if ! getent group docker >/dev/null 2>&1; then
    groupadd --system docker
    info "Created docker system group."
  fi

  # Add to docker group for non-systemd paths
  usermod -aG docker "${SVC_USER}" 2>/dev/null || true
  success "User ${SVC_USER} added to docker group."
}

# ── Directories ────────────────────────────────────────────────────
setup_directories() {
  step "Creating system directories"

  # System directories — owned by 6dainas at creation time (not late chown)
  install -d -o "${SVC_USER}" -g "${SVC_USER}" -m 0750 "${CONF_DIR}"
  install -d -o "${SVC_USER}" -g "${SVC_USER}" -m 0750 "${DATA_DIR}"
  install -d -o "${SVC_USER}" -g "${SVC_USER}" -m 0750 "${DATA_DIR}/db"
  install -d -o "${SVC_USER}" -g "${SVC_USER}" -m 0750 "${DATA_DIR}/apps"
  install -d -o "${SVC_USER}" -g "${SVC_USER}" -m 0750 "${DATA_DIR}/appstore"
  install -d -o "${SVC_USER}" -g "${SVC_USER}" -m 0750 "${LOG_DIR}"
  install -d -o "${SVC_USER}" -g "${SVC_USER}" -m 0750 "${RUN_DIR}"

  # User NAS storage
  install -d -o "${SVC_USER}" -g "${SVC_USER}" -m 0755 "${USER_DATA}"
  install -d -o "${SVC_USER}" -g "${SVC_USER}" -m 0755 "${USER_DATA}/Documents"
  install -d -o "${SVC_USER}" -g "${SVC_USER}" -m 0755 "${USER_DATA}/Downloads"
  install -d -o "${SVC_USER}" -g "${SVC_USER}" -m 0755 "${USER_DATA}/Media"
  install -d -o "${SVC_USER}" -g "${SVC_USER}" -m 0755 "${USER_DATA}/Backups"

  # Rclone config and cache dirs (new layout under /etc/6dainas and /var/lib/6dainas)
  install -d -o root -g root -m 0755 /etc/6dainas/rclone
  install -d -o root -g root -m 0755 /var/lib/6dainas/rclone/cache
  # Migrate old /etc/rclone/rclone.conf if it exists
  [ -f /etc/rclone/rclone.conf ] && cp /etc/rclone/rclone.conf /etc/6dainas/rclone/rclone.conf 2>/dev/null || true
  [ -f /etc/6dainas/rclone/rclone.conf ] || touch /etc/6dainas/rclone/rclone.conf
  chmod 600 /etc/6dainas/rclone/rclone.conf
  # Keep legacy dir for backwards compat with existing installs
  install -d -o root -g root -m 0755 /etc/rclone
  [ -f /etc/rclone/rclone.conf ] || touch /etc/rclone/rclone.conf

  success "Directories created."
}

# ── Install binaries ──────────────────────────────────────────────
install_binaries() {
  step "Installing binaries"

  if [ -d "${TMP_DIR}/usr/bin" ]; then
    for bin in "${TMP_DIR}"/usr/bin/6dainas-*; do
      [ -f "$bin" ] || continue
      install -o root -g root -m 0755 "$bin" "${BIN_DIR}/"
      dim "  → ${BIN_DIR}/$(basename "$bin")"
    done
    success "Service binaries installed."
  else
    warn "No binaries found in package."
  fi

  # OTA management scripts
  if [ -d "${TMP_DIR}/usr/local/bin" ]; then
    for script in "${TMP_DIR}"/usr/local/bin/6dainas-*.sh; do
      [ -f "$script" ] || continue
      install -o root -g root -m 0755 "$script" "${OTA_DIR}/"
      dim "  → ${OTA_DIR}/$(basename "$script")"
    done
    success "OTA scripts installed."
  fi
}

# ── Install systemd units ─────────────────────────────────────────
install_systemd() {
  step "Installing systemd units"

  local unit_count=0
  if ls "${TMP_DIR}/etc/systemd/system/"*.service >/dev/null 2>&1; then
    install -o root -g root -m 0644 \
      "${TMP_DIR}"/etc/systemd/system/*.service "${SYSTEMD_DIR}/"
    unit_count=$(ls "${TMP_DIR}"/etc/systemd/system/*.service | wc -l)
  else
    warn "No service units found in package."
  fi

  # Timer units
  for timer in "${TMP_DIR}/etc/systemd/system/"*.timer; do
    [ -f "$timer" ] && install -o root -g root -m 0644 "$timer" "${SYSTEMD_DIR}/"
  done

  systemctl daemon-reload
  success "Systemd units installed (${unit_count} services)."
}

# ── Install configs ───────────────────────────────────────────────
install_configs() {
  step "Installing configuration"

  for sample in "${TMP_DIR}"/etc/6dainas/*.sample; do
    [ -f "$sample" ] || continue
    local dest="${CONF_DIR}/$(basename "$sample")"
    local live="${dest%.sample}"

    # Sample file always installed/updated with correct ownership
    install -o "${SVC_USER}" -g "${SVC_USER}" -m 0640 "$sample" "$dest"

    # Live config only created if missing (don't overwrite user edits)
    if [ ! -f "$live" ]; then
      install -o "${SVC_USER}" -g "${SVC_USER}" -m 0640 "$sample" "$live"
      dim "  + created: ${live}"
    else
      dim "  ✓ exists:  ${live}"
    fi
  done

  # Env file
  if [ -f "${TMP_DIR}/etc/6dainas/env" ] && [ ! -f "${CONF_DIR}/env" ]; then
    install -o "${SVC_USER}" -g "${SVC_USER}" -m 0640 \
      "${TMP_DIR}/etc/6dainas/env" "${CONF_DIR}/env"
  fi

  # Signing public key (TOFU: enables mandatory GPG on subsequent OTA updates)
  if [ -f "${TMP_DIR}/etc/6dainas/signing.pub" ]; then
    install -o "${SVC_USER}" -g "${SVC_USER}" -m 0640 \
      "${TMP_DIR}/etc/6dainas/signing.pub" "${CONF_DIR}/signing.pub"
    success "Release signing key installed — OTA updates will be GPG-verified."
  else
    warn "No signing.pub — OTA updates will use SHA256-only verification."
  fi

  # Version file
  printf '%s\n' "${VERSION#v}" > "${CONF_DIR}/version"
  chown "${SVC_USER}:${SVC_USER}" "${CONF_DIR}/version"
  chmod 0640 "${CONF_DIR}/version"

  # Ensure app-management conf points to the 6DAiNAS app store (replace any stale URL)
  APP_MGMT_CONF="${CONF_DIR}/app-management.conf"
  APP_STORE_URL="https://github.com/iampmpksamy/6DAiNAS-OS/releases/latest/download/linux-all-appstore.zip"
  if [ -f "${APP_MGMT_CONF}" ]; then
    if grep -q "^appstore" "${APP_MGMT_CONF}" 2>/dev/null; then
      sed -i "s|^appstore.*|appstore = ${APP_STORE_URL}|g" "${APP_MGMT_CONF}"
    else
      printf '\n[server]\nappstore = %s\n' "${APP_STORE_URL}" >> "${APP_MGMT_CONF}"
    fi
  fi

  # Belt-and-suspenders: guarantee correct ownership on every file
  chown -R "${SVC_USER}:${SVC_USER}" "${CONF_DIR}"
  find "${CONF_DIR}" -type d -exec chmod 750 {} \;
  find "${CONF_DIR}" -type f -exec chmod 640 {} \;

  success "Configuration installed."
}

# ── Install UI ────────────────────────────────────────────────────
install_ui() {
  step "Installing web UI"

  if [ -d "${TMP_DIR}/usr/share/6dainas" ]; then
    mkdir -p "${SHARE_DIR}"
    cp -r "${TMP_DIR}/usr/share/6dainas/." "${SHARE_DIR}/"
    find "${SHARE_DIR}/shell" -name "*.sh" -exec chmod +x {} \; 2>/dev/null || true
    success "Web UI installed."
  else
    warn "No UI assets in package."
  fi
}

# ── Final permission audit ────────────────────────────────────────
permission_audit() {
  step "Running permission audit"

  chown -R "${SVC_USER}:${SVC_USER}" "${DATA_DIR}" "${LOG_DIR}"
  chmod 750 "${DATA_DIR}" "${LOG_DIR}"
  [ -d "${RUN_DIR}" ] && chown -R "${SVC_USER}:${SVC_USER}" "${RUN_DIR}" && chmod 750 "${RUN_DIR}" || true

  # Validate docker socket (non-blocking)
  if [ -S "/run/docker.sock" ]; then
    success "Docker socket: /run/docker.sock ✓"
  else
    warn "Docker socket not found — app container management unavailable until Docker starts."
  fi

  success "Permission audit complete."
}

# ── Service management ────────────────────────────────────────────
enable_and_start_services() {
  step "Enabling and starting services"

  # Recovery service (boots before all others)
  if [ -f "${SYSTEMD_DIR}/6dainas-recovery.service" ]; then
    systemctl enable 6dainas-recovery 2>/dev/null || true
    dim "  ✓ enabled: 6dainas-recovery"
  fi

  # OTA update path unit (watches for trigger file written by the API)
  if [ -f "${SYSTEMD_DIR}/6dainas-update.path" ]; then
    systemctl enable 6dainas-update.path 2>/dev/null || true
    dim "  ✓ enabled: 6dainas-update.path"
  fi

  # OTA update timer
  if [ -f "${SYSTEMD_DIR}/6dainas-update-check.timer" ]; then
    systemctl enable 6dainas-update-check.timer 2>/dev/null || true
    dim "  ✓ enabled: 6dainas-update-check.timer"
  fi

  # Core services — enable all first
  for svc in "${SERVICES[@]}"; do
    if [ -f "${SYSTEMD_DIR}/${svc}.service" ]; then
      systemctl enable "${svc}" 2>/dev/null || true
      dim "  ✓ enabled: ${svc}"
    fi
  done

  echo ""
  info "Starting services (ordered startup — gateway → message-bus → local-storage → rest)..."
  echo ""

  # Enable and start rclone RC daemon if binary exists
  if command -v rclone >/dev/null 2>&1; then
    if [ -f "${SYSTEMD_DIR}/6dainas-rclone.service" ]; then
      systemctl enable 6dainas-rclone 2>/dev/null || true
      printf "  ${CYAN}Starting${NC} %-35s" "6dainas-rclone..."
      if systemctl start 6dainas-rclone 2>/dev/null; then
        echo -e "${GREEN}OK${NC}"
        sleep 2
      else
        echo -e "${YELLOW}WARN${NC} (rclone RC unavailable — cloud mounts disabled)"
      fi
    fi
  fi

  # Start in dependency order with delays
  for svc in "${SERVICES[@]}"; do
    if [ -f "${SYSTEMD_DIR}/${svc}.service" ]; then
      printf "  ${CYAN}Starting${NC} %-35s" "${svc}..."
      if systemctl start "${svc}" 2>/dev/null; then
        echo -e "${GREEN}OK${NC}"
      else
        echo -e "${YELLOW}WARN${NC}"
        warn "${svc} failed to start — check: journalctl -u ${svc} --no-pager -n 20"
      fi

      # Gateway and message-bus need longer settle time for downstream services
      if [ "$svc" = "6dainas-gateway" ]; then
        sleep 4
      elif [ "$svc" = "6dainas-message-bus" ]; then
        sleep 3
      elif [ "$svc" = "6dainas-local-storage" ]; then
        sleep 2  # local-storage registers event types; user-service needs these
      else
        sleep 1
      fi
    fi
  done
}

# ── Validate services ─────────────────────────────────────────────
validate_services() {
  step "Validating services"
  echo ""

  local all_ok=true
  for svc in "${SERVICES[@]}"; do
    local status
    status=$(systemctl is-active "${svc}" 2>/dev/null || echo "inactive")
    if [ "$status" = "active" ]; then
      echo -e "  ${GREEN}●${NC}  ${svc}: ${GREEN}${status}${NC}"
    else
      echo -e "  ${RED}●${NC}  ${svc}: ${RED}${status}${NC}"
      all_ok=false
    fi
  done

  echo ""
  if $all_ok; then
    success "All services running."
  else
    warn "Some services failed. Run: journalctl -u 6dainas-* --no-pager -n 50"
  fi
}

# ── Deep health checks ─────────────────────────────────────────────
health_check_runtime() {
  step "Running runtime health checks"

  local health_ok=true
  local settle=8
  info "Waiting ${settle}s for services to initialize..."
  sleep $settle

  # ── Gateway ────────────────────────────────────────────────────────
  printf "  ${CYAN}[ PING  ]${NC}  Gateway HTTP...             "
  local gw_code
  gw_code=$(curl -s -o /dev/null -w "%{http_code}" --connect-timeout 5 "http://127.0.0.1/ping" 2>/dev/null || echo "000")
  if [ "$gw_code" = "200" ]; then
    echo -e "${GREEN}OK${NC}"
  else
    echo -e "${YELLOW}${gw_code}${NC} (may still be starting)"
    health_ok=false
  fi

  # ── User service status ────────────────────────────────────────────
  printf "  ${CYAN}[ CHECK ]${NC}  User service API...         "
  local us_code
  us_code=$(curl -s -o /dev/null -w "%{http_code}" --connect-timeout 5 "http://127.0.0.1/v1/users/status" 2>/dev/null || echo "000")
  if [ "$us_code" = "200" ]; then
    echo -e "${GREEN}OK${NC}"
  else
    echo -e "${YELLOW}${us_code}${NC}"
    health_ok=false
  fi

  # ── Message bus event types (local-storage seeded) ─────────────────
  printf "  ${CYAN}[ CHECK ]${NC}  Message bus event types...  "
  local mb_addr
  mb_addr=$(cat /run/6dainas/message-bus.address 2>/dev/null || echo "")
  if [ -n "$mb_addr" ]; then
    local mb_code
    mb_code=$(curl -s -o /dev/null -w "%{http_code}" --connect-timeout 5 \
      "${mb_addr}/v2/message_bus/event_type/local-storage" 2>/dev/null || echo "000")
    if [ "$mb_code" = "200" ]; then
      echo -e "${GREEN}OK (local-storage registered)${NC}"
    else
      echo -e "${YELLOW}${mb_code}${NC} (local-storage event types not yet registered)"
      health_ok=false
    fi
  else
    echo -e "${YELLOW}SKIP${NC} (message-bus.address not found yet)"
  fi

  # ── Rclone RC API ──────────────────────────────────────────────────
  # Version-aware probe: rclone v1.60.x-DEV returns 404 for /rc/noop but
  # /core/version is available in all rclone RC builds. Accept any HTTP
  # response (including non-200) as "daemon alive" — 404 is not a failure.
  printf "  ${CYAN}[ CHECK ]${NC}  Rclone RC API...            "
  if command -v rclone >/dev/null 2>&1; then
    local rclone_ok=false
    for _ep in "/core/version" "/rc/noop"; do
      local _code
      _code=$(curl -s -o /dev/null -w "%{http_code}" -X POST --connect-timeout 3 \
        "http://127.0.0.1:5572${_ep}" 2>/dev/null || echo "000")
      if [ "$_code" != "000" ]; then
        rclone_ok=true
        break
      fi
    done
    if $rclone_ok; then
      echo -e "${GREEN}OK${NC}"
    else
      echo -e "${YELLOW}WARN${NC} (rclone installed but RC API not answering — cloud mounts unavailable)"
    fi
  else
    echo -e "${DIM}SKIP (rclone not installed)${NC}"
  fi

  echo ""
  if $health_ok; then
    success "Runtime health checks passed."
  else
    warn "Some runtime checks failed — services may still be initializing."
    warn "Re-check in 30s: curl http://127.0.0.1/v1/users/status"
  fi
}

# ── First-time setup check ────────────────────────────────────────
check_first_time_setup() {
  step "Checking initialization status"

  # Give services a moment to fully start
  sleep 5

  local http_code
  http_code=$(curl -s -o /dev/null -w "%{http_code}" \
    --connect-timeout 5 "http://127.0.0.1/v1/users/status" 2>/dev/null || echo "000")

  if [ "$http_code" = "200" ]; then
    local body
    body=$(curl -s --connect-timeout 5 "http://127.0.0.1/v1/users/status" 2>/dev/null || echo "")
    if echo "$body" | grep -q '"initialized":false'; then
      return 2  # needs setup
    fi
    return 0  # already initialized
  fi
  return 1  # can't reach (still starting)
}

# ── Print summary ─────────────────────────────────────────────────
print_summary() {
  local IP
  IP=$(hostname -I 2>/dev/null | awk '{print $1}')
  [ -z "$IP" ] && IP="localhost"

  local SETUP_NEEDED=false
  local SERVICES_UNREACHABLE=false

  local rc=0
  check_first_time_setup || rc=$?
  [ $rc -eq 2 ] && SETUP_NEEDED=true
  [ $rc -eq 1 ] && SERVICES_UNREACHABLE=true

  echo ""
  echo -e "${BOLD}${GREEN}━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━${NC}"
  echo -e "${BOLD}${GREEN}  6DAiNAS-OS ${VERSION} installed successfully! ✓${NC}"
  echo -e "${BOLD}${GREEN}━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━${NC}"
  echo ""

  if $SETUP_NEEDED; then
    echo -e "  ${YELLOW}${BOLD}⚡ First-time setup required!${NC}"
    echo -e "  ${YELLOW}  Open your browser and go to:${NC}"
    echo -e "  ${WHITE}${BOLD}    http://${IP}${NC}"
    echo -e "  ${YELLOW}  You will be guided through account creation.${NC}"
    echo ""
  elif $SERVICES_UNREACHABLE; then
    echo -e "  ${YELLOW}Services still starting — try in a few seconds:${NC}"
    echo -e "  ${WHITE}${BOLD}    http://${IP}${NC}"
    echo ""
  else
    echo -e "  ${GREEN}System initialized. Access the dashboard:${NC}"
    echo -e "  ${WHITE}${BOLD}    http://${IP}${NC}"
    echo ""
  fi

  echo -e "  ${CYAN}Access UI${NC}      →  http://${IP}"
  echo -e "  ${CYAN}NAS Storage${NC}    →  ${USER_DATA}/{Documents,Downloads,Media,Backups}"
  echo -e "  ${CYAN}Config${NC}         →  ${CONF_DIR}/"
  echo -e "  ${CYAN}Logs${NC}           →  journalctl -u 6dainas-* -f"
  echo -e "  ${CYAN}Service status${NC} →  systemctl status 6dainas-*"
  echo ""
  echo -e "  ${DIM}Uninstall: curl -fsSL https://install.6dainas.cloud/uninstall | sudo bash${NC}"
  echo ""
  echo -e "${BOLD}${GREEN}━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━${NC}"
  echo ""
}

# ================================================================
#  MAIN
# ================================================================
main() {
  print_banner

  detect_os
  detect_arch
  check_requirements
  install_dependencies
  install_docker
  install_rclone
  resolve_version
  download_and_verify
  setup_user
  setup_directories
  install_binaries
  install_systemd
  install_configs
  install_ui
  permission_audit

  # Cleanup download artifacts before starting services
  rm -rf "$TMP_DIR"

  enable_and_start_services
  validate_services
  health_check_runtime
  print_summary
}

main "$@"
