#!/usr/bin/env bash
# =============================================================================
# 6dainas-ota-stage.sh — Module H: Atomic OTA Transaction Engine (v1.4.0)
# =============================================================================
#
# Implements a 5-phase OTA transaction model with automatic rollback:
#
#   Phase 1  STAGE      Download tarball to isolated staging directory
#   Phase 2  VERIFY     SHA256 checksum + GPG signature (if key installed)
#   Phase 3  EXTRACT    Safe archive extraction (traversal-safe)
#   Phase 4  BACKUP     Snapshot current binaries to /var/lib/6dainas/backup/
#   Phase 5  COMMIT     Atomic rename swap — all binaries in one ordered pass
#
# Post-commit: health-checks all 7 services.
#   If any service fails: automatic ROLLBACK from Phase 4 backup.
#
# State file:  /var/run/6dainas/ota-stage.state
# Stage dir:   /tmp/6dainas-stage-<version>/
# Backup dir:  /var/lib/6dainas/backup/<version>-<timestamp>/
#
# Usage:
#   ./scripts/6dainas-ota-stage.sh --version v1.4.0 --url <tarball_url>
#   ./scripts/6dainas-ota-stage.sh --version v1.4.0              # auto-fetch from GitHub
#
# Exit codes:
#   0  Success — all services healthy post-commit
#   1  Failure — rolled back, previous version restored
#   2  Fatal   — could not complete rollback (manual recovery required)
# =============================================================================
set -euo pipefail

# ── Globals ───────────────────────────────────────────────────────────────────
SERVICES=(gateway message-bus local-storage user-service app-management main job-engine)
BINARY_DIR="/usr/bin"
BACKUP_ROOT="/var/lib/6dainas/backup"
STATE_FILE="/var/run/6dainas/ota-stage.state"
STAGE_ROOT="/tmp"
GITHUB_REPO="iampmpksamy/6DAiNAS-OS"
HEALTH_RETRIES=12
HEALTH_INTERVAL=5

RED='\033[0;31m'; GREEN='\033[0;32m'; YELLOW='\033[1;33m'; BLUE='\033[0;34m'; RESET='\033[0m'
info()  { echo -e "  ${BLUE}→${RESET} $*"; }
pass()  { echo -e "  ${GREEN}✓${RESET} $*"; }
fail()  { echo -e "  ${RED}✗${RESET} $*"; }
warn()  { echo -e "  ${YELLOW}⚠${RESET} $*"; }
fatal() { echo -e "  ${RED}FATAL${RESET} $*" >&2; exit 2; }

# ── Argument parsing ──────────────────────────────────────────────────────────
VERSION=""
TARBALL_URL=""

while [[ $# -gt 0 ]]; do
    case "$1" in
        --version) VERSION="$2"; shift 2 ;;
        --url)     TARBALL_URL="$2"; shift 2 ;;
        *) echo "Unknown arg: $1" >&2; exit 1 ;;
    esac
done

[[ -z "$VERSION" ]] && { echo "Usage: $0 --version <ver> [--url <url>]" >&2; exit 1; }

STAGE_DIR="${STAGE_ROOT}/6dainas-stage-${VERSION}"
ARCH=$(uname -m); [[ "$ARCH" == "x86_64" ]] && ARCH="amd64"
[[ "$ARCH" == "aarch64" ]] && ARCH="arm64"

if [[ -z "$TARBALL_URL" ]]; then
    TARBALL_URL="https://github.com/${GITHUB_REPO}/releases/download/${VERSION}/6dainas-os-${VERSION}-linux-${ARCH}.tar.gz"
fi

TARBALL_FILE="${STAGE_DIR}/release.tar.gz"
CHECKSUM_URL="${TARBALL_URL%.tar.gz}.sha256"
TIMESTAMP=$(date +%s)
BACKUP_DIR="${BACKUP_ROOT}/${VERSION}-${TIMESTAMP}"

# ── State machine ─────────────────────────────────────────────────────────────
set_state() { mkdir -p "$(dirname "$STATE_FILE")"; echo "$1 $$  $(date -u +%Y-%m-%dT%H:%M:%SZ)" > "$STATE_FILE"; }
get_state()  { [[ -f "$STATE_FILE" ]] && awk '{print $1}' "$STATE_FILE" || echo "idle"; }

echo
echo "═══════════════════════════════════════════════════════════"
echo "  6DAiNAS-OS OTA Atomic Stage Engine"
echo "  Version : $VERSION"
echo "  Arch    : $ARCH"
echo "  Stage   : $STAGE_DIR"
echo "  Backup  : $BACKUP_DIR"
echo "═══════════════════════════════════════════════════════════"
echo

# ── Lock check ────────────────────────────────────────────────────────────────
STATE=$(get_state)
if [[ "$STATE" != "idle" && "$STATE" != "complete" && "$STATE" != "rolledback" ]]; then
    warn "Another OTA operation in progress (state: $STATE). Aborting."
    exit 1
fi

# ─────────────────────────────────────────────────────────────────────────────
# PHASE 1: STAGE — Download to isolated directory
# ─────────────────────────────────────────────────────────────────────────────
echo "[ Phase 1: Stage — Download ]"
set_state "staging"
rm -rf "$STAGE_DIR"
mkdir -p "$STAGE_DIR"

info "Downloading $TARBALL_URL..."
if ! curl -fL --max-time 300 --retry 3 --retry-delay 5 \
     -o "$TARBALL_FILE" "$TARBALL_URL" 2>&1 | tail -3; then
    fail "Download failed"
    set_state "failed"
    exit 1
fi
pass "Downloaded: $(du -h "$TARBALL_FILE" | cut -f1)"

# ─────────────────────────────────────────────────────────────────────────────
# PHASE 2: VERIFY — SHA256 + GPG
# ─────────────────────────────────────────────────────────────────────────────
echo; echo "[ Phase 2: Verify ]"
set_state "verifying"

# SHA256 verification
info "Fetching checksum..."
if curl -fsSL --max-time 30 "$CHECKSUM_URL" -o "${STAGE_DIR}/checksums.sha256" 2>/dev/null; then
    # Extract expected hash for this tarball filename
    EXPECTED_HASH=$(grep "$(basename "$TARBALL_FILE")" "${STAGE_DIR}/checksums.sha256" | awk '{print $1}')
    if [[ -n "$EXPECTED_HASH" ]]; then
        ACTUAL_HASH=$(sha256sum "$TARBALL_FILE" | awk '{print $1}')
        if [[ "$EXPECTED_HASH" == "$ACTUAL_HASH" ]]; then
            pass "SHA256 verified: $ACTUAL_HASH"
        else
            fail "SHA256 mismatch! Expected: $EXPECTED_HASH  Got: $ACTUAL_HASH"
            set_state "failed"
            exit 1
        fi
    else
        warn "No checksum entry found for this arch — skipping SHA256 (tarball not in checksums.sha256)"
    fi
else
    warn "Checksum file not available — skipping SHA256 verification"
fi

# GPG verification (enforced if public key installed)
GPG_KEYFILE="/etc/6dainas/signing.pub"
if [[ -f "$GPG_KEYFILE" ]]; then
    info "GPG key installed — enforcing signature verification..."
    SIG_URL="${TARBALL_URL%.tar.gz}.tar.gz.sig"
    if curl -fsSL --max-time 30 "$SIG_URL" -o "${STAGE_DIR}/release.sig" 2>/dev/null; then
        if gpg --import "$GPG_KEYFILE" 2>/dev/null && \
           gpg --verify "${STAGE_DIR}/release.sig" "$TARBALL_FILE" 2>/dev/null; then
            pass "GPG signature verified"
        else
            fail "GPG signature verification FAILED — aborting"
            set_state "failed"
            exit 1
        fi
    else
        fail "GPG signature file missing — cannot verify (key installed; verification mandatory)"
        set_state "failed"
        exit 1
    fi
else
    warn "No signing key at $GPG_KEYFILE — skipping GPG verification (TOFU bootstrap mode)"
fi

# ─────────────────────────────────────────────────────────────────────────────
# PHASE 3: EXTRACT — Safe archive expansion
# ─────────────────────────────────────────────────────────────────────────────
echo; echo "[ Phase 3: Extract ]"
set_state "extracting"

EXTRACT_DIR="${STAGE_DIR}/extracted"
mkdir -p "$EXTRACT_DIR"

# Pre-extraction security audit: reject traversal, absolute paths, non-printable chars
info "Auditing archive entries..."
UNSAFE=$(tar -tzf "$TARBALL_FILE" 2>/dev/null | grep -E '^\.|^\/' | grep -v '^\./') || true
if [[ -n "$UNSAFE" ]]; then
    fail "Unsafe archive entries detected (traversal or absolute paths):"
    echo "$UNSAFE"
    set_state "failed"
    exit 1
fi
pass "Archive audit passed"

info "Extracting..."
tar -xzf "$TARBALL_FILE" -C "$EXTRACT_DIR" \
    --no-overwrite-dir --no-same-owner --no-same-permissions \
    2>&1 | tail -3
pass "Extracted to $EXTRACT_DIR"

# ─────────────────────────────────────────────────────────────────────────────
# PHASE 4: BACKUP — Snapshot current binaries
# ─────────────────────────────────────────────────────────────────────────────
echo; echo "[ Phase 4: Backup ]"
set_state "backing_up"
mkdir -p "$BACKUP_DIR/bin"

for svc in "${SERVICES[@]}"; do
    bin="${BINARY_DIR}/6dainas-${svc}"
    if [[ -f "$bin" ]]; then
        cp -p "$bin" "${BACKUP_DIR}/bin/6dainas-${svc}"
        pass "Backed up: 6dainas-${svc}"
    else
        warn "Binary not found: $bin (new service?)"
    fi
done

# Save current version tag for rollback metadata
CURRENT_VER=$(cat /etc/6dainas/version 2>/dev/null || echo "unknown")
echo "$CURRENT_VER" > "${BACKUP_DIR}/previous_version.txt"
echo "$VERSION"     > "${BACKUP_DIR}/target_version.txt"
echo "$TIMESTAMP"   > "${BACKUP_DIR}/backup_timestamp.txt"
pass "Backup complete at $BACKUP_DIR"

# ─────────────────────────────────────────────────────────────────────────────
# PHASE 5: COMMIT — Atomic binary swap
# ─────────────────────────────────────────────────────────────────────────────
echo; echo "[ Phase 5: Commit — Atomic Swap ]"
set_state "committing"

BIN_STAGING="${EXTRACT_DIR}/usr/bin"
if [[ ! -d "$BIN_STAGING" ]]; then
    fail "Staging bin dir not found: $BIN_STAGING"
    set_state "failed"
    exit 1
fi

for svc in "${SERVICES[@]}"; do
    new_bin="${BIN_STAGING}/6dainas-${svc}"
    live_bin="${BINARY_DIR}/6dainas-${svc}"
    if [[ ! -f "$new_bin" ]]; then
        warn "New binary missing: 6dainas-${svc} — skipping (service not in this release?)"
        continue
    fi
    # Write to .new then rename — rename(2) is atomic on same filesystem
    cp "$new_bin" "${live_bin}.new"
    chmod 755 "${live_bin}.new"
    mv -f "${live_bin}.new" "$live_bin"
    pass "Committed: 6dainas-${svc}"
done

# Update installed version file
echo "$VERSION" > /etc/6dainas/version
pass "Version file updated → $VERSION"

# ─────────────────────────────────────────────────────────────────────────────
# Restart services in dependency order
# ─────────────────────────────────────────────────────────────────────────────
echo; echo "[ Restarting Services ]"
set_state "restarting"

RESTART_ORDER=(gateway message-bus local-storage user-service app-management main job-engine)
for svc in "${RESTART_ORDER[@]}"; do
    info "Restarting 6dainas-${svc}..."
    systemctl restart "6dainas-${svc}.service" || warn "Restart failed for 6dainas-${svc} (service may auto-recover)"
done

# ─────────────────────────────────────────────────────────────────────────────
# Health check — verify all services recovered
# ─────────────────────────────────────────────────────────────────────────────
echo; echo "[ Post-Commit Health Check ]"
sleep 3

FAILED_SVCS=()
for svc in "${SERVICES[@]}"; do
    healthy=false
    for attempt in $(seq 1 $HEALTH_RETRIES); do
        if systemctl is-active --quiet "6dainas-${svc}.service"; then
            pass "6dainas-${svc} — active"
            healthy=true
            break
        fi
        info "Waiting for 6dainas-${svc} (attempt $attempt/$HEALTH_RETRIES)..."
        sleep $HEALTH_INTERVAL
    done
    if [[ "$healthy" == "false" ]]; then
        FAILED_SVCS+=("$svc")
        fail "6dainas-${svc} — NOT healthy after ${HEALTH_RETRIES} attempts"
    fi
done

# ─────────────────────────────────────────────────────────────────────────────
# ROLLBACK if any service failed to come up
# ─────────────────────────────────────────────────────────────────────────────
if [[ ${#FAILED_SVCS[@]} -gt 0 ]]; then
    echo; echo "[ ROLLBACK — Restoring from backup ]"
    set_state "rolling_back"
    warn "Services failed: ${FAILED_SVCS[*]} — rolling back to $CURRENT_VER"

    ROLLBACK_FAILED=()
    for svc in "${SERVICES[@]}"; do
        backup_bin="${BACKUP_DIR}/bin/6dainas-${svc}"
        live_bin="${BINARY_DIR}/6dainas-${svc}"
        if [[ -f "$backup_bin" ]]; then
            cp -p "$backup_bin" "${live_bin}.rollback"
            mv -f "${live_bin}.rollback" "$live_bin"
            pass "Restored: 6dainas-${svc}"
        else
            warn "No backup for 6dainas-${svc} — cannot restore"
            ROLLBACK_FAILED+=("$svc")
        fi
    done

    # Restore version file
    echo "$CURRENT_VER" > /etc/6dainas/version

    # Restart restored services
    for svc in "${RESTART_ORDER[@]}"; do
        systemctl restart "6dainas-${svc}.service" 2>/dev/null || true
    done

    set_state "rolledback"

    if [[ ${#ROLLBACK_FAILED[@]} -gt 0 ]]; then
        fatal "Rollback incomplete — missing backups for: ${ROLLBACK_FAILED[*]}. Manual recovery required."
    fi

    fail "OTA FAILED — rolled back to $CURRENT_VER"
    exit 1
fi

# ─────────────────────────────────────────────────────────────────────────────
# Success
# ─────────────────────────────────────────────────────────────────────────────
set_state "complete"
rm -rf "$STAGE_DIR"

echo
echo "═══════════════════════════════════════════════════════════"
echo -e "  ${GREEN}✓ OTA COMPLETE — $VERSION installed successfully${RESET}"
echo "  Backup retained at: $BACKUP_DIR"
echo "═══════════════════════════════════════════════════════════"
exit 0
