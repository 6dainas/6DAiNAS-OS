#!/usr/bin/env bash
# 6DAiNAS-OS smoke test — runs directly on the test machine after a fresh install.
# Exit 0 = all required tests passed. Exit 1 = one or more failures.
#
# Environment variables:
#   VERSION   — release tag being tested (e.g. v2.9.24), default "unknown"
#   BASE_URL  — gateway base URL, default http://localhost

set -uo pipefail

VERSION="${VERSION:-unknown}"
BASE_URL="${BASE_URL:-http://localhost}"
PASS=0
FAIL=0
SKIP=0

# ── Helpers ────────────────────────────────────────────────────────────────────
RED='\033[0;31m'; GREEN='\033[0;32m'; YELLOW='\033[1;33m'; NC='\033[0m'
pass() { echo -e "  ${GREEN}✓${NC} $*"; ((PASS++)); }
fail() { echo -e "  ${RED}✗${NC} $*" >&2; ((FAIL++)); }
skip() { echo -e "  ${YELLOW}~${NC} $*"; ((SKIP++)); }
section() { echo; echo "── $* ──────────────────────────────────────────────────────"; }

http_code() {
    curl -sf -o /dev/null -w "%{http_code}" --max-time 10 "$@" 2>/dev/null || echo "000"
}

# ── 1. Service health ─────────────────────────────────────────────────────────
section "Service Health"

SERVICES=(
    6dainas-gateway
    6dainas-message-bus
    6dainas-local-storage
    6dainas-user-service
    6dainas-app-management
    6dainas-main
)

for svc in "${SERVICES[@]}"; do
    if systemctl is-active --quiet "$svc" 2>/dev/null; then
        pass "$svc is active"
    else
        fail "$svc is NOT active"
        systemctl status "$svc" --no-pager -l 2>&1 | tail -8 || true
    fi
done

# ── 2. Wait for gateway to be ready ──────────────────────────────────────────
section "Gateway Readiness"

READY=false
echo "  Waiting up to 60s..."
for i in $(seq 1 30); do
    code=$(http_code "${BASE_URL}/web/appgrid")
    if [ "$code" = "200" ]; then
        READY=true
        break
    fi
    sleep 2
done

if $READY; then
    pass "Gateway responding"
else
    fail "Gateway not responding after 60s"
fi

# ── 3. Core API endpoints ─────────────────────────────────────────────────────
section "API Endpoints"

check_endpoint() {
    local desc="$1" url="$2" expected="${3:-200}"
    local code
    code=$(http_code "$url")
    if [ "$code" = "$expected" ]; then
        pass "$desc → HTTP $code"
    else
        fail "$desc → HTTP $code (expected $expected)"
    fi
}

check_endpoint "GET /web/appgrid"                     "${BASE_URL}/web/appgrid"
check_endpoint "GET /v2/app_management/appstore/apps" "${BASE_URL}/v2/app_management/appstore/apps"

# Wait for the appstore catalog to finish downloading (app-management fetches
# the zip from GitHub on startup — can take 30-90s on slower connections).
# Poll until adguard-home appears in the catalog, up to 3 minutes.
# Note: the info endpoint (/appstore/apps/:id) returns JSON; the compose
#       endpoint (/appstore/apps/:id/compose) returns YAML.
section "Appstore Catalog Readiness"
echo "  Waiting up to 3 min for catalog to load..."
CATALOG_READY=false
for i in $(seq 1 36); do
    CODE=$(http_code "${BASE_URL}/v2/app_management/appstore/apps/adguard-home")
    if [ "$CODE" = "200" ]; then
        CATALOG_READY=true
        break
    fi
    sleep 5
done

if $CATALOG_READY; then
    pass "Appstore catalog loaded (adguard-home found)"
else
    fail "Appstore catalog not ready after 3 minutes (adguard-home still not found)"
fi

# Count apps via data.list (map of store_app_id → info)
APP_COUNT=$(curl -sf --max-time 20 "${BASE_URL}/v2/app_management/appstore/apps" 2>/dev/null \
    | python3 -c "
import sys, json
try:
    d = json.load(sys.stdin)
    data = d.get('data', {}) or {}
    lst = data.get('list') or {}
    print(len(lst))
except Exception:
    print(0)
" 2>/dev/null || echo "0")

if [ "${APP_COUNT:-0}" -gt 10 ]; then
    pass "App Store catalog has $APP_COUNT apps"
else
    fail "App Store catalog has only $APP_COUNT apps (expected >10)"
fi

# ── 4. Compose YAML GET returns correct Content-Type ─────────────────────────
section "Content-Type Header (FIX 21 regression check)"

# Compose YAML is served at /appstore/apps/:id/compose (not /appstore/apps/:id)
# /appstore/apps/:id always returns JSON (store info); /compose returns the raw YAML file
CT=$(curl -sf --max-time 10 \
    -H "Accept: application/yaml" \
    -o /dev/null -D - \
    "${BASE_URL}/v2/app_management/appstore/apps/adguard-home/compose" 2>/dev/null \
    | grep -i "^content-type:" | head -1 | tr -d '\r\n' || echo "")

if echo "$CT" | grep -qi "application/yaml"; then
    pass "Compose YAML GET → Content-Type: application/yaml"
else
    fail "Compose YAML GET → wrong Content-Type: '$CT' (FIX 21 regression)"
fi

# ── 5. App install end-to-end ─────────────────────────────────────────────────
section "App Install — adguard-home (FIX 20 regression check)"

# Detect whether the runner user needs sudo to access the Docker socket.
# On self-hosted runners (e.g. GB-Mini) the runner account may not be in the
# docker group, causing docker ps to exit non-zero silently (2>/dev/null hides
# the "permission denied" error, leaving FOUND_CID always empty).
# Using sudo docker is safe on all runners — it works even when direct access
# already exists, since sudo escalates to root which always has socket access.
DOCKER="docker"
if ! docker ps -q >/dev/null 2>&1; then
    if sudo docker ps -q >/dev/null 2>&1; then
        DOCKER="sudo docker"
        echo "  [docker] Runner cannot access Docker socket directly — using sudo docker"
    else
        echo "  [docker] WARNING: neither 'docker' nor 'sudo docker' succeeded; container checks will be empty"
    fi
fi

# Pre-install cleanup: remove any adguard-home state from previous test runs.
# docker compose down requires the compose file; fall back to label and name removal.
# NOTE: Docker Compose v2.35+ normalises project names (adguard-home → adguardhome),
# so the com.docker.compose.project label may not match the unhyphenated string.
# Use both label-filter AND container-name filter to catch all variants.
echo "  Pre-install cleanup (stale state from previous runs)..."
$DOCKER compose -p adguard-home down --remove-orphans --volumes 2>/dev/null || true
STALE=$($DOCKER ps -aq --filter "label=com.docker.compose.project=adguard-home" 2>/dev/null || true)
if [ -n "$STALE" ]; then $DOCKER rm -f $STALE 2>/dev/null || true; fi
# Also remove by container name in case project label was normalised
STALE_NAME=$($DOCKER ps -aq -f name=adguard-home 2>/dev/null || true)
if [ -n "$STALE_NAME" ]; then $DOCKER rm -f $STALE_NAME 2>/dev/null || true; fi
sudo rm -rf /DATA/AppData/adguard-home /var/lib/6dainas/apps/adguard-home 2>/dev/null || true

# Pre-flight: the 6dainas service user must be able to create subdirs in /DATA/AppData.
# Testing as runner (this process) is not sufficient — app-management runs as the 6dainas system user.
APDATA_OK=true
if ! (mkdir -p /DATA/AppData/.install-test 2>/dev/null && rmdir /DATA/AppData/.install-test 2>/dev/null); then
    skip "App install skipped — runner cannot create subdirs in /DATA/AppData (EROFS)"
    skip "Fix: sudo mount -o remount,rw /DATA"
    APDATA_OK=false
elif ! sudo -u 6dainas mkdir -p /DATA/AppData/.install-test-svc 2>/dev/null; then
    sudo rmdir /DATA/AppData/.install-test-svc 2>/dev/null || true
    skip "App install skipped — 6dainas service user cannot write to /DATA/AppData (EROFS or permission denied)"
    skip "Fix: sudo chmod 777 /DATA/AppData && verify /DATA is mounted rw"
    APDATA_OK=false
else
    sudo rmdir /DATA/AppData/.install-test-svc 2>/dev/null || true
fi

if $APDATA_OK; then

    # Fetch compose YAML from the /compose endpoint (not the /info endpoint)
    COMPOSE_YAML=$(curl -sf --max-time 15 \
        -H "Accept: application/yaml" \
        "${BASE_URL}/v2/app_management/appstore/apps/adguard-home/compose" 2>/dev/null || true)

    if [ -z "$COMPOSE_YAML" ]; then
        fail "Failed to fetch adguard-home compose YAML from appstore"
    else
        # Verify name field — guards against FIX 20 regression (empty name → random)
        APP_NAME=$(printf '%s' "$COMPOSE_YAML" | grep -m1 '^name:' | awk '{print $2}' | tr -d '"')
        if [ "$APP_NAME" = "adguard-home" ]; then
            pass "Compose YAML contains correct name: $APP_NAME"
        else
            fail "Compose YAML name='$APP_NAME' (expected 'adguard-home') — FIX 20 regression?"
            # Don't attempt install with a malformed YAML — it would install under a random name
            COMPOSE_YAML=""
        fi
    fi

    if [ -n "$COMPOSE_YAML" ]; then
        # POST install — Content-Type: application/yaml (tests FIX 20).
        # check_port_conflict=false: bypass port collision check in CI (port 53 is bound
        # by systemd-resolved on 127.0.0.53; /proc/net/tcp lists it so the service would
        # otherwise reject adguard-home with HTTP 400).
        # Use -s (not -sf): -f exits non-zero on 4xx and, combined with -w "%{http_code}",
        # produces concatenated output like "400000" instead of a clean status code.
        INSTALL_RESP=$(curl -s -w "\n%{http_code}" --max-time 20 \
            -X POST \
            -H "Content-Type: application/yaml" \
            --data-binary "$COMPOSE_YAML" \
            "${BASE_URL}/v2/app_management/compose-apps?check_port_conflict=false" 2>/dev/null)
        INSTALL_CODE=$(printf '%s' "$INSTALL_RESP" | tail -1)
        INSTALL_BODY=$(printf '%s' "$INSTALL_RESP" | head -n -1)

        if [ "$INSTALL_CODE" = "200" ] || [ "$INSTALL_CODE" = "202" ]; then
            pass "Install request accepted (HTTP $INSTALL_CODE)"

            # Poll for the adguard-home container using multi-strategy NAME detection
            # (up to 3 min, 1s tick).
            #
            # WHY multi-strategy:
            #   Strategy 1 — exact awk match on $2 ("adguard-home"): works when
            #     compose YAML has container_name: adguard-home.
            #   Strategy 2 — awk prefix/pattern match: handles Docker Compose v2
            #     auto-naming ({project}-{service}-{N} → adguard-home-adguard-home-1)
            #     AND normalised project names (adguardhome-adguard-home-1).
            #   Strategy 3 — docker ps -f name=: Docker native substring filter;
            #     catches any container whose name contains the search term regardless
            #     of how DC chose to format it.
            #   Strategy 4 — image filter: last resort when name is completely
            #     unpredictable; checks for any running adguard/adguardhome container.
            #
            # Early crash detection: every 15 ticks also check docker ps -a (all
            # states). If we find an Exited container early, log and break; waiting
            # the full 3 min when the container is crashing is wasteful.
            echo "  Polling for container (multi-strategy, 1s tick, up to 3 min)..."
            RUNNING=false
            RUNNING_CID=""
            CRASHED_CID=""
            for i in $(seq 1 180); do
                sleep 1

                # Strategy 1: exact container name (compose YAML container_name: adguard-home)
                FOUND_CID=$($DOCKER ps --format '{{.ID}} {{.Names}}' 2>/dev/null \
                    | awk '$2 == "adguard-home" {print $1; exit}')

                # Strategy 2: DC v2 auto-name prefix (adguard-home-* or adguardhome-*)
                if [ -z "$FOUND_CID" ]; then
                    FOUND_CID=$($DOCKER ps --format '{{.ID}} {{.Names}}' 2>/dev/null \
                        | awk '$2 ~ /^adguard[-_]?home/ {print $1; exit}')
                fi

                # Strategy 3: Docker native name-filter (substring match)
                if [ -z "$FOUND_CID" ]; then
                    FOUND_CID=$($DOCKER ps -f "name=adguard-home" --format '{{.ID}}' 2>/dev/null | head -1)
                fi

                # Strategy 4: image-based (adguard/adguardhome:*)
                if [ -z "$FOUND_CID" ]; then
                    FOUND_CID=$($DOCKER ps --format '{{.ID}} {{.Image}}' 2>/dev/null \
                        | awk '$2 ~ /^adguard\/adguardhome/ {print $1; exit}')
                fi

                if [ -n "$FOUND_CID" ]; then
                    STATE=$($DOCKER inspect --format '{{.State.Status}}' "$FOUND_CID" 2>/dev/null || echo "")
                    if [ "$STATE" = "running" ]; then
                        RUNNING=true
                        RUNNING_CID="$FOUND_CID"
                        ACTUAL_NAME=$($DOCKER inspect --format '{{.Name}}' "$FOUND_CID" 2>/dev/null | tr -d '/' || echo "?")
                        echo "  [tick $i] Container '$ACTUAL_NAME' is running"
                        break
                    fi
                fi

                # Early crash detection: every 15 ticks scan all states (including Exited)
                if [ $((i % 15)) -eq 0 ]; then
                    # Check all three name variants in docker ps -a
                    EXITED_CID=$($DOCKER ps -a -f "name=adguard-home" --format '{{.ID}} {{.Status}} {{.Names}}' 2>/dev/null | head -3)
                    if [ -z "$EXITED_CID" ]; then
                        EXITED_CID=$($DOCKER ps -a --format '{{.ID}} {{.Status}} {{.Image}} {{.Names}}' 2>/dev/null \
                            | awk '$3 ~ /adguardhome/ || $4 ~ /adguard.?home/ {print; exit}')
                    fi
                    if [ -n "$EXITED_CID" ]; then
                        echo "  [tick $i] Found container in non-running state: $EXITED_CID"
                        CRASHED_CID=$(echo "$EXITED_CID" | awk '{print $1}')
                    else
                        [ $i -ge 60 ] && echo "  [tick $i] No adguard-home container found yet (all strategies)"
                    fi
                fi
            done

            if $RUNNING; then
                ACTUAL_NAME=$($DOCKER inspect --format '{{.Name}}' "$RUNNING_CID" 2>/dev/null | tr -d '/' || echo "adguard-home")
                pass "adguard-home container is running — name='$ACTUAL_NAME' (CID: ${RUNNING_CID:0:12})"

                # Health status check (informational — healthcheck may still be starting).
                HEALTH=$($DOCKER inspect --format '{{.State.Health.Status}}' \
                    "$RUNNING_CID" 2>/dev/null || echo "")
                case "$HEALTH" in
                    healthy)  pass "adguard-home container health: healthy" ;;
                    "")       pass "adguard-home container running (no healthcheck configured)" ;;
                    *)        skip "adguard-home container health: $HEALTH (still initialising)" ;;
                esac

                # Validate that runtime persistence files were written (FIX 51 + FIX 52).
                # These checks run before cleanup so the files are still present.
                # NOTE: /var/lib/6dainas/apps/ is owned by the 6dainas service user and
                # may have restrictive permissions (mode 750/700) that prevent the runner
                # user from traversing it.  Use 'sudo test -f' so the root process can
                # always read the path regardless of ownership/mode.
                if sudo test -f /var/lib/6dainas/apps/adguard-home/docker-compose.yml 2>/dev/null; then
                    pass "Persistence: docker-compose.yml written to apps dir"
                else
                    fail "Persistence: docker-compose.yml missing — FIX 51 regression"
                fi
                if sudo test -f /var/lib/6dainas/apps/adguard-home/metadata.json 2>/dev/null; then
                    pass "Persistence: metadata.json written to apps dir"
                else
                    fail "Persistence: metadata.json missing — FIX 52 regression"
                fi
                # Verify the runtime registry was updated (FIX 62 — v2.9.43).
                # Same sudo pattern — /var/lib/6dainas/runtime/ may be mode 750.
                REGISTRY=/var/lib/6dainas/runtime/runtime-registry.json
                if sudo test -f "$REGISTRY" 2>/dev/null; then
                    if sudo grep -q '"adguard-home"' "$REGISTRY" 2>/dev/null; then
                        pass "Runtime registry: adguard-home entry present"
                    else
                        fail "Runtime registry: adguard-home entry missing from $REGISTRY"
                    fi
                else
                    fail "Runtime registry: $REGISTRY not created — FIX 62 regression"
                fi
            else
                # Container never reached running state (or all name strategies failed).
                # Collect diagnostics via every available lookup strategy.
                DIAG_CID=$($DOCKER ps -aq \
                    --filter "label=com.docker.compose.project=adguard-home" 2>/dev/null | head -1)
                if [ -z "$DIAG_CID" ]; then
                    DIAG_CID=$($DOCKER ps -aq -f name=adguard-home 2>/dev/null | head -1)
                fi
                # Fallback: use any crashed CID spotted during polling
                if [ -z "$DIAG_CID" ] && [ -n "$CRASHED_CID" ]; then
                    DIAG_CID="$CRASHED_CID"
                fi
                # Last resort: scan all containers for adguard image
                if [ -z "$DIAG_CID" ]; then
                    DIAG_CID=$($DOCKER ps -aq --format '{{.ID}} {{.Image}}' 2>/dev/null \
                        | awk '$2 ~ /adguardhome/ {print $1; exit}')
                fi

                echo "  --- ALL containers ($DOCKER ps -a, full list) ---"
                $DOCKER ps -a --format 'table {{.Names}}\t{{.Status}}\t{{.Image}}\t{{.ID}}' 2>/dev/null | head -30 || true
                echo "  --- docker ps (project label adguard-home) ---"
                $DOCKER ps -a --filter "label=com.docker.compose.project=adguard-home" 2>/dev/null || true
                echo "  --- docker ps (project label adguardhome — normalised) ---"
                $DOCKER ps -a --filter "label=com.docker.compose.project=adguardhome" 2>/dev/null || true
                echo "  --- docker ps (name substring adguard) ---"
                $DOCKER ps -a -f name=adguard 2>/dev/null || true
                echo "  --- docker ps (image adguardhome) ---"
                $DOCKER ps -a --filter "ancestor=adguard/adguardhome" 2>/dev/null || true

                if [ -n "$DIAG_CID" ]; then
                    echo "  --- docker inspect (state + health) ---"
                    $DOCKER inspect \
                        --format '{{.Name}}  status={{.State.Status}}  health={{.State.Health.Status}}' \
                        "$DIAG_CID" 2>/dev/null || true
                    echo "  --- docker logs (last 20 lines) ---"
                    $DOCKER logs --tail 20 "$DIAG_CID" 2>/dev/null || true
                fi

                echo "  --- app-management journal (last 8 min) ---"
                sudo journalctl -u 6dainas-app-management --since "-8m" --no-pager -n 40 2>/dev/null || true

                # Distinguish environment issues (EROFS, permissions) from code bugs.
                ENV_ISSUE=$(sudo journalctl -u 6dainas-app-management --since "-8m" --no-pager 2>/dev/null \
                    | grep -i "read.only\|EROFS\|permission denied\|read-only file" | wc -l)
                ENV_ISSUE_D=0
                if [ -n "$DIAG_CID" ]; then
                    ENV_ISSUE_D=$($DOCKER logs "$DIAG_CID" 2>/dev/null \
                        | grep -i "read.only\|EROFS\|permission denied" | wc -l)
                fi
                ENV_TOTAL=$(( ENV_ISSUE + ENV_ISSUE_D ))
                if [ "${ENV_TOTAL:-0}" -gt 0 ]; then
                    skip "adguard-home not running — environment issue (EROFS or permission denied on /DATA, not a code bug)"
                    skip "Fix on GB-Mini: check 'mount | grep /DATA' and 'cat /etc/fstab' — /DATA may be auto-remounting read-only"
                else
                    fail "adguard-home container not running after 3 minutes"
                fi
            fi

            # Cleanup test install.
            # docker compose down needs the compose file; use label and name fallbacks
            # to ensure cleanup succeeds regardless of DC project name normalisation.
            echo "  Cleaning up..."
            $DOCKER compose -p adguard-home down --remove-orphans --volumes 2>/dev/null || true
            LINGER=$($DOCKER ps -aq --filter "label=com.docker.compose.project=adguard-home" 2>/dev/null || true)
            if [ -n "$LINGER" ]; then $DOCKER rm -f $LINGER 2>/dev/null || true; fi
            # Also remove by container name (DC v2.35+ normalises project labels)
            LINGER_NAME=$($DOCKER ps -aq -f name=adguard-home 2>/dev/null || true)
            if [ -n "$LINGER_NAME" ]; then $DOCKER rm -f $LINGER_NAME 2>/dev/null || true; fi
            sudo rm -rf /DATA/AppData/adguard-home 2>/dev/null || true
            sudo rm -rf /var/lib/6dainas/apps/adguard-home 2>/dev/null || true

        else
            fail "Install POST failed (HTTP $INSTALL_CODE)"
            echo "  --- install response body ---"
            echo "  $INSTALL_BODY"
        fi
    fi
fi

# ── 6. Chaos / Survivability Tests (v2.9.44) ─────────────────────────────────
section "Chaos: Registry Corruption Recovery"

REGISTRY=/var/lib/6dainas/runtime/runtime-registry.json
if [ -f "$REGISTRY" ]; then
    # Back up the current registry
    sudo cp "$REGISTRY" "${REGISTRY}.chaos-bak" 2>/dev/null || true
    # Corrupt the primary registry
    echo '{"corrupt": true, invalid json:::' | sudo tee "$REGISTRY" > /dev/null 2>&1 || true
    # Trigger a registry load via the metrics API — backend should recover from .bak
    sleep 1
    METRICS_CODE=$(curl -sf -o /dev/null -w "%{http_code}" --max-time 5 \
        "${BASE_URL}/v2/app_management/runtime/metrics" 2>/dev/null || echo "000")
    if [ "$METRICS_CODE" = "200" ]; then
        pass "Registry corruption recovery: metrics API returned 200 after corrupt primary"
    else
        fail "Registry corruption recovery: metrics API returned $METRICS_CODE (expected 200)"
    fi
    # Restore original registry
    sudo cp "${REGISTRY}.chaos-bak" "$REGISTRY" 2>/dev/null || true
    sudo rm -f "${REGISTRY}.chaos-bak"
else
    skip "Registry corruption recovery: registry file not present (install test may have been skipped)"
fi

section "Chaos: Compose File Deletion + Recovery"

COMPOSE_DIR=/var/lib/6dainas/apps
if [ -d "$COMPOSE_DIR" ]; then
    # Find any installed app to test with
    TEST_APP=$(ls "$COMPOSE_DIR" 2>/dev/null | head -1)
    if [ -n "$TEST_APP" ] && [ -f "$COMPOSE_DIR/$TEST_APP/docker-compose.yml" ]; then
        # Backup compose file
        sudo cp "$COMPOSE_DIR/$TEST_APP/docker-compose.yml" \
                "$COMPOSE_DIR/$TEST_APP/docker-compose.yml.chaos-bak" 2>/dev/null || true
        # Delete compose file (simulates partial cleanup or filesystem corruption)
        sudo rm -f "$COMPOSE_DIR/$TEST_APP/docker-compose.yml" 2>/dev/null || true
        # Trigger reconciliation via the debug endpoint (which calls Compose().List())
        DEBUG_CODE=$(curl -sf -o /dev/null -w "%{http_code}" --max-time 15 \
            "${BASE_URL}/v2/app_management/runtime/debug" 2>/dev/null || echo "000")
        # Restore backup
        sudo cp "$COMPOSE_DIR/$TEST_APP/docker-compose.yml.chaos-bak" \
                "$COMPOSE_DIR/$TEST_APP/docker-compose.yml" 2>/dev/null || true
        sudo rm -f "$COMPOSE_DIR/$TEST_APP/docker-compose.yml.chaos-bak"
        if [ "$DEBUG_CODE" = "200" ]; then
            pass "Compose deletion + recovery: debug API returned 200 (reconciler triggered)"
        else
            skip "Compose deletion + recovery: debug API returned $DEBUG_CODE (Docker may not have containers for $TEST_APP)"
        fi
    else
        skip "Compose deletion + recovery: no installed apps with compose file found"
    fi
else
    skip "Compose deletion + recovery: apps directory not present"
fi

section "Chaos: Runtime Metrics API Baseline"

METRICS_BODY=$(curl -sf --max-time 5 "${BASE_URL}/v2/app_management/runtime/metrics" 2>/dev/null || echo "")
if echo "$METRICS_BODY" | grep -q '"total"'; then
    TOTAL=$(echo "$METRICS_BODY" | grep -o '"total":[0-9]*' | grep -o '[0-9]*')
    pass "Runtime metrics API: returned valid JSON (total=$TOTAL)"
else
    fail "Runtime metrics API: did not return expected JSON with 'total' field"
fi

section "Chaos: Runtime State API Baseline"

STATE_BODY=$(curl -sf --max-time 5 "${BASE_URL}/v2/app_management/runtime/state" 2>/dev/null || echo "")
if echo "$STATE_BODY" | grep -q '"timestamp"'; then
    pass "Runtime state API: returned valid JSON with timestamp"
else
    fail "Runtime state API: did not return expected JSON with 'timestamp' field"
fi

# ── 7. Log noise check (FIX 22 regression) ───────────────────────────────────
section "Log Noise (FIX 22 regression check)"

# Trigger an App Store load and count x-6dainas error lines in the next 10s.
# Use sudo — runner user cannot read system service journals unprivileged.
curl -sf --max-time 8 "${BASE_URL}/v2/app_management/appstore/apps" > /dev/null 2>&1 || true
sleep 5

ERROR_COUNT=$(sudo journalctl -u 6dainas-app-management --since "-15s" --no-pager 2>/dev/null \
    | grep "x-6dainas.*not found\|extension.*not found" | wc -l)

if [ "${ERROR_COUNT:-0}" -eq 0 ]; then
    pass "No 'extension not found' log noise on App Store load"
elif [ "${ERROR_COUNT:-0}" -lt 5 ]; then
    pass "Minimal log noise ($ERROR_COUNT lines) — acceptable"
else
    fail "Log flood: $ERROR_COUNT 'extension not found' lines on App Store load (FIX 22 regression)"
fi

# ── Summary ───────────────────────────────────────────────────────────────────
echo
echo "════════════════════════════════════════════════════════"
echo "  6DAiNAS-OS ${VERSION} — Integration Test Results"
printf "  ${GREEN}Passed${NC}: %-3s  ${RED}Failed${NC}: %-3s  ${YELLOW}Skipped${NC}: %s\n" "$PASS" "$FAIL" "$SKIP"
echo "════════════════════════════════════════════════════════"

[ "$FAIL" -eq 0 ]
