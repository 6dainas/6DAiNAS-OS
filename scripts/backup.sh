#!/usr/bin/env bash
# backup.sh — 6DAiNAS-OS state backup and restore
# Usage:
#   backup.sh              Create a timestamped backup
#   backup.sh restore <file>  Restore from a backup archive
#
# Run it as root. A backup is taken while the services run: databases are
# copied with SQLite's online backup, through sqlite3 or python3, whichever
# is installed. With neither, the services stop for the copy. A restore stops
# the running services and starts them again (#45).
#
# In the archive: configs, databases, apps (their compose files), user roles
# and files, logs. Not in it: AppData (what the apps store) and /DATA.

set -euo pipefail

# Archives hold password hashes and app secrets: nobody else may read them,
# or the staging directories.
umask 077

# shellcheck disable=SC1091
. "$(dirname "${BASH_SOURCE[0]}")/lib/paths.sh"

BACKUP_DIR="${SIXDAINAS_BACKUP_DIR:-/var/lib/6dainas-os/backups}"
KEEP_COUNT=5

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
error() { printf "${RED}[ERROR]${RESET} %s\n" "$*" >&2; }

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

cmd_backup() {
  mkdir -p "$BACKUP_DIR"
  # Archives of earlier versions were readable by every local user.
  chmod 0700 "$BACKUP_DIR"
  find "$BACKUP_DIR" -maxdepth 1 -type f -name '6dainas-os-backup-*.tar.gz' -exec chmod 0600 {} +

  local ts; ts=$(date '+%Y%m%d_%H%M%S')
  local staging; staging=$(mktemp -d /tmp/6dainas-os-backup-XXXXXX)
  WORK_DIR="$staging"
  local archive="$BACKUP_DIR/6dainas-os-backup-${ts}.tar.gz"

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
    error "Could not write $archive"
    return 1
  fi
  mv -- "$archive.partial" "$archive"
  local size; size=$(du -sh "$archive" | cut -f1)
  ok "Backup created: $archive ($size)"

  # --- rotate: keep last KEEP_COUNT backups ---
  local count
  count=$(find "$BACKUP_DIR" -name '6dainas-os-backup-*.tar.gz' | wc -l)
  if (( count > KEEP_COUNT )); then
    info "Rotating old backups (keeping last $KEEP_COUNT)..."
    find "$BACKUP_DIR" -name '6dainas-os-backup-*.tar.gz' \
      | sort \
      | head -n "$(( count - KEEP_COUNT ))" \
      | while read -r old; do
          rm -f "$old"
          info "Removed old backup: $old"
        done
  fi

  echo "$archive"
}

cmd_restore() {
  local archive="$1"

  if [[ -z "$archive" ]]; then
    error "Usage: $0 restore <backup-file>"
    exit 1
  fi

  if [[ ! -f "$archive" ]]; then
    error "Backup file not found: $archive"
    exit 1
  fi

  warn "This will overwrite live config and database files."
  printf "Restore from %s? [y/N] " "$archive"
  read -r confirm
  if [[ ! "$confirm" =~ ^[Yy]$ ]]; then
    info "Restore cancelled."
    exit 0
  fi

  local staging; staging=$(mktemp -d /tmp/6dainas-os-restore-XXXXXX)
  WORK_DIR="$staging"

  # Everything that can be wrong with the archive shows before anything stops.
  info "Extracting $archive..."
  tar -xpzf "$archive" -C "$staging"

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
  restore) cmd_restore "${2:-}" ;;
  *)
    error "Unknown command: $1"
    echo "Usage: $0 [backup|restore <file>]" >&2
    exit 1
    ;;
esac
