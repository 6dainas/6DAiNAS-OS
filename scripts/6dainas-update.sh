#!/usr/bin/env bash
# 6DAiNAS-OS OTA update script
# Deployed to: /usr/local/bin/6dainas-update.sh
# Progress written to: /var/run/6dainas-update.json
# Rollback on any error: restores /usr/local/bin/6dainas.bak/* → /usr/bin/

set -euo pipefail

# ─── Constants ────────────────────────────────────────────────────────────────
PROGRESS_FILE="/var/run/6dainas-update.json"
BACKUP_DIR="/var/lib/6dainas/update-backup"
BIN_DIR="/usr/bin"
WWW_DIR="/usr/share/6dainas/www"
CONF_DIR="/etc/6dainas"
REPO="iampmpksamy/6dainas-os"
SERVICES="6dainas-main 6dainas-user-service 6dainas-app-management 6dainas-gateway"
BINARIES="6dainas-main 6dainas-user-service 6dainas-app-management 6dainas-gateway 6dainas-message-bus"

# ─── Progress helpers ─────────────────────────────────────────────────────────
LOG_MSGS=()

write_progress() {
    local status="$1"
    local progress="$2"
    local msg="$3"

    LOG_MSGS+=("$msg")

    # Build JSON log array inline (portable, no jq dependency)
    local logs_json="["
    local sep=""
    for m in "${LOG_MSGS[@]}"; do
        local escaped
        escaped=$(printf '%s' "$m" | sed 's/\\/\\\\/g; s/"/\\"/g')
        logs_json+="${sep}\"${escaped}\""
        sep=","
    done
    logs_json+="]"

    printf '{"status":"%s","progress":%d,"logs":%s,"updated_at":%d}\n' \
        "$status" "$progress" "$logs_json" "$(date +%s)" > "$PROGRESS_FILE"
}

log() { write_progress "$CURRENT_STATUS" "$CURRENT_PROGRESS" "$1"; }

CURRENT_STATUS="downloading"
CURRENT_PROGRESS=0

# ─── Rollback ─────────────────────────────────────────────────────────────────
rollback() {
    local exit_code=$?
    CURRENT_STATUS="failed"
    write_progress "failed" 0 "Update failed (exit $exit_code) — rolling back..."

    if [ -d "$BACKUP_DIR" ]; then
        for f in "$BACKUP_DIR"/*; do
            [ -f "$f" ] || continue
            fname=$(basename "$f")
            cp -f "$f" "$BIN_DIR/$fname" 2>/dev/null || true
            chmod +x "$BIN_DIR/$fname" 2>/dev/null || true
        done
        write_progress "failed" 0 "Binaries restored from backup."
    else
        write_progress "failed" 0 "No backup found — manual recovery may be required."
    fi

    # Best-effort restart — may fail if binaries are broken, that's acceptable
    systemctl restart $SERVICES 2>/dev/null || true
    write_progress "failed" 0 "Services restarted after rollback. Update failed."
    exit 1
}
trap rollback ERR

# ─── Step 1: Fetch latest release tag ─────────────────────────────────────────
CURRENT_STATUS="downloading"
CURRENT_PROGRESS=5
write_progress "downloading" 5 "Checking latest release from GitHub..."

LATEST_TAG=$(curl -fsSL --connect-timeout 10 \
    "https://api.github.com/repos/${REPO}/releases/latest" \
    2>/dev/null \
    | grep '"tag_name"' \
    | sed -E 's/.*"tag_name": *"([^"]+)".*/\1/' \
    || true)

if [ -z "$LATEST_TAG" ]; then
    write_progress "failed" 0 "Could not fetch latest release tag from GitHub."
    exit 1
fi

CURRENT_VERSION=$(cat "$CONF_DIR/version" 2>/dev/null | tr -d 'v\n' || echo "0.0.0")
LATEST_VERSION="${LATEST_TAG#v}"

write_progress "downloading" 10 "Current: v${CURRENT_VERSION}  →  Latest: ${LATEST_TAG}"

# ─── Step 2: Construct download URL ───────────────────────────────────────────
ARCH=$(uname -m)
case "$ARCH" in
    x86_64)  ARCH_SUFFIX="amd64" ;;
    aarch64) ARCH_SUFFIX="arm64" ;;
    armv7l)  ARCH_SUFFIX="armv7" ;;
    *)        ARCH_SUFFIX="$ARCH" ;;
esac

TARBALL="6dainas-${LATEST_TAG}-linux-${ARCH_SUFFIX}.tar.gz"
DOWNLOAD_URL="https://github.com/${REPO}/releases/download/${LATEST_TAG}/${TARBALL}"

write_progress "downloading" 15 "Downloading ${TARBALL}..."

# ─── Step 3: Download to temp dir ─────────────────────────────────────────────
TMPDIR=$(mktemp -d /tmp/6dainas-update-XXXXXX)
# Ensure temp dir cleanup on EXIT (including error path)
trap 'rm -rf "$TMPDIR"; rollback' ERR

curl -fsSL --connect-timeout 30 --max-time 300 \
    "$DOWNLOAD_URL" -o "$TMPDIR/release.tar.gz" \
    --progress-bar 2>&1 | while read -r line; do
        write_progress "downloading" 30 "Downloading: $line" 2>/dev/null || true
    done || {
    write_progress "failed" 0 "Download failed: ${DOWNLOAD_URL}"
    exit 1
}

write_progress "downloading" 38 "Download complete ($(du -sh "$TMPDIR/release.tar.gz" | cut -f1))."

# ─── Step 4: Verify & extract ─────────────────────────────────────────────────
write_progress "installing" 42 "Extracting archive..."

tar xzf "$TMPDIR/release.tar.gz" -C "$TMPDIR" 2>/dev/null || {
    write_progress "failed" 0 "Archive extraction failed — file may be corrupt."
    exit 1
}

write_progress "installing" 48 "Archive extracted successfully."

# ─── Step 5: Backup current binaries ──────────────────────────────────────────
write_progress "installing" 52 "Backing up current binaries to ${BACKUP_DIR}..."

mkdir -p "$BACKUP_DIR"
for bin in $BINARIES; do
    [ -f "$BIN_DIR/$bin" ] && cp -f "$BIN_DIR/$bin" "$BACKUP_DIR/$bin" && \
        write_progress "installing" 54 "  backed up $bin" || true
done

write_progress "installing" 56 "Backup complete."

# ─── Step 6: Install new binaries ─────────────────────────────────────────────
write_progress "installing" 60 "Installing new binaries..."

INSTALLED=0
while IFS= read -r -d '' newbin; do
    fname=$(basename "$newbin")
    install -m 0755 "$newbin" "$BIN_DIR/$fname"
    write_progress "installing" "$((60 + INSTALLED * 3))" "  installed $fname"
    INSTALLED=$((INSTALLED + 1))
done < <(find "$TMPDIR" -path "*/usr/bin/6dainas-*" -type f -print0 2>/dev/null)

if [ "$INSTALLED" -eq 0 ]; then
    write_progress "failed" 0 "No 6dainas-* binaries found in release archive."
    exit 1
fi

write_progress "installing" 75 "Installed ${INSTALLED} binary/binaries."

# ─── Step 7: Install UI assets ────────────────────────────────────────────────
WWW_SRC=$(find "$TMPDIR" -name "index.html" -path "*/www/*" -print -quit 2>/dev/null | xargs -I{} dirname {} 2>/dev/null || true)
if [ -n "$WWW_SRC" ]; then
    write_progress "installing" 78 "Installing UI assets from ${WWW_SRC}..."
    mkdir -p "$WWW_DIR"
    cp -r "$WWW_SRC"/. "$WWW_DIR/"
    write_progress "installing" 82 "UI assets installed."
fi

# ─── Step 8: Write new version file ───────────────────────────────────────────
echo "$LATEST_VERSION" > "$CONF_DIR/version"
write_progress "installing" 84 "Version file updated → ${LATEST_VERSION}"

# ─── Step 9: Restart services ─────────────────────────────────────────────────
write_progress "restarting" 87 "Stopping services for cutover..."
systemctl stop $SERVICES 2>/dev/null || true

write_progress "restarting" 91 "Starting updated services..."
# Gateway must come up first (writes management.url)
systemctl start 6dainas-gateway 2>/dev/null || true
sleep 2
systemctl start 6dainas-user-service 6dainas-message-bus 2>/dev/null || true
sleep 1
systemctl start 6dainas-app-management 6dainas-main 2>/dev/null || true

write_progress "restarting" 96 "Services started. Waiting for health check..."
sleep 4

# Verify main service is running
if systemctl is-active --quiet 6dainas-main 2>/dev/null; then
    write_progress "success" 100 "6DAiNAS-OS updated to ${LATEST_TAG} successfully!"
else
    write_progress "restarting" 97 "6dainas-main not active yet — giving extra 10s..."
    sleep 10
    if systemctl is-active --quiet 6dainas-main 2>/dev/null; then
        write_progress "success" 100 "6DAiNAS-OS updated to ${LATEST_TAG} successfully!"
    else
        write_progress "failed" 0 "Service failed to start after update — rolling back."
        exit 1
    fi
fi

# ─── Cleanup ──────────────────────────────────────────────────────────────────
rm -rf "$TMPDIR"
trap - ERR  # clear trap on clean exit
