#!/usr/bin/env bash
# Mock curl wrapper. Only intercepts requests for the uninstall script
# (install.6dainas.cloud/uninstall.sh) — emits a dummy file so install.sh
# can complete without network. All other curl invocations are passed
# through to the real curl binary at /usr/bin/curl.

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

# Scan args for the uninstall URL pattern
for arg in "$@"; do
    case "$arg" in
        *install.6dainas.cloud/uninstall.sh*)
            emit_uninstall_stub
            exit 0
            ;;
        http://127.0.0.1:*/ping)
            if consume_gateway_health_failure; then
                exit 22
            fi
            printf 'gateway-health success\n' >> "${MOCK_CURL_LOG}"
            printf 'pong\n'
            exit 0
            ;;
    esac
done

# Real curl for everything else
exec "${REAL_CURL}" "$@"
