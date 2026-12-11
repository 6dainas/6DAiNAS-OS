#!/usr/bin/env bash
# backup.sh — 6DAiNAS-OS state backup and restore
# Usage:
#   backup.sh              Create a timestamped backup
#   backup.sh restore <file>  Restore from a backup archive

set -euo pipefail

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

cmd_backup() {
  mkdir -p "$BACKUP_DIR"

  local ts; ts=$(date '+%Y%m%d_%H%M%S')
  local staging; staging=$(mktemp -d /tmp/6dainas-os-backup-XXXXXX)
  local archive="$BACKUP_DIR/6dainas-os-backup-${ts}.tar.gz"

  # shellcheck disable=SC2064
  trap "rm -rf '${staging}'" RETURN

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
      # Databases run in WAL mode (#53). Only the .db file is copied: copying
      # its -wal separately is not atomic and can pair the .db with frames
      # from a later WAL generation, which corrupts the restored database.
      # Commits not yet checkpointed into the .db are not in this backup.
      cp -a "$db" "$staging/var/lib/6dainas-os/db/"
    done
    local name
    for name in user.db message-bus.db; do
      # Where both exist, the service's own directory is the live one.
      if [[ -f "$(db_home "$name")/$name" ]]; then
        cp -a "$(db_home "$name")/$name" "$staging/var/lib/6dainas-os/db/"
      fi
    done
    local db_count; db_count=$(find "$staging/var/lib/6dainas-os/db" -name '*.db' 2>/dev/null | wc -l)
    info "Databases: $db_count durable .db files (ephemeral security.db excluded)"
  else
    warn "DB dir $DBDIR not found — skipping"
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
  tar -czf "$archive" -C "$staging" .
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
  # shellcheck disable=SC2064
  trap "rm -rf '${staging}'" RETURN

  info "Extracting $archive..."
  tar -xzf "$archive" -C "$staging"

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
	done
    ok "Databases restored to $DBDIR"
  fi

  # Restore logs (non-destructive append — skip if target exists to avoid overwrite)
  local log_backup="$staging/var/log/6dainas-os"
  [[ -d "$log_backup" ]] || log_backup="$staging/var/log/casaos"
  if [[ -d "$log_backup" ]]; then
    mkdir -p "$LOGDIR"
    for f in "$log_backup"/*; do
      local dest="$LOGDIR/$(basename "$f").restored"
      cp -a "$f" "$dest"
    done
    ok "Logs restored to $LOGDIR (with .restored suffix to avoid overwrite)"
  fi

  ok "Restore complete from: $archive"
  warn "Restart services for changes to take effect: ./scripts/service-manager.sh restart"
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
