#!/usr/bin/env bash
# Tests prepare-service-user.sh, which moves the gateway's, message bus's and
# user service's state to places their own users may write (#24), and the
# backup script's handling of the moved databases.
#
# Runs against a scratch tree (SIXDAINAS_PREPARE_ROOT) without creating
# accounts or changing owners, so it needs no root. Ownership is checked on
# a real system.

set -euo pipefail

repo_root=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
script="$repo_root/services/core-api/build/sysroot/usr/share/6dainas-os/shell/prepare-service-user.sh"
root=$(mktemp -d /tmp/6dainas-prepare-test-XXXXXX)
trap 'rm -rf "$root"' EXIT

failures=0
pass() { printf 'ok    %s\n' "$1"; }
fail() { printf 'FAIL  %s\n' "$1" >&2; failures=$((failures + 1)); }
check() { # <description> <command...>
    local what="$1"; shift
    if "$@"; then pass "$what"; else fail "$what"; fi
}
mode_of() { stat -c %a "$1"; }

prepare() {
    SIXDAINAS_PREPARE_ROOT="$root" SIXDAINAS_PREPARE_NO_ACCOUNTS=1 \
        SIXDAINAS_PREPARE_ROOT_UID="$(id -u)" \
        bash "$script" "$@" > "$root/last.log" 2>&1
}

etc="$root/etc/6dainas-os"
data="$root/var/lib/6dainas-os"
run="$root/var/run/6dainas-os"
logs="$root/var/log/6dainas-os"

# ── A v0.6 layout, everything written by root-run services ──────────────────
mkdir -p "$etc" "$data/db" "$data/1" "$data/2" "$data/apps/x" "$data/auth" "$run" "$logs"
printf '[gateway]\nport=8080\n' > "$etc/gateway.ini"
printf '[gateway]\nport=\n' > "$etc/gateway.ini.sample"
cat > "$etc/user-service.conf" <<'EOF'
[app]
LogSaveName = user-service
DBPath     = /var/lib/6dainas-os/db
UserDataPath = /var/lib/6dainas-os
EOF
printf 'users' > "$data/db/user.db"
printf 'users-wal' > "$data/db/user.db-wal"
printf 'bus' > "$data/db/message-bus.db"
printf 'core' > "$data/db/casaOS.db"
printf 'png' > "$data/1/avatar.png"
printf 'png2' > "$data/2/avatar.png"
printf 'roles' > "$data/auth/user-roles.json"; chmod 0600 "$data/auth/user-roles.json"
printf 'tok' > "$run/service-token"; chmod 0600 "$run/service-token"
printf 'http://127.0.0.1:1' > "$run/casaos.url"; chmod 0600 "$run/casaos.url"
printf 'stale' > "$run/message-bus.db"
printf 'log' > "$logs/gateway.log"

# ── gateway ─────────────────────────────────────────────────────────────────
check "gateway: prepare succeeds" prepare gateway
check "gateway.ini moved into gateway.d" test "$(cat "$etc/gateway.d/gateway.ini")" = $'[gateway]\nport=8080'
check "old path is a symlink to it" test "$(readlink "$etc/gateway.ini")" = gateway.d/gateway.ini
check "config still readable through the old path" grep -q 'port=8080' "$etc/gateway.ini"
check "gateway.d is 2750" test "$(mode_of "$etc/gateway.d")" = 2750
check "runtime dir is 3775" test "$(mode_of "$run")" = 3775
check "log dir is 1775" test "$(mode_of "$logs")" = 1775
for writer in . root 6dainas-gateway; do
    check "audit log folder $writer is 2750" test "$(mode_of "$data/audit/$writer")" = 2750
done
check "service token readable by the group" test "$(mode_of "$run/service-token")" = 640
check "root's .url files readable by the group" test "$(mode_of "$run/casaos.url")" = 640

check "gateway: second run succeeds" prepare gateway
check "second run keeps the config" grep -q 'port=8080' "$etc/gateway.d/gateway.ini"
check "second run leaves no extra files" test "$(ls "$etc/gateway.d")" = gateway.ini

# A rollback or installer that writes a real gateway.ini again wins.
rm "$etc/gateway.ini"; printf '[gateway]\nport=9090\n' > "$etc/gateway.ini"
check "gateway: run after a real gateway.ini reappears" prepare gateway
check "the newer gateway.ini is the live one" grep -q 'port=9090' "$etc/gateway.d/gateway.ini"
check "the replaced copy is kept aside" compgen -G "$etc/gateway.d/gateway.ini.superseded-*" >/dev/null
check "the link is back" test -L "$etc/gateway.ini"

# A missing config is created from the sample, never written through a link.
rm -f "$etc/gateway.ini" "$etc/gateway.d/gateway.ini"
ln -s /nonexistent/target "$etc/gateway.d/gateway.ini"
check "gateway: run with a dangling link in gateway.d" prepare gateway
check "sample installed as a regular file" test -f "$etc/gateway.d/gateway.ini" -a ! -L "$etc/gateway.d/gateway.ini"
check "nothing written through the link" test ! -e /nonexistent/target

# ── message-bus ─────────────────────────────────────────────────────────────
check "message-bus: prepare succeeds" prepare message-bus
check "message-bus.db moved" test "$(cat "$data/message-bus/message-bus.db")" = bus
check "old message-bus.db gone" test ! -e "$data/db/message-bus.db"
check "message-bus dir is 0750" test "$(mode_of "$data/message-bus")" = 750
check "stale runtime database removed" test ! -e "$run/message-bus.db"
check "other databases untouched" test "$(cat "$data/db/casaOS.db")" = core
check "message-bus: second run succeeds" prepare message-bus
check "database still there" test "$(cat "$data/message-bus/message-bus.db")" = bus

# ── user-service ────────────────────────────────────────────────────────────
check "user-service: prepare succeeds" prepare user-service
check "audit log folder 6dainas-user-service is 2750" test "$(mode_of "$data/audit/6dainas-user-service")" = 2750
check "user.db moved" test "$(cat "$data/user-service/user.db")" = users
check "its -wal moved with it" test "$(cat "$data/user-service/user.db-wal")" = users-wal
check "old user.db gone" test ! -e "$data/db/user.db" -a ! -e "$data/db/user.db-wal"
check "per-user folder 1 moved" test "$(cat "$data/user-service/files/1/avatar.png")" = png
check "per-user folder 2 moved" test "$(cat "$data/user-service/files/2/avatar.png")" = png2
check "old per-user folders gone" test ! -e "$data/1" -a ! -e "$data/2"
check "non-numeric folders untouched" test -d "$data/apps/x"
check "conf DBPath rewritten" grep -qx 'DBPath     = /var/lib/6dainas-os/user-service' "$etc/user-service.conf"
check "conf UserDataPath rewritten" grep -qx 'UserDataPath = /var/lib/6dainas-os/user-service/files' "$etc/user-service.conf"
check "auth files kept" test "$(cat "$data/auth/user-roles.json")" = roles
check "root's auth files made group-readable" test "$(mode_of "$data/auth/user-roles.json")" = 640
check "auth dir is 2750" test "$(mode_of "$data/auth")" = 2750

check "user-service: second run succeeds" prepare user-service
check "conf unchanged by the second run" grep -qx 'DBPath     = /var/lib/6dainas-os/user-service' "$etc/user-service.conf"

# A restored or rolled-back legacy user.db next to the live one is kept aside.
printf 'old-users' > "$data/db/user.db"
check "user-service: run with a second user.db" prepare user-service
check "the live user.db is kept" test "$(cat "$data/user-service/user.db")" = users
check "the legacy one is set aside, not deleted" compgen -G "$data/db/user.db.superseded-*" >/dev/null

# A custom path in the config is left alone.
sed -i 's#^DBPath .*#DBPath = /srv/users#' "$etc/user-service.conf"
check "user-service: run with a custom DBPath" prepare user-service
check "custom DBPath kept" grep -qx 'DBPath = /srv/users' "$etc/user-service.conf"

# ── arguments ───────────────────────────────────────────────────────────────
check "accounts mode succeeds" prepare accounts
if prepare something-else; then fail "unknown service is refused"; else pass "unknown service is refused"; fi

# ── backup.sh keeps archives in the old layout and restores to the new ─────
export SIXDAINAS_DATA_DIR="$data" SIXDAINAS_CONFIG_DIR="$etc" SIXDAINAS_RUNTIME_DIR="$run" SIXDAINAS_LOG_DIR="$logs"
export SIXDAINAS_BACKUP_DIR="$root/backups"
archive=$("$repo_root/scripts/backup.sh" backup | tail -n 1)
listing=$(tar -tzf "$archive")
check "backup holds user.db under db/" grep -q 'var/lib/6dainas-os/db/user.db$' <<<"$listing"
check "backup holds message-bus.db under db/" grep -q 'var/lib/6dainas-os/db/message-bus.db$' <<<"$listing"
printf 'changed' > "$data/user-service/user.db"
printf 'y\n' | "$repo_root/scripts/backup.sh" restore "$archive" >/dev/null
check "restore puts user.db back in user-service/" test "$(cat "$data/user-service/user.db")" = users
check "restore puts message-bus.db back in message-bus/" test "$(cat "$data/message-bus/message-bus.db")" = bus

if [[ ${failures} -gt 0 ]]; then
    echo "${failures} check(s) failed" >&2
    exit 1
fi
echo "PASS: prepare-service-user.sh and backup layout"
