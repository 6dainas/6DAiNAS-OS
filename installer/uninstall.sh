#!/usr/bin/env bash
# 6DAiNAS-OS Uninstaller
#
# Usage:
#   sudo bash uninstall.sh               # remove everything (prompts for /DATA)
#   sudo bash uninstall.sh --keep-data   # preserve /DATA user files
#   sudo bash uninstall.sh --purge       # remove everything including /DATA without prompt
#   sudo bash uninstall.sh --dry-run     # show what would be removed, do nothing

set -euo pipefail

RED='\033[0;31m'; GREEN='\033[0;32m'; YELLOW='\033[1;33m'; NC='\033[0m'; BOLD='\033[1m'
info()  { echo -e "  ${GREEN}✓${NC} $*"; }
warn()  { echo -e "  ${YELLOW}!${NC} $*"; }
step()  { echo -e "\n${BOLD}▶ $*${NC}"; }
dry()   { echo -e "  ${YELLOW}[DRY-RUN]${NC} would remove: $*"; }
abort() { echo -e "\n${RED}Aborted.${NC}\n"; exit 1; }

# ── Arg parsing ───────────────────────────────────────────────────────────────
KEEP_DATA=false
PURGE=false
DRY_RUN=false
EXPLICIT_MODE=false  # set true when any mode flag is passed; skips interactive prompts

for arg in "$@"; do
  case "$arg" in
    --keep-data)  KEEP_DATA=true;  EXPLICIT_MODE=true ;;
    --purge)      PURGE=true;      EXPLICIT_MODE=true ;;
    --dry-run)    DRY_RUN=true;    EXPLICIT_MODE=true ;;
    --help|-h)
      echo "Usage: sudo bash uninstall.sh [--keep-data | --purge | --dry-run]"
      exit 0 ;;
  esac
done

# ── Root check ────────────────────────────────────────────────────────────────
[[ $EUID -eq 0 ]] || { echo -e "${RED}Run as root: sudo bash uninstall.sh${NC}"; exit 1; }

# ── Confirm ───────────────────────────────────────────────────────────────────
echo -e "\n${BOLD}6DAiNAS-OS Uninstaller${NC}"
echo -e "  Mode: $([ "$DRY_RUN" = true ] && echo 'DRY RUN' || echo 'LIVE')"
echo ""

if [[ "$DRY_RUN" == "false" ]]; then
  echo -e "${RED}This will permanently remove 6DAiNAS-OS from this system.${NC}"
  if [[ "$EXPLICIT_MODE" == "false" ]]; then
    # Interactive mode — prompt for data retention and confirmation
    if [[ "$PURGE" == "false" && "$KEEP_DATA" == "false" ]]; then
      echo -e "\nRemove user data at ${BOLD}/DATA${NC}? [y/N]"
      read -r -t 30 answer || answer="n"
      [[ "$answer" =~ ^[Yy]$ ]] && PURGE=true || KEEP_DATA=true
    fi
    echo -e "\nContinue? [y/N]"
    read -r -t 30 confirm || abort
    [[ "$confirm" =~ ^[Yy]$ ]] || abort
  else
    # Non-interactive mode (flag passed) — announce what will happen and proceed
    if [[ "$PURGE" == "true" ]]; then
      echo -e "  Mode: ${RED}--purge${NC} (user data at /DATA will be deleted)"
    elif [[ "$KEEP_DATA" == "true" ]]; then
      echo -e "  Mode: ${YELLOW}--keep-data${NC} (user data at /DATA will be preserved)"
    fi
    echo -e "  Proceeding without interactive confirmation.\n"
  fi
fi

remove() {
  local target="$1"
  if [[ "$DRY_RUN" == "true" ]]; then
    dry "$target"
  elif [[ -e "$target" || -L "$target" ]]; then
    rm -rf "$target"
    info "Removed: $target"
  fi
}

remove_file() {
  local target="$1"
  if [[ "$DRY_RUN" == "true" ]]; then
    dry "$target"
  elif [[ -f "$target" || -L "$target" ]]; then
    rm -f "$target"
    info "Removed: $target"
  fi
}

# ── Step 1: Stop services ─────────────────────────────────────────────────────
step "Stopping services"
SERVICES=(
  6dainas-main
  6dainas-app-management
  6dainas-user-service
  6dainas-message-bus
  6dainas-gateway
)
for svc in "${SERVICES[@]}"; do
  if systemctl is-active --quiet "$svc" 2>/dev/null; then
    if [[ "$DRY_RUN" == "false" ]]; then
      systemctl stop "$svc" 2>/dev/null && info "Stopped: $svc" || warn "Could not stop $svc"
    else
      dry "systemctl stop $svc"
    fi
  fi
done

# Also stop update check timer
if systemctl is-active --quiet 6dainas-update-check.timer 2>/dev/null; then
  [[ "$DRY_RUN" == "false" ]] && systemctl stop 6dainas-update-check.timer 2>/dev/null || dry "systemctl stop 6dainas-update-check.timer"
fi

# ── Step 2: Disable services ──────────────────────────────────────────────────
step "Disabling services"
ALL_UNITS=(
  "${SERVICES[@]}"
  6dainas-update
  6dainas-update-check
  6dainas-update-check.timer
)
for unit in "${ALL_UNITS[@]}"; do
  if systemctl is-enabled --quiet "$unit" 2>/dev/null; then
    if [[ "$DRY_RUN" == "false" ]]; then
      systemctl disable "$unit" 2>/dev/null && info "Disabled: $unit" || warn "Could not disable $unit"
    else
      dry "systemctl disable $unit"
    fi
  fi
done

# ── Step 3: Remove binaries ───────────────────────────────────────────────────
step "Removing binaries"
for bin in /usr/bin/6dainas-*; do
  remove_file "$bin"
done
remove_file "/usr/local/bin/6dainas-update.sh"
remove_file "/usr/local/bin/6dainas-update-check.sh"
remove_file "/usr/local/bin/6dainas-update-recover.sh"

# ── Step 4: Remove systemd unit files ────────────────────────────────────────
step "Removing systemd units"
for unit_file in /etc/systemd/system/6dainas-*.service /etc/systemd/system/6dainas-*.timer; do
  remove_file "$unit_file"
done

if [[ "$DRY_RUN" == "false" ]]; then
  systemctl daemon-reload
  info "systemd daemon reloaded"
  systemctl reset-failed 2>/dev/null || true
else
  dry "systemctl daemon-reload"
fi

# ── Step 5: Remove configs ────────────────────────────────────────────────────
step "Removing configuration"
remove "/etc/6dainas"

# ── Step 6: Remove runtime state ─────────────────────────────────────────────
step "Removing runtime state"
remove "/var/lib/6dainas"
remove "/var/log/6dainas"
remove "/var/run/6dainas"
remove_file "/var/run/6dainas-update.json"

# ── Step 7: Remove UI assets ─────────────────────────────────────────────────
step "Removing UI assets"
remove "/usr/share/6dainas"

# ── Step 8: User data (/DATA) ─────────────────────────────────────────────────
if [[ "$KEEP_DATA" == "true" ]]; then
  step "Preserving user data"
  warn "/DATA kept intact (--keep-data)"
elif [[ "$PURGE" == "true" ]]; then
  step "Purging user data"
  remove "/DATA"
fi

# ── Step 9: Remove system user ────────────────────────────────────────────────
step "Removing system user"
if [[ "$DRY_RUN" == "true" ]]; then
  dry "userdel 6dainas"
else
  if id -u 6dainas >/dev/null 2>&1; then
    userdel 6dainas 2>/dev/null || true
    info "Removed system user: 6dainas"
  fi
fi

# ── Summary ───────────────────────────────────────────────────────────────────
echo ""
if [[ "$DRY_RUN" == "true" ]]; then
  echo -e "${YELLOW}Dry-run complete — nothing was changed.${NC}"
else
  echo -e "${GREEN}6DAiNAS-OS has been removed from this system.${NC}"
  if [[ "$KEEP_DATA" == "true" ]]; then
    echo -e "  ${YELLOW}User data preserved at /DATA${NC}"
  fi
fi
echo ""
