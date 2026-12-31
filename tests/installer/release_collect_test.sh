#!/usr/bin/env bash
# scripts/release/collect.sh stops a release with a missing package (#42),
# and packages built twice are identical.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/../.."

work="$(mktemp -d)"
trap 'rm -rf "${work}"' EXIT
version=v9.9.9-beta.1
fail() { echo "FAIL: $*" >&2; exit 1; }

make_artifacts() {
    local arch package
    rm -rf "${work}/in" "${work}/out"
    mkdir -p "${work}/in/packages-ui"
    echo ui | gzip -n > "${work}/in/packages-ui/linux-all-6dainas-${version}.tar.gz"
    for arch in amd64 arm64 arm-7; do
        mkdir -p "${work}/in/packages-${arch}"
        for package in gateway message-bus user-service core-api local-storage app-management cli rclone; do
            echo "${package}" | gzip -n > "${work}/in/packages-${arch}/linux-${arch}-6dainas-${package}-${version}.tar.gz"
        done
    done
}
collect() { bash scripts/release/collect.sh "${version}" "${work}/in" "${work}/out" > "${work}/log" 2>&1; }
refused() { # <expected message> <what>
    if collect; then fail "$2: the release was not stopped"; fi
    grep -qF -- "$1" "${work}/log" || fail "$2: $(<"${work}/log")"
    [[ ! -e "${work}/out/checksums.txt" ]] || fail "$2: checksums.txt was written"
    echo "ok: $2"
}

make_artifacts
collect || fail "a complete set was refused: $(<"${work}/log")"
# 25 packages, 3 archives, 4 scripts, checksums.txt
[[ "$(find "${work}/out" -type f | wc -l)" == 33 ]] || fail "unexpected files: $(ls "${work}/out")"
[[ "$(wc -l < "${work}/out/checksums.txt")" == 32 ]] || fail "checksums.txt is incomplete"
[[ "$(tar -tzf "${work}/out/6dainas-os-arm64-${version}.tar.gz" | grep -c '\.tar\.gz$')" == 9 ]] || fail "arm64 archive is incomplete"
echo "ok: a complete set is collected"
mv "${work}/out" "${work}/first"
find "${work}/in" -exec touch -d '2001-01-01' {} +
collect
cmp "${work}/first/checksums.txt" "${work}/out/checksums.txt" || fail "the second build differs"
echo "ok: building twice gives the same files"

make_artifacts; rm "${work}/in/packages-arm-7/linux-arm-7-6dainas-rclone-${version}.tar.gz"
refused "packages-arm-7/linux-arm-7-6dainas-rclone-${version}.tar.gz" "one missing package"
make_artifacts; rm -r "${work}/in/packages-arm64"
refused "packages-arm64/linux-arm64-6dainas-core-api" "a missing architecture"
make_artifacts; rm -r "${work}/in/packages-ui"
refused "packages-ui/linux-all" "a missing UI"
make_artifacts; : > "${work}/in/packages-amd64/linux-amd64-6dainas-cli-${version}.tar.gz"
refused "missing or empty" "an empty package"
make_artifacts; echo cut > "${work}/in/packages-amd64/linux-amd64-6dainas-cli-${version}.tar.gz"
refused "damaged release package" "a damaged package"
make_artifacts; echo x | gzip > "${work}/in/packages-amd64/linux-amd64-6dainas-new-${version}.tar.gz"
refused "unexpected release package" "a package nobody listed"

# The installers accept exactly the architectures that are built.
for script in installer/install.sh installer/update.sh; do
    body="$(sed -n '/^Check_Arch() {/,/^}/p' "${script}")"
    for pair in x86_64=amd64 aarch64=arm64 armv7l=arm-7 riscv64= ppc64le= mips64= loongarch64= s390x= i686=; do
        got="$(
            Show() { [[ "$1" != 1 ]] || exit 1; }
            # shellcheck disable=SC2034 # read by Check_Arch
            SIXDAINAS_VERSION=v0.6.0 SIXDAINAS_DOWNLOAD_DOMAIN='' UNAME_M="${pair%%=*}"
            eval "${body}"
            Check_Arch > /dev/null
            echo "${TARGET_ARCH}"
        )" || got=""
        [[ "${got}" == "${pair#*=}" ]] || fail "${script}: ${pair%%=*} gives '${got}', expected '${pair#*=}'"
    done
    echo "ok: ${script} architectures"
done
