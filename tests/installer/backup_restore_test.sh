#!/usr/bin/env bash
# scripts/backup.sh: backup and restore round trip while a service writes to
# its database (#45), with sqlite3/python3 and with neither.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/../.."

root="$(mktemp -d)"
writer=""
trap '[[ -z "${writer}" ]] || kill "${writer}" 2>/dev/null || true; rm -rf "${root}"' EXIT
fail() { echo "FAIL: $*" >&2; exit 1; }
pass() { echo "ok: $*"; }

export SIXDAINAS_DATA_DIR="${root}/data" SIXDAINAS_CONFIG_DIR="${root}/etc"
export SIXDAINAS_RUNTIME_DIR="${root}/run" SIXDAINAS_LOG_DIR="${root}/log"
data="${SIXDAINAS_DATA_DIR}"
user_db="${data}/user-service/user.db"
backups="${data}/backups"
python="$(command -v python3)"

# systemctl: units in $root/active are running; stopping the user service
# stops the writer. FAIL_STOP names a unit that does not stop.
mkdir -p "${root}/bin" "${root}/active"
cat > "${root}/bin/systemctl" <<MOCK
#!/usr/bin/env bash
unit="\${!#}"
case "\$1" in
  is-active) [[ -e "${root}/active/\${unit}" ]] ;;
  stop)
    echo "stop \${unit}" >> "${root}/calls"
    [[ "\${unit}" != "\${FAIL_STOP:-}" ]] || exit 1
    rm "${root}/active/\${unit}"
    if [[ "\${unit}" == 6dainas-user-service.service && -s "${root}/writer" ]]; then
      kill "\$(<"${root}/writer")"; rm "${root}/writer"
    fi ;;
  start) echo "start \${unit}" >> "${root}/calls"; touch "${root}/active/\${unit}" ;;
esac
MOCK
chmod +x "${root}/bin/systemctl"
export PATH="${root}/bin:${PATH}"

start_all() {
    touch "${root}/active/"{6dainas-gateway,6dainas-message-bus,6dainas-user-service,6dainas,6dainas-app-management}.service
    : > "${root}/calls"
}
# Two rows per commit, so a torn copy shows as an odd count. The commits stay
# in the -wal file: checkpoints are off.
start_writer() {
    "${python}" - "${user_db}" <<'PY' &
import sqlite3, sys, time
db = sqlite3.connect(sys.argv[1], timeout=30, isolation_level=None)
db.execute("PRAGMA journal_mode=WAL")
db.execute("PRAGMA wal_autocheckpoint=0")
db.execute("CREATE TABLE IF NOT EXISTS t (who TEXT)")
while True:
    db.execute("BEGIN")
    db.execute("INSERT INTO t VALUES ('writer')")
    db.execute("INSERT INTO t VALUES ('writer')")
    db.execute("COMMIT")
    time.sleep(0.002)
PY
    writer=$!
    echo "${writer}" > "${root}/writer"
}
query() { "${python}" -c 'import sqlite3,sys; print(sqlite3.connect(sys.argv[1], timeout=30).execute(sys.argv[2]).fetchone()[0])' "$1" "$2"; }

mkdir -p "${data}/user-service/files/1" "${data}/db" "${data}/apps/jellyfin" "${data}/auth" \
    "${root}/etc" "${root}/run" "${root}/log" "${backups}"
echo 'image: jellyfin' > "${data}/apps/jellyfin/docker-compose.yml"
echo '{"1":"admin"}' > "${data}/auth/user-roles.json"
echo '{"old":1}' > "${data}/auth/token-revocations.json"
echo avatar > "${data}/user-service/files/1/avatar.png"
echo 'port=80' > "${root}/etc/gateway.ini"
echo old > "${backups}/6dainas-os-backup-20200101_000000.tar.gz"
chmod 0755 "${backups}"; chmod 0644 "${backups}"/*

start_all
start_writer
for _ in {1..100}; do
    [[ -s "${user_db}-wal" ]] && (( $(query "${user_db}" 'SELECT count(*) FROM t' 2>/dev/null || echo 0) > 20 )) && break
    sleep 0.1
done

# ── backup while the services run ───────────────────────────────────────────
before="$(query "${user_db}" 'SELECT count(*) FROM t')"
(( before > 20 )) || fail "the writer did not start"
scripts/backup.sh backup > "${root}/out" || fail "backup: $(<"${root}/out")"
archive="$(tail -n 1 "${root}/out")"
[[ ! -s "${root}/calls" ]] || fail "the online backup stopped services: $(<"${root}/calls")"
[[ "$(stat -c %a "${archive}")" == 600 ]] || fail "the archive is readable by others"
[[ "$(stat -c %a "${backups}")" == 700 ]] || fail "the backup directory is open to others"
[[ -z "$(find "${backups}" -type f -perm /077)" ]] || fail "an old archive is still readable by others"
mkdir "${root}/x"; tar -xzf "${archive}" -C "${root}/x"
[[ ! -e "${root}/x/var/lib/6dainas-os/auth/token-revocations.json" ]] || fail "token revocations are in the archive"
saved="$(query "${root}/x/var/lib/6dainas-os/db/user.db" 'SELECT count(*) FROM t')"
(( saved >= before && saved % 2 == 0 )) || fail "backup holds ${saved} rows, ${before} were committed before it"
pass "a backup taken while a service writes holds every commit"

# ── restore while the services run ──────────────────────────────────────────
rm -r "${data}/apps/jellyfin"; mkdir "${data}/apps/newer"
echo '{}' > "${data}/auth/user-roles.json"
echo '{"new":1}' > "${data}/auth/token-revocations.json"
echo 'port=81' > "${root}/etc/gateway.ini"
echo y | scripts/backup.sh restore "${archive}" > "${root}/out" || fail "restore: $(<"${root}/out")"
[[ "$(query "${user_db}" 'SELECT count(*) FROM t')" == "${saved}" ]] || fail "restored user.db differs from the backup"
[[ "$(query "${user_db}" 'PRAGMA integrity_check')" == ok ]] || fail "restored user.db is damaged"
[[ -f "${data}/apps/jellyfin/docker-compose.yml" && -d "${data}/apps/newer" ]] || fail "apps were not restored"
[[ "$(<"${data}/auth/user-roles.json")" == '{"1":"admin"}' ]] || fail "roles were not restored"
[[ "$(<"${data}/auth/token-revocations.json")" == '{"new":1}' ]] || fail "token revocations were rolled back"
[[ "$(<"${root}/etc/gateway.ini")" == 'port=80' ]] || fail "configs were not restored"
diff "${root}/calls" - <<'EOF' || fail "services were not stopped and started around the restore"
stop 6dainas-app-management.service
stop 6dainas.service
stop 6dainas-user-service.service
stop 6dainas-message-bus.service
stop 6dainas-gateway.service
start 6dainas-gateway.service
start 6dainas-message-bus.service
start 6dainas-user-service.service
start 6dainas.service
start 6dainas-app-management.service
EOF
pass "a restore stops the services, puts everything back and starts them"

# ── a failed restore ────────────────────────────────────────────────────────
start_all
if echo y | FAIL_STOP=6dainas-message-bus.service scripts/backup.sh restore "${archive}" > "${root}/out" 2>&1; then
    fail "restore went on although a service did not stop"
fi
[[ "$(ls "${root}/active" | wc -l)" == 5 ]] || fail "services stayed down after a failed restore"
start_all
echo broken > "${root}/broken.tar.gz"
if echo y | scripts/backup.sh restore "${root}/broken.tar.gz" > "${root}/out" 2>&1; then fail "a broken archive was accepted"; fi
[[ ! -s "${root}/calls" ]] || fail "a broken archive stopped services"
pass "a failed restore leaves the services running"

# ── without sqlite3 and python3 ─────────────────────────────────────────────
printf '#!/bin/sh\nexit 1\n' > "${root}/bin/python3"; chmod +x "${root}/bin/python3"
if command -v sqlite3 >/dev/null; then
    echo "skip: sqlite3 is installed, so the copy with stopped services is not used"
else
    start_writer
    before="$(query "${user_db}" 'SELECT count(*) FROM t')"
    sleep 1 # the archive name has one-second resolution
    scripts/backup.sh backup > "${root}/out" || fail "backup: $(<"${root}/out")"
    archive="$(tail -n 1 "${root}/out")"
    grep -q '^stop 6dainas-user-service' "${root}/calls" || fail "the services kept running"
    [[ "$(ls "${root}/active" | wc -l)" == 5 ]] || fail "services were not started again"
    live="$(query "${user_db}" 'SELECT count(*) FROM t')"
    echo y | scripts/backup.sh restore "${archive}" > "${root}/out" || fail "restore: $(<"${root}/out")"
    [[ "$(query "${user_db}" 'SELECT count(*) FROM t')" == "${live}" ]] || fail "commits in the -wal were lost"
    (( live >= before )) || fail "rows were lost"
    pass "without sqlite3 and python3 the services stop for the copy"
fi
[[ -z "$(find /tmp -maxdepth 1 -name '6dainas-os-*-*' -newer "${root}/bin/systemctl" -user "$(id -u)" 2>/dev/null)" ]] || fail "staging directories left in /tmp"
echo "PASS: backup and restore"
