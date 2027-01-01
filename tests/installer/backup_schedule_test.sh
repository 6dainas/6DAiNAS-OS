#!/usr/bin/env bash
# scripts/backup.sh as the nightly timer and core-api use it (#199): settings,
# another disk as the destination, rotation, the state files, and the checks
# before a restore. backup_restore_test.sh has the round trip.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/../.."

root="$(mktemp -d)"
trap 'rm -rf "${root}"' EXIT
fail() { echo "FAIL: $*" >&2; [[ ! -s "${root}/out" ]] || cat "${root}/out" >&2; exit 1; }
pass() { echo "ok: $*"; }

export SIXDAINAS_DATA_DIR="${root}/data" SIXDAINAS_CONFIG_DIR="${root}/etc"
export SIXDAINAS_RUNTIME_DIR="${root}/run" SIXDAINAS_LOG_DIR="${root}/log"
export SIXDAINAS_BINARY="${root}/bin/6dainas"
data="${SIXDAINAS_DATA_DIR}"
backups="${data}/backups"
disk="${root}/disk"
mkdir -p "${root}/bin" "${data}/"{db,samba,user-service,apps/jellyfin,apps/empty} "${root}/etc" "${root}/run" "${root}/log" "${disk}"

# No services; $root/mounted names the one mount point; a fixed version.
printf '#!/bin/sh\nexit 3\n' > "${root}/bin/systemctl"
printf '#!/bin/sh\nfor last; do :; done\n[ "$last" = "$(cat "%s/mounted" 2>/dev/null)" ]\n' "${root}" > "${root}/bin/mountpoint"
version() { printf '#!/bin/sh\necho "git commit: x"\necho "v%s"\n' "$1" > "${root}/bin/6dainas"; chmod +x "${root}/bin/"*; }
version 0.6.0-beta.11
export PATH="${root}/bin:${PATH}"

run() { scripts/backup.sh "$@" > "${root}/out" 2>&1; }
state() { sed -n "s/^$2=//p" "${backups}/.last-$1"; }
count() { find "$1" -maxdepth 1 -name '6dainas-os-backup-[0-9]*.tar.gz' | wc -l; }
conf() { printf '%s\n' "$@" > "${root}/etc/backup.conf"; }
old_backups() { local i; for i in 1 2 3 4; do echo x > "$1/6dainas-os-backup-2020010${i}_000000.tar.gz"; done; }

echo 'services: {}' > "${data}/apps/jellyfin/docker-compose.yml"
echo '["half"]' > "${data}/apps/.installing.json"
echo key > "${data}/app-secrets.key"
echo '{"smtp":1}' > "${data}/user-service/alerts.json"
echo '{"enabled":true}' > "${data}/metrics.json"
echo '{}' > "${data}/samba/recycle-bin.json"
echo '{"password":"x"}' > "${data}/samba/credentials.json"
echo user > "${data}/db/user.db"

# ── settings and rotation ───────────────────────────────────────────────────
conf ENABLED=false KEEP=2
run scheduled || fail "scheduled backup that is off"
[[ ! -d "${backups}" ]] || fail "a scheduled backup ran although it is off"
mkdir -p "${backups}"; old_backups "${backups}"
echo up > "${backups}/6dainas-os-uploaded.tar.gz"
run backup || fail "manual backup"
[[ "$(count "${backups}")" == 2 ]] || fail "KEEP=2 left $(count "${backups}") backups"
[[ -f "${backups}/6dainas-os-backup-20200104_000000.tar.gz" ]] || fail "the newest old backup was removed"
[[ -f "${backups}/6dainas-os-uploaded.tar.gz" ]] || fail "the uploaded archive was rotated away"
[[ "$(state backup RESULT)" == ok && -n "$(state backup LAST_SUCCESS)" ]] || fail "state after a good backup"
archive="$(state backup ARCHIVE)"
[[ -f "${archive}" ]] || fail "the state names no archive"
pass "off means off, and only the newest KEEP backups stay"

# ── another disk ────────────────────────────────────────────────────────────
conf ENABLED=true KEEP=3 "DESTINATION=${disk}"
if run scheduled; then fail "a backup went to a disk that is not connected"; fi
[[ "$(state backup RESULT)" == failed && "$(state backup MESSAGE)" == *"not connected"* ]] || fail "state after a failed backup"
[[ -n "$(state backup LAST_SUCCESS)" ]] || fail "a failure forgot the last good backup"
[[ -z "$(ls "${disk}")" ]] || fail "wrote under the mount point of a missing disk"
echo "${disk}" > "${root}/mounted"
mkdir "${disk}/6dainas-os-backups"; old_backups "${disk}/6dainas-os-backups"
run scheduled || fail "backup to another disk"
[[ "$(count "${disk}/6dainas-os-backups")" == 3 ]] || fail "rotation on the other disk"
[[ "$(count "${backups}")" == 2 ]] || fail "the system disk's backups changed"
[[ "$(state backup RESULT)" == ok ]] || fail "state after the disk came back"
pass "backups go to the other disk, and fail when it is missing"

# ── one at a time ───────────────────────────────────────────────────────────
before="$(<"${backups}/.last-backup")"
( exec 7>"${backups}/.lock"; flock 7; sleep 12 ) & holder=$!
sleep 0.5
if run backup; then fail "two backups ran at once"; fi
[[ "$(<"${backups}/.last-backup")" == "${before}" ]] || fail "a refused backup overwrote the state of the running one"
kill "${holder}" 2>/dev/null || true; wait "${holder}" 2>/dev/null || true
pass "a second backup is refused while one runs"

# ── restore ─────────────────────────────────────────────────────────────────
archive="$(state backup ARCHIVE)"
echo changed > "${data}/db/user.db"
rm -r "${data}/apps/jellyfin" "${data}/app-secrets.key" "${data}/metrics.json" "${data}/user-service/alerts.json" "${data}/samba"
rm "${data}/apps/.installing.json"
run restore --yes "${archive}" || fail "restore without a prompt"
[[ "$(<"${data}/user-service/user.db")" == user ]] || fail "user.db was not restored"
[[ "$(<"${data}/app-secrets.key")" == key && -f "${data}/metrics.json" && -f "${data}/samba/recycle-bin.json" && -f "${data}/user-service/alerts.json" && -f "${data}/samba/credentials.json.restored" ]] || fail "secrets were not restored"
[[ "$(<"${data}/apps/.restored")" == jellyfin ]] || fail "restored apps: $(cat "${data}/apps/.restored")"
[[ ! -e "${data}/apps/.installing.json" ]] || fail "another NAS's running installs were restored"
[[ "$(state restore RESULT)" == ok && "$(state restore ARCHIVE)" == "${archive}" ]] || fail "state after a restore"
[[ "$(state backup ARCHIVE)" == "${archive}" ]] || fail "the backup before the restore changed the backup state"
safety="$(find "${backups}" -name '6dainas-os-backup-[0-9]*' | sort | tail -n 1)"
[[ "$(tar -xzOf "${safety}" ./var/lib/6dainas-os/db/user.db)" == changed ]] || fail "the state before the restore was not saved"
pass "a restore saves the current state first and names the apps to install"

# The oldest backup, restored while rotation wants it gone.
conf KEEP=1
run backup || fail "backup"
oldest="$(state backup ARCHIVE)"
run restore --yes "${oldest}" || fail "restore of the oldest backup"
[[ -f "${oldest}" ]] || fail "a restore deleted the backup it came from"
pass "a restore keeps its own archive"

# ── refused restores ────────────────────────────────────────────────────────
refused() { # <archive> <message>
  echo live > "${data}/db/other.db"
  if run restore --yes "$1"; then fail "restored: $2"; fi
  [[ "$(state restore RESULT)" == failed && "$(state restore MESSAGE)" == *"$2"* ]] || fail "expected '$2', got '$(state restore MESSAGE)'"
}
echo broken > "${root}/broken.tar.gz"; refused "${root}/broken.tar.gz" "damaged"
mkdir "${root}/photos"; tar -czf "${root}/photos.tar.gz" -C "${root}/photos" .; refused "${root}/photos.tar.gz" "not a 6DAiNAS-OS backup"
version 0.6.0; run backup || fail "backup"; stable="$(state backup ARCHIVE)"
version 0.6.0-beta.11; refused "${stable}" "Update the NAS first"
version 0.6.0-beta.9; run backup || fail "backup"; older="$(state backup ARCHIVE)"
version 0.6.0-beta.11; run restore --yes "${older}" || fail "restore of a backup from an older beta"
pass "damaged, foreign and newer archives are refused, older ones are not"
echo "PASS: scheduled backups"
