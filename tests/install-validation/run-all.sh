#!/usr/bin/env bash
# Runs the install-validation scenarios in throwaway Docker containers.
#
#   bash tests/install-validation/run-all.sh <release dir> [4|5|6|all]
#
# <release dir> holds packaged release files the way a GitHub release does:
# linux-<arch>-6dainas-*-<version>.tar.gz, linux-all-6dainas-<version>.tar.gz
# and checksums.txt, built with scripts/release/{build-binaries,package}.sh.
# The file names must use the SIXDAINAS_VERSION hard-coded in install.sh.
#
# Scenarios 04/05 install from the extracted tree (install.sh -p); 06 goes
# through the download path, served from <release dir> by the curl mock.
# No --privileged: systemctl, docker and package installs are mocked.
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
RELEASE_DIR="$(cd "${1:?usage: run-all.sh <release dir> [4|5|6|all]}" && pwd)"
ONLY="${2:-all}"
IMAGE="6dainas-install-test:latest"

cd "${REPO_ROOT}"
printf "\033[1m=== building test image (%s) ===\033[0m\n" "${IMAGE}"
docker build -f tests/install-validation/Dockerfile -t "${IMAGE}" . 2>&1 | tail -3

# The tree install.sh -p expects: every package extracted into one directory.
BUILD_PARENT="$(mktemp -d)"
trap 'rm -rf "${BUILD_PARENT}"' EXIT
for pkg in "${RELEASE_DIR}"/linux-*-6dainas-*.tar.gz; do
    tar -xzf "${pkg}" -C "${BUILD_PARENT}"
done

declare -A RESULTS=()
run_scenario() { # <number> <name>
    local num="$1" name="$2" build
    printf "\n\033[1m=== running scenario %s (%s) ===\033[0m\n" "${num}" "${name}"
    build="$(mktemp -d)"
    cp -a "${BUILD_PARENT}/build" "${build}/build"
    if docker run --rm \
        -v "${build}/build:/build" \
        -v "${RELEASE_DIR}:/release:ro" \
        -e MOCK_RELEASE_DIR=/release \
        "${IMAGE}" bash "/test/scenarios/${num}-${name}.sh"; then
        RESULTS["${num}"]=PASS
    else
        RESULTS["${num}"]=FAIL
    fi
    rm -rf "${build}"
}

case "${ONLY}" in
    4) run_scenario 04 fresh-install ;;
    5) run_scenario 05 upgrade ;;
    6) run_scenario 06 download-install ;;
    all)
        run_scenario 04 fresh-install
        run_scenario 05 upgrade
        run_scenario 06 download-install
        ;;
    *) echo "Usage: $0 <release dir> [4|5|6|all]" >&2; exit 1 ;;
esac

printf "\n\033[1m═══ SUMMARY ═══\033[0m\n"
status=0
for n in "${!RESULTS[@]}"; do
    printf "  %s  scenario %s\n" "${RESULTS[$n]}" "${n}"
    [[ "${RESULTS[$n]}" == PASS ]] || status=1
done
exit "${status}"
