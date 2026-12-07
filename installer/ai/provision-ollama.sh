#!/usr/bin/env bash

set -euo pipefail

readonly implementation=/usr/share/6dainas-os/ai/provision-ollama-cpu.sh

if [[ ! -f ${implementation} || -L ${implementation} || ! -x ${implementation} ]]; then
    printf '6DAiNAS AI provisioner is missing or unsafe: %s\n' "${implementation}" >&2
    exit 66
fi

exec "${implementation}" "$@"
