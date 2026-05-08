#!/usr/bin/env bash
# 6DAiNAS-OS OTA Update Script v2.0
# Security hardening: tar traversal protection, atomic binary install,
# GPG signature verification, enhanced PID locking, state machine recovery.
#
# Deployed to:  /usr/local/bin/6dainas-update.sh
# Progress:     /var/run/6dainas/update.json   (read by Go GetUpdateStatus)
# State:        /var/lib/6dainas/update.state  (persistent across reboots)
# Lock:         /var/run/6dainas/update.lock

set -euo pipefail

# ─── Constants ──────────────────────────────────────────────────────────────────
SCRIPT_NAME="$(basename "$0")"
SCRIPT_VERSION="2.0"

# Progress file: read by Go GetUpdateStatus — path MUST match update.go constant
PROGRESS_FILE="/var/run/6dainas/update.json"

# State file: persistent (survives reboots); used by boot recovery
STATE_FILE="/var/lib/6dainas/update.state"

# Lock file: per-boot ephemeral (tmpfs); contains "PID TIMESTAMP"
LOCK_FILE="/var/run/6dainas/update.lock"
LOCK_TIMEOUT=1800   # seconds — lock older than this is considered stale

BACKUP_DIR="/var/lib/6dainas/update-backup"
BIN_DIR="/usr/bin"
WWW_DIR="/usr/share/6dainas/www"
CONF_DIR="/etc/6dainas"

# GPG signing key installed by the installer (TOFU model)
SIGNING_KEY_PATH="/etc/6dainas/signing.pub"

REPO="iampmpksamy/6dainas-os"

# Services in restart order (gateway first — writes management.url)
# local-storage must start after message-bus (registers event types) and before user-service (subscribes to them)
SERVICES="6dainas-gateway 6dainas-message-bus 6dainas-local-storage 6dainas-user-service 6dainas-app-management 6dainas-main"
BINARIES="6dainas-main 6dainas-user-service 6dainas-app-management 6dainas-gateway 6dainas-message-bus 6dainas-local-storage"

# Runtime state for progress helpers
LOG_MSGS=()
CURRENT_STATUS="starting"
CURRENT_PROGRESS=0

# Ephemeral vars filled during execution
TMPDIR=""
GPG_HOME=""
GPG_AVAILABLE=false
GPG_REQUIRED=false

# ─── Ensure runtime dirs exist ──────────────────────────────────────────────────
mkdir -p "$(dirname "$PROGRESS_FILE")" 2>/dev/null || true
mkdir -p "$(dirname "$LOCK_FILE")" 2>/dev/null || true
mkdir -p "$(dirname "$STATE_FILE")" 2>/dev/null || true

# Remove the path-unit trigger file so a subsequent Retry creates a fresh inotify event.
rm -f "/run/6dainas/update.trigger" 2>/dev/null || true

# ─── Progress helpers ────────────────────────────────────────────────────────────
write_progress() {
    local status="$1"
    local progress="$2"
    local msg="$3"

    LOG_MSGS+=("$msg")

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

log()       { write_progress "$CURRENT_STATUS" "$CURRENT_PROGRESS" "$1"; }
audit_log() { write_progress "$CURRENT_STATUS" "$CURRENT_PROGRESS" "[AUDIT] $1"; }

# ─── Persistent state machine ────────────────────────────────────────────────────
# Format: "STATE PID TIMESTAMP"
write_state() {
    printf '%s %d %d\n' "$1" "$$" "$(date +%s)" > "$STATE_FILE" || true
}

read_state() {
    awk '{print $1}' "$STATE_FILE" 2>/dev/null || echo "none"
}

# ─── Phase 5: Enhanced PID Lock ──────────────────────────────────────────────────
# Validates process ownership (not just PID liveness) to detect recycled PIDs.
acquire_lock() {
    if [ -f "$LOCK_FILE" ]; then
        local lock_pid lock_ts now age
        lock_pid=$(awk '{print $1}' "$LOCK_FILE" 2>/dev/null || echo "")
        lock_ts=$(awk '{print $2}' "$LOCK_FILE" 2>/dev/null || echo "0")
        now=$(date +%s)
        age=$(( now - lock_ts ))

        if [ -n "$lock_pid" ] && [ "$lock_pid" != "$$" ]; then
            # Check if the PID is still alive
            if kill -0 "$lock_pid" 2>/dev/null; then
                # Verify the live process is actually our update script.
                # Reading /proc/$PID/cmdline prevents a recycled PID from
                # blocking a new update indefinitely.
                local cmdline
                cmdline=$(tr '\0' ' ' < "/proc/${lock_pid}/cmdline" 2>/dev/null || echo "")
                if echo "$cmdline" | grep -q "6dainas-update"; then
                    write_progress "failed" 0 \
                        "Update already running (PID: $lock_pid, age: ${age}s). Aborting."
                    exit 1
                fi
                # Alive but not our script — PID was recycled; proceed.
                write_progress "$CURRENT_STATUS" "$CURRENT_PROGRESS" \
                    "Lock PID $lock_pid alive but not our script (recycled) — clearing stale lock."
            else
                # Process is dead. Check lock age before clearing.
                if [ "$age" -lt 60 ]; then
                    # Very recent dead lock — could be a crash during startup.
                    write_progress "failed" 0 \
                        "Very recent stale lock (PID: $lock_pid, age: ${age}s) — manual check recommended."
                    exit 1
                fi
                write_progress "$CURRENT_STATUS" "$CURRENT_PROGRESS" \
                    "Stale lock detected (PID: $lock_pid, age: ${age}s) — clearing."
            fi
        fi
        rm -f "$LOCK_FILE"
    fi

    # Write lock: "PID TIMESTAMP"
    printf '%d %d\n' "$$" "$(date +%s)" > "$LOCK_FILE"
}

# ─── Cleanup and rollback ────────────────────────────────────────────────────────
cleanup() {
    rm -f "$LOCK_FILE" 2>/dev/null || true
    [ -n "$GPG_HOME" ] && rm -rf "$GPG_HOME" 2>/dev/null || true
    [ -n "$TMPDIR" ] && rm -rf "$TMPDIR" 2>/dev/null || true
}

rollback() {
    local exit_code=${1:-1}
    write_progress "failed" 0 "Update failed (exit $exit_code) — rolling back..."
    write_state "rollback"

    # Remove any partial .new binaries — atomic renames mean the live binary
    # is still intact if a .new file exists.
    find "$BIN_DIR" -name "6dainas-*.new" -delete 2>/dev/null || true
    audit_log "Partial .new binaries removed."

    if [ -d "$BACKUP_DIR" ] && [ -n "$(ls -A "$BACKUP_DIR" 2>/dev/null)" ]; then
        for f in "$BACKUP_DIR"/*; do
            [ -f "$f" ] || continue
            fname=$(basename "$f")
            cp -f "$f" "$BIN_DIR/$fname" 2>/dev/null || true
            chmod +x "$BIN_DIR/$fname" 2>/dev/null || true
        done
        write_progress "failed" 0 "Binaries restored from backup."
    else
        write_progress "failed" 0 "WARNING: No backup available — manual recovery may be required."
    fi

    # Best-effort restart — may fail if binaries are corrupt (acceptable)
    systemctl restart $SERVICES 2>/dev/null || true
    write_progress "failed" 0 "Services restarted after rollback. Update failed."
    write_state "failed"
}

# Single trap for ERR — calls rollback then cleanup.
# EXIT trap always runs cleanup regardless of success/failure.
trap 'rollback $?' ERR
trap 'cleanup'    EXIT

# ─── Phase 5: Boot recovery check ────────────────────────────────────────────────
# Detects a previous run that left the state machine in a non-terminal state.
# This can happen if the system was power-cycled mid-install.
check_interrupted_update() {
    local state
    state=$(read_state)
    case "$state" in
        success|failed|rollback|none) return 0 ;;
        *)
            audit_log "Interrupted install detected (state: $state). Recovering..."

            # Remove any partial .new binaries — the renamed binary is already safe.
            local removed=0
            while IFS= read -r -d '' f; do
                rm -f "$f"
                removed=$((removed + 1))
                audit_log "Removed partial binary: $(basename "$f")"
            done < <(find "$BIN_DIR" -name "6dainas-*.new" -print0 2>/dev/null)

            if [ "$removed" -gt 0 ]; then
                write_progress "failed" 0 \
                    "Boot recovery: removed $removed partial .new binaries from interrupted install."
            fi

            # If we have binaries missing (rename completed but services not started),
            # the backup can restore them.
            if [ -d "$BACKUP_DIR" ]; then
                for bin in $BINARIES; do
                    if [ ! -f "$BIN_DIR/$bin" ]; then
                        if [ -f "$BACKUP_DIR/$bin" ]; then
                            cp -f "$BACKUP_DIR/$bin" "$BIN_DIR/$bin"
                            chmod +x "$BIN_DIR/$bin"
                            audit_log "Boot recovery: restored missing binary $bin from backup."
                        fi
                    fi
                done
            fi

            write_state "recovered"
            write_progress "failed" 0 \
                "Boot recovery complete (from state: $state). Previous update may need retry."
            ;;
    esac
}

# ─── Phase 3: GPG Infrastructure ─────────────────────────────────────────────────
# TOFU (Trust On First Install):
#   - No signing.pub present → WARNING only (skip verification)
#   - signing.pub present    → HARD FAIL on missing/invalid/unknown-key signature
#
# This design allows the first installation to bootstrap trust, after which
# all subsequent OTA updates are cryptographically verified.
gpg_init() {
    if ! command -v gpg >/dev/null 2>&1; then
        audit_log "WARNING: gpg binary not found — signature verification unavailable."
        return
    fi

    if [ ! -f "$SIGNING_KEY_PATH" ]; then
        audit_log "WARNING: No signing key at $SIGNING_KEY_PATH — TOFU mode (skip verification)."
        audit_log "         After first install, the signing key is installed and verification is mandatory."
        return
    fi

    GPG_HOME=$(mktemp -d /tmp/6dainas-gpg-XXXXXX)
    chmod 700 "$GPG_HOME"

    if ! GNUPGHOME="$GPG_HOME" gpg --batch --quiet --import "$SIGNING_KEY_PATH" 2>/dev/null; then
        audit_log "ERROR: Failed to import signing key from $SIGNING_KEY_PATH."
        rm -rf "$GPG_HOME"; GPG_HOME=""
        return
    fi

    local fingerprint uid
    fingerprint=$(GNUPGHOME="$GPG_HOME" gpg --batch --quiet --with-colons \
        --fingerprint 2>/dev/null | awk -F: '/^fpr/{print $10; exit}' || echo "unknown")
    uid=$(GNUPGHOME="$GPG_HOME" gpg --batch --quiet --with-colons \
        --list-keys 2>/dev/null | awk -F: '/^uid/{print $10; exit}' || echo "unknown")

    audit_log "Signing key loaded: UID=$uid FPR=${fingerprint:0:16}..."
    GPG_AVAILABLE=true
    GPG_REQUIRED=true
}

gpg_verify_signature() {
    local archive="$1"
    local sig_file="$2"

    # If key is not configured: skip (TOFU mode)
    if [ "$GPG_AVAILABLE" != "true" ]; then
        if [ "$GPG_REQUIRED" = "true" ]; then
            # Should not happen (GPG_REQUIRED only set when GPG_AVAILABLE=true)
            write_progress "failed" 0 "SECURITY: GPG required but unavailable. Aborting."
            exit 1
        fi
        audit_log "GPG verification skipped (no signing key configured — TOFU mode)."
        return 0
    fi

    # If key IS configured: missing signature file is a hard failure.
    if [ ! -f "$sig_file" ]; then
        write_progress "failed" 0 \
            "SECURITY FAILURE: Signature file missing for $(basename "$archive")."
        write_progress "failed" 0 \
            "A signing key is configured — unsigned releases are REJECTED."
        write_progress "failed" 0 \
            "If this is a legitimate release, ensure .asc was uploaded to GitHub."
        exit 1
    fi

    audit_log "Verifying GPG signature for: $(basename "$archive")"

    local verify_output
    if verify_output=$(GNUPGHOME="$GPG_HOME" gpg --batch --quiet \
            --status-fd 1 --verify "$sig_file" "$archive" 2>/dev/null); then
        if echo "$verify_output" | grep -q "GOODSIG"; then
            local signer
            signer=$(echo "$verify_output" | grep "GOODSIG" | awk '{$1=$2=""; print $0}' | xargs)
            audit_log "GPG signature VALID ✓ — signed by: $signer"
        else
            audit_log "GPG signature VALID ✓ (status: $verify_output)"
        fi
    else
        # Detect specific failure modes for actionable error messages
        if GNUPGHOME="$GPG_HOME" gpg --batch --quiet --verify "$sig_file" "$archive" 2>&1 \
                | grep -qi "no public key"; then
            write_progress "failed" 0 \
                "SECURITY FAILURE: Signature made by an UNKNOWN KEY — release rejected."
            write_progress "failed" 0 \
                "This could indicate a compromised release pipeline or wrong signing key."
        else
            write_progress "failed" 0 \
                "SECURITY FAILURE: GPG signature INVALID — archive rejected."
            write_progress "failed" 0 \
                "The release may have been tampered with after signing."
        fi
        exit 1
    fi
}

# ─── Phase 1: Safe Archive Extraction ────────────────────────────────────────────
# Prevents: path traversal (../), absolute paths (/etc/passwd), symlink escapes,
# and post-extraction symlink pivots.
#
# Attack vectors mitigated:
#   1. Zip-slip / tar-slip: entries like ../../etc/cron.d/backdoor
#   2. Absolute path overwrite: entries like /usr/bin/ssh
#   3. Symlink escape: create symlink inside archive pointing outside TMPDIR,
#      then extract files that follow it
#   4. Post-extraction pivot: symlink added by step 3 targets a real system path
safe_extract() {
    local archive="$1"
    local dest="$2"
    local real_dest

    real_dest=$(realpath -m "$dest")
    audit_log "Starting archive security audit: $(basename "$archive") → $real_dest"

    local unsafe_count=0
    local entry_count=0

    # ── PRE-EXTRACTION: validate every entry without touching the filesystem ─────
    while IFS= read -r entry; do
        entry_count=$((entry_count + 1))

        # Normalize: strip leading "./" (tar -t prefix)
        local clean_entry="${entry#./}"

        # REJECT: absolute paths (e.g., /usr/bin/evil, /etc/cron.d/backdoor)
        if [[ "$entry" == /* ]]; then
            audit_log "REJECT absolute path: '$entry'"
            unsafe_count=$((unsafe_count + 1))
            continue
        fi

        # REJECT: null-byte injection in path component
        # Bash cannot hold null bytes in strings, but the pipe can pass them.
        # We detect by checking if the entry contains non-printable characters.
        if printf '%s' "$entry" | grep -qP '[^\x09\x0A\x20-\x7E]' 2>/dev/null; then
            audit_log "REJECT non-printable characters in path: (binary)"
            unsafe_count=$((unsafe_count + 1))
            continue
        fi

        # REJECT: path traversal — any component that is literally ".."
        # Handles: ../../etc, foo/../../../bar, etc.
        if [[ "$clean_entry" == *"/../"* ]] || \
           [[ "$clean_entry" == *"/.."   ]] || \
           [[ "$clean_entry" == "../"*   ]] || \
           [[ "$clean_entry" == ".."     ]]; then
            audit_log "REJECT path traversal: '$entry'"
            unsafe_count=$((unsafe_count + 1))
            continue
        fi

        # REJECT: resolved path escapes destination directory
        local resolved
        resolved=$(realpath -m "${real_dest}/${clean_entry}" 2>/dev/null || echo "")
        if [ -z "$resolved" ] || [[ "$resolved" != "$real_dest"* ]]; then
            audit_log "REJECT escape: '$entry' resolves to '$resolved'"
            unsafe_count=$((unsafe_count + 1))
        fi

    done < <(tar -tzf "$archive" 2>/dev/null)

    if [ "$unsafe_count" -gt 0 ]; then
        write_progress "failed" 0 \
            "SECURITY: Archive rejected — $unsafe_count unsafe entries detected."
        write_progress "failed" 0 \
            "This may indicate a malicious or corrupted release. Aborting."
        exit 1
    fi

    audit_log "Pre-extraction audit passed: $entry_count entries, 0 violations."

    # ── EXTRACTION: safe flags to prevent privilege/ownership attacks ─────────────
    tar -xzf "$archive" \
        --no-overwrite-dir \
        --no-same-owner \
        --no-same-permissions \
        -C "$dest" 2>/dev/null

    # ── POST-EXTRACTION: validate all symlinks don't escape TMPDIR ───────────────
    local symlink_escape=0
    while IFS= read -r symlink; do
        local target
        target=$(readlink -f "$symlink" 2>/dev/null || echo "DEAD")

        if [ "$target" = "DEAD" ]; then
            # Dead symlink — harmless but suspicious; remove it.
            audit_log "Removing dead symlink: $symlink"
            rm -f "$symlink"
            continue
        fi

        if [[ "$target" != "$real_dest"* ]]; then
            audit_log "REJECT symlink escape post-extraction: $symlink → $target"
            rm -f "$symlink"
            symlink_escape=$((symlink_escape + 1))
        fi
    done < <(find "$dest" -type l 2>/dev/null)

    if [ "$symlink_escape" -gt 0 ]; then
        write_progress "failed" 0 \
            "SECURITY: $symlink_escape symlinks escaping TMPDIR detected post-extraction."
        write_progress "failed" 0 \
            "Symlinks removed. Archive rejected as potentially malicious."
        exit 1
    fi

    audit_log "Post-extraction symlink audit passed ✓"
    audit_log "Extraction integrity summary: $entry_count entries validated, 0 violations."
}

# ═══════════════════════════════════════════════════════════════════════════════
#  MAIN UPDATE FLOW
# ═══════════════════════════════════════════════════════════════════════════════

# Acquire lock before doing anything meaningful
acquire_lock

# Boot recovery: detect and heal interrupted installs
check_interrupted_update

# Initialize GPG (may set GPG_AVAILABLE and GPG_REQUIRED)
gpg_init

# ── Pre-flight: disk space ─────────────────────────────────────────────────────
REQUIRED_MB=500
AVAILABLE_MB=$(df /tmp --output=avail -m | tail -1 | tr -d ' ')
if [ "${AVAILABLE_MB:-0}" -lt "$REQUIRED_MB" ]; then
    write_progress "failed" 0 \
        "Insufficient disk space: need ${REQUIRED_MB}MB in /tmp, have ${AVAILABLE_MB}MB."
    exit 1
fi
audit_log "Disk pre-flight passed: ${AVAILABLE_MB}MB available in /tmp."

# ── Step 1: Resolve latest release tag ────────────────────────────────────────
CURRENT_STATUS="downloading"
CURRENT_PROGRESS=5
write_progress "downloading" 5 "Checking latest release from GitHub..."
write_state "fetching"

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

# ── Step 2: Construct download URLs ───────────────────────────────────────────
ARCH=$(uname -m)
case "$ARCH" in
    x86_64)  ARCH_SUFFIX="amd64" ;;
    aarch64) ARCH_SUFFIX="arm64" ;;
    armv7l)  ARCH_SUFFIX="armv7" ;;
    *)        ARCH_SUFFIX="$ARCH" ;;
esac

TARBALL="6dainas-${LATEST_TAG}-linux-${ARCH_SUFFIX}.tar.gz"
BASE_URL="https://github.com/${REPO}/releases/download/${LATEST_TAG}"
DOWNLOAD_URL="${BASE_URL}/${TARBALL}"
SHA256_URL="${DOWNLOAD_URL}.sha256"
SIG_URL="${DOWNLOAD_URL}.asc"

write_progress "downloading" 15 "Downloading ${TARBALL} (${ARCH_SUFFIX})..."

# ── Step 3: Download release archive ──────────────────────────────────────────
TMPDIR=$(mktemp -d /tmp/6dainas-update-XXXXXX)
write_state "downloading"

curl -fsSL --connect-timeout 30 --max-time 300 \
    "$DOWNLOAD_URL" -o "$TMPDIR/release.tar.gz" || {
    write_progress "failed" 0 "Download failed: ${DOWNLOAD_URL}"
    exit 1
}

write_progress "downloading" 35 \
    "Download complete ($(du -sh "$TMPDIR/release.tar.gz" | cut -f1))."

# ── Step 3a: SHA256 checksum verification ─────────────────────────────────────
write_state "verifying_sha256"
CURRENT_PROGRESS=37
log "Fetching SHA256 checksum..."

EXPECTED_SHA256=$(curl -fsSL --connect-timeout 10 "$SHA256_URL" 2>/dev/null \
    | awk '{print $1}' || true)

if [ -n "$EXPECTED_SHA256" ]; then
    log "Verifying SHA256..."
    ACTUAL_SHA256=$(sha256sum "$TMPDIR/release.tar.gz" | awk '{print $1}')
    if [ "$EXPECTED_SHA256" != "$ACTUAL_SHA256" ]; then
        write_progress "failed" 0 "SHA256 MISMATCH — refusing to install corrupted archive."
        write_progress "failed" 0 "Expected: ${EXPECTED_SHA256}"
        write_progress "failed" 0 "Got:      ${ACTUAL_SHA256}"
        exit 1
    fi
    audit_log "SHA256 verified ✓ (${ACTUAL_SHA256:0:16}...)"
    write_progress "downloading" 39 "SHA256 checksum verified ✓"
else
    write_progress "downloading" 38 \
        "WARNING: No .sha256 file for this release — checksum verification skipped."
fi

# ── Step 3b: GPG signature verification ───────────────────────────────────────
write_state "verifying_gpg"
CURRENT_PROGRESS=40
log "Fetching GPG signature..."

SIG_DOWNLOADED=false
if curl -fsSL --connect-timeout 10 "$SIG_URL" \
        -o "$TMPDIR/release.tar.gz.asc" 2>/dev/null; then
    SIG_DOWNLOADED=true
fi

if [ "$SIG_DOWNLOADED" = "true" ]; then
    gpg_verify_signature "$TMPDIR/release.tar.gz" "$TMPDIR/release.tar.gz.asc"
    write_progress "downloading" 41 "GPG signature verified ✓"
elif [ "$GPG_REQUIRED" = "true" ]; then
    # Signing key IS configured but no .asc file found — hard failure.
    write_progress "failed" 0 \
        "SECURITY FAILURE: Signing key is configured but no .asc signature found for this release."
    write_progress "failed" 0 \
        "Unsigned releases are REJECTED when a signing key is installed."
    exit 1
else
    write_progress "downloading" 41 \
        "NOTE: No GPG signature for this release (TOFU mode — install signing key for full verification)."
fi

# ── Step 4: Safe archive extraction ───────────────────────────────────────────
write_state "extracting"
CURRENT_STATUS="installing"
CURRENT_PROGRESS=42
log "Performing security-validated archive extraction..."

safe_extract "$TMPDIR/release.tar.gz" "$TMPDIR"
write_progress "installing" 50 "Archive extracted and security-validated ✓"

# ── Step 5: Backup current binaries ───────────────────────────────────────────
write_state "backing_up"
CURRENT_PROGRESS=52
log "Backing up current binaries to ${BACKUP_DIR}..."

mkdir -p "$BACKUP_DIR"
backup_count=0
for bin in $BINARIES; do
    if [ -f "$BIN_DIR/$bin" ]; then
        cp -f "$BIN_DIR/$bin" "$BACKUP_DIR/$bin"
        chmod --reference="$BIN_DIR/$bin" "$BACKUP_DIR/$bin" 2>/dev/null || true
        log "  backed up: $bin"
        backup_count=$((backup_count + 1))
    fi
done
audit_log "Backup complete: $backup_count binaries → $BACKUP_DIR"
write_progress "installing" 56 "Backup complete ($backup_count binaries)."

# ── Step 6: Phase 2 — Atomic binary installation ──────────────────────────────
# Strategy: write to <dest>.new, then rename(2) atomically.
# rename(2) is atomic on Linux — a power failure cannot leave a partially-written
# binary at the destination path. Either the old binary is there, or the new one.
# The .new file is the only possible partial-state artifact.
write_state "installing"
CURRENT_PROGRESS=60
log "Installing new binaries (atomic swap)..."

INSTALLED=0
while IFS= read -r -d '' newbin; do
    fname=$(basename "$newbin")
    dest="${BIN_DIR}/${fname}"
    dest_new="${dest}.new"

    # Step A: Write to temporary .new file (not yet live)
    install -m 0755 "$newbin" "$dest_new"

    # Step B: Atomic rename — from this point the binary is live.
    # If the system crashes between A and B: .new exists, dest is the old binary.
    # The boot recovery service or next update run cleans up .new files.
    mv -f "$dest_new" "$dest"

    log "  installed: $fname (atomic)"
    INSTALLED=$((INSTALLED + 1))
done < <(find "$TMPDIR" -path "*/usr/bin/6dainas-*" -type f -print0 2>/dev/null)

if [ "$INSTALLED" -eq 0 ]; then
    write_progress "failed" 0 \
        "No 6dainas-* binaries found in release archive — is this the correct release format?"
    exit 1
fi

audit_log "Atomic install complete: $INSTALLED binaries installed."
write_state "binaries_installed"
write_progress "installing" 75 "Installed ${INSTALLED} binaries (atomic swap ✓)."

# ── Step 7: Install UI assets ─────────────────────────────────────────────────
CURRENT_PROGRESS=78
WWW_SRC=$(find "$TMPDIR" -name "index.html" -path "*/www/*" \
    -print -quit 2>/dev/null | xargs -I{} dirname {} 2>/dev/null || true)

if [ -n "$WWW_SRC" ]; then
    log "Installing UI assets from ${WWW_SRC}..."
    mkdir -p "$WWW_DIR"
    # Sync UI assets — remove obsolete files to prevent serving stale chunks
    rsync -a --delete "$WWW_SRC/" "$WWW_DIR/" 2>/dev/null \
        || cp -r "$WWW_SRC"/. "$WWW_DIR/"
    write_progress "installing" 82 "UI assets installed."
else
    log "No UI assets found in archive — skipping."
fi

# ── Step 8: Write new version file ────────────────────────────────────────────
echo "$LATEST_VERSION" > "$CONF_DIR/version"
write_progress "installing" 84 "Version updated → ${LATEST_VERSION}"
write_state "version_written"

# ── Step 8b: Ensure app-management has a valid app store source ───────────────
APP_MGMT_CONF="$CONF_DIR/app-management.conf"
APP_STORE_URL="https://github.com/iampmpksamy/6DAiNAS-OS/releases/latest/download/linux-all-appstore.zip"
if [ -f "$APP_MGMT_CONF" ]; then
    if ! grep -q "^appstore\s*=" "$APP_MGMT_CONF" 2>/dev/null; then
        printf '\n[server]\nappstore = %s\n' "$APP_STORE_URL" >> "$APP_MGMT_CONF"
        audit_log "App store source added to app-management.conf"
    fi
fi

# ── Step 8a: Restore config file permissions ──────────────────────────────────
# OTA runs as root, so files written to /etc/6dainas/ land as root:root.
# Services run as 6dainas (non-root) and must read/write these files.
# Restore correct ownership and mode on every file we may have touched.
log "Restoring config permissions (6dainas:6dainas, mode 0640)..."
chown -R 6dainas:6dainas "$CONF_DIR" 2>/dev/null || true
find "$CONF_DIR" -type d -exec chmod 750 {} \; 2>/dev/null || true
find "$CONF_DIR" -type f -exec chmod 640 {} \; 2>/dev/null || true
audit_log "Config permission restoration complete (CONF_DIR=${CONF_DIR})."
write_progress "installing" 85 "Config permissions restored ✓"

# ── Step 9: Restart services ───────────────────────────────────────────────────
CURRENT_STATUS="restarting"
CURRENT_PROGRESS=87
write_progress "restarting" 87 "Stopping services for cutover..."
write_state "restarting"

systemctl stop $SERVICES 2>/dev/null || true

write_progress "restarting" 91 "Starting updated services..."

# Ordered restart: gateway first (writes management.url) → message-bus → local-storage → rest
# local-storage must be up before user-service so "local-storage" event types are registered
systemctl start 6dainas-gateway 2>/dev/null || true
sleep 3
systemctl start 6dainas-message-bus 2>/dev/null || true
sleep 2
systemctl start 6dainas-local-storage 2>/dev/null || true
sleep 2
systemctl start 6dainas-user-service 6dainas-app-management 6dainas-main 2>/dev/null || true

write_progress "restarting" 96 "Services started. Running health check..."
sleep 4

verify_services() {
    local retries=3
    local wait=10
    for i in $(seq 1 $retries); do
        if systemctl is-active --quiet 6dainas-main 2>/dev/null \
           && systemctl is-active --quiet 6dainas-gateway 2>/dev/null; then
            return 0
        fi
        if [ "$i" -lt "$retries" ]; then
            write_progress "restarting" $((96 + i)) \
                "Services not all active yet — retry $i/${retries} in ${wait}s..."
            sleep "$wait"
        fi
    done
    return 1
}

if verify_services; then
    write_progress "success" 100 \
        "6DAiNAS-OS updated to ${LATEST_TAG} successfully! ✓"
    write_state "success"
else
    write_progress "failed" 0 \
        "Services failed to come up after update — triggering rollback."
    exit 1
fi

# ─── Cleanup on clean exit ───────────────────────────────────────────────────
# Traps handle the rest; clear ERR trap so cleanup() alone runs on EXIT.
rm -rf "$TMPDIR"; TMPDIR=""
[ -n "$GPG_HOME" ] && { rm -rf "$GPG_HOME"; GPG_HOME=""; }
rm -f "$LOCK_FILE"
trap - ERR
audit_log "Update complete. Lock released. Temporary files removed."
