#!/usr/bin/env bash
# 6DAiNAS-OS Update Recovery Check
# Deployed to: /usr/local/bin/6dainas-update-recover.sh
# Called by:   6dainas-recovery.service (runs at boot, Before= all 6dainas services)
#
# Purpose:
#   Detects artifacts from interrupted OTA updates (power failure, SIGKILL during
#   install) and heals the system before services start.
#
# Recovery logic:
#   1. Any 6dainas-*.new file in /usr/bin means the atomic rename (mv -f .new dest)
#      was not reached. The OLD binary is still at /usr/bin/6dainas-foo. Safe: just
#      remove the .new file and the old binary is used.
#
#   2. If a binary is MISSING from /usr/bin but exists in the backup dir, the rename
#      completed (new binary is live) but a subsequent binary's .new file exists.
#      The new binary should be fine — only log a warning.
#
#   3. State file at /var/lib/6dainas/update.state holds the last known state.
#      Any state other than success/failed/rollback/recovered/none means the
#      update script was interrupted mid-run.

set -euo pipefail

BACKUP_DIR="/var/lib/6dainas/update-backup"
BIN_DIR="/usr/bin"
STATE_FILE="/var/lib/6dainas/update.state"
LOG_TAG="6dainas-recovery"
BINARIES="6dainas-main 6dainas-user-service 6dainas-app-management 6dainas-gateway 6dainas-message-bus"

log()  { echo "[$LOG_TAG] $*"; logger -t "$LOG_TAG" "$*" 2>/dev/null || true; }
warn() { echo "[$LOG_TAG] WARN: $*" >&2; logger -p user.warning -t "$LOG_TAG" "WARN: $*" 2>/dev/null || true; }

read_state() {
    awk '{print $1}' "$STATE_FILE" 2>/dev/null || echo "none"
}

write_state() {
    printf '%s boot-recovery %d\n' "$1" "$(date +%s)" > "$STATE_FILE" || true
}

# ── Check for partial .new binaries ────────────────────────────────────────────
new_files=()
while IFS= read -r -d '' f; do
    new_files+=("$f")
done < <(find "$BIN_DIR" -name "6dainas-*.new" -print0 2>/dev/null)

if [ "${#new_files[@]}" -gt 0 ]; then
    warn "Found ${#new_files[@]} partial binary file(s) from interrupted install:"
    for f in "${new_files[@]}"; do
        warn "  Removing: $f"
        rm -f "$f" || true
    done
    log "Partial .new binaries removed. Live binaries in $BIN_DIR are unaffected."
    RECOVERED=true
else
    log "No partial .new binaries found."
    RECOVERED=false
fi

# ── Check state file ────────────────────────────────────────────────────────────
state=$(read_state)
log "Previous update state: $state"

case "$state" in
    success|failed|rollback|recovered|none)
        log "State is terminal — no recovery action needed."
        ;;
    *)
        warn "Non-terminal state '$state' detected — update was interrupted."

        # Check for missing binaries and restore from backup if available
        missing=0
        restored=0
        for bin in $BINARIES; do
            if [ ! -f "$BIN_DIR/$bin" ]; then
                missing=$((missing + 1))
                if [ -f "$BACKUP_DIR/$bin" ]; then
                    cp -f "$BACKUP_DIR/$bin" "$BIN_DIR/$bin"
                    chmod +x "$BIN_DIR/$bin"
                    log "Restored missing binary from backup: $bin"
                    restored=$((restored + 1))
                else
                    warn "Binary $bin is MISSING and no backup available — manual recovery required."
                fi
            fi
        done

        if [ "$missing" -gt 0 ]; then
            log "Recovery: $missing missing binaries found, $restored restored from backup."
        else
            log "All expected binaries present — interrupted install was benign."
        fi

        write_state "recovered"
        RECOVERED=true
        ;;
esac

# ── Final report ────────────────────────────────────────────────────────────────
if [ "$RECOVERED" = "true" ]; then
    log "Boot recovery complete. System is ready."
else
    log "No recovery needed. System is clean."
fi

exit 0
