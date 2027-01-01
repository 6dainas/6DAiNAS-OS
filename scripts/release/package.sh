#!/usr/bin/env bash
# Package 6DAiNAS-OS release tarballs the way installer/install.sh expects
# them: each tarball holds build/sysroot/... and build/scripts/...
#
#   scripts/release/package.sh services <version> <arch> <bindir> <outdir>
#       one linux-<arch>-6dainas-<service>-<version>.tar.gz per service
#   scripts/release/package.sh ui <version> <outdir>
#       linux-all-6dainas-<version>.tar.gz from apps/ui/build and
#       apps/ui-v2.0/build (run both UI builds first)
#   scripts/release/package.sh rclone <version> <arch> <outdir>
#       linux-<arch>-6dainas-rclone-<version>.tar.gz with the rclone pinned in
#       scripts/release/rclone.lock
#   scripts/release/package.sh scripts <outdir>
#       install.sh, update.sh, upgrade.sh and 6dainas-uninstall.sh
#
# Used by the release workflow and by CI's install test. Runs from the
# repository root.
set -euo pipefail

# shellcheck source=scripts/release/reproducible.sh
. "$(dirname "${BASH_SOURCE[0]}")/reproducible.sh"

add_migration_scripts() { # <stage dir>
    install -Dm755 installer/6dainas-migrate-paths.sh \
        "$1/build/scripts/6dainas-migrate-paths.sh"
    install -Dm755 installer/6dainas-migrate-paths-rollback.sh \
        "$1/build/scripts/6dainas-migrate-paths-rollback.sh"
}

# The project's reviewed app catalog (data/app-store-catalog) is the default
# app store. It ships as appstore/default.new; 99-setup-appstore.sh swaps it
# into place as appstore/default during install and update, and app-management
# falls back to it whenever no other store is registered (#14).
add_default_appstore() { # <stage dir>
    local store="$1/build/sysroot/var/lib/6dainas-os/appstore/default.new"
    mkdir -p "${store}"
    cp -r data/app-store-catalog/Apps "${store}/"
    cp data/app-store-catalog/category-list.json data/app-store-catalog/recommend-list.json "${store}/"
    install -Dm755 services/app-store-api/build/scripts/setup/script.d/99-setup-appstore.sh \
        "$1/build/scripts/setup/script.d/99-setup-appstore.sh"
}

# core-api ships the local security sensors and AI (Copilot) runtime
# provisioners, the AI retry entry point, the configuration backup (#199) and
# the packaged uninstaller. The
# installers' release preflight refuses a core package without them.
add_core_runtime_files() { # <stage dir>
    local f
    for f in provision-security.sh provision-security-sensors.sh; do
        bash -n "installer/security/${f}"
        install -Dm755 "installer/security/${f}" "$1/build/sysroot/usr/share/6dainas-os/security/${f}"
    done
    for f in provision-ollama.sh provision-ollama-cpu.sh run-ollama-cpu.sh; do
        bash -n "installer/ai/${f}"
        install -Dm755 "installer/ai/${f}" "$1/build/sysroot/usr/share/6dainas-os/ai/${f}"
    done
    install -Dm644 installer/ai/ollama-pins.env "$1/build/sysroot/usr/share/6dainas-os/ai/ollama-pins.env"
    install -Dm755 installer/ai/6dainas-ai-retry "$1/build/sysroot/usr/bin/6dainas-ai-retry"
    bash -n scripts/backup.sh
    install -Dm755 scripts/backup.sh "$1/build/sysroot/usr/share/6dainas-os/backup/backup.sh"
    install -Dm644 scripts/lib/paths.sh "$1/build/sysroot/usr/share/6dainas-os/backup/lib/paths.sh"
    bash -n installer/6dainas-uninstall.sh
    install -Dm755 installer/6dainas-uninstall.sh "$1/build/sysroot/usr/bin/6dainas-uninstall"
    chmod 0644 "$1/build/sysroot/usr/lib/systemd/system/6dainas-ollama.service"
}

package_services() {
    local version="$1" arch="$2" bindir="$3" outdir="$4"
    local work svc dir binary stage
    work="$(mktemp -d)"
    mkdir -p "${outdir}"
    while read -r svc dir binary; do
        stage="${work}/${svc}"
        mkdir -p "${stage}/build/sysroot/usr/bin"
        cp "${bindir}/${binary}" "${stage}/build/sysroot/usr/bin/"
        if [[ -d "${dir}/build/sysroot" ]]; then
            cp -r "${dir}"/build/sysroot/* "${stage}/build/sysroot/"
        fi
        if [[ -d "${dir}/build/scripts" ]]; then
            cp -r "${dir}/build/scripts" "${stage}/build/"
        fi
        # The installer stops when this directory is missing.
        mkdir -p "${stage}/build/scripts/setup/script.d"
        add_migration_scripts "${stage}"
        if [[ "${svc}" == app-management ]]; then
            add_default_appstore "${stage}"
        fi
        if [[ "${svc}" == core-api ]]; then
            add_core_runtime_files "${stage}"
        fi
        reproducible_tar "${outdir}/linux-${arch}-6dainas-${svc}-${version}.tar.gz" "${stage}"
        echo "Packaged: linux-${arch}-6dainas-${svc}-${version}.tar.gz"
    done <<'EOF'
gateway         services/gateway          6dainas-gateway
message-bus     services/message-bus      6dainas-message-bus
user-service    services/user-service     6dainas-user-service
core-api        services/core-api         6dainas
local-storage   services/storage-service  6dainas-local-storage
app-management  services/app-management   6dainas-app-management
cli             apps/cli                  6dainas-cli
EOF
    rm -rf "${work}"
}

package_ui() {
    local version="$1" outdir="$2" stage
    stage="$(mktemp -d)"
    mkdir -p "${outdir}" "${stage}/build/sysroot" \
             "${stage}/build/scripts/setup/script.d"
    cp -r apps/ui/build/sysroot/* "${stage}/build/sysroot/"
    # UI 2.0 (pnpm run build:sysroot in apps/ui-v2.0), served at /ui-v2/.
    cp -r apps/ui-v2.0/build/sysroot/* "${stage}/build/sysroot/"
    add_migration_scripts "${stage}"
    reproducible_tar "${outdir}/linux-all-6dainas-${version}.tar.gz" "${stage}"
    echo "Packaged: linux-all-6dainas-${version}.tar.gz"
    rm -rf "${stage}"
}

# linux-<arch>-6dainas-rclone-<version>.tar.gz holds build/rclone/rclone and
# build/rclone/VERSION, outside build/sysroot: the installers decide whether
# to install it (they never downgrade a newer rclone). The upstream zip must
# match the SHA-256 pinned in rclone.lock. RCLONE_ZIP_DIR may point at a
# directory that already holds the zip (offline builds); it is verified the
# same way.
package_rclone() {
    local version="$1" arch="$2" outdir="$3" rarch hash_var want zip work have
    # shellcheck source=scripts/release/rclone.lock
    . "$(dirname "${BASH_SOURCE[0]}")/rclone.lock"
    case "${arch}" in
        amd64) rarch=amd64 ;;
        arm64) rarch=arm64 ;;
        arm-7) rarch=arm-v7 ;;
        *) echo "no rclone build for ${arch}" >&2; return 1 ;;
    esac
    hash_var="RCLONE_SHA256_${rarch//-/_}"
    want="${!hash_var}"
    zip="rclone-${RCLONE_VERSION}-linux-${rarch}.zip"
    work="$(mktemp -d)"
    if [[ -n "${RCLONE_ZIP_DIR:-}" ]]; then
        cp "${RCLONE_ZIP_DIR}/${zip}" "${work}/${zip}"
    else
        curl --fail --silent --show-error --location --retry 3 --proto '=https' --tlsv1.2 \
            -o "${work}/${zip}" "https://downloads.rclone.org/${RCLONE_VERSION}/${zip}"
    fi
    have="$(sha256sum "${work}/${zip}" | cut -d' ' -f1)"
    if [[ "${have}" != "${want}" ]]; then
        echo "${zip}: sha256 ${have} does not match the pinned ${want}" >&2
        rm -rf "${work}"
        return 1
    fi
    mkdir -p "${work}/stage/build/rclone"
    unzip -q -j "${work}/${zip}" "rclone-${RCLONE_VERSION}-linux-${rarch}/rclone" -d "${work}/stage/build/rclone"
    chmod 0755 "${work}/stage/build/rclone/rclone"
    printf '%s\n' "${RCLONE_VERSION}" > "${work}/stage/build/rclone/VERSION"
    mkdir -p "${outdir}"
    reproducible_tar "${outdir}/linux-${arch}-6dainas-rclone-${version}.tar.gz" "${work}/stage"
    echo "Packaged: linux-${arch}-6dainas-rclone-${version}.tar.gz (rclone ${RCLONE_VERSION})"
    rm -rf "${work}"
}

# The installer scripts are published with every release and listed in its
# (signed) checksums.txt: the in-app update runs the release's update.sh and
# the installers fetch 6dainas-uninstall.sh from the release (#12).
package_scripts() { # <outdir>
    mkdir -p "$1"
    install -m 0644 installer/install.sh installer/update.sh installer/upgrade.sh \
        installer/6dainas-uninstall.sh "$1/"
    echo "Packaged: install.sh update.sh upgrade.sh 6dainas-uninstall.sh"
}

case "${1:-}" in
    services) shift; package_services "$@" ;;
    scripts)  shift; package_scripts "$@" ;;
    ui)       shift; package_ui "$@" ;;
    rclone)   shift; package_rclone "$@" ;;
    *) echo "usage: $0 services <version> <arch> <bindir> <outdir> | ui <version> <outdir> | rclone <version> <arch> <outdir> | scripts <outdir>" >&2; exit 2 ;;
esac
