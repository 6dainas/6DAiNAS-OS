#!/usr/bin/bash
#
#           6DAiNAS-OS Update Script v0.4.4-1#
#   GitHub: https://github.com/6DAiNAS/6DAiNAS-OS
#   Issues: https://github.com/6DAiNAS/6DAiNAS-OS/issues
#   Requires: bash, coreutils, curl, findutils, grep, sed, systemd, tar, util-linux
# 
#   This script updates your 6DAiNAS-OS.
#   Usage:
#
#   	$ wget -qO- https://install.6dainas.cloud/update | sudo bash
#   	  or
#   	$ curl -fsSL https://install.6dainas.cloud/update | sudo bash
#
#   The production updater must run as root (for example: curl ... | sudo bash).
#   If using curl, we recommend using the -fsSL flags.
#
#   This only work on  Linux systems. Please
#   open an issue if you notice any bugs.
#


# shellcheck disable=SC2016
echo '
   __  ____    _    _ _   _    _    ____        ___  ____
  / /_|  _ \  / \  (_) \ | |  / \  / ___|      / _ \/ ___|
 | __ | | | |/ _ \ | |  \| | / _ \ \___ \ ___ | | | \___ \
 | |_ | |_| / ___ \| | |\  |/ ___ \ ___) |___|| |_| |___) |
  \__|____/_/   \_\_|_| \_/_/   \_\____/       \___/|____/

   --- India'\''s 1st Open-Source NAS OS ---
'
export PATH=/usr/sbin:$PATH
set -e

###############################################################################
# GOLBALS                                                                     #
###############################################################################

((EUID)) && sudo_cmd="sudo"

UNAME_M="$(uname -m)"
readonly UNAME_M


readonly CASA_UNINSTALL_PATH=/usr/bin/6dainas-uninstall
readonly SECURITY_PROVISIONER_PATH=/usr/share/6dainas-os/security/provision-security.sh
readonly SECURITY_PROVISIONER_IMPLEMENTATION_PATH=/usr/share/6dainas-os/security/provision-security-sensors.sh
readonly SECURITY_PROVISIONER_RETRY_COMMAND="sudo ${SECURITY_PROVISIONER_PATH}"
readonly AI_PROVISIONER_PATH=/usr/share/6dainas-os/ai/provision-ollama.sh
readonly AI_PROVISIONER_IMPLEMENTATION_PATH=/usr/share/6dainas-os/ai/provision-ollama-cpu.sh
readonly AI_RUNTIME_PATH=/usr/share/6dainas-os/ai/run-ollama-cpu.sh
readonly AI_RETRY_COMMAND="sudo 6dainas-ai-retry"

readonly COLOUR_RESET='\e[0m'


# CASAOS VARIABLES
TARGET_ARCH=""
# Root-owned and not under /tmp: no other local user can create it first or
# swap a package between its check and its extraction (#37).
TMP_ROOT=/var/cache/6dainas-installer
SIXDAINAS_DOWNLOAD_DOMAIN="https://install.6dainas.cloud/releases/"
readonly DEFAULT_SIXDAINAS_VERSION="v0.6.0-beta.11"
SIXDAINAS_VERSION="${SIXDAINAS_VERSION:-${DEFAULT_SIXDAINAS_VERSION}}"
UPDATE_RECOVERY_ARMED=0
# Set once the new release is committed; an exit after that (an optional
# feature provisioner failing or Ctrl-C) leaves the updated OS in place.
UPDATE_RELEASE_COMMITTED=0
UPDATE_PREVIOUSLY_ACTIVE=()
declare -A UPDATE_PREVIOUS_UNIT_FILE_STATE=()
UPDATE_PAYLOAD_ROLLBACK_ARMED=0
UPDATE_TRANSACTION_ROOT=/var/lib/6dainas-update/transactions
UPDATE_TRANSACTION_DIR=""
UPDATE_LOCK_FILE=/run/lock/6dainas-update.lock
UPDATE_LOCK_HELD=0
PENDING_MANIFEST_PATH=""
# Ed25519 key (base64 DER) that signs each release's checksums.txt; see
# installer/release-signing.pub and scripts/release/set-signing-key.sh.
# Empty until the project's release key is configured.
RELEASE_SIGNING_PUBKEY="MCowBQYDK2VwAyEASrrlgdobeW5f8ms7EtUPPVRrQ4Z9p6WbdBjf1QJSR4Q="
# rclone.service runs this binary; the release ships a pinned rclone for it.
RCLONE_BIN="/usr/bin/rclone"


# Required 6DAiNAS-OS services whose running state is preserved across an
# update. rclone is deliberately excluded because it is an optional,
# separately managed component.
SIXDAINAS_UPDATE_SERVICES=(
    "6dainas-gateway.service"
    "6dainas-message-bus.service"
    "6dainas-user-service.service"
    "6dainas-local-storage.service"
    "6dainas-app-management.service"
    "6dainas.service"
)

cleanup_updater() {
    local status=$?
    local recovery_ok=1
    trap - EXIT
    set +e

    if [[ ${UPDATE_RECOVERY_ARMED} -eq 1 ]]; then
        # A failure can occur after some new services have started. Stop every
        # managed unit before restoring files so no process runs a mixed tree.
        if [[ ${UPDATE_PAYLOAD_ROLLBACK_ARMED} -eq 1 ]]; then
            for service in "${SIXDAINAS_UPDATE_SERVICES[@]}"; do
                ${sudo_cmd} systemctl stop "${service}" 2>/dev/null || true
            done
            rollback_release_payload || recovery_ok=0
            ${sudo_cmd} systemctl daemon-reload 2>/dev/null || recovery_ok=0
        fi

        if [[ ${recovery_ok} -eq 1 ]]; then
            restore_previously_active_services 0 || recovery_ok=0
            restore_unit_file_states 0 || recovery_ok=0
        fi

        if [[ ${recovery_ok} -eq 1 && ${UPDATE_PAYLOAD_ROLLBACK_ARMED} -eq 1 ]]; then
            verify_gateway_http_health 5 || recovery_ok=0
        fi

        if [[ ${recovery_ok} -eq 1 ]]; then
            safe_remove_transaction_dir
        else
            # Fail closed if rollback itself is incomplete. Preserve the
            # transaction for recovery/forensics and keep core services down.
            for service in "${SIXDAINAS_UPDATE_SERVICES[@]}"; do
                ${sudo_cmd} systemctl stop "${service}" 2>/dev/null || true
            done
            echo "- FAILED Update rollback is incomplete; services remain stopped. Transaction: ${UPDATE_TRANSACTION_DIR:-none}" \
                | ${sudo_cmd} tee -a "$upgradeFile" >&2
            status=70
        fi
    fi
    if [[ -n "${TMP_DIR:-}" && "${TMP_DIR}" == "${TMP_ROOT}/"* && -d "${TMP_DIR}" ]]; then
        ${sudo_cmd} rm -rf -- "${TMP_DIR}"
    fi
    if [[ -n "${PENDING_MANIFEST_PATH}" && "${PENDING_MANIFEST_PATH}" == /var/lib/6dainas-os/manifest.new.* ]]; then
        ${sudo_cmd} rm -f -- "${PENDING_MANIFEST_PATH}" 2>/dev/null || true
    fi
    # UI 1 polls this exact legacy marker. Publish it only for the lock owner;
    # a second manual updater must never mark the active transaction failed.
    if [[ ${status} -ne 0 && ${UPDATE_LOCK_HELD} -eq 1 ]]; then
        if [[ ${UPDATE_RELEASE_COMMITTED} -eq 1 ]]; then
            # The OS update itself committed and passed its health checks;
            # only optional feature provisioning was cut short. Do not tell
            # UI 1 the upgrade failed.
            echo "- NOTICE 6DAiNAS-OS was updated; optional feature provisioning was interrupted (exit ${status}). Retry: ${AI_RETRY_COMMAND:-sudo /usr/share/6dainas-os/ai/provision-ollama-cpu.sh}" \
                | ${sudo_cmd} tee -a "$upgradeFile" >&2
            echo "- OK CasaOS upgrade successfully" | ${sudo_cmd} tee -a "$upgradeFile"
        else
            echo "- FAILED CasaOS upgrade failed" | ${sudo_cmd} tee -a "$upgradeFile" >&2
        fi
    fi
    if [[ ${UPDATE_LOCK_HELD} -eq 1 ]]; then
        flock --unlock 9 2>/dev/null || true
        exec 9>&-
    fi
    exit "${status}"
}
trap cleanup_updater EXIT
onCtrlC() {
    echo -e "${COLOUR_RESET}"
    exit 1
}
trap onCtrlC INT TERM HUP


# API-triggered and current installations write directly to the stable file
# polled by UI 1. A legacy installation without the new log directory stays in
# /var/log until its path migration creates the permanent directory.
readonly PERMANENT_UPGRADE_LOG=/var/log/6dainas-os/upgrade.log
if [[ -n "${SIXDAINAS_UPGRADE_LOG:-}" && "${SIXDAINAS_UPGRADE_LOG}" != "${PERMANENT_UPGRADE_LOG}" ]]; then
    echo "Unsupported SIXDAINAS_UPGRADE_LOG path" >&2
    exit 1
fi
if [[ -d "${PERMANENT_UPGRADE_LOG%/*}" ]]; then
    upgradeFile="${PERMANENT_UPGRADE_LOG}"
else
    upgradeFile="/var/log/6dainas-os-upgrade-$(date -u +%Y%m%dT%H%M%SZ).log"
fi

###############################################################################
# Helpers                                                                     #
###############################################################################

#######################################
# Custom printing function
# Globals:
#   None
# Arguments:
#   $1 0:OK   1:FAILED  2:INFO  3:NOTICE
#   message
# Returns:
#   None
#######################################

Show() {
    # OK
    if (($1 == 0)); then
    	echo -e "- OK $2" | ${sudo_cmd} tee -a "$upgradeFile"
    # FAILED
    elif (($1 == 1)); then
     	echo -e "- FAILED $2" | ${sudo_cmd} tee -a "$upgradeFile"
	exit 1
    # INFO
    elif (($1 == 2)); then
    	echo -e "- INFO $2" | ${sudo_cmd} tee -a "$upgradeFile"
    # NOTICE
    elif (($1 == 3)); then
    	echo -e "- NOTICE $2" | ${sudo_cmd} tee -a "$upgradeFile"
    fi
}

Require_Root() {
    if ((EUID != 0)); then
        Show 1 "The production updater must run as root. Use: curl -fsSL https://install.6dainas.cloud/update | sudo bash"
    fi
}

Acquire_Update_Lock() {
    command -v flock >/dev/null 2>&1 \
        || Show 1 "The util-linux 'flock' command is required for safe updates."
    mkdir -p /run/lock || Show 1 "Failed to create the update lock directory."
    exec 9>"${UPDATE_LOCK_FILE}"
    if ! flock --nonblock 9; then
        Show 1 "Another 6DAiNAS-OS update is already running."
    fi
    UPDATE_LOCK_HELD=1
}

Check_Updater_Prerequisites() {
    local command_name
    local -a required_commands=(
        awk bash chmod comm cp curl find flock grep install mkdir mktemp mv
        realpath rm sed sha256sum sleep sort sync systemctl tail tar tee
    )
    for command_name in "${required_commands[@]}"; do
        command -v "${command_name}" >/dev/null 2>&1 \
            || Show 1 "Required update command is missing: ${command_name}"
    done
}

unit_was_active() {
    local wanted="$1"
    local service
    for service in "${UPDATE_PREVIOUSLY_ACTIVE[@]}"; do
        [[ "${service}" == "${wanted}" ]] && return 0
    done
    return 1
}

get_unit_file_state() {
    local service="$1"
    local state
    state=$(systemctl is-enabled "${service}" 2>/dev/null || true)
    state=${state%%$'\n'*}
    printf '%s\n' "${state:-not-found}"
}

capture_service_states() {
    local service state
    UPDATE_PREVIOUSLY_ACTIVE=()
    UPDATE_PREVIOUS_UNIT_FILE_STATE=()

    for service in "${SIXDAINAS_UPDATE_SERVICES[@]}"; do
        if systemctl is-active "${service}" >/dev/null 2>&1; then
            UPDATE_PREVIOUSLY_ACTIVE+=("${service}")
        fi
        state=$(get_unit_file_state "${service}")
        case "${state}" in
            enabled|enabled-runtime|disabled|masked|masked-runtime|static|indirect|generated|transient|alias|not-found) ;;
            *) Show 1 "Unsupported unit-file state '${state}' for ${service}." ;;
        esac
        UPDATE_PREVIOUS_UNIT_FILE_STATE["${service}"]="${state}"
    done
}

prepare_masked_services_for_setup() {
    local service state
    for service in "${SIXDAINAS_UPDATE_SERVICES[@]}"; do
        state=${UPDATE_PREVIOUS_UNIT_FILE_STATE["${service}"]:-not-found}
        case "${state}" in
            masked)
                systemctl unmask "${service}" >/dev/null \
                    || Show 1 "Failed to temporarily unmask ${service}."
                ;;
            masked-runtime)
                systemctl unmask --runtime "${service}" >/dev/null \
                    || Show 1 "Failed to temporarily unmask ${service}."
                ;;
        esac
    done
}

restore_previously_active_services() {
    local strict="${1:-1}"
    local service state failed=0
    for service in "${UPDATE_PREVIOUSLY_ACTIVE[@]}"; do
        state=${UPDATE_PREVIOUS_UNIT_FILE_STATE["${service}"]:-not-found}
        case "${state}" in
            masked) systemctl unmask "${service}" >/dev/null 2>&1 || failed=1 ;;
            masked-runtime) systemctl unmask --runtime "${service}" >/dev/null 2>&1 || failed=1 ;;
        esac
        if ! systemctl start "${service}" >/dev/null 2>&1; then
            failed=1
            [[ ${strict} -eq 0 ]] || return 1
            continue
        fi
        if ! systemctl is-active "${service}" >/dev/null 2>&1; then
            failed=1
            [[ ${strict} -eq 0 ]] || return 1
        fi
    done
    return "${failed}"
}

restore_unit_file_states() {
    local strict="${1:-1}"
    local service expected actual failed=0

    for service in "${SIXDAINAS_UPDATE_SERVICES[@]}"; do
        expected=${UPDATE_PREVIOUS_UNIT_FILE_STATE["${service}"]:-not-found}
        case "${expected}" in
            enabled)
                systemctl unmask "${service}" >/dev/null 2>&1 || true
                systemctl enable "${service}" >/dev/null 2>&1 || failed=1
                ;;
            enabled-runtime)
                systemctl unmask --runtime "${service}" >/dev/null 2>&1 || true
                systemctl enable --runtime "${service}" >/dev/null 2>&1 || failed=1
                ;;
            disabled)
                systemctl unmask "${service}" >/dev/null 2>&1 || true
                systemctl disable "${service}" >/dev/null 2>&1 || failed=1
                ;;
            masked)
                systemctl disable "${service}" >/dev/null 2>&1 || true
                systemctl mask --force "${service}" >/dev/null 2>&1 || failed=1
                ;;
            masked-runtime)
                systemctl disable "${service}" >/dev/null 2>&1 || true
                systemctl mask --runtime --force "${service}" >/dev/null 2>&1 || failed=1
                ;;
            static|indirect|generated|transient|alias)
                systemctl disable "${service}" >/dev/null 2>&1 || true
                ;;
            not-found)
                # A unit introduced by this release has no previous policy.
                continue
                ;;
        esac

        actual=$(get_unit_file_state "${service}")
        if [[ "${actual}" != "${expected}" ]]; then
            failed=1
        fi
        [[ ${failed} -eq 0 || ${strict} -eq 0 ]] || return 1
    done
    return "${failed}"
}

# A daemon that exits during startup (a failed database migration, #53) can
# still read as active right after `systemctl start`, and Restart=always
# restarts it at once, so one is-active check can land in an "active" moment
# of a crash loop. Record each unit's restart count, let them settle, then
# require every unit to be active with the same restart count.
verify_services_stay_up() { # <settle seconds> <unit>...
    local settle="$1" unit now
    shift
    local -A restarts_before=()
    for unit in "$@"; do
        restarts_before["${unit}"]=$(${sudo_cmd} systemctl show -p NRestarts --value "${unit}" 2>/dev/null || true)
    done
    sleep "${settle}"
    for unit in "$@"; do
        if ! ${sudo_cmd} systemctl is-active --quiet "${unit}"; then
            echo "${unit} is not active"
            return 1
        fi
        now=$(${sudo_cmd} systemctl show -p NRestarts --value "${unit}" 2>/dev/null || true)
        if [[ "${now}" != "${restarts_before[${unit}]}" ]]; then
            echo "${unit} restarted ${restarts_before[${unit}]:-?} -> ${now:-?} times while settling"
            return 1
        fi
    done
}

verify_gateway_http_health() {
    local attempts="${1:-10}"
    local configured_port="" attempt port response
    local -a ports=()

    unit_was_active "6dainas-gateway.service" || return 0
    if [[ -f /etc/6dainas-os/gateway.ini ]]; then
        configured_port=$(sed -n 's/^[[:space:]]*port[[:space:]]*=[[:space:]]*\([0-9][0-9]*\)[[:space:]]*$/\1/p' \
            /etc/6dainas-os/gateway.ini | tail -n 1)
    fi
    if [[ -n "${configured_port}" ]]; then
        ports+=("${configured_port}")
    else
        ports+=(80 81 82 83 84 85 86 87 88 89 8080 8081 8082 8083 8084 8085 8086 8087 8088 8089)
    fi

    for ((attempt = 1; attempt <= attempts; attempt++)); do
        for port in "${ports[@]}"; do
            response=$(curl --noproxy '*' --fail --silent --show-error --max-time 2 \
                "http://127.0.0.1:${port}/ping" 2>/dev/null || true)
            [[ "${response}" == *pong* ]] && return 0
        done
        sleep 1
    done
    return 1
}

validate_release_path() {
    local path="$1"
    [[ -n "${path}" && "${path}" != /* ]] || return 1
    case "/${path}/" in
        */../*|*/./*|*//*) return 1 ;;
    esac
    case "${path}" in
        etc/*|usr/*|var/*) return 0 ;;
        *) return 1 ;;
    esac
}

canonicalize_release_paths() {
    local input="$1"
    local output="$2"
    local path
    : > "${output}"
    while IFS= read -r path || [[ -n "${path}" ]]; do
        [[ -z "${path}" ]] && continue
        # Older installers wrote one leading slash; normalize it while
        # rejecting any other non-canonical absolute form below.
        [[ "${path}" != /* ]] || path=${path#/}
        validate_release_path "${path}" \
            || Show 1 "Unsafe path in release transaction: ${path}"
        printf '%s\n' "${path}" >> "${output}"
    done < "${input}"
    LC_ALL=C sort -u -o "${output}" "${output}"
}

is_immutable_release_path() {
    case "$1" in
        usr/bin/6dainas|usr/bin/6dainas-*|usr/lib/systemd/system/6dainas*.service|usr/lib/systemd/system/6dainas*.timer|\
        usr/share/6dainas-os/*|var/lib/6dainas-os/www/*) return 0 ;;
        *) return 1 ;;
    esac
}

is_managed_update_service() {
    local wanted="$1" service
    for service in "${SIXDAINAS_UPDATE_SERVICES[@]}"; do
        [[ "${service}" == "${wanted}" ]] && return 0
    done
    return 1
}

write_transaction_service_state() {
    local service active state
    : > "${UPDATE_TRANSACTION_DIR}/service-state.tsv"
    for service in "${SIXDAINAS_UPDATE_SERVICES[@]}"; do
        active=0
        unit_was_active "${service}" && active=1
        state=${UPDATE_PREVIOUS_UNIT_FILE_STATE["${service}"]:-not-found}
        printf '%s\t%s\t%s\n' "${service}" "${active}" "${state}" \
            >> "${UPDATE_TRANSACTION_DIR}/service-state.tsv"
    done
}

load_transaction_service_state() {
    local state_file="${UPDATE_TRANSACTION_DIR}/service-state.tsv"
    local service active state
    [[ -f "${state_file}" ]] || return 1
    UPDATE_PREVIOUSLY_ACTIVE=()
    UPDATE_PREVIOUS_UNIT_FILE_STATE=()
    while IFS=$'\t' read -r service active state; do
        is_managed_update_service "${service}" || return 1
        [[ "${active}" == 0 || "${active}" == 1 ]] || return 1
        case "${state}" in
            enabled|enabled-runtime|disabled|masked|masked-runtime|static|indirect|generated|transient|alias|not-found) ;;
            *) return 1 ;;
        esac
        UPDATE_PREVIOUS_UNIT_FILE_STATE["${service}"]="${state}"
        [[ "${active}" == 0 ]] || UPDATE_PREVIOUSLY_ACTIVE+=("${service}")
    done < "${state_file}"
    [[ ${#UPDATE_PREVIOUS_UNIT_FILE_STATE[@]} -eq ${#SIXDAINAS_UPDATE_SERVICES[@]} ]]
}

set_transaction_phase() {
    local phase="$1"
    local pending="${UPDATE_TRANSACTION_DIR}/phase.new.$$"
    printf '%s\n' "${phase}" > "${pending}" || return 1
    mv -f -- "${pending}" "${UPDATE_TRANSACTION_DIR}/phase" || return 1
    sync -f "${UPDATE_TRANSACTION_DIR}/phase" 2>/dev/null || sync
}

initialize_release_transaction() {
    mkdir -p -m 0700 "${UPDATE_TRANSACTION_ROOT}" \
        || Show 1 "Failed to create the update transaction root."
    UPDATE_TRANSACTION_DIR=$(mktemp -d "${UPDATE_TRANSACTION_ROOT}/txn-XXXXXXXX") \
        || Show 1 "Failed to create the update transaction."
    chmod 0700 "${UPDATE_TRANSACTION_DIR}"
    write_transaction_service_state \
        || Show 1 "Failed to persist the pre-update service state."
    set_transaction_phase INITIALIZED \
        || Show 1 "Failed to persist the initial update phase."
    sync -f "${UPDATE_TRANSACTION_DIR}/service-state.tsv" 2>/dev/null || sync
}

create_release_transaction() {
    local raw_new raw_old old_only path target
    local new_files old_files obsolete_files retained_files affected_files existing_files
    local live_mutable_raw live_mutable_files

    [[ -n "${UPDATE_TRANSACTION_DIR}" && -d "${UPDATE_TRANSACTION_DIR}" ]] \
        || Show 1 "The update transaction was not initialized."

    raw_new="${UPDATE_TRANSACTION_DIR}/new-files.raw"
    raw_old="${UPDATE_TRANSACTION_DIR}/old-files.raw"
    new_files="${UPDATE_TRANSACTION_DIR}/new-files.list"
    old_files="${UPDATE_TRANSACTION_DIR}/old-files.list"
    old_only="${UPDATE_TRANSACTION_DIR}/old-only-files.list"
    obsolete_files="${UPDATE_TRANSACTION_DIR}/obsolete-files.list"
    retained_files="${UPDATE_TRANSACTION_DIR}/retained-files.list"
    affected_files="${UPDATE_TRANSACTION_DIR}/affected-files.list"
    existing_files="${UPDATE_TRANSACTION_DIR}/existing-files.list"
    live_mutable_raw="${UPDATE_TRANSACTION_DIR}/live-mutable.raw"
    live_mutable_files="${UPDATE_TRANSACTION_DIR}/live-mutable.list"

    find "${SYSROOT_DIR}" \( -type f -o -type l \) -printf '%P\n' > "${raw_new}" \
        || Show 1 "Failed to enumerate the new release payload."
    printf '%s\n' 'usr/bin/6dainas-uninstall' 'var/lib/6dainas-os/manifest' >> "${raw_new}"
    canonicalize_release_paths "${raw_new}" "${new_files}"

    if [[ -f /var/lib/6dainas-os/manifest ]]; then
        cp /var/lib/6dainas-os/manifest "${raw_old}" \
            || Show 1 "Failed to read the installed release manifest."
    else
        : > "${raw_old}"
    fi
    canonicalize_release_paths "${raw_old}" "${old_files}"

    comm -23 "${old_files}" "${new_files}" > "${old_only}"
    : > "${obsolete_files}"
    : > "${retained_files}"
    while IFS= read -r path; do
        if is_immutable_release_path "${path}"; then
            printf '%s\n' "${path}" >> "${obsolete_files}"
        else
            printf '%s\n' "${path}" >> "${retained_files}"
        fi
    done < "${old_only}"

    : > "${live_mutable_raw}"
    if [[ -d /etc/6dainas-os ]]; then
        find /etc/6dainas-os \( -type f -o -type l \) \
            -printf 'etc/6dainas-os/%P\n' >> "${live_mutable_raw}"
    fi
    if [[ -d /var/lib/6dainas-os/db ]]; then
        find /var/lib/6dainas-os/db \( -type f -o -type l \) \
            -printf 'var/lib/6dainas-os/db/%P\n' >> "${live_mutable_raw}"
    fi
    list_service_databases >> "${live_mutable_raw}"
    while IFS= read -r path; do
        case "${path}" in
            etc/6dainas-os/*.sample) printf '%s\n' "${path%.sample}" >> "${live_mutable_raw}" ;;
        esac
    done < "${new_files}"
    canonicalize_release_paths "${live_mutable_raw}" "${live_mutable_files}"

    LC_ALL=C sort -u "${new_files}" "${retained_files}" > "${UPDATE_TRANSACTION_DIR}/new-manifest"
    LC_ALL=C sort -u "${new_files}" "${obsolete_files}" "${live_mutable_files}" > "${affected_files}"
    : > "${existing_files}"
    while IFS= read -r path; do
        target="/${path}"
        if [[ -d "${target}" && ! -L "${target}" ]]; then
            Show 1 "Release path conflicts with an existing directory: ${target}"
        fi
        if [[ -e "${target}" || -L "${target}" ]]; then
            printf '%s\n' "${path}" >> "${existing_files}"
        fi
    done < "${affected_files}"

    tar -cpf "${UPDATE_TRANSACTION_DIR}/payload-backup.tar" -C / -T "${existing_files}" \
        || Show 1 "Failed to snapshot the installed release payload."
    (
        cd "${UPDATE_TRANSACTION_DIR}"
        sha256sum payload-backup.tar > payload-backup.sha256
        sha256sum --check --status payload-backup.sha256
    ) || Show 1 "Failed to verify the release rollback snapshot."

    set_transaction_phase PREPARED \
        || Show 1 "Failed to persist the prepared update phase."
    sync -f "${UPDATE_TRANSACTION_DIR}/payload-backup.tar" 2>/dev/null || sync
    UPDATE_PAYLOAD_ROLLBACK_ARMED=1
    set_transaction_phase MUTATING \
        || Show 1 "Failed to arm the mutating update phase."
}

remove_obsolete_release_files() {
    local path target
    while IFS= read -r path; do
        [[ -z "${path}" ]] && continue
        validate_release_path "${path}" || return 1
        target="/${path}"
        if [[ -d "${target}" && ! -L "${target}" ]]; then
            return 1
        fi
        rm -f -- "${target}" || return 1
    done < "${UPDATE_TRANSACTION_DIR}/obsolete-files.list"
}

# Databases of the services that run as their own users and keep them in
# their own directories (#24). Only the database files: the user service's
# per-user folders are not part of the snapshot.
readonly SERVICE_STATE_DIRS=(var/lib/6dainas-os/user-service var/lib/6dainas-os/message-bus)

list_service_databases() {
    local dir
    for dir in "${SERVICE_STATE_DIRS[@]}"; do
        [[ -d "/${dir}" && ! -L "/${dir}" ]] || continue
        find "/${dir}" -maxdepth 1 -type f -name '*.db*' -printf "${dir}/%P\n" || return 1
    done
}

remove_files_created_during_update() {
    local existing="${UPDATE_TRANSACTION_DIR}/existing-files.list"
    local current="${UPDATE_TRANSACTION_DIR}/live-after-update.list"
    local created="${UPDATE_TRANSACTION_DIR}/created-during-update.list"
    local dir path target

    [[ -f "${existing}" ]] || return 1
    : > "${current}"
    for dir in etc/6dainas-os var/lib/6dainas-os/db; do
        [[ -d "/${dir}" && ! -L "/${dir}" ]] || continue
        find "/${dir}" \( -type f -o -type l \) -printf "${dir}/%P\n" >> "${current}" || return 1
    done
    list_service_databases >> "${current}" || return 1
    comm -23 <(LC_ALL=C sort -u "${current}") <(LC_ALL=C sort -u "${existing}") > "${created}" || return 1

    while IFS= read -r path; do
        [[ -z "${path}" ]] && continue
        validate_release_path "${path}" || return 1
        target="/${path}"
        [[ -d "${target}" && ! -L "${target}" ]] && return 1
        rm -f -- "${target}" || return 1
    done < "${created}"
}

# Hands the state shared with the services that run as their own users (#24)
# back to root. Runs after the previous release's files are back, with the
# managed services stopped.
undo_service_users() {
    local dir name
    # Without this, an older release (which runs these services as root) can't
    # start: with fs.protected_regular=2, the default on Debian and Ubuntu, not
    # even root may reopen another user's file in a sticky shared directory.
    # A release with its own service users sets both directories up again at start.
    for dir in /run/6dainas-os /var/log/6dainas-os; do
        [[ -d "${dir}" && ! -L "${dir}" ]] || continue
        chown -R -h root:root "${dir}" || return 1
        chmod 00755 "${dir}" || return 1 # five digits: also clears setgid
    done
    [[ ! -e /usr/share/6dainas-os/shell/prepare-service-user.sh ]] || return 0
    # The older release looks for the per-user folders in the data directory.
    for dir in /var/lib/6dainas-os/user-service/files/*; do
        name="${dir##*/}"
        [[ "${name}" =~ ^[0-9]+$ && -d "${dir}" && ! -L "${dir}" ]] || continue
        [[ ! -e "/var/lib/6dainas-os/${name}" && ! -L "/var/lib/6dainas-os/${name}" ]] || continue
        mv -T -- "${dir}" "/var/lib/6dainas-os/${name}" || return 1
        chown -R -h root:root "/var/lib/6dainas-os/${name}" || return 1
    done
}

rollback_release_payload() {
    local path target
    [[ -n "${UPDATE_TRANSACTION_DIR}" && -d "${UPDATE_TRANSACTION_DIR}" ]] || return 1
    (
        cd "${UPDATE_TRANSACTION_DIR}"
        sha256sum --check --status payload-backup.sha256
    ) || return 1
    set_transaction_phase ROLLING_BACK || return 1

    while IFS= read -r path; do
        [[ -z "${path}" ]] && continue
        validate_release_path "${path}" || return 1
        target="/${path}"
        if [[ -d "${target}" && ! -L "${target}" ]]; then
            return 1
        fi
        rm -f -- "${target}" || return 1
    done < "${UPDATE_TRANSACTION_DIR}/affected-files.list"

    # Migration and setup scripts may create live configuration or database
    # files that did not exist when the snapshot was taken. The managed
    # services are stopped for the whole transaction, so anything new in these
    # directories came from this update and is removed with it.
    remove_files_created_during_update || return 1

    tar -xpf "${UPDATE_TRANSACTION_DIR}/payload-backup.tar" -C / || return 1
    undo_service_users || return 1
    set_transaction_phase ROLLED_BACK || return 1
    return 0
}

safe_remove_transaction_dir() {
    if [[ -n "${UPDATE_TRANSACTION_DIR}" && \
          "${UPDATE_TRANSACTION_DIR}" == "${UPDATE_TRANSACTION_ROOT}"/txn-* && \
          -d "${UPDATE_TRANSACTION_DIR}" ]]; then
        rm -rf -- "${UPDATE_TRANSACTION_DIR}"
    fi
    UPDATE_TRANSACTION_DIR=""
}

recover_stale_update_transactions() {
    local transaction phase service recovery_ok
    local -a stale_transactions=()

    [[ -d "${UPDATE_TRANSACTION_ROOT}" ]] || return 0
    shopt -s nullglob
    stale_transactions=("${UPDATE_TRANSACTION_ROOT}"/txn-*)
    shopt -u nullglob

    for transaction in "${stale_transactions[@]}"; do
        [[ -d "${transaction}" ]] || continue
        UPDATE_TRANSACTION_DIR="${transaction}"
        phase=$(cat "${transaction}/phase" 2>/dev/null || true)

        # A directory without a complete state descriptor predates mutation
        # and can be discarded. All mutating phases require the descriptor.
        if [[ -z "${phase}" ]]; then
            safe_remove_transaction_dir
            continue
        fi
        if [[ "${phase}" == COMMITTED ]]; then
            safe_remove_transaction_dir
            continue
        fi
        load_transaction_service_state \
            || Show 1 "Cannot recover incomplete update transaction ${transaction}."

        Show 2 "Recovering interrupted update transaction ${transaction##*/} (${phase})..."
        recovery_ok=1
        case "${phase}" in
            INITIALIZED|PREPARED)
                ;;
            MUTATING|ROLLING_BACK)
                for service in "${SIXDAINAS_UPDATE_SERVICES[@]}"; do
                    systemctl stop "${service}" 2>/dev/null || true
                done
                rollback_release_payload || recovery_ok=0
                systemctl daemon-reload 2>/dev/null || recovery_ok=0
                ;;
            ROLLED_BACK)
                systemctl daemon-reload 2>/dev/null || recovery_ok=0
                ;;
            *) recovery_ok=0 ;;
        esac

        if [[ ${recovery_ok} -eq 1 ]]; then
            restore_previously_active_services 0 || recovery_ok=0
            restore_unit_file_states 0 || recovery_ok=0
            verify_gateway_http_health 5 || recovery_ok=0
        fi
        if [[ ${recovery_ok} -eq 1 ]]; then
            safe_remove_transaction_dir
            Show 0 "Interrupted update recovered."
        else
            for service in "${SIXDAINAS_UPDATE_SERVICES[@]}"; do
                systemctl stop "${service}" 2>/dev/null || true
            done
            Show 1 "Interrupted update recovery failed; services remain stopped. Transaction: ${transaction}"
        fi
    done
}

commit_release_transaction() {
    PENDING_MANIFEST_PATH="/var/lib/6dainas-os/manifest.new.$$"
    install -Dm644 "${UPDATE_TRANSACTION_DIR}/new-manifest" "${PENDING_MANIFEST_PATH}" \
        || Show 1 "Failed to stage the new release manifest."
    mv -f -- "${PENDING_MANIFEST_PATH}" /var/lib/6dainas-os/manifest \
        || Show 1 "Failed to commit the new release manifest."
    PENDING_MANIFEST_PATH=""
    sync -f /var/lib/6dainas-os/manifest 2>/dev/null || sync
    set_transaction_phase COMMITTED \
        || Show 1 "Failed to persist the committed update phase."
    UPDATE_PAYLOAD_ROLLBACK_ARMED=0
    UPDATE_RECOVERY_ARMED=0
    UPDATE_RELEASE_COMMITTED=1
    safe_remove_transaction_dir
}

promote_upgrade_log_after_release_commit() {
    local previous_log="${upgradeFile}"

    [[ "${previous_log}" != "${PERMANENT_UPGRADE_LOG}" ]] || return 0
    install -d -m 0755 "${PERMANENT_UPGRADE_LOG%/*}" || return 1
    touch "${PERMANENT_UPGRADE_LOG}" || return 1
    if [[ -s "${previous_log}" ]]; then
        tee -a "${PERMANENT_UPGRADE_LOG}" < "${previous_log}" >/dev/null \
            || return 1
    fi
    upgradeFile="${PERMANENT_UPGRADE_LOG}"
}

provision_security_after_release_commit() {
    local provision_status

    Show 2 "Provisioning Cyber Attack Map security sensors..."
    if "${SECURITY_PROVISIONER_PATH}"; then
        Show 0 "Cyber Attack Map security sensor provisioning completed"
        return 0
    else
        provision_status=$?
    fi

    # The OS payload is already healthy and durably committed at this point.
    # The security provisioner owns a separate transaction which restores its
    # previous sensor state on failure, so never re-arm or enter OS rollback.
    Show 3 "6DAiNAS-OS update partial success: the OS is installed and healthy, but security sensor provisioning failed (exit ${provision_status})."
    Show 3 "Cyber Attack Map sensors are not reported ready. Retry command: ${SECURITY_PROVISIONER_RETRY_COMMAND}"
    return "${provision_status}"
}

provision_ai_after_release_commit() {
    local provision_status

    Show 2 "Provisioning the loopback-only 6D AI CPU runtime and compact local model..."
    if "${AI_PROVISIONER_PATH}" --mode update; then
        Show 0 "6D AI local CPU runtime provisioning completed"
        return 0
    else
        provision_status=$?
    fi

    # Like security sensor provisioning, local AI owns a post-commit feature
    # transaction. Never roll back a healthy OS because the registry, storage,
    # RAM, or unsupported armv7 hardware kept this optional feature offline.
    Show 3 "6DAiNAS-OS update partial success: the OS is installed and healthy, but local AI provisioning is pending (exit ${provision_status})."
    Show 3 "Copilot will report offline/model-missing. Retry command: ${AI_RETRY_COMMAND}"
    return "${provision_status}"
}

###############################################################################
# FUNCTIONS                                                                   #
###############################################################################

# Installs mergerfs, which joins disks into one storage pool (#201), from the
# distribution's packages. Pools are optional: without it everything else
# works, so a failure is only reported.
Install_Mergerfs() {
    local apt=(env DEBIAN_FRONTEND=noninteractive apt-get -y -q -o DPkg::Lock::Timeout=60)
    ${sudo_cmd} which mount.mergerfs >/dev/null 2>&1 && return 0
    Show 2 "Installing mergerfs for storage pools..."
    if command -v apt-get >/dev/null 2>&1; then
        ${sudo_cmd} "${apt[@]}" install mergerfs \
            || { ${sudo_cmd} "${apt[@]}" update && ${sudo_cmd} "${apt[@]}" install mergerfs; } \
            || true
    fi
    if ${sudo_cmd} which mount.mergerfs >/dev/null 2>&1; then
        Show 0 "mergerfs installed."
    else
        Show 3 "mergerfs could not be installed, so storage pools are unavailable. Install the mergerfs package to use them."
    fi
}

# 1 Check Arch
Check_Arch() {
    [[ "${SIXDAINAS_VERSION}" =~ ^v[0-9]+\.[0-9]+\.[0-9]+([.-][0-9A-Za-z][0-9A-Za-z.-]*)?$ ]] \
        || Show 1 "Invalid 6DAiNAS-OS release version: ${SIXDAINAS_VERSION}"
    case $UNAME_M in
    aarch64 | arm64)
        TARGET_ARCH="arm64"
        ;;
    riscv64)
        Show 1 "RISC-V release artifacts are not published yet."
        ;;
    x86_64 | amd64)
        TARGET_ARCH="amd64"
        ;;
    *armv7*)
        TARGET_ARCH="arm-7"
        ;;
    *)
        Show 1 "Aborted, unsupported or unknown architecture: $UNAME_M"
        exit 1
        ;;
    esac
    Show 0 "Your hardware architecture is : $UNAME_M"
    SIXDAINAS_PACKAGES=(
        "${SIXDAINAS_DOWNLOAD_DOMAIN}${SIXDAINAS_VERSION}/linux-${TARGET_ARCH}-6dainas-gateway-${SIXDAINAS_VERSION}.tar.gz"
        "${SIXDAINAS_DOWNLOAD_DOMAIN}${SIXDAINAS_VERSION}/linux-${TARGET_ARCH}-6dainas-message-bus-${SIXDAINAS_VERSION}.tar.gz"
        "${SIXDAINAS_DOWNLOAD_DOMAIN}${SIXDAINAS_VERSION}/linux-${TARGET_ARCH}-6dainas-user-service-${SIXDAINAS_VERSION}.tar.gz"
        "${SIXDAINAS_DOWNLOAD_DOMAIN}${SIXDAINAS_VERSION}/linux-${TARGET_ARCH}-6dainas-local-storage-${SIXDAINAS_VERSION}.tar.gz"
        "${SIXDAINAS_DOWNLOAD_DOMAIN}${SIXDAINAS_VERSION}/linux-${TARGET_ARCH}-6dainas-app-management-${SIXDAINAS_VERSION}.tar.gz"
        "${SIXDAINAS_DOWNLOAD_DOMAIN}${SIXDAINAS_VERSION}/linux-${TARGET_ARCH}-6dainas-core-api-${SIXDAINAS_VERSION}.tar.gz"
        "${SIXDAINAS_DOWNLOAD_DOMAIN}${SIXDAINAS_VERSION}/linux-${TARGET_ARCH}-6dainas-cli-${SIXDAINAS_VERSION}.tar.gz"
        "${SIXDAINAS_DOWNLOAD_DOMAIN}${SIXDAINAS_VERSION}/linux-${TARGET_ARCH}-6dainas-rclone-${SIXDAINAS_VERSION}.tar.gz"
        "${SIXDAINAS_DOWNLOAD_DOMAIN}${SIXDAINAS_VERSION}/linux-all-6dainas-${SIXDAINAS_VERSION}.tar.gz"
    )
}

# Prints "<sha256>  <name>" for one package from a sha256sum manifest. Entries
# may be written as "name", "./name", "*name" (binary mode) or "dir/name";
# only the file name is compared and only a 64-hex-digit hash is accepted.
checksum_line_for() {
    local manifest="$1" name="$2" hash file
    while read -r hash file; do
        file="${file#\*}"
        file="${file##*/}"
        if [[ "${file}" == "${name}" && "${hash}" =~ ^[0-9a-f]{64}$ ]]; then
            printf '%s  %s\n' "${hash}" "${name}"
            return 0
        fi
    done < "${manifest}"
    return 1
}

# Verifies <signature file> (base64 Ed25519 signature, as published next to
# checksums.txt) over <file> with RELEASE_SIGNING_PUBKEY. Needs OpenSSL 3
# (pkeyutl -rawin).
verify_release_signature() { # <file> <signature file>
    local dir rc=1
    dir="$(mktemp -d)"
    printf -- '-----BEGIN PUBLIC KEY-----\n%s\n-----END PUBLIC KEY-----\n' "${RELEASE_SIGNING_PUBKEY}" > "${dir}/key.pem"
    if base64 -d < "$2" > "${dir}/sig.bin" 2>/dev/null; then
        openssl pkeyutl -verify -pubin -inkey "${dir}/key.pem" -rawin \
            -in "$1" -sigfile "${dir}/sig.bin" >/dev/null 2>&1 && rc=0
    fi
    rm -rf "${dir}"
    return "${rc}"
}

# True when rclone version $1 is at least $2 ("v1.75.2"; a "-beta..." suffix
# on $1 is ignored). False when $1 is not a version at all.
rclone_version_at_least() {
    local have="${1#v}" want="${2#v}"
    have="${have%%-*}"
    [[ "${have}" =~ ^[0-9]+(\.[0-9]+)*$ && "${want}" =~ ^[0-9]+(\.[0-9]+)*$ ]] || return 1
    [[ "$(printf '%s\n%s\n' "${want}" "${have}" | sort -V | head -n 1)" == "${want}" ]]
}

# Installs the rclone bundled with the release (build/rclone) as ${RCLONE_BIN}.
# It runs before anything else on the system changes, so a bad package stops
# the install with nothing modified. An rclone at ${RCLONE_BIN} that is at
# least as new is kept, and rclone binaries elsewhere are never touched. The
# new binary is staged next to the old one and renamed over it, so there is
# never a moment without a working rclone.
Install_Rclone() {
    local bundled="${BUILD_DIR}/rclone/rclone" bundled_version="" current_version="" staged
    if [[ ! -e "${BUILD_DIR}/rclone" ]]; then
        Show 3 "This build has no bundled rclone; leaving ${RCLONE_BIN} as it is."
        return 0
    fi
    bundled_version="$(head -n 1 "${BUILD_DIR}/rclone/VERSION" 2>/dev/null || true)"
    if [[ ! -f "${bundled}" || ! "${bundled_version}" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
        Show 1 "The bundled rclone package is incomplete; nothing has been changed."
    fi
    if [[ -x "${RCLONE_BIN}" ]]; then
        current_version="$(timeout 20 "${RCLONE_BIN}" version 2>/dev/null | awk 'NR == 1 {print $2}' || true)"
        if rclone_version_at_least "${current_version}" "${bundled_version}"; then
            Show 0 "rclone ${current_version} is already installed (bundled: ${bundled_version}); keeping it."
            return 0
        fi
    fi
    Show 2 "Installing rclone ${bundled_version} as ${RCLONE_BIN}${current_version:+ (replacing ${current_version})}..."
    staged="$(dirname "${RCLONE_BIN}")/.rclone.new.$$"
    ${sudo_cmd} install -m 0755 "${bundled}" "${staged}" \
        || Show 1 "Failed to stage rclone; nothing has been changed."
    if ! ${sudo_cmd} mv -f "${staged}" "${RCLONE_BIN}"; then
        ${sudo_cmd} rm -f "${staged}"
        Show 1 "Failed to install rclone; ${RCLONE_BIN} is unchanged."
    fi
    Show 0 "rclone ${bundled_version} installed."
}

# With a release signing key built in, checksums.txt must carry a valid
# signature (checksums.txt.sig) or nothing is installed. Without one (until
# the project's key is configured) only the checksums are checked.
verify_release_checksums() { # <checksums file> <signature url>
    if [[ -z "${RELEASE_SIGNING_PUBKEY}" ]]; then
        Show 3 "This installer has no release signing key yet; package checksums are verified, the release signature is not."
        return 0
    fi
    command -v openssl >/dev/null 2>&1 \
        || Show 1 "openssl is needed to verify the release signature; nothing has been changed."
    openssl pkeyutl -help 2>&1 | grep -q -- '-rawin' \
        || Show 1 "OpenSSL 3 or newer is needed to verify the release signature; nothing has been changed."
    ${sudo_cmd} curl --fail --silent --show-error --location --retry 3 \
        --proto '=https' --tlsv1.2 -o "$1.sig" "$2" \
        || Show 1 "This release has no signature ($2); refusing to install it."
    verify_release_signature "$1" "$1.sig" \
        || Show 1 "The release signature does not match checksums.txt; refusing to install it."
    Show 0 "Release signature verified."
}

download_and_verify_packages() {
    local checksum_file="checksums.txt"
    local checksum_url="${SIXDAINAS_DOWNLOAD_DOMAIN}${SIXDAINAS_VERSION}/${checksum_file}"
    local package package_name checksum_line

    Show 2 "Downloading release checksum manifest..."
    ${sudo_cmd} curl --fail --silent --show-error --location --retry 3 \
        --proto '=https' --tlsv1.2 -o "${checksum_file}" "${checksum_url}" \
        || Show 1 "Failed to download release checksum manifest"
    verify_release_checksums "${checksum_file}" "${checksum_url}.sig"
    CHECKSUM_FILE="$(realpath "${checksum_file}")"

    for package in "${SIXDAINAS_PACKAGES[@]}"; do
        package_name="${package##*/}"
        Show 2 "Downloading ${package_name}..."
        ${sudo_cmd} curl --fail --silent --show-error --location --retry 3 \
            --proto '=https' --tlsv1.2 -o "${package_name}" "${package}" \
            || Show 1 "Failed to download ${package_name}"

        checksum_line=$(checksum_line_for "${checksum_file}" "${package_name}" || true)
        [[ -n "${checksum_line}" ]] || Show 1 "No checksum published for ${package_name}"
        printf '%s\n' "${checksum_line}" | sha256sum --check --status \
            || Show 1 "Checksum verification failed for ${package_name}"
    done
}

# Download And Install CasaOS
DownloadAndInstallCasaOS() {

    local release_provisioner ai_release_file security_pending ai_pending

    if [ -z "${BUILD_DIR}" ]; then

        ${sudo_cmd} install -d -m 0755 -o root -g root "${TMP_ROOT}" || Show 1 "Failed to create temporary directory"
        TMP_DIR=$(${sudo_cmd} mktemp -d -p "${TMP_ROOT}" || Show 1 "Failed to create temporary directory")

        pushd "${TMP_DIR}" >/dev/null

        download_and_verify_packages

        for PACKAGE_FILE in linux-*.tar.gz; do
            Show 2 "Extracting ${PACKAGE_FILE}..."
            ${sudo_cmd} tar zxf "${PACKAGE_FILE}" || Show 1 "Failed to extract package"
        done

        BUILD_DIR=$(realpath -e "${TMP_DIR}"/build || Show 1 "Failed to find build directory")

        popd >/dev/null
    fi

    SYSROOT_DIR=$(realpath -e "${BUILD_DIR}"/sysroot || Show 1 "Failed to find sysroot directory")
    [[ -s "${SYSROOT_DIR}/var/lib/6dainas-os/www/ui-v2/index.html" ]] \
        || Show 1 "Release is incomplete: UI 2.0 is missing."
    [[ -x "${SYSROOT_DIR}/usr/bin/6dainas" ]] \
        || Show 1 "Release is incomplete: core backend is missing."
    grep -q '^\[security\]$' "${SYSROOT_DIR}/etc/6dainas-os/casaos.conf.sample" \
        || Show 1 "Release is incomplete: security backend defaults are missing."
    grep -q '^\[copilot\]$' "${SYSROOT_DIR}/etc/6dainas-os/casaos.conf.sample" \
        || Show 1 "Release is incomplete: Copilot backend defaults are missing."
    awk '$0 == "[copilot]" { in_copilot=1; next }
         /^\[/ { in_copilot=0 }
         in_copilot && $0 == "Enabled = true" { found=1 }
         END { exit !found }' "${SYSROOT_DIR}/etc/6dainas-os/casaos.conf.sample" \
        || Show 1 "Release is incomplete: Copilot is not enabled by default."
    grep -Fq 'Endpoint = http://127.0.0.1:11435' "${SYSROOT_DIR}/etc/6dainas-os/casaos.conf.sample" \
        || Show 1 "Release is incomplete: Copilot is not wired to the managed loopback runtime."
    grep -Fq 'Model = qwen3:0.6b' "${SYSROOT_DIR}/etc/6dainas-os/casaos.conf.sample" \
        || Show 1 "Release is incomplete: Copilot model default is missing."
    for release_provisioner in \
        "${SECURITY_PROVISIONER_PATH}" \
        "${SECURITY_PROVISIONER_IMPLEMENTATION_PATH}"; do
        [[ -f "${SYSROOT_DIR}${release_provisioner}" && \
           ! -L "${SYSROOT_DIR}${release_provisioner}" && \
           -x "${SYSROOT_DIR}${release_provisioner}" ]] \
            || Show 1 "Release is incomplete: security provisioner is missing, non-regular, or not executable (${release_provisioner})."
        bash -n "${SYSROOT_DIR}${release_provisioner}" \
            || Show 1 "Release is incomplete: security provisioner has invalid shell syntax (${release_provisioner})."
    done
    for ai_release_file in \
        "${AI_PROVISIONER_PATH}" \
        "${AI_PROVISIONER_IMPLEMENTATION_PATH}" \
        "${AI_RUNTIME_PATH}"; do
        [[ -f "${SYSROOT_DIR}${ai_release_file}" && \
           ! -L "${SYSROOT_DIR}${ai_release_file}" && \
           -x "${SYSROOT_DIR}${ai_release_file}" ]] \
            || Show 1 "Release is incomplete: AI runtime file is missing, non-regular, or not executable (${ai_release_file})."
        bash -n "${SYSROOT_DIR}${ai_release_file}" \
            || Show 1 "Release is incomplete: AI runtime file has invalid shell syntax (${ai_release_file})."
    done
    [[ -f "${SYSROOT_DIR}/usr/share/6dainas-os/ai/ollama-pins.env" && \
       ! -L "${SYSROOT_DIR}/usr/share/6dainas-os/ai/ollama-pins.env" ]] \
        || Show 1 "Release is incomplete: AI runtime pin file is missing or unsafe."
    grep -Fq 'SIXDAINAS_OLLAMA_AMD64_DIGEST="sha256:98c19ced6600f2924e80b92d701cd867d8f7ef0c4dde516c619484e31e47f103"' \
        "${SYSROOT_DIR}/usr/share/6dainas-os/ai/ollama-pins.env" \
        || Show 1 "Release is incomplete: pinned amd64 Ollama image is missing."
    grep -Fq 'SIXDAINAS_OLLAMA_ARM64_DIGEST="sha256:669d630dea3baf232ed3f9fbf6780f8d440a780c70c940445a871853591b4a66"' \
        "${SYSROOT_DIR}/usr/share/6dainas-os/ai/ollama-pins.env" \
        || Show 1 "Release is incomplete: pinned arm64 Ollama image is missing."
    grep -Fq 'SIXDAINAS_OLLAMA_MODEL_DIGEST="sha256:7df6b6e09427a769808717c0a93cadc4ae99ed4eb8bf5ca557c90846becea435"' \
        "${SYSROOT_DIR}/usr/share/6dainas-os/ai/ollama-pins.env" \
        || Show 1 "Release is incomplete: pinned local AI model is missing."
    grep -Fq 'SIXDAINAS_OLLAMA_NETWORK="6dainas-ai-net"' \
        "${SYSROOT_DIR}/usr/share/6dainas-os/ai/ollama-pins.env" \
        || Show 1 "Release is incomplete: managed AI network pin is missing."
    [[ -f "${SYSROOT_DIR}/usr/lib/systemd/system/6dainas-ollama.service" && \
       ! -L "${SYSROOT_DIR}/usr/lib/systemd/system/6dainas-ollama.service" ]] \
        || Show 1 "Release is incomplete: managed Ollama systemd unit is missing or unsafe."
    [[ -f "${SYSROOT_DIR}/usr/bin/6dainas-ai-retry" && \
       ! -L "${SYSROOT_DIR}/usr/bin/6dainas-ai-retry" && \
       -x "${SYSROOT_DIR}/usr/bin/6dainas-ai-retry" ]] \
        || Show 1 "Release is incomplete: AI retry entrypoint is missing or not executable."
    [[ -f "${SYSROOT_DIR}${CASA_UNINSTALL_PATH}" && \
       ! -L "${SYSROOT_DIR}${CASA_UNINSTALL_PATH}" && \
       -x "${SYSROOT_DIR}${CASA_UNINSTALL_PATH}" ]] \
        || Show 1 "Release is incomplete: packaged uninstaller is missing or not executable."
    bash -n "${SYSROOT_DIR}${CASA_UNINSTALL_PATH}" \
        || Show 1 "Release is incomplete: packaged uninstaller has invalid shell syntax."

    # Capture the pre-update state before stopping anything. Arm recovery
    # first so a stop failure or interruption cannot strand a partial set.
    # The pinned rclone (#26) is staged and renamed into place before any
    # service stops. It is never downgraded, and the OS rollback does not
    # touch it: rclone stays a separately managed component.
    Install_Rclone

    capture_service_states
    initialize_release_transaction
    UPDATE_RECOVERY_ARMED=1

    for SERVICE in "${UPDATE_PREVIOUSLY_ACTIVE[@]}"; do
        Show 2 "Stopping ${SERVICE}..."
        if ! ${sudo_cmd} systemctl stop "${SERVICE}" 2>/dev/null; then
            Show 1 "Failed to stop required service ${SERVICE}."
        fi
        if ${sudo_cmd} systemctl is-active "${SERVICE}" >/dev/null 2>&1; then
            Show 1 "Required service ${SERVICE} is still active after stop."
        fi
    done

    # ── v0.6.0 path-rename migration ─────────────────────────────────────────
    # Same hook as install.sh — if legacy v0.5.x install is on disk, run the
    # 6dainas-migrate-paths script bundled in the release tarball to move
    # /etc/casaos /var/lib/casaos /var/run/casaos /var/log/casaos
    # /usr/share/casaos → /6dainas-os/ counterparts. Services must be stopped
    # first; the fail-closed transaction above has already done that and armed
    # recovery before changing the installed payload.
    # A run that stopped part-way (crash, power cut) leaves its marker behind,
    # and by then /etc/casaos may already be gone: resume it instead of
    # starting the new release on half-moved paths.
    MIGRATE_ARGS=()
    if [[ -s /var/lib/.6dainas-migration-in-progress ]]; then
        MIGRATE_ARGS=(--resume)
    fi
    if [[ ${#MIGRATE_ARGS[@]} -gt 0 || ( -d /etc/casaos && ! -L /etc/casaos ) ]]; then
        Show 2 "Detected v0.5.x install — running path-rename migration ${MIGRATE_ARGS[*]}..."
        MIGRATE_SCRIPT="${BUILD_DIR}/scripts/6dainas-migrate-paths.sh"
        if [[ ! -x "${MIGRATE_SCRIPT}" ]]; then
            Show 1 "Migration script not in build (${MIGRATE_SCRIPT}); refusing an unsafe upgrade."
        else
            if ! ${sudo_cmd} bash "${MIGRATE_SCRIPT}" "${MIGRATE_ARGS[@]}"; then
                Show 1 "Path-rename migration failed. See /var/log/6dainas-os-migration-*.log; the commands above finish or undo it, or re-run this script to resume."
            fi
            Show 0 "Migration complete."
        fi
    fi

    # Snapshot every release-owned target plus the live configs/databases that
    # version/setup scripts may touch. The old manifest remains installed until
    # service and HTTP health checks pass.
    create_release_transaction

    Show 2 "Installing 6DAiNAS-OS release payload..."
    ${sudo_cmd} cp -a --no-preserve=ownership "${SYSROOT_DIR}"/. / >> /dev/null \
        || Show 1 "Failed to install the 6DAiNAS-OS payload"
    remove_obsolete_release_files \
        || Show 1 "Failed to remove obsolete immutable release files."

    # The gateway, message bus and user service run as their own users (#24).
    # systemd resolves User= before it runs any ExecStartPre=, so the accounts
    # (and the shared runtime and log directories) must exist before those
    # services start.
    ${sudo_cmd} bash /usr/share/6dainas-os/shell/prepare-service-user.sh accounts \
        || Show 1 "Failed to create the 6DAiNAS-OS service accounts."

    SETUP_SCRIPT_DIR=$(realpath -e "${BUILD_DIR}"/scripts/setup/script.d || Show 1 "Failed to find setup script directory")
    prepare_masked_services_for_setup

    for SETUP_SCRIPT in "${SETUP_SCRIPT_DIR}"/*.sh; do
        Show 2 "Running setup step $(basename "${SETUP_SCRIPT}")..."
        ${sudo_cmd} bash "${SETUP_SCRIPT}" || Show 1 "Failed to run setup script"
    done
    
    # Reset Permissions
    UI_EVENTS_REG_SCRIPT=/etc/6dainas-os/start.d/register-ui-events.sh
    if [[ -f ${UI_EVENTS_REG_SCRIPT} ]]; then
        ${sudo_cmd} chmod +x $UI_EVENTS_REG_SCRIPT
    fi
    
    # The app store list in app-management.conf belongs to the user and is
    # left alone. The release's own catalog is installed as the default store
    # by 99-setup-appstore.sh.
    # Download into a unique temporary file and install atomically. This path
    # is part of the payload snapshot, so a later failure restores the old one.
    # Rclone is an optional separately managed component. An OS update must
    # never replace its binary or change its active/enabled policy.
    ${sudo_cmd} systemctl daemon-reload \
        || Show 1 "Failed to reload systemd after installing the release."
    for SERVICE in "${UPDATE_PREVIOUSLY_ACTIVE[@]}"; do
        Show 2 "Starting ${SERVICE}..."
        if ! ${sudo_cmd} systemctl start "${SERVICE}" >/dev/null 2>&1; then
            Show 1 "Failed to start required service ${SERVICE}."
        fi
        if ! ${sudo_cmd} systemctl is-active "${SERVICE}" >/dev/null 2>&1; then
            Show 1 "Required service ${SERVICE} is not active after update."
        fi
    done
    settle_report=$(verify_services_stay_up "${UPDATE_SERVICE_SETTLE_SECONDS:-5}" \
        "${UPDATE_PREVIOUSLY_ACTIVE[@]}") \
        || Show 1 "A required service did not stay up after the update: ${settle_report}"
    restore_unit_file_states 1 \
        || Show 1 "Failed to restore an administrator-defined unit-file policy."

    [[ -s /var/lib/6dainas-os/www/ui-v2/index.html ]] \
        || Show 1 "UI 2.0 health check failed: installed entry document is missing."
    verify_gateway_http_health 10 \
        || Show 1 "Gateway HTTP health check failed after the update."

    commit_release_transaction
    if ! promote_upgrade_log_after_release_commit; then
        echo "- NOTICE The committed OS is healthy, but the permanent update log could not be opened at ${PERMANENT_UPGRADE_LOG}." >&2
    fi
    security_pending=0
    ai_pending=0
    provision_security_after_release_commit || security_pending=1
    provision_ai_after_release_commit || ai_pending=1
    Install_Mergerfs

    # Both feature provisioners run only after the OS transaction is durably
    # committed and healthy. Their failure is truthful partial success, never
    # a false OS rollback/failure marker consumed by the API wrapper.
    if [[ ${security_pending} -eq 1 || ${ai_pending} -eq 1 ]]; then
        Show 0 "6DAiNAS-OS upgrade successfully (feature provisioning pending)"
    else
        Show 0 "6DAiNAS-OS upgrade successfully"
    fi
    # Keep the terminal marker consumed by the existing UI 1 update modal.
    Show 0 "CasaOS upgrade successfully"

    
}

###############################################################################
# Main                                                                        #
###############################################################################

#Usage
usage() {
    cat <<-EOF
		Usage: get.sh [options]
		Valid options are:
		    -p <builddir>           Specify build directory
		    -h                      Show this help message and exit
	EOF
    exit "$1"
}

while getopts ":p:h" arg; do
    case "$arg" in
    p)
        BUILD_DIR=$OPTARG
        ;;
    h)
        usage 0
        ;;
    *)
        usage 1
        ;;
    esac
done

# Serialize all manual/API update paths before network, package-manager, or
# filesystem side effects begin.
Require_Root
Acquire_Update_Lock
touch "$upgradeFile" 2>/dev/null || true
recover_stale_update_transactions

# Step 1: Check ARCH
Check_Arch

# Step 2: Fail before mutation if the existing OS is missing an updater tool.
Check_Updater_Prerequisites

# Configuration_Addons and Rclone provisioning belong to fresh installation.
# Re-running them during an OS update would mutate administrator policy outside
# the verified release transaction.

# Step 3: Download And Install 6DAiNAS-OS
DownloadAndInstallCasaOS
