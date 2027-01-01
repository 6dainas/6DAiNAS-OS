#!/usr/bin/env bash
# backup.sh — 6DAiNAS-OS state backup and restore
# Usage:
#   backup.sh                       Create a timestamped backup
#   backup.sh scheduled             The same, unless scheduled backups are off
#   backup.sh restore [--yes] <file>  Restore from a backup archive
#
# On a NAS this is /usr/share/6dainas-os/backup/backup.sh, run every night by
# 6dainas-backup.timer and from Settings > System in the UI (#199). The
# settings are in /etc/6dainas-os/backup.conf, written by core-api:
#   ENABLED=true        scheduled backups on or off
#   KEEP=7              how many backups to keep
#   DESTINATION=/mnt/x  mount point of another disk; empty: the system disk
#
# Run it as root. A backup is taken while the services run: databases are
# copied with SQLite's online backup, through sqlite3 or python3, whichever
# is installed. With neither, the services stop for the copy. A restore stops
# the running services and starts them again (#45).
#
# In the archive: configs, databases, apps (their compose files and the key
# their passwords derive from), user roles and files, the alert settings, the
# password of the shared folders, logs. Not in it: AppData (what the apps
# store) and /DATA.

set -euo pipefail

# Archives hold password hashes and app secrets: nobody else may read them,
# or the staging directories.
umask 077

# shellcheck disable=SC1091
. "$(dirname "${BASH_SOURCE[0]}")/lib/paths.sh"

# On the system disk. The state files and the lock are always here; the
# archives too, unless another disk is the destination.
BACKUP_DIR="${SIXDAINAS_BACKUP_DIR:-/var/lib/6dainas-os/backups}"

CONFDIR="${SIXDAINAS_CONFIG_DIR}"
DBDIR="${SIXDAINAS_DB_DIR}"
RUNDIR="${SIXDAINAS_RUNTIME_DIR}"
LOGDIR="${SIXDAINAS_LOG_DIR}"

# The user service and the message bus run as their own users and keep their
# databases in their own directories (#24). Archives still hold every
# database under var/lib/6dainas-os/db/, so old and new archives restore the
# same way; this maps a database to the directory it lives in.
db_home() { # <file name>
  case "$1" in
    user.db)        printf '%s\n' "${SIXDAINAS_DATA_DIR}/user-service" ;;
    message-bus.db) printf '%s\n' "${SIXDAINAS_DATA_DIR}/message-bus" ;;
    *)              printf '%s\n' "$DBDIR" ;;
  esac
}

RED='\033[0;31m'
GREEN='\033[0;32m'
CYAN='\033[0;36m'
YELLOW='\033[1;33m'
RESET='\033[0m'

info()  { printf "${CYAN}[INFO]${RESET}  %s\n" "$*"; }
ok()    { printf "${GREEN}[OK]${RESET}    %s\n" "$*"; }
warn()  { printf "${YELLOW}[WARN]${RESET}  %s\n" "$*"; }
error() { LAST_ERROR="$*"; printf "${RED}[ERROR]${RESET} %s\n" "$*" >&2; }
LAST_ERROR=""

# Read, never sourced: the file holds data, not code.
setting() { # <key>
  [[ -f "${CONFDIR}/backup.conf" ]] || return 0
  sed -n "s/^$1=//p" "${CONFDIR}/backup.conf" | tail -n 1
}

# ── state for the UI ────────────────────────────────────────────────────────
# core-api reads .last-backup and .last-restore: it shows them and raises the
# alert when a backup failed. RESULT is running, ok or failed.
JOB=""
JOB_STARTED=""
JOB_ARCHIVE=""
LAST_SUCCESS=""

write_state() { # <result> <message>
  local file="$BACKUP_DIR/.last-$JOB" finished=""
  [[ "$1" == running ]] || finished=$(date +%s)
  # One line per field, whatever the message holds.
  printf 'RESULT=%s\nSTARTED=%s\nFINISHED=%s\nLAST_SUCCESS=%s\nARCHIVE=%s\nMESSAGE=%s\n' \
    "$1" "$JOB_STARTED" "$finished" "$LAST_SUCCESS" "$JOB_ARCHIVE" \
    "$(printf '%s' "$2" | tr '[:cntrl:]' ' ')" > "$file.new" \
    && mv -f -- "$file.new" "$file"
}

# The backup a restore takes first is a step of that restore: it has no state
# of its own and runs under the restore's lock.
NESTED="${SIXDAINAS_BACKUP_NESTED:-}"

begin_job() { # backup|restore
  mkdir -p "$BACKUP_DIR"
  # Archives of earlier versions were readable by every local user.
  chmod 0700 "$BACKUP_DIR"
  [[ -z "$NESTED" ]] || return 0
  if command -v flock >/dev/null 2>&1; then
    exec 8>"$BACKUP_DIR/.lock"
    flock -w 10 8 || { error "Another backup or restore is running"; return 1; }
  fi
  JOB="$1"
  JOB_STARTED=$(date +%s)
  LAST_SUCCESS=$(sed -n 's/^LAST_SUCCESS=//p' "$BACKUP_DIR/.last-$JOB" 2>/dev/null || true)
  write_state running ""
}

# Single files that a NAS can't be restored without: the key app passwords
# derive from (#15), the alert settings (#197), the shared folders' password.
STATE_FILES=(app-secrets.key metrics.json user-service/alerts.json samba/credentials.json samba/recycle-bin.json)

# Dependencies first; stopped in reverse order.
SERVICES=(6dainas-gateway 6dainas-message-bus 6dainas-user-service
          6dainas 6dainas-local-storage 6dainas-app-management)
STOPPED=()
WORK_DIR=""

stop_services() {
  command -v systemctl >/dev/null 2>&1 || return 0
  local i unit
  for (( i = ${#SERVICES[@]} - 1; i >= 0; i-- )); do
    unit="${SERVICES[i]}.service"
    systemctl is-active --quiet "$unit" 2>/dev/null || continue
    # Recorded first: a stop that fails half way is started again too.
    STOPPED=("$unit" "${STOPPED[@]}")
    info "Stopping $unit..."
    systemctl stop "$unit" || { error "Could not stop $unit"; return 1; }
  done
}

start_services() {
  local unit failed=0
  for unit in "${STOPPED[@]}"; do
    info "Starting $unit..."
    systemctl start "$unit" || { error "$unit did not start; see: journalctl -u $unit"; failed=1; }
  done
  STOPPED=()
  return "$failed"
}

# On every exit, failures and Ctrl-C included.
cleanup() {
  local status=$?
  trap - EXIT
  start_services || status=1
  [[ -z "$WORK_DIR" ]] || rm -rf -- "$WORK_DIR"
  if [[ -n "$JOB" ]]; then
    if (( status == 0 )); then
      LAST_SUCCESS=$(date +%s)
      write_state ok "" || true
    else
      write_state failed "${LAST_ERROR:-It stopped before it was done. The system log has the details.}" || true
    fi
  fi
  exit "$status"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

is_sqlite() { [[ "$(head -c 15 -- "$1" | tr -d '\0')" == "SQLite format 3" ]]; }

have_online_backup() {
  command -v sqlite3 >/dev/null 2>&1 || python3 -c 'import sqlite3' >/dev/null 2>&1
}

# copy_db <live .db> <directory>
# A consistent copy, with every commit made so far, including the ones that
# are still only in the -wal file (databases run in WAL mode, #53).
copy_db() {
  local src="$1" dest; dest="$2/$(basename "$1")"
  rm -f -- "$dest" "$dest-wal"
  if ! is_sqlite "$src"; then
    cp -a -- "$src" "$dest"
    return
  fi
  if command -v sqlite3 >/dev/null 2>&1; then
    sqlite3 -bail "$src" '.timeout 30000' ".backup '${dest//\'/\'\'}'" || return 1
    [[ "$(sqlite3 "$dest" 'PRAGMA quick_check;')" == ok ]] || { error "The copy of $src is damaged"; return 1; }
  elif have_online_backup; then
    python3 - "$src" "$dest" <<'PY' || return 1
import sqlite3, sys
src = sqlite3.connect(sys.argv[1], timeout=30)
dest = sqlite3.connect(sys.argv[2])
src.backup(dest)
result = dest.execute("PRAGMA quick_check").fetchone()[0]
dest.close()
src.close()
if result != "ok":
    sys.exit(f"The copy of {sys.argv[1]} is damaged: {result}")
PY
  else
    # The services are stopped (see cmd_backup), so the two files match.
    cp -a -- "$src" "$dest"
    if [[ -s "$src-wal" ]]; then cp -a -- "$src-wal" "$dest-wal"; fi
  fi
  # Keep the service's owner and mode, for the restore.
  chmod --reference="$src" -- "$dest"
  if [[ "$(id -u)" == 0 ]]; then chown --reference="$src" -- "$dest"; fi
}

# Sets TARGET_DIR, where this backup goes.
TARGET_DIR=""
prepare_target() {
  local disk; disk=$(setting DESTINATION)
  TARGET_DIR="$BACKUP_DIR"
  if [[ -n "$disk" && -z "$NESTED" ]]; then
    # Without the disk, its mount point is a folder on the system disk.
    mountpoint -q -- "$disk" || { error "The backup disk at $disk is not connected"; return 1; }
    TARGET_DIR="$disk/6dainas-os-backups"
    [[ ! -L "$TARGET_DIR" ]] || { error "$TARGET_DIR is a link, not a folder"; return 1; }
    mkdir -p -- "$TARGET_DIR" || { error "Could not write to the backup disk at $disk"; return 1; }
    # exFAT and FAT have no permissions: the archive is then as private as the disk.
    chmod 0700 "$TARGET_DIR" 2>/dev/null || warn "$disk does not support file permissions; anyone who can read the disk can read the backups"
  fi
  find "$TARGET_DIR" -maxdepth 1 -type f -name '6dainas-os-backup-*.tar.gz' -exec chmod 0600 {} + 2>/dev/null || true
}

# The version this NAS runs, such as 0.6.0-beta.11; nothing when unknown.
installed_version() {
  local binary="${SIXDAINAS_BINARY:-/usr/bin/6dainas}" version
  [[ -x "$binary" ]] || return 0
  version=$(timeout 10 "$binary" -v 2>/dev/null | tail -n 1) || return 0
  while [[ "$version" == v* ]]; do version="${version#v}"; done
  [[ ! "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$ ]] || printf '%s\n' "$version"
}

# sort -V puts "~" before everything, so 0.6.0~beta.11 comes before 0.6.0.
is_newer() { # <version> <than version>
  [[ "$1" != "$2" && "$(printf '%s\n' "${1/-/\~}" "${2/-/\~}" | sort -V | tail -n 1)" == "${1/-/\~}" ]]
}

# Keeps the newest KEEP backups. PROTECT is the archive being restored.
rotate() {
  local keep old; keep=$(setting KEEP)
  [[ "$keep" =~ ^[1-9][0-9]{0,2}$ ]] || keep=7
  # Uploaded archives have another name and are left alone.
  while IFS= read -r old; do
    [[ "$TARGET_DIR/$old" != "${SIXDAINAS_BACKUP_PROTECT:-}" ]] || continue
    rm -f -- "$TARGET_DIR/$old"
    info "Removed old backup: $TARGET_DIR/$old"
  done < <(find "$TARGET_DIR" -maxdepth 1 -type f -name '6dainas-os-backup-[0-9]*.tar.gz' -printf '%f\n' | sort -r | tail -n "+$((keep + 1))")
}

cmd_backup() {
  begin_job backup
  prepare_target

  local staging; staging=$(mktemp -d /tmp/6dainas-os-backup-XXXXXX)
  WORK_DIR="$staging"
  local archive
  while :; do
    archive="$TARGET_DIR/6dainas-os-backup-$(date '+%Y%m%d_%H%M%S').tar.gz"
    [[ -e "$archive" ]] || break
    sleep 1 # the name has one-second resolution
  done
  printf 'VERSION=%s\n' "$(installed_version)" > "$staging/backup-info"

  if ! have_online_backup; then
    warn "Neither sqlite3 nor python3 is installed: stopping the services while the databases are copied"
    stop_services
  fi

  info "Staging backup to $staging..."

  # --- configs ---
  if [[ -d "$CONFDIR" ]]; then
    mkdir -p "$staging/etc/6dainas-os"
    cp -a "$CONFDIR"/. "$staging/etc/6dainas-os/" 2>/dev/null || warn "No configs found in $CONFDIR"
    info "Configs: $(ls "$CONFDIR"/*.conf "$CONFDIR"/*.ini 2>/dev/null | wc -l) files"
  else
    warn "Config dir $CONFDIR not found — skipping"
  fi

  # --- SQLite databases ---
  if [[ -d "$DBDIR" ]]; then
    mkdir -p "$staging/var/lib/6dainas-os/db"
    for db in "$DBDIR"/*.db; do
      [[ -f "$db" ]] || continue
      # The Cyber Attack Map database has an explicit short retention policy
      # and machine-local HMAC identity. Never extend that lifetime through a
      # general system backup or restore it without its corresponding key.
      [[ "$(basename "$db")" == "security.db" ]] && continue
      copy_db "$db" "$staging/var/lib/6dainas-os/db"
    done
    local name
    for name in user.db message-bus.db; do
      # Where both exist, the service's own directory is the live one.
      if [[ -f "$(db_home "$name")/$name" ]]; then
        copy_db "$(db_home "$name")/$name" "$staging/var/lib/6dainas-os/db"
      fi
    done
    local db_count; db_count=$(find "$staging/var/lib/6dainas-os/db" -name '*.db' 2>/dev/null | wc -l)
    info "Databases: $db_count durable .db files (ephemeral security.db excluded)"
  else
    warn "DB dir $DBDIR not found — skipping"
  fi

  start_services

  # --- apps, and the user state that belongs with user.db ---
  # token-revocations.json is left out: restoring an old one would make
  # signed-out sessions valid again.
  local state="$staging/var/lib/6dainas-os"
  if [[ -d "$SIXDAINAS_APPS_DIR" ]]; then
    mkdir -p "$state/apps"
    cp -a "$SIXDAINAS_APPS_DIR"/. "$state/apps/"
    # Notes of app-management about work in progress on this NAS.
    rm -f -- "$state/apps/.installing.json" "$state/apps/.restored"
    info "Apps: $(find "$state/apps" -mindepth 1 -maxdepth 1 -type d | wc -l) (their data in AppData is not included)"
  fi
  if [[ -f "$SIXDAINAS_DATA_DIR/auth/user-roles.json" ]]; then
    mkdir -p "$state/auth"
    cp -a "$SIXDAINAS_DATA_DIR/auth/user-roles.json" "$state/auth/"
  fi
  if [[ -d "$SIXDAINAS_DATA_DIR/user-service/files" ]]; then
    mkdir -p "$state/user-service/files"
    cp -a "$SIXDAINAS_DATA_DIR/user-service/files"/. "$state/user-service/files/"
  fi

  local part
  for part in "${STATE_FILES[@]}"; do
    [[ -f "$SIXDAINAS_DATA_DIR/$part" ]] || continue
    mkdir -p "$(dirname "$state/$part")"
    cp -a "$SIXDAINAS_DATA_DIR/$part" "$state/$part"
  done

  # --- gateway routes (runtime reference) ---
  if [[ -f "$RUNDIR/routes.json" ]]; then
    mkdir -p "$staging/var/run/6dainas-os"
    cp "$RUNDIR/routes.json" "$staging/var/run/6dainas-os/"
    info "Gateway routes: routes.json included"
  else
    warn "routes.json not found in $RUNDIR — skipping"
  fi

  # --- logs ---
  if [[ -d "$LOGDIR" ]]; then
    mkdir -p "$staging/var/log/6dainas-os"
    for log in "$LOGDIR"/*.log; do
      [[ -f "$log" ]] || continue
      cp -a "$log" "$staging/var/log/6dainas-os/"
    done
    local log_count; log_count=$(find "$LOGDIR" -name '*.log' 2>/dev/null | wc -l)
    info "Logs: $log_count .log files"
  else
    warn "Log dir $LOGDIR not found — skipping"
  fi

  # --- create archive ---
  info "Compressing archive..."
  # Renamed into place, so a full disk never leaves half an archive.
  if ! tar -czf "$archive.partial" -C "$staging" .; then
    rm -f -- "$archive.partial"
    error "Could not write $archive. Is the disk full?"
    return 1
  fi
  mv -- "$archive.partial" "$archive"
  JOB_ARCHIVE="$archive"
  local size; size=$(du -sh "$archive" | cut -f1)
  ok "Backup created: $archive ($size)"

  rotate
  echo "$archive"
}

cmd_restore() {
  local assume_yes=""
  if [[ "${1:-}" == --yes ]]; then assume_yes=1; shift; fi
  local archive="${1:-}"

  if [[ -z "$archive" ]]; then
    error "Usage: $0 restore [--yes] <backup-file>"
    exit 1
  fi

  if [[ ! -f "$archive" ]]; then
    error "Backup file not found: $archive"
    exit 1
  fi

  if [[ -z "$assume_yes" ]]; then
    warn "This will overwrite live config and database files."
    printf "Restore from %s? [y/N] " "$archive"
    read -r confirm
    if [[ ! "$confirm" =~ ^[Yy]$ ]]; then
      info "Restore cancelled."
      exit 0
    fi
  fi

  begin_job restore
  JOB_ARCHIVE="$archive"
  # An update replaces the same files. The lock also keeps one from starting.
  if [[ "$(id -u)" == 0 && -d /run/lock ]] && command -v flock >/dev/null 2>&1; then
    exec 9>/run/lock/6dainas-update.lock
    flock -n 9 || { error "A 6DAiNAS-OS update is running. Restore when it has finished"; return 1; }
  fi

  local staging; staging=$(mktemp -d /tmp/6dainas-os-restore-XXXXXX)
  WORK_DIR="$staging"

  # Everything that can be wrong with the archive shows before anything stops.
  info "Extracting $archive..."
  tar -xpzf "$archive" -C "$staging" || { error "The file is damaged or not a backup"; return 1; }
  if [[ ! -d "$staging/etc/6dainas-os" && ! -d "$staging/var/lib/6dainas-os" &&
        ! -d "$staging/etc/casaos" && ! -d "$staging/var/lib/casaos" ]]; then
    error "The file is not a 6DAiNAS-OS backup"
    return 1
  fi
  # The databases of a newer version can't be opened by this one.
  local made_by="" running
  [[ ! -f "$staging/backup-info" ]] || made_by=$(sed -n 's/^VERSION=//p' "$staging/backup-info" | head -n 1)
  running=$(installed_version)
  if [[ -n "$made_by" && -n "$running" ]] && is_newer "$made_by" "$running"; then
    error "The backup is from version $made_by and this NAS runs $running. Update the NAS first"
    return 1
  fi

  # So that restoring the wrong backup can be undone. A NAS too broken to back
  # up is the one that needs its restore most, so a failure stops nothing.
  info "Backing up the current state first..."
  SIXDAINAS_BACKUP_NESTED=1 SIXDAINAS_BACKUP_PROTECT="$archive" bash "${BASH_SOURCE[0]}" backup \
    || warn "The current state could not be backed up; restoring anyway"

  stop_services

  # Restore configs
  local config_backup="$staging/etc/6dainas-os"
  [[ -d "$config_backup" ]] || config_backup="$staging/etc/casaos"
  if [[ -d "$config_backup" ]]; then
    mkdir -p "$CONFDIR"
    cp -a "$config_backup"/. "$CONFDIR/"
    ok "Configs restored to $CONFDIR"
  fi

  # Restore databases
  local db_backup="$staging/var/lib/6dainas-os/db"
  [[ -d "$db_backup" ]] || db_backup="$staging/var/lib/casaos/db"
  if [[ -d "$db_backup" ]]; then
    mkdir -p "$DBDIR"
	for db in "$db_backup"/*.db; do
	  [[ -f "$db" ]] || continue
	  # Never import an old telemetry database whose retention window and
	  # machine-local HMAC key cannot be verified on this installation.
	  [[ "$(basename "$db")" == "security.db" ]] && continue
	  # A -wal/-shm left from the live database belongs to the old file
	  # and would be replayed onto the restored one (#53).
	  local home; home=$(db_home "$(basename "$db")")
	  mkdir -p "$home"
	  rm -f -- "$home/$(basename "$db")-wal" "$home/$(basename "$db")-shm"
	  cp -a "$db" "$home/"
	  # Only archives made without sqlite3 and python3 hold a -wal, taken
	  # while the services were stopped.
	  if [[ -f "$db-wal" ]]; then cp -a "$db-wal" "$home/"; fi
	done
    ok "Databases restored to $DBDIR"
  fi

  # Restore apps, user roles and user files. Apps added since the backup stay.
  local state="$staging/var/lib/6dainas-os" part
  for part in apps auth user-service/files; do
    [[ -d "$state/$part" ]] || continue
    mkdir -p "$SIXDAINAS_DATA_DIR/$part"
    cp -a "$state/$part"/. "$SIXDAINAS_DATA_DIR/$part/"
    ok "Restored $SIXDAINAS_DATA_DIR/$part"
  done
  for part in "${STATE_FILES[@]}"; do
    [[ -f "$state/$part" ]] || continue
    mkdir -p "$(dirname "$SIXDAINAS_DATA_DIR/$part")"
    cp -a "$state/$part" "$SIXDAINAS_DATA_DIR/$part"
  done
  # Samba has its own copy of this password, which core-api sets when it finds
  # the file under this name.
  local share_password="$SIXDAINAS_DATA_DIR/samba/credentials.json"
  if [[ -f "$state/samba/credentials.json" ]]; then mv -f -- "$share_password" "$share_password.restored"; fi
  # On a new NAS the apps have a compose file now but no containers. At its
  # next start app-management installs the ones named here (#199).
  if [[ -d "$state/apps" ]]; then
    find "$state/apps" -mindepth 2 -maxdepth 2 -name docker-compose.yml -printf '%h\n' \
      | sed 's#.*/##' > "$SIXDAINAS_APPS_DIR/.restored"
  fi

  # Restore logs (non-destructive append — skip if target exists to avoid overwrite)
  local log_backup="$staging/var/log/6dainas-os"
  [[ -d "$log_backup" ]] || log_backup="$staging/var/log/casaos"
  if [[ -d "$log_backup" ]]; then
    mkdir -p "$LOGDIR"
    for f in "$log_backup"/*; do
      [[ -e "$f" ]] || continue
      local dest="$LOGDIR/$(basename "$f").restored"
      cp -a "$f" "$dest"
    done
    ok "Logs restored to $LOGDIR (with .restored suffix to avoid overwrite)"
  fi

  if (( ${#STOPPED[@]} )); then
    start_services
  else
    warn "No running services were found; start or restart them to use the restored state"
  fi
  ok "Restore complete from: $archive"
}

case "${1:-backup}" in
  backup)  cmd_backup ;;
  scheduled)
    if [[ "$(setting ENABLED)" == false ]]; then
      info "Scheduled backups are turned off."
    else
      cmd_backup
    fi ;;
  restore) shift; cmd_restore "$@" ;;
  *)
    error "Unknown command: $1"
    echo "Usage: $0 [backup|scheduled|restore [--yes] <file>]" >&2
    exit 1
    ;;
esac
