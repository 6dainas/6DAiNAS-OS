#!/usr/bin/env bash
# ================================================================
#  6DAiNAS-OS — Production Uninstaller v2.0
# ================================================================
#  Usage:
#    curl -fsSL https://install.6dainas.cloud/uninstall | sudo bash
#    sudo bash uninstall.sh [OPTIONS]
#
#  Options:
#    --keep-data     Preserve /DATA user files (default: prompt)
#    --purge         Remove everything including /DATA
#    --keep-docker   Do not remove Docker containers/images
#    --dry-run       Show what would be removed without doing it
#    --yes           Skip confirmation prompt (non-interactive)
# ================================================================
set -euo pipefail

# ── Colors ────────────────────────────────────────────────────────
BOLD='\033[1m'
DIM='\033[2m'
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
CYAN='\033[0;36m'
NC='\033[0m'

info()    { echo -e "  ${CYAN}[ INFO  ]${NC}  $*"; }
success() { echo -e "  ${GREEN}[  OK   ]${NC}  $*"; }
warn()    { echo -e "  ${YELLOW}[ WARN  ]${NC}  $*"; }
step()    { echo -e "\n${BOLD}▶▶ $*${NC}"; }
dry()     { echo -e "  ${YELLOW}[DRY-RUN]${NC}  would remove: $*"; }
abort()   { echo -e "\n${RED}Aborted.${NC}\n"; exit 1; }

# ── Banner ────────────────────────────────────────────────────────
print_banner() {
  echo ""
  echo -e "${BOLD}${RED}"
  cat <<'BANNER'
   __   ____    _    _ _   _    _    ____
  / /_ |  _ \  / \  | | \ | |  / \  / ___|
 | '_ \| | | |/ _ \ | |  \| | / _ \ \___ \
 | (_) | |_| / ___ \| | |\  |/ ___ \ ___) |
  \___/|____/_/   \_\_|_| \_/_/   \_\____/
BANNER
  echo -e "${NC}"
  echo -e "${BOLD}${RED}  ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━${NC}"
  echo -e "  ${BOLD}6DAiNAS-OS Uninstaller${NC}"
  echo -e "${BOLD}${RED}  ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━${NC}"
  echo ""
}

# ── Argument parsing ──────────────────────────────────────────────
KEEP_DATA=false
PURGE=false
DRY_RUN=false
SKIP_CONFIRM=false
KEEP_DOCKER=false
EXPLICIT_MODE=false

for arg in "$@"; do
  case "$arg" in
    --keep-data)   KEEP_DATA=true;    EXPLICIT_MODE=true ;;
    --purge)       PURGE=true;        EXPLICIT_MODE=true ;;
    --dry-run)     DRY_RUN=true;      EXPLICIT_MODE=true ;;
    --yes|-y)      SKIP_CONFIRM=true; EXPLICIT_MODE=true ;;
    --keep-docker) KEEP_DOCKER=true ;;
    --help|-h)
      echo "Usage: sudo bash uninstall.sh [--keep-data|--purge] [--keep-docker] [--dry-run] [--yes]"
      exit 0 ;;
  esac
done

# ── Root check ────────────────────────────────────────────────────
[[ $EUID -eq 0 ]] || { echo -e "${RED}Run as root: sudo bash uninstall.sh${NC}"; exit 1; }

# ── Helpers ───────────────────────────────────────────────────────
do_remove() {
  local target="$1"
  if $DRY_RUN; then
    dry "$target"
  elif [[ -e "$target" || -L "$target" ]]; then
    rm -rf "$target"
    success "Removed: $target"
  fi
}

do_remove_file() {
  local target="$1"
  if $DRY_RUN; then
    dry "$target"
  elif [[ -f "$target" || -L "$target" ]]; then
    rm -f "$target"
    success "Removed: $target"
  fi
}

svc_stop() {
  local svc="$1"
  if $DRY_RUN; then
    dry "systemctl stop ${svc}"
    return
  fi
  systemctl stop "$svc" 2>/dev/null && success "Stopped: $svc" || true
}

svc_disable() {
  local svc="$1"
  if $DRY_RUN; then
    dry "systemctl disable ${svc}"
    return
  fi
  systemctl disable "$svc" 2>/dev/null && success "Disabled: $svc" || true
}

# ── Confirmation ──────────────────────────────────────────────────
print_banner

echo -e "  Mode: $([ "$DRY_RUN" = true ] && echo "${YELLOW}DRY RUN${NC}" || echo "${RED}LIVE — changes are permanent${NC}")"
echo ""

if ! $DRY_RUN; then
  echo -e "  ${RED}${BOLD}This will permanently remove 6DAiNAS-OS from this system.${NC}"
  echo ""

  if ! $EXPLICIT_MODE || ( ! $PURGE && ! $KEEP_DATA ); then
    # Ask about /DATA only in interactive mode
    if [ -t 0 ] && [ -t 1 ]; then
      echo -ne "  Remove user data at ${BOLD}/DATA${NC}? [y/N] "
      read -r -t 30 data_answer </dev/tty || data_answer="n"
      [[ "$data_answer" =~ ^[Yy]$ ]] && PURGE=true || KEEP_DATA=true
    else
      KEEP_DATA=true
      info "Non-interactive mode — user data at /DATA will be preserved."
    fi
  fi

  if ! $SKIP_CONFIRM; then
    if [ -t 0 ] && [ -t 1 ]; then
      echo -ne "\n  Continue? [y/N] "
      read -r -t 30 confirm </dev/tty || abort
      [[ "$confirm" =~ ^[Yy]$ ]] || abort
    else
      info "Non-interactive mode — proceeding automatically."
    fi
  fi
fi

PURGE_MODE=$( $PURGE && echo "purge" || echo "keep")
[[ "$PURGE_MODE" = "purge" ]] && info "Data mode: ${RED}PURGE${NC} (/DATA will be deleted)" \
                               || info "Data mode: ${YELLOW}KEEP${NC} (/DATA preserved)"

# ── Step 1: Stop services ─────────────────────────────────────────
step "Stopping services"

ALL_SVCS=(
  6dainas-main
  6dainas-app-management
  6dainas-user-service
  6dainas-local-storage
  6dainas-message-bus
  6dainas-gateway
  6dainas-caddy
  6dainas-rclone
)
for svc in "${ALL_SVCS[@]}"; do
  systemctl is-active --quiet "$svc" 2>/dev/null && svc_stop "$svc" || true
done

# Stop timers and path units
for unit in 6dainas-update-check.timer 6dainas-update.path; do
  systemctl is-active --quiet "$unit" 2>/dev/null && svc_stop "$unit" || true
done

# ── Step 2: Stop Docker containers (optional) ─────────────────────
if ! $KEEP_DOCKER; then
  step "Stopping 6DAiNAS Docker containers"
  if command -v docker >/dev/null 2>&1 && docker info >/dev/null 2>&1; then
    # Stop and remove containers with the 6dainas label or running from /var/lib/6dainas/apps
    local_containers=$(docker ps -a --filter "label=6dainas" -q 2>/dev/null || true)
    if [ -n "$local_containers" ]; then
      if $DRY_RUN; then
        dry "docker rm -f $(echo "$local_containers" | tr '\n' ' ')"
      else
        docker rm -f $local_containers 2>/dev/null || true
        success "6DAiNAS Docker containers removed."
      fi
    else
      info "No 6DAiNAS Docker containers found."
    fi
  else
    info "Docker not running — skipping container cleanup."
  fi
fi

# ── Step 3: Disable services ──────────────────────────────────────
step "Disabling services"

ALL_UNITS=(
  "${ALL_SVCS[@]}"
  6dainas-update
  6dainas-update.path
  6dainas-update-check
  6dainas-update-check.timer
  6dainas-recovery
)

# ── Stop rclone (separate unit not in 6dainas namespace) ─────────────────────
svc_stop rclone 2>/dev/null || true
svc_disable rclone 2>/dev/null || true
for unit in "${ALL_UNITS[@]}"; do
  systemctl is-enabled --quiet "$unit" 2>/dev/null && svc_disable "$unit" || true
done

# ── Step 4: Remove binaries ───────────────────────────────────────
step "Removing binaries"

for bin in /usr/bin/6dainas-*; do
  do_remove_file "$bin"
done

for script in \
  /usr/local/bin/6dainas-update.sh \
  /usr/local/bin/6dainas-update-check.sh \
  /usr/local/bin/6dainas-update-recover.sh; do
  do_remove_file "$script"
done

# ── Step 5: Remove systemd units ─────────────────────────────────
step "Removing systemd units"

for f in \
  /etc/systemd/system/6dainas-*.service \
  /etc/systemd/system/6dainas-*.timer; do
  do_remove_file "$f"
done

if ! $DRY_RUN; then
  systemctl daemon-reload
  systemctl reset-failed 2>/dev/null || true
  success "systemd reloaded."
else
  dry "systemctl daemon-reload"
fi

# ── Step 6: Remove configuration ─────────────────────────────────
step "Removing configuration"
do_remove "/etc/6dainas"
do_remove "/etc/rclone"
do_remove "/var/cache/rclone"

# ── Step 7: Remove runtime state ─────────────────────────────────
step "Removing runtime state"
do_remove "/var/lib/6dainas"
do_remove "/var/log/6dainas"
do_remove "/run/6dainas"

# ── Step 8: Remove UI assets ──────────────────────────────────────
step "Removing UI assets"
do_remove "/usr/share/6dainas"

# ── Step 9: User data ─────────────────────────────────────────────
if $PURGE; then
  step "Purging user data"
  do_remove "/DATA"
elif $KEEP_DATA; then
  step "Preserving user data"
  warn "/DATA kept intact."
fi

# ── Step 10: Remove system user ───────────────────────────────────
step "Removing system user"
if $DRY_RUN; then
  dry "userdel 6dainas"
else
  if id -u 6dainas >/dev/null 2>&1; then
    userdel 6dainas 2>/dev/null || true
    success "Removed system user: 6dainas"
  fi
fi

# ── Summary ────────────────────────────────────────────────────────
echo ""
echo -e "${BOLD}━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━${NC}"
if $DRY_RUN; then
  echo -e "  ${YELLOW}Dry-run complete — nothing was changed.${NC}"
else
  echo -e "  ${GREEN}6DAiNAS-OS has been removed from this system.${NC}"
  $KEEP_DATA && echo -e "  ${YELLOW}User data preserved at /DATA${NC}" || true
  $KEEP_DOCKER && echo -e "  ${YELLOW}Docker containers/images preserved${NC}" || true
fi
echo -e "${BOLD}━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━${NC}"
echo ""
