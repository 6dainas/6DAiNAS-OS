#!/usr/bin/bash
#
#           6DAiNAS-OS Installer Script
#
#   GitHub: https://github.com/6DAiNAS/6DAiNAS-OS
#   Issues: https://github.com/6DAiNAS/6DAiNAS-OS/issues
#   Requires: bash, mv, rm, tr, grep, sed, curl/wget, tar, smartmontools, parted, ntfs-3g, net-tools
#
#   This script installs 6DAiNAS-OS to your system.
#   Usage:
#
#   	$ wget -qO- https://install.6dainas.cloud/ | bash
#   	  or
#   	$ curl -fsSL https://install.6dainas.cloud/ | bash
#
#   In automated environments, you may want to run as root.
#   If using curl, we recommend using the -fsSL flags.
#
#   This only work on  Linux systems. Please
#   open an issue if you notice any bugs.
#
clear
echo -e "\e[0m\c"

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
export DEBIAN_FRONTEND=noninteractive

set -e

###############################################################################
# GOLBALS                                                                     #
###############################################################################

((EUID)) && sudo_cmd="sudo"

# shellcheck source=/dev/null
source /etc/os-release

# SYSTEM REQUIREMENTS
readonly MINIMUM_DISK_SIZE_GB="5"
readonly MINIMUM_MEMORY="2048"
readonly MINIMUM_DOCER_VERSION="20"
# iproute2 (ip): the security sensor provisioner checks for it before it
# installs its own packages.
readonly CASA_DEPANDS_PACKAGE=('curl' 'openssl' 'smartmontools' 'parted' 'ntfs-3g' 'net-tools' 'udevil' 'samba' 'cifs-utils' 'util-linux' 'iproute2')
readonly CASA_DEPANDS_COMMAND=('curl' 'openssl' 'smartctl' 'parted' 'ntfs-3g' 'netstat' 'udevil' 'smbd' 'mount.cifs' 'flock' 'ip')

# SYSTEM INFO
PHYSICAL_MEMORY=$(LC_ALL=C free -m | awk '/Mem:/ { print $2 }')
readonly PHYSICAL_MEMORY

FREE_DISK_BYTES=$(LC_ALL=C df -P / | tail -n 1 | awk '{print $4}')
readonly FREE_DISK_BYTES

readonly FREE_DISK_GB=$((FREE_DISK_BYTES / 1024 / 1024))

LSB_DIST=$( ([ -n "${ID_LIKE}" ] && echo "${ID_LIKE}") || ([ -n "${ID}" ] && echo "${ID}"))
readonly LSB_DIST

UNAME_M="$(uname -m)"
readonly UNAME_M

UNAME_U="$(uname -s)"
readonly UNAME_U

readonly CASA_CONF_PATH=/etc/6dainas-os/gateway.ini
readonly CASA_UNINSTALL_PATH=/usr/bin/6dainas-uninstall
readonly SECURITY_SENSOR_PROVISIONER=/usr/share/6dainas-os/security/provision-security.sh
readonly AI_PROVISIONER=/usr/share/6dainas-os/ai/provision-ollama.sh
readonly AI_RETRY_COMMAND='sudo 6dainas-ai-retry'

# REQUIREMENTS CONF PATH
# Udevil
readonly UDEVIL_CONF_PATH=/etc/udevil/udevil.conf

# COLORS
readonly COLOUR_RESET='\e[0m'
readonly aCOLOUR=(
    '\e[38;5;154m' # green  	| Lines, bullets and separators
    '\e[1m'        # Bold white	| Main descriptions
    '\e[90m'       # Grey		| Credits
    '\e[91m'       # Red		| Update notifications Alert
    '\e[33m'       # Yellow		| Emphasis
)

readonly GREEN_LINE=" ${aCOLOUR[0]}─────────────────────────────────────────────────────$COLOUR_RESET"
readonly GREEN_BULLET=" ${aCOLOUR[0]}-$COLOUR_RESET"
readonly GREEN_SEPARATOR="${aCOLOUR[0]}:$COLOUR_RESET"

# 6DAINAS-OS VARIABLES
TARGET_ARCH=""
# Root-owned and not under /tmp: no other local user can create it first or
# swap a package between its check and its extraction (#37).
TMP_ROOT=/var/cache/6dainas-installer
SIXDAINAS_DOWNLOAD_DOMAIN="https://install.6dainas.cloud/releases/"
readonly DEFAULT_SIXDAINAS_VERSION="v0.6.0-beta.11"
SIXDAINAS_VERSION="${SIXDAINAS_VERSION:-${DEFAULT_SIXDAINAS_VERSION}}"
TEMP_MANIFEST=""
# Ed25519 key (base64 DER) that signs each release's checksums.txt; see
# installer/release-signing.pub and scripts/release/set-signing-key.sh.
# Empty until the project's release key is configured.
RELEASE_SIGNING_PUBKEY="MCowBQYDK2VwAyEASrrlgdobeW5f8ms7EtUPPVRrQ4Z9p6WbdBjf1QJSR4Q="
# rclone.service runs this binary; the release ships a pinned rclone for it.
RCLONE_BIN="/usr/bin/rclone"

cleanup_installer() {
    local status=$?
    trap - EXIT
    if [[ ${status} -ne 0 && ${INSTALL_RECOVERY_ARMED:-0} -eq 1 ]]; then
        # Let nothing interrupt the restore; if it is cut short anyway, the
        # transaction stays and the next install or update finishes it.
        trap '' INT TERM HUP
        set +e
        echo -e "${COLOUR_RESET}\nThe install failed; restoring the 6DAiNAS-OS that was installed before..." >&2
        if itx itx_undo "${INSTALL_TXN_DIR}"; then
            echo "The previous 6DAiNAS-OS was restored and its services restarted." >&2
        else
            echo "Restoring the previous 6DAiNAS-OS did not finish, so its services are stopped. Run this installer again to retry the restore. Saved files: ${INSTALL_TXN_DIR}" >&2
            status=70
        fi
        INSTALL_RECOVERY_ARMED=0
    fi
    if [[ -n "${TMP_DIR:-}" && "${TMP_DIR}" == "${TMP_ROOT}/"* && -d "${TMP_DIR}" ]]; then
        ${sudo_cmd} rm -rf -- "${TMP_DIR}"
    fi
    if [[ -n "${TEMP_MANIFEST}" && "${TEMP_MANIFEST}" == /tmp/6dainas-manifest-* && -f "${TEMP_MANIFEST}" ]]; then
        ${sudo_cmd} rm -f -- "${TEMP_MANIFEST}"
    fi
    if [[ ${INSTALL_LOCK_HELD:-0} -eq 1 ]]; then
        flock --unlock 9 2>/dev/null || true
        exec 9<&-
    fi
    exit "${status}"
}

trap 'onCtrlC' INT TERM HUP
trap cleanup_installer EXIT
onCtrlC() {
    echo -e "${COLOUR_RESET}"
    exit 1
}

###############################################################################
# Install transaction (#27)                                                   #
###############################################################################
# A reinstall or upgrade over an installed 6DAiNAS-OS stops every service and
# overwrites the release. Before anything changes, the files the new release
# will replace, the live configuration and the databases are saved to a
# transaction directory; if the install then fails, the EXIT trap puts them
# back and restarts what was running. The directory, its files and phases are
# the ones update.sh writes, under the same lock, so an install or update that
# was killed half-way (power cut, kill -9) is undone by the next run of either
# script. A first install or a v0.5 upgrade (handled by the path migration and
# its own --resume) has nothing to restore and is not wrapped.
readonly INSTALL_TXN_ROOT=/var/lib/6dainas-update/transactions
readonly INSTALL_LOCK_FILE=/run/lock/6dainas-update.lock
# Live state that migration and setup scripts may change; a file that appears
# here during the install is removed again on rollback.
readonly INSTALL_TXN_LIVE_DIRS=(etc/6dainas-os var/lib/6dainas-os/db)
readonly INSTALL_TXN_UNIT_STATES='enabled|enabled-runtime|disabled|masked|masked-runtime|static|indirect|generated|transient|alias|not-found'
INSTALL_TXN_DIR=""
INSTALL_RECOVERY_ARMED=0
INSTALL_LOCK_HELD=0

itx_valid_path() {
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

itx_canonicalize() { # <input> <output>
    local path
    : > "$2" || return 1
    while IFS= read -r path || [[ -n "${path}" ]]; do
        [[ -z "${path}" ]] && continue
        [[ "${path}" != /* ]] || path=${path#/}
        itx_valid_path "${path}" || { echo "Unsafe path in install transaction: ${path}" >&2; return 1; }
        printf '%s\n' "${path}" >> "$2" || return 1
    done < "$1"
    LC_ALL=C sort -u -o "$2" "$2"
}

itx_set_phase() { # <transaction> <phase>
    printf '%s\n' "$2" > "$1/phase.new.$$" || return 1
    mv -f -- "$1/phase.new.$$" "$1/phase" || return 1
    sync -f "$1/phase" 2>/dev/null || sync
}

# Records which services run and how each is enabled, then prints the new
# transaction directory.
itx_begin() {
    local dir service active state
    mkdir -p -m 0700 "${INSTALL_TXN_ROOT}" || return 1
    dir=$(mktemp -d "${INSTALL_TXN_ROOT}/txn-XXXXXXXX") || return 1
    chmod 0700 "${dir}" || return 1
    : > "${dir}/service-state.tsv" || return 1
    for service in "${SIXDAINAS_SERVICES[@]}"; do
        active=0
        systemctl is-active "${service}" >/dev/null 2>&1 && active=1
        state=$(systemctl is-enabled "${service}" 2>/dev/null || true)
        state=${state%%$'\n'*}
        state=${state:-not-found}
        if [[ ! "${state}" =~ ^(${INSTALL_TXN_UNIT_STATES})$ ]]; then
            echo "Unsupported unit-file state '${state}' for ${service}." >&2
            rm -rf -- "${dir}"
            return 1
        fi
        printf '%s\t%s\t%s\n' "${service}" "${active}" "${state}" >> "${dir}/service-state.tsv" || return 1
    done
    itx_set_phase "${dir}" INITIALIZED || return 1
    sync -f "${dir}/service-state.tsv" 2>/dev/null || sync
    printf '%s\n' "${dir}"
}

# Saves every file the release at <sysroot> will replace, plus the live
# configuration and databases, then marks the transaction MUTATING.
itx_snapshot() { # <transaction> <sysroot>
    local dir="$1" sysroot="$2" live path target
    find "${sysroot}" \( -type f -o -type l \) -printf '%P\n' > "${dir}/new-files.raw" || return 1
    printf '%s\n' 'var/lib/6dainas-os/manifest' >> "${dir}/new-files.raw"
    itx_canonicalize "${dir}/new-files.raw" "${dir}/new-files.list" || return 1

    : > "${dir}/live-mutable.raw"
    for live in "${INSTALL_TXN_LIVE_DIRS[@]}"; do
        [[ -d "/${live}" && ! -L "/${live}" ]] || continue
        find "/${live}" \( -type f -o -type l \) -printf "${live}/%P\n" >> "${dir}/live-mutable.raw" || return 1
    done
    itx_list_service_databases >> "${dir}/live-mutable.raw" || return 1
    while IFS= read -r path; do
        case "${path}" in
            etc/6dainas-os/*.sample) printf '%s\n' "${path%.sample}" >> "${dir}/live-mutable.raw" ;;
        esac
    done < "${dir}/new-files.list"
    itx_canonicalize "${dir}/live-mutable.raw" "${dir}/live-mutable.list" || return 1

    LC_ALL=C sort -u "${dir}/new-files.list" "${dir}/live-mutable.list" > "${dir}/affected-files.list" || return 1
    : > "${dir}/existing-files.list"
    while IFS= read -r path; do
        target="/${path}"
        if [[ -d "${target}" && ! -L "${target}" ]]; then
            echo "Release path conflicts with an existing directory: ${target}" >&2
            return 1
        fi
        if [[ -e "${target}" || -L "${target}" ]]; then
            printf '%s\n' "${path}" >> "${dir}/existing-files.list" || return 1
        fi
    done < "${dir}/affected-files.list"

    tar -cpf "${dir}/payload-backup.tar" -C / -T "${dir}/existing-files.list" || return 1
    ( cd "${dir}" && sha256sum payload-backup.tar > payload-backup.sha256 \
        && sha256sum --check --status payload-backup.sha256 ) || return 1
    itx_set_phase "${dir}" PREPARED || return 1
    sync -f "${dir}/payload-backup.tar" 2>/dev/null || sync
    itx_set_phase "${dir}" MUTATING
}

# Databases of the services that run as their own users and keep them in their
# own directories (#24). The per-user folders next to them are not saved.
itx_list_service_databases() {
    local dir
    for dir in var/lib/6dainas-os/user-service var/lib/6dainas-os/message-bus; do
        [[ -d "/${dir}" && ! -L "/${dir}" ]] || continue
        find "/${dir}" -maxdepth 1 -type f -name '*.db*' -printf "${dir}/%P\n" || return 1
    done
}

# Hands the state shared with those services back to root. Runs after the
# previous release's files are back, with the services stopped. The same step
# as undo_service_users in update.sh.
itx_undo_service_users() {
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

# Puts the saved files back: removes every file the release or the scripts
# wrote, then unpacks the snapshot.
itx_rollback_payload() { # <transaction>
    local dir="$1" live path target
    ( cd "${dir}" && sha256sum --check --status payload-backup.sha256 ) || return 1
    itx_set_phase "${dir}" ROLLING_BACK || return 1
    while IFS= read -r path; do
        [[ -z "${path}" ]] && continue
        itx_valid_path "${path}" || return 1
        target="/${path}"
        [[ -d "${target}" && ! -L "${target}" ]] && return 1
        rm -f -- "${target}" || return 1
    done < "${dir}/affected-files.list"

    : > "${dir}/live-after-install.list"
    for live in "${INSTALL_TXN_LIVE_DIRS[@]}"; do
        [[ -d "/${live}" && ! -L "/${live}" ]] || continue
        find "/${live}" \( -type f -o -type l \) -printf "${live}/%P\n" >> "${dir}/live-after-install.list" || return 1
    done
    itx_list_service_databases >> "${dir}/live-after-install.list" || return 1
    comm -23 <(LC_ALL=C sort -u "${dir}/live-after-install.list") \
        <(LC_ALL=C sort -u "${dir}/existing-files.list") > "${dir}/created-during-install.list" || return 1
    while IFS= read -r path; do
        [[ -z "${path}" ]] && continue
        itx_valid_path "${path}" || return 1
        target="/${path}"
        [[ -d "${target}" && ! -L "${target}" ]] && return 1
        rm -f -- "${target}" || return 1
    done < "${dir}/created-during-install.list"

    tar -xpf "${dir}/payload-backup.tar" -C / || return 1
    itx_undo_service_users || return 1
    itx_set_phase "${dir}" ROLLED_BACK
}

# Starts what ran before and puts back each unit's enabled/disabled/masked
# state.
itx_restore_services() { # <transaction>
    local dir="$1" service active state failed=0
    local -a was_active=()
    local -A unit_state=()
    while IFS=$'\t' read -r service active state; do
        [[ "${service}" =~ ^6dainas[a-z-]*\.service$ ]] || return 1
        [[ "${active}" == 0 || "${active}" == 1 ]] || return 1
        [[ "${state}" =~ ^(${INSTALL_TXN_UNIT_STATES})$ ]] || return 1
        unit_state["${service}"]="${state}"
        [[ "${active}" == 0 ]] || was_active+=("${service}")
    done < "${dir}/service-state.tsv"
    [[ ${#unit_state[@]} -gt 0 ]] || return 1

    for service in "${was_active[@]}"; do
        case "${unit_state[${service}]}" in
            masked) systemctl unmask "${service}" >/dev/null 2>&1 || failed=1 ;;
            masked-runtime) systemctl unmask --runtime "${service}" >/dev/null 2>&1 || failed=1 ;;
        esac
        systemctl start "${service}" >/dev/null 2>&1 || failed=1
        systemctl is-active "${service}" >/dev/null 2>&1 || failed=1
    done
    for service in "${!unit_state[@]}"; do
        state="${unit_state[${service}]}"
        case "${state}" in
            enabled)
                systemctl unmask "${service}" >/dev/null 2>&1 || true
                systemctl enable "${service}" >/dev/null 2>&1 || failed=1 ;;
            enabled-runtime)
                systemctl unmask --runtime "${service}" >/dev/null 2>&1 || true
                systemctl enable --runtime "${service}" >/dev/null 2>&1 || failed=1 ;;
            disabled)
                systemctl unmask "${service}" >/dev/null 2>&1 || true
                systemctl disable "${service}" >/dev/null 2>&1 || failed=1 ;;
            masked)
                systemctl disable "${service}" >/dev/null 2>&1 || true
                systemctl mask --force "${service}" >/dev/null 2>&1 || failed=1 ;;
            masked-runtime)
                systemctl disable "${service}" >/dev/null 2>&1 || true
                systemctl mask --runtime --force "${service}" >/dev/null 2>&1 || failed=1 ;;
            static|indirect|generated|transient|alias)
                systemctl disable "${service}" >/dev/null 2>&1 || true ;;
            not-found) ;;
        esac
    done
    return "${failed}"
}

itx_remove() { # <transaction>
    [[ "$1" == "${INSTALL_TXN_ROOT}"/txn-* && -d "$1" ]] || return 0
    rm -rf -- "$1"
}

# Undoes one transaction from whatever phase it reached. On success the
# transaction is removed; otherwise it is kept and the services stay stopped
# so nothing runs on a mixed release.
itx_undo() { # <transaction>
    local dir="$1" phase service ok=1
    phase=$(cat "${dir}/phase" 2>/dev/null || true)
    case "${phase}" in
        ""|COMMITTED) itx_remove "${dir}"; return 0 ;;
    esac
    [[ -f "${dir}/service-state.tsv" ]] || return 1
    for service in "${SIXDAINAS_SERVICES[@]}"; do
        systemctl stop "${service}" 2>/dev/null || true
    done
    case "${phase}" in
        INITIALIZED|PREPARED) ;;
        MUTATING|ROLLING_BACK)
            itx_rollback_payload "${dir}" || ok=0
            systemctl daemon-reload 2>/dev/null || ok=0 ;;
        ROLLED_BACK) systemctl daemon-reload 2>/dev/null || ok=0 ;;
        *) ok=0 ;;
    esac
    [[ ${ok} -eq 1 ]] && { itx_restore_services "${dir}" || ok=0; }
    if [[ ${ok} -eq 1 ]]; then
        itx_remove "${dir}"
        return 0
    fi
    for service in "${SIXDAINAS_SERVICES[@]}"; do
        systemctl stop "${service}" 2>/dev/null || true
    done
    return 1
}

itx_recover_stale() {
    local dir
    [[ -d "${INSTALL_TXN_ROOT}" ]] || return 0
    for dir in "${INSTALL_TXN_ROOT}"/txn-*; do
        [[ -d "${dir}" ]] || continue
        echo "Undoing an interrupted install or update (${dir##*/}, $(cat "${dir}/phase" 2>/dev/null || echo new))..." >&2
        itx_undo "${dir}" || { echo "Could not undo ${dir}." >&2; return 1; }
    done
}

itx_commit() { # <transaction>
    itx_set_phase "$1" COMMITTED || return 1
    itx_remove "$1"
}

readonly INSTALL_TXN_FUNCTIONS=(itx_valid_path itx_canonicalize itx_set_phase itx_begin
    itx_list_service_databases itx_undo_service_users
    itx_snapshot itx_rollback_payload itx_restore_services itx_remove itx_undo
    itx_recover_stale itx_commit)

# Runs one itx_* step as root. These steps read and write root-only files, so
# a non-root install hands them to sudo together with the values they use.
itx() {
    if ((EUID)); then
        ${sudo_cmd} bash -c "$(declare -p INSTALL_TXN_ROOT INSTALL_TXN_LIVE_DIRS \
            INSTALL_TXN_UNIT_STATES SIXDAINAS_SERVICES); $(declare -f "${INSTALL_TXN_FUNCTIONS[@]}"); \"\$@\"" itx "$@"
    else
        "$@"
    fi
}

# One install or update at a time: update.sh holds the same lock, and the
# stale-transaction recovery below must never undo a run that is still going.
Acquire_Install_Lock() {
    ${sudo_cmd} mkdir -p "${INSTALL_LOCK_FILE%/*}" \
        && ${sudo_cmd} touch "${INSTALL_LOCK_FILE}" \
        && ${sudo_cmd} chmod 0644 "${INSTALL_LOCK_FILE}" \
        || Show 1 "Failed to create the install lock ${INSTALL_LOCK_FILE}."
    exec 9<"${INSTALL_LOCK_FILE}" || Show 1 "Failed to open the install lock ${INSTALL_LOCK_FILE}."
    flock --nonblock 9 || Show 1 "Another 6DAiNAS-OS install or update is running; try again when it has finished."
    INSTALL_LOCK_HELD=1
}

Recover_Interrupted_Install() {
    itx itx_recover_stale \
        || Show 1 "An interrupted install or update could not be undone; 6DAiNAS-OS services are stopped. Its saved files are in ${INSTALL_TXN_ROOT}."
}

Begin_Install_Transaction() {
    [[ -f /var/lib/6dainas-os/manifest ]] || return 0
    [[ -s /var/lib/.6dainas-migration-in-progress ]] && return 0
    [[ -d /etc/casaos && ! -L /etc/casaos ]] && return 0
    INSTALL_TXN_DIR=$(itx itx_begin) || Show 1 "Failed to record the running services; nothing has been changed."
    INSTALL_RECOVERY_ARMED=1
}

Snapshot_Installed_Release() { # <sysroot>
    [[ ${INSTALL_RECOVERY_ARMED} -eq 1 ]] || return 0
    Show 2 "Saving the installed release so a failed install can be undone..."
    itx itx_snapshot "${INSTALL_TXN_DIR}" "$1" \
        || Show 1 "Failed to save the installed release; nothing has been changed and the services will be restarted."
}

# A service that crashes right after start can still read as active once, and
# Restart=always brings it straight back: require the same restart count after
# a short settle (as update.sh does, #53).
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

Commit_Install_Transaction() {
    local settle_report
    [[ ${INSTALL_RECOVERY_ARMED} -eq 1 ]] || return 0
    settle_report=$(verify_services_stay_up "${INSTALL_SERVICE_SETTLE_SECONDS:-5}" "${SIXDAINAS_SERVICES[@]}") \
        || Show 1 "A service did not stay up after the install: ${settle_report}"
    itx itx_commit "${INSTALL_TXN_DIR}" || Show 1 "Failed to finish the install transaction."
    INSTALL_RECOVERY_ARMED=0
    INSTALL_TXN_DIR=""
}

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
        echo -e "${aCOLOUR[2]}[$COLOUR_RESET${aCOLOUR[0]}  OK  $COLOUR_RESET${aCOLOUR[2]}]$COLOUR_RESET $2"
    # FAILED
    elif (($1 == 1)); then
        echo -e "${aCOLOUR[2]}[$COLOUR_RESET${aCOLOUR[3]}FAILED$COLOUR_RESET${aCOLOUR[2]}]$COLOUR_RESET $2"
        exit 1
    # INFO
    elif (($1 == 2)); then
        echo -e "${aCOLOUR[2]}[$COLOUR_RESET${aCOLOUR[0]} INFO $COLOUR_RESET${aCOLOUR[2]}]$COLOUR_RESET $2"
    # NOTICE
    elif (($1 == 3)); then
        echo -e "${aCOLOUR[2]}[$COLOUR_RESET${aCOLOUR[4]}NOTICE$COLOUR_RESET${aCOLOUR[2]}]$COLOUR_RESET $2"
    fi
}

Warn() {
    echo -e "${aCOLOUR[3]}$1$COLOUR_RESET"
}

GreyStart() {
    echo -e "${aCOLOUR[2]}\c"
}

ColorReset() {
    echo -e "$COLOUR_RESET\c"
}

# Clear Terminal
Clear_Term() {

    # Without an input terminal, there is no point in doing this.
    [[ -t 0 ]] || return

    # Printing terminal height - 1 newlines seems to be the fastest method that is compatible with all terminal types.
    lines=$(tput lines) i newlines
    local lines

    for ((i = 1; i < ${lines% *}; i++)); do newlines+='\n'; done
    echo -ne "\e[0m$newlines\e[H"

}

# Check file exists
exist_file() {
    if [ -e "$1" ]; then
        return 1
    else
        return 2
    fi
}

###############################################################################
# FUNCTIONS                                                                   #
###############################################################################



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

# Services to stop before install (includes old casaos names for upgrade path)
CASA_SERVICES=(
    "casaos-gateway.service"
    "casaos-message-bus.service"
    "casaos-user-service.service"
    "casaos-local-storage.service"
    "casaos-app-management.service"
    "casaos.service"
    "6dainas-gateway.service"
    "6dainas-message-bus.service"
    "6dainas-user-service.service"
    "6dainas-local-storage.service"
    "6dainas-app-management.service"
    "6dainas.service"
)

# Services to start/check after install (new names only)
SIXDAINAS_SERVICES=(
    "6dainas-gateway.service"
    "6dainas-message-bus.service"
    "6dainas-user-service.service"
    "6dainas-local-storage.service"
    "6dainas-app-management.service"
    "6dainas.service"
)

# 2 Check Distribution
Check_Distribution() {
    sType=0
    notice=""
    case $LSB_DIST in
    *debian*) ;;

    *ubuntu*) ;;

    *raspbian*) ;;

    *openwrt*)
        Show 1 "Aborted, OpenWrt cannot be installed using this script."
        exit 1
        ;;
    *alpine*)
        Show 1 "Aborted, Alpine installation is not yet supported."
        exit 1
        ;;
    *trisquel*) ;;

    *)
        sType=1
        notice="We have not tested it on this system and it may fail to install."
        ;;
    esac
    Show ${sType} "Your Linux Distribution is : ${LSB_DIST} ${notice}"

    if [[ ${sType} == 1 ]]; then
        select yn in "Yes" "No"; do
            case $yn in
            [yY][eE][sS] | [yY])
                Show 0 "Distribution check has been ignored."
                break
                ;;
            [nN][oO] | [nN])
                Show 1 "Already exited the installation."
                exit 1
                ;;
            esac
        done < /dev/tty # < /dev/tty is used to read the input from the terminal
    fi
}

# 3 Check OS
Check_OS() {
    if [[ $UNAME_U == *Linux* ]]; then
        Show 0 "Your System is : $UNAME_U"
    else
        Show 1 "This script is only for Linux."
        exit 1
    fi
}

# 4 Check Memory
Check_Memory() {
    if [[ "${PHYSICAL_MEMORY}" -lt "${MINIMUM_MEMORY}" ]]; then
        Show 1 "6DAiNAS-OS with security sensors requires at least 2GB physical memory."
        exit 1
    fi
    Show 0 "Memory capacity check passed."
}

# 5 Check Disk
Check_Disk() {
    if [[ "${FREE_DISK_GB}" -lt "${MINIMUM_DISK_SIZE_GB}" ]]; then
        echo -e "${aCOLOUR[4]}Recommended free disk space is greater than ${MINIMUM_DISK_SIZE_GB}GB, Current free disk space is ${aCOLOUR[3]}${FREE_DISK_GB}GB${COLOUR_RESET}${aCOLOUR[4]}.\nContinue installation?${COLOUR_RESET}"
        select yn in "Yes" "No"; do
            case $yn in
            [yY][eE][sS] | [yY])
                Show 0 "Disk capacity check has been ignored."
                break
                ;;
            [nN][oO] | [nN])
                Show 1 "Already exited the installation."
                exit 1
                ;;
            esac
        done < /dev/tty  # < /dev/tty is used to read the input from the terminal
    else
        Show 0 "Disk capacity check passed."
    fi
}

# Check Port Use
Check_Port() {
    TCPListeningnum=$(${sudo_cmd} netstat -an | grep ":$1 " | awk '$1 == "tcp" && $NF == "LISTEN" {print $0}' | wc -l)
    UDPListeningnum=$(${sudo_cmd} netstat -an | grep ":$1 " | awk '$1 == "udp" && $NF == "0.0.0.0:*" {print $0}' | wc -l)
    ((Listeningnum = TCPListeningnum + UDPListeningnum))
    if [[ $Listeningnum == 0 ]]; then
        echo "0"
    else
        echo "1"
    fi
}

# Get an available port
Get_Port() {
    CurrentPort=$(${sudo_cmd} cat ${CASA_CONF_PATH} | grep HttpPort | awk '{print $3}')
    if [[ $CurrentPort == "$Port" ]]; then
        for PORT in {80..65536}; do
            if [[ $(Check_Port "$PORT") == 0 ]]; then
                Port=$PORT
                break
            fi
        done
    else
        Port=$CurrentPort
    fi
}

# Update package

Update_Package_Resource() {
    GreyStart
    if [ -x "$(command -v apk)" ]; then
        ${sudo_cmd} apk update
    elif [ -x "$(command -v apt-get)" ]; then
        ${sudo_cmd} apt-get update
    elif [ -x "$(command -v dnf)" ]; then
        ${sudo_cmd} dnf check-update
    elif [ -x "$(command -v zypper)" ]; then
        ${sudo_cmd} zypper update
    elif [ -x "$(command -v yum)" ]; then
        ${sudo_cmd} yum update
    fi
    ColorReset
}

# Install depends package
Install_Depends() {
    for ((i = 0; i < ${#CASA_DEPANDS_COMMAND[@]}; i++)); do
        cmd=${CASA_DEPANDS_COMMAND[i]}
        if [[ ! -x $(${sudo_cmd} which "$cmd") ]]; then
            packagesNeeded=${CASA_DEPANDS_PACKAGE[i]}
            Show 2 "Install the necessary dependencies: \e[33m$packagesNeeded \e[0m"
            GreyStart
            if [ -x "$(command -v apk)" ]; then
                ${sudo_cmd} apk add --no-cache "$packagesNeeded"
            elif [ -x "$(command -v apt-get)" ]; then
                ${sudo_cmd} apt-get -y -q install "$packagesNeeded" --no-upgrade
            elif [ -x "$(command -v dnf)" ]; then
                ${sudo_cmd} dnf install "$packagesNeeded"
            elif [ -x "$(command -v zypper)" ]; then
                ${sudo_cmd} zypper install "$packagesNeeded"
            elif [ -x "$(command -v yum)" ]; then
                ${sudo_cmd} yum install "$packagesNeeded"
            elif [ -x "$(command -v pacman)" ]; then
                ${sudo_cmd} pacman -S "$packagesNeeded"
            elif [ -x "$(command -v paru)" ]; then
                ${sudo_cmd} paru -S "$packagesNeeded"
            else
                Show 1 "Package manager not found. You must manually install: \e[33m$packagesNeeded \e[0m"
            fi
            ColorReset
        fi
    done
}

Check_Dependency_Installation() {
    for ((i = 0; i < ${#CASA_DEPANDS_COMMAND[@]}; i++)); do
        cmd=${CASA_DEPANDS_COMMAND[i]}
        if [[ ! -x $(${sudo_cmd} which "$cmd") ]]; then
            packagesNeeded=${CASA_DEPANDS_PACKAGE[i]}
            Show 1 "Dependency \e[33m$packagesNeeded \e[0m installation failed, please try again manually!"
            exit 1
        fi
    done
}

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

# Check Docker running
Check_Docker_Running() {
    for ((i = 1; i <= 3; i++)); do
        sleep 3
        if [[ ! $(${sudo_cmd} systemctl is-active docker) == "active" ]]; then
            Show 1 "Docker is not running, try to start"
            ${sudo_cmd} systemctl start docker
        else
            break
        fi
    done
}

#Get Docker version (with retry for slow daemon startup)
Get_Docker_Version() {
    for i in 1 2 3 4 5; do
        Docker_Version=$(${sudo_cmd} docker version --format '{{.Server.Version}}' 2>/dev/null || echo "")
        if [[ -n "${Docker_Version}" ]]; then
            return 0
        fi
        sleep 3
    done
    Docker_Version=""
}

#Check Docker Installed and version
Check_Docker_Install() {
    if [[ -x "$(command -v docker)" ]]; then
        Get_Docker_Version
        if [[ -z "${Docker_Version}" ]]; then
            Install_Docker
        elif [[ ${Docker_Version:0:2} -lt "${MINIMUM_DOCER_VERSION}" ]]; then
            Show 1 "Recommended minimum Docker version is \e[33m${MINIMUM_DOCER_VERSION}.xx.xx\e[0m,\Current Docker verison is \e[33m${Docker_Version}\e[0m,\nPlease uninstall current Docker and rerun the 6DAiNAS-OS installation script."
            exit 1
        else
            Show 0 "Current Docker verison is ${Docker_Version}."
        fi
    else
        Install_Docker
    fi
}

# Docker's own package signing key, the same for every distribution.
readonly DOCKER_KEY_FINGERPRINT=9DC858229FC7DD38854AE2D88D81803C0EBFCD88
# Where Docker's packages come from. A mirror (for example
# https://mirrors.aliyun.com/docker-ce where docker.com is slow or blocked)
# must serve the same packages, signed with the key above.
readonly DOCKER_REPO="${SIXDAINAS_DOCKER_REPO:-https://download.docker.com}"

# True when the file holds exactly one key, the expected one.
Docker_Key_Valid() { # <key file>
    local keys home status=0
    # Its own home: on a new system ~/.gnupg does not exist and gpg stops.
    home=$(mktemp -d) || return 1
    keys=$(gpg --homedir "${home}" --batch --no-options --show-keys --with-colons "$1" 2>/dev/null) || status=1
    rm -rf -- "${home}"
    [[ ${status} == 0 ]] || return 1
    [[ "$(grep -c '^pub:' <<<"${keys}")" == 1 ]] || return 1
    [[ "$(awk -F: '$1 == "fpr" { print $10; exit }' <<<"${keys}")" == "${DOCKER_KEY_FINGERPRINT}" ]]
}

# "<repository> <codename>" for Docker's apt repository, from os-release.
# Derivatives name the release they are based on. 32-bit Raspberry Pi OS uses
# the Debian packages: 6DAiNAS-OS needs ARMv7 anyway.
Docker_Apt_Release() { # [os-release file]
    # shellcheck disable=SC1090
    (
        unset ID ID_LIKE VERSION_CODENAME UBUNTU_CODENAME DEBIAN_CODENAME
        . "${1:-/etc/os-release}"
        if [[ -n "${UBUNTU_CODENAME:-}" ]]; then
            echo "ubuntu ${UBUNTU_CODENAME}"
        elif [[ -n "${DEBIAN_CODENAME:-}" ]]; then
            echo "debian ${DEBIAN_CODENAME}"
        elif [[ "${ID:-}" == ubuntu && -n "${VERSION_CODENAME:-}" ]]; then
            echo "ubuntu ${VERSION_CODENAME}"
        elif [[ "${ID:-}" =~ ^(debian|raspbian)$ && -n "${VERSION_CODENAME:-}" ]]; then
            echo "debian ${VERSION_CODENAME}"
        else
            exit 1
        fi
    )
}

# Installs Docker from Docker's signed apt repository. No downloaded script
# is run (#37). The file names are the ones Docker's own setup uses, so an
# earlier or later setup of the same repository does not clash.
Install_Docker_Packages() {
    local release codename arch key
    local by_hand="Install Docker by hand (https://docs.docker.com/engine/install/), then run this installer again."
    [[ "${DOCKER_REPO}" =~ ^https://[A-Za-z0-9./_-]+$ ]] || Show 1 "SIXDAINAS_DOCKER_REPO must be an https:// address."
    command -v apt-get >/dev/null 2>&1 || Show 1 "Docker can be installed automatically only on Debian, Ubuntu and systems based on them. ${by_hand}"
    release=$(Docker_Apt_Release) || Show 1 "Docker's packages for this system are not known. ${by_hand}"
    codename="${release#* }"
    release="${release%% *}"
    arch=$(dpkg --print-architecture)

    GreyStart
    ${sudo_cmd} apt-get -y -q install ca-certificates gnupg || Show 1 "Failed to install the packages needed to check Docker's signing key."
    curl -fsSL --proto '=https' --tlsv1.2 --retry 3 -o /dev/null "${DOCKER_REPO}/linux/${release}/dists/${codename}/Release" \
        || Show 1 "${DOCKER_REPO} has no Docker packages for ${release} ${codename}, or can't be reached. ${by_hand}"
    key=$(mktemp) || Show 1 "Failed to create a temporary file."
    curl -fsSL --proto '=https' --tlsv1.2 --retry 3 -o "${key}" "${DOCKER_REPO}/linux/${release}/gpg" \
        || { rm -f "${key}"; Show 1 "Failed to download Docker's signing key."; }
    Docker_Key_Valid "${key}" \
        || { rm -f "${key}"; Show 1 "Docker's signing key from ${DOCKER_REPO} is not the expected one; nothing was installed."; }
    ${sudo_cmd} install -D -m 0644 -o root -g root "${key}" /etc/apt/keyrings/docker.asc \
        || Show 1 "Failed to install Docker's signing key."
    rm -f "${key}"
    echo "deb [arch=${arch} signed-by=/etc/apt/keyrings/docker.asc] ${DOCKER_REPO}/linux/${release} ${codename} stable" \
        | ${sudo_cmd} tee /etc/apt/sources.list.d/docker.list >/dev/null \
        || Show 1 "Failed to add Docker's package repository."
    ${sudo_cmd} apt-get -q update || Show 1 "Failed to read the package lists."
    ${sudo_cmd} apt-get -y -q install docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin \
        || Show 1 "Docker installation failed, please try again."
    if [[ -d /run/systemd/system ]]; then
        ${sudo_cmd} systemctl enable --now docker || true
    fi
    ColorReset
}

#Install Docker
Install_Docker() {
    Show 2 "Install the necessary dependencies: \e[33mDocker \e[0m"
    Install_Docker_Packages

    # Wait for Docker daemon to be ready
    Show 2 "Waiting for Docker to start..."
    Get_Docker_Version
    if [[ -z "${Docker_Version}" ]]; then
        Show 1 "Docker installed but daemon not responding. Please run: systemctl start docker && rerun installer."
        exit 1
    fi
    Show 0 "Current Docker verison is ${Docker_Version}."
    Check_Docker_Running
}

#Configuration Addons
Configuration_Addons() {
    Show 2 "Configuration 6DAiNAS-OS Addons"
    #Remove old udev rules
    if [[ -f "${PREFIX}/etc/udev/rules.d/11-usb-mount.rules" ]]; then
        ${sudo_cmd} rm -rf "${PREFIX}/etc/udev/rules.d/11-usb-mount.rules"
    fi

    if [[ -f "${PREFIX}/etc/systemd/system/usb-mount@.service" ]]; then
        ${sudo_cmd} rm -rf "${PREFIX}/etc/systemd/system/usb-mount@.service"
    fi

    #Udevil
    if [[ -f $PREFIX${UDEVIL_CONF_PATH} ]]; then

        # GreyStart
        # Add a devmon user
        USERNAME=devmon
        id ${USERNAME} &>/dev/null || {
            ${sudo_cmd} useradd -M -u 300 ${USERNAME}
            ${sudo_cmd} usermod -L ${USERNAME}
        }

        # Add and start Devmon service
        GreyStart
        ${sudo_cmd} systemctl enable devmon@devmon
        ${sudo_cmd} systemctl start devmon@devmon
        ColorReset
        # ColorReset
    fi
}

Preflight_Release_Payload() {
    local candidate_build_dir="$1"
    local provisioner_dir provisioner ai_dir ai_file

    BUILD_DIR=$(realpath -e "${candidate_build_dir}" 2>/dev/null) \
        || Show 1 "Release build directory does not exist: ${candidate_build_dir}"
    [[ -d "${BUILD_DIR}" ]] \
        || Show 1 "Release build path is not a directory: ${BUILD_DIR}"
    [[ -s "${BUILD_DIR}/sysroot/var/lib/6dainas-os/www/ui-v2/index.html" ]] \
        || Show 1 "Release is incomplete: UI 2.0 is missing."
    [[ -x "${BUILD_DIR}/sysroot/usr/bin/6dainas" ]] \
        || Show 1 "Release is incomplete: core backend is missing."
    [[ -s "${BUILD_DIR}/sysroot/etc/6dainas-os/casaos.conf.sample" ]] \
        || Show 1 "Release is incomplete: core backend defaults are missing."
    grep -q '^\[security\]$' "${BUILD_DIR}/sysroot/etc/6dainas-os/casaos.conf.sample" \
        || Show 1 "Release is incomplete: security backend defaults are missing."
    grep -q '^\[copilot\]$' "${BUILD_DIR}/sysroot/etc/6dainas-os/casaos.conf.sample" \
        || Show 1 "Release is incomplete: Copilot backend defaults are missing."
    awk '$0 == "[copilot]" { in_copilot=1; next }
         /^\[/ { in_copilot=0 }
         in_copilot && $0 == "Enabled = true" { found=1 }
         END { exit !found }' "${BUILD_DIR}/sysroot/etc/6dainas-os/casaos.conf.sample" \
        || Show 1 "Release is incomplete: Copilot is not enabled by default."
    grep -Fq 'Endpoint = http://127.0.0.1:11435' "${BUILD_DIR}/sysroot/etc/6dainas-os/casaos.conf.sample" \
        || Show 1 "Release is incomplete: Copilot is not wired to the managed loopback runtime."
    grep -Fq 'Model = qwen3:0.6b' "${BUILD_DIR}/sysroot/etc/6dainas-os/casaos.conf.sample" \
        || Show 1 "Release is incomplete: Copilot model default is missing."

    provisioner_dir="${BUILD_DIR}/sysroot/usr/share/6dainas-os/security"
    for provisioner in provision-security.sh provision-security-sensors.sh; do
        [[ -f "${provisioner_dir}/${provisioner}" && \
           ! -L "${provisioner_dir}/${provisioner}" && \
           -s "${provisioner_dir}/${provisioner}" && \
           -x "${provisioner_dir}/${provisioner}" ]] \
            || Show 1 "Release is incomplete: security provisioner ${provisioner} is missing or not executable."
        bash -n "${provisioner_dir}/${provisioner}" \
            || Show 1 "Release is incomplete: security provisioner ${provisioner} has invalid shell syntax."
    done

    ai_dir="${BUILD_DIR}/sysroot/usr/share/6dainas-os/ai"
    for ai_file in provision-ollama.sh provision-ollama-cpu.sh run-ollama-cpu.sh; do
        [[ -f "${ai_dir}/${ai_file}" && ! -L "${ai_dir}/${ai_file}" && \
           -s "${ai_dir}/${ai_file}" && -x "${ai_dir}/${ai_file}" ]] \
            || Show 1 "Release is incomplete: AI runtime file ${ai_file} is missing or not executable."
        bash -n "${ai_dir}/${ai_file}" \
            || Show 1 "Release is incomplete: AI runtime file ${ai_file} has invalid shell syntax."
    done
    [[ -f "${ai_dir}/ollama-pins.env" && ! -L "${ai_dir}/ollama-pins.env" ]] \
        || Show 1 "Release is incomplete: AI runtime pin file is missing or unsafe."
    grep -Fq 'SIXDAINAS_OLLAMA_AMD64_DIGEST="sha256:98c19ced6600f2924e80b92d701cd867d8f7ef0c4dde516c619484e31e47f103"' \
        "${ai_dir}/ollama-pins.env" \
        || Show 1 "Release is incomplete: pinned amd64 Ollama image is missing."
    grep -Fq 'SIXDAINAS_OLLAMA_ARM64_DIGEST="sha256:669d630dea3baf232ed3f9fbf6780f8d440a780c70c940445a871853591b4a66"' \
        "${ai_dir}/ollama-pins.env" \
        || Show 1 "Release is incomplete: pinned arm64 Ollama image is missing."
    grep -Fq 'SIXDAINAS_OLLAMA_MODEL_DIGEST="sha256:7df6b6e09427a769808717c0a93cadc4ae99ed4eb8bf5ca557c90846becea435"' \
        "${ai_dir}/ollama-pins.env" \
        || Show 1 "Release is incomplete: pinned local AI model is missing."
    grep -Fq 'SIXDAINAS_OLLAMA_NETWORK="6dainas-ai-net"' \
        "${ai_dir}/ollama-pins.env" \
        || Show 1 "Release is incomplete: managed AI network pin is missing."
    [[ -f "${BUILD_DIR}/sysroot/usr/lib/systemd/system/6dainas-ollama.service" && \
       ! -L "${BUILD_DIR}/sysroot/usr/lib/systemd/system/6dainas-ollama.service" ]] \
        || Show 1 "Release is incomplete: managed Ollama systemd unit is missing or unsafe."
    [[ -f "${BUILD_DIR}/sysroot/usr/bin/6dainas-ai-retry" && \
       ! -L "${BUILD_DIR}/sysroot/usr/bin/6dainas-ai-retry" && \
       -x "${BUILD_DIR}/sysroot/usr/bin/6dainas-ai-retry" ]] \
        || Show 1 "Release is incomplete: AI retry entrypoint is missing or not executable."
    [[ -f "${BUILD_DIR}/sysroot${CASA_UNINSTALL_PATH}" && \
       ! -L "${BUILD_DIR}/sysroot${CASA_UNINSTALL_PATH}" && \
       -x "${BUILD_DIR}/sysroot${CASA_UNINSTALL_PATH}" ]] \
        || Show 1 "Release is incomplete: packaged uninstaller is missing or not executable."
    bash -n "${BUILD_DIR}/sysroot${CASA_UNINSTALL_PATH}" \
        || Show 1 "Release is incomplete: packaged uninstaller has invalid shell syntax."
}

Provision_Local_AI() {
    local provision_status

    [[ -f "${AI_PROVISIONER}" && ! -L "${AI_PROVISIONER}" && -x "${AI_PROVISIONER}" ]] || {
        Show 3 "Local AI is unavailable because its installed provisioner is missing. Retry after repairing the release: ${AI_RETRY_COMMAND}"
        return 0
    }
    Show 2 "Provisioning the loopback-only 6D AI CPU runtime and compact local model..."
    if ${sudo_cmd} "${AI_PROVISIONER}" --mode install; then
        Show 0 "6D AI local CPU runtime and model are ready."
        return 0
    else
        provision_status=$?
    fi

    # Local AI downloads are an independently recoverable feature phase. The
    # core OS has already installed and passed its required service checks, so
    # insufficient hardware or a registry outage must not strand the NAS.
    Show 3 "6DAiNAS-OS installed successfully, but local AI provisioning is pending (exit ${provision_status})."
    Show 3 "Copilot will report offline/model-missing until this succeeds. Retry command: ${AI_RETRY_COMMAND}"
    return 0
}

# A unit is present when systemd reports any unit-file state other than
# not-found (systemctl prints nothing or "not-found" for a missing unit).
Unit_File_Present() { # <unit>
    local state
    state=$(${sudo_cmd} systemctl is-enabled "$1" 2>/dev/null || true)
    [[ -n "${state}" && "${state}" != not-found ]]
}

# Download And Install 6DAiNAS-OS
DownloadAndInstallCasaOS() {
    if [ -z "${BUILD_DIR}" ]; then
        ${sudo_cmd} install -d -m 0755 -o root -g root "${TMP_ROOT}" || Show 1 "Failed to create temporary directory"
        TMP_DIR=$(${sudo_cmd} mktemp -d -p "${TMP_ROOT}" || Show 1 "Failed to create temporary directory")
        # mktemp makes it readable by root only. When this script runs as a
        # normal user with sudo, that user must be able to enter it and read
        # the downloads; only root can still write to it.
        ${sudo_cmd} chmod 0755 "${TMP_DIR}" || Show 1 "Failed to prepare temporary directory"

        pushd "${TMP_DIR}" >/dev/null

        download_and_verify_packages

        for PACKAGE_FILE in linux-*-6dainas-*.tar.gz; do
            Show 2 "Extracting ${PACKAGE_FILE}..."
            GreyStart
            ${sudo_cmd} tar zxf "${PACKAGE_FILE}" || Show 1 "Failed to extract package"
            ColorReset
        done

        BUILD_DIR=$(${sudo_cmd} realpath -e "${TMP_DIR}"/build || Show 1 "Failed to find build directory")
        Preflight_Release_Payload "${BUILD_DIR}"

        popd >/dev/null
    fi

    # Everything that can fail for reasons outside this machine happens before
    # any service is stopped or any installed file changes: replacing rclone
    # (staged and renamed into place). The uninstaller ships in the release.
    Install_Rclone

    # Over an installed 6DAiNAS-OS, record what runs before stopping it.
    Begin_Install_Transaction

    for SERVICE in "${CASA_SERVICES[@]}"; do
        # The legacy casaos-* units exist only on hosts upgraded from CasaOS.
        # They are always stopped and disabled, but only named when present.
        if [[ ${SERVICE} == casaos* ]]; then
            if Unit_File_Present "${SERVICE}"; then
                Show 2 "Stopping legacy CasaOS service ${SERVICE}..."
            fi
        else
            Show 2 "Stopping ${SERVICE}..."
        fi
        GreyStart
        ${sudo_cmd} systemctl stop "${SERVICE}" 2>/dev/null || true
        ${sudo_cmd} systemctl disable "${SERVICE}" 2>/dev/null || true
        ColorReset
    done

    # ── v0.6.0 path-rename migration ─────────────────────────────────────────
    # If a legacy v0.5.x install exists (/etc/casaos as a real directory, not
    # a compat symlink), move /etc/casaos /var/lib/casaos /var/run/casaos
    # /var/log/casaos /usr/share/casaos to their /6dainas-os/ counterparts via
    # the migration script bundled in the release tarball.
    # See docs/Refactor-Planning.md § 7 for the design.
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

    SYSROOT_DIR=$(realpath -e "${BUILD_DIR}"/sysroot || Show 1 "Failed to find sysroot directory")
    # Last step before anything is changed: save what this install replaces.
    Snapshot_Installed_Release "${SYSROOT_DIR}"

    Show 2 "Installing 6DAiNAS-OS..."

    # Build the uninstall manifest outside the release payload so local and CI
    # installs can mount verified artifacts read-only.
    TEMP_MANIFEST=$(mktemp /tmp/6dainas-manifest-XXXXXX)
    GreyStart
    find "${SYSROOT_DIR}" -type f | cut -c ${#SYSROOT_DIR}- | cut -c 2- > "${TEMP_MANIFEST}" \
        || Show 1 "Failed to create manifest file"
    printf '%s\n' 'var/lib/6dainas-os/manifest' >> "${TEMP_MANIFEST}"

    ${sudo_cmd} cp -rf "${SYSROOT_DIR}"/* / || Show 1 "Failed to install 6DAiNAS-OS"
    ${sudo_cmd} install -Dm644 "${TEMP_MANIFEST}" /var/lib/6dainas-os/manifest \
        || Show 1 "Failed to install manifest file"
    ColorReset

    SETUP_SCRIPT_DIR=$(realpath -e "${BUILD_DIR}"/scripts/setup/script.d || Show 1 "Failed to find setup script directory")

    for SETUP_SCRIPT in "${SETUP_SCRIPT_DIR}"/*.sh; do
        Show 2 "Running setup step $(basename "${SETUP_SCRIPT}")..."
        GreyStart
        ${sudo_cmd} bash "${SETUP_SCRIPT}" || Show 1 "Failed to run setup script"
        ColorReset
    done

    # BUG-008: services panic on first start if /var/log/6dainas-os or
    # /var/run/6dainas-os don't exist (binaries open log/PID files there
    # during init() and don't MkdirAll first). Sysroot tarballs ship
    # /etc/6dainas-os and /var/lib/6dainas-os because they contain files,
    # but never these two empty dirs. /var/run is tmpfs — proper long-term
    # fix is RuntimeDirectory= in each unit file (or tmpfiles.d) shipped
    # in the next release tarball; mkdir here is the first-install patch.
    ${sudo_cmd} mkdir -p \
        /var/log/6dainas-os \
        /var/lib/6dainas-os \
        /var/run/6dainas-os \
        || Show 1 "Failed to create 6dainas-os runtime/log/lib directories"

    # The gateway, message bus and user service run as their own users (#24).
    # systemd resolves User= before it runs any ExecStartPre=, so the accounts
    # (and the shared runtime and log directories) must exist before those
    # services start.
    ${sudo_cmd} bash /usr/share/6dainas-os/shell/prepare-service-user.sh accounts \
        || Show 1 "Failed to create the 6DAiNAS-OS service accounts."

    [[ -f "${SECURITY_SENSOR_PROVISIONER}" && ! -L "${SECURITY_SENSOR_PROVISIONER}" && \
       -x "${SECURITY_SENSOR_PROVISIONER}" ]] \
        || Show 1 "Installed security provisioner is missing or not executable."
    Show 2 "Provisioning Cyber Attack Map security sensors..."
    GreyStart
    ${sudo_cmd} "${SECURITY_SENSOR_PROVISIONER}" \
        || Show 1 "Failed to provision Cyber Attack Map security sensors"
    ColorReset

    for SERVICE in "${SIXDAINAS_SERVICES[@]}"; do
        Show 2 "Starting ${SERVICE}..."
        GreyStart
        ${sudo_cmd} systemctl start "${SERVICE}" || Show 3 "Service ${SERVICE} does not exist."
        ColorReset
    done

    # rclone.service (shipped in the core-api sysroot) serves the rclone remote
    # API that the storage features use; it needs ${RCLONE_BIN}.
    if [[ -x "${RCLONE_BIN}" ]]; then
        ${sudo_cmd} systemctl enable --now rclone.service || Show 3 "Could not start rclone.service."
    fi
}

Check_Service_status() {
    for SERVICE in "${SIXDAINAS_SERVICES[@]}"; do
        Show 2 "Checking ${SERVICE}..."
        if [[ $(${sudo_cmd} systemctl is-active "${SERVICE}") == "active" ]]; then
            Show 0 "${SERVICE} is running."
        else
            Show 1 "${SERVICE} is not running, Please reinstall."
            exit 1
        fi
    done
}

# Get the physical NIC IP
Get_IPs() {
    PORT=$(${sudo_cmd} cat ${CASA_CONF_PATH} | grep port | sed 's/port=//')
    # `grep -v` returns 1 when nothing remains (e.g., all interfaces are virtual
    # inside a Docker container) which under `set -e` aborts install.sh just as
    # the welcome banner is being printed. `|| true` makes it non-fatal — the
    # for loop below then just doesn't iterate, which is the right behavior.
    ALL_NIC=$($sudo_cmd ls /sys/class/net/ | grep -v "$(ls /sys/devices/virtual/net/)" || true)
    for NIC in ${ALL_NIC}; do
        IP=$($sudo_cmd ifconfig "${NIC}" | grep inet | grep -v 127.0.0.1 | grep -v inet6 | awk '{print $2}' | sed -e 's/addr://g')
        if [[ -n $IP ]]; then
            if [[ "$PORT" -eq "80" ]]; then
                echo -e "${GREEN_BULLET} http://$IP (${NIC})"
            else
                echo -e "${GREEN_BULLET} http://$IP:$PORT (${NIC})"
            fi
        fi
    done
}

# Show Welcome Banner
Welcome_Banner() {
    CASA_TAG=$(6dainas -v)

    echo -e "${GREEN_LINE}${aCOLOUR[1]}"
    echo -e " 6DAiNAS-OS ${CASA_TAG}${COLOUR_RESET} is running at${COLOUR_RESET}${GREEN_SEPARATOR}"
    echo -e "${GREEN_LINE}"
    Get_IPs
    echo -e " Open your browser and visit the above address."
    echo -e "${GREEN_LINE}"
    echo -e ""
    echo -e " ${aCOLOUR[2]}6DAiNAS Project : https://github.com/6DAiNAS/6DAiNAS-OS"
    echo -e " ${aCOLOUR[2]}Website         : https://6dainas.cloud"
    echo -e " ${aCOLOUR[2]}OS Portal       : https://os.6dainas.cloud"
    echo -e " ${aCOLOUR[2]}Blog            : https://os-blog.6dainas.cloud"
    echo -e ""
    echo -e " ${COLOUR_RESET}${aCOLOUR[1]}Uninstall       ${COLOUR_RESET}: 6dainas-uninstall"
    echo -e "${COLOUR_RESET}"
}

###############################################################################
# Main                                                                        #
###############################################################################

#Usage
usage() {
    cat <<-EOF
		Usage: install.sh [options]
		Valid options are:
		    -p <build_dir>          Specify build directory (Local install)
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

BUILD_DIR="${BUILD_DIR:-}"
if [[ -n "${BUILD_DIR}" ]]; then
    # Local/offline payloads are available immediately, so reject an incomplete
    # release before dependency, service, filesystem, or account mutation.
    Preflight_Release_Payload "${BUILD_DIR}"
fi

# Step 1: Check ARCH
Check_Arch

# Step 2: Check OS
Check_OS

# Step 3: Check Distribution
Check_Distribution

# Step 4: Check System Required
Check_Memory
Check_Disk

# Step 5: Install Depends
Update_Package_Resource
Install_Depends
Check_Dependency_Installation
Install_Mergerfs

# Step 6: Check And Install Docker
Check_Docker_Install

# Step 7: Configuration Addon
Configuration_Addons

# Step 8: Download And Install CasaOS. Hold the install/update lock, and
# first undo an install or update that was killed part-way.
Acquire_Install_Lock
Recover_Interrupted_Install
DownloadAndInstallCasaOS

# Step 9: Check Service Status. Over an existing install, a failure here
# restores the previous release; success makes the new one final.
Check_Service_status
Commit_Install_Transaction

# Step 10: Provision the optional/retryable local AI runtime after the core OS
# is healthy. A resource or network failure is surfaced but is not an OS
# installation failure.
Provision_Local_AI

# Step 11: Clear Term and Show Welcome Banner
Welcome_Banner
