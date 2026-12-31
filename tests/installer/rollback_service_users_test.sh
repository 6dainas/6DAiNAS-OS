#!/usr/bin/env bash
# Rolling back from a release whose services run as their own users (#24) to
# one that runs them as root: install.sh and update.sh must give the shared
# runtime and log directories back to root, or the older services can't start,
# and put the per-user folders back where the older release looks for them.
# Runs the real functions against a scratch tree, with chown recorded.
set -uo pipefail
cd "$(dirname "$0")/../.." || exit 1

work="$(mktemp -d)"
trap 'rm -rf "${work}"' EXIT
failures=0
check() { # <description> <command...>
    local what="$1"; shift
    if "$@"; then echo "PASS  ${what}"; else echo "FAIL  ${what}"; failures=$((failures + 1)); fi
}

for source in installer/update.sh:undo_service_users installer/install.sh:itx_undo_service_users; do
    script="${source%%:*}" fn="${source##*:}"
    root="${work}/${fn}"
    data="${root}/var/lib/6dainas-os"
    sed -n "/^${fn}() {/,/^}/p" "${script}" \
        | sed -E "s#(^|[ \"])/(run|var|usr)/#\1${root}/\2/#g" > "${work}/${fn}.sh"
    check "${script}: ${fn} found" grep -q "${root}/run/6dainas-os" "${work}/${fn}.sh"

    seed() {
        rm -rf "${root}"
        mkdir -p "${root}/run/6dainas-os" "${root}/var/log/6dainas-os" "${root}/usr/share/6dainas-os/shell" \
            "${data}/user-service/files/1" "${data}/user-service/files/2" "${data}/user-service/files/notes" "${data}/2"
        chmod 3775 "${root}/run/6dainas-os"
        chmod 1775 "${root}/var/log/6dainas-os"
        echo new > "${data}/user-service/files/1/avatar.png"
        echo old > "${data}/2/avatar.png"
        : > "${work}/chown.log"
    }
    run() (
        chown() { echo "$*" >> "${work}/chown.log"; }
        # shellcheck disable=SC1090
        . "${work}/${fn}.sh"
        "${fn}"
    )

    seed
    check "${fn}: succeeds" run
    check "${fn}: the runtime directory is no longer sticky or shared" \
        test "$(stat -c %a "${root}/run/6dainas-os")" = 755
    check "${fn}: the log directory is no longer sticky or shared" \
        test "$(stat -c %a "${root}/var/log/6dainas-os")" = 755
    check "${fn}: runtime files go back to root" grep -qx -- "-R -h root:root ${root}/run/6dainas-os" "${work}/chown.log"
    check "${fn}: log files go back to root" grep -qx -- "-R -h root:root ${root}/var/log/6dainas-os" "${work}/chown.log"
    check "${fn}: a user's folder moves back" test "$(cat "${data}/1/avatar.png" 2>/dev/null)" = new
    check "${fn}: an existing folder is never overwritten" test "$(cat "${data}/2/avatar.png")" = old
    check "${fn}: other folders stay" test -d "${data}/user-service/files/notes"

    seed
    touch "${root}/usr/share/6dainas-os/shell/prepare-service-user.sh"
    check "${fn}: succeeds when the restored release has its own service users" run
    check "${fn}: that release keeps its per-user folders" test -f "${data}/user-service/files/1/avatar.png"
done

exit "$((failures > 0))"
