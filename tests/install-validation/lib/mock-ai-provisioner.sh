#!/usr/bin/env bash

set -u

log=/tmp/mock-ai-provisioner.log
failure=/tmp/mock-ai-provisioner-fail
state_dir=/var/lib/6dainas-os/ai
mode=retry

while [[ $# -gt 0 ]]; do
    case $1 in
        --mode) mode=${2:-missing}; shift 2 ;;
        --force-enable) shift ;;
        *) exit 64 ;;
    esac
done

health=missing
manifest=uncommitted
transaction=open
lock=released
grep -q '^gateway-health success$' /tmp/mock-curl-log 2>/dev/null && health=passed
grep -qx 'usr/share/6dainas-os/ai/provision-ollama.sh' \
    /var/lib/6dainas-os/manifest 2>/dev/null && manifest=committed
if ! find /var/lib/6dainas-update/transactions -mindepth 1 -maxdepth 1 \
    -type d -name 'txn-*' -print -quit 2>/dev/null | grep -q .; then
    transaction=closed
fi
exec 8>/run/lock/6dainas-update.lock
if ! flock --nonblock 8; then
    lock=held
fi
exec 8>&-

printf 'call mode=%s health=%s manifest=%s transaction=%s lock=%s\n' \
    "${mode}" "${health}" "${manifest}" "${transaction}" "${lock}" >> "${log}"

mkdir -p "${state_dir}"
if [[ -f ${failure} ]]; then
    printf '{"state":"model_missing","ready":false,"runtime":"online","modelState":"missing","retryCommand":"sudo 6dainas-ai-retry"}\n' \
        > "${state_dir}/status.json"
    exit 43
fi
printf '{"state":"ready","ready":true,"runtime":"online","modelState":"installed","retryCommand":"sudo 6dainas-ai-retry"}\n' \
    > "${state_dir}/status.json"
exit 0
