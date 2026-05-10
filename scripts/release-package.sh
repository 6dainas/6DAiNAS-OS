#!/usr/bin/env bash
# =============================================================================
# release-package.sh — 6DAiNAS-OS Release Packaging (Sprint.23 / Module 11)
# =============================================================================
#
# Creates all v1.3.0-rc.1 release artifacts:
#   release/
#     6dainas-<version>-<arch>.tar.gz    — per-arch release tarball
#     checksums.sha256                   — SHA256 of all tarballs
#     RELEASE_MANIFEST.json             — service version map + metadata
#     ROLLBACK_METADATA.json            — instructions for rolling back
#     RUNTIME_COMPATIBILITY.json        — OS/kernel compatibility matrix
#
# Usage:
#   ./scripts/release-package.sh [--version <tag>] [--arch amd64|arm64|armv7]
#
# Requires: go, tar, sha256sum, jq or python3
# =============================================================================

set -euo pipefail

RED='\033[0;31m'; GREEN='\033[0;32m'; YELLOW='\033[1;33m'; RESET='\033[0m'
info()  { echo -e "  \033[0;34m→\033[0m $*"; }
pass()  { echo -e "  ${GREEN}✓${RESET} $*"; }
fail()  { echo -e "  ${RED}✗${RESET} $*"; exit 1; }
warn()  { echo -e "  ${YELLOW}⚠${RESET} $*"; }

# ── Defaults ──────────────────────────────────────────────────────────────────
VERSION="${RELEASE_VERSION:-v1.3.0-rc.1}"
ARCH=""
BUILD_DATE=$(date -u +"%Y-%m-%dT%H:%M:%SZ")
RELEASE_DIR="./release"
SYSROOT_DIR="./release/sysroot"

if [[ "${1:-}" == "--version" ]]; then
    VERSION="$2"; shift 2
fi
if [[ "${1:-}" == "--arch" ]]; then
    ARCH="$2"; shift 2
fi

ARCHS=("amd64" "arm64" "armv7")
if [[ -n "$ARCH" ]]; then
    ARCHS=("$ARCH")
fi

SERVICES=(
    "gateway"
    "message-bus"
    "user-service"
    "local-storage"
    "app-management"
    "main"
    "job-engine"
)

SERVICE_PATHS=(
    "./services/gateway"
    "./services/message-bus"
    "./services/user-service"
    "./services/local-storage"
    "./services/app-management"
    "./services/main"
    "./services/job-engine"
)

BINARY_NAMES=(
    "6dainas-gateway"
    "6dainas-message-bus"
    "6dainas-user-service"
    "6dainas-local-storage"
    "6dainas-app-management"
    "6dainas-main"
    "6dainas-job-engine"
)

# ── Setup ─────────────────────────────────────────────────────────────────────
echo
echo "═══════════════════════════════════════════════════"
echo "  6DAiNAS-OS Release Package Builder"
echo "  Version: $VERSION"
echo "  Architectures: ${ARCHS[*]}"
echo "  Date: $BUILD_DATE"
echo "═══════════════════════════════════════════════════"
echo

rm -rf "$RELEASE_DIR"
mkdir -p "$RELEASE_DIR"

# ── Build UI ──────────────────────────────────────────────────────────────────
echo "[ Building UI ]"
if [[ -d "./ui" ]]; then
    if command -v pnpm &>/dev/null; then PKG_MGR="pnpm"; else PKG_MGR="npm"; fi
    info "Installing UI dependencies..."
    (cd ./ui && "$PKG_MGR" install --silent 2>&1 | tail -3) || warn "UI dep install had warnings"
    info "Building UI (production)..."
    (cd ./ui && NODE_ENV=production "$PKG_MGR" run build 2>&1 | tail -5) || fail "UI build failed"
    pass "UI build complete"
else
    warn "ui/ directory not found — skipping UI build"
fi

# ── Build per-architecture ─────────────────────────────────────────────────────
for GOARCH in "${ARCHS[@]}"; do
    echo
    echo "[ Building for linux/$GOARCH ]"
    GOARM=""
    if [[ "$GOARCH" == "armv7" ]]; then
        ACTUAL_GOARCH="arm"
        GOARM="7"
    else
        ACTUAL_GOARCH="$GOARCH"
    fi

    STAGING="$RELEASE_DIR/staging-$GOARCH"
    mkdir -p "$STAGING/usr/bin"
    mkdir -p "$STAGING/usr/share/6dainas/www"
    mkdir -p "$STAGING/etc/6dainas"
    mkdir -p "$STAGING/usr/lib/systemd/system"
    mkdir -p "$STAGING/var/lib/6dainas"

    # Build all services
    for i in "${!SERVICES[@]}"; do
        svc="${SERVICES[$i]}"
        svc_path="${SERVICE_PATHS[$i]}"
        bin_name="${BINARY_NAMES[$i]}"
        bin_out="$STAGING/usr/bin/$bin_name"

        info "Building $svc ($GOARCH)..."
        if CGO_ENABLED=0 GOOS=linux GOARCH="$ACTUAL_GOARCH" GOARM="$GOARM" \
            go build -trimpath \
            -ldflags "-s -w -X main.version=$VERSION -X main.buildDate=$BUILD_DATE" \
            -o "$bin_out" "$svc_path"; then
            pass "$bin_name → $(du -h "$bin_out" | cut -f1)"
        else
            fail "Build failed for $svc/$GOARCH — refusing to ship empty tarball"
        fi
    done

    # Copy UI assets
    if [[ -d "./ui/dist" ]]; then
        cp -r ./ui/dist/. "$STAGING/usr/share/6dainas/www/"
        pass "UI assets copied → www/"
    fi

    # Copy systemd units
    if [[ -d "./systemd" ]]; then
        cp ./systemd/6dainas-*.service "$STAGING/usr/lib/systemd/system/" 2>/dev/null || true
        cp ./systemd/6dainas-*.timer   "$STAGING/usr/lib/systemd/system/" 2>/dev/null || true
        pass "Systemd units copied"
    fi

    # Copy operational scripts to /usr/local/bin (OTA updater, recovery, etc.)
    if [[ -d "./scripts" ]]; then
        mkdir -p "$STAGING/usr/local/bin"
        for script in ./scripts/6dainas-*.sh; do
            [[ -f "$script" ]] || continue
            dest="$STAGING/usr/local/bin/$(basename "$script")"
            cp "$script" "$dest"
            chmod +x "$dest"
        done
        pass "Operational scripts copied → /usr/local/bin/"
    fi

    # Copy config samples
    find ./services -name "*.conf.sample" 2>/dev/null | while read -r f; do
        cp "$f" "$STAGING/etc/6dainas/" 2>/dev/null || true
    done

    # Create tarball with normalized ownership so files extract as root:root on
    # the target regardless of who built them. Without this, files extract with
    # the builder's UID/GID (e.g. host-user 1000:1000), causing permission issues
    # when bind-mounted into containers running as different UIDs.
    TARBALL="$RELEASE_DIR/6dainas-os-${VERSION}-linux-${GOARCH}.tar.gz"
    info "Creating tarball: $(basename "$TARBALL")..."
    tar --owner=root --group=root --numeric-owner -czf "$TARBALL" -C "$STAGING" .
    pass "Tarball: $(du -h "$TARBALL" | cut -f1)"

    # Cleanup staging
    rm -rf "$STAGING"
done

# ── SHA256 checksums ──────────────────────────────────────────────────────────
echo
echo "[ Generating Checksums ]"
(cd "$RELEASE_DIR" && sha256sum *.tar.gz > checksums.sha256 2>/dev/null || true)
if [[ -f "$RELEASE_DIR/checksums.sha256" ]]; then
    pass "checksums.sha256 written"
    cat "$RELEASE_DIR/checksums.sha256"
fi

# ── RELEASE_MANIFEST.json ─────────────────────────────────────────────────────
echo
echo "[ Generating Release Manifest ]"
python3 - <<EOF
import json, os, datetime

services = {}
for svc in ["gateway","message-bus","user-service","local-storage","app-management","main","job-engine"]:
    services["6dainas-" + svc] = {
        "version": "${VERSION}",
        "built_at": "${BUILD_DATE}",
    }

manifest = {
    "version": "${VERSION}",
    "release_type": "rc",
    "built_at": "${BUILD_DATE}",
    "built_by": "release-package.sh",
    "architectures": ${ARCHS[@]@Q}.split(),
    "services": services,
    "ui": {"version": "${VERSION}", "framework": "Vue 2", "bundle": "ui/dist"},
    "go_version": "1.22",
    "min_kernel": "5.4",
    "systemd_required": True,
}

with open("${RELEASE_DIR}/RELEASE_MANIFEST.json", "w") as f:
    json.dump(manifest, f, indent=2)
print("  ✓ RELEASE_MANIFEST.json written")
EOF

# ── ROLLBACK_METADATA.json ────────────────────────────────────────────────────
python3 - <<EOF
import json

rollback = {
    "from_version": "${VERSION}",
    "rollback_steps": [
        "1. Download previous release tarball from GitHub Releases",
        "2. Run: sudo systemctl stop 6dainas-*.service",
        "3. Run: sudo tar -xzf <prev-version>.tar.gz -C /",
        "4. Run: sudo systemctl daemon-reload",
        "5. Run: sudo systemctl start 6dainas-gateway.service",
        "6. Run: sudo systemctl start 6dainas-message-bus.service 6dainas-user-service.service 6dainas-local-storage.service 6dainas-app-management.service 6dainas-main.service 6dainas-job-engine.service",
        "7. Verify: curl http://localhost/ping",
        "8. Verify: curl http://localhost/v1/system/health"
    ],
    "automatic_rollback_script": "scripts/6dainas-update-recover.sh",
    "state_preserved": ["sqlite databases in /var/lib/6dainas/", "config files in /etc/6dainas/"],
    "state_lost_on_rollback": ["job-engine queue state (if schema changed)", "new config fields"]
}

with open("${RELEASE_DIR}/ROLLBACK_METADATA.json", "w") as f:
    json.dump(rollback, f, indent=2)
print("  ✓ ROLLBACK_METADATA.json written")
EOF

# ── RUNTIME_COMPATIBILITY.json ────────────────────────────────────────────────
python3 - <<EOF
import json

compat = {
    "version": "${VERSION}",
    "tested_on": [
        {"os": "Ubuntu", "version": "22.04 LTS", "kernel": "5.15", "arch": "amd64", "status": "✓ Verified"},
        {"os": "Ubuntu", "version": "24.04 LTS", "kernel": "6.8",  "arch": "amd64", "status": "✓ Verified"},
        {"os": "Ubuntu", "version": "26.04 LTS", "kernel": "6.17", "arch": "amd64", "status": "✓ Verified (dev host)"},
        {"os": "Debian",  "version": "12 Bookworm","kernel": "6.1", "arch": "amd64", "status": "✓ Compatible"},
        {"os": "Raspberry Pi OS", "version": "Bullseye", "kernel": "5.15", "arch": "arm64", "status": "✓ Compatible"},
    ],
    "minimum_requirements": {
        "kernel": "5.4",
        "systemd": "245",
        "docker": "20.10",
        "ram_mb": 512,
        "disk_gb": 8
    },
    "known_incompatible": [
        {"os": "Alpine Linux", "reason": "musl libc — CGO_ENABLED=0 builds should work but untested"},
        {"os": "CentOS 7",     "reason": "systemd 219 — too old for ProtectSystem=strict"}
    ]
}

with open("${RELEASE_DIR}/RUNTIME_COMPATIBILITY.json", "w") as f:
    json.dump(compat, f, indent=2)
print("  ✓ RUNTIME_COMPATIBILITY.json written")
EOF

# ── Summary ───────────────────────────────────────────────────────────────────
echo
echo "═══════════════════════════════════════════════════"
echo "  Release artifacts:"
ls -lh "$RELEASE_DIR"/*.tar.gz "$RELEASE_DIR"/*.json "$RELEASE_DIR"/*.sha256 2>/dev/null || true
echo
echo -e "  ${GREEN}✓ Release package complete: $VERSION${RESET}"
echo "═══════════════════════════════════════════════════"
