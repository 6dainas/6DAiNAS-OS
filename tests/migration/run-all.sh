#!/usr/bin/env bash
# Orchestrator for the migration test harness.
#
# Usage:
#   bash tests/migration/run-all.sh [SCENARIO_NUMBER]
#
# Without args: build the image then run every scenario.
# With a number (1, 2, ...): run only that scenario (rebuilds image first).
#
# MIGRATION_TEST_PRIVILEGED=0 runs the containers without --privileged (CI
# does this); only guard 3c (disk space, needs a tmpfs mount) is then
# skipped, with a warning.

set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
IMAGE="6dainas-migration-test:latest"

ONLY="${1:-all}"
DOCKER_RUN_FLAGS=(--rm)
if [[ "${MIGRATION_TEST_PRIVILEGED:-1}" != "0" ]]; then
    DOCKER_RUN_FLAGS+=(--privileged)
fi

cd "${REPO_ROOT}"

printf "\033[1m=== building test image (%s) ===\033[0m\n" "${IMAGE}"
docker build -f tests/migration/Dockerfile -t "${IMAGE}" . 2>&1 | tail -5

declare -A SCENARIO_RESULTS=()

run_scenario() { # <file name, e.g. 01-forward.sh>
    local file="$1" num="${1%%-*}"
    printf "\n\033[1m=== running scenario %s ===\033[0m\n" "${file%.sh}"
    if docker run "${DOCKER_RUN_FLAGS[@]}" "${IMAGE}" \
        bash "/test/scenarios/${file}"; then
        SCENARIO_RESULTS["${num}"]="PASS"
    else
        SCENARIO_RESULTS["${num}"]="FAIL"
    fi
}

# Every tests/migration/scenarios/NN-*.sh runs; a number selects one.
ran=0
for path in tests/migration/scenarios/[0-9][0-9]-*.sh; do
    file="$(basename "${path}")"
    if [[ "${ONLY}" == "all" || "$((10#${file%%-*}))" == "${ONLY}" ]]; then
        run_scenario "${file}"
        ran=$((ran + 1))
    fi
done
if [[ ${ran} -eq 0 ]]; then
    echo "Usage: $0 [SCENARIO_NUMBER|all]" >&2
    exit 1
fi

# Summary
printf "\n\033[1m═══ SUMMARY ═══\033[0m\n"
ALL_PASS=true
for n in "${!SCENARIO_RESULTS[@]}"; do
    if [[ "${SCENARIO_RESULTS[$n]}" == "PASS" ]]; then
        printf "  \033[0;32mPASS\033[0m  scenario %s\n" "${n}"
    else
        printf "  \033[0;31mFAIL\033[0m  scenario %s\n" "${n}"
        ALL_PASS=false
    fi
done

if [[ "${ALL_PASS}" == "true" ]]; then
    printf "\n\033[0;32mAll scenarios passed.\033[0m\n"
    exit 0
else
    printf "\n\033[0;31mOne or more scenarios failed.\033[0m\n"
    exit 1
fi
