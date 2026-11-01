#!/usr/bin/env bash
# Scenario 07 — update.sh with the rclone a real machine may have (#26).
#
# Installs the build once, then runs update.sh -p /build from an empty
# working directory with:
#   1. a newer rclone at /usr/bin/rclone (and the user's own rclone in
#      /usr/local/bin) -> both kept, update completes, services restarted
#   2. an old rclone (v1.61.1) -> replaced by the bundled one, update completes
#   3. a broken bundled rclone package -> update stops before anything changes
#   4. the uninstall script cannot be downloaded -> update stops before
#      anything changes
# Every run must leave nothing behind in the working directory.

set -uo pipefail

# shellcheck source=../../migration/lib/assert.sh
. /test/lib/assert.sh

printf "\n\033[1m═══ Scenario 07 — update.sh and rclone ═══\033[0m\n"

if [[ ! -x /build/rclone/rclone ]]; then
    printf "\033[0;31mFAIL: /build has no bundled rclone (build/rclone)\033[0m\n" >&2
    exit 1
fi
SERVICES=(6dainas-gateway.service 6dainas-message-bus.service 6dainas-user-service.service
          6dainas-local-storage.service 6dainas-app-management.service rclone.service 6dainas.service)

fake_rclone() { # <path> <version>
    printf '#!/bin/sh\n# fake rclone %s\n[ "$1" = version ] && echo "rclone %s"\nexit 0\n' "$2" "$2" > "$1"
    chmod +x "$1"
}
stop_services() { systemctl stop "${SERVICES[@]}"; }
all_active() {
    local s
    for s in "${SERVICES[@]}"; do systemctl is-active "${s}" >/dev/null || return 1; done
}
run_update() { # <log>
    UPDATE_CWD="$(mktemp -d)"
    (cd "${UPDATE_CWD}" && bash /test/installer/update.sh -p /build) > "$1" 2>&1
    UPDATE_EC=$?
}
assert_clean_cwd() {
    assert_eq "$(ls -A "${UPDATE_CWD}")" "" "nothing left in the working directory ($1)"
}

printf "\n  fresh install (install.sh -p /build)\n"
bash /test/installer/install.sh -p /build > /tmp/install.log 2>&1
assert_exit_code $? 0 "install.sh exit 0"
if cmp -s /build/rclone/rclone /usr/bin/rclone; then
    _pass "fresh install puts the bundled rclone $(cat /build/rclone/VERSION) at /usr/bin/rclone"
else
    _fail "fresh install did not install the bundled rclone"
fi

# ── 1. newer rclone already installed ─────────────────────────────────────
printf "\n  case 1: newer rclone at /usr/bin/rclone, user rclone in /usr/local/bin\n"
fake_rclone /usr/bin/rclone v9.9.9
cp /usr/bin/rclone /tmp/rclone-newer
fake_rclone /usr/local/bin/rclone v1.40.0
cp /usr/local/bin/rclone /tmp/rclone-user
stop_services
run_update /tmp/update-newer.log
assert_exit_code "${UPDATE_EC}" 0 "update.sh exit 0"
cmp -s /usr/bin/rclone /tmp/rclone-newer && _pass "newer /usr/bin/rclone kept" || _fail "newer /usr/bin/rclone was replaced or removed"
cmp -s /usr/local/bin/rclone /tmp/rclone-user && _pass "rclone in /usr/local/bin untouched" || _fail "rclone in /usr/local/bin changed"
assert_file_contains /tmp/update-newer.log "rclone v9.9.9 is already installed" "log says the newer rclone is kept"
all_active && _pass "all services restarted" || _fail "services were not restarted"
assert_clean_cwd "case 1"
rm -f /usr/local/bin/rclone

# ── 2. old rclone ─────────────────────────────────────────────────────────
printf "\n  case 2: rclone v1.61.1 installed\n"
fake_rclone /usr/bin/rclone v1.61.1
stop_services
run_update /tmp/update-old.log
assert_exit_code "${UPDATE_EC}" 0 "update.sh exit 0"
cmp -s /build/rclone/rclone /usr/bin/rclone && _pass "old rclone replaced by the bundled one" || _fail "old rclone not replaced"
assert_file_contains /tmp/update-old.log "replacing v1.61.1" "log names the replaced version"
assert_eq "$(find /usr/bin -maxdepth 1 -name '.rclone.new.*' | wc -l)" "0" "no staged rclone left behind"
all_active && _pass "all services restarted" || _fail "services were not restarted"
assert_clean_cwd "case 2"

# Each failure case below must stop before the system changes. A marker
# file in the build's sysroot shows whether the sysroot copy happened.
marker=/build/sysroot/etc/6dainas-os/SCENARIO07_MARKER
mkdir -p "$(dirname "${marker}")"
echo marker > "${marker}"

# ── 3. broken bundled rclone ──────────────────────────────────────────────
printf "\n  case 3: bundled rclone package is broken\n"
fake_rclone /usr/bin/rclone v1.61.1
cp /usr/bin/rclone /tmp/rclone-old
cp /build/rclone/VERSION /tmp/rclone-version
echo "not-a-version" > /build/rclone/VERSION
run_update /tmp/update-broken.log
cp /tmp/rclone-version /build/rclone/VERSION
assert_eq "$([[ ${UPDATE_EC} -ne 0 ]] && echo stopped || echo continued)" "stopped" "update.sh stops (exit ${UPDATE_EC})"
assert_file_contains /tmp/update-broken.log "bundled rclone package is incomplete" "log explains why"
assert_not_exists /etc/6dainas-os/SCENARIO07_MARKER "new sysroot not copied"
cmp -s /usr/bin/rclone /tmp/rclone-old && _pass "installed rclone unchanged" || _fail "installed rclone changed"
assert_clean_cwd "case 3"

# ── 4. uninstall script unavailable ───────────────────────────────────────
printf "\n  case 4: uninstall script cannot be downloaded\n"
UPDATE_CWD="$(mktemp -d)"
(cd "${UPDATE_CWD}" && MOCK_CURL_FAIL=uninstall.sh bash /test/installer/update.sh -p /build) > /tmp/update-nouninstall.log 2>&1
UPDATE_EC=$?
assert_eq "$([[ ${UPDATE_EC} -ne 0 ]] && echo stopped || echo continued)" "stopped" "update.sh stops (exit ${UPDATE_EC})"
assert_file_contains /tmp/update-nouninstall.log "nothing has been changed" "log says nothing changed"
assert_not_exists /etc/6dainas-os/SCENARIO07_MARKER "new sysroot not copied"
assert_clean_cwd "case 4"

rm -f "${marker}"
assert_summary
