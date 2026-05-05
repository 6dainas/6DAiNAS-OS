#!/usr/bin/env bash
# 6DAiNAS-OS silent version check — runs via systemd timer every 6h.
# If a newer release is available, triggers the OTA update silently.
# Deployed to: /usr/local/bin/6dainas-update-check.sh

set -euo pipefail

REPO="iampmpksamy/6dainas-os"
CONF_DIR="/etc/6dainas"
UPDATE_SCRIPT="/usr/local/bin/6dainas-update.sh"
PROGRESS_FILE="/var/run/6dainas-update.json"

log() { echo "[6dainas-update-check] $1" >&2; }

# Bail out if update already running
if [ -f "$PROGRESS_FILE" ]; then
    STATUS=$(grep -o '"status":"[^"]*"' "$PROGRESS_FILE" 2>/dev/null | sed 's/.*:"\(.*\)"/\1/' || echo "idle")
    UPDATED_AT=$(grep -o '"updated_at":[0-9]*' "$PROGRESS_FILE" 2>/dev/null | grep -o '[0-9]*' || echo "0")
    AGE=$(( $(date +%s) - UPDATED_AT ))
    if { [ "$STATUS" = "downloading" ] || [ "$STATUS" = "installing" ] || [ "$STATUS" = "restarting" ]; } && [ "$AGE" -lt 1200 ]; then
        log "Update already in progress (status=$STATUS). Skipping check."
        exit 0
    fi
fi

# Fetch latest release tag
log "Checking latest release..."
LATEST_TAG=$(curl -fsSL --connect-timeout 10 \
    "https://api.github.com/repos/${REPO}/releases/latest" \
    2>/dev/null \
    | grep '"tag_name"' \
    | sed -E 's/.*"tag_name": *"([^"]+)".*/\1/' \
    || true)

if [ -z "$LATEST_TAG" ]; then
    log "Could not reach GitHub API. Skipping."
    exit 0
fi

CURRENT=$(cat "$CONF_DIR/version" 2>/dev/null | tr -d 'v\n' || echo "0.0.0")
LATEST="${LATEST_TAG#v}"

log "Current: $CURRENT  Latest: $LATEST"

# Simple semver compare: split on '.' and compare each component
version_gt() {
    local IFS='.'
    # shellcheck disable=SC2206
    local a=($1) b=($2)
    local i
    for i in 0 1 2; do
        local av="${a[$i]:-0}" bv="${b[$i]:-0}"
        if   [ "$av" -gt "$bv" ] 2>/dev/null; then return 0
        elif [ "$av" -lt "$bv" ] 2>/dev/null; then return 1
        fi
    done
    return 1
}

if version_gt "$LATEST" "$CURRENT"; then
    log "Newer version available: $LATEST_TAG — launching update..."
    if [ -x "$UPDATE_SCRIPT" ]; then
        nohup "$UPDATE_SCRIPT" >/dev/null 2>&1 &
        log "Update script launched (PID $!)."
    else
        log "Update script not found or not executable: $UPDATE_SCRIPT"
        exit 1
    fi
else
    log "Already on latest version ($CURRENT). No update needed."
fi
