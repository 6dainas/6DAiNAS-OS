#!/usr/bin/env bash
# Tests the bundled-rclone install used by installer/install.sh and
# installer/update.sh (issue #26). Run: bash tests/installer/rclone_install_test.sh
set -euo pipefail

repo="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "${work}"' EXIT
fails=0

pass() { printf 'PASS  %s\n' "$1"; }
fail() { printf 'FAIL  %s\n' "$1"; fails=$((fails + 1)); }

extract() { # <script> -> the two rclone functions
    sed -n '/^rclone_version_at_least() {/,/^}/p; /^Install_Rclone() {/,/^}/p' "$1"
}

if diff <(extract "${repo}/installer/install.sh") <(extract "${repo}/installer/update.sh") >/dev/null; then
    pass "install.sh and update.sh carry the same rclone functions"
else
    fail "install.sh and update.sh rclone functions differ"
fi

fake_rclone() { # <path> <version line>
    printf '#!/bin/sh\n[ "$1" = version ] && echo "%s"\nexit 0\n' "$2" > "$1"
    chmod +x "$1"
}

# Runs Install_Rclone from <script> in a subshell. Show 1 exits like the real
# installers do; the other levels just print.
run_install() { # <script> -> exit status
    (
        # shellcheck disable=SC2034 # read by the sourced functions
        sudo_cmd=""
        Show() { printf 'Show %s %s\n' "$1" "$2"; if (($1 == 1)); then exit 1; fi; }
        # shellcheck disable=SC1090
        source <(extract "$1")
        Install_Rclone
    ) > "${work}/out.log" 2>&1
}

for script in install.sh update.sh; do
    s="${repo}/installer/${script}"
    # shellcheck disable=SC1090
    source <(extract "${s}")
    ok=true
    for pair in "v1.75.2 v1.75.2" "v1.75.3 v1.75.2" "v1.76.0 v1.75.2" "v2.0.0 v1.75.2" "v1.76.0-beta.8000 v1.75.2" "v1.100.0 v1.75.2"; do
        set -- ${pair}
        rclone_version_at_least "$1" "$2" || { ok=false; echo "  expected $1 >= $2"; }
    done
    for have in v1.61.1 v1.75.1 v0.9.9 "" garbage rclone; do
        if rclone_version_at_least "${have}" v1.75.2; then ok=false; echo "  expected '${have}' < v1.75.2"; fi
    done
    $ok && pass "${script}: version comparison" || fail "${script}: version comparison"

    # A bundled release tree and a fake /usr/bin.
    rm -rf "${work:?}/build" "${work:?}/bin"
    mkdir -p "${work}/build/rclone" "${work}/bin"
    fake_rclone "${work}/build/rclone/rclone" "rclone v1.75.2"
    echo v1.75.2 > "${work}/build/rclone/VERSION"
    export BUILD_DIR="${work}/build" RCLONE_BIN="${work}/bin/rclone"

    # no rclone yet -> installed
    if run_install "${s}" && cmp -s "${BUILD_DIR}/rclone/rclone" "${RCLONE_BIN}"; then
        pass "${script}: installs the bundled rclone when none is present"
    else
        fail "${script}: no rclone present"; cat "${work}/out.log"
    fi

    # old rclone -> replaced, nothing staged left behind
    fake_rclone "${RCLONE_BIN}" "rclone v1.61.1"
    if run_install "${s}" && cmp -s "${BUILD_DIR}/rclone/rclone" "${RCLONE_BIN}" \
        && [[ -z "$(find "${work}/bin" -name '.rclone.new.*')" ]] && grep -q 'replacing v1.61.1' "${work}/out.log"; then
        pass "${script}: replaces an older rclone in place"
    else
        fail "${script}: older rclone"; cat "${work}/out.log"
    fi

    # newer rclone -> kept
    fake_rclone "${RCLONE_BIN}" "rclone v1.80.0"
    cp "${RCLONE_BIN}" "${work}/newer"
    if run_install "${s}" && cmp -s "${work}/newer" "${RCLONE_BIN}"; then
        pass "${script}: keeps a newer rclone"
    else
        fail "${script}: newer rclone"; cat "${work}/out.log"
    fi

    # an rclone that does not report a version -> replaced (it cannot be trusted to work)
    printf '#!/bin/sh\nexit 1\n' > "${RCLONE_BIN}"
    if run_install "${s}" && cmp -s "${BUILD_DIR}/rclone/rclone" "${RCLONE_BIN}"; then
        pass "${script}: replaces an rclone that reports no version"
    else
        fail "${script}: broken rclone"; cat "${work}/out.log"
    fi

    # broken bundle -> fails, installed rclone untouched
    fake_rclone "${RCLONE_BIN}" "rclone v1.61.1"
    cp "${RCLONE_BIN}" "${work}/old"
    echo "1.75" > "${BUILD_DIR}/rclone/VERSION"
    if ! run_install "${s}" && cmp -s "${work}/old" "${RCLONE_BIN}"; then
        pass "${script}: refuses a bundle with a bad VERSION and changes nothing"
    else
        fail "${script}: bad VERSION accepted"; cat "${work}/out.log"
    fi
    echo v1.75.2 > "${BUILD_DIR}/rclone/VERSION"
    rm "${BUILD_DIR}/rclone/rclone"
    if ! run_install "${s}" && cmp -s "${work}/old" "${RCLONE_BIN}"; then
        pass "${script}: refuses a bundle without the binary and changes nothing"
    else
        fail "${script}: missing binary accepted"; cat "${work}/out.log"
    fi

    # build without an rclone package (local -p builds) -> notice, unchanged
    rm -rf "${BUILD_DIR}/rclone"
    if run_install "${s}" && cmp -s "${work}/old" "${RCLONE_BIN}" && grep -q '^Show 3' "${work}/out.log"; then
        pass "${script}: leaves rclone alone when the build has no rclone package"
    else
        fail "${script}: no rclone package"; cat "${work}/out.log"
    fi
done

echo
if [[ ${fails} -gt 0 ]]; then echo "${fails} failure(s)"; exit 1; fi
echo "all checks passed"
