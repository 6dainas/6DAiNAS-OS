#!/usr/bin/env bash
# Tests Install_Mergerfs in installer/install.sh and installer/update.sh, and
# that uninstalling keeps the files of a storage pool (issue #201).
# Run: bash tests/installer/mergerfs_install_test.sh
set -euo pipefail

repo="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "${work}"' EXIT
fails=0

check() { # <name> <command...>
    local name="$1"; shift
    if "$@"; then printf 'PASS  %s\n' "${name}"; else printf 'FAIL  %s\n' "${name}"; fails=$((fails + 1)); fi
}

extract() { sed -n '/^Install_Mergerfs() {/,/^}/p' "$1"; }

check "install.sh and update.sh carry the same function" \
    diff <(extract "${repo}/installer/install.sh") <(extract "${repo}/installer/update.sh")

# Runs Install_Mergerfs with only <bin dir> in PATH, under set -e as in the
# installers, and prints what it did.
run() { # <script> <bin dir>
    (
        set -e
        # shellcheck disable=SC2034 # read by the sourced function
        sudo_cmd=""
        Show() { printf 'Show %s %s\n' "$1" "$2"; }
        # shellcheck disable=SC1090
        source <(extract "$1")
        export BIN="$2" LOG="${work}/apt.log"
        : > "${LOG}"
        PATH="$2"
        Install_Mergerfs
        echo finished
    ) > "${work}/out.log" 2>&1
}

# A fake apt-get: "install" fails until "update" ran when NEEDS_UPDATE is set,
# and always when BROKEN is set.
fake_bin() {
    rm -rf "${work}/bin"; mkdir -p "${work}/bin"
    local tool
    for tool in env which bash sh chmod; do ln -s "$(command -v "${tool}")" "${work}/bin/${tool}"; done
    cat > "${work}/bin/apt-get" <<'APT'
#!/bin/sh
echo "$*" >> "$LOG"
case "$*" in
    *update*) : > "$BIN/updated"; exit 0 ;;
esac
[ -z "$BROKEN" ] || exit 100
[ -z "$NEEDS_UPDATE" ] || [ -e "$BIN/updated" ] || exit 100
printf '#!/bin/sh\n' > "$BIN/mount.mergerfs"
chmod +x "$BIN/mount.mergerfs"
APT
    chmod +x "${work}/bin/apt-get"
}

for script in install.sh update.sh; do
    s="${repo}/installer/${script}"

    fake_bin
    run "${s}" "${work}/bin"
    check "${script}: installs the package" grep -q 'Show 0 mergerfs installed' "${work}/out.log"

    run "${s}" "${work}/bin"
    check "${script}: does nothing when it is there" test ! -s "${work}/apt.log"

    fake_bin
    NEEDS_UPDATE=1 run "${s}" "${work}/bin"
    check "${script}: refreshes old package lists" grep -q 'Show 0 mergerfs installed' "${work}/out.log"

    fake_bin
    BROKEN=1 run "${s}" "${work}/bin"
    check "${script}: a failure is reported" grep -q 'Show 3 mergerfs could not be installed' "${work}/out.log"
    check "${script}: a failure does not stop the run" grep -q '^finished$' "${work}/out.log"
done

# The pool part of the uninstaller, with its paths moved into a scratch
# directory. findmnt is absent from the scratch tree, so nothing is unmounted.
uninstall_purge() { # <root>
    local part
    part="$(sed -n '/^  # With a storage pool (#201)/,/^  rm -rf \/etc/p' "${repo}/installer/6dainas-uninstall.sh" | sed '$d')"
    part+=$'\n'"$(sed -n '/^  if \[\[ -d \${pool_files} \]\]; then$/,/^  fi$/p' "${repo}/installer/6dainas-uninstall.sh" | tail -n 5)"
    part="${part//\/var\/lib\/6dainas-os/$1/lib}"
    part="${part//\/DATA/$1/DATA}"
    bash -euo pipefail -c "${part}" > "${work}/out.log" 2>&1
}

mkdir -p "${work}/a/lib/files/Documents" "${work}/a/lib/db" "${work}/a/DATA"
echo mine > "${work}/a/lib/files/Documents/x"
uninstall_purge "${work}/a"
check "uninstall: pool files go back to /DATA" grep -qx mine "${work}/a/DATA/Documents/x"
check "uninstall: the state directory is removed" test ! -e "${work}/a/lib"

mkdir -p "${work}/b/lib/files" "${work}/b/lib/db" "${work}/b/DATA"
echo mine > "${work}/b/lib/files/x"
echo other > "${work}/b/DATA/x"
uninstall_purge "${work}/b"
check "uninstall: pool files stay when /DATA is not empty" grep -qx mine "${work}/b/lib/files/x"
check "uninstall: the rest of the state is removed" test ! -e "${work}/b/lib/db"

mkdir -p "${work}/c/lib/db" "${work}/c/DATA"
echo mine > "${work}/c/DATA/x"
uninstall_purge "${work}/c"
check "uninstall: without a pool /DATA is left alone" grep -qx mine "${work}/c/DATA/x"

exit "$((fails > 0))"
