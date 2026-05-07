#!/usr/bin/env bash
# 6DAiNAS-OS Atomic OTA Engine V2 (v2.0.0 Sprint.27)
#
# 7-phase atomic upgrade pipeline:
#   Stage 1: STAGE     — download + verify package signature
#   Stage 2: VERIFY    — checksum + build manifest check
#   Stage 3: EXTRACT   — extract to staging area with atomic swap
#   Stage 4: SNAPSHOT  — runtime state snapshot for rollback
#   Stage 5: COMMIT    — symlink swap (atomic on most Linux FSes)
#   Stage 6: HEALTHGATE — post-upgrade health gate (60s window)
#   Stage 7: FINALIZE  — service reload + cleanup; rollback on gate fail
#
# Usage:
#   6dainas-ota-v2.sh <package_url> <package_version> [--dry-run]
#
# Environment:
#   OTA_ED25519_PUBKEY — base64-encoded Ed25519 public key for signature verify
#   OTA_HEALTH_URL     — health check endpoint (default: http://127.0.0.1:8080/v1/health)
#   OTA_ROLLBACK_SECS  — seconds to wait for health gate (default: 60)

set -euo pipefail

PACKAGE_URL="${1:?Usage: $0 <package_url> <version>}"
VERSION="${2:?Usage: $0 <package_url> <version>}"
DRY_RUN="${3:-}"

INSTALL_DIR="/opt/6dainas"
STAGING_DIR="/opt/6dainas-staging"
SNAPSHOT_DIR="/opt/6dainas-snapshots"
ROLLBACK_LINK="/opt/6dainas-prev"
CURRENT_LINK="/opt/6dainas-current"

OTA_HEALTH_URL="${OTA_HEALTH_URL:-http://127.0.0.1:8080/v1/health}"
OTA_ROLLBACK_SECS="${OTA_ROLLBACK_SECS:-60}"

LOG_TAG="6dainas-ota-v2"
TIMESTAMP=$(date +%Y%m%d-%H%M%S)
SNAPSHOT_PATH="${SNAPSHOT_DIR}/${TIMESTAMP}"

log()  { logger -t "${LOG_TAG}" "$*"; echo "[OTA] $*"; }
fail() { log "FAILED: $*"; exit 1; }

dry_check() {
    if [[ "${DRY_RUN}" == "--dry-run" ]]; then
        log "DRY-RUN: would execute: $*"
        return 0
    fi
    "$@"
}

# ─────────────────────────────────────────
# Stage 1: STAGE — download + signature verify
# ─────────────────────────────────────────
stage_download() {
    log "Stage 1: STAGE — downloading ${PACKAGE_URL}"
    local pkg="/tmp/6dainas-ota-${VERSION}.tar.gz"
    local sig="/tmp/6dainas-ota-${VERSION}.tar.gz.sig"

    dry_check curl -fsSL -o "${pkg}" "${PACKAGE_URL}"
    dry_check curl -fsSL -o "${sig}" "${PACKAGE_URL}.sig"

    if [[ -n "${OTA_ED25519_PUBKEY:-}" ]] && command -v openssl &>/dev/null; then
        log "Stage 1: verifying Ed25519 signature..."
        echo "${OTA_ED25519_PUBKEY}" | base64 -d > /tmp/ota_pubkey.der
        dry_check openssl pkeyutl -verify -pubin -inkey /tmp/ota_pubkey.der \
            -rawin -in "${pkg}" -sigfile "${sig}" \
            || fail "Signature verification failed"
        rm -f /tmp/ota_pubkey.der
    else
        log "Stage 1: WARNING — skipping signature verify (OTA_ED25519_PUBKEY not set)"
    fi

    echo "${pkg}"
}

# ─────────────────────────────────────────
# Stage 2: VERIFY — checksum + manifest
# ─────────────────────────────────────────
stage_verify() {
    local pkg="$1"
    log "Stage 2: VERIFY — checksum + build manifest"

    local sha_url="${PACKAGE_URL%.tar.gz}.sha256"
    local expected_sha
    expected_sha=$(curl -fsSL "${sha_url}" 2>/dev/null | awk '{print $1}')

    if [[ -n "${expected_sha}" ]]; then
        local actual_sha
        actual_sha=$(sha256sum "${pkg}" | awk '{print $1}')
        [[ "${actual_sha}" == "${expected_sha}" ]] || fail "SHA-256 mismatch: expected ${expected_sha}, got ${actual_sha}"
        log "Stage 2: checksum OK (${actual_sha:0:16}...)"
    else
        log "Stage 2: WARNING — no SHA-256 manifest found at ${sha_url}"
    fi
}

# ─────────────────────────────────────────
# Stage 3: EXTRACT — atomic staging
# ─────────────────────────────────────────
stage_extract() {
    local pkg="$1"
    log "Stage 3: EXTRACT — extracting to ${STAGING_DIR}"

    dry_check rm -rf "${STAGING_DIR}"
    dry_check mkdir -p "${STAGING_DIR}"
    dry_check tar -xzf "${pkg}" -C "${STAGING_DIR}" --strip-components=1
    log "Stage 3: extraction complete"
}

# ─────────────────────────────────────────
# Stage 4: SNAPSHOT — runtime state backup
# ─────────────────────────────────────────
stage_snapshot() {
    log "Stage 4: SNAPSHOT — backing up runtime state to ${SNAPSHOT_PATH}"
    dry_check mkdir -p "${SNAPSHOT_PATH}"

    # Snapshot current binaries + config
    if [[ -L "${CURRENT_LINK}" ]]; then
        local current_target
        current_target=$(readlink "${CURRENT_LINK}")
        dry_check cp -a "${current_target}" "${SNAPSHOT_PATH}/binaries" 2>/dev/null || true
    fi

    # Snapshot SQLite databases
    if [[ -d /var/lib/6dainas/db ]]; then
        dry_check cp -a /var/lib/6dainas/db "${SNAPSHOT_PATH}/db" 2>/dev/null || true
    fi

    # Record current version
    echo "${VERSION}" > "${SNAPSHOT_PATH}/UPGRADING_FROM" 2>/dev/null || true
    log "Stage 4: snapshot saved at ${SNAPSHOT_PATH}"
}

# ─────────────────────────────────────────
# Stage 5: COMMIT — atomic symlink swap
# ─────────────────────────────────────────
stage_commit() {
    log "Stage 5: COMMIT — atomic symlink swap"
    local target="${INSTALL_DIR}-${VERSION}"

    dry_check mkdir -p "$(dirname "${INSTALL_DIR}")"
    dry_check cp -a "${STAGING_DIR}" "${target}"

    # Save previous link for rollback
    if [[ -L "${CURRENT_LINK}" ]]; then
        dry_check ln -sfn "$(readlink "${CURRENT_LINK}")" "${ROLLBACK_LINK}"
    fi

    # Atomic swap via ln -sfn (POSIX rename under the hood on most Linux)
    dry_check ln -sfn "${target}" "${CURRENT_LINK}"
    log "Stage 5: ${CURRENT_LINK} → ${target}"
}

# ─────────────────────────────────────────
# Stage 6: HEALTHGATE — 60s post-upgrade check
# ─────────────────────────────────────────
stage_healthgate() {
    log "Stage 6: HEALTHGATE — waiting up to ${OTA_ROLLBACK_SECS}s for health"

    # Reload services after symlink swap
    dry_check systemctl daemon-reload 2>/dev/null || true
    dry_check systemctl restart 6dainas-main 6dainas-message-bus 2>/dev/null || true

    local deadline=$(( SECONDS + OTA_ROLLBACK_SECS ))
    while (( SECONDS < deadline )); do
        local status
        status=$(curl -fsS -o /dev/null -w "%{http_code}" "${OTA_HEALTH_URL}" 2>/dev/null || echo "000")
        if [[ "${status}" == "200" ]]; then
            log "Stage 6: health gate PASSED (HTTP 200)"
            return 0
        fi
        log "Stage 6: health check ${status}, retrying in 5s... ($(( deadline - SECONDS ))s remaining)"
        sleep 5
    done

    log "Stage 6: health gate FAILED — initiating rollback"
    return 1
}

# ─────────────────────────────────────────
# Stage 7: FINALIZE or ROLLBACK
# ─────────────────────────────────────────
stage_finalize() {
    log "Stage 7: FINALIZE — cleaning up staging"
    dry_check rm -rf "${STAGING_DIR}"
    dry_check rm -f "/tmp/6dainas-ota-${VERSION}.tar.gz" "/tmp/6dainas-ota-${VERSION}.tar.gz.sig"

    # Keep last 3 snapshots
    if [[ -d "${SNAPSHOT_DIR}" ]]; then
        ls -1dt "${SNAPSHOT_DIR}"/20* 2>/dev/null | tail -n +4 | xargs rm -rf 2>/dev/null || true
    fi

    log "Stage 7: OTA upgrade to ${VERSION} COMPLETE"
}

stage_rollback() {
    log "Stage 7: ROLLBACK — reverting to previous version"
    if [[ -L "${ROLLBACK_LINK}" ]]; then
        dry_check ln -sfn "$(readlink "${ROLLBACK_LINK}")" "${CURRENT_LINK}"
        dry_check systemctl daemon-reload 2>/dev/null || true
        dry_check systemctl restart 6dainas-main 6dainas-message-bus 2>/dev/null || true
        log "Stage 7: rollback COMPLETE — reverted to $(readlink "${ROLLBACK_LINK}")"
    else
        fail "Rollback link ${ROLLBACK_LINK} not found — manual intervention required"
    fi
    exit 1
}

# ─────────────────────────────────────────
# Main pipeline
# ─────────────────────────────────────────
main() {
    log "6DAiNAS-OS OTA V2 — upgrading to ${VERSION}"
    [[ "${DRY_RUN}" == "--dry-run" ]] && log "Running in DRY-RUN mode"

    dry_check mkdir -p "${SNAPSHOT_DIR}"

    local pkg
    pkg=$(stage_download)
    stage_verify "${pkg}"
    stage_extract "${pkg}"
    stage_snapshot
    stage_commit

    if stage_healthgate; then
        stage_finalize
    else
        stage_rollback
    fi
}

main
