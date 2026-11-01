#!/usr/bin/env bash
# Runs the install-validation scenarios in throwaway Docker containers.
#
#   bash tests/install-validation/run-all.sh <release dir> [SCENARIO_NUMBER|all]
#
# <release dir> holds packaged release files the way a GitHub release does:
# linux-<arch>-6dainas-*-<version>.tar.gz, linux-all-6dainas-<version>.tar.gz
# and checksums.txt, built with scripts/release/{build-binaries,package}.sh.
# The file names must use the SIXDAINAS_VERSION hard-coded in install.sh.
#
# 04/05/07 install or update from the extracted tree (install.sh/update.sh
# -p); 06 goes through the download path, served from <release dir> by the
# curl mock.
# No --privileged: systemctl, docker and package installs are mocked.
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
RELEASE_DIR="$(cd "${1:?usage: run-all.sh <release dir> [SCENARIO_NUMBER|all]}" && pwd)"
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
run_scenario() { # <file name, e.g. 04-fresh-install.sh>
    local file="$1" num="${1%%-*}" build
    printf "\n\033[1m=== running scenario %s ===\033[0m\n" "${file%.sh}"
    build="$(mktemp -d)"
    cp -a "${BUILD_PARENT}/build" "${build}/build"
    if docker run --rm \
        -v "${build}/build:/build" \
        -v "${RELEASE_DIR}:/release:ro" \
        -e MOCK_RELEASE_DIR=/release \
        "${IMAGE}" bash "/test/scenarios/${file}"; then
        RESULTS["${num}"]=PASS
    else
        RESULTS["${num}"]=FAIL
    fi
    rm -rf "${build}"
}

# Every tests/install-validation/scenarios/NN-*.sh runs; a number selects one.
ran=0
for path in tests/install-validation/scenarios/[0-9][0-9]-*.sh; do
    file="$(basename "${path}")"
    if [[ "${ONLY}" == "all" || "$((10#${file%%-*}))" == "${ONLY}" ]]; then
        run_scenario "${file}"
        ran=$((ran + 1))
    fi
done
if [[ ${ran} -eq 0 ]]; then
    echo "Usage: $0 <release dir> [SCENARIO_NUMBER|all]" >&2
    exit 1
fi

printf "\n\033[1m═══ SUMMARY ═══\033[0m\n"
status=0
for n in "${!RESULTS[@]}"; do
    printf "  %s  scenario %s\n" "${RESULTS[$n]}" "${n}"
    [[ "${RESULTS[$n]}" == PASS ]] || status=1
done
exit "${status}"
