#!/usr/bin/env bash

set -euo pipefail

[[ ${SIXDAINAS_INSTALL_VALIDATION:-0} == 1 ]] || {
    printf 'This security provisioner mock is restricted to install validation.\n' >&2
    exit 2
}
: "${SIXDAINAS_REAL_SECURITY_PROVISIONER:?Real provisioner fixture is required}"
[[ -x ${SIXDAINAS_REAL_SECURITY_PROVISIONER} ]] || {
    printf 'Real security provisioner fixture is not executable.\n' >&2
    exit 2
}
[[ -f /etc/6dainas-os/casaos.conf ]] || {
    printf 'Core configuration did not exist before security provisioning.\n' >&2
    exit 1
}
for runtime_dir in /var/log/6dainas-os /var/lib/6dainas-os /var/run/6dainas-os; do
    [[ -d ${runtime_dir} ]] || {
        printf 'Runtime directory did not exist before security provisioning: %s\n' "${runtime_dir}" >&2
        exit 1
    }
done
# Only this install counts: a recovery of an interrupted earlier install
# restarts the old services before this install stops them again.
if [[ -f /tmp/mock-systemctl-log ]] && \
   awk '/^stop 6dainas\.service / { started = 0 } /^start 6dainas\.service / { started = 1 }
        END { exit !started }' /tmp/mock-systemctl-log; then
    printf 'Core service was started before security provisioning.\n' >&2
    exit 1
fi

printf 'invoked\n' >> /tmp/security-provisioner-invocations.log

# Mirror the provisioner's bounded live-config merge closely enough for the
# outer installer harness. The provisioner's own hermetic suite covers sensor
# configuration, package staging, validation, rollback, and service policy.
if ! grep -q '^\[security\]$' /etc/6dainas-os/casaos.conf; then
    printf '\n[security]\nEnabled = true\nGeoIPMMDBPath = /var/lib/6dainas-os/security/DBIP-City-Lite.mmdb\n' \
        >> /etc/6dainas-os/casaos.conf
fi

# Restore the real packaged implementation so post-install assertions inspect
# the release payload rather than this invocation shim.
replacement="${0}.real.$$"
install -m755 -- "${SIXDAINAS_REAL_SECURITY_PROVISIONER}" "${replacement}"
mv -f -- "${replacement}" "$0"
