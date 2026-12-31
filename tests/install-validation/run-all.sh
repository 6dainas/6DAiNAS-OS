#!/usr/bin/env bash
# Runs the install-validation scenarios in throwaway Docker containers.
#
#   bash tests/install-validation/run-all.sh <release dir> [SCENARIO_NUMBER|all]
#
# <release dir> holds packaged release files the way a GitHub release does:
# linux-<arch>-6dainas-*-<version>.tar.gz, linux-all-6dainas-<version>.tar.gz
# and checksums.txt, built with scripts/release/{build-binaries,package}.sh.
# The file names must use the DEFAULT_SIXDAINAS_VERSION in install.sh.
#
# 04/05/07/10/11 install or update from the extracted tree (install.sh/update.sh
# -p); 06/08/09/12 go through the download path, served from <release dir> by
# the curl mock.
# No --privileged: systemctl, docker and package installs are mocked.
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
RELEASE_DIR="$(cd "${1:?usage: run-all.sh <release dir> [SCENARIO_NUMBER|all]}" && pwd)"
ONLY="${2:-all}"
IMAGE="6dainas-install-test:latest"

cd "${REPO_ROOT}"
printf "\033[1m=== building test image (%s) ===\033[0m\n" "${IMAGE}"
docker build -f tests/install-validation/Dockerfile -t "${IMAGE}" . 2>&1 | tail -3

# The download-path scenarios install the packaged release, so the security
# sensor and local AI provisioners inside it would really install Suricata,
# Fail2Ban and Ollama. They get a copy of the release whose core package
# carries the test mocks instead (checksums regenerated; 06 and 09 sign
# their copies with a throwaway key, see lib/test-signing.sh). /build keeps the real payload for the provisioner contract
# tests in 04/05/10.
MOCKED_RELEASE_DIR="$(mktemp -d)"
cp -a "${RELEASE_DIR}/." "${MOCKED_RELEASE_DIR}/"
rm -f "${MOCKED_RELEASE_DIR}"/checksums.txt.sig
for core in "${MOCKED_RELEASE_DIR}"/linux-*-6dainas-core-api-*.tar.gz; do
    stage="$(mktemp -d)"
    tar -xzf "${core}" -C "${stage}"
    install -m755 tests/install-validation/lib/mock-security-provisioner.sh \
        "${stage}/build/sysroot/usr/share/6dainas-os/security/provision-security-sensors.sh"
    install -m755 tests/install-validation/lib/mock-ai-provisioner.sh \
        "${stage}/build/sysroot/usr/share/6dainas-os/ai/provision-ollama-cpu.sh"
    tar -czf "${core}" -C "${stage}" .
    rm -rf "${stage}"
done
(cd "${MOCKED_RELEASE_DIR}" && sha256sum -- *.tar.gz *.sh > checksums.txt)

# The tree install.sh -p expects: every package extracted into one directory.
BUILD_PARENT="$(mktemp -d)"
trap 'rm -rf "${BUILD_PARENT}" "${MOCKED_BUILD_PARENT:-}" "${MOCKED_RELEASE_DIR}"' EXIT
for pkg in "${RELEASE_DIR}"/linux-*-6dainas-*.tar.gz; do
    tar -xzf "${pkg}" -C "${BUILD_PARENT}"
done

# Scenarios 04, 05 and 10 replace the provisioners themselves and check the
# real ones; the others install /build as is, so they get a copy with the
# mocks. The mock execs nothing real: it only needs the real file's path.
MOCKED_BUILD_PARENT="$(mktemp -d)"
cp -a "${BUILD_PARENT}/build" "${MOCKED_BUILD_PARENT}/build"
install -m755 tests/install-validation/lib/mock-security-provisioner.sh \
    "${MOCKED_BUILD_PARENT}/build/sysroot/usr/share/6dainas-os/security/provision-security-sensors.sh"
install -m755 tests/install-validation/lib/mock-ai-provisioner.sh \
    "${MOCKED_BUILD_PARENT}/build/sysroot/usr/share/6dainas-os/ai/provision-ollama-cpu.sh"

declare -A RESULTS=()
run_scenario() { # <file name, e.g. 04-fresh-install.sh>
    local file="$1" num="${1%%-*}" build
    printf "\n\033[1m=== running scenario %s ===\033[0m\n" "${file%.sh}"
    local source_parent="${MOCKED_BUILD_PARENT}"
    case "${num}" in 04|05|10) source_parent="${BUILD_PARENT}" ;; esac
    build="$(mktemp -d)"
    cp -a "${source_parent}/build" "${build}/build"
    if docker run --rm \
        -v "${build}/build:/build" \
        -v "${BUILD_PARENT}/build:/real-build:ro" \
        -v "${MOCKED_RELEASE_DIR}:/release:ro" \
        -e MOCK_RELEASE_DIR=/release \
        -e SIXDAINAS_INSTALL_VALIDATION=1 \
        -e SIXDAINAS_REAL_SECURITY_PROVISIONER=/real-build/sysroot/usr/share/6dainas-os/security/provision-security-sensors.sh \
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
