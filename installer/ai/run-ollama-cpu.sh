#!/usr/bin/env bash

set -euo pipefail
export PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin

readonly pins_file=/usr/share/6dainas-os/ai/ollama-pins.env
readonly state_dir=/var/lib/6dainas-os/ai
readonly legacy_model_dir=${state_dir}/ollama
readonly runtime_config=${state_dir}/runtime.env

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

read_runtime_image() {
    local image="" lines=0
    if [[ -f ${runtime_config} && ! -L ${runtime_config} ]]; then
        image=$(sed -n 's/^OLLAMA_RUNTIME_IMAGE=//p' "${runtime_config}")
        lines=$(grep -c '^OLLAMA_RUNTIME_IMAGE=' "${runtime_config}" || true)
        [[ ${lines} -eq 1 ]] || return 65
        case "${image}" in
            docker.io/ollama/ollama:[0-9]*.[0-9]*.[0-9]*@sha256:*) ;;
            sha256:*) ;;
            *) return 65 ;;
        esac
        [[ ${image##*sha256:} =~ ^[0-9a-f]{64}$ ]] || return 65
        printf '%s\n' "${image}"
        return 0
    fi
    resolve_pinned_image
}

read_model_dir() {
    local model_dir="" lines=0
    if [[ -f ${runtime_config} && ! -L ${runtime_config} ]]; then
        model_dir=$(sed -n 's/^OLLAMA_MODEL_DIR=//p' "${runtime_config}")
        lines=$(grep -c '^OLLAMA_MODEL_DIR=' "${runtime_config}" || true)
        if [[ ${lines} -eq 0 ]]; then
            printf '%s\n' "${legacy_model_dir}"
            return 0
        fi
        [[ ${lines} -eq 1 ]] || return 65
        case ${model_dir} in
            "${state_dir}"/models/generation.*|"${legacy_model_dir}") ;;
            *) return 65 ;;
        esac
        [[ -d ${model_dir} && ! -L ${model_dir} ]] || return 65
        printf '%s\n' "${model_dir}"
        return 0
    fi
    printf '%s\n' "${legacy_model_dir}"
}

validate_managed_network() {
    local owner driver icc
    owner=$(docker network inspect --format \
        '{{ index .Labels "io.6dainas.component" }}' \
        "${SIXDAINAS_OLLAMA_NETWORK}" 2>/dev/null || true)
    driver=$(docker network inspect --format '{{.Driver}}' \
        "${SIXDAINAS_OLLAMA_NETWORK}" 2>/dev/null || true)
    icc=$(docker network inspect --format \
        '{{ index .Options "com.docker.network.bridge.enable_icc" }}' \
        "${SIXDAINAS_OLLAMA_NETWORK}" 2>/dev/null || true)
    [[ ${owner} == ollama-cpu-network && ${driver} == bridge && ${icc} == false ]]
}

container_owner() {
    docker container inspect --format \
        '{{ index .Config.Labels "io.6dainas.component" }}' \
        "${SIXDAINAS_OLLAMA_CONTAINER}" 2>/dev/null || true
}

remove_managed_container() {
    local owner
    if ! docker container inspect "${SIXDAINAS_OLLAMA_CONTAINER}" >/dev/null 2>&1; then
        return 0
    fi
    owner=$(container_owner)
    if [[ ${owner} != ollama-cpu ]]; then
        printf 'Refusing to modify non-6DAiNAS container named %s.\n' \
            "${SIXDAINAS_OLLAMA_CONTAINER}" >&2
        return 73
    fi
    docker container rm --force "${SIXDAINAS_OLLAMA_CONTAINER}" >/dev/null
}

# Docker refuses `--cpus` values above the number of CPUs the daemon can see
# ("range of CPUs is from 0.01 to N"), so the container would never start on
# small hosts such as 2-vCPU cloud instances. Cap the limit at three CPUs and
# never ask for more than the host has.
cpu_limit() {
    local online
    online=$(nproc 2>/dev/null || true)
    [[ ${online} =~ ^[0-9]+$ && ${online} -ge 1 ]] || online=1
    if ((online >= 3)); then
        printf '3.0\n'
    else
        printf '%s.0\n' "${online}"
    fi
}

run_container() {
    local image model_dir cpus
    image=$(read_runtime_image) || {
        printf 'Invalid 6DAiNAS Ollama runtime configuration.\n' >&2
        exit 65
    }
    model_dir=$(read_model_dir) || {
        printf 'Invalid 6DAiNAS Ollama model-directory configuration.\n' >&2
        exit 65
    }
    docker image inspect "${image}" >/dev/null 2>&1 || {
        printf 'Pinned Ollama image is not installed; run sudo 6dainas-ai-retry.\n' >&2
        exit 69
    }
    validate_managed_network || {
        printf 'Managed Ollama network is missing, conflicting, or unsafe; run sudo 6dainas-ai-retry.\n' >&2
        exit 73
    }

    install -d -m 0700 "${state_dir}" "${model_dir}"
    remove_managed_container
    cpus=$(cpu_limit)

    exec docker run --rm \
        --name "${SIXDAINAS_OLLAMA_CONTAINER}" \
        --label io.6dainas.managed=true \
        --label io.6dainas.component=ollama-cpu \
        --pull never \
        --network "${SIXDAINAS_OLLAMA_NETWORK}" \
        --read-only \
        --tmpfs /tmp:rw,nosuid,nodev,size=536870912 \
        --volume "${model_dir}:/root/.ollama:rw" \
        --publish "127.0.0.1:${SIXDAINAS_OLLAMA_HOST_PORT}:${SIXDAINAS_OLLAMA_CONTAINER_PORT}/tcp" \
        --env OLLAMA_HOST=0.0.0.0:11434 \
        --env OLLAMA_NO_CLOUD=1 \
        --env OLLAMA_NOHISTORY=1 \
        --env OLLAMA_KEEP_ALIVE=30s \
        --env OLLAMA_NUM_PARALLEL=1 \
        --env OLLAMA_MAX_LOADED_MODELS=1 \
        --env CUDA_VISIBLE_DEVICES=-1 \
        --env HIP_VISIBLE_DEVICES=-1 \
        --env ROCR_VISIBLE_DEVICES=-1 \
        --env GGML_VK_VISIBLE_DEVICES=-1 \
        --cpus "${cpus}" \
        --memory 4g \
        --memory-swap 4g \
        --pids-limit 256 \
        --cap-drop ALL \
        --security-opt no-new-privileges:true \
        --stop-timeout 30 \
        --log-driver local \
        --log-opt max-size=10m \
        --log-opt max-file=3 \
        "${image}"
}

stop_container() {
    local owner
    if ! docker container inspect "${SIXDAINAS_OLLAMA_CONTAINER}" >/dev/null 2>&1; then
        return 0
    fi
    owner=$(container_owner)
    if [[ ${owner} != ollama-cpu ]]; then
        printf 'Refusing to stop non-6DAiNAS container named %s.\n' \
            "${SIXDAINAS_OLLAMA_CONTAINER}" >&2
        return 73
    fi
    docker container stop --time 30 "${SIXDAINAS_OLLAMA_CONTAINER}" >/dev/null || true
    if docker container inspect "${SIXDAINAS_OLLAMA_CONTAINER}" >/dev/null 2>&1; then
        owner=$(container_owner)
        [[ ${owner} != ollama-cpu ]] \
            || docker container rm --force "${SIXDAINAS_OLLAMA_CONTAINER}" >/dev/null
    fi
}

case ${1:-} in
    run) run_container ;;
    stop) stop_container ;;
    *) printf 'Usage: %s {run|stop}\n' "$0" >&2; exit 64 ;;
esac
