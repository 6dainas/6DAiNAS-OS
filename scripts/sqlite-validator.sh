#!/usr/bin/env bash
# sqlite-validator.sh — 6DAiNAS-OS SQLite Survivability Validator
#
# Checks every known 6DAiNAS-OS SQLite database for:
#   1. File existence and non-zero size
#   2. Valid SQLite magic header (not truncated/corrupt)
#   3. integrity_check returns "ok"
#   4. WAL journal mode is active
#   5. File is not locked by a zombie process (SQLITE_BUSY check)
#   6. Database file size has not grown beyond 500 MB (runaway write)
#
# Exit: 0=ok, 1=critical, 2=warning

set -euo pipefail

readonly DATA_DIR="/var/lib/6dainas"
readonly MAX_DB_SIZE_MB=500

# Known database files — extend this list when new services add DBs
KNOWN_DBS=(
  "$DATA_DIR/db/user.db"
  "$DATA_DIR/db/casaOS.db"
  "$DATA_DIR/db/message-bus.db"
  "$DATA_DIR/db/message-bus-events.db"
  "$DATA_DIR/db/message-bus-offsets.db"
  "$DATA_DIR/job-engine.db"
)

JSON_OUTPUT=false
[[ "${1:-}" == "--json" ]] && JSON_OUTPUT=true

CRITICAL=0
WARN=0
declare -a FAILURES=()
declare -a WARNINGS=()

fail() { CRITICAL=$((CRITICAL+1)); FAILURES+=("$1"); }
warn() { WARN=$((WARN+1));     WARNINGS+=("$1"); }

check_db() {
  local db_path="$1"
  local db_name
  db_name="$(basename "$db_path")"

  # Skip if file does not exist (service may not have started yet)
  if [[ ! -f "$db_path" ]]; then
    warn "$db_name: not found at $db_path (service may not have initialised)"
    return
  fi

  # ── Size checks ─────────────────────────────────────────────────────────────
  local size_bytes
  size_bytes="$(stat -c%s "$db_path" 2>/dev/null || echo 0)"
  if [[ "$size_bytes" -eq 0 ]]; then
    fail "$db_name: file is empty — possible corruption or truncation"
    return
  fi

  local size_mb=$(( size_bytes / 1024 / 1024 ))
  if [[ $size_mb -ge $MAX_DB_SIZE_MB ]]; then
    warn "$db_name: database is ${size_mb} MB — check for runaway write loop"
  fi

  # ── SQLite magic header ───────────────────────────────────────────────────
  # First 16 bytes of a valid SQLite3 file are "SQLite format 3\000"
  local magic
  magic="$(head -c 16 "$db_path" 2>/dev/null | tr -dc '[:print:]' | head -c 15)"
  if [[ "$magic" != "SQLite format 3" ]]; then
    fail "$db_name: invalid SQLite header — file is corrupt or not a SQLite database"
    return
  fi

  # ── sqlite3 checks (only if tool available) ───────────────────────────────
  if ! command -v sqlite3 >/dev/null 2>&1; then
    warn "$db_name: sqlite3 CLI not installed — skipping integrity_check"
    return
  fi

  # integrity_check
  local integrity
  integrity="$(timeout 30 sqlite3 "$db_path" "PRAGMA integrity_check;" 2>&1 | head -1 || echo "error")"
  if [[ "$integrity" != "ok" ]]; then
    fail "$db_name: integrity_check failed: $integrity"
    return
  fi

  # WAL mode check
  local journal_mode
  journal_mode="$(sqlite3 "$db_path" "PRAGMA journal_mode;" 2>/dev/null || echo "unknown")"
  if [[ "$journal_mode" != "wal" ]]; then
    warn "$db_name: journal_mode is '$journal_mode' (expected 'wal') — run hardening migration"
  fi

  # Quick lock check: if SQLITE_BUSY, another process holds a write lock
  if ! timeout 5 sqlite3 "$db_path" "SELECT count(*) FROM sqlite_master;" >/dev/null 2>&1; then
    warn "$db_name: database appears locked or busy (SQLITE_BUSY) — check for hung process"
  fi
}

# ── Run checks for all known databases ───────────────────────────────────────
for db in "${KNOWN_DBS[@]}"; do
  check_db "$db"
done

# Also scan for any unexpected .db files that appeared (leftover/orphaned)
while IFS= read -r -d '' extra_db; do
  known=false
  for k in "${KNOWN_DBS[@]}"; do
    [[ "$extra_db" == "$k" ]] && known=true && break
  done
  if ! $known; then
    warn "Unexpected database found: $extra_db — verify it belongs to a known service"
  fi
done < <(find "$DATA_DIR" -maxdepth 2 -name '*.db' -print0 2>/dev/null)

# ── Output ─────────────────────────────────────────────────────────────────────
OVERALL="ok"
EXIT_CODE=0
[[ $WARN -gt 0 ]]     && OVERALL="warn"     && EXIT_CODE=2
[[ $CRITICAL -gt 0 ]] && OVERALL="critical" && EXIT_CODE=1

SUMMARY="sqlite ok"
[[ ${#FAILURES[@]} -gt 0 ]] && SUMMARY="${FAILURES[0]}"
[[ ${#WARNINGS[@]} -gt 0 && ${#FAILURES[@]} -eq 0 ]] && SUMMARY="${WARNINGS[0]}"

if $JSON_OUTPUT; then
  printf '{"check":"sqlite","status":"%s","critical":%d,"warnings":%d,"summary":"%s"}\n' \
    "$OVERALL" "$CRITICAL" "$WARN" "${SUMMARY//\"/\'}"
else
  if [[ $EXIT_CODE -eq 0 ]]; then
    echo "✔ SQLite: all databases healthy"
  else
    [[ ${#FAILURES[@]} -gt 0 ]] && printf '✗ CRITICAL: %s\n' "${FAILURES[@]}"
    [[ ${#WARNINGS[@]} -gt 0 ]] && printf '⚠ WARNING:  %s\n' "${WARNINGS[@]}"
  fi
fi

exit "$EXIT_CODE"
