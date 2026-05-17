#!/usr/bin/env bash
# Orchestrator for the migration test harness.
#
# Usage:
#   bash tests/migration/run-all.sh [SCENARIO_NUMBER]
#
# Without args: build the image then run all three scenarios.
# With a number (1, 2, 3): run only that scenario (rebuilds image first).

set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
IMAGE="6dainas-migration-test:latest"

ONLY="${1:-all}"

cd "${REPO_ROOT}"

printf "\033[1m=== building test image (%s) ===\033[0m\n" "${IMAGE}"
docker build -f tests/migration/Dockerfile -t "${IMAGE}" . 2>&1 | tail -5

declare -A SCENARIO_RESULTS=()

run_scenario() {
    local num="$1"; local name="$2"
    printf "\n\033[1m=== running scenario %s (%s) ===\033[0m\n" "${num}" "${name}"
    if docker run --rm --privileged "${IMAGE}" \
        bash "/test/scenarios/${num}-${name}.sh"; then
        SCENARIO_RESULTS["${num}"]="PASS"
    else
        SCENARIO_RESULTS["${num}"]="FAIL"
    fi
}

case "${ONLY}" in
    1) run_scenario "01" "forward" ;;
    2) run_scenario "02" "roundtrip" ;;
    3) run_scenario "03" "guards" ;;
    all)
        run_scenario "01" "forward"
        run_scenario "02" "roundtrip"
        run_scenario "03" "guards"
        ;;
    *) echo "Usage: $0 [1|2|3|all]" >&2; exit 1 ;;
esac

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
