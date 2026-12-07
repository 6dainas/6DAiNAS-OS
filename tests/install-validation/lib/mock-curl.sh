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
OUTPUT_FILE=""
EXPECT_OUTPUT=0
DATA_PAYLOAD=""
EXPECT_DATA=0
GATEWAY_FAILURE_COUNT_FILE=/tmp/mock-curl-gateway-health-failures
MOCK_CURL_LOG=/tmp/mock-curl-log

for arg in "$@"; do
    if [[ ${EXPECT_DATA} -eq 1 ]]; then
        DATA_PAYLOAD="${arg}"
        EXPECT_DATA=0
        continue
    fi
    if [[ ${EXPECT_OUTPUT} -eq 1 ]]; then
        OUTPUT_FILE="${arg}"
        EXPECT_OUTPUT=0
        continue
    fi
    case "${arg}" in
        -o|--output) EXPECT_OUTPUT=1 ;;
        --output=*) OUTPUT_FILE=${arg#--output=} ;;
        -d|--data|--data-raw|--data-binary) EXPECT_DATA=1 ;;
        --data=*|--data-raw=*|--data-binary=*) DATA_PAYLOAD=${arg#*=} ;;
    esac
done

emit_ai_response() {
    local body="$1"
    if [[ -n "${OUTPUT_FILE}" ]]; then
        printf '%s\n' "${body}" > "${OUTPUT_FILE}"
    else
        printf '%s\n' "${body}"
    fi
}

if [[ "${SIXDAINAS_AI_RUNTIME_TEST:-0}" == 1 ]]; then
    for arg in "$@"; do
        case "${arg}" in
            http://127.0.0.1:11435/api/tags)
                printf 'ai-tags\n' >> /tmp/mock-ai-curl.log
                if [[ -f /tmp/mock-ai-model-installed ]]; then
                    emit_ai_response '{"models":[{"name":"qwen3:0.6b","digest":"sha256:7df6b6e09427a769808717c0a93cadc4ae99ed4eb8bf5ca557c90846becea435"}]}'
                else
                    emit_ai_response '{"models":[]}'
                fi
                exit 0
                ;;
            http://127.0.0.1:11435/api/pull)
                printf 'ai-model-pull %s\n' "${DATA_PAYLOAD}" >> /tmp/mock-ai-curl.log
                : > /tmp/mock-ai-model-installed
                emit_ai_response '{"status":"success"}'
                exit 0
                ;;
            http://127.0.0.1:11435/api/chat)
                printf 'ai-chat %s\n' "${DATA_PAYLOAD}" >> /tmp/mock-ai-curl.log
                emit_ai_response '{"message":{"role":"assistant","content":"READY"},"done":true}'
                exit 0
                ;;
        esac
    done
fi

emit_uninstall_stub() {
    if [[ -n "${OUTPUT_FILE}" ]]; then
        printf '%s\n' \
            '#!/bin/bash' \
            '# Stub uninstall script (created by test mock for sealed container test).' \
            'echo "6DAiNAS-OS uninstall (mock — not for production)"' > "${OUTPUT_FILE}"
    else
        printf '%s\n' \
            '#!/bin/bash' \
            '# Stub uninstall script (created by test mock for sealed container test).' \
            'echo "6DAiNAS-OS uninstall (mock — not for production)"'
    fi
}

consume_gateway_health_failure() {
    local remaining

    [[ -f "${GATEWAY_FAILURE_COUNT_FILE}" ]] || return 1
    remaining=$(cat "${GATEWAY_FAILURE_COUNT_FILE}" 2>/dev/null || true)
    [[ "${remaining}" =~ ^[0-9]+$ && ${remaining} -gt 0 ]] || {
        rm -f "${GATEWAY_FAILURE_COUNT_FILE}"
        return 1
    }

    remaining=$((remaining - 1))
    if [[ ${remaining} -eq 0 ]]; then
        rm -f "${GATEWAY_FAILURE_COUNT_FILE}"
    else
        printf '%s\n' "${remaining}" > "${GATEWAY_FAILURE_COUNT_FILE}"
    fi
    printf 'gateway-health forced-failure\n' >> "${MOCK_CURL_LOG}"
    return 0
}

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
    http://127.0.0.1:*/ping)
        if consume_gateway_health_failure; then
            exit 22
        fi
        printf 'gateway-health success\n' >> "${MOCK_CURL_LOG}"
        printf 'pong\n'
        exit 0
        ;;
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
