#!/usr/bin/env bash
# Mock docker for migration tests.
#
# Honours the MOCK_DOCKER_FAIL env var:
#   - unset/empty  → all docker invocations succeed silently
#   - "info"       → docker info fails (simulates daemon down)
#   - "compose"    → docker compose commands fail (simulates app start failures)

set -e

action="${1:-}"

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
        sub="${2:-}"
        case "${sub}" in
            ps)
                # Return empty (no containers running) so stop-stage is a no-op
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
    *)
        exit 0
        ;;
esac
