#!/usr/bin/env bash

set -euo pipefail
export PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin
export DOCKER_CLIENT_TIMEOUT=30
umask 077

readonly pins_file=${SIXDAINAS_AI_PINS_FILE:-/usr/share/6dainas-os/ai/ollama-pins.env}
readonly state_dir=${SIXDAINAS_AI_STATE_DIR:-/var/lib/6dainas-os/ai}
readonly status_file=${state_dir}/status.json
readonly managed_marker=${state_dir}/managed
readonly runtime_config=${state_dir}/runtime.env
readonly models_dir=${state_dir}/models
readonly legacy_model_dir=${state_dir}/ollama
readonly unit_name=6dainas-ollama.service
readonly endpoint=${SIXDAINAS_AI_ENDPOINT:-http://127.0.0.1:11435}
readonly retry_command='sudo 6dainas-ai-retry'
readonly lock_file=${SIXDAINAS_AI_LOCK_FILE:-/run/lock/6dainas-ai-provision.lock}
readonly phase_timeout_seconds=900
# The runtime image is a 3.3 GB download, too much for the phase deadline on an
# ordinary home connection. It gets its own limit: an hour allows about 1 MB/s.
readonly image_pull_timeout_seconds=3600

phase_started=${SECONDS}

mode=retry
force_enable=0

while [[ $# -gt 0 ]]; do
    case $1 in
        --mode)
            [[ $# -ge 2 ]] || { printf 'Missing value for --mode.\n' >&2; exit 64; }
            mode=$2
            shift 2
            ;;
        --force-enable)
            force_enable=1
            shift
            ;;
        *)
            printf 'Unknown 6DAiNAS AI provisioner option: %s\n' "$1" >&2
            exit 64
            ;;
    esac
done
case ${mode} in install|update|retry) ;; *) printf 'Invalid provisioning mode: %s\n' "${mode}" >&2; exit 64 ;; esac

[[ ${EUID} -eq 0 ]] || {
    printf '6DAiNAS AI provisioning must run as root.\n' >&2
    exit 77
}
[[ -f ${pins_file} && ! -L ${pins_file} ]] || {
    printf '6DAiNAS Ollama pin file is missing or unsafe.\n' >&2
    exit 66
}
# shellcheck source=/dev/null
source "${pins_file}"

resolve_pinned_image() {
    local digest
    case $(uname -m) in
        x86_64|amd64) digest=${SIXDAINAS_OLLAMA_AMD64_DIGEST} ;;
        aarch64|arm64) digest=${SIXDAINAS_OLLAMA_ARM64_DIGEST} ;;
        *) return 64 ;;
    esac
    printf '%s:%s@%s\n' \
        "${SIXDAINAS_OLLAMA_IMAGE_REPOSITORY}" \
        "${SIXDAINAS_OLLAMA_IMAGE_VERSION}" \
        "${digest}"
}

write_status() {
    local state=$1 runtime=$2 model_state=$3 detail=$4 ready=false temp updated
    [[ ${state} == ready ]] && ready=true
    updated=$(date -u +%Y-%m-%dT%H:%M:%SZ)
    temp=$(mktemp "${state_dir}/.status.XXXXXXXX")
    printf '{\n' > "${temp}"
    printf '  "state": "%s",\n' "${state}" >> "${temp}"
    printf '  "ready": %s,\n' "${ready}" >> "${temp}"
    printf '  "runtime": "%s",\n' "${runtime}" >> "${temp}"
    printf '  "modelState": "%s",\n' "${model_state}" >> "${temp}"
    printf '  "detail": "%s",\n' "${detail}" >> "${temp}"
    printf '  "model": "%s",\n' "${SIXDAINAS_OLLAMA_MODEL}" >> "${temp}"
    printf '  "modelDigest": "%s",\n' "${SIXDAINAS_OLLAMA_MODEL_DIGEST}" >> "${temp}"
    printf '  "endpoint": "%s",\n' "${endpoint}" >> "${temp}"
    printf '  "retryCommand": "%s",\n' "${retry_command}" >> "${temp}"
    printf '  "updatedAt": "%s"\n' "${updated}" >> "${temp}"
    printf '}\n' >> "${temp}"
    chmod 0644 "${temp}"
    mv -f -- "${temp}" "${status_file}"
}

unit_file_state() {
    local state
    state=$(systemctl is-enabled "${unit_name}" 2>/dev/null || true)
    printf '%s\n' "${state%%$'\n'*}"
}

restore_unit_policy() {
    local state=$1
    case ${state} in
        enabled) systemctl unmask "${unit_name}" >/dev/null 2>&1 || true; systemctl enable "${unit_name}" >/dev/null 2>&1 || true ;;
        disabled) systemctl unmask "${unit_name}" >/dev/null 2>&1 || true; systemctl disable "${unit_name}" >/dev/null 2>&1 || true ;;
        masked) systemctl disable "${unit_name}" >/dev/null 2>&1 || true; systemctl mask --force "${unit_name}" >/dev/null 2>&1 || true ;;
        masked-runtime) systemctl disable "${unit_name}" >/dev/null 2>&1 || true; systemctl mask --runtime --force "${unit_name}" >/dev/null 2>&1 || true ;;
    esac
}

write_runtime_config() {
    local image=$1 model_dir=$2 temp
    temp=$(mktemp "${state_dir}/.runtime.XXXXXXXX")
    printf 'OLLAMA_RUNTIME_IMAGE=%s\n' "${image}" > "${temp}"
    printf 'OLLAMA_MODEL_DIR=%s\n' "${model_dir}" >> "${temp}"
    chmod 0600 "${temp}"
    mv -f -- "${temp}" "${runtime_config}"
}

runtime_config_model_dir() {
    local value lines
    [[ -f ${runtime_config} && ! -L ${runtime_config} ]] || return 1
    value=$(sed -n 's/^OLLAMA_MODEL_DIR=//p' "${runtime_config}")
    lines=$(grep -c '^OLLAMA_MODEL_DIR=' "${runtime_config}" || true)
    if [[ ${lines} -eq 0 && -d ${legacy_model_dir} && ! -L ${legacy_model_dir} ]]; then
        printf '%s\n' "${legacy_model_dir}"
        return 0
    fi
    [[ ${lines} -eq 1 ]] || return 1
    case ${value} in
        "${models_dir}"/generation.*|"${legacy_model_dir}") ;;
        *) return 1 ;;
    esac
    [[ -d ${value} && ! -L ${value} ]] || return 1
    printf '%s\n' "${value}"
}

phase_remaining() {
    local elapsed remaining
    elapsed=$((SECONDS - phase_started))
    remaining=$((phase_timeout_seconds - elapsed))
    ((remaining > 0)) || return 1
    printf '%s\n' "${remaining}"
}

bounded_timeout() {
    local requested=$1 remaining allowed
    shift
    remaining=$(phase_remaining) || return 124
    allowed=${requested}
    ((allowed <= remaining)) || allowed=${remaining}
    timeout --foreground --kill-after=10s "${allowed}s" "$@"
}

wait_for_runtime() {
    local attempt
    for ((attempt = 1; attempt <= 30; attempt++)); do
        phase_remaining >/dev/null || return 1
        if bounded_timeout 8 curl --noproxy '*' --fail --silent --show-error \
            --connect-timeout 2 --max-time 5 "${endpoint}/api/tags" >/dev/null 2>&1; then
            return 0
        fi
        sleep 2
    done
    return 1
}

network_owner() {
    docker network inspect --format \
        '{{ index .Labels "io.6dainas.component" }}' \
        "${SIXDAINAS_OLLAMA_NETWORK}" 2>/dev/null || true
}

validate_managed_network() {
    local owner driver icc
    owner=$(network_owner)
    driver=$(docker network inspect --format '{{.Driver}}' \
        "${SIXDAINAS_OLLAMA_NETWORK}" 2>/dev/null || true)
    icc=$(docker network inspect --format \
        '{{ index .Options "com.docker.network.bridge.enable_icc" }}' \
        "${SIXDAINAS_OLLAMA_NETWORK}" 2>/dev/null || true)
    [[ ${owner} == ollama-cpu-network && ${driver} == bridge && ${icc} == false ]]
}

ensure_managed_network() {
    if docker network inspect "${SIXDAINAS_OLLAMA_NETWORK}" >/dev/null 2>&1; then
        validate_managed_network || return 73
        return 0
    fi
    bounded_timeout 30 docker network create \
        --driver bridge \
        --label io.6dainas.managed=true \
        --label io.6dainas.component=ollama-cpu-network \
        --opt com.docker.network.bridge.enable_icc=false \
        "${SIXDAINAS_OLLAMA_NETWORK}" >/dev/null || return 70
    network_created=1
    validate_managed_network
}

validate_container_boundary() {
    local binding devices requests owner network_mode network_count network_member
    owner=$(docker container inspect --format \
        '{{ index .Config.Labels "io.6dainas.component" }}' \
        "${SIXDAINAS_OLLAMA_CONTAINER}" 2>/dev/null || true)
    [[ ${owner} == ollama-cpu ]] || return 1
    binding=$(docker container port "${SIXDAINAS_OLLAMA_CONTAINER}" \
        "${SIXDAINAS_OLLAMA_CONTAINER_PORT}/tcp" 2>/dev/null || true)
    [[ ${binding} == "127.0.0.1:${SIXDAINAS_OLLAMA_HOST_PORT}" ]] || return 1
    devices=$(docker container inspect --format '{{len .HostConfig.Devices}}' \
        "${SIXDAINAS_OLLAMA_CONTAINER}" 2>/dev/null || true)
    requests=$(docker container inspect --format '{{len .HostConfig.DeviceRequests}}' \
        "${SIXDAINAS_OLLAMA_CONTAINER}" 2>/dev/null || true)
    network_mode=$(docker container inspect --format '{{.HostConfig.NetworkMode}}' \
        "${SIXDAINAS_OLLAMA_CONTAINER}" 2>/dev/null || true)
    network_count=$(docker container inspect --format '{{len .NetworkSettings.Networks}}' \
        "${SIXDAINAS_OLLAMA_CONTAINER}" 2>/dev/null || true)
    network_member=$(docker container inspect --format \
        "{{if index .NetworkSettings.Networks \"${SIXDAINAS_OLLAMA_NETWORK}\"}}yes{{end}}" \
        "${SIXDAINAS_OLLAMA_CONTAINER}" 2>/dev/null || true)
    [[ ${devices:-0} == 0 && ${requests:-0} == 0 \
       && ${network_mode} == "${SIXDAINAS_OLLAMA_NETWORK}" \
       && ${network_count} == 1 && ${network_member} == yes ]] \
        && validate_managed_network
}

check_host_resources() {
    local memory_mib docker_root docker_free_kib model_free_kib
    memory_mib=$(LC_ALL=C free -m | awk '/^Mem:/ { print $2 }')
    [[ ${memory_mib:-0} =~ ^[0-9]+$ && ${memory_mib} -ge 4096 ]] || return 1

    # The pinned Ollama image contains multi-backend runtime layers even though
    # this managed service exposes no GPU devices. Reserve extraction headroom
    # in Docker's actual data root and separate headroom for the model store.
    docker_root=$(docker info --format '{{.DockerRootDir}}' 2>/dev/null || true)
    [[ -n ${docker_root} && -d ${docker_root} ]] || docker_root=/var/lib/docker
    docker_free_kib=$(df -Pk "${docker_root}" 2>/dev/null | awk 'NR == 2 { print $4 }')
    model_free_kib=$(df -Pk "${state_dir}" 2>/dev/null | awk 'NR == 2 { print $4 }')
    [[ ${docker_free_kib:-0} =~ ^[0-9]+$ && ${model_free_kib:-0} =~ ^[0-9]+$ ]] || return 1

    if ! docker image inspect "${image}" >/dev/null 2>&1; then
        [[ ${docker_free_kib} -ge 12582912 ]] || return 1
    fi
    [[ ${model_free_kib} -ge 2097152 ]]
}

# Downloads the runtime image and shows Docker's progress. Dropped connections
# are retried within one overall limit. Returns 124 when that limit is reached.
pull_image() {
    local started=${SECONDS} remaining status=1 attempt
    for attempt in 1 2 3; do
        remaining=$((image_pull_timeout_seconds - (SECONDS - started)))
        ((remaining > 0)) || return 124
        status=0
        timeout --foreground --kill-after=10s "${remaining}s" \
            docker image pull "${image}" || status=$?
        case ${status} in
            0) return 0 ;;
            124|137) return 124 ;;
        esac
        ((attempt == 3)) || sleep $((attempt * 5))
    done
    return "${status}"
}

pull_model() {
    local attempt response remaining request_timeout
    response=$(mktemp "${state_dir}/.pull-response.XXXXXXXX")
    for attempt in 1 2 3; do
        remaining=$(phase_remaining) || break
        request_timeout=420
        ((request_timeout <= remaining)) || request_timeout=${remaining}
        if bounded_timeout "${request_timeout}" curl --noproxy '*' --fail --silent --show-error \
            --connect-timeout 5 --max-time "${request_timeout}" \
            --header 'Content-Type: application/json' \
            --data "{\"model\":\"${SIXDAINAS_OLLAMA_MODEL}\",\"stream\":false}" \
            --output "${response}" "${endpoint}/api/pull" \
            && grep -Eq '"status"[[:space:]]*:[[:space:]]*"success"' "${response}"; then
            rm -f -- "${response}"
            return 0
        fi
        sleep $((attempt * 5))
    done
    rm -f -- "${response}"
    return 1
}

verify_model() {
    local response normalized result
    response=$(mktemp "${state_dir}/.tags-response.XXXXXXXX")
    normalized=$(mktemp "${state_dir}/.tags-normalized.XXXXXXXX")
    if ! bounded_timeout 15 curl --noproxy '*' --fail --silent --show-error \
        --connect-timeout 2 --max-time 10 --max-filesize 1048576 --output "${response}" \
        "${endpoint}/api/tags"; then
        rm -f -- "${response}" "${normalized}"
        return 1
    fi
    tr -d '[:space:]' < "${response}" > "${normalized}"
    # Parse brace/string boundaries so the expected name and digest must occur
    # inside the same model object. Independent greps could accept two
    # different objects in a multi-model response.
    awk -v expected_name="${SIXDAINAS_OLLAMA_MODEL}" \
        -v expected_digest="${SIXDAINAS_OLLAMA_MODEL_DIGEST#sha256:}" '
        {
            depth=0; in_string=0; escaped=0; object=""
            for (i=1; i<=length($0); i++) {
                char=substr($0,i,1)
                if (in_string) {
                    if (depth >= 2) object=object char
                    if (escaped) escaped=0
                    else if (char == "\\") escaped=1
                    else if (char == "\"") in_string=0
                    continue
                }
                if (char == "\"") {
                    in_string=1
                    if (depth >= 2) object=object char
                    continue
                }
                if (char == "{") {
                    depth++
                    if (depth == 2) object="{"
                    else if (depth > 2) object=object char
                    continue
                }
                if (char == "}") {
                    if (depth >= 2) object=object char
                    if (depth == 2) {
                        name_token="\"name\":\"" expected_name "\""
                        model_token="\"model\":\"" expected_name "\""
                        # Ollama /api/tags reports the digest as bare hex;
                        # accept the sha256:-prefixed form too.
                        digest_token="\"digest\":\"" expected_digest "\""
                        prefixed_token="\"digest\":\"sha256:" expected_digest "\""
                        if ((index(object,name_token) || index(object,model_token)) \
                            && (index(object,digest_token) || index(object,prefixed_token))) found=1
                    }
                    depth--
                    continue
                }
                if (depth >= 2) object=object char
            }
        }
        END { exit !found }
    ' "${normalized}"
    result=$?
    rm -f -- "${response}" "${normalized}"
    return "${result}"
}

validate_cpu_chat() {
    local response
    response=$(mktemp "${state_dir}/.chat-response.XXXXXXXX")
    if ! bounded_timeout 190 curl --noproxy '*' --fail --silent --show-error \
        --connect-timeout 5 --max-time 300 \
        --header 'Content-Type: application/json' \
        --data "{\"model\":\"${SIXDAINAS_OLLAMA_MODEL}\",\"messages\":[{\"role\":\"user\",\"content\":\"Reply with READY only.\"}],\"stream\":false,\"think\":false,\"options\":{\"num_gpu\":0,\"num_ctx\":512,\"temperature\":0}}" \
        --output "${response}" "${endpoint}/api/chat"; then
        rm -f -- "${response}"
        return 1
    fi
    grep -Eq '"done"[[:space:]]*:[[:space:]]*true' "${response}" \
        && grep -Eq '"content"[[:space:]]*:[[:space:]]*"[^"[:space:]][^"]*"' "${response}"
    local result=$?
    rm -f -- "${response}"
    return "${result}"
}

for command_name in awk curl date df docker flock free grep install mktemp mv sed sleep systemctl timeout tr uname; do
    command -v "${command_name}" >/dev/null 2>&1 || {
        printf 'Required 6DAiNAS AI command is missing: %s\n' "${command_name}" >&2
        exit 69
    }
done

install -d -m 0700 "${state_dir}" "${models_dir}"
# Create the lock directory only when it is missing. `install -d` would also
# reset the mode of an existing one, and /run/lock is world-writable with the
# sticky bit (1777) on Debian and Ubuntu.
[[ -d "${lock_file%/*}" ]] || install -d -m 0755 "${lock_file%/*}"
exec 9>"${lock_file}"
if ! flock --nonblock 9; then
    printf 'Another 6DAiNAS AI provisioning operation is already running.\n' >&2
    exit 75
fi

image=$(resolve_pinned_image) || {
    write_status unsupported_arch offline missing unsupported_architecture
    printf 'Ollama CPU is not published for architecture %s.\n' "$(uname -m)" >&2
    exit 64
}

network_created=0
staging_model_dir=""
target_model_dir=""
previous_model_dir=""

previous_active=0
systemctl is-active "${unit_name}" >/dev/null 2>&1 && previous_active=1
previous_policy=$(unit_file_state)
previous_runtime=""
[[ ! -f ${runtime_config} ]] || previous_runtime=$(cat "${runtime_config}")
previous_model_dir=$(runtime_config_model_dir || true)
previous_image=""
if docker container inspect "${SIXDAINAS_OLLAMA_CONTAINER}" >/dev/null 2>&1; then
    owner=$(docker container inspect --format \
        '{{ index .Config.Labels "io.6dainas.component" }}' \
        "${SIXDAINAS_OLLAMA_CONTAINER}" 2>/dev/null || true)
    if [[ ${owner} != ollama-cpu ]]; then
        write_status name_conflict offline missing reserved_name_conflict
        printf 'Container name %s belongs to the administrator; it was not modified.\n' \
            "${SIXDAINAS_OLLAMA_CONTAINER}" >&2
        exit 73
    fi
    previous_image=$(docker container inspect --format '{{.Image}}' \
        "${SIXDAINAS_OLLAMA_CONTAINER}" 2>/dev/null || true)
fi

rollback_runtime() {
    rollback_runtime_status=offline
    systemctl stop "${unit_name}" >/dev/null 2>&1 || true
    if [[ -n ${previous_runtime} ]]; then
        temp=$(mktemp "${state_dir}/.runtime-rollback.XXXXXXXX")
        printf '%s\n' "${previous_runtime}" > "${temp}"
        chmod 0600 "${temp}"
        mv -f -- "${temp}" "${runtime_config}"
    elif [[ ${previous_image} =~ ^sha256:[0-9a-f]{64}$ && \
            -n ${previous_model_dir} ]]; then
        write_runtime_config "${previous_image}" "${previous_model_dir}"
    else
        rm -f -- "${runtime_config}"
    fi
    if [[ ${previous_active} -eq 1 && -f ${runtime_config} ]]; then
        systemctl start "${unit_name}" >/dev/null 2>&1 || true
        systemctl is-active "${unit_name}" >/dev/null 2>&1 \
            && rollback_runtime_status=online
    fi
    restore_unit_policy "${previous_policy}"
    if [[ -n ${staging_model_dir} && \
          ${staging_model_dir} == "${models_dir}"/generation.* && \
          -d ${staging_model_dir} && ! -L ${staging_model_dir} ]]; then
        rm -rf -- "${staging_model_dir}"
    fi
    if [[ ${network_created} -eq 1 && ${previous_active} -eq 0 && \
          $(network_owner) == ollama-cpu-network ]]; then
        docker network rm "${SIXDAINAS_OLLAMA_NETWORK}" >/dev/null 2>&1 || true
    fi
}

if [[ ${mode} == update && -f ${managed_marker} && ${force_enable} -eq 0 && \
      ${previous_active} -eq 0 ]]; then
    case ${previous_policy} in
        disabled|masked|masked-runtime)
            write_status disabled offline unknown administrator_disabled
            printf '6DAiNAS AI remains disabled by administrator policy.\n'
            exit 0
            ;;
    esac
fi

if ! check_host_resources; then
    write_status insufficient_resources offline missing requires_4gb_ram_and_storage
    printf 'Local AI requires at least 4GB RAM, 12GB free in Docker storage for a first image pull, and 2GB free for models.\n' >&2
    exit 78
fi

if ensure_managed_network; then
    :
else
    network_status=$?
    if [[ ${network_status} -eq 73 ]]; then
        write_status network_conflict offline missing reserved_network_conflict
        printf 'Docker network %s belongs to the administrator or has unsafe options; it was not modified.\n' \
            "${SIXDAINAS_OLLAMA_NETWORK}" >&2
        exit 73
    fi
    write_status network_missing offline missing network_create_failed
    printf 'Failed to create the isolated 6DAiNAS AI network. Retry with: %s\n' \
        "${retry_command}" >&2
    exit 70
fi

write_status provisioning offline missing pulling_runtime
if ! docker image inspect "${image}" >/dev/null 2>&1; then
    printf 'Downloading the local AI runtime (about 3.3 GB). This can take a while on a slow connection.\n'
    pull_status=0
    pull_image || pull_status=$?
    # The rest of the phase keeps its full time after a long download.
    phase_started=${SECONDS}
    if [[ ${pull_status} -ne 0 ]]; then
        write_status runtime_missing offline missing image_pull_failed
        if [[ ${pull_status} -eq 124 ]]; then
            printf 'The local AI runtime download did not finish within %s minutes. Download it without a time limit, then retry:\n  sudo docker pull %s\n  %s\n' \
                "$((image_pull_timeout_seconds / 60))" "${image}" "${retry_command}" >&2
        else
            printf 'Failed to pull the pinned Ollama CPU image; Docker reported the reason above. Retry with: %s\n' \
                "${retry_command}" >&2
        fi
        if [[ ${network_created} -eq 1 && $(network_owner) == ollama-cpu-network ]]; then
            docker network rm "${SIXDAINAS_OLLAMA_NETWORK}" >/dev/null 2>&1 || true
        fi
        exit 69
    fi
fi

if [[ ${previous_active} -eq 1 && -n ${previous_model_dir} ]] && verify_model; then
    target_model_dir=${previous_model_dir}
else
    staging_model_dir=$(mktemp -d "${models_dir}/generation.XXXXXXXX")
    chmod 0700 "${staging_model_dir}"
    target_model_dir=${staging_model_dir}
fi

write_runtime_config "${image}" "${target_model_dir}"
systemctl daemon-reload
if [[ ${force_enable} -eq 1 ]]; then
    systemctl unmask "${unit_name}" >/dev/null 2>&1 || true
fi
if [[ ! -f ${managed_marker} || ${mode} == install || ${force_enable} -eq 1 ]]; then
    systemctl enable "${unit_name}" >/dev/null
fi

runtime_started=1
if [[ ${previous_active} -eq 1 ]]; then
    systemctl restart "${unit_name}" >/dev/null 2>&1 || runtime_started=0
else
    systemctl start "${unit_name}" >/dev/null 2>&1 || runtime_started=0
fi
if [[ ${runtime_started} -ne 1 ]] || ! wait_for_runtime || ! validate_container_boundary; then
    rollback_runtime
    write_status runtime_offline "${rollback_runtime_status}" unknown runtime_health_failed
    printf 'Ollama CPU runtime failed its loopback/GPU isolation checks. Retry with: %s\n' \
        "${retry_command}" >&2
    exit 70
fi

write_status provisioning online missing pulling_model
if ! verify_model; then
    if ! pull_model; then
        rollback_runtime
        write_status model_missing "${rollback_runtime_status}" missing model_pull_failed
        printf 'Ollama is online but %s could not be pulled. Retry with: %s\n' \
            "${SIXDAINAS_OLLAMA_MODEL}" "${retry_command}" >&2
        exit 69
    fi
fi
if ! verify_model; then
    rollback_runtime
    write_status model_invalid "${rollback_runtime_status}" invalid model_digest_mismatch
    printf 'The pulled model did not match the release-pinned digest.\n' >&2
    exit 65
fi

write_status validating online installed cpu_chat_validation
if ! validate_cpu_chat; then
    rollback_runtime
    write_status validation_failed "${rollback_runtime_status}" unknown cpu_chat_failed
    printf 'The local model was installed but CPU chat validation failed. Retry with: %s\n' \
        "${retry_command}" >&2
    exit 70
fi

touch "${managed_marker}"
chmod 0600 "${managed_marker}"
if [[ ${previous_policy} == disabled && ${previous_active} -eq 1 && ${mode} == update ]]; then
    systemctl disable "${unit_name}" >/dev/null 2>&1 || true
fi

write_status ready online installed ready
printf '6DAiNAS Ollama CPU and %s are ready at %s.\n' \
    "${SIXDAINAS_OLLAMA_MODEL}" "${endpoint}"
