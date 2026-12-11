#!/usr/bin/env bash
# Mock docker for migration tests.
#
# Honours the MOCK_DOCKER_FAIL env var:
#   - unset/empty  → all docker invocations succeed silently
#   - "info"       → docker info fails (simulates daemon down)
#   - "compose"    → docker compose commands fail (simulates app start failures)
#
# MOCK_DOCKER_PS_RUNNING=1 makes `docker compose ps` report one running
# container, so the migration's stop stage records every app. Each compose
# call is appended to /tmp/mock-docker-compose.log.

set -e

action="${1:-}"

if [[ "${SIXDAINAS_AI_RUNTIME_TEST:-0}" == 1 ]]; then
    image_state=/tmp/mock-ai-docker-image
    container_state=/tmp/mock-ai-docker-container
    owner_state=/tmp/mock-ai-docker-owner
    network_state=/tmp/mock-ai-docker-network
    network_owner_state=/tmp/mock-ai-docker-network-owner
    ai_log=/tmp/mock-ai-docker.log
    printf '%s\n' "$*" >> "${ai_log}"

    case "${action}:${2:-}" in
        info:*)
            printf '/tmp\n'
            exit 0
            ;;
        image:inspect)
            [[ -f "${image_state}" ]]
            exit $?
            ;;
        image:pull)
            printf '%s\n' "${3:-}" > "${image_state}"
            exit 0
            ;;
        container:inspect)
            [[ -f "${container_state}" ]] || exit 1
            case "$*" in
                *io.6dainas.component*)
                    if [[ -s "${owner_state}" ]]; then cat "${owner_state}"; else printf 'ollama-cpu\n'; fi
                    ;;
                *HostConfig.Devices*) printf '0\n' ;;
                *HostConfig.DeviceRequests*) printf '0\n' ;;
                *'{{.HostConfig.NetworkMode}}'*) printf '6dainas-ai-net\n' ;;
                *'{{len .NetworkSettings.Networks}}'*) printf '1\n' ;;
                *'{{if index .NetworkSettings.Networks '* ) printf 'yes\n' ;;
                *'{{.Image}}'*) printf 'sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\n' ;;
            esac
            exit 0
            ;;
        container:port)
            [[ -f "${container_state}" ]] || exit 1
            printf '127.0.0.1:11435\n'
            exit 0
            ;;
        container:rm|container:stop)
            rm -f "${container_state}"
            exit 0
            ;;
        network:inspect)
            [[ -f "${network_state}" ]] || exit 1
            case "$*" in
                *io.6dainas.component*)
                    if [[ -s "${network_owner_state}" ]]; then cat "${network_owner_state}"; else printf 'ollama-cpu-network\n'; fi
                    ;;
                *'{{.Driver}}'*) printf 'bridge\n' ;;
                *com.docker.network.bridge.enable_icc*) printf 'false\n' ;;
            esac
            exit 0
            ;;
        network:create)
            : > "${network_state}"
            printf 'mock-ai-network-id\n'
            exit 0
            ;;
        network:rm)
            rm -f "${network_state}"
            exit 0
            ;;
    esac
fi

case "${action}" in
    info)
        if [[ "${MOCK_DOCKER_FAIL:-}" == "info" ]]; then
            echo "Cannot connect to the Docker daemon" >&2
            exit 1
        fi
        echo "Server Version: mock"; exit 0
        ;;
    compose)
        if [[ "${MOCK_DOCKER_FAIL:-}" == "compose" ]]; then
            echo "mock-docker: compose failure injection" >&2
            exit 1
        fi
        # compose subcommands: ps, down, up, ...
        # (with --project-directory DIR first when the migration calls it)
        printf '%s\n' "$*" >> /tmp/mock-docker-compose.log
        sub="${2:-}"
        [[ "${sub}" == "--project-directory" ]] && sub="${4:-}"
        case "${sub}" in
            ps)
                # Empty (no containers running) makes the stop stage a no-op
                # unless MOCK_DOCKER_PS_RUNNING asks for a running container.
                [[ "${MOCK_DOCKER_PS_RUNNING:-0}" == 1 ]] && echo mock-container-id
                exit 0
                ;;
            down|up|stop|start|restart)
                exit 0
                ;;
            *)
                exit 0
                ;;
        esac
        ;;
    --version)
        echo "Docker version 99.0.0-mock, build mockbuild"; exit 0
        ;;
    version)
        # `docker version --format '{{.Server.Version}}'` returns server version
        # install.sh's Get_Docker_Version uses this
        for arg in "$@"; do
            case "$arg" in
                *Server*) echo "99.0.0-mock"; exit 0 ;;
            esac
        done
        echo "Docker version 99.0.0-mock"; exit 0
        ;;
    *)
        exit 0
        ;;
esac
