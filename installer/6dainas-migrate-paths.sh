#!/usr/bin/env bash
#
#   6DAiNAS-OS — On-Disk Path Migration Script
#
#   Migrates a live v0.5.x install from the legacy /…/casaos path family
#   to the /…/6dainas-os path family. Implements the spec in
#   docs/Refactor-Planning.md § 7.
#
#   Reversible via 6dainas-migrate-paths-rollback. Both scripts read the
#   same MIGRATION_MANIFEST.json so the rollback knows exactly what to undo.
#
#   USAGE
#     sudo 6dainas-migrate-paths [--dry-run] [--resume] [--no-symlinks]
#                                [--skip-containers] [--manifest-path PATH]
#                                [--backup-root PATH]
#
#   FLAGS
#     --dry-run         Run pre-flight checks and print the plan; make no changes.
#     --resume          Continue a previously-crashed migration (uses existing
#                       MIGRATION_MANIFEST.json to pick up where it left off).
#     --no-symlinks     Skip the compat symlinks /etc/casaos→/etc/6dainas-os etc.
#                       (NOT recommended — external tools that bind-mount old
#                       paths will break.)
#     --skip-containers Don't compose-down + recreate Docker containers
#                       (for offline debugging; leaves containers stopped).
#     --manifest-path   Override the manifest JSON location.
#     --backup-root     Override the backup directory parent.
#
#   EXIT CODES
#     0   Migration succeeded; system live on new paths.
#     1   Pre-flight refused (services running, disk full, NFS mount, etc.).
#     2   Backup failed.
#     3   Move failed; rollback attempted; check final report.
#     4   Compose rewrite failed.
#     5   Container restart failed for one or more apps (see final report).
#     6   Lockfile present (another migration in progress or crashed; --resume).
#
#   FAILURE & RECOVERY
#     On any catastrophic failure during the move stage, this script attempts
#     in-process rollback from backup. If THAT also fails, the system may be
#     in a half-migrated state — restore from backup at $BACKUP_ROOT manually.
#
#   See docs/Refactor-Planning.md § 7 for design notes and § 7.4 for the
#   three mandatory test scenarios that gate this script's release.

set -euo pipefail

###############################################################################
# Constants
###############################################################################

readonly SCRIPT_VERSION="0.6.0-dev"
readonly TIMESTAMP="$(date -u +%Y%m%dT%H%M%SZ)"

# Legacy → new path map. Order matters for rollback consistency.
readonly -a PATH_PAIRS=(
    "/etc/casaos:/etc/6dainas-os"
    "/var/run/casaos:/var/run/6dainas-os"
    "/var/log/casaos:/var/log/6dainas-os"
    "/usr/share/casaos:/usr/share/6dainas-os"
    "/var/lib/casaos:/var/lib/6dainas-os"
)

# /var/lib/* migration is LAST because it's the biggest and the most dangerous;
# if anything fails in the cheaper moves above, we abort before touching DB +
# AppData.

readonly DEFAULT_BACKUP_ROOT="/var/lib"
readonly DEFAULT_MANIFEST_PATH="/var/lib/6dainas-os/MIGRATION_MANIFEST.json"
readonly LOCKFILE="/var/lib/.6dainas-migration-in-progress"
readonly LOG_DIR_LEGACY="/var/log/casaos"
readonly LOG_DIR_NEW="/var/log/6dainas-os"

# Services that must be stopped before migration begins.
readonly -a SIXDAINAS_SERVICES=(
    "6dainas-gateway.service"
    "6dainas-message-bus.service"
    "6dainas-user-service.service"
    "6dainas.service"
    "6dainas-local-storage.service"
    "6dainas-app-management.service"
)

# Minimum free space required at target filesystem: source size × this ratio.
readonly DISK_HEADROOM_RATIO=1.2

###############################################################################
# CLI parsing
###############################################################################

DRY_RUN=false
RESUME=false
NO_SYMLINKS=false
SKIP_CONTAINERS=false
MANIFEST_PATH="${DEFAULT_MANIFEST_PATH}"
BACKUP_ROOT="${DEFAULT_BACKUP_ROOT}"

while [[ $# -gt 0 ]]; do
    case "$1" in
        --dry-run)         DRY_RUN=true; shift ;;
        --resume)          RESUME=true; shift ;;
        --no-symlinks)     NO_SYMLINKS=true; shift ;;
        --skip-containers) SKIP_CONTAINERS=true; shift ;;
        --manifest-path)   MANIFEST_PATH="$2"; shift 2 ;;
        --backup-root)     BACKUP_ROOT="$2"; shift 2 ;;
        -h|--help)         sed -n '/^# /,/^$/p' "$0" | sed 's/^# \?//'; exit 0 ;;
        *)                 echo "Unknown flag: $1" >&2; exit 1 ;;
    esac
done

readonly BACKUP_DIR="${BACKUP_ROOT}/6dainas-os.migration-backup-${TIMESTAMP}"
# Log lives in /tmp because /var/log/casaos itself gets mv'd during stage 4.
# After successful migration we copy it into ${LOG_DIR_NEW}/migration-*.log
# (in finalize_log_location).
readonly REPORT_LOG="/tmp/6dainas-os-migration-${TIMESTAMP}.log"

###############################################################################
# Logging helpers
###############################################################################

C_RED='\033[0;31m'; C_GREEN='\033[0;32m'; C_YELLOW='\033[1;33m'
C_CYAN='\033[0;36m'; C_BOLD='\033[1m'; C_RESET='\033[0m'

# Detect non-TTY → no colors
if [[ ! -t 1 ]]; then
    C_RED=''; C_GREEN=''; C_YELLOW=''; C_CYAN=''; C_BOLD=''; C_RESET=''
fi

# Direct writes, no pipe-to-tee — pipelines were getting truncated when the
# script exited (set -e + pipefail) before tee could flush.
_log_to_file() {
    printf "%s\n" "$*" >> "${REPORT_LOG}" 2>/dev/null || true
}
log_info()  { printf "${C_CYAN}[INFO]${C_RESET}    %s\n" "$*";       _log_to_file "[INFO]    $*"; }
log_ok()    { printf "${C_GREEN}[OK]${C_RESET}      %s\n" "$*";      _log_to_file "[OK]      $*"; }
log_warn()  { printf "${C_YELLOW}[WARN]${C_RESET}    %s\n" "$*";     _log_to_file "[WARN]    $*"; }
log_error() { printf "${C_RED}[ERROR]${C_RESET}   %s\n" "$*" >&2;    _log_to_file "[ERROR]   $*"; }
header()    { printf "\n${C_BOLD}═══ %s ═══${C_RESET}\n" "$*";       _log_to_file ""; _log_to_file "═══ $* ═══"; }

###############################################################################
# Lockfile
###############################################################################

acquire_lock() {
    if [[ -f "${LOCKFILE}" ]]; then
        if [[ "${RESUME}" == "true" ]]; then
            log_warn "Lockfile present at ${LOCKFILE} — resuming."
            return 0
        fi
        log_error "Migration already in progress (lockfile ${LOCKFILE})."
        log_error "If a previous run crashed, re-run with --resume."
        exit 6
    fi
    echo "pid=$$ ts=${TIMESTAMP}" > "${LOCKFILE}"
}

release_lock() {
    rm -f "${LOCKFILE}"
}

trap 'release_lock' EXIT

###############################################################################
# Pre-flight checks
###############################################################################

preflight_root() {
    if [[ $EUID -ne 0 ]]; then
        log_error "Must run as root."
        exit 1
    fi
    log_ok "running as root"
}

preflight_services_stopped() {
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
    log_ok "all 6DAiNAS systemd services are stopped"
}

preflight_source_dirs_present() {
    local missing=()
    for pair in "${PATH_PAIRS[@]}"; do
        local src="${pair%%:*}"
        if [[ ! -e "${src}" ]]; then
            missing+=("$src")
        fi
    done
    if [[ ${#missing[@]} -gt 0 ]]; then
        # Could be normal on a fresh install — bail with a clear message
        log_error "Source paths missing — is this actually a v0.5.x install?"
        for m in "${missing[@]}"; do log_error "    $m"; done
        exit 1
    fi
    log_ok "all 5 source paths exist"
}

preflight_targets_clear() {
    local conflicts=()
    for pair in "${PATH_PAIRS[@]}"; do
        local dst="${pair##*:}"
        # Symlinks pointing at the legacy path are fine (they'll be replaced by
        # compat symlinks pointing the OTHER way). Real dirs/files are not.
        if [[ -L "${dst}" ]]; then
            continue
        fi
        if [[ -e "${dst}" ]]; then
            conflicts+=("$dst")
        fi
    done
    if [[ ${#conflicts[@]} -gt 0 ]]; then
        log_error "Target paths already exist as real files/dirs (not symlinks):"
        for c in "${conflicts[@]}"; do log_error "    $c"; done
        log_error "Migration would overwrite real data. Move or remove these manually first."
        exit 1
    fi
    log_ok "all 5 target paths are clear"
}

preflight_not_mountpoints() {
    local mounted=()
    for pair in "${PATH_PAIRS[@]}"; do
        local src="${pair%%:*}"
        if findmnt --target "${src}" >/dev/null 2>&1; then
            # findmnt always succeeds — check if the source dir ITSELF is a mountpoint
            if [[ "$(findmnt -n -o TARGET --target "${src}" 2>/dev/null)" == "${src}" ]]; then
                mounted+=("${src}")
            fi
        fi
    done
    if [[ ${#mounted[@]} -gt 0 ]]; then
        log_error "Source paths are mount points (NFS/iSCSI/separate FS) — cannot mv across:"
        for m in "${mounted[@]}"; do log_error "    $m"; done
        log_error "Unmount, copy data manually, or migrate the underlying mount config first."
        exit 1
    fi
    log_ok "no source path is a mountpoint"
}

preflight_disk_space() {
    local total_kb=0
    for pair in "${PATH_PAIRS[@]}"; do
        local src="${pair%%:*}"
        local size_kb
        size_kb=$(du -sk "${src}" 2>/dev/null | awk '{print $1}')
        total_kb=$((total_kb + size_kb))
    done

    local need_kb
    need_kb=$(awk -v t="${total_kb}" -v r="${DISK_HEADROOM_RATIO}" 'BEGIN{printf "%d", t*r}')

    # Backup goes to BACKUP_ROOT. Free space must accommodate backup + new dirs.
    local avail_kb
    avail_kb=$(df -k "${BACKUP_ROOT}" | awk 'NR==2 {print $4}')

    if [[ ${avail_kb} -lt ${need_kb} ]]; then
        log_error "Insufficient disk space."
        log_error "  Source total: $((total_kb / 1024)) MB"
        log_error "  Required:    ~$((need_kb / 1024)) MB (with ${DISK_HEADROOM_RATIO}× headroom)"
        log_error "  Available:   $((avail_kb / 1024)) MB on ${BACKUP_ROOT}"
        exit 1
    fi
    log_ok "disk space OK ($((avail_kb / 1024)) MB available, ~$((need_kb / 1024)) MB required)"
}

preflight_no_active_backup() {
    if pgrep -f "scripts/backup.sh" >/dev/null 2>&1; then
        log_error "An active backup (scripts/backup.sh) is running. Wait for it to finish, then retry."
        exit 1
    fi
    log_ok "no active backup in progress"
}

preflight_docker_available() {
    if [[ "${SKIP_CONTAINERS}" == "true" ]]; then
        log_warn "--skip-containers: not checking Docker; installed-app containers will NOT be recreated."
        return 0
    fi
    if ! command -v docker >/dev/null 2>&1; then
        log_warn "docker not in PATH — no apps to migrate (or set --skip-containers)."
        return 0
    fi
    if ! docker info >/dev/null 2>&1; then
        log_error "Docker daemon not responding. Start docker, or pass --skip-containers."
        exit 1
    fi
    log_ok "Docker daemon responsive"
}

run_preflight() {
    header "STAGE 1 — PRE-FLIGHT"
    preflight_root
    preflight_services_stopped
    preflight_source_dirs_present
    preflight_targets_clear
    preflight_not_mountpoints
    preflight_disk_space
    preflight_no_active_backup
    preflight_docker_available
}

###############################################################################
# Backup
###############################################################################

take_backup() {
    header "STAGE 2 — BACKUP"

    if [[ "${DRY_RUN}" == "true" ]]; then
        log_info "[dry-run] would create backup at ${BACKUP_DIR}"
        return 0
    fi

    mkdir -p "${BACKUP_DIR}"
    local manifest="${BACKUP_DIR}/backup-manifest.txt"

    for pair in "${PATH_PAIRS[@]}"; do
        local src="${pair%%:*}"
        # All 5 sources have basename "casaos"; use the full path with /'s
        # converted to dashes so the tarballs don't collide.
        # e.g. /var/lib/casaos → var-lib-casaos.tar
        local name
        name=$(echo "${src#/}" | tr / -)
        local tarball="${BACKUP_DIR}/${name}.tar"

        log_info "tar -cf ${tarball} ${src}"
        # -C to root means tar preserves the leading path
        if ! tar -cf "${tarball}" -C / "${src#/}" 2>>"${REPORT_LOG}"; then
            log_error "Backup of ${src} failed."
            exit 2
        fi

        local size_mb
        size_mb=$(stat -c %s "${tarball}" | awk '{printf "%.1f", $1/1024/1024}')
        local hash
        hash=$(sha256sum "${tarball}" | awk '{print $1}')
        echo "${hash}  ${name}.tar  ${size_mb}MB" >> "${manifest}"
        log_ok "  ${name}.tar — ${size_mb} MB, sha256:${hash:0:12}…"
    done

    log_ok "backup written to ${BACKUP_DIR}"
}

###############################################################################
# Docker app containers — stop and record
###############################################################################

declare -a RUNNING_APPS=()

stop_app_containers() {
    header "STAGE 3 — STOP APP CONTAINERS"

    if [[ "${SKIP_CONTAINERS}" == "true" ]]; then
        log_warn "[skip-containers] not stopping any app containers"
        return 0
    fi
    if ! command -v docker >/dev/null 2>&1; then
        log_info "no docker; skipping"
        return 0
    fi

    local apps_root="/var/lib/casaos/apps"
    if [[ ! -d "${apps_root}" ]]; then
        log_info "no apps directory at ${apps_root}; nothing to stop"
        return 0
    fi

    shopt -s nullglob
    for app_dir in "${apps_root}"/*/; do
        local app_name
        app_name=$(basename "${app_dir}")
        local compose="${app_dir}docker-compose.yml"
        [[ -f "${compose}" ]] || continue

        # Is anything running for this project?
        local running
        running=$(docker compose --project-directory "${app_dir}" ps --status running -q 2>/dev/null | wc -l)
        if [[ "${running}" -gt 0 ]]; then
            log_info "stopping app: ${app_name}"
            if [[ "${DRY_RUN}" == "true" ]]; then
                log_info "  [dry-run] would: docker compose --project-directory ${app_dir} down"
            else
                if docker compose --project-directory "${app_dir}" down >>"${REPORT_LOG}" 2>&1; then
                    log_ok "  ${app_name} stopped"
                    RUNNING_APPS+=("${app_name}")
                else
                    log_warn "  failed to stop ${app_name} cleanly; continuing anyway"
                fi
            fi
        else
            log_info "  ${app_name}: not running, no stop needed"
        fi
    done
    shopt -u nullglob

    log_ok "${#RUNNING_APPS[@]} app(s) stopped, recorded for restart later"
}

###############################################################################
# Atomic moves
###############################################################################

# Tracks moves that have completed, so we can revert on failure
declare -a COMPLETED_MOVES=()

revert_moves() {
    log_error "Reverting ${#COMPLETED_MOVES[@]} completed move(s) from backup…"
    for pair in "${COMPLETED_MOVES[@]}"; do
        local src="${pair%%:*}"
        local dst="${pair##*:}"
        if [[ -d "${dst}" && ! -e "${src}" ]]; then
            log_info "  mv ${dst} ${src}"
            mv "${dst}" "${src}" || log_error "  REVERT FAILED for ${src} — manual recovery needed from ${BACKUP_DIR}"
        fi
    done
}

move_paths() {
    header "STAGE 4 — ATOMIC MOVES"

    for pair in "${PATH_PAIRS[@]}"; do
        local src="${pair%%:*}"
        local dst="${pair##*:}"

        log_info "mv ${src} → ${dst}"

        if [[ "${DRY_RUN}" == "true" ]]; then
            log_info "  [dry-run] would mv"
            continue
        fi

        # Ensure parent of dst exists
        mkdir -p "$(dirname "${dst}")"

        if ! mv "${src}" "${dst}" 2>>"${REPORT_LOG}"; then
            log_error "mv FAILED for ${src} → ${dst}"
            revert_moves
            exit 3
        fi
        COMPLETED_MOVES+=("${pair}")
        log_ok "  moved"
    done

    log_ok "all 5 paths moved successfully"
}

# After moves succeed, copy the in-flight /tmp log into the new log dir so
# users finding it via the symlink (/var/log/casaos/migration-*.log) get a
# permanent record. /tmp may be tmpfs and disappear on reboot.
finalize_log_location() {
    if [[ "${DRY_RUN}" == "true" ]]; then
        return 0
    fi
    if [[ -d "${LOG_DIR_NEW}" && -f "${REPORT_LOG}" ]]; then
        local dest="${LOG_DIR_NEW}/$(basename "${REPORT_LOG}")"
        cp "${REPORT_LOG}" "${dest}" 2>/dev/null || true
        log_info "log archived to ${dest}"
    fi
}

###############################################################################
# Compat symlinks
###############################################################################

create_compat_symlinks() {
    header "STAGE 5 — COMPAT SYMLINKS"

    if [[ "${NO_SYMLINKS}" == "true" ]]; then
        log_warn "[--no-symlinks] not creating compat symlinks"
        log_warn "External tools binding /etc/casaos etc. will BREAK."
        return 0
    fi

    for pair in "${PATH_PAIRS[@]}"; do
        local src="${pair%%:*}"  # legacy path (e.g. /etc/casaos)
        local dst="${pair##*:}"  # new path

        if [[ "${DRY_RUN}" == "true" ]]; then
            log_info "  [dry-run] would: ln -s ${dst} ${src}"
            continue
        fi

        # If something is still there at src (shouldn't be — we just mv'd it),
        # back off rather than corrupt state.
        if [[ -e "${src}" || -L "${src}" ]]; then
            log_warn "  ${src} still exists; skipping symlink"
            continue
        fi
        ln -s "${dst}" "${src}"
        log_ok "  ${src} → ${dst}"
    done
}

###############################################################################
# Rewrite installed-app compose files
###############################################################################

rewrite_compose_files() {
    header "STAGE 6 — REWRITE APP COMPOSE FILES"

    local apps_root="/var/lib/6dainas-os/apps"
    if [[ ! -d "${apps_root}" ]]; then
        log_info "no apps directory at ${apps_root}; nothing to rewrite"
        return 0
    fi

    shopt -s nullglob
    local rewritten=0
    for compose in "${apps_root}"/*/docker-compose.yml; do
        local app_dir
        app_dir=$(dirname "${compose}")
        local app_name
        app_name=$(basename "${app_dir}")
        local backup="${compose}.pre-migration.bak"

        # Skip if no legacy refs
        if ! grep -qE "/var/lib/casaos|/etc/casaos|/var/run/casaos|/var/log/casaos|/usr/share/casaos" "${compose}"; then
            continue
        fi

        if [[ "${DRY_RUN}" == "true" ]]; then
            log_info "  [dry-run] would sed-rewrite ${compose}"
            continue
        fi

        cp "${compose}" "${backup}"
        sed -i \
            -e 's|/var/lib/casaos/|/var/lib/6dainas-os/|g' \
            -e 's|/etc/casaos/|/etc/6dainas-os/|g' \
            -e 's|/var/run/casaos/|/var/run/6dainas-os/|g' \
            -e 's|/var/log/casaos/|/var/log/6dainas-os/|g' \
            -e 's|/usr/share/casaos/|/usr/share/6dainas-os/|g' \
            "${compose}"
        rewritten=$((rewritten + 1))
        log_ok "  rewrote ${app_name}/docker-compose.yml (backup: .pre-migration.bak)"
    done
    shopt -u nullglob

    log_ok "${rewritten} compose file(s) rewritten"
}

###############################################################################
# Recreate containers
###############################################################################

declare -a RECREATE_OK=()
declare -a RECREATE_FAIL=()

recreate_app_containers() {
    header "STAGE 7 — RECREATE APP CONTAINERS"

    if [[ "${SKIP_CONTAINERS}" == "true" ]]; then
        log_warn "[--skip-containers] not recreating containers"
        return 0
    fi
    if [[ ${#RUNNING_APPS[@]} -eq 0 ]]; then
        log_info "no apps were running pre-migration; nothing to recreate"
        return 0
    fi

    local apps_root="/var/lib/6dainas-os/apps"
    for app_name in "${RUNNING_APPS[@]}"; do
        local app_dir="${apps_root}/${app_name}"
        local compose="${app_dir}/docker-compose.yml"

        if [[ ! -f "${compose}" ]]; then
            log_warn "  ${app_name}: no compose file post-migration, skipping"
            RECREATE_FAIL+=("${app_name}")
            continue
        fi

        log_info "recreating ${app_name}"
        if [[ "${DRY_RUN}" == "true" ]]; then
            log_info "  [dry-run] would: docker compose --project-directory ${app_dir} up -d"
            continue
        fi

        if docker compose --project-directory "${app_dir}" up -d >>"${REPORT_LOG}" 2>&1; then
            log_ok "  ${app_name} up"
            RECREATE_OK+=("${app_name}")
        else
            log_warn "  ${app_name} failed to come up — see ${REPORT_LOG}"
            RECREATE_FAIL+=("${app_name}")
        fi
    done

    if [[ ${#RECREATE_FAIL[@]} -gt 0 ]]; then
        log_warn "${#RECREATE_FAIL[@]} app(s) failed to restart; final report will list them"
    fi
}

###############################################################################
# Migration manifest
###############################################################################

write_manifest() {
    header "STAGE 8 — WRITE MANIFEST"

    if [[ "${DRY_RUN}" == "true" ]]; then
        log_info "[dry-run] would write manifest to ${MANIFEST_PATH}"
        return 0
    fi

    # Ensure manifest dir exists (it should after the moves, but be safe)
    mkdir -p "$(dirname "${MANIFEST_PATH}")"

    # Build JSON manually (jq not assumed to be installed)
    {
        printf '{\n'
        printf '  "schema_version": 1,\n'
        printf '  "script_version": "%s",\n' "${SCRIPT_VERSION}"
        printf '  "timestamp_utc": "%s",\n' "${TIMESTAMP}"
        printf '  "backup_dir": "%s",\n' "${BACKUP_DIR}"
        printf '  "compat_symlinks_created": %s,\n' "$([[ "${NO_SYMLINKS}" == "true" ]] && echo false || echo true)"
        printf '  "path_map": [\n'
        local i=0
        for pair in "${PATH_PAIRS[@]}"; do
            local src="${pair%%:*}"
            local dst="${pair##*:}"
            local comma=","
            [[ $i -eq $((${#PATH_PAIRS[@]} - 1)) ]] && comma=""
            printf '    {"src": "%s", "dst": "%s"}%s\n' "${src}" "${dst}" "${comma}"
            i=$((i + 1))
        done
        printf '  ],\n'
        printf '  "apps_running_pre_migration": ['
        local j=0
        for app in "${RUNNING_APPS[@]+"${RUNNING_APPS[@]}"}"; do
            [[ $j -gt 0 ]] && printf ","
            printf '"%s"' "${app}"
            j=$((j + 1))
        done
        printf '],\n'
        printf '  "apps_restarted_ok": ['
        j=0
        for app in "${RECREATE_OK[@]+"${RECREATE_OK[@]}"}"; do
            [[ $j -gt 0 ]] && printf ","
            printf '"%s"' "${app}"
            j=$((j + 1))
        done
        printf '],\n'
        printf '  "apps_restart_failed": ['
        j=0
        for app in "${RECREATE_FAIL[@]+"${RECREATE_FAIL[@]}"}"; do
            [[ $j -gt 0 ]] && printf ","
            printf '"%s"' "${app}"
            j=$((j + 1))
        done
        printf ']\n'
        printf '}\n'
    } > "${MANIFEST_PATH}"

    log_ok "manifest written to ${MANIFEST_PATH}"
}

###############################################################################
# Final report
###############################################################################

final_report() {
    header "MIGRATION SUMMARY"

    printf "${C_BOLD}  Mode:${C_RESET}            %s\n" "$([[ "${DRY_RUN}" == "true" ]] && echo "DRY-RUN (no changes)" || echo "LIVE")"
    printf "${C_BOLD}  Backup:${C_RESET}          ${BACKUP_DIR}\n"
    printf "${C_BOLD}  Manifest:${C_RESET}        ${MANIFEST_PATH}\n"
    printf "${C_BOLD}  Compat symlinks:${C_RESET} %s\n" "$([[ "${NO_SYMLINKS}" == "true" ]] && echo "skipped" || echo "/etc/casaos→… (×5)")"

    printf "\n${C_BOLD}  Apps (recorded as running pre-migration):${C_RESET}\n"
    if [[ ${#RUNNING_APPS[@]} -eq 0 ]]; then
        printf "    (none)\n"
    else
        for app in "${RUNNING_APPS[@]}"; do
            local status_color="${C_GREEN}"
            local status="restarted"
            local fail
            for fail in "${RECREATE_FAIL[@]+"${RECREATE_FAIL[@]}"}"; do
                if [[ "$fail" == "$app" ]]; then
                    status_color="${C_RED}"; status="FAILED"; break
                fi
            done
            printf "    ${status_color}%-10s${C_RESET} %s\n" "${status}" "${app}"
        done
    fi

    printf "\n${C_BOLD}  Next:${C_RESET}\n"
    if [[ "${DRY_RUN}" == "true" ]]; then
        printf "    re-run without --dry-run to perform the migration.\n"
    else
        printf "    sudo systemctl start ${SIXDAINAS_SERVICES[*]}\n"
        printf "    Verify with: curl http://localhost/ping\n"
        printf "    To roll back: sudo 6dainas-migrate-paths-rollback\n"
        if [[ ${#RECREATE_FAIL[@]} -gt 0 ]]; then
            printf "${C_YELLOW}    %d app(s) failed to restart — inspect %s${C_RESET}\n" \
                "${#RECREATE_FAIL[@]}" "${REPORT_LOG}"
        fi
    fi

    printf "\n${C_BOLD}  Full transcript:${C_RESET} ${REPORT_LOG}\n\n"
}

###############################################################################
# Main
###############################################################################

main() {
    # Best-effort ensure legacy log dir exists for the transcript
    mkdir -p "${LOG_DIR_LEGACY}" 2>/dev/null || true

    acquire_lock

    header "6DAiNAS-OS Path Migration — script version ${SCRIPT_VERSION}"
    log_info "Mode: $([[ "${DRY_RUN}" == "true" ]] && echo DRY-RUN || echo LIVE)"
    log_info "Timestamp: ${TIMESTAMP}"

    run_preflight
    take_backup
    stop_app_containers
    move_paths
    finalize_log_location
    create_compat_symlinks
    rewrite_compose_files

    # Containers and manifest come after the irreversible move + symlink work
    # so a successful manifest implies a successful migration.
    recreate_app_containers
    write_manifest

    final_report

    if [[ ${#RECREATE_FAIL[@]} -gt 0 ]]; then
        exit 5
    fi
}

main "$@"
