#!/usr/bin/env bash
# Assertion helpers for migration tests. Each function exits the calling
# script with code 99 on failure, after printing a clear error.

set -u

ASSERT_FAILED=0

_red()   { printf "\033[0;31m%s\033[0m" "$*"; }
_green() { printf "\033[0;32m%s\033[0m" "$*"; }
_dim()   { printf "\033[2m%s\033[0m" "$*"; }

_fail() {
    ASSERT_FAILED=$((ASSERT_FAILED + 1))
    printf "  $(_red "FAIL")  %s\n" "$*" >&2
    return 1
}

_pass() {
    printf "  $(_green "ok")    %s\n" "$*"
}

assert_dir_exists() {
    local path="$1"; local label="${2:-dir exists: $path}"
    if [[ -d "${path}" ]]; then _pass "${label}"; else _fail "${label} (not a directory)"; fi
}

assert_file_exists() {
    local path="$1"; local label="${2:-file exists: $path}"
    if [[ -f "${path}" ]]; then _pass "${label}"; else _fail "${label} (not a regular file)"; fi
}

assert_not_exists() {
    local path="$1"; local label="${2:-path absent: $path}"
    if [[ ! -e "${path}" && ! -L "${path}" ]]; then _pass "${label}"; else _fail "${label} (still present)"; fi
}

assert_symlink_to() {
    local link="$1"; local target="$2"; local label="${3:-symlink: $link → $target}"
    if [[ ! -L "${link}" ]]; then _fail "${label} (not a symlink)"; return; fi
    local actual
    actual=$(readlink "${link}")
    if [[ "${actual}" == "${target}" ]]; then _pass "${label}"; else _fail "${label} (points to '${actual}')"; fi
}

assert_file_contains() {
    local path="$1"; local pattern="$2"; local label="${3:-${path} contains /${pattern}/}"
    if [[ ! -f "${path}" ]]; then _fail "${label} (file missing)"; return; fi
    if grep -qE -- "${pattern}" "${path}"; then _pass "${label}"; else _fail "${label}"; fi
}

assert_file_not_contains() {
    local path="$1"; local pattern="$2"; local label="${3:-${path} lacks /${pattern}/}"
    if [[ ! -f "${path}" ]]; then _fail "${label} (file missing)"; return; fi
    if grep -qE -- "${pattern}" "${path}"; then _fail "${label} (matched)"; else _pass "${label}"; fi
}

assert_eq() {
    local actual="$1"; local expected="$2"; local label="${3:-value equals}"
    if [[ "${actual}" == "${expected}" ]]; then
        _pass "${label}"
    else
        _fail "${label}"; printf "    $(_dim "actual:   $actual")\n    $(_dim "expected: $expected")\n" >&2
    fi
}

assert_exit_code() {
    local actual="$1"; local expected="$2"; local label="${3:-exit code = $expected}"
    if [[ "${actual}" == "${expected}" ]]; then
        _pass "${label}"
    else
        _fail "${label} (got ${actual})"
    fi
}

# Print final result; return 0 if no failures, 99 otherwise
assert_summary() {
    printf "\n"
    if [[ ${ASSERT_FAILED} -eq 0 ]]; then
        printf "$(_green "  ─── ALL ASSERTIONS PASSED ───")\n"
        return 0
    else
        printf "$(_red "  ─── ${ASSERT_FAILED} ASSERTION(S) FAILED ───")\n"
        return 99
    fi
}
