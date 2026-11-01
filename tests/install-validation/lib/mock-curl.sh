#!/usr/bin/env bash
# Mock curl wrapper for the install-validation harness.
#
# - install.6dainas.cloud/uninstall.sh: emits a dummy uninstall script so
#   install.sh can complete without network.
# - install.6dainas.cloud/releases/<tag>/<file>: when MOCK_RELEASE_DIR is set,
#   serves <file> from that directory (honouring -o), so the installer's real
#   download + checksum verification path runs against locally packaged
#   release files. A missing file fails like an HTTP 404 with --fail (exit 22).
# - everything else is passed through to the real curl at /usr/bin/curl.

REAL_CURL=/usr/bin/curl

url="" out=""
args=("$@")
for ((i = 0; i < ${#args[@]}; i++)); do
    case "${args[i]}" in
        -o|--output) out="${args[i + 1]}"; i=$((i + 1)) ;;
        https://*|http://*) url="${args[i]}" ;;
    esac
done

# MOCK_CURL_FAIL=<substring>: requests whose URL contains it fail like a 404.
if [[ -n "${MOCK_CURL_FAIL:-}" && "${url}" == *"${MOCK_CURL_FAIL}"* ]]; then
    echo "curl: (22) The requested URL returned error: 404" >&2
    exit 22
fi

case "${url}" in
    *install.6dainas.cloud/uninstall.sh*)
        stub='#!/bin/bash
# Stub uninstall script (created by test mock for sealed container test).
echo "6DAiNAS-OS uninstall (mock — not for production)"'
        if [[ -n "${out}" ]]; then printf '%s\n' "${stub}" > "${out}"; else printf '%s\n' "${stub}"; fi
        exit 0
        ;;
    https://install.6dainas.cloud/releases/*)
        if [[ -n "${MOCK_RELEASE_DIR:-}" ]]; then
            file="${MOCK_RELEASE_DIR}/${url##*/}"
            if [[ ! -f "${file}" ]]; then
                echo "curl: (22) The requested URL returned error: 404" >&2
                exit 22
            fi
            if [[ -n "${out}" ]]; then cp "${file}" "${out}"; else cat "${file}"; fi
            exit 0
        fi
        ;;
esac

# Real curl for everything else
exec "${REAL_CURL}" "$@"
