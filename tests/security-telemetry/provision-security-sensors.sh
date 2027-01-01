#!/usr/bin/env bash
set -euo pipefail

repo_root=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
test_root=$(mktemp -d /tmp/6dainas-security-provision-test-XXXXXX)
trap 'find "$test_root" -depth -delete 2>/dev/null || true' EXIT

# The scripts are tracked without the executable bit; packaging sets it.
# Stage executable copies so the stable entrypoint can exec its sibling.
provisioner_dir="$test_root/provisioner"
mkdir -p "$provisioner_dir"
for script in provision-security.sh provision-security-sensors.sh; do
    install -m 0755 "$repo_root/installer/security/$script" "$provisioner_dir/$script"
done
provisioner="$provisioner_dir/provision-security.sh"

fail() {
    printf 'FAIL: %s\n' "$*" >&2
    exit 1
}

assert_contains() {
    local path=$1 pattern=$2
    grep -Eq -- "$pattern" "$path" || fail "$path does not contain: $pattern"
}

assert_not_contains() {
    local path=$1 pattern=$2
    if grep -Eq -- "$pattern" "$path"; then
        fail "$path unexpectedly contains: $pattern"
    fi
}

make_mocks() {
    local fixture=$1
    local mock_bin="$fixture/mock-bin"
    mkdir -p "$mock_bin"

    cat > "$mock_bin/systemctl" <<'MOCK'
#!/usr/bin/env bash
set -euo pipefail
printf 'systemctl %s\n' "$*" >> "$MOCK_COMMAND_LOG"
state_dir=$MOCK_STATE_DIR
mkdir -p "$state_dir"
# Unit-file state has two layers, as in systemd: a persistent policy
# (<unit>.policy: enabled, disabled, masked, or not-found) and an optional
# runtime mask (<unit>.runtime-mask, i.e. /run/systemd/system/<unit> ->
# /dev/null). A plain `unmask` clears only the persistent layer; enable and
# start refuse a unit masked in either layer.
policy_file() { printf '%s/%s.policy\n' "$state_dir" "${1//\//_}"; }
runtime_mask_file() { printf '%s/%s.runtime-mask\n' "$state_dir" "${1//\//_}"; }
active_file() { printf '%s/%s.active\n' "$state_dir" "${1//\//_}"; }
get_policy() { local f; f=$(policy_file "$1"); [[ -f "$f" ]] && cat "$f" || printf 'not-found\n'; }
get_active() { local f; f=$(active_file "$1"); [[ -f "$f" ]] && cat "$f" || printf 'inactive\n'; }
set_policy() { printf '%s\n' "$2" > "$(policy_file "$1")"; }
set_active() { printf '%s\n' "$2" > "$(active_file "$1")"; }
effective_policy() {
    if [[ -f $(runtime_mask_file "$1") ]]; then printf 'masked-runtime\n'; else get_policy "$1"; fi
}
is_masked() { [[ $(effective_policy "$1") == masked || $(effective_policy "$1") == masked-runtime ]]; }

command_name=${1:-}
shift || true
runtime=false
now=false
units=()
for argument in "$@"; do
    case "$argument" in
        --runtime) runtime=true ;;
        --now) now=true ;;
        -*) ;;
        *) units+=("$argument") ;;
    esac
done
case "$command_name" in
    is-enabled)
        unit=${units[0]:?}
        policy=$(effective_policy "$unit")
        printf '%s\n' "$policy"
        [[ "$policy" != not-found && "$policy" != disabled ]]
        ;;
    is-active)
        quiet=false
        [[ " $* " != *" --quiet "* ]] || quiet=true
        unit=${units[0]:?}
        active=$(get_active "$unit")
        [[ "$quiet" == true ]] || printf '%s\n' "$active"
        [[ "$active" == active ]]
        ;;
    mask)
        for unit in "${units[@]}"; do
            if [[ "$runtime" == true ]]; then
                : > "$(runtime_mask_file "$unit")"
            else
                set_policy "$unit" masked
            fi
            [[ "$now" == false ]] || set_active "$unit" inactive
        done
        ;;
    unmask)
        for unit in "${units[@]}"; do
            if [[ "$runtime" == true ]]; then
                rm -f -- "$(runtime_mask_file "$unit")"
            elif [[ $(get_policy "$unit") == masked ]]; then
                set_policy "$unit" disabled
            fi
        done
        ;;
    enable)
        for unit in "${units[@]}"; do
            if is_masked "$unit"; then
                printf 'Failed to enable unit: Unit %s is masked\n' "$unit" >&2
                exit 1
            fi
            if [[ "$now" == true && ${MOCK_FAIL_ENABLE_UNIT:-} == "$unit" ]]; then
                exit 1
            fi
            set_policy "$unit" enabled
            [[ "$now" == false ]] || set_active "$unit" active
        done
        ;;
    disable)
        for unit in "${units[@]}"; do
            [[ $(get_policy "$unit") == masked ]] || set_policy "$unit" disabled
        done
        ;;
    start|restart)
        for unit in "${units[@]}"; do
            if is_masked "$unit"; then
                printf 'Failed to start %s: Unit %s is masked.\n' "$unit" "$unit" >&2
                exit 1
            fi
            set_active "$unit" active
        done
        ;;
    stop)
        for unit in "${units[@]}"; do set_active "$unit" inactive; done
        ;;
    status)
        for unit in "${units[@]}"; do
            printf '%s - mock\n   Active: %s\n' "$unit" "$(get_active "$unit")"
        done
        [[ $(get_active "${units[0]}") == active ]]
        ;;
    daemon-reload) ;;
    *) printf 'unsupported mock systemctl command: %s\n' "$command_name" >&2; exit 2 ;;
esac
MOCK

    cat > "$mock_bin/ip" <<'MOCK'
#!/usr/bin/env bash
set -euo pipefail
printf 'ip %s\n' "$*" >> "$MOCK_COMMAND_LOG"
case "$*" in
    '-4 route show default')
        printf 'default via 10.0.0.1 dev br0 proto dhcp metric 100\n'
        ;;
    '-6 route show default') ;;
    'link show dev enp0s31f6')
        printf '2: enp0s31f6: <BROADCAST,MULTICAST,UP,LOWER_UP>\n'
        ;;
    '-4 route show dev br0 scope link')
        printf '10.0.0.0/24 proto kernel scope link src 10.0.0.6\n'
        ;;
    '-6 route show dev br0 scope link')
        printf 'fd42:6d::/64 proto kernel metric 256 pref medium\n'
        ;;
    *) printf 'unsupported mock ip command: %s\n' "$*" >&2; exit 2 ;;
esac
MOCK

    cat > "$mock_bin/apt-get" <<'MOCK'
#!/usr/bin/env bash
set -euo pipefail
printf 'apt-get %s\n' "$*" >> "$MOCK_COMMAND_LOG"
MOCK

    cat > "$mock_bin/curl" <<'MOCK'
#!/usr/bin/env bash
set -euo pipefail
printf 'curl %s\n' "$*" >> "$MOCK_COMMAND_LOG"
output=
url=
while [[ $# -gt 0 ]]; do
    case "$1" in
        -o|--output) output=$2; shift 2 ;;
        -*) shift ;;
        *) url=$1; shift ;;
    esac
done
[[ -n "$output" ]]
if [[ "$url" == "$MOCK_DBIP_METADATA_URL" ]]; then
    cat > "$output" <<EOF
<dt>SHA1SUM</dt>
<dd class="small">$MOCK_DBIP_SHA1</dd>
<a href='$MOCK_DBIP_URL'>Download IP to City Lite MMDB</a>
EOF
else
    # Like download.db-ip.com, serve only the file the page lists: any other
    # month's URL is a 404.
    if [[ -n "${MOCK_DBIP_STRICT:-}" && "$url" != "$MOCK_DBIP_URL" ]]; then
        printf 'curl: (22) The requested URL returned error: 404\n' >&2
        exit 22
    fi
    cp -- "$MOCK_DBIP_GZIP" "$output"
fi
MOCK

    cat > "$mock_bin/suricata-update" <<'MOCK'
#!/usr/bin/env bash
set -euo pipefail
printf 'suricata-update %s\n' "$*" >> "$MOCK_COMMAND_LOG"
output=
while [[ $# -gt 0 ]]; do
    case "$1" in
        -o|--output) output=$2; shift 2 ;;
        *) shift ;;
    esac
done
[[ -n "$output" ]]
mkdir -p "$output"
printf 'alert tcp any any -> any any (msg:"fixture"; sid:1; rev:1;)\n' > "$output/suricata.rules"
MOCK

    cat > "$mock_bin/suricata" <<'MOCK'
#!/usr/bin/env bash
set -euo pipefail
printf 'suricata %s\n' "$*" >> "$MOCK_COMMAND_LOG"
[[ " $* " == *' -T '* ]]
MOCK

    cat > "$mock_bin/fail2ban-client" <<'MOCK'
#!/usr/bin/env bash
set -euo pipefail
printf 'fail2ban-client %s\n' "$*" >> "$MOCK_COMMAND_LOG"
[[ " $* " == ' -t ' ]]
MOCK

    cat > "$mock_bin/mmdblookup" <<'MOCK'
#!/usr/bin/env bash
set -euo pipefail
printf 'mmdblookup %s\n' "$*" >> "$MOCK_COMMAND_LOG"
[[ -z ${MOCK_FAIL_MMDB:-} ]]
MOCK

    chmod +x "$mock_bin"/*
}

make_fixture() {
    local fixture=$1
    mkdir -p \
        "$fixture/root/etc/suricata" \
        "$fixture/root/etc/6dainas-os" \
        "$fixture/root/sys/class/net/br0/brif/enp0s31f6" \
        "$fixture/root/sys/class/net/enp0s31f6/device" \
        "$fixture/state"
    # Same layout as Debian and Ubuntu: /etc/os-release -> ../usr/lib/os-release.
    mkdir -p "$fixture/root/usr/lib"
    printf 'ID=ubuntu\nID_LIKE=debian\n' > "$fixture/root/usr/lib/os-release"
    ln -s ../usr/lib/os-release "$fixture/root/etc/os-release"
    printf '%%YAML 1.1\n---\n' > "$fixture/root/etc/suricata/suricata.yaml"
    cat > "$fixture/root/etc/6dainas-os/casaos.conf" <<'EOF'
[app]
AdminOption = keep-me

[security]
Enabled = false
GeoIPMMDBPath = /admin/custom.mmdb
RetentionHours = 42

[common]
RuntimePath = /var/run/6dainas-os
EOF
    dd if=/dev/zero of="$fixture/dbip.mmdb" bs=1M count=2 status=none
    gzip -c "$fixture/dbip.mmdb" > "$fixture/dbip.mmdb.gz"
    sha1sum "$fixture/dbip.mmdb" | awk '{print $1}' > "$fixture/dbip.sha1"
    : > "$fixture/commands.log"
    printf 'enabled\n' > "$fixture/state/6dainas.service.policy"
    printf 'active\n' > "$fixture/state/6dainas.service.active"
    make_mocks "$fixture"
}

run_provisioner() {
    local fixture=$1
    shift
    env \
        PATH="$fixture/mock-bin:$PATH" \
        MOCK_COMMAND_LOG="$fixture/commands.log" \
        MOCK_STATE_DIR="$fixture/state" \
        MOCK_DBIP_GZIP="$fixture/dbip.mmdb.gz" \
        MOCK_DBIP_SHA1="$(<"$fixture/dbip.sha1")" \
        MOCK_DBIP_URL=https://download.db-ip.invalid/fixture.mmdb.gz \
        MOCK_DBIP_METADATA_URL=https://db-ip.invalid/fixture.html \
        SIXDAINAS_SECURITY_TESTING=1 \
        SIXDAINAS_SECURITY_TEST_EUID=0 \
        SIXDAINAS_SECURITY_TEST_ROOT="$fixture/root" \
        SIXDAINAS_SECURITY_TEST_DBIP_URL=https://download.db-ip.invalid/fixture.mmdb.gz \
        SIXDAINAS_SECURITY_TEST_DBIP_METADATA_URL=https://db-ip.invalid/fixture.html \
        "$@" \
        "$provisioner"
}

# Explicit root is checked before any target filesystem mutation.
nonroot="$test_root/nonroot"
mkdir -p "$nonroot"
make_mocks "$nonroot"
if env PATH="$nonroot/mock-bin:$PATH" \
    SIXDAINAS_SECURITY_TESTING=1 SIXDAINAS_SECURITY_TEST_EUID=1000 \
    SIXDAINAS_SECURITY_TEST_ROOT="$nonroot/root" \
    "$provisioner" --no-packages >"$nonroot/output" 2>&1; then
    fail 'non-root invocation was accepted'
fi
assert_contains "$nonroot/output" 'Run this provisioner as root'
[[ ! -e "$nonroot/root/var" ]] || fail 'non-root invocation mutated the target root'

# Happy path: physical bridge descendant, passive IDS, trusted management
# networks, ET Open, DB-IP, config merge, and validation-before-enable.
happy="$test_root/happy"
make_fixture "$happy"
mkdir -p "$happy/root/var/backups/6dainas-os-security/provision-00000000000000000000Z-INCOMPLETE"
run_provisioner "$happy"

suricata_yaml="$happy/root/etc/suricata/6dainas-security.yaml"
suricata_dropin="$happy/root/etc/systemd/system/suricata.service.d/6dainas-security.conf"
fail2ban_jail="$happy/root/etc/fail2ban/jail.d/6dainas-security.local"
core_config="$happy/root/etc/6dainas-os/casaos.conf"
dbip="$happy/root/var/lib/6dainas-os/security/DBIP-City-Lite.mmdb"

assert_contains "$suricata_yaml" 'HOME_NET: "\[10\.0\.0\.0/8,172\.16\.0\.0/12,192\.168\.0\.0/16,100\.64\.0\.0/10,10\.0\.0\.0/24,fd42:6d::/64\]"'
assert_contains "$suricata_yaml" 'interface: enp0s31f6'
# --include replaces the packaged "vars" node, so the include must define every
# group ET Open rules reference (a missing HTTP_SERVERS fails thousands of rules).
for group in EXTERNAL_NET HTTP_SERVERS SMTP_SERVERS SQL_SERVERS DNS_SERVERS \
    TELNET_SERVERS AIM_SERVERS DC_SERVERS DNP3_SERVER DNP3_CLIENT MODBUS_CLIENT \
    MODBUS_SERVER ENIP_CLIENT ENIP_SERVER HTTP_PORTS SHELLCODE_PORTS ORACLE_PORTS \
    SSH_PORTS DNP3_PORTS MODBUS_PORTS FILE_DATA_PORTS FTP_PORTS GENEVE_PORTS \
    VXLAN_PORTS TEREDO_PORTS; do
    assert_contains "$suricata_yaml" "^[[:space:]]+${group}: "
done
assert_contains "$suricata_yaml" '^[[:space:]]+HTTP_SERVERS: "\$HOME_NET"$'
assert_contains "$suricata_yaml" '^[[:space:]]+payload: no$'
assert_contains "$suricata_yaml" '^[[:space:]]+payload-printable: no$'
assert_contains "$suricata_yaml" '^[[:space:]]+packet: no$'
assert_not_contains "$suricata_yaml" '^[[:space:]]*(copy-mode|copy-iface|nfq)'
assert_not_contains "$suricata_yaml" '^[[:space:]]+- (http|dns|flow|fileinfo):'
assert_contains "$suricata_dropin" '--af-packet=enp0s31f6'
# The drop-in must pin the start protocol: the packaged unit is Type=forking
# on Suricata 6 but Type=notify with another PIDFile on Suricata 8, and an
# ExecStart-only override left systemd waiting on a PID file never written.
assert_contains "$suricata_dropin" '^Type=forking$'
assert_contains "$suricata_dropin" '^RuntimeDirectory=suricata$'
dropin_pidfile=$(sed -n 's/^PIDFile=//p' "$suricata_dropin")
[[ "$dropin_pidfile" == /run/suricata/suricata.pid ]] || fail "unexpected PIDFile: $dropin_pidfile"
exec_pidfile=$(sed -n 's/^ExecStart=\/usr\/bin\/suricata -D .* --pidfile \([^ ]*\)$/\1/p' "$suricata_dropin")
[[ "$exec_pidfile" == "$dropin_pidfile" ]] || fail "Suricata --pidfile ($exec_pidfile) does not match PIDFile ($dropin_pidfile)"
[[ $(grep -c '^ExecStart=$' "$suricata_dropin") -eq 1 ]] || fail 'packaged ExecStart is not reset exactly once'
assert_not_contains "$suricata_dropin" '(NFQUEUE|--nfq|--copy)'
assert_contains "$fail2ban_jail" '^backend = systemd$'
assert_contains "$fail2ban_jail" '^banaction = nftables-multiport$'
assert_contains "$fail2ban_jail" '^ignoreip = 127\.0\.0\.0/8 ::1 10\.0\.0\.0/8 172\.16\.0\.0/12 192\.168\.0\.0/16 100\.64\.0\.0/10 10\.0\.0\.0/24 fd42:6d::/64$'
assert_contains "$core_config" '^AdminOption = keep-me$'
assert_contains "$core_config" '^RetentionHours = 42$'
assert_contains "$core_config" '^Enabled = true$'
assert_contains "$core_config" '^GeoIPMMDBPath = /var/lib/6dainas-os/security/DBIP-City-Lite\.mmdb$'
[[ $(grep -c '^Enabled[[:space:]]*=' "$core_config") -eq 1 ]] || fail 'Enabled was duplicated'
[[ $(grep -c '^GeoIPMMDBPath[[:space:]]*=' "$core_config") -eq 1 ]] || fail 'GeoIP path was duplicated'
[[ $(stat -c %a "$dbip") == 600 ]] || fail 'DB-IP database mode is not 0600'
[[ -s "$happy/root/var/lib/6dainas-os/security/suricata-rules/suricata.rules" ]] || fail 'ET Open rules are missing'
assert_contains "$happy/root/var/lib/6dainas-os/security/DBIP-City-Lite-ATTRIBUTION.txt" 'Creative Commons Attribution 4\.0'
assert_contains "$happy/root/var/lib/6dainas-os/security/provision-state.env" '^MODE=passive-af-packet-ids$'

mask_line=$(grep -n -m1 '^systemctl mask --runtime --now' "$happy/commands.log" | cut -d: -f1)
apt_line=$(grep -n -m1 '^apt-get install' "$happy/commands.log" | cut -d: -f1)
suricata_test_line=$(grep -n -m1 '^suricata -T ' "$happy/commands.log" | cut -d: -f1)
fail2ban_test_line=$(grep -n -m1 '^fail2ban-client -t$' "$happy/commands.log" | cut -d: -f1)
enable_line=$(grep -n -m1 '^systemctl enable --now suricata.service$' "$happy/commands.log" | cut -d: -f1)
(( mask_line < apt_line )) || fail 'units were not masked before package installation'
(( suricata_test_line < enable_line && fail2ban_test_line < enable_line )) || fail 'services enabled before validation'
assert_contains "$happy/commands.log" '^apt-get install .*fail2ban.*mmdb-bin.*nftables.*python3-systemd.*suricata.*suricata-update$'
assert_contains "$happy/commands.log" '^suricata-update .*--no-reload --no-test --fail$'
assert_contains "$happy/commands.log" '^systemctl restart 6dainas\.service$'
# The staging mask is a runtime mask. It must be released with --runtime
# (a plain unmask leaves /run/systemd/system/<unit> -> /dev/null in place).
unmask_line=$(grep -n -m1 '^systemctl unmask --runtime suricata\.service$' "$happy/commands.log" | cut -d: -f1)
[[ -n "$unmask_line" ]] || fail 'runtime staging mask was not released'
(( unmask_line < enable_line )) || fail 'Suricata was enabled before its runtime mask was released'
for unit in suricata.service fail2ban.service; do
    [[ ! -e "$happy/state/$unit.runtime-mask" ]] || fail "$unit runtime mask survived provisioning"
    [[ $(<"$happy/state/$unit.policy") == enabled ]] || fail "$unit is not enabled"
    [[ $(<"$happy/state/$unit.active") == active ]] || fail "$unit is not active"
done

# A second run must converge without duplicate INI keys or changed managed
# configuration.
before_sum=$(sha256sum "$suricata_yaml" "$suricata_dropin" "$fail2ban_jail" "$core_config" | sha256sum)
run_provisioner "$happy"
after_sum=$(sha256sum "$suricata_yaml" "$suricata_dropin" "$fail2ban_jail" "$core_config" | sha256sum)
[[ "$before_sum" == "$after_sum" ]] || fail 'idempotent rerun changed managed configuration'
[[ $(grep -c '^Enabled[[:space:]]*=' "$core_config") -eq 1 ]] || fail 'rerun duplicated Enabled'
[[ $(grep -c '^GeoIPMMDBPath[[:space:]]*=' "$core_config") -eq 1 ]] || fail 'rerun duplicated GeoIP path'
run_provisioner "$happy"
committed_backups=$(find "$happy/root/var/backups/6dainas-os-security" -mindepth 2 -maxdepth 2 \
    -type f -name transaction.tsv -exec grep -l $'^status\tcommitted$' {} + | wc -l)
[[ "$committed_backups" -eq 2 ]] || fail 'committed backup retention is not bounded at two'
[[ -d "$happy/root/var/backups/6dainas-os-security/provision-00000000000000000000Z-INCOMPLETE" ]] \
    || fail 'incomplete backup was pruned'

# Once provisioned, an administrator's explicit disable remains authoritative
# on later maintenance runs.
printf 'disabled\n' > "$happy/state/suricata.service.policy"
printf 'inactive\n' > "$happy/state/suricata.service.active"
printf 'disabled\n' > "$happy/state/fail2ban.service.policy"
printf 'inactive\n' > "$happy/state/fail2ban.service.active"
run_provisioner "$happy"
[[ $(<"$happy/state/suricata.service.policy") == disabled ]] || fail 'admin-disabled Suricata was re-enabled'
[[ $(<"$happy/state/suricata.service.active") == inactive ]] || fail 'admin-stopped Suricata was restarted'
[[ $(<"$happy/state/fail2ban.service.policy") == disabled ]] || fail 'admin-disabled Fail2Ban was re-enabled'
[[ $(<"$happy/state/fail2ban.service.active") == inactive ]] || fail 'admin-stopped Fail2Ban was restarted'

# Failure after mutation restores byte-exact admin files and the original
# service policy. Newly downloaded artifacts must not survive.
rollback_fixture="$test_root/rollback"
make_fixture "$rollback_fixture"
mkdir -p \
    "$rollback_fixture/root/etc/systemd/system/suricata.service.d" \
    "$rollback_fixture/root/etc/fail2ban/jail.d" \
    "$rollback_fixture/root/var/lib/6dainas-os/security"
printf 'admin-suricata\n' > "$rollback_fixture/root/etc/suricata/6dainas-security.yaml"
printf 'admin-dropin\n' > "$rollback_fixture/root/etc/systemd/system/suricata.service.d/6dainas-security.conf"
printf 'admin-jail\n' > "$rollback_fixture/root/etc/fail2ban/jail.d/6dainas-security.local"
printf 'admin-mmdb\n' > "$rollback_fixture/root/var/lib/6dainas-os/security/DBIP-City-Lite.mmdb"
printf 'enabled\n' > "$rollback_fixture/state/suricata.service.policy"
printf 'active\n' > "$rollback_fixture/state/suricata.service.active"
printf 'enabled\n' > "$rollback_fixture/state/fail2ban.service.policy"
printf 'active\n' > "$rollback_fixture/state/fail2ban.service.active"
find "$rollback_fixture/root" -type f -print0 | sort -z | xargs -0 sha256sum > "$rollback_fixture/before.sha"

if run_provisioner "$rollback_fixture" MOCK_FAIL_ENABLE_UNIT=fail2ban.service \
    >"$rollback_fixture/output" 2>&1; then
    fail 'injected service start failure unexpectedly succeeded'
fi
find "$rollback_fixture/root" -type f \
    ! -path '*/var/backups/6dainas-os-security/*' \
    ! -path '*/run/lock/6dainas-security-provision.lock' \
    -print0 | sort -z | xargs -0 sha256sum > "$rollback_fixture/after.sha"
sed -E 's#  .*/root/#  ROOT/#' "$rollback_fixture/before.sha" > "$rollback_fixture/before.normalized"
sed -E 's#  .*/root/#  ROOT/#' "$rollback_fixture/after.sha" > "$rollback_fixture/after.normalized"
cmp -s "$rollback_fixture/before.normalized" "$rollback_fixture/after.normalized" \
    || fail 'rollback did not restore admin files byte-exactly'
[[ $(<"$rollback_fixture/state/suricata.service.policy") == enabled ]] || fail 'Suricata enable policy was not restored'
[[ $(<"$rollback_fixture/state/suricata.service.active") == active ]] || fail 'Suricata active state was not restored'
[[ $(<"$rollback_fixture/state/fail2ban.service.policy") == enabled ]] || fail 'Fail2Ban enable policy was not restored'
[[ $(<"$rollback_fixture/state/fail2ban.service.active") == active ]] || fail 'Fail2Ban active state was not restored'
assert_contains "$rollback_fixture/output" 'Rollback complete'
for unit in suricata.service fail2ban.service; do
    [[ ! -e "$rollback_fixture/state/$unit.runtime-mask" ]] || fail "$unit runtime mask survived rollback"
done

# Month rollover: on 1 January DB-IP still serves December's file. The
# provisioner must take the month the official page lists instead of
# requesting the unpublished current month (which 404s).
rollover="$test_root/rollover"
make_fixture "$rollover"
run_provisioner "$rollover" \
    SIXDAINAS_SECURITY_TEST_DBIP_URL= \
    SIXDAINAS_SECURITY_TEST_UTC_DATE=2027-01-01 \
    SIXDAINAS_SECURITY_TEST_DBIP_URL_PREFIX=https://download.db-ip.invalid/dbip-city-lite- \
    MOCK_DBIP_URL=https://download.db-ip.invalid/dbip-city-lite-2026-12.mmdb.gz \
    MOCK_DBIP_STRICT=1 \
    >"$rollover/output" 2>&1 || { cat "$rollover/output" >&2; fail 'month rollover did not fall back to the published month'; }
assert_contains "$rollover/output" 'DB-IP has not published 2027-01 yet; using 2026-12\.'
assert_contains "$rollover/commands.log" '^curl .*dbip-city-lite-2026-12\.mmdb\.gz$'
assert_not_contains "$rollover/commands.log" 'dbip-city-lite-2027-01'
assert_contains "$rollover/root/var/lib/6dainas-os/security/provision-state.env" '^DBIP_MONTH=2026-12$'

# When the page already lists the current month, that month is used.
current="$test_root/current-month"
make_fixture "$current"
run_provisioner "$current" \
    SIXDAINAS_SECURITY_TEST_DBIP_URL= \
    SIXDAINAS_SECURITY_TEST_UTC_DATE=2027-01-15 \
    SIXDAINAS_SECURITY_TEST_DBIP_URL_PREFIX=https://download.db-ip.invalid/dbip-city-lite- \
    MOCK_DBIP_URL=https://download.db-ip.invalid/dbip-city-lite-2027-01.mmdb.gz \
    MOCK_DBIP_STRICT=1 \
    >"$current/output" 2>&1 || { cat "$current/output" >&2; fail 'current-month DB-IP download failed'; }
assert_not_contains "$current/output" 'has not published'
assert_contains "$current/root/var/lib/6dainas-os/security/provision-state.env" '^DBIP_MONTH=2027-01$'

# A page that lists neither month fails cleanly, before any download.
stale="$test_root/stale-month"
make_fixture "$stale"
if run_provisioner "$stale" \
    SIXDAINAS_SECURITY_TEST_DBIP_URL= \
    SIXDAINAS_SECURITY_TEST_UTC_DATE=2027-03-02 \
    SIXDAINAS_SECURITY_TEST_DBIP_URL_PREFIX=https://download.db-ip.invalid/dbip-city-lite- \
    MOCK_DBIP_URL=https://download.db-ip.invalid/dbip-city-lite-2026-12.mmdb.gz \
    MOCK_DBIP_STRICT=1 \
    >"$stale/output" 2>&1; then
    fail 'a stale DB-IP page was accepted'
fi
assert_contains "$stale/output" 'publishes no City Lite file for 2027-03 or 2027-02'
assert_not_contains "$stale/commands.log" '^curl .*\.mmdb\.gz$'
assert_contains "$stale/output" 'Rollback complete'

# A failed first install (sensors not installed before the transaction)
# leaves both sensors persistently masked and stopped, with no stray runtime
# mask. Rerunning the provisioner on that host must recover without a
# reinstall.
fresh_fail="$test_root/fresh-fail"
make_fixture "$fresh_fail"
if run_provisioner "$fresh_fail" MOCK_FAIL_ENABLE_UNIT=fail2ban.service \
    >"$fresh_fail/output" 2>&1; then
    fail 'injected first-install failure unexpectedly succeeded'
fi
assert_contains "$fresh_fail/output" 'Rollback complete'
# A sensor that fails to start puts systemd's own status in the install log.
assert_contains "$fresh_fail/output" 'fail2ban\.service failed to start'
assert_contains "$fresh_fail/commands.log" '^systemctl status --no-pager --full fail2ban\.service$'
for unit in suricata.service fail2ban.service; do
    [[ ! -e "$fresh_fail/state/$unit.runtime-mask" ]] || fail "$unit runtime mask survived first-install rollback"
    [[ $(<"$fresh_fail/state/$unit.policy") == masked ]] || fail "$unit was not left inert after first-install rollback"
    [[ $(<"$fresh_fail/state/$unit.active") == inactive ]] || fail "$unit was left running after first-install rollback"
done
[[ ! -e "$fresh_fail/root/var/lib/6dainas-os/security/provision-state.env" ]] \
    || fail 'first-install rollback left provisioner state behind'
run_provisioner "$fresh_fail" >"$fresh_fail/retry-output" 2>&1 \
    || fail 'rerun after a rolled-back first install did not recover'
for unit in suricata.service fail2ban.service; do
    [[ $(<"$fresh_fail/state/$unit.policy") == enabled ]] || fail "$unit is not enabled after recovery"
    [[ $(<"$fresh_fail/state/$unit.active") == active ]] || fail "$unit is not active after recovery"
done

printf 'PASS: security sensor provisioning is root-only, passive, private, idempotent, validated before enable, and rollback-safe\n'
