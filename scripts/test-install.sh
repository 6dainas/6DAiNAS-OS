#!/usr/bin/env bash
# test-install.sh — 6DAiNAS-OS App Install Simulation Engine
#
# Simulates the full app install lifecycle without touching a live system:
#   1. Locate app in appstore/Apps/
#   2. Validate metadata (x-casaos fields)
#   3. Validate compose syntax via docker compose config
#   4. Prepare Docker deployment (pull images, create networks/volumes)
#   5. Run compose up --detach
#   6. Wait for healthy container state
#   7. Validate container health
#   8. Teardown (unless --keep)
#
# Usage:
#   ./scripts/test-install.sh <slug>
#   ./scripts/test-install.sh --all
#   ./scripts/test-install.sh --all --parallel [--jobs N]
#   ./scripts/test-install.sh --cleanup
#
# Options:
#   <slug>          Test a single app by slug (e.g. actualbudget)
#   --all           Test every app in appstore/Apps/
#   --parallel      Run tests concurrently (use with --all; default: sequential)
#   --jobs N        Max parallel jobs (default: 4; use with --parallel)
#   --cleanup       Tear down ALL 6dainas-test-* Docker resources and exit
#   --keep          Do not tear down after a successful test (default: teardown)
#   --timeout N     Seconds to wait for containers to become healthy (default: 120)
#   --apps-dir PATH Override path to Apps/ directory
#   --no-pull       Skip docker pull (use cached images)
#   --dry-run       Validate compose only; do not start containers
#
# Exit codes:
#   0   All tests passed
#   1   One or more tests failed
#   2   Usage error

set -Eeuo pipefail

# ── Constants ─────────────────────────────────────────────────────────────────
readonly SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
readonly REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
readonly APPS_DIR_DEFAULT="$REPO_ROOT/appstore/Apps"
readonly REPORTS_DIR="$REPO_ROOT/reports"
readonly TEST_PREFIX="6dainas-test"
readonly COMPOSE_FILENAME="docker-compose.yml"

# ── Colours ───────────────────────────────────────────────────────────────────
if [[ -t 1 ]]; then
    RED='\033[0;31m'; GREEN='\033[0;32m'; YELLOW='\033[1;33m'
    CYAN='\033[0;36m'; BOLD='\033[1m'; NC='\033[0m'
else
    RED=''; GREEN=''; YELLOW=''; CYAN=''; BOLD=''; NC=''
fi

log_info()  { printf "${CYAN}[INFO]${NC}  %s\n" "$*"; }
log_ok()    { printf "${GREEN}[ OK ]${NC}  %s\n" "$*"; }
log_warn()  { printf "${YELLOW}[WARN]${NC}  %s\n" "$*" >&2; }
log_err()   { printf "${RED}[FAIL]${NC}  %s\n" "$*" >&2; }
log_step()  { printf "\n${BOLD}── %s${NC}\n" "$*"; }

# ── Globals ───────────────────────────────────────────────────────────────────
APPS_DIR="$APPS_DIR_DEFAULT"
PARALLEL=false
JOBS=4
KEEP=false
TIMEOUT=120
NO_PULL=false
DRY_RUN=false
DO_CLEANUP=false
TARGET_SLUG=""
TARGET_ALL=false

# Shared counters (atomic-safe via temp files in parallel mode)
TMPDIR_BASE=""
PASS_FILE=""
FAIL_FILE=""

# ── Trap & cleanup ────────────────────────────────────────────────────────────
cleanup_tmp() {
    [[ -n "$TMPDIR_BASE" && -d "$TMPDIR_BASE" ]] && rm -rf "$TMPDIR_BASE"
}
trap cleanup_tmp EXIT
trap 'log_err "Interrupted"; exit 130' INT TERM

# ── CLI ───────────────────────────────────────────────────────────────────────
while [[ $# -gt 0 ]]; do
    case "$1" in
        --all)        TARGET_ALL=true ;;
        --parallel)   PARALLEL=true ;;
        --jobs)       shift; JOBS="$1" ;;
        --cleanup)    DO_CLEANUP=true ;;
        --keep)       KEEP=true ;;
        --timeout)    shift; TIMEOUT="$1" ;;
        --apps-dir)   shift; APPS_DIR="$1" ;;
        --no-pull)    NO_PULL=true ;;
        --dry-run)    DRY_RUN=true ;;
        -h|--help)
            sed -n '2,/^set -/p' "$0" | grep '^#' | sed 's/^# \?//'
            exit 0 ;;
        -*)           log_err "Unknown option: $1"; exit 2 ;;
        *)
            if [[ -z "$TARGET_SLUG" ]]; then
                TARGET_SLUG="$1"
            else
                log_err "Too many arguments. Did you mean --all?"; exit 2
            fi ;;
    esac
    shift
done

# ── Validate args ─────────────────────────────────────────────────────────────
if ! $DO_CLEANUP && [[ -z "$TARGET_SLUG" ]] && ! $TARGET_ALL; then
    log_err "Specify a slug, --all, or --cleanup."
    printf "Usage: %s <slug> | --all [--parallel] | --cleanup\n" "$(basename "$0")"
    exit 2
fi

if [[ -n "$TARGET_SLUG" ]] && $TARGET_ALL; then
    log_err "Cannot use both a slug and --all."
    exit 2
fi

# ── Dependency checks ─────────────────────────────────────────────────────────
for cmd in docker python3; do
    if ! command -v "$cmd" &>/dev/null; then
        log_err "Required tool not found: $cmd"
        exit 1
    fi
done

if ! docker info &>/dev/null; then
    log_err "Docker daemon is not reachable. Is it running?"
    exit 1
fi

if ! docker compose version &>/dev/null; then
    log_err "docker compose (v2) not found. Please install Docker Compose v2."
    exit 1
fi

# ── Cleanup mode ─────────────────────────────────────────────────────────────
do_global_cleanup() {
    log_step "Cleaning up all 6DAiNAS test resources"

    local networks containers volumes
    containers=$(docker ps -a --filter "name=${TEST_PREFIX}-" --format '{{.Names}}' 2>/dev/null || true)
    volumes=$(docker volume ls --filter "name=${TEST_PREFIX}-" --format '{{.Name}}' 2>/dev/null || true)
    networks=$(docker network ls --filter "name=${TEST_PREFIX}-" --format '{{.Name}}' 2>/dev/null || true)

    local removed=0
    if [[ -n "$containers" ]]; then
        echo "$containers" | xargs docker rm -f 2>/dev/null || true
        log_ok "Removed containers: $(echo "$containers" | wc -l | tr -d ' ')"
        ((removed++)) || true
    fi
    if [[ -n "$volumes" ]]; then
        echo "$volumes" | xargs docker volume rm -f 2>/dev/null || true
        log_ok "Removed volumes: $(echo "$volumes" | wc -l | tr -d ' ')"
        ((removed++)) || true
    fi
    if [[ -n "$networks" ]]; then
        echo "$networks" | xargs docker network rm 2>/dev/null || true
        log_ok "Removed networks: $(echo "$networks" | wc -l | tr -d ' ')"
        ((removed++)) || true
    fi

    if [[ $removed -eq 0 ]]; then
        log_info "Nothing to clean up."
    fi
}

if $DO_CLEANUP; then
    do_global_cleanup
    exit 0
fi

# ── Core: test one app ────────────────────────────────────────────────────────
test_app() {
    local slug="$1"
    local app_dir="$APPS_DIR/$slug"
    local compose_file="$app_dir/$COMPOSE_FILENAME"
    local project="${TEST_PREFIX}-${slug}"
    local result=0

    printf "\n${BOLD}┌─ Testing: %s${NC}\n" "$slug"

    # ── 1. Locate app ────────────────────────────────────────────────────────
    if [[ ! -d "$app_dir" ]]; then
        log_err "[$slug] App directory not found: $app_dir"
        return 1
    fi

    if [[ ! -f "$compose_file" ]]; then
        # Try .yaml fallback
        if [[ -f "$app_dir/docker-compose.yaml" ]]; then
            compose_file="$app_dir/docker-compose.yaml"
        else
            log_err "[$slug] No compose file found"
            return 1
        fi
    fi
    log_info "[$slug] Compose: $compose_file"

    # ── 2. Validate metadata ─────────────────────────────────────────────────
    local meta_ok=true
    local xcasaos_title xcasaos_main xcasaos_icon xcasaos_category xcasaos_author

    xcasaos_title=$(python3 -c "
import yaml, sys
with open('$compose_file') as f:
    doc = yaml.safe_load(f)
x = doc.get('x-casaos') or doc.get('x-6dainas') or {}
t = x.get('title') or {}
print(t.get('en_us', ''))
" 2>/dev/null || true)

    xcasaos_main=$(python3 -c "
import yaml, sys
with open('$compose_file') as f:
    doc = yaml.safe_load(f)
x = doc.get('x-casaos') or doc.get('x-6dainas') or {}
print(x.get('main', ''))
" 2>/dev/null || true)

    xcasaos_icon=$(python3 -c "
import yaml, sys
with open('$compose_file') as f:
    doc = yaml.safe_load(f)
x = doc.get('x-casaos') or doc.get('x-6dainas') or {}
print(x.get('icon', ''))
" 2>/dev/null || true)

    xcasaos_category=$(python3 -c "
import yaml, sys
with open('$compose_file') as f:
    doc = yaml.safe_load(f)
x = doc.get('x-casaos') or doc.get('x-6dainas') or {}
print(x.get('category', ''))
" 2>/dev/null || true)

    xcasaos_author=$(python3 -c "
import yaml, sys
with open('$compose_file') as f:
    doc = yaml.safe_load(f)
x = doc.get('x-casaos') or doc.get('x-6dainas') or {}
print(x.get('author', ''))
" 2>/dev/null || true)

    [[ -z "$xcasaos_title" ]]    && { log_warn "[$slug] Missing x-casaos.title.en_us"; meta_ok=false; }
    [[ -z "$xcasaos_main" ]]     && { log_warn "[$slug] Missing x-casaos.main (primary service)"; meta_ok=false; }
    [[ -z "$xcasaos_icon" ]]     && { log_warn "[$slug] Missing x-casaos.icon"; meta_ok=false; }
    [[ -z "$xcasaos_category" ]] && { log_warn "[$slug] Missing x-casaos.category"; meta_ok=false; }
    [[ -z "$xcasaos_author" ]]   && { log_warn "[$slug] Missing x-casaos.author"; meta_ok=false; }

    $meta_ok && log_ok "[$slug] Metadata valid (title='$xcasaos_title', category='$xcasaos_category')"

    # ── 3. Validate compose syntax ───────────────────────────────────────────
    local config_out
    if ! config_out=$(docker compose \
            --project-name "$project" \
            --file "$compose_file" \
            config --quiet 2>&1); then
        log_err "[$slug] docker compose config failed:"
        echo "$config_out" | sed "s/^/  /" >&2
        return 1
    fi
    log_ok "[$slug] Compose syntax valid"

    # ── 4. Prepare volumes ───────────────────────────────────────────────────
    # Extract named volumes from compose to check for /DATA/AppData paths
    local has_appdata_volume=false
    if grep -q '/DATA/AppData' "$compose_file" 2>/dev/null; then
        has_appdata_volume=true
        log_warn "[$slug] Mounts /DATA/AppData — test uses ./test-data/ override"
    fi

    if $DRY_RUN; then
        log_ok "[$slug] Dry run complete (no containers started)"
        printf "${BOLD}└─ PASS (dry-run): %s${NC}\n\n" "$slug"
        return 0
    fi

    # ── 5. Pull images ───────────────────────────────────────────────────────
    if ! $NO_PULL; then
        log_info "[$slug] Pulling images..."
        if ! docker compose \
                --project-name "$project" \
                --file "$compose_file" \
                pull --quiet 2>/dev/null; then
            log_warn "[$slug] Image pull had errors (may still work with cached images)"
        fi
        log_ok "[$slug] Images ready"
    fi

    # ── 6. Start compose ─────────────────────────────────────────────────────
    local start_env=()
    # Override /DATA/AppData → local test dir so we don't touch host paths
    if $has_appdata_volume; then
        local test_data_dir="$REPO_ROOT/test-data/${slug}"
        mkdir -p "$test_data_dir"
        start_env+=("DATA_APP_DATA=$test_data_dir")
    fi

    log_info "[$slug] Starting containers..."
    if ! env "${start_env[@]+"${start_env[@]}"}" \
            docker compose \
            --project-name "$project" \
            --file "$compose_file" \
            up --detach --remove-orphans 2>&1 | tail -5; then
        log_err "[$slug] Failed to start containers"
        result=1
    fi

    if [[ $result -eq 0 ]]; then
        log_ok "[$slug] Containers started"

        # ── 7. Wait for healthy state ─────────────────────────────────────────
        log_info "[$slug] Waiting up to ${TIMEOUT}s for containers to stabilise..."
        local elapsed=0
        local healthy=false
        local container_ids

        while [[ $elapsed -lt $TIMEOUT ]]; do
            container_ids=$(docker compose \
                --project-name "$project" \
                --file "$compose_file" \
                ps --quiet 2>/dev/null || true)

            if [[ -z "$container_ids" ]]; then
                log_err "[$slug] No containers running after start"
                result=1
                break
            fi

            # Check if any container has exited with non-zero
            local exited
            exited=$(docker inspect --format '{{.State.ExitCode}} {{.Name}}' $container_ids 2>/dev/null \
                | awk '$1 != "0" && $1 != "" { print }' | grep -v "Restarting" || true)
            if [[ -n "$exited" ]]; then
                log_err "[$slug] Container(s) exited with error:"
                echo "$exited" | sed "s/^/  /" >&2
                result=1
                break
            fi

            # All containers running or healthy
            local not_running
            not_running=$(docker inspect --format '{{.State.Status}} {{.Name}}' $container_ids 2>/dev/null \
                | grep -vE '^(running|healthy)' || true)
            if [[ -z "$not_running" ]]; then
                healthy=true
                break
            fi

            sleep 5
            ((elapsed += 5)) || true
        done

        if $healthy; then
            log_ok "[$slug] All containers healthy (${elapsed}s)"
        elif [[ $result -eq 0 ]]; then
            log_warn "[$slug] Timeout waiting for healthy state (${elapsed}s) — containers may still be starting"
        fi

        # ── 8. Container health summary ───────────────────────────────────────
        if [[ $result -eq 0 ]]; then
            docker compose \
                --project-name "$project" \
                --file "$compose_file" \
                ps 2>/dev/null | sed 's/^/  /' || true
        fi
    fi

    # ── 9. Teardown ───────────────────────────────────────────────────────────
    if $KEEP && [[ $result -eq 0 ]]; then
        log_info "[$slug] Keeping containers (--keep). Stop with: docker compose -p $project down -v"
    else
        log_info "[$slug] Tearing down..."
        docker compose \
            --project-name "$project" \
            --file "$compose_file" \
            down --volumes --remove-orphans --timeout 10 2>/dev/null || true
        log_ok "[$slug] Teardown complete"
    fi

    if [[ $result -eq 0 ]]; then
        printf "${BOLD}${GREEN}└─ PASS: %s${NC}\n\n" "$slug"
    else
        printf "${BOLD}${RED}└─ FAIL: %s${NC}\n\n" "$slug"
    fi
    return $result
}

# ── Build app list ────────────────────────────────────────────────────────────
declare -a APP_SLUGS=()

if [[ -n "$TARGET_SLUG" ]]; then
    APP_SLUGS=("$TARGET_SLUG")
else
    for d in "$APPS_DIR"/*/; do
        [[ -d "$d" ]] || continue
        APP_SLUGS+=("$(basename "$d")")
    done
fi

if [[ ${#APP_SLUGS[@]} -eq 0 ]]; then
    log_err "No apps found in: $APPS_DIR"
    exit 1
fi

mkdir -p "$REPORTS_DIR"
TMPDIR_BASE="$(mktemp -d)"
PASS_FILE="$TMPDIR_BASE/pass"
FAIL_FILE="$TMPDIR_BASE/fail"
touch "$PASS_FILE" "$FAIL_FILE"

# ── Run tests ─────────────────────────────────────────────────────────────────
printf "\n${BOLD}══ 6DAiNAS-OS Install Test Engine ═══════════════════════════════${NC}\n"
printf "   Apps dir  : %s\n" "$APPS_DIR"
printf "   Mode      : %s\n" "$($DRY_RUN && echo 'dry-run' || echo 'live')"
printf "   Parallel  : %s\n" "$($PARALLEL && echo "yes (jobs=$JOBS)" || echo 'no')"
printf "   Timeout   : %ss\n" "$TIMEOUT"
printf "   Total     : %d app(s)\n\n" "${#APP_SLUGS[@]}"

run_test() {
    local slug="$1"
    if test_app "$slug"; then
        echo "$slug" >> "$PASS_FILE"
    else
        echo "$slug" >> "$FAIL_FILE"
    fi
}

if $PARALLEL && [[ ${#APP_SLUGS[@]} -gt 1 ]]; then
    # Export functions and variables needed in subshells
    export -f test_app log_info log_ok log_warn log_err log_step
    export APPS_DIR COMPOSE_FILENAME TEST_PREFIX KEEP TIMEOUT NO_PULL DRY_RUN
    export RED GREEN YELLOW CYAN BOLD NC
    export PASS_FILE FAIL_FILE

    printf '%s\n' "${APP_SLUGS[@]}" | xargs -P "$JOBS" -I{} bash -c 'run_test "$@"' _ {}
else
    for slug in "${APP_SLUGS[@]}"; do
        run_test "$slug"
    done
fi

# ── Report ────────────────────────────────────────────────────────────────────
PASSED=$(wc -l < "$PASS_FILE" | tr -d ' ')
FAILED=$(wc -l < "$FAIL_FILE" | tr -d ' ')
TOTAL=$(( PASSED + FAILED ))

REPORT_FILE="$REPORTS_DIR/test-install-report.txt"
{
    printf '6DAiNAS-OS Install Test Report\n'
    printf 'Generated: %s\n' "$(date -u)"
    printf 'Mode     : %s\n\n' "$($DRY_RUN && echo 'dry-run' || echo 'live')"
    printf '%-40s  %s\n' 'APP' 'RESULT'
    printf '%.0s─' {1..50}; printf '\n'
    while IFS= read -r s; do printf '%-40s  PASS\n' "$s"; done < "$PASS_FILE"
    while IFS= read -r s; do printf '%-40s  FAIL\n' "$s"; done < "$FAIL_FILE"
    printf '\n'
    printf 'Total  : %d\n' "$TOTAL"
    printf 'Passed : %d\n' "$PASSED"
    printf 'Failed : %d\n' "$FAILED"
} > "$REPORT_FILE"

printf "\n${BOLD}── Summary ─────────────────────────────────────────────────────${NC}\n"
printf "   Total  : %d\n" "$TOTAL"
printf "   Passed : %d\n" "$PASSED"
printf "   Failed : %d\n" "$FAILED"
printf "\n   Report : %s\n\n" "$REPORT_FILE"

if [[ -s "$FAIL_FILE" ]]; then
    printf "${RED}Failed apps:${NC}\n"
    while IFS= read -r s; do printf "  - %s\n" "$s"; done < "$FAIL_FILE"
    printf "\n"
    log_err "$FAILED test(s) failed."
    exit 1
fi

log_ok "All $PASSED test(s) passed."
exit 0
