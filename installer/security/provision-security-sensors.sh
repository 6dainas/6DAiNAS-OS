#!/usr/bin/env bash
#
# Provision the local, passive security sensors consumed by the 6DAiNAS-OS
# Cyber Attack Map. Supported hosts are Debian and Ubuntu systems using
# systemd. This script must be run as root.
#
# Suricata is configured as an AF_PACKET IDS. It never enables NFQUEUE,
# copy-mode, copy-iface, or any other IPS/inline mode. Its EVE output contains
# alert records only; packet bodies and payloads are explicitly disabled.
#
# GeoIP data is DB-IP City Lite, downloaded from DB-IP's official HTTPS
# endpoint for the current UTC month. DB-IP Lite is licensed under CC BY 4.0.
# Required attribution: "IP Geolocation by DB-IP" — https://db-ip.com
# License/source: https://db-ip.com/db/lite.php
#
# Usage:
#   sudo ./provision-security-sensors.sh
#   sudo ./provision-security-sensors.sh --no-packages
#
# --no-packages is intended for pre-provisioned images. It skips apt but still
# requires all sensor and validation binaries to exist.

set -Eeuo pipefail
umask 077

readonly SCRIPT_VERSION="1.0.0"
readonly MAX_DBIP_COMPRESSED_BYTES=$((128 * 1024 * 1024))
readonly MAX_DBIP_EXPANDED_KIB=$((256 * 1024))
readonly MIN_DBIP_BYTES=$((1024 * 1024))

NO_PACKAGES=false
for argument in "$@"; do
    case "$argument" in
        --no-packages) NO_PACKAGES=true ;;
        -h|--help)
            sed -n '2,24s/^# \{0,1\}//p' "$0"
            exit 0
            ;;
        *) printf '[ERROR] Unknown argument: %s\n' "$argument" >&2; exit 2 ;;
    esac
done

# These hooks permit hermetic tests without weakening production execution.
# A filesystem prefix is accepted only when the explicit testing gate is set.
TESTING=${SIXDAINAS_SECURITY_TESTING:-0}
ROOT_PREFIX=${SIXDAINAS_SECURITY_TEST_ROOT:-}
if [[ -n "$ROOT_PREFIX" && "$TESTING" != "1" ]]; then
    printf '[ERROR] SIXDAINAS_SECURITY_TEST_ROOT is restricted to tests.\n' >&2
    exit 2
fi
if [[ -n "$ROOT_PREFIX" ]]; then
    [[ "$ROOT_PREFIX" == /* && "$ROOT_PREFIX" != "/" ]] || {
        printf '[ERROR] Invalid test root.\n' >&2
        exit 2
    }
    ROOT_PREFIX=${ROOT_PREFIX%/}
fi

rooted() {
    local logical_path=$1
    [[ "$logical_path" == /* ]] || {
        printf '[ERROR] Internal path is not absolute: %s\n' "$logical_path" >&2
        return 1
    }
    printf '%s%s\n' "$ROOT_PREFIX" "$logical_path"
}

log() { printf '[6DAiNAS Security] %s\n' "$*"; }
die() { printf '[6DAiNAS Security] ERROR: %s\n' "$*" >&2; exit 1; }

effective_uid=${SIXDAINAS_SECURITY_TEST_EUID:-$EUID}
[[ "$effective_uid" == "0" ]] || die "Run this provisioner as root."

for command_name in awk cp curl date find flock gzip grep head install ip mkdir \
    mktemp mv readlink rm sed sha1sum sort stat systemctl tr; do
    command -v "$command_name" >/dev/null 2>&1 || die "Required command is missing: $command_name"
done

# os-release(5): read /etc/os-release, else /usr/lib/os-release. On Debian
# and Ubuntu /etc/os-release is a symlink to ../usr/lib/os-release, so follow
# it, but only to a regular file inside the (test) root.
resolve_os_release() {
    local candidate path resolved
    for candidate in /etc/os-release /usr/lib/os-release; do
        path=$(rooted "$candidate") || return 1
        resolved=$(readlink -f -- "$path" 2>/dev/null) || continue
        [[ -z "$ROOT_PREFIX" || "$resolved" == "$ROOT_PREFIX"/* ]] || continue
        [[ -f "$resolved" ]] || continue
        printf '%s\n' "$resolved"
        return 0
    done
    return 1
}
OS_RELEASE="$(resolve_os_release)" || die "No readable os-release file (/etc/os-release or /usr/lib/os-release)."
readonly OS_RELEASE
os_id=$(sed -n 's/^ID=//p' "$OS_RELEASE" | head -n1 | tr -d '"'"'")
os_like=$(sed -n 's/^ID_LIKE=//p' "$OS_RELEASE" | head -n1 | tr -d '"'"'")
case " $os_id $os_like " in
    *" debian "*|*" ubuntu "*) ;;
    *) die "Only Debian and Ubuntu are supported (detected ID=${os_id:-unknown})." ;;
esac

readonly LOCK_DIR="$(rooted /run/lock)"
mkdir -p -- "$LOCK_DIR"
exec 9>"$LOCK_DIR/6dainas-security-provision.lock"
flock -n 9 || die "Another security sensor provisioning transaction is running."

readonly BACKUP_PARENT="$(rooted /var/backups/6dainas-os-security)"
mkdir -p -- "$BACKUP_PARENT"
chmod 0700 "$BACKUP_PARENT"
readonly BACKUP_DIR="$(mktemp -d "$BACKUP_PARENT/provision-$(date -u +%Y%m%dT%H%M%S%NZ)-XXXXXX")"
readonly BACKUP_DATA="$BACKUP_DIR/data"
readonly BACKUP_INDEX="$BACKUP_DIR/index.tsv"
mkdir -p -- "$BACKUP_DATA"
chmod 0700 "$BACKUP_DIR" "$BACKUP_DATA"

readonly SURICATA_CONFIG=/etc/suricata/6dainas-security.yaml
readonly SURICATA_DROPIN=/etc/systemd/system/suricata.service.d/6dainas-security.conf
readonly FAIL2BAN_JAIL=/etc/fail2ban/jail.d/6dainas-security.local
readonly DBIP_DATABASE=/var/lib/6dainas-os/security/DBIP-City-Lite.mmdb
readonly DBIP_ATTRIBUTION=/var/lib/6dainas-os/security/DBIP-City-Lite-ATTRIBUTION.txt
readonly SENSOR_STATE=/var/lib/6dainas-os/security/provision-state.env
readonly RULE_DATA=/var/lib/6dainas-os/security/suricata-update
readonly RULE_OUTPUT=/var/lib/6dainas-os/security/suricata-rules
readonly CORE_CONFIG=/etc/6dainas-os/casaos.conf

readonly -a MANAGED_PATHS=(
    "$SURICATA_CONFIG"
    "$SURICATA_DROPIN"
    "$FAIL2BAN_JAIL"
    "$DBIP_DATABASE"
    "$DBIP_ATTRIBUTION"
    "$SENSOR_STATE"
    "$RULE_DATA"
    "$RULE_OUTPUT"
    "$CORE_CONFIG"
)

# Once this provisioner owns the sensors, a later administrative stop/disable/
# mask is intentional and must survive an idempotent rerun. A first provision
# still enables both validated sensors automatically.
WAS_MANAGED=false
if [[ -f "$(rooted "$SENSOR_STATE")" ]]; then WAS_MANAGED=true; fi

reject_symlink() {
    local actual
    actual=$(rooted "$1")
    [[ ! -L "$actual" ]] || die "Refusing to replace symlink: $1"
}

snapshot_path() {
    local logical=$1 actual destination
    actual=$(rooted "$logical")
    destination="$BACKUP_DATA$logical"
    if [[ -e "$actual" || -L "$actual" ]]; then
        mkdir -p -- "$(dirname "$destination")"
        cp -a -- "$actual" "$destination"
        printf 'present\t%s\n' "$logical" >> "$BACKUP_INDEX"
    else
        printf 'missing\t%s\n' "$logical" >> "$BACKUP_INDEX"
    fi
}

for managed_path in "${MANAGED_PATHS[@]}"; do
    reject_symlink "$managed_path"
    snapshot_path "$managed_path"
done

service_state() {
    local unit=$1 enabled=not-found active=inactive
    enabled=$(systemctl is-enabled "$unit" 2>/dev/null || true)
    [[ -n "$enabled" ]] || enabled=not-found
    if systemctl is-active --quiet "$unit" 2>/dev/null; then active=active; fi
    printf '%s\t%s\t%s\n' "$unit" "$enabled" "$active" >> "$BACKUP_DIR/services.tsv"
}

service_state suricata.service
service_state fail2ban.service
service_state 6dainas.service

TRANSACTION_ACTIVE=true
ROLLBACK_RUNNING=false

# The staging mask below is a runtime mask (/run/systemd/system/<unit> ->
# /dev/null). A plain `systemctl unmask` only removes the persistent mask in
# /etc/systemd/system and leaves the runtime one in place, after which
# `systemctl enable` fails with "Unit ... is masked". Always clear both layers.
unmask_unit() {
    local unit=$1
    systemctl unmask --runtime "$unit" >/dev/null 2>&1 || true
    systemctl unmask "$unit" >/dev/null 2>&1 || true
}

unit_is_masked() {
    case "$(systemctl is-enabled "$1" 2>/dev/null || true)" in
        masked|masked-runtime) return 0 ;;
        *) return 1 ;;
    esac
}

# Rollback runs from the EXIT trap. There, a bare `return` can report the
# failing status that fired the trap (bash version dependent), which marked a
# clean rollback "incomplete". Every return below is therefore explicit.
restore_service_state() {
    local unit=$1 policy=$2 active=$3
    unmask_unit "$unit"
    case "$policy" in
        enabled|enabled-runtime|linked|linked-runtime|alias)
            systemctl enable "$unit" >/dev/null 2>&1 || true
            ;;
        masked)
            systemctl stop "$unit" >/dev/null 2>&1 || true
            systemctl mask "$unit" >/dev/null 2>&1 || true
            return 0
            ;;
        masked-runtime)
            systemctl stop "$unit" >/dev/null 2>&1 || true
            systemctl mask --runtime "$unit" >/dev/null 2>&1 || true
            return 0
            ;;
        not-found)
            # Packages installed by a failed transaction may remain cached on
            # disk, but their services must remain inert.
            systemctl disable "$unit" >/dev/null 2>&1 || true
            systemctl mask "$unit" >/dev/null 2>&1 || true
            return 0
            ;;
        *) systemctl disable "$unit" >/dev/null 2>&1 || true ;;
    esac
    if [[ "$active" == active ]]; then
        systemctl start "$unit" >/dev/null 2>&1 || return 1
    else
        systemctl stop "$unit" >/dev/null 2>&1 || true
    fi
}

rollback() {
    local rollback_failed=false state logical actual backup
    [[ "$ROLLBACK_RUNNING" == false ]] || return 1
    ROLLBACK_RUNNING=true
    log "Provisioning failed; restoring managed files and service policy."

    systemctl stop suricata.service fail2ban.service >/dev/null 2>&1 || true
    while IFS=$'\t' read -r state logical; do
        actual=$(rooted "$logical")
        backup="$BACKUP_DATA$logical"
        case "$logical" in
            "$SURICATA_CONFIG"|"$SURICATA_DROPIN"|"$FAIL2BAN_JAIL"|\
            "$DBIP_DATABASE"|"$DBIP_ATTRIBUTION"|"$SENSOR_STATE"|\
            "$RULE_DATA"|"$RULE_OUTPUT"|"$CORE_CONFIG") ;;
            *) rollback_failed=true; continue ;;
        esac
        if [[ -d "$actual" && ! -L "$actual" ]]; then
            rm -rf -- "$actual" || rollback_failed=true
        else
            rm -f -- "$actual" || rollback_failed=true
        fi
        if [[ "$state" == present ]]; then
            mkdir -p -- "$(dirname "$actual")"
            cp -a -- "$backup" "$actual" || rollback_failed=true
        fi
    done < "$BACKUP_INDEX"

    systemctl daemon-reload >/dev/null 2>&1 || rollback_failed=true
    while IFS=$'\t' read -r unit policy active; do
        restore_service_state "$unit" "$policy" "$active" || rollback_failed=true
    done < "$BACKUP_DIR/services.tsv"

    if [[ "$rollback_failed" == true ]]; then
        log "Rollback was incomplete. Services were left stopped; backup: $BACKUP_DIR"
        return 1
    fi
    log "Rollback complete. Backup retained at $BACKUP_DIR"
    return 0
}

on_exit() {
    local status=$?
    trap - EXIT ERR INT TERM HUP
    if [[ "$TRANSACTION_ACTIVE" == true && "$status" -ne 0 ]]; then
        rollback || status=70
    fi
    exit "$status"
}
trap on_exit EXIT
trap 'exit 130' INT
trap 'exit 143' TERM HUP

log "Staging Suricata and Fail2Ban while both units are masked."
systemctl mask --runtime --now suricata.service fail2ban.service >/dev/null

if [[ "$NO_PACKAGES" == false ]]; then
    command -v apt-get >/dev/null 2>&1 || die "apt-get is required."
    export DEBIAN_FRONTEND=noninteractive
    apt-get update
    apt-get install -y --no-install-recommends \
        ca-certificates curl fail2ban gzip iproute2 mmdb-bin nftables \
        python3-systemd suricata suricata-update
fi

for command_name in fail2ban-client mmdblookup suricata suricata-update; do
    command -v "$command_name" >/dev/null 2>&1 || die "Required sensor command is missing: $command_name"
done
[[ -f "$(rooted /etc/suricata/suricata.yaml)" ]] || die "The packaged Suricata configuration is missing."
[[ -f "$(rooted /etc/6dainas-os/casaos.conf)" ]] || die "Install the 6DAiNAS core before provisioning sensors."

is_physical_interface() {
    local interface=$1 sys_net
    sys_net=$(rooted "/sys/class/net/$interface")
    [[ "$interface" != lo && -e "$sys_net" && -e "$sys_net/device" ]]
}

physical_descendant() {
    local interface=$1 sys_net candidate slave
    sys_net=$(rooted "/sys/class/net/$interface")
    if is_physical_interface "$interface"; then
        printf '%s\n' "$interface"
        return 0
    fi
    for candidate in "$sys_net"/lower_* "$sys_net"/brif/*; do
        [[ -e "$candidate" ]] || continue
        candidate=${candidate##*/}
        candidate=${candidate#lower_}
        if is_physical_interface "$candidate"; then
            printf '%s\n' "$candidate"
            return 0
        fi
    done
    if [[ -r "$sys_net/bonding/slaves" ]]; then
        for slave in $(<"$sys_net/bonding/slaves"); do
            if is_physical_interface "$slave"; then
                printf '%s\n' "$slave"
                return 0
            fi
        done
    fi
    return 1
}

discover_route_interface() {
    local family line word expect_device=false candidate
    for family in -4 -6; do
        while IFS= read -r line; do
            [[ "$line" == default\ * ]] || continue
            expect_device=false
            for word in $line; do
                if [[ "$expect_device" == true ]]; then
                    candidate=$word
                    if [[ "$candidate" =~ ^[[:alnum:]_.:-]{1,64}$ && "$candidate" != lo ]]; then
                        printf '%s\n' "$candidate"
                        return 0
                    fi
                    expect_device=false
                elif [[ "$word" == dev ]]; then
                    expect_device=true
                fi
            done
        done < <(ip "$family" route show default 2>/dev/null)
    done
    return 1
}

route_interface=$(discover_route_interface) || die "No usable default-route interface was found."
capture_interface=$(physical_descendant "$route_interface") \
    || die "Default route $route_interface has no discoverable physical capture interface."
ip link show dev "$capture_interface" >/dev/null 2>&1 \
    || die "Capture interface $capture_interface is not available."

declare -a lan_subnets=()
while IFS= read -r route_line; do
    route_prefix=${route_line%% *}
    case "$route_prefix" in
        default|broadcast|local|unreachable|prohibit|blackhole|throw|nat|'') continue ;;
    esac
    if [[ "$route_prefix" =~ ^[0-9A-Fa-f:.]+/[0-9]{1,3}$ ]]; then
        case "$route_prefix" in
            127.*|169.254.*|fe80:*|ff00:*) continue ;;
        esac
        if [[ " ${lan_subnets[*]} " != *" $route_prefix "* ]]; then
            lan_subnets+=("$route_prefix")
        fi
    fi
done < <(
    ip -4 route show dev "$route_interface" scope link 2>/dev/null || true
    ip -6 route show dev "$route_interface" scope link 2>/dev/null || true
)
[[ ${#lan_subnets[@]} -gt 0 ]] || die "Could not determine the current LAN subnet for $route_interface."

declare -a trusted_networks=("10.0.0.0/8" "172.16.0.0/12" "192.168.0.0/16" "100.64.0.0/10")
for lan_subnet in "${lan_subnets[@]}"; do
    if [[ " ${trusted_networks[*]} " != *" $lan_subnet "* ]]; then
        trusted_networks+=("$lan_subnet")
    fi
done
home_net=$(IFS=,; printf '%s' "${trusted_networks[*]}")
ignore_ip="127.0.0.0/8 ::1 ${trusted_networks[*]}"
log "Default route: $route_interface; passive capture: $capture_interface; LAN: ${lan_subnets[*]}"

atomic_install() {
    local source=$1 logical_destination=$2 mode=$3 actual temporary
    actual=$(rooted "$logical_destination")
    reject_symlink "$logical_destination"
    mkdir -p -- "$(dirname "$actual")"
    temporary="${actual}.new.$$"
    if [[ "$TESTING" == 1 ]]; then
        install -m "$mode" -- "$source" "$temporary"
    else
        install -o root -g root -m "$mode" -- "$source" "$temporary"
    fi
    mv -T -- "$temporary" "$actual"
}

suricata_config_tmp="$BACKUP_DIR/6dainas-security.yaml"
cat > "$suricata_config_tmp" <<EOF
%YAML 1.1
---
# Managed by 6DAiNAS-OS. Passive IDS only: no NFQUEUE/copy-mode/copy-iface.
# --include replaces the packaged config's whole "vars" node, so every
# address and port group the ET Open rules use must be defined here, not
# just HOME_NET; otherwise thousands of rules fail with
# 'Variable "HTTP_SERVERS" is not defined'. Values follow Suricata's defaults.
vars:
  address-groups:
    HOME_NET: "[$home_net]"
    EXTERNAL_NET: "!\$HOME_NET"
    HTTP_SERVERS: "\$HOME_NET"
    SMTP_SERVERS: "\$HOME_NET"
    SQL_SERVERS: "\$HOME_NET"
    DNS_SERVERS: "\$HOME_NET"
    TELNET_SERVERS: "\$HOME_NET"
    AIM_SERVERS: "\$EXTERNAL_NET"
    DC_SERVERS: "\$HOME_NET"
    DNP3_SERVER: "\$HOME_NET"
    DNP3_CLIENT: "\$HOME_NET"
    MODBUS_CLIENT: "\$HOME_NET"
    MODBUS_SERVER: "\$HOME_NET"
    ENIP_CLIENT: "\$HOME_NET"
    ENIP_SERVER: "\$HOME_NET"
  port-groups:
    HTTP_PORTS: "80"
    SHELLCODE_PORTS: "!80"
    ORACLE_PORTS: 1521
    SSH_PORTS: 22
    DNP3_PORTS: 20000
    MODBUS_PORTS: 502
    FILE_DATA_PORTS: "[\$HTTP_PORTS,110,143]"
    FTP_PORTS: 21
    GENEVE_PORTS: 6081
    VXLAN_PORTS: 4789
    TEREDO_PORTS: 3544
    SIP_PORTS: "[5060,5061]"

default-log-dir: /var/log/suricata
default-rule-path: /var/lib/6dainas-os/security/suricata-rules
rule-files:
  - suricata.rules

stats:
  enabled: no

af-packet:
  - interface: $capture_interface
    cluster-id: 99
    cluster-type: cluster_flow
    defrag: yes
    use-mmap: yes
    tpacket-v3: yes

# Only bounded alert evidence is required by the Cyber Attack Map producer.
outputs:
  - eve-log:
      enabled: yes
      filetype: regular
      filename: eve.json
      types:
        - alert:
            payload: no
            payload-printable: no
            payload-length: no
            packet: no
            tagged-packets: no
            metadata:
              app-layer: false
              flow: true
              rule:
                metadata: true
                raw: false
                reference: false
EOF
atomic_install "$suricata_config_tmp" "$SURICATA_CONFIG" 0640

suricata_dropin_tmp="$BACKUP_DIR/6dainas-security.conf"
# The packaged unit differs between releases: Suricata 6 ships Type=forking
# with PIDFile=/run/suricata.pid, Suricata 8 (Ubuntu 26.04) ships Type=notify
# with PIDFile=/var/run/suricata/suricata.pid. Overriding only ExecStart left
# systemd waiting on a PID file the daemon never wrote ("did not take the
# steps required by its unit configuration"). Pin the whole start protocol so
# Type, PIDFile and --pidfile always agree, whatever the package ships.
# Suricata -D forks and its parent exits only once the engine is running.
cat > "$suricata_dropin_tmp" <<EOF
[Service]
Type=forking
RuntimeDirectory=suricata
PIDFile=/run/suricata/suricata.pid
ExecStart=
ExecStart=/usr/bin/suricata -D -c /etc/suricata/suricata.yaml --include /etc/suricata/6dainas-security.yaml --af-packet=$capture_interface --pidfile /run/suricata/suricata.pid
EOF
atomic_install "$suricata_dropin_tmp" "$SURICATA_DROPIN" 0644

fail2ban_tmp="$BACKUP_DIR/6dainas-security.local"
cat > "$fail2ban_tmp" <<EOF
# Managed by 6DAiNAS-OS. Local administration networks are never banned.
[DEFAULT]
backend = systemd
ignoreip = $ignore_ip
banaction = nftables-multiport
bantime = 10m
findtime = 10m
maxretry = 8

[sshd]
enabled = true
backend = systemd
mode = normal
port = ssh
maxretry = 8
findtime = 10m
bantime = 10m
EOF
atomic_install "$fail2ban_tmp" "$FAIL2BAN_JAIL" 0640

mkdir -p -- "$(rooted "$RULE_DATA")" "$(rooted "$RULE_OUTPUT")"
chmod 0750 "$(rooted "$RULE_DATA")" "$(rooted "$RULE_OUTPUT")"
suricata-update \
    --suricata-conf "$(rooted /etc/suricata/suricata.yaml)" \
    --data-dir "$(rooted "$RULE_DATA")" \
    --output "$(rooted "$RULE_OUTPUT")" \
    --no-reload --no-test --fail
[[ -s "$(rooted "$RULE_OUTPUT/suricata.rules")" ]] || die "ET Open rules were not installed."

# DB-IP publishes each month's City Lite file some time after the month
# starts, so on the 1st the current month's URL can still 404. The official
# download page lists the file it currently serves, with its SHA1: take the
# current UTC month if the page lists it, else the previous month, and only
# ever download a file whose digest the page publishes.
utc_today=$(date -u +%Y-%m-%d)
if [[ "$TESTING" == 1 && -n "${SIXDAINAS_SECURITY_TEST_UTC_DATE:-}" ]]; then
    utc_today=$SIXDAINAS_SECURITY_TEST_UTC_DATE
fi
dbip_current_month=$(date -u -d "$utc_today" +%Y-%m)
dbip_previous_month=$(date -u -d "${dbip_current_month}-01 -1 day" +%Y-%m)
dbip_url_prefix="https://download.db-ip.com/free/dbip-city-lite-"
dbip_metadata_url="https://db-ip.com/db/download/ip-to-city-lite"
if [[ "$TESTING" == 1 && -n "${SIXDAINAS_SECURITY_TEST_DBIP_URL_PREFIX:-}" ]]; then
    dbip_url_prefix=$SIXDAINAS_SECURITY_TEST_DBIP_URL_PREFIX
fi
if [[ "$TESTING" == 1 && -n "${SIXDAINAS_SECURITY_TEST_DBIP_METADATA_URL:-}" ]]; then
    dbip_metadata_url=$SIXDAINAS_SECURITY_TEST_DBIP_METADATA_URL
fi
dbip_gzip="$BACKUP_DIR/dbip-city-lite.mmdb.gz"
dbip_expanded="$BACKUP_DIR/dbip-city-lite.mmdb"
dbip_metadata="$BACKUP_DIR/dbip-city-lite-download.html"
curl --fail --silent --show-error --location \
    --proto '=https' --proto-redir '=https' --tlsv1.2 \
    --retry 3 --retry-all-errors --connect-timeout 15 --max-time 60 \
    --max-filesize 2097152 \
    --output "$dbip_metadata" "$dbip_metadata_url"

# Prints the SHA1 the download page publishes for exactly this file URL.
dbip_published_digest() {
    awk -v url="$1" '
        /SHA1SUM/ { want_digest=1; next }
        want_digest && match($0, /[0-9a-fA-F]{40}/) {
            last_digest=tolower(substr($0, RSTART, RLENGTH))
            want_digest=0
        }
        index($0, url) && last_digest != "" { print last_digest; exit }
    ' "$dbip_metadata"
}

dbip_month=
dbip_url=
expected_dbip_sha1=
if [[ "$TESTING" == 1 && -n "${SIXDAINAS_SECURITY_TEST_DBIP_URL:-}" ]]; then
    dbip_month=$dbip_current_month
    dbip_url=$SIXDAINAS_SECURITY_TEST_DBIP_URL
    expected_dbip_sha1=$(dbip_published_digest "$dbip_url")
else
    for candidate_month in "$dbip_current_month" "$dbip_previous_month"; do
        candidate_url="${dbip_url_prefix}${candidate_month}.mmdb.gz"
        candidate_sha1=$(dbip_published_digest "$candidate_url")
        if [[ "$candidate_sha1" =~ ^[0-9a-f]{40}$ ]]; then
            dbip_month=$candidate_month
            dbip_url=$candidate_url
            expected_dbip_sha1=$candidate_sha1
            break
        fi
    done
fi
[[ "$expected_dbip_sha1" =~ ^[0-9a-f]{40}$ ]] \
    || die "The official DB-IP page publishes no City Lite file for $dbip_current_month or $dbip_previous_month."
if [[ "$dbip_month" != "$dbip_current_month" ]]; then
    log "DB-IP has not published $dbip_current_month yet; using $dbip_month."
fi
curl --fail --silent --show-error --location \
    --proto '=https' --proto-redir '=https' --tlsv1.2 \
    --retry 3 --retry-all-errors --connect-timeout 15 --max-time 180 \
    --max-filesize "$MAX_DBIP_COMPRESSED_BYTES" \
    --output "$dbip_gzip" "$dbip_url"
gzip -t -- "$dbip_gzip"
(
    ulimit -f "$MAX_DBIP_EXPANDED_KIB"
    gzip -dc -- "$dbip_gzip" > "$dbip_expanded"
)
dbip_size=$(stat -c %s "$dbip_expanded")
(( dbip_size >= MIN_DBIP_BYTES )) || die "DB-IP database is unexpectedly small."
(( dbip_size <= MAX_DBIP_EXPANDED_KIB * 1024 )) || die "DB-IP database exceeds the safety limit."
actual_dbip_sha1=$(sha1sum "$dbip_expanded" | awk '{print $1}')
[[ "$actual_dbip_sha1" == "$expected_dbip_sha1" ]] \
    || die "DB-IP database digest does not match the official download page."
mmdblookup --file "$dbip_expanded" --ip 8.8.8.8 country iso_code >/dev/null
atomic_install "$dbip_expanded" "$DBIP_DATABASE" 0600

attribution_tmp="$BACKUP_DIR/DBIP-City-Lite-ATTRIBUTION.txt"
cat > "$attribution_tmp" <<'EOF'
DB-IP City Lite database
Copyright DB-IP.com
License: Creative Commons Attribution 4.0 International (CC BY 4.0)
Attribution: IP Geolocation by DB-IP — https://db-ip.com
Source and license details: https://db-ip.com/db/lite.php
EOF
atomic_install "$attribution_tmp" "$DBIP_ATTRIBUTION" 0644

update_core_security_config() {
    local config tmp mode
    config=$(rooted "$CORE_CONFIG")
    reject_symlink "$CORE_CONFIG"
    mode=$(stat -c %a "$config")
    tmp="${config}.new.$$"
    awk -v db="$DBIP_DATABASE" '
        BEGIN { in_security=0; saw_security=0; wrote_enabled=0; wrote_db=0 }
        function finish_security() {
            if (in_security && !wrote_enabled) { print "Enabled = true"; wrote_enabled=1 }
            if (in_security && !wrote_db) { print "GeoIPMMDBPath = " db; wrote_db=1 }
        }
        /^[[:space:]]*\[[^]]+\][[:space:]]*$/ {
            finish_security()
            in_security = ($0 ~ /^[[:space:]]*\[security\][[:space:]]*$/)
            if (in_security) saw_security=1
            print
            next
        }
        in_security && /^[[:space:]]*Enabled[[:space:]]*=/ {
            if (!wrote_enabled) { print "Enabled = true"; wrote_enabled=1 }
            next
        }
        in_security && /^[[:space:]]*GeoIPMMDBPath[[:space:]]*=/ {
            if (!wrote_db) { print "GeoIPMMDBPath = " db; wrote_db=1 }
            next
        }
        { print }
        END {
            finish_security()
            if (!saw_security) {
                print ""
                print "[security]"
                print "Enabled = true"
                print "GeoIPMMDBPath = " db
            }
        }
    ' "$config" > "$tmp"
    chmod "$mode" "$tmp"
    mv -T -- "$tmp" "$config"
}
update_core_security_config

state_tmp="$BACKUP_DIR/provision-state.env"
cat > "$state_tmp" <<EOF
VERSION=$SCRIPT_VERSION
ROUTE_INTERFACE=$route_interface
CAPTURE_INTERFACE=$capture_interface
LAN_SUBNETS=${lan_subnets[*]}
DBIP_MONTH=$dbip_month
DBIP_PATH=$DBIP_DATABASE
MODE=passive-af-packet-ids
EOF
atomic_install "$state_tmp" "$SENSOR_STATE" 0600

log "Validating sensor configurations before either unit is enabled."
suricata -T -c "$(rooted /etc/suricata/suricata.yaml)" \
    --include "$(rooted "$SURICATA_CONFIG")" \
    --af-packet="$capture_interface"
fail2ban-client -t

# Print what systemd knows about a sensor that failed to start, so the
# install log carries the cause instead of only "see journalctl".
report_unit_failure() {
    local unit=$1
    log "$unit failed to start. systemd status and recent journal follow."
    systemctl status --no-pager --full "$unit" 2>&1 | tail -n 20 || true
    if command -v journalctl >/dev/null 2>&1; then
        journalctl --no-pager -b -u "$unit" -n 40 2>&1 || true
    fi
}

start_sensor() {
    local unit=$1
    if ! systemctl enable --now "$unit"; then
        report_unit_failure "$unit"
        return 1
    fi
}

log "Releasing the staging mask on Suricata and Fail2Ban."
for unit in suricata.service fail2ban.service; do
    unmask_unit "$unit"
done
systemctl daemon-reload
for unit in suricata.service fail2ban.service; do
    if unit_is_masked "$unit"; then
        die "$unit is still masked after releasing the staging mask."
    fi
done
if [[ "$WAS_MANAGED" == true ]]; then
    while IFS=$'\t' read -r unit policy active; do
        case "$unit" in
            suricata.service|fail2ban.service)
                restore_service_state "$unit" "$policy" "$active"
                ;;
        esac
    done < "$BACKUP_DIR/services.tsv"
else
    start_sensor suricata.service
    start_sensor fail2ban.service
    systemctl is-active --quiet suricata.service
    systemctl is-active --quiet fail2ban.service
fi

# A running core must reload the newly selected MMDB immediately. During a
# fresh offline image build, the core is inactive and consumes it on first boot.
if systemctl is-active --quiet 6dainas.service; then
    systemctl restart 6dainas.service
    systemctl is-active --quiet 6dainas.service
fi

TRANSACTION_ACTIVE=false
printf 'status\tcommitted\n' >> "$BACKUP_DIR/transaction.tsv"
chmod 0700 "$BACKUP_DIR"

# Staging downloads and rendered candidates are not rollback material. Only
# pre-mutation data under data/ is retained, keeping the two backups bounded.
for staging_file in \
    "$suricata_config_tmp" "$suricata_dropin_tmp" "$fail2ban_tmp" \
    "$dbip_gzip" "$dbip_expanded" "$dbip_metadata" \
    "$attribution_tmp" "$state_tmp"; do
    [[ "$staging_file" == "$BACKUP_DIR"/* ]] || continue
    rm -f -- "$staging_file"
done

prune_committed_backups() {
    local -a committed=()
    local name candidate remove_count index
    while IFS= read -r name; do
        candidate="$BACKUP_PARENT/$name"
        [[ -f "$candidate/transaction.tsv" ]] || continue
        grep -qx $'status\tcommitted' "$candidate/transaction.tsv" || continue
        committed+=("$candidate")
    done < <(find "$BACKUP_PARENT" -mindepth 1 -maxdepth 1 -type d \
        -name 'provision-*' -printf '%f\n' | sort)
    remove_count=$((${#committed[@]} - 2))
    (( remove_count > 0 )) || return 0
    for ((index=0; index<remove_count; index++)); do
        candidate=${committed[$index]}
        [[ "$candidate" == "$BACKUP_PARENT"/provision-* && "$candidate" != "$BACKUP_DIR" ]] || return 1
        find "$candidate" -depth -delete
    done
}
prune_committed_backups || log "WARNING: committed backup retention cleanup failed."

log "Security sensors are active. Administrative backups: $BACKUP_DIR"
log "Suricata mode is passive AF_PACKET IDS on $capture_interface; DB-IP month is $dbip_month."
