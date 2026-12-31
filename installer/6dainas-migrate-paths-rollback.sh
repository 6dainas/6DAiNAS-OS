#!/usr/bin/env bash
#
#   6DAiNAS-OS — Path Migration Rollback
#
#   Reverses what 6dainas-migrate-paths did. Reads MIGRATION_MANIFEST.json
#   to know which paths to swap back, which apps were running, and where
#   the backup lives. Implements the spec in docs/Refactor-Planning.md § 7.3.
#
#   USAGE
#     sudo 6dainas-migrate-paths-rollback [--manifest-path PATH]
#                                         [--dry-run] [--from-backup]
#
#   FLAGS
#     --manifest-path PATH  Path to MIGRATION_MANIFEST.json
#                           (default: /var/lib/6dainas-os/MIGRATION_MANIFEST.json,
#                           with fallback to /var/lib/casaos/MIGRATION_MANIFEST.json
#                           if the new path was already rolled back)
#     --dry-run             Show what would happen; make no changes
#     --from-backup         Skip the live mv and restore everything from backup tars
#                           instead. Use if the live state is corrupt.
#
#   EXIT CODES
#     0   Rollback succeeded; system back on legacy /…/casaos paths.
#     1   Pre-flight refused (services running, manifest missing, etc.).
#     2   Restore from backup failed (catastrophic — manual recovery needed).
#     3   Move-back failed.
#     5   Container restart failed for one or more apps.
#     6   A migration or another rollback is running right now.
#
#   A migration that stopped part-way (its manifest says "in_progress") can be
#   rolled back too: paths it had not moved yet are left where they are.

set -euo pipefail

###############################################################################
# Constants
###############################################################################

readonly SCRIPT_VERSION="0.6.0-dev"
readonly TIMESTAMP="$(date -u +%Y%m%dT%H%M%SZ)"

readonly DEFAULT_MANIFEST_NEW="/var/lib/6dainas-os/MIGRATION_MANIFEST.json"
readonly DEFAULT_MANIFEST_LEGACY="/var/lib/casaos/MIGRATION_MANIFEST.json"
# Same marker and lock as 6dainas-migrate-paths.
readonly LOCKFILE="/var/lib/.6dainas-migration-in-progress"

readonly -a SIXDAINAS_SERVICES=(
    "6dainas-gateway.service"
    "6dainas-message-bus.service"
    "6dainas-user-service.service"
    "6dainas.service"
    "6dainas-local-storage.service"
    "6dainas-app-management.service"
)

###############################################################################
# CLI
###############################################################################

MANIFEST_PATH=""
DRY_RUN=false
FROM_BACKUP=false

while [[ $# -gt 0 ]]; do
    case "$1" in
        --manifest-path) MANIFEST_PATH="$2"; shift 2 ;;
        --dry-run)       DRY_RUN=true; shift ;;
        --from-backup)   FROM_BACKUP=true; shift ;;
        -h|--help)       sed -n '/^# /,/^$/p' "$0" | sed 's/^# \?//'; exit 0 ;;
        *)               echo "Unknown flag: $1" >&2; exit 1 ;;
    esac
done

# Auto-detect manifest if not specified
if [[ -z "${MANIFEST_PATH}" ]]; then
    if [[ -f "${DEFAULT_MANIFEST_NEW}" ]]; then
        MANIFEST_PATH="${DEFAULT_MANIFEST_NEW}"
    elif [[ -f "${DEFAULT_MANIFEST_LEGACY}" ]]; then
        MANIFEST_PATH="${DEFAULT_MANIFEST_LEGACY}"
    fi
fi

# Log lives in /var/log because /var/log/casaos symlink gets removed in
# remove_symlinks before move-back can recreate the directory.
readonly REPORT_LOG="/var/log/6dainas-os-migration-rollback-${TIMESTAMP}.log"

###############################################################################
# Logging
###############################################################################

C_RED='\033[0;31m'; C_GREEN='\033[0;32m'; C_YELLOW='\033[1;33m'
C_CYAN='\033[0;36m'; C_BOLD='\033[1m'; C_RESET='\033[0m'
if [[ ! -t 1 ]]; then C_RED=''; C_GREEN=''; C_YELLOW=''; C_CYAN=''; C_BOLD=''; C_RESET=''; fi

# Direct writes — same fix as migrate script (pipefail/tee truncation).
_log_to_file() {
    printf "%s\n" "$*" >> "${REPORT_LOG}" 2>/dev/null || true
}
log_info()  { printf "${C_CYAN}[INFO]${C_RESET}    %s\n" "$*";       _log_to_file "[INFO]    $*"; }
log_ok()    { printf "${C_GREEN}[OK]${C_RESET}      %s\n" "$*";      _log_to_file "[OK]      $*"; }
log_warn()  { printf "${C_YELLOW}[WARN]${C_RESET}    %s\n" "$*";     _log_to_file "[WARN]    $*"; }
log_error() { printf "${C_RED}[ERROR]${C_RESET}   %s\n" "$*" >&2;    _log_to_file "[ERROR]   $*"; }
header()    { printf "\n${C_BOLD}═══ %s ═══${C_RESET}\n" "$*";       _log_to_file ""; _log_to_file "═══ $* ═══"; }

###############################################################################
# Lock
###############################################################################

ROLLBACK_DONE=false
LOCK_HELD=false

acquire_lock() {
    mkdir -p "$(dirname "${LOCKFILE}")"
    exec 9>>"${LOCKFILE}"
    if ! flock -n 9; then
        log_error "A migration or another rollback is running right now (lock on ${LOCKFILE})."
        exit 6
    fi
    LOCK_HELD=true
}

# The marker of an unfinished migration is cleared only once the rollback has
# put everything back; a failed rollback leaves it for the next attempt.
release_lock() {
    [[ "${LOCK_HELD}" == "true" ]] || return 0
    if [[ ( "${ROLLBACK_DONE}" == "true" && "${DRY_RUN}" != "true" ) || ! -s "${LOCKFILE}" ]]; then
        rm -f "${LOCKFILE}"
    fi
}

trap 'release_lock' EXIT

###############################################################################
# Manifest parse (no jq dependency)
###############################################################################

BACKUP_DIR=""
declare -a SRC_PATHS=()
declare -a DST_PATHS=()
declare -a BACKUP_NAMES=()
declare -a RUNNING_APPS_PRE=()
COMPAT_SYMLINKS_CREATED=true
MANIFEST_STATUS=complete

parse_manifest() {
    if [[ -z "${MANIFEST_PATH}" || ! -f "${MANIFEST_PATH}" ]]; then
        log_error "No manifest found at ${DEFAULT_MANIFEST_NEW} or ${DEFAULT_MANIFEST_LEGACY}."
        log_error "Specify --manifest-path PATH if it lives elsewhere."
        exit 1
    fi
    log_info "reading manifest: ${MANIFEST_PATH}"

    # Use python if available for proper JSON parse; else fall back to grep/sed.
    if command -v python3 >/dev/null 2>&1; then
        local data
        data=$(python3 - "${MANIFEST_PATH}" <<'PY'
import json, sys
with open(sys.argv[1]) as f: m = json.load(f)
print('BACKUP_DIR=' + m['backup_dir'])
print('STATUS=' + m.get('status', 'complete'))
print('COMPAT_SYMLINKS=' + str(m.get('compat_symlinks_created', True)).lower())
for p in m['path_map']:
    # Manifests before schema 2 carry no tarball name; the migrate script
    # has always named them after the whole source path.
    backup = p.get('backup') or p['src'].lstrip('/').replace('/', '-') + '.tar'
    print('PAIR=' + p['src'] + ':' + p['dst'] + ':' + backup)
for a in m.get('apps_running_pre_migration', []):
    print('APP=' + a)
PY
)
        while IFS= read -r line; do
            case "$line" in
                BACKUP_DIR=*) BACKUP_DIR="${line#BACKUP_DIR=}" ;;
                COMPAT_SYMLINKS=*) [[ "${line#COMPAT_SYMLINKS=}" == "false" ]] && COMPAT_SYMLINKS_CREATED=false ;;
                STATUS=*) MANIFEST_STATUS="${line#STATUS=}" ;;
                PAIR=*)
                    local pair="${line#PAIR=}" rest
                    SRC_PATHS+=("${pair%%:*}")
                    rest="${pair#*:}"
                    DST_PATHS+=("${rest%%:*}")
                    BACKUP_NAMES+=("${rest#*:}")
                    ;;
                APP=*) RUNNING_APPS_PRE+=("${line#APP=}") ;;
            esac
        done <<< "$data"
    else
        log_error "python3 required for manifest parse; install or copy the script to a machine with it."
        exit 1
    fi

    if [[ ${#SRC_PATHS[@]} -ne 5 ]]; then
        log_error "Manifest path_map should have 5 entries, found ${#SRC_PATHS[@]}."
        exit 1
    fi
    log_ok "manifest parsed: ${#SRC_PATHS[@]} paths, ${#RUNNING_APPS_PRE[@]} apps to restart"
    if [[ "${MANIFEST_STATUS}" != "complete" ]]; then
        log_warn "  the migration stopped part-way; undoing what it did"
    fi
    log_ok "  backup at: ${BACKUP_DIR}"
}

###############################################################################
# Pre-flight
###############################################################################

run_preflight() {
    header "ROLLBACK PRE-FLIGHT"

    if [[ $EUID -ne 0 ]]; then
        log_error "Must run as root."
        exit 1
    fi
    log_ok "running as root"

    local active=()
    for unit in "${SIXDAINAS_SERVICES[@]}"; do
        if systemctl is-active "$unit" >/dev/null 2>&1; then
            active+=("$unit")
        fi
    done
    if [[ ${#active[@]} -gt 0 ]]; then
        log_error "These services are still active — stop them first:"
        for u in "${active[@]}"; do log_error "    $u"; done
        log_error "  sudo systemctl stop ${active[*]}"
        exit 1
    fi
    log_ok "all 6DAiNAS systemd services stopped"

    if [[ "${FROM_BACKUP}" == "true" && ! -d "${BACKUP_DIR}" ]]; then
        log_error "--from-backup requested but backup dir missing: ${BACKUP_DIR}"
        exit 1
    fi
}

###############################################################################
# Stop new-path containers
###############################################################################

stop_containers_new_path() {
    header "STOP CONTAINERS (new-path apps)"

    if ! command -v docker >/dev/null 2>&1; then
        log_info "no docker; skipping"
        return 0
    fi

    local apps_root="/var/lib/6dainas-os/apps"
    [[ -d "${apps_root}" ]] || { log_info "no apps dir at ${apps_root}"; return 0; }

    shopt -s nullglob
    for app_dir in "${apps_root}"/*/; do
        local app_name
        app_name=$(basename "${app_dir}")
        local compose="${app_dir}docker-compose.yml"
        [[ -f "${compose}" ]] || continue
        local running
        running=$(docker compose --project-directory "${app_dir}" ps --status running -q 2>/dev/null | wc -l)
        if [[ "${running}" -gt 0 ]]; then
            log_info "stopping ${app_name}"
            if [[ "${DRY_RUN}" == "true" ]]; then
                log_info "  [dry-run]"
            else
                docker compose --project-directory "${app_dir}" down >>"${REPORT_LOG}" 2>&1 || \
                    log_warn "  ${app_name} stop failed; continuing"
            fi
        fi
    done
    shopt -u nullglob
}

###############################################################################
# Remove compat symlinks
###############################################################################

remove_symlinks() {
    header "REMOVE COMPAT SYMLINKS"

    if [[ "${COMPAT_SYMLINKS_CREATED}" != "true" ]]; then
        log_info "manifest says symlinks were not created; skipping"
        return 0
    fi
    for src in "${SRC_PATHS[@]}"; do
        if [[ -L "${src}" ]]; then
            log_info "rm ${src}"
            if [[ "${DRY_RUN}" == "true" ]]; then
                log_info "  [dry-run]"
            else
                rm "${src}"
                log_ok "  removed"
            fi
        fi
    done
}

###############################################################################
# Move back (live state mv)
###############################################################################

move_back_live() {
    header "MOVE BACK — LIVE STATE"
    local i
    for ((i = ${#DST_PATHS[@]} - 1; i >= 0; i--)); do
        local src="${SRC_PATHS[$i]}"
        local dst="${DST_PATHS[$i]}"

        if [[ ! -d "${dst}" ]]; then
            log_warn "  ${dst} missing; skipping"
            continue
        fi
        if [[ -e "${src}" && ! -L "${src}" ]]; then
            log_error "  ${src} exists as a real entry; refusing to overwrite"
            log_error "  manually inspect, then re-run with --from-backup if needed"
            exit 3
        fi
        # Remove the symlink we just created in remove_symlinks (defensive in case
        # remove_symlinks was skipped)
        [[ -L "${src}" ]] && rm "${src}"

        log_info "mv ${dst} → ${src}"
        if [[ "${DRY_RUN}" == "true" ]]; then
            log_info "  [dry-run]"
        else
            if ! mv "${dst}" "${src}" 2>>"${REPORT_LOG}"; then
                log_error "mv back FAILED for ${dst} → ${src}"
                exit 3
            fi
            log_ok "  moved"
        fi
    done
}

###############################################################################
# Restore from backup tarballs (fallback path)
###############################################################################

# Check every tarball (present, and matching the checksum the migration
# recorded) before deleting anything.
verify_backup() {
    local i tarball expected actual sums="${BACKUP_DIR}/backup-manifest.txt"
    for ((i = 0; i < ${#SRC_PATHS[@]}; i++)); do
        tarball="${BACKUP_DIR}/${BACKUP_NAMES[$i]}"
        if [[ ! -f "${tarball}" ]]; then
            log_error "  missing tarball: ${tarball}"
            exit 2
        fi
        if [[ -f "${sums}" ]]; then
            expected=$(awk -v n="${BACKUP_NAMES[$i]}" '$2 == n {print $1; exit}' "${sums}")
            if [[ -n "${expected}" ]]; then
                actual=$(sha256sum "${tarball}" | awk '{print $1}')
                if [[ "${actual}" != "${expected}" ]]; then
                    log_error "  checksum mismatch: ${tarball}"
                    exit 2
                fi
            fi
        fi
        log_ok "  ${BACKUP_NAMES[$i]} present$( [[ -f "${sums}" ]] && echo ", checksum ok")"
    done
}

restore_from_backup() {
    header "RESTORE FROM BACKUP TARBALLS"

    if [[ ! -d "${BACKUP_DIR}" ]]; then
        log_error "Backup dir missing: ${BACKUP_DIR}"
        exit 2
    fi
    verify_backup

    local i
    for ((i = 0; i < ${#SRC_PATHS[@]}; i++)); do
        local src="${SRC_PATHS[$i]}"
        local dst="${DST_PATHS[$i]}"
        local tarball="${BACKUP_DIR}/${BACKUP_NAMES[$i]}"

        log_info "tar -xf ${tarball} → ${src}"
        if [[ "${DRY_RUN}" == "true" ]]; then
            log_info "  [dry-run] would replace ${src} and remove ${dst}"
            continue
        fi

        # Clear both the new path and whatever is at the legacy path.
        if [[ -L "${src}" ]]; then rm -f "${src}"; fi
        if [[ -L "${dst}" ]]; then rm -f "${dst}"; elif [[ -e "${dst}" ]]; then rm -rf "${dst}"; fi
        if [[ -e "${src}" ]]; then rm -rf "${src}"; fi

        # The tarballs hold paths relative to / (var/run/casaos/...). Extract
        # into the resolved parent instead of through it: /var/run is a
        # symlink to /run on most systems, and tar refuses or mishandles
        # leading symlinks that cross into another filesystem.
        local rel="${src#/}" slashes parent
        slashes="${rel//[^\/]/}"
        if ! parent=$(realpath -e "$(dirname "${src}")"); then
            log_error "  parent of ${src} is missing"
            exit 2
        fi
        if ! tar -xf "${tarball}" -C "${parent}" --strip-components="${#slashes}" 2>>"${REPORT_LOG}"; then
            log_error "  restore FAILED"
            exit 2
        fi
        log_ok "  restored"
    done
}

###############################################################################
# Rewrite compose files back to legacy paths
###############################################################################

rewrite_compose_back() {
    header "REWRITE COMPOSE FILES BACK"

    local apps_root="/var/lib/casaos/apps"
    [[ -d "${apps_root}" ]] || { log_info "no apps dir at ${apps_root}"; return 0; }

    shopt -s nullglob
    for compose in "${apps_root}"/*/docker-compose.yml; do
        local app_dir
        app_dir=$(dirname "${compose}")
        local app_name
        app_name=$(basename "${app_dir}")
        local backup="${compose}.pre-migration.bak"

        if [[ -f "${backup}" ]]; then
            log_info "restoring ${app_name}/docker-compose.yml from .pre-migration.bak"
            if [[ "${DRY_RUN}" == "true" ]]; then
                log_info "  [dry-run]"
            else
                cp "${backup}" "${compose}"
                rm "${backup}"
                log_ok "  restored"
            fi
        elif grep -qE "/var/lib/6dainas-os|/etc/6dainas-os" "${compose}"; then
            # No backup, but file references new paths — sed-revert
            log_info "sed-reverting ${app_name}/docker-compose.yml"
            if [[ "${DRY_RUN}" == "true" ]]; then
                log_info "  [dry-run]"
            else
                sed -i \
                    -e 's|/var/lib/6dainas-os/|/var/lib/casaos/|g' \
                    -e 's|/etc/6dainas-os/|/etc/casaos/|g' \
                    -e 's|/var/run/6dainas-os/|/var/run/casaos/|g' \
                    -e 's|/var/log/6dainas-os/|/var/log/casaos/|g' \
                    -e 's|/usr/share/6dainas-os/|/usr/share/casaos/|g' \
                    "${compose}"
                log_ok "  reverted"
            fi
        fi
    done
    shopt -u nullglob
}

###############################################################################
# Restart legacy-path containers
###############################################################################

declare -a ROLLBACK_OK=()
declare -a ROLLBACK_FAIL=()

restart_legacy_containers() {
    header "RESTART CONTAINERS (legacy-path)"

    if [[ ${#RUNNING_APPS_PRE[@]} -eq 0 ]]; then
        log_info "no apps were running pre-migration; nothing to restart"
        return 0
    fi
    if ! command -v docker >/dev/null 2>&1; then
        log_info "no docker; skipping"
        return 0
    fi

    local apps_root="/var/lib/casaos/apps"
    for app_name in "${RUNNING_APPS_PRE[@]}"; do
        local app_dir="${apps_root}/${app_name}"
        local compose="${app_dir}/docker-compose.yml"

        if [[ ! -f "${compose}" ]]; then
            log_warn "  ${app_name}: no compose file post-rollback, skipping"
            ROLLBACK_FAIL+=("${app_name}")
            continue
        fi

        log_info "starting ${app_name}"
        if [[ "${DRY_RUN}" == "true" ]]; then
            log_info "  [dry-run]"
            continue
        fi

        if docker compose --project-directory "${app_dir}" up -d >>"${REPORT_LOG}" 2>&1; then
            log_ok "  ${app_name} up"
            ROLLBACK_OK+=("${app_name}")
        else
            log_warn "  ${app_name} failed"
            ROLLBACK_FAIL+=("${app_name}")
        fi
    done
}

###############################################################################
# Clean up manifest at NEW location (it's about to be obsolete)
###############################################################################

cleanup_manifest() {
    if [[ "${DRY_RUN}" == "true" ]]; then
        return 0
    fi
    # After mv-back, MANIFEST_PATH at /var/lib/6dainas-os/... is now at
    # /var/lib/casaos/... — translate the path and delete from both
    # possible locations.
    local m
    for m in "${MANIFEST_PATH}" "${MANIFEST_PATH/6dainas-os/casaos}"; do
        if [[ -f "${m}" ]]; then
            rm -f "${m}" 2>/dev/null && log_info "manifest removed: ${m}" || true
        fi
    done
}

###############################################################################
# Final report
###############################################################################

final_report() {
    header "ROLLBACK SUMMARY"

    printf "${C_BOLD}  Mode:${C_RESET}        %s\n" "$([[ "${DRY_RUN}" == "true" ]] && echo "DRY-RUN" || echo "LIVE")"
    printf "${C_BOLD}  Path:${C_RESET}        %s\n" "$([[ "${FROM_BACKUP}" == "true" ]] && echo "FROM BACKUP TARBALLS" || echo "LIVE STATE MV")"
    printf "${C_BOLD}  Backup:${C_RESET}      ${BACKUP_DIR}\n"

    if [[ ${#RUNNING_APPS_PRE[@]} -gt 0 ]]; then
        printf "\n${C_BOLD}  Apps:${C_RESET}\n"
        local app
        for app in "${RUNNING_APPS_PRE[@]}"; do
            local status_color="${C_GREEN}" status="restarted"
            local fail
            for fail in "${ROLLBACK_FAIL[@]+"${ROLLBACK_FAIL[@]}"}"; do
                if [[ "$fail" == "$app" ]]; then
                    status_color="${C_RED}"; status="FAILED"; break
                fi
            done
            printf "    ${status_color}%-10s${C_RESET} %s\n" "${status}" "${app}"
        done
    fi

    printf "\n${C_BOLD}  Next:${C_RESET}\n"
    if [[ "${DRY_RUN}" == "true" ]]; then
        printf "    re-run without --dry-run to perform the rollback.\n"
    else
        printf "    sudo systemctl start ${SIXDAINAS_SERVICES[*]}\n"
        printf "    Verify with: curl http://localhost/ping\n"
        printf "    Backup tarballs preserved at: ${BACKUP_DIR}\n"
    fi
    printf "\n${C_BOLD}  Full transcript:${C_RESET} ${REPORT_LOG}\n\n"
}

###############################################################################
# Main
###############################################################################

main() {
    # No mkdir of /var/log/casaos here: after a part-way migration an empty
    # legacy dir would block moving the real one back.
    acquire_lock

    header "6DAiNAS-OS Path Migration Rollback — v${SCRIPT_VERSION}"
    log_info "Mode: $([[ "${DRY_RUN}" == "true" ]] && echo DRY-RUN || echo LIVE) / $([[ "${FROM_BACKUP}" == "true" ]] && echo "from-backup" || echo "live-mv")"

    parse_manifest
    run_preflight
    stop_containers_new_path

    if [[ "${FROM_BACKUP}" == "true" ]]; then
        # Backup path: wipe new + restore from tarballs
        restore_from_backup
    else
        remove_symlinks
        move_back_live
    fi

    rewrite_compose_back
    restart_legacy_containers
    cleanup_manifest
    ROLLBACK_DONE=true

    final_report

    if [[ ${#ROLLBACK_FAIL[@]} -gt 0 ]]; then
        exit 5
    fi
}

main "$@"
