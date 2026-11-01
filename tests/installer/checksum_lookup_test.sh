#!/usr/bin/env bash
# Tests the checksum lookup used by installer/install.sh and installer/update.sh
# (issue #9). Run: bash tests/installer/checksum_lookup_test.sh
set -euo pipefail

repo="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "${work}"' EXIT
fails=0

pass() { printf 'PASS  %s\n' "$1"; }
fail() { printf 'FAIL  %s\n' "$1"; fails=$((fails + 1)); }

# The same verification the installers run for one package.
verify() { # <script> <manifest> <package>
    local script="$1" manifest="$2" name="$3" line
    # shellcheck disable=SC1090
    source <(sed -n '/^checksum_line_for() {/,/^}/p' "${script}")
    line=$(checksum_line_for "${manifest}" "${name}" || true)
    [[ -n "${line}" ]] || return 2
    printf '%s\n' "${line}" | sha256sum --check --status
}

cd "${work}"
pkg="linux-amd64-6dainas-gateway-v0.6.0-beta.5.tar.gz"
other="linux-all-6dainas-v0.6.0-beta.5.tar.gz"
echo gateway > g && tar -czf "${pkg}" g
echo ui > u && tar -czf "${other}" u

sha256sum ./*.tar.gz > manifest-dot.txt          # what CI wrote before the fix
sha256sum -- *.tar.gz > manifest-plain.txt       # what CI writes now
sed "s#  #  /tmp/release/#" manifest-plain.txt > manifest-dir.txt
sed "s#  #  *#" manifest-plain.txt > manifest-binary.txt
sed "s#^[0-9a-f]\{64\}#$(printf '0%.0s' {1..64})#" manifest-plain.txt > manifest-wrong.txt
grep -v "${pkg}" manifest-plain.txt > manifest-missing.txt

for script in install.sh update.sh; do
    s="${repo}/installer/${script}"
    for m in dot plain dir binary; do
        if verify "${s}" "manifest-${m}.txt" "${pkg}"; then pass "${script}: finds and verifies \"${m}\" manifest entry"; else fail "${script}: \"${m}\" manifest entry"; fi
    done
    if verify "${s}" manifest-wrong.txt "${pkg}"; then fail "${script}: accepted a wrong hash"; else pass "${script}: rejects a wrong hash"; fi
    rc=0; verify "${s}" manifest-missing.txt "${pkg}" || rc=$?
    if [[ ${rc} -eq 2 ]]; then pass "${script}: reports a missing entry"; else fail "${script}: missing entry (rc=${rc})"; fi
    # "gateway" must not match a longer name that merely ends the same way.
    printf '%s  evil-%s\n' "$(sha256sum "${pkg}" | cut -d' ' -f1)" "${pkg}" > manifest-suffix.txt
    rc=0; verify "${s}" manifest-suffix.txt "${pkg}" || rc=$?
    if [[ ${rc} -eq 2 ]]; then pass "${script}: ignores entries for other files with the same suffix"; else fail "${script}: suffix match (rc=${rc})"; fi
done

echo
if [[ ${fails} -gt 0 ]]; then echo "${fails} failure(s)"; exit 1; fi
echo "all checks passed"
