#!/usr/bin/env bash

set -e

command_name=${0##*/}
if [[ "${SIXDAINAS_AI_RUNTIME_TEST:-0}" != 1 ]]; then
    exec "/usr/bin/${command_name}" "$@"
fi

case ${command_name} in
    free)
        printf '              total        used        free      shared  buff/cache   available\n'
        printf 'Mem:          16384        1024       14336           0        1024       15360\n'
        ;;
    df)
        printf 'Filesystem 1024-blocks Used Available Capacity Mounted on\n'
        printf 'mockfs 52428800 1024 52427776 1%% /\n'
        ;;
    *)
        printf 'Unsupported host-resource mock command: %s\n' "${command_name}" >&2
        exit 64
        ;;
esac
