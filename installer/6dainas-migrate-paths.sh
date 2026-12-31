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
#     --resume          Continue a migration that stopped part-way (crash,
#                       power loss, kill). Reads the MIGRATION_MANIFEST.json the
#                       stopped run left behind, reuses its backup and its list
#                       of stopped apps, skips the paths already moved and runs
#                       the remaining stages. With no manifest it starts afresh.
#     --no-symlinks     Skip the compat symlinks /etc/casaos→/etc/6dainas-os etc.
#                       (NOT recommended — external tools that bind-mount old
#                       paths will break.)
#     --skip-containers Don't compose-down + recreate Docker containers
#                       (for offline debugging; leaves containers stopped).
#     --manifest-path   Override the manifest JSON location (must be outside
#                       the five migrated trees).
#     --backup-root     Override the backup directory parent.
#
#   EXIT CODES
#     0   Migration succeeded; system live on new paths.
#     1   Pre-flight refused (services running, disk full, NFS mount, etc.).
#     2   Backup failed.
#     3   Move failed; rollback attempted; check final report.
#     4   Compose rewrite failed.
#     5   Container restart failed for one or more apps (see final report).
#     6   Another migration or rollback is running, or an earlier run stopped
#         part-way (finish it with --resume, or undo it with the rollback).
#
#   CRASH SAFETY
#     The marker file /var/lib/.6dainas-migration-in-progress is held with
#     flock(1) while a run is active and is left behind when a run stops
#     part-way. The manifest is written after every stage (status
#     "in_progress", then "complete"): while /var/lib/casaos is still a real
#     directory it lives at /var/lib/casaos/MIGRATION_MANIFEST.json, so the
#     final move carries it to /var/lib/6dainas-os with the data. Either
#     --resume or 6dainas-migrate-paths-rollback can finish from any stage.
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
# Where the manifest lives until /var/lib/casaos itself has been moved.
readonly LEGACY_MANIFEST_PATH="/var/lib/casaos/MIGRATION_MANIFEST.json"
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
MANIFEST_PATH_SET=false
BACKUP_ROOT="${DEFAULT_BACKUP_ROOT}"

while [[ $# -gt 0 ]]; do
    case "$1" in
        --dry-run)         DRY_RUN=true; shift ;;
        --resume)          RESUME=true; shift ;;
        --no-symlinks)     NO_SYMLINKS=true; shift ;;
        --skip-containers) SKIP_CONTAINERS=true; shift ;;
        --manifest-path)   MANIFEST_PATH="$2"; MANIFEST_PATH_SET=true; shift 2 ;;
        --backup-root)     BACKUP_ROOT="$2"; shift 2 ;;
        -h|--help)         sed -n '/^# /,/^$/p' "$0" | sed 's/^# \?//'; exit 0 ;;
        *)                 echo "Unknown flag: $1" >&2; exit 1 ;;
    esac
done

# Not readonly: --resume reuses the backup of the run it continues.
BACKUP_DIR="${BACKUP_ROOT}/6dainas-os.migration-backup-${TIMESTAMP}"
# Log lives in /var/log because /var/log/casaos itself gets mv'd during stage
# 4, and not in /tmp, where another user could plant a link at its name (#37).
# After successful migration we copy it into ${LOG_DIR_NEW}/migration-*.log
# (in finalize_log_location).
readonly REPORT_LOG="/var/log/6dainas-os-migration-${TIMESTAMP}.log"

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
# Lock and in-progress marker
###############################################################################

# The marker is held with flock while this run is active, so a second run
# refuses (exit 6) and never deletes the first run's marker. It is removed on
# exit only when the five paths are in a consistent state; when a run stops
# part-way it stays, and the next run must --resume or roll back.
MARKER_OWNED=false
LOCK_HELD=false
# true from the moment app containers are stopped until the migration is
# complete (or fully reverted): an exit in between leaves the marker behind.
MIGRATION_DIRTY=false

acquire_lock() {
    mkdir -p "$(dirname "${LOCKFILE}")"
    # Open without truncating: the content of a crashed run's marker is the
    # evidence that it crashed.
    exec 9>>"${LOCKFILE}"
    if ! flock -n 9; then
        log_error "Another migration or rollback is already in progress (lock on ${LOCKFILE})."
        exit 6
    fi
    LOCK_HELD=true
    if [[ -s "${LOCKFILE}" && "${RESUME}" != "true" ]]; then
        log_error "A previous migration is already in progress or crashed ($(head -c 200 "${LOCKFILE}"))."
        log_error "Finish it with --resume, or undo it with 6dainas-migrate-paths-rollback."
        exit 6
    fi
    if [[ -s "${LOCKFILE}" ]]; then
        log_warn "Marker from an earlier run found at ${LOCKFILE} — resuming."
    fi
    if [[ "${DRY_RUN}" != "true" ]]; then
        echo "pid=$$ ts=${TIMESTAMP}" > "${LOCKFILE}"
        MARKER_OWNED=true
    fi
}

release_lock() {
    if [[ "${MIGRATION_DIRTY}" == "true" ]]; then
        log_error "Migration stopped part-way; the paths are half-moved."
        recovery_hint
        return 0
    fi
    # Ours, or an empty file left by a lock-only open (dry-run). Safe while we
    # still hold the lock: nobody else can be past flock.
    if [[ "${MARKER_OWNED}" == "true" || ( "${LOCK_HELD}" == "true" && ! -s "${LOCKFILE}" ) ]]; then
        rm -f "${LOCKFILE}"
    fi
}

trap 'release_lock' EXIT

# The backup keeps a copy of both tools (stage 2), because the release
# directory the installer ran them from is deleted when the installer exits.
recovery_hint() {
    local tools="${BACKUP_DIR}/tools"
    if [[ -f "${tools}/6dainas-migrate-paths-rollback.sh" ]]; then
        log_error "Finish it:  sudo bash ${tools}/6dainas-migrate-paths.sh --resume (or re-run the update)"
        log_error "Or undo it: sudo bash ${tools}/6dainas-migrate-paths-rollback.sh"
    else
        log_error "Finish it:  sudo 6dainas-migrate-paths --resume (or re-run the update)"
        log_error "Or undo it: sudo 6dainas-migrate-paths-rollback"
    fi
}

# Test hook: SIXDAINAS_MIGRATE_TEST_CRASH_AT=<point> makes the script SIGKILL
# itself at that point, so the harness can check recovery from every stage.
# The EXIT trap does not run, exactly as after a power cut or OOM kill.
crash_point() {
    if [[ -n "${SIXDAINAS_MIGRATE_TEST_CRASH_AT:-}" && "${SIXDAINAS_MIGRATE_TEST_CRASH_AT}" == "$1" ]]; then
        _log_to_file "[TEST]    crash injected at $1"
        kill -9 $$
    fi
}

###############################################################################
# Path state and resume
###############################################################################

# Tarball name for a source path. All 5 sources end in "casaos", so the whole
# path is used with / turned into - (e.g. /var/lib/casaos → var-lib-casaos).
# The name is also recorded per path in the manifest ("backup"), which is what
# the rollback reads.
backup_name() {
    local name="${1#/}"
    printf '%s\n' "${name//\//-}"
}

# pending  — src is a real dir/file, dst is absent (or a stale symlink)
# done     — src is absent (or a symlink), dst is a real dir/file
# conflict — both are real
# missing  — neither is real
path_state() { # <src> <dst>
    local src="$1" dst="$2" src_real=false dst_real=false
    [[ -e "${src}" && ! -L "${src}" ]] && src_real=true
    [[ -e "${dst}" && ! -L "${dst}" ]] && dst_real=true
    if [[ "${src_real}" == "true" && "${dst_real}" == "true" ]]; then
        echo conflict
    elif [[ "${src_real}" == "true" ]]; then
        echo pending
    elif [[ "${dst_real}" == "true" ]]; then
        echo "done"
    else
        echo missing
    fi
}

# Set by load_resume_state when --resume found an unfinished run to continue.
RESUMING=false

load_resume_state() {
    [[ "${RESUME}" == "true" ]] || return 0

    local candidates=() manifest="" candidate
    [[ "${MANIFEST_PATH_SET}" == "true" ]] && candidates+=("${MANIFEST_PATH}")
    candidates+=("${LEGACY_MANIFEST_PATH}" "${DEFAULT_MANIFEST_PATH}")
    for candidate in "${candidates[@]}"; do
        if [[ -f "${candidate}" ]]; then
            manifest="${candidate}"
            break
        fi
    done
    if [[ -z "${manifest}" ]]; then
        log_info "--resume: no manifest from an earlier run; starting from the beginning"
        return 0
    fi
    if ! command -v python3 >/dev/null 2>&1; then
        log_error "python3 is needed to read ${manifest} for --resume."
        exit 1
    fi

    local data line status=""
    if ! data=$(python3 - "${manifest}" <<'PY'
import json, sys
with open(sys.argv[1]) as f:
    m = json.load(f)
# Manifests written before the incremental format only exist after a
# finished run, so a missing status means "complete".
print("STATUS=" + m.get("status", "complete"))
print("BACKUP_DIR=" + m.get("backup_dir", ""))
for app in m.get("apps_running_pre_migration", []):
    print("APP=" + app)
PY
    ); then
        log_error "Cannot parse ${manifest}; fix or move it, then retry."
        exit 1
    fi
    RUNNING_APPS=()
    while IFS= read -r line; do
        case "${line}" in
            STATUS=*)     status="${line#STATUS=}" ;;
            BACKUP_DIR=*) BACKUP_DIR="${line#BACKUP_DIR=}" ;;
            APP=*)        RUNNING_APPS+=("${line#APP=}") ;;
        esac
    done <<< "${data}"

    if [[ "${status}" == "complete" ]]; then
        log_ok "--resume: the migration recorded in ${manifest} already finished; nothing to do"
        exit 0
    fi
    if [[ ! -d "${BACKUP_DIR}" ]]; then
        log_warn "--resume: backup ${BACKUP_DIR} from the earlier run is missing; continuing without it"
    fi
    RESUMING=true
    MIGRATION_DIRTY=true
    log_warn "--resume: continuing the run recorded in ${manifest}"
    log_info "  backup: ${BACKUP_DIR}"
    log_info "  apps stopped by that run: ${RUNNING_APPS[*]:-(none)}"
}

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

preflight_resume_paths() {
    local problems=() pending=0 moved=0 pair src dst
    for pair in "${PATH_PAIRS[@]}"; do
        src="${pair%%:*}"
        dst="${pair##*:}"
        case "$(path_state "${src}" "${dst}")" in
            pending)  pending=$((pending + 1)) ;;
            done)     moved=$((moved + 1)) ;;
            conflict) problems+=("both ${src} and ${dst} exist as real directories") ;;
            missing)  problems+=("neither ${src} nor ${dst} exists") ;;
        esac
    done
    if [[ ${#problems[@]} -gt 0 ]]; then
        log_error "Cannot resume; the paths are not in a state this script left them in:"
        for pair in "${problems[@]}"; do log_error "    ${pair}"; done
        log_error "Inspect them, or restore with: sudo 6dainas-migrate-paths-rollback --from-backup"
        exit 1
    fi
    log_ok "resume: ${moved} path(s) already moved, ${pending} still to move"
}

preflight_manifest_path() {
    [[ "${MANIFEST_PATH_SET}" == "true" ]] || return 0
    local pair root
    for pair in "${PATH_PAIRS[@]}"; do
        for root in "${pair%%:*}" "${pair##*:}"; do
            if [[ "${MANIFEST_PATH}" == "${root}/"* ]]; then
                log_error "--manifest-path must be outside the migrated trees (${MANIFEST_PATH} is under ${root})."
                exit 1
            fi
        done
    done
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
    preflight_manifest_path
    if [[ "${RESUMING}" == "true" ]]; then
        preflight_resume_paths
    else
        preflight_source_dirs_present
        preflight_targets_clear
    fi
    preflight_not_mountpoints
    if [[ "${RESUMING}" != "true" ]]; then
        preflight_disk_space
    fi
    preflight_no_active_backup
    preflight_docker_available
}

###############################################################################
# Backup
###############################################################################

take_backup() {
    header "STAGE 2 — BACKUP"

    if [[ "${RESUMING}" == "true" ]]; then
        log_info "resume: reusing the earlier run's backup at ${BACKUP_DIR}"
        return 0
    fi
    if [[ "${DRY_RUN}" == "true" ]]; then
        log_info "[dry-run] would create backup at ${BACKUP_DIR}"
        return 0
    fi

    mkdir -p "${BACKUP_DIR}"
    local manifest="${BACKUP_DIR}/backup-manifest.txt"

    for pair in "${PATH_PAIRS[@]}"; do
        local src="${pair%%:*}"
        local name
        name=$(backup_name "${src}")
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

    save_recovery_tools
    log_ok "backup written to ${BACKUP_DIR}"
    write_manifest_state in_progress backup
    crash_point after-backup
}

save_recovery_tools() {
    local tools="${BACKUP_DIR}/tools" self_dir candidate
    self_dir=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
    mkdir -p "${tools}"
    install -m 0755 "${BASH_SOURCE[0]}" "${tools}/6dainas-migrate-paths.sh"
    for candidate in "${self_dir}/6dainas-migrate-paths-rollback.sh" \
                     "${self_dir}/6dainas-migrate-paths-rollback"; do
        if [[ -f "${candidate}" ]]; then
            install -m 0755 "${candidate}" "${tools}/6dainas-migrate-paths-rollback.sh"
            break
        fi
    done
}

###############################################################################
# Docker app containers — stop and record
###############################################################################

declare -a RUNNING_APPS=()

stop_app_containers() {
    header "STAGE 3 — STOP APP CONTAINERS"

    if [[ "${RESUMING}" == "true" ]]; then
        log_info "resume: the earlier run already stopped: ${RUNNING_APPS[*]:-(none)}"
        return 0
    fi
    # From here on the system is not in its pre-migration state.
    [[ "${DRY_RUN}" == "true" ]] || MIGRATION_DIRTY=true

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
                    # Record it at once: a crash now must not forget it.
                    write_manifest_state in_progress stopping-apps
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

# Stage 3 returns early in several places; record its end in one spot.
after_stop_app_containers() {
    write_manifest_state in_progress apps-stopped
    crash_point after-stop
}

###############################################################################
# Atomic moves
###############################################################################

# Tracks moves that have completed, so we can revert on failure
declare -a COMPLETED_MOVES=()

revert_moves() {
    log_error "Reverting ${#COMPLETED_MOVES[@]} completed move(s)…"
    local pair src dst reverted_all=true
    for pair in "${COMPLETED_MOVES[@]+"${COMPLETED_MOVES[@]}"}"; do
        src="${pair%%:*}"
        dst="${pair##*:}"
        if [[ -d "${dst}" && ! -e "${src}" ]]; then
            log_info "  mv ${dst} ${src}"
            if ! mv "${dst}" "${src}"; then
                log_error "  REVERT FAILED for ${src} — manual recovery needed from ${BACKUP_DIR}"
                reverted_all=false
            fi
        fi
    done
    if [[ "${reverted_all}" != "true" ]]; then
        return 0
    fi
    # Back on the legacy layout: drop the unfinished manifest and bring the
    # stopped apps back up, so the box is as it was before this run.
    rm -f "${LEGACY_MANIFEST_PATH}"
    [[ "${MANIFEST_PATH_SET}" == "true" ]] && rm -f "${MANIFEST_PATH}"
    local app
    for app in "${RUNNING_APPS[@]+"${RUNNING_APPS[@]}"}"; do
        docker compose --project-directory "/var/lib/casaos/apps/${app}" up -d >>"${REPORT_LOG}" 2>&1 \
            || log_warn "  ${app} did not come back up; start it from the dashboard"
    done
    MIGRATION_DIRTY=false
    log_ok "moves reverted; the system is back on the legacy paths"
}

move_paths() {
    header "STAGE 4 — ATOMIC MOVES"

    local pair src dst index=0
    for pair in "${PATH_PAIRS[@]}"; do
        src="${pair%%:*}"
        dst="${pair##*:}"
        index=$((index + 1))

        if [[ "$(path_state "${src}" "${dst}")" == "done" ]]; then
            log_info "already moved: ${src} → ${dst}"
            continue
        fi

        log_info "mv ${src} → ${dst}"

        if [[ "${DRY_RUN}" == "true" ]]; then
            log_info "  [dry-run] would mv"
            continue
        fi

        # A symlink at dst (allowed by pre-flight) would make mv move src
        # *into* the directory it points to.
        if [[ -L "${dst}" ]]; then
            rm -f "${dst}"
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
        write_manifest_state in_progress moving
        crash_point "after-move-${index}"
    done

    log_ok "all 5 paths moved successfully"
}

# After moves succeed, copy the in-flight log into the new log dir so
# users finding it via the symlink (/var/log/casaos/migration-*.log) get a
# permanent record.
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

        if [[ -L "${src}" && "$(readlink "${src}")" == "${dst}" ]]; then
            log_ok "  ${src} → ${dst} (already linked)"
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
    write_manifest_state in_progress symlinks
    crash_point after-symlinks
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

        # A run that stopped between this copy and the sed below already
        # saved the original; keep it.
        [[ -f "${backup}" ]] || cp "${compose}" "${backup}"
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
    write_manifest_state in_progress compose-rewritten
    crash_point after-rewrite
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

# Where the manifest goes right now: next to the data in /var/lib/casaos
# until that directory has been moved (it then travels with it), and at
# /var/lib/6dainas-os afterwards. Writing to /var/lib/6dainas-os early would
# create that directory and make the final move fail.
manifest_file() {
    if [[ "${MANIFEST_PATH_SET}" == "true" ]]; then
        echo "${MANIFEST_PATH}"
    elif [[ -d /var/lib/casaos && ! -L /var/lib/casaos ]]; then
        echo "${LEGACY_MANIFEST_PATH}"
    else
        echo "${DEFAULT_MANIFEST_PATH}"
    fi
}

_json_array() {
    local first=true item
    printf '['
    for item in "$@"; do
        [[ "${first}" == "true" ]] || printf ','
        printf '"%s"' "${item}"
        first=false
    done
    printf ']'
}

# Atomically (tmp + rename) write the manifest with the current state.
write_manifest_state() { # <status: in_progress|complete> <stage>
    local status="$1" stage="$2"
    [[ "${DRY_RUN}" == "true" ]] && return 0

    local target tmp
    target=$(manifest_file)
    mkdir -p "$(dirname "${target}")"
    tmp="${target}.tmp.$$"
    {
        printf '{\n'
        printf '  "schema_version": 2,\n'
        printf '  "script_version": "%s",\n' "${SCRIPT_VERSION}"
        printf '  "timestamp_utc": "%s",\n' "${TIMESTAMP}"
        printf '  "status": "%s",\n' "${status}"
        printf '  "stage": "%s",\n' "${stage}"
        printf '  "backup_dir": "%s",\n' "${BACKUP_DIR}"
        printf '  "compat_symlinks_created": %s,\n' "$([[ "${NO_SYMLINKS}" == "true" ]] && echo false || echo true)"
        printf '  "path_map": [\n'
        local i=0 pair src dst comma moved
        for pair in "${PATH_PAIRS[@]}"; do
            src="${pair%%:*}"
            dst="${pair##*:}"
            comma=","
            [[ $i -eq $((${#PATH_PAIRS[@]} - 1)) ]] && comma=""
            moved=false
            [[ "$(path_state "${src}" "${dst}")" == "done" ]] && moved=true
            printf '    {"src": "%s", "dst": "%s", "backup": "%s.tar", "moved": %s}%s\n' \
                "${src}" "${dst}" "$(backup_name "${src}")" "${moved}" "${comma}"
            i=$((i + 1))
        done
        printf '  ],\n'
        printf '  "apps_running_pre_migration": %s,\n' "$(_json_array "${RUNNING_APPS[@]+"${RUNNING_APPS[@]}"}")"
        printf '  "apps_restarted_ok": %s,\n' "$(_json_array "${RECREATE_OK[@]+"${RECREATE_OK[@]}"}")"
        printf '  "apps_restart_failed": %s\n' "$(_json_array "${RECREATE_FAIL[@]+"${RECREATE_FAIL[@]}"}")"
        printf '}\n'
    } > "${tmp}"
    mv -f "${tmp}" "${target}"
}

write_manifest() {
    header "STAGE 8 — WRITE MANIFEST"

    if [[ "${DRY_RUN}" == "true" ]]; then
        log_info "[dry-run] would write manifest to $(manifest_file)"
        return 0
    fi

    write_manifest_state complete "done"
    MIGRATION_DIRTY=false
    log_ok "manifest written to $(manifest_file)"
}

###############################################################################
# Final report
###############################################################################

final_report() {
    header "MIGRATION SUMMARY"

    printf "${C_BOLD}  Mode:${C_RESET}            %s\n" "$([[ "${DRY_RUN}" == "true" ]] && echo "DRY-RUN (no changes)" || echo "LIVE")"
    printf "${C_BOLD}  Backup:${C_RESET}          ${BACKUP_DIR}\n"
    printf "${C_BOLD}  Manifest:${C_RESET}        $(manifest_file)\n"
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
        if [[ -f "${BACKUP_DIR}/tools/6dainas-migrate-paths-rollback.sh" ]]; then
            printf "    To roll back: sudo bash %s\n" "${BACKUP_DIR}/tools/6dainas-migrate-paths-rollback.sh"
        else
            printf "    To roll back: sudo 6dainas-migrate-paths-rollback\n"
        fi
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
    acquire_lock
    load_resume_state

    # A fresh install may lack the log dir; create it so pre-flight passes.
    # Never when the new one exists: an empty legacy dir would then block the
    # move (or a resume).
    if [[ ! -e "${LOG_DIR_LEGACY}" && ! -L "${LOG_DIR_LEGACY}" && ! -e "${LOG_DIR_NEW}" ]]; then
        mkdir -p "${LOG_DIR_LEGACY}" 2>/dev/null || true
    fi

    header "6DAiNAS-OS Path Migration — script version ${SCRIPT_VERSION}"
    log_info "Mode: $([[ "${DRY_RUN}" == "true" ]] && echo DRY-RUN || echo LIVE)"
    log_info "Timestamp: ${TIMESTAMP}"

    run_preflight
    take_backup
    stop_app_containers
    after_stop_app_containers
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
