#!/usr/bin/env bash
# 6dainas-doctor.sh — 6DAiNAS-OS Runtime Diagnostic System
#
# Checks the health of every subsystem required for a functioning 6DAiNAS-OS:
#   - Docker daemon reachability
#   - Core service HTTP health (Gateway, UserService, MessageBus, AppManagement)
#   - AppStore ZIP existence, extraction, and mounting
#   - Compose files readable and slug-valid
#   - Metadata completeness (x-casaos fields)
#   - Volume writability
#   - SQLite database integrity
#   - WebSocket / event-bus connectivity
#   - File permissions on key paths
#
# Usage:
#   ./scripts/6dainas-doctor.sh [OPTIONS]
#
# Options:
#   --quick         Skip slow checks (image pull, full slug scan)
#   --json          Output results as JSON (implies --no-color)
#   --output PATH   Write report to PATH (default: reports/doctor-report.txt)
#   --host HOST     Base hostname/IP for service checks (default: localhost)
#   --gateway-port  PORT for gateway (default: 80)
#   --app-mgmt-port PORT for app-management (default: 8089)
#   --userdata-port PORT for user-data service (default: 8040)
#   --messagebus-port PORT for message-bus (default: 8041)
#
# Exit codes:
#   0  All checks passed
#   1  One or more checks failed
#   2  Usage error

set -Eeuo pipefail

# ── Constants ─────────────────────────────────────────────────────────────────
readonly SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
readonly REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
readonly REPORTS_DIR="$REPO_ROOT/reports"
readonly APPS_DIR="$REPO_ROOT/appstore/Apps"
readonly APPSTORE_MOUNT="/var/lib/6dainas/appstore"
readonly CASAOS_DATA_DIR="/var/lib/6dainas"
readonly APP_DATA_DIR="/DATA/AppData"

# ── Colours ───────────────────────────────────────────────────────────────────
NO_COLOR=false
setup_colors() {
    if [[ -t 1 ]] && ! $NO_COLOR; then
        RED='\033[0;31m'; GREEN='\033[0;32m'; YELLOW='\033[1;33m'
        CYAN='\033[0;36m'; BOLD='\033[1m'; NC='\033[0m'
    else
        RED=''; GREEN=''; YELLOW=''; CYAN=''; BOLD=''; NC=''
    fi
}

log_pass()  { printf "  ${GREEN}[PASS]${NC} %s\n" "$*"; }
log_fail()  { printf "  ${RED}[FAIL]${NC} %s\n" "$*" >&2; }
log_warn()  { printf "  ${YELLOW}[WARN]${NC} %s\n" "$*" >&2; }
log_info()  { printf "  ${CYAN}[INFO]${NC} %s\n" "$*"; }
log_skip()  { printf "  [SKIP] %s\n" "$*"; }
log_head()  { printf "\n${BOLD}── %s${NC}\n" "$*"; }

# ── CLI ───────────────────────────────────────────────────────────────────────
QUICK=false
JSON_OUTPUT=false
OUTPUT_FILE=""
HOST="localhost"
GATEWAY_PORT=80
APP_MGMT_PORT=8089
USERDATA_PORT=8040
MESSAGEBUS_PORT=8041

while [[ $# -gt 0 ]]; do
    case "$1" in
        --quick)            QUICK=true ;;
        --json)             JSON_OUTPUT=true; NO_COLOR=true ;;
        --output)           shift; OUTPUT_FILE="$1" ;;
        --host)             shift; HOST="$1" ;;
        --gateway-port)     shift; GATEWAY_PORT="$1" ;;
        --app-mgmt-port)    shift; APP_MGMT_PORT="$1" ;;
        --userdata-port)    shift; USERDATA_PORT="$1" ;;
        --messagebus-port)  shift; MESSAGEBUS_PORT="$1" ;;
        -h|--help)
            sed -n '2,/^set -/p' "$0" | grep '^#' | sed 's/^# \?//'
            exit 0 ;;
        *)  printf "Unknown option: %s\n" "$1" >&2; exit 2 ;;
    esac
    shift
done

setup_colors

[[ -z "$OUTPUT_FILE" ]] && OUTPUT_FILE="$REPORTS_DIR/doctor-report.txt"

# ── Check infrastructure ──────────────────────────────────────────────────────
PASS=0; FAIL=0; WARN=0; SKIP=0
declare -a JSON_ENTRIES=()

record() {
    local status="$1" name="$2" detail="${3:-}"
    case "$status" in
        PASS) ((PASS++)) || true; log_pass "$name${detail:+ — $detail}" ;;
        FAIL) ((FAIL++)) || true; log_fail "$name${detail:+ — $detail}" ;;
        WARN) ((WARN++)) || true; log_warn "$name${detail:+ — $detail}" ;;
        SKIP) ((SKIP++)) || true; log_skip "$name${detail:+ — $detail}" ;;
    esac
    JSON_ENTRIES+=("{\"check\":$(json_str "$name\"),\"status\":\"$status\",\"detail\":$(json_str "$detail\")}")
}

json_str() {
    local s="${1//\\/\\\\}"
    s="${s//\"/\\\"}"
    printf '"%s"' "$s"
}

http_check() {
    local name="$1" url="$2" expect="${3:-200}"
    local code
    code=$(curl -s -o /dev/null -w '%{http_code}' --max-time 5 "$url" 2>/dev/null || echo "000")
    if [[ "$code" == "$expect" ]]; then
        record PASS "$name" "HTTP $code"
    else
        record FAIL "$name" "Expected HTTP $expect, got $code (url=$url)"
    fi
}

# ── 1. Docker ─────────────────────────────────────────────────────────────────
log_head "1/9 — Docker Daemon"

if docker info &>/dev/null; then
    local_version=$(docker version --format '{{.Server.Version}}' 2>/dev/null || echo 'unknown')
    record PASS "Docker daemon reachable" "version=$local_version"
else
    record FAIL "Docker daemon reachable" "docker info failed — is Docker running?"
fi

if docker compose version &>/dev/null; then
    compose_ver=$(docker compose version --short 2>/dev/null || echo 'unknown')
    record PASS "docker compose v2 available" "version=$compose_ver"
else
    record FAIL "docker compose v2 available" "docker compose not found"
fi

docker_socket="/var/run/docker.sock"
if [[ -S "$docker_socket" ]]; then
    record PASS "Docker socket exists" "$docker_socket"
    if [[ -r "$docker_socket" && -w "$docker_socket" ]]; then
        record PASS "Docker socket permissions" "readable and writable"
    else
        record FAIL "Docker socket permissions" "not readable/writable by current user — check docker group"
    fi
else
    record FAIL "Docker socket exists" "$docker_socket not found"
fi

# ── 2. Core Services ─────────────────────────────────────────────────────────
log_head "2/9 — Core Services (${HOST})"

http_check "Gateway health"          "http://${HOST}:${GATEWAY_PORT}/v1/sys/health"         200
http_check "App-Management health"   "http://${HOST}:${APP_MGMT_PORT}/v2/app_management/health" 200
http_check "User-Data health"        "http://${HOST}:${USERDATA_PORT}/v1/users/status"       200
http_check "MessageBus reachable"    "http://${HOST}:${MESSAGEBUS_PORT}/"                    200

# Check app-management appstore endpoint
appstore_info_code=$(curl -s -o /dev/null -w '%{http_code}' \
    --max-time 5 \
    "http://${HOST}:${APP_MGMT_PORT}/v2/app_management/appstore/list" 2>/dev/null || echo "000")
if [[ "$appstore_info_code" == "200" ]]; then
    record PASS "AppStore list endpoint" "HTTP 200"
else
    record WARN "AppStore list endpoint" "HTTP $appstore_info_code (may need auth token)"
fi

# ── 3. AppStore Filesystem ────────────────────────────────────────────────────
log_head "3/9 — AppStore Filesystem"

if [[ -d "$APPSTORE_MOUNT" ]]; then
    record PASS "AppStore mount exists" "$APPSTORE_MOUNT"
    # Count ZIPs
    zip_count=$(find "$APPSTORE_MOUNT" -name '*.zip' 2>/dev/null | wc -l | tr -d ' ')
    if [[ "$zip_count" -gt 0 ]]; then
        record PASS "AppStore ZIP(s) present" "$zip_count file(s)"
    else
        record WARN "AppStore ZIP(s) present" "No ZIP files found in $APPSTORE_MOUNT"
    fi
    # Check default.new
    default_new="$APPSTORE_MOUNT/default.new"
    if [[ -d "$default_new" ]]; then
        app_count=$(find "$default_new/Apps" -maxdepth 1 -mindepth 1 -type d 2>/dev/null | wc -l | tr -d ' ')
        record PASS "AppStore extracted (default.new)" "$app_count app(s)"
    else
        record FAIL "AppStore extracted (default.new)" "Not found — has the ZIP been extracted?"
    fi
else
    record WARN "AppStore mount exists" "$APPSTORE_MOUNT not found (expected on live system)"
fi

# Check repo-local appstore dir
if [[ -d "$APPS_DIR" ]]; then
    repo_app_count=$(find "$APPS_DIR" -maxdepth 1 -mindepth 1 -type d 2>/dev/null | wc -l | tr -d ' ')
    record PASS "Repo appstore/Apps/ exists" "$repo_app_count apps"
else
    record FAIL "Repo appstore/Apps/ exists" "$APPS_DIR not found"
fi

# ── 4. CasaOS Data Directory ─────────────────────────────────────────────────
log_head "4/9 — CasaOS Data Paths"

for path in "$CASAOS_DATA_DIR" "$APP_DATA_DIR"; do
    if [[ -d "$path" ]]; then
        if [[ -w "$path" ]]; then
            record PASS "Path writable: $path"
        else
            record FAIL "Path writable: $path" "Not writable — check permissions"
        fi
    else
        record WARN "Path exists: $path" "Not found (expected on live system)"
    fi
done

# SQLite databases
for db_pattern in \
    "$CASAOS_DATA_DIR/*.db" \
    "$CASAOS_DATA_DIR/db/*.db"; do
    # Use glob
    for db in $db_pattern; do
        [[ -f "$db" ]] || continue
        db_name="$(basename "$db")"
        if command -v sqlite3 &>/dev/null; then
            integrity=$(sqlite3 "$db" "PRAGMA integrity_check;" 2>/dev/null || echo "error")
            if [[ "$integrity" == "ok" ]]; then
                record PASS "SQLite integrity: $db_name" "ok"
            else
                record FAIL "SQLite integrity: $db_name" "$integrity"
            fi
        else
            record SKIP "SQLite integrity: $db_name" "sqlite3 not available"
        fi
    done
done

# ── 5. Compose File Integrity ─────────────────────────────────────────────────
log_head "5/9 — Compose File Integrity"

if [[ ! -d "$APPS_DIR" ]]; then
    record SKIP "Compose file scan" "APPS_DIR not found"
else
    compose_ok=0
    compose_fail=0
    slug_mismatches=0

    for app_dir in "$APPS_DIR"/*/; do
        [[ -d "$app_dir" ]] || continue
        folder="$(basename "$app_dir")"
        compose="$app_dir/docker-compose.yml"

        if [[ ! -f "$compose" ]]; then
            ((compose_fail++)) || true
            continue
        fi

        # Syntax check via python3-yaml
        if ! python3 -c "import yaml; yaml.safe_load(open('$compose'))" 2>/dev/null; then
            ((compose_fail++)) || true
            continue
        fi

        # Slug check
        name_field=$(grep -m1 '^name:' "$compose" 2>/dev/null \
            | awk '{print $2}' | tr -d '"'"'" | tr -d '\r' || true)
        if [[ -n "$name_field" && "$name_field" != "$folder" ]]; then
            ((slug_mismatches++)) || true
        fi

        ((compose_ok++)) || true

        $QUICK && [[ $((compose_ok + compose_fail)) -ge 10 ]] && break
    done

    total_apps=$((compose_ok + compose_fail))
    record PASS "Compose files readable" "$compose_ok/$total_apps valid"

    if [[ $compose_fail -gt 0 ]]; then
        record FAIL "Compose files with errors" "$compose_fail app(s) have missing/invalid compose"
    fi

    if [[ $slug_mismatches -gt 0 ]]; then
        record WARN "Slug mismatches (folder ≠ name:)" "$slug_mismatches app(s) — run normalize-appstore.sh --fix"
    else
        record PASS "Slug consistency" "All checked apps have matching folder/name:"
    fi
fi

# ── 6. x-casaos Metadata ─────────────────────────────────────────────────────
log_head "6/9 — App Metadata (x-casaos)"

if [[ ! -d "$APPS_DIR" ]]; then
    record SKIP "x-casaos metadata scan" "APPS_DIR not found"
elif ! command -v python3 &>/dev/null; then
    record SKIP "x-casaos metadata scan" "python3 not available"
else
    meta_ok=0; meta_warn=0; meta_fail=0
    checked=0

    for app_dir in "$APPS_DIR"/*/; do
        [[ -d "$app_dir" ]] || continue
        compose="$app_dir/docker-compose.yml"
        [[ -f "$compose" ]] || continue

        result=$(python3 - "$compose" <<'PYEOF' 2>/dev/null || echo "FAIL parse")
import sys, yaml
compose = sys.argv[1]
try:
    with open(compose) as f:
        doc = yaml.safe_load(f)
    x = doc.get('x-casaos') or doc.get('x-6dainas') or {}
    missing = []
    for field in ('title', 'main', 'icon', 'category', 'author', 'developer', 'description'):
        val = x.get(field)
        if not val:
            missing.append(field)
        elif field == 'title' and isinstance(val, dict) and not val.get('en_us'):
            missing.append('title.en_us')
    print('MISSING:' + ','.join(missing) if missing else 'OK')
except Exception as e:
    print(f'FAIL {e}')
PYEOF

        ((checked++)) || true

        if [[ "$result" == "OK" ]]; then
            ((meta_ok++)) || true
        elif [[ "$result" == MISSING:* ]]; then
            ((meta_warn++)) || true
        else
            ((meta_fail++)) || true
        fi

        $QUICK && [[ $checked -ge 10 ]] && break
    done

    suffix="$($QUICK && echo ' (quick scan, first 10 apps)' || true)"
    record PASS "Apps with complete metadata" "${meta_ok}/${checked}${suffix}"
    [[ $meta_warn -gt 0 ]] && record WARN "Apps with missing x-casaos fields" "${meta_warn} app(s)"
    [[ $meta_fail -gt 0 ]] && record FAIL "Apps with unparseable compose" "${meta_fail} app(s)"
fi

# ── 7. Volume Writability ─────────────────────────────────────────────────────
log_head "7/9 — Volume Writability"

for test_path in "$APP_DATA_DIR" "$CASAOS_DATA_DIR" "/tmp"; do
    [[ -d "$test_path" ]] || continue
    probe="$test_path/.6dainas-doctor-probe-$$"
    if touch "$probe" 2>/dev/null; then
        rm -f "$probe"
        record PASS "Writable: $test_path"
    else
        record FAIL "Writable: $test_path" "Cannot create files — check permissions"
    fi
done

# Check /DATA/AppData subdirectory access (sample first 3)
if [[ -d "$APP_DATA_DIR" ]]; then
    checked_vols=0
    for vol_dir in "$APP_DATA_DIR"/*/; do
        [[ -d "$vol_dir" ]] || continue
        [[ $checked_vols -ge 3 ]] && break
        probe="$vol_dir/.doctor-probe-$$"
        if touch "$probe" 2>/dev/null; then
            rm -f "$probe"
            record PASS "AppData subdir writable: $(basename "$vol_dir")"
        else
            record WARN "AppData subdir writable: $(basename "$vol_dir")" "Cannot write — check ownership"
        fi
        ((checked_vols++)) || true
    done
fi

# ── 8. WebSocket / EventBus ───────────────────────────────────────────────────
log_head "8/9 — WebSocket / EventBus"

if command -v curl &>/dev/null; then
    # Test SSE endpoint (CasaOS uses SSE for events on gateway)
    sse_code=$(curl -s -o /dev/null -w '%{http_code}' \
        --max-time 3 \
        -H "Accept: text/event-stream" \
        "http://${HOST}:${GATEWAY_PORT}/v1/events" 2>/dev/null || echo "000")
    if [[ "$sse_code" == "200" || "$sse_code" == "301" || "$sse_code" == "302" ]]; then
        record PASS "EventBus SSE endpoint reachable" "HTTP $sse_code"
    else
        record WARN "EventBus SSE endpoint reachable" "HTTP $sse_code (may require auth)"
    fi

    # Test MessageBus direct
    msgbus_code=$(curl -s -o /dev/null -w '%{http_code}' \
        --max-time 3 \
        "http://${HOST}:${MESSAGEBUS_PORT}/v1/health" 2>/dev/null || echo "000")
    if [[ "$msgbus_code" == "200" ]]; then
        record PASS "MessageBus /v1/health" "HTTP 200"
    else
        record WARN "MessageBus /v1/health" "HTTP $msgbus_code"
    fi
else
    record SKIP "WebSocket/EventBus checks" "curl not available"
fi

# ── 9. Environment ────────────────────────────────────────────────────────────
log_head "9/9 — Environment"

# python3 + yaml
if command -v python3 &>/dev/null; then
    if python3 -c "import yaml" 2>/dev/null; then
        record PASS "python3 + PyYAML available"
    else
        record WARN "python3 available but PyYAML missing" "Install: pip3 install pyyaml"
    fi
else
    record WARN "python3 not found" "Required for validate-appstore.sh"
fi

# zip + sha256sum
for tool in zip sha256sum; do
    if command -v "$tool" &>/dev/null; then
        record PASS "$tool available"
    else
        record WARN "$tool not available" "Required for build-appstore.sh"
    fi
done

# git
if command -v git &>/dev/null; then
    git_ver=$(git --version 2>/dev/null | cut -d' ' -f3 || echo 'unknown')
    record PASS "git available" "version=$git_ver"
else
    record WARN "git not available"
fi

# OS / arch
arch=$(uname -m 2>/dev/null || echo 'unknown')
os=$(uname -s 2>/dev/null || echo 'unknown')
record PASS "Platform" "${os}/${arch}"

# Disk space on /DATA
if [[ -d "/DATA" ]]; then
    avail=$(df -h /DATA 2>/dev/null | awk 'NR==2{print $4}' || echo 'unknown')
    record PASS "Disk available (/DATA)" "$avail free"
fi

# ── Report ────────────────────────────────────────────────────────────────────
mkdir -p "$REPORTS_DIR"

if $JSON_OUTPUT; then
    # Output JSON to stdout
    printf '{\n'
    printf '  "generated": "%s",\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)"
    printf '  "host": "%s",\n' "$HOST"
    printf '  "pass": %d,\n' "$PASS"
    printf '  "fail": %d,\n' "$FAIL"
    printf '  "warn": %d,\n' "$WARN"
    printf '  "skip": %d,\n' "$SKIP"
    printf '  "checks": [\n'
    local first_json=true
    for entry in "${JSON_ENTRIES[@]}"; do
        $first_json || printf ',\n'
        printf '    %s' "$entry"
        first_json=false
    done
    printf '\n  ]\n}\n'
else
    {
        printf '6DAiNAS-OS Doctor Report\n'
        printf 'Generated : %s\n' "$(date -u)"
        printf 'Host      : %s\n\n' "$HOST"
        printf 'PASS: %d | FAIL: %d | WARN: %d | SKIP: %d\n\n' "$PASS" "$FAIL" "$WARN" "$SKIP"
        printf 'See terminal output for details.\n'
    } > "$OUTPUT_FILE"
fi

# ── Summary ───────────────────────────────────────────────────────────────────
printf "\n${BOLD}── Doctor Summary ───────────────────────────────────────────────${NC}\n"
printf "   ${GREEN}PASS${NC}  : %d\n" "$PASS"
printf "   ${RED}FAIL${NC}  : %d\n" "$FAIL"
printf "   ${YELLOW}WARN${NC}  : %d\n" "$WARN"
printf "   [SKIP]: %d\n" "$SKIP"
printf "\n   Report : %s\n\n" "$OUTPUT_FILE"

if [[ $FAIL -gt 0 ]]; then
    log_fail "$FAIL critical issue(s) detected. Review failures above."
    exit 1
elif [[ $WARN -gt 0 ]]; then
    log_warn "$WARN warning(s). System may function but review recommended."
    exit 0
else
    log_pass "All checks passed. 6DAiNAS-OS looks healthy!"
    exit 0
fi
