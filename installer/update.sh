#!/usr/bin/bash
#
#           6DAiNAS-OS Update Script v0.4.4-1#
#   GitHub: https://github.com/6DAiNAS/6DAiNAS-OS
#   Issues: https://github.com/6DAiNAS/6DAiNAS-OS/issues
#   Requires: bash, mv, rm, tr, grep, sed, curl/wget, tar, smartmontools, parted, ntfs-3g, net-tools
# 
#   This script updates your 6DAiNAS-OS.
#   Usage:
#
#   	$ wget -qO- https://install.6dainas.cloud/update | bash
#   	  or
#   	$ curl -fsSL https://install.6dainas.cloud/update | bash
#
#   In automated environments, you may want to run as root.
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

# shellcheck source=/dev/null
source /etc/os-release

# SYSTEM REQUIREMENTS
readonly CASA_DEPANDS_PACKAGE=('wget' 'curl' 'openssl' 'smartmontools' 'parted' 'ntfs-3g' 'net-tools' 'udevil' 'samba' 'cifs-utils' 'mergerfs' 'unzip' 'apparmor')
readonly CASA_DEPANDS_COMMAND=('wget' 'curl' 'openssl' 'smartctl' 'parted' 'ntfs-3g' 'netstat' 'udevil' 'samba' 'mount.cifs' 'mount.mergerfs' 'unzip' 'apparmor_status')

LSB_DIST=$( ( [ -n "${ID_LIKE}" ] && echo "${ID_LIKE}" ) || ( [ -n "${ID}" ] && echo "${ID}" ) )
readonly LSB_DIST

UNAME_M="$(uname -m)"
readonly UNAME_M


readonly CASA_UNINSTALL_URL="https://install.6dainas.cloud/uninstall.sh"
readonly CASA_UNINSTALL_PATH=/usr/bin/6dainas-uninstall

# REQUIREMENTS CONF PATH
# Udevil
readonly UDEVIL_CONF_PATH=/etc/udevil/udevil.conf
readonly DEVMON_CONF_PATH=/etc/conf.d/devmon

# COLORS
readonly COLOUR_RESET='\e[0m'
readonly aCOLOUR=(
    '\e[38;5;154m' # green  	| Lines, bullets and separators
    '\e[1m'        # Bold white	| Main descriptions
    '\e[90m'       # Grey		| Credits
    '\e[91m'       # Red		| Update notifications Alert
    '\e[33m'       # Yellow		| Emphasis
)


# CASAOS VARIABLES
TARGET_ARCH=""
TMP_ROOT=/tmp/casaos-installer
SIXDAINAS_DOWNLOAD_DOMAIN="https://install.6dainas.cloud/releases/"
SIXDAINAS_VERSION="v0.6.0-beta.7"
# Ed25519 key (base64 DER) that signs each release's checksums.txt; see
# installer/release-signing.pub and scripts/release/set-signing-key.sh.
# Empty until the project's release key is configured.
RELEASE_SIGNING_PUBKEY="MCowBQYDK2VwAyEAhV7D776xAhVaaK9HzX8UDeBGWH6hIklGEFYnmGxoPMk="
# rclone.service runs this binary; the release ships a pinned rclone for it.
RCLONE_BIN="/usr/bin/rclone"


# PACKAGE LIST OF CASAOS
CASA_SERVICES=(
    "6dainas-gateway.service"
"6dainas-message-bus.service"
"6dainas-user-service.service"
"6dainas-local-storage.service"
"6dainas-app-management.service"
"rclone.service"
"6dainas.service"  # must be the last one so update from UI can work 
)

trap 'onCtrlC' INT
onCtrlC() {
    echo -e "${COLOUR_RESET}"
    exit 1
}


# Upgrade log lives in /tmp because /var/log/6dainas-os may not exist yet
# on a fresh box, and /var/log/casaos may be about to get moved by the
# v0.6.0 path-rename migration. After migration completes we copy it to
# /var/log/6dainas-os for the permanent record.
upgradePath="/tmp"
upgradeFile="/tmp/6dainas-os-upgrade-$(date -u +%Y%m%dT%H%M%SZ).log"
${sudo_cmd} touch "$upgradeFile" 2>/dev/null || true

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

Warn() {
    echo -e "${aCOLOUR[3]}$1$COLOUR_RESET"
}

GreyStart() {
    echo -e "${aCOLOUR[2]}\c"
}

ColorReset() {
    echo -e "$COLOUR_RESET\c"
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

# 0 Get download url domain
# To solve the problem that Chinese users cannot access github.
Get_Download_Url_Domain() {
    # Use ipconfig.io/country and https://ifconfig.io/country_code to get the country code
    REGION=$(${sudo_cmd} curl --connect-timeout 2 -s ipconfig.io/country || echo "")
    if [ "${REGION}" = "" ]; then
       REGION=$(${sudo_cmd} curl --connect-timeout 2 -s https://ifconfig.io/country_code || echo "")
    fi
    if [[ "${REGION}" = "China" ]] || [[ "${REGION}" = "CN" ]]; then
        # China mirror can be added later when one is configured.
        :  # no-op placeholder so the if-block isn't empty (bash syntax)
    fi
}

# 1 Check Arch
Check_Arch() {
    case $UNAME_M in
    *aarch64*)
        TARGET_ARCH="arm64"
        ;;
    *riscv64*)
        TARGET_ARCH="riscv64"
        ;;
    *64*)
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

# 2 Check Distribution
Check_Distribution() {
    sType=0
    notice=""
    case $LSB_DIST in
    *debian*)
        ;;
    *ubuntu*)
        ;;
    *raspbian*)
        ;;
    *openwrt*)
        Show 1 "Aborted, OpenWrt cannot be installed using this script, please visit ${CASA_OPENWRT_DOCS}."
        exit 1
        ;;
    *alpine*)
        Show 1 "Aborted, Alpine installation is not yet supported."
        exit 1
        ;;
    *trisquel*)
        ;;
    *)
        sType=3
        notice="We have not tested it on this system and it may fail to install."
        ;;
    esac
    Show ${sType} "Your Linux Distribution is : ${LSB_DIST} ${notice}"
    if [[ ${sType} == 0 ]]; then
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
        done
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
        if [[ ! -x $(command -v "${cmd}") ]]; then
            packagesNeeded=${CASA_DEPANDS_PACKAGE[i]}
            Show 2 "Install the necessary dependencies: $packagesNeeded "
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
                Show 1 "Package manager not found. You must manually install: $packagesNeeded"
            fi
            ColorReset
        fi
    done
}

Check_Dependency_Installation() {
    for ((i = 0; i < ${#CASA_DEPANDS_COMMAND[@]}; i++)); do
        cmd=${CASA_DEPANDS_COMMAND[i]}
        if [[ ! -x $(command -v "${cmd}") ]]; then
            packagesNeeded=${CASA_DEPANDS_PACKAGE[i]}
            Show 1 "Dependency \e[33m$packagesNeeded \e[0m installation failed, please try again manually!"
            exit 1
        fi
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


# Downloads the uninstall script to a temporary file (installed after the
# upgrade). Runs before the system is changed, so a network failure aborts
# with nothing modified.
Fetch_Uninstall_Script() {
    local url="${CASA_UNINSTALL_URL}" line
    UNINSTALL_SCRIPT_TMP="$(mktemp)"
    # Downloads: the copy published with the release, checked against its
    # (signed) checksums.txt. Local builds (-p) have no checksums to check.
    if [[ -n "${CHECKSUM_FILE:-}" ]]; then
        url="${SIXDAINAS_DOWNLOAD_DOMAIN}${SIXDAINAS_VERSION}/6dainas-uninstall.sh"
    fi
    ${sudo_cmd} curl --fail --silent --show-error --location --proto '=https' --tlsv1.2 \
        -o "${UNINSTALL_SCRIPT_TMP}" "${url}" \
        || Show 1 "Failed to download the uninstall script; nothing has been changed. Check the internet connection and retry."
    if [[ -n "${CHECKSUM_FILE:-}" ]]; then
        line=$(checksum_line_for "${CHECKSUM_FILE}" 6dainas-uninstall.sh || true)
        [[ -n "${line}" ]] || Show 1 "No checksum published for 6dainas-uninstall.sh; nothing has been changed."
        [[ "$(sha256sum < "${UNINSTALL_SCRIPT_TMP}" | cut -d' ' -f1)" == "${line%% *}" ]] \
            || Show 1 "Checksum verification failed for 6dainas-uninstall.sh; nothing has been changed."
    fi
}

#Configuration Addons
Configuration_Addons() {
    Show 2 "Configuration CasaOS Addons"
    #Remove old udev rules
    if [[ -f "${PREFIX}/etc/udev/rules.d/11-usb-mount.rules" ]]; then
        ${sudo_cmd} rm -rf "${PREFIX}/etc/udev/rules.d/11-usb-mount.rules"
    fi

    if [[ -f "${PREFIX}/etc/systemd/system/usb-mount@.service" ]]; then
        ${sudo_cmd} rm -rf "${PREFIX}/etc/systemd/system/usb-mount@.service"
    fi

    #Udevil
    if [[ -f "${PREFIX}${UDEVIL_CONF_PATH}" ]]; then

        # Revert previous CasaOS udevil configuration
        #shellcheck disable=SC2016
        ${sudo_cmd} sed -i 's/allowed_media_dirs = \/DATA, \/DATA\/$USER/allowed_media_dirs = \/media, \/media\/$USER, \/run\/media\/$USER/g' "${PREFIX}${UDEVIL_CONF_PATH}"
        ${sudo_cmd} sed -i '/exfat/s/, nonempty//g' "$PREFIX"${UDEVIL_CONF_PATH}
        ${sudo_cmd} sed -i '/default_options/s/, noexec//g' "$PREFIX"${UDEVIL_CONF_PATH}
        ${sudo_cmd} sed -i '/^ARGS/cARGS="--mount-options nosuid,nodev,noatime --ignore-label EFI"' "$PREFIX"${DEVMON_CONF_PATH}
        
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

# Download And Install CasaOS
DownloadAndInstallCasaOS() {

    if [ -z "${BUILD_DIR}" ]; then

        ${sudo_cmd} mkdir -p ${TMP_ROOT} || Show 1 "Failed to create temporary directory"
        TMP_DIR=$(${sudo_cmd} mktemp -d -p ${TMP_ROOT} || Show 1 "Failed to create temporary directory")

        pushd "${TMP_DIR}"

        download_and_verify_packages

        for PACKAGE_FILE in linux-*.tar.gz; do
            Show 2 "Extracting ${PACKAGE_FILE}..."
            ${sudo_cmd} tar zxf "${PACKAGE_FILE}" || Show 1 "Failed to extract package"
        done

        BUILD_DIR=$(realpath -e "${TMP_DIR}"/build || Show 1 "Failed to find build directory")

        popd
    fi

    # Everything that can fail for reasons outside this machine happens before
    # any service is stopped or any installed file changes: replacing rclone
    # (staged and renamed into place) and fetching the uninstall script.
    Install_Rclone
    Fetch_Uninstall_Script

    # ── v0.6.0 path-rename migration ─────────────────────────────────────────
    # Same hook as install.sh — if legacy v0.5.x install is on disk, run the
    # 6dainas-migrate-paths script bundled in the release tarball to move
    # /etc/casaos /var/lib/casaos /var/run/casaos /var/log/casaos
    # /usr/share/casaos → /6dainas-os/ counterparts. Services must be stopped
    # first; in the update flow that's the next step (systemctl stop in the
    # caller). We stop them defensively here too in case the caller hasn't.
    if [[ -d /etc/casaos && ! -L /etc/casaos ]]; then
        Show 2 "Detected v0.5.x install — stopping services + running path-rename migration..."
        for s in 6dainas.service 6dainas-app-management.service 6dainas-local-storage.service \
                 6dainas-user-service.service 6dainas-message-bus.service 6dainas-gateway.service; do
            ${sudo_cmd} systemctl stop "$s" 2>/dev/null || true
        done
        MIGRATE_SCRIPT="${BUILD_DIR}/scripts/6dainas-migrate-paths.sh"
        if [[ ! -x "${MIGRATE_SCRIPT}" ]]; then
            Show 1 "Migration script not in build (${MIGRATE_SCRIPT}); refusing an unsafe upgrade."
        else
            if ! ${sudo_cmd} bash "${MIGRATE_SCRIPT}"; then
                Show 1 "Path-rename migration failed. Inspect /tmp/6dainas-os-migration-*.log and re-run with --resume after fixing. Rollback: sudo bash ${BUILD_DIR}/scripts/6dainas-migrate-paths-rollback.sh"
            fi
            Show 0 "Migration complete."
        fi
    fi

    MIGRATION_SCRIPT_DIR=$(realpath -e "${BUILD_DIR}"/scripts/migration/script.d || Show 1 "Failed to find migration script directory")

    for MIGRATION_SCRIPT in "${MIGRATION_SCRIPT_DIR}"/*.sh; do
        Show 2 "Running ${MIGRATION_SCRIPT}..."

        ${sudo_cmd} bash "${MIGRATION_SCRIPT}" || Show 1 "Failed to run migration script"

    done

    Show 2 "Installing CasaOS..."
    SYSROOT_DIR=$(realpath -e "${BUILD_DIR}"/sysroot || Show 1 "Failed to find sysroot directory")

    # Generate manifest for uninstallation
    MANIFEST_FILE=${BUILD_DIR}/sysroot/var/lib/6dainas-os/manifest
    ${sudo_cmd} touch "${MANIFEST_FILE}" || Show 1 "Failed to create manifest file"

    
    find "${SYSROOT_DIR}" -type f | ${sudo_cmd} cut -c ${#SYSROOT_DIR}- | ${sudo_cmd} cut -c 2- | ${sudo_cmd} tee "${MANIFEST_FILE}" >/dev/null || Show 1 "Failed to create manifest file"

    ${sudo_cmd} cp -rf "${SYSROOT_DIR}"/* / >> /dev/null || Show 1 "Failed to install CasaOS"

    SETUP_SCRIPT_DIR=$(realpath -e "${BUILD_DIR}"/scripts/setup/script.d || Show 1 "Failed to find setup script directory")

    for SETUP_SCRIPT in "${SETUP_SCRIPT_DIR}"/*.sh; do
        Show 2 "Running ${SETUP_SCRIPT}..."
        ${sudo_cmd} bash "${SETUP_SCRIPT}" || Show 1 "Failed to run setup script"
    done
    
    # Reset Permissions
    UI_EVENTS_REG_SCRIPT=/etc/6dainas-os/start.d/register-ui-events.sh
    if [[ -f ${UI_EVENTS_REG_SCRIPT} ]]; then
        ${sudo_cmd} chmod +x $UI_EVENTS_REG_SCRIPT
    fi
    
    # The app store list in app-management.conf belongs to the user and is
    # left alone. (This used to replace it with an upstream third-party
    # store on every update.) The release's own catalog is installed as the
    # default store by 99-setup-appstore.sh above.

    # From here on nothing may abort: the new files are in place and the
    # services must come back up.
    ${sudo_cmd} install -m 0755 "${UNINSTALL_SCRIPT_TMP}" "${CASA_UNINSTALL_PATH}" \
        || Show 3 "Could not install ${CASA_UNINSTALL_PATH}."
    ${sudo_cmd} rm -f "${UNINSTALL_SCRIPT_TMP}"
    ${sudo_cmd} systemctl enable rclone.service || Show 3 "Service rclone does not exist."

    Show 0 "CasaOS upgrade successfully"
    for SERVICE in "${CASA_SERVICES[@]}"; do
        Show 2 "restart ${SERVICE}..."

        ${sudo_cmd} systemctl restart "${SERVICE}" || Show 3 "Service ${SERVICE} does not exist."

    done

    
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

# Step 0: Get Download Url Domain
Get_Download_Url_Domain

# Step 1: Check ARCH
Check_Arch

# Step 2: Install Depends
Update_Package_Resource
Install_Depends
Check_Dependency_Installation


# Step 3: Configuration Addon
Configuration_Addons

# Step 4: Download And Install CasaOS
DownloadAndInstallCasaOS
