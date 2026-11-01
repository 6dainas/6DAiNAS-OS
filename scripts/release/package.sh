#!/usr/bin/env bash
# Package 6DAiNAS-OS release tarballs the way installer/install.sh expects
# them: each tarball holds build/sysroot/... and build/scripts/...
#
#   scripts/release/package.sh services <version> <arch> <bindir> <outdir>
#       one linux-<arch>-6dainas-<service>-<version>.tar.gz per service
#   scripts/release/package.sh ui <version> <outdir>
#       linux-all-6dainas-<version>.tar.gz from apps/ui/build (run the UI
#       build first)
#
# Used by the release workflow and by CI's install test. Runs from the
# repository root.
set -euo pipefail

add_migration_scripts() { # <stage dir>
    install -Dm755 installer/6dainas-migrate-paths.sh \
        "$1/build/scripts/6dainas-migrate-paths.sh"
    install -Dm755 installer/6dainas-migrate-paths-rollback.sh \
        "$1/build/scripts/6dainas-migrate-paths-rollback.sh"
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
        else
            # Empty script dirs so the installer doesn't fail
            mkdir -p "${stage}/build/scripts/migration/script.d" \
                     "${stage}/build/scripts/setup/script.d"
        fi
        add_migration_scripts "${stage}"
        tar -czf "${outdir}/linux-${arch}-6dainas-${svc}-${version}.tar.gz" -C "${stage}" .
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
             "${stage}/build/scripts/migration/script.d" \
             "${stage}/build/scripts/setup/script.d"
    cp -r apps/ui/build/sysroot/* "${stage}/build/sysroot/"
    add_migration_scripts "${stage}"
    tar -czf "${outdir}/linux-all-6dainas-${version}.tar.gz" -C "${stage}" .
    echo "Packaged: linux-all-6dainas-${version}.tar.gz"
    rm -rf "${stage}"
}

case "${1:-}" in
    services) shift; package_services "$@" ;;
    ui)       shift; package_ui "$@" ;;
    *) echo "usage: $0 services <version> <arch> <bindir> <outdir> | ui <version> <outdir>" >&2; exit 2 ;;
esac
