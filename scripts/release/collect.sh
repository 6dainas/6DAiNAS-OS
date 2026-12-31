#!/usr/bin/env bash
# Collect the packages of every build job into one release directory and
# write its checksums.txt.
#
#   scripts/release/collect.sh <version> <artifacts dir> <outdir>
#
# <artifacts dir> holds packages-amd64/, packages-arm64/, packages-arm-7/ and
# packages-ui/. Stops, naming every missing, empty or unexpected file, unless
# the set is exactly what the installers download (#42). Runs from the
# repository root.
set -euo pipefail

version="${1:?version, e.g. v0.6.0}"
artifacts="${2:?artifacts directory}"
outdir="${3:?output directory}"

# shellcheck source=scripts/release/reproducible.sh
. "$(dirname "${BASH_SOURCE[0]}")/reproducible.sh"

arches=(amd64 arm64 arm-7)
packages=(gateway message-bus user-service core-api local-storage app-management cli rclone)

expected=("packages-ui/linux-all-6dainas-${version}.tar.gz")
for arch in "${arches[@]}"; do
    for package in "${packages[@]}"; do
        expected+=("packages-${arch}/linux-${arch}-6dainas-${package}-${version}.tar.gz")
    done
done

failed=0
for file in "${expected[@]}"; do
    if [[ ! -s "${artifacts}/${file}" ]]; then
        echo "missing or empty release package: ${file}" >&2
        failed=1
    elif ! gzip -t "${artifacts}/${file}" 2>/dev/null; then
        echo "damaged release package: ${file}" >&2
        failed=1
    fi
done
# A package added to package.sh but not to the list above would be left out.
while IFS= read -r file; do
    if [[ " ${expected[*]} " != *" ${file} "* ]]; then
        echo "unexpected release package: ${file} (add it to scripts/release/collect.sh)" >&2
        failed=1
    fi
done < <(cd "${artifacts}" && find . -type f -name '*.tar.gz' -printf '%P\n')
[[ "${failed}" == 0 ]] || exit 1

mkdir -p "${outdir}"
# An old file would end up in this release.
if [[ -n "$(ls -A "${outdir}")" ]]; then
    echo "${outdir} is not empty" >&2
    exit 1
fi

for file in "${expected[@]}"; do
    cp "${artifacts}/${file}" "${outdir}/"
done

# One archive per architecture, with the architecture-independent UI.
work="$(mktemp -d)"
trap 'rm -rf "${work}"' EXIT
for arch in "${arches[@]}"; do
    mkdir "${work}/${arch}"
    cp "${artifacts}/packages-${arch}"/*.tar.gz "${artifacts}/packages-ui"/*.tar.gz "${work}/${arch}/"
    reproducible_tar "${outdir}/6dainas-os-${arch}-${version}.tar.gz" "${work}/${arch}"
done

# install.sh, update.sh, upgrade.sh, 6dainas-uninstall.sh (#12)
bash "$(dirname "${BASH_SOURCE[0]}")/package.sh" scripts "${outdir}"

(
    cd "${outdir}"
    # Plain file names ("<hash>  name.tar.gz"); the installer looks packages
    # up by name. "./" prefixes broke every install (#9).
    sha256sum -- *.tar.gz *.sh > checksums.txt
    sha256sum --check --strict --quiet checksums.txt
    if grep -q '  \./' checksums.txt; then
        echo "checksums.txt must list plain file names" >&2
        exit 1
    fi
)
