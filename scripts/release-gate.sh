#!/usr/bin/env bash
# =============================================================================
# release-gate.sh — 6DAiNAS-OS Production Release Gate (Sprint.23 / Module 8)
# =============================================================================
#
# Validates that every release requirement is met before a build is tagged.
# Exit code 0 = gate passed. Non-zero = gate failed (CI blocks the release).
#
# Usage:
#   ./scripts/release-gate.sh [--host <ip:port>] [--skip-ui] [--skip-build]
#
# Options:
#   --host <ip:port>   Target host for live integration probes (default: localhost:80)
#   --skip-ui          Skip the npm/pnpm UI build gate (useful in Go-only CI)
#   --skip-build       Skip Go build gate (useful when builds are pre-validated)
#   --skip-live        Skip live service probes (static gate only)
#   --verbose          Enable verbose output
#
# =============================================================================

set -euo pipefail

# ── Colours ───────────────────────────────────────────────────────────────────
RED='\033[0;31m'; GREEN='\033[0;32m'; YELLOW='\033[1;33m'
BLUE='\033[0;34m'; BOLD='\033[1m'; RESET='\033[0m'

PASS="${GREEN}✓${RESET}"
FAIL="${RED}✗${RESET}"
WARN="${YELLOW}⚠${RESET}"
INFO="${BLUE}→${RESET}"

# ── Defaults ──────────────────────────────────────────────────────────────────
HOST="localhost:80"
SKIP_UI=false
SKIP_BUILD=false
SKIP_LIVE=false
VERBOSE=false
GATE_FAILURES=0
GATE_WARNINGS=0

# ── Argument parsing ──────────────────────────────────────────────────────────
while [[ $# -gt 0 ]]; do
    case "$1" in
        --host)       HOST="$2"; shift 2 ;;
        --skip-ui)    SKIP_UI=true; shift ;;
        --skip-build) SKIP_BUILD=true; shift ;;
        --skip-live)  SKIP_LIVE=true; shift ;;
        --verbose)    VERBOSE=true; shift ;;
        *) echo "Unknown argument: $1"; exit 1 ;;
    esac
done

BASE_URL="http://${HOST}"

# ── Helpers ───────────────────────────────────────────────────────────────────
log()   { echo -e "${INFO} $*"; }
pass()  { echo -e "${PASS} $*"; }
fail()  { echo -e "${FAIL} $*"; GATE_FAILURES=$((GATE_FAILURES + 1)); }
warn()  { echo -e "${WARN} $*"; GATE_WARNINGS=$((GATE_WARNINGS + 1)); }
section() { echo; echo -e "${BOLD}═══ $* ═══${RESET}"; }

http_get() {
    # Returns HTTP status code; body discarded.
    curl -s -o /dev/null -w '%{http_code}' --max-time 5 "$1" 2>/dev/null || echo "000"
}

http_body() {
    curl -s --max-time 5 "$1" 2>/dev/null || echo ""
}

check_json_field() {
    local json="$1" field="$2" expected="$3"
    local actual
    actual=$(echo "$json" | python3 -c "import sys,json; d=json.load(sys.stdin); print(d.get('$field',''))" 2>/dev/null || true)
    [[ "$actual" == "$expected" ]]
}

# =============================================================================
# GATE 1 — Go Build Verification
# =============================================================================
section "GATE 1: Go Build Verification"
if [[ "$SKIP_BUILD" == "true" ]]; then
    warn "Go build gate skipped (--skip-build)"
else
    SERVICES=(
        "./services/gateway"
        "./services/message-bus"
        "./services/user-service"
        "./services/local-storage"
        "./services/app-management"
        "./services/main"
        "./services/job-engine"
    )

    log "Building all 7 Go services (CGO_ENABLED=0 GOOS=linux)..."
    BUILD_FAILED=false
    for svc in "${SERVICES[@]}"; do
        svc_name=$(basename "$svc")
        if CGO_ENABLED=0 GOOS=linux go build "$svc/..." 2>&1 | grep -qE "^[^#].*error:"; then
            fail "Build FAILED: $svc_name"
            BUILD_FAILED=true
        else
            if CGO_ENABLED=0 GOOS=linux go build "$svc/..." 2>/dev/null; then
                pass "Build OK: $svc_name"
            else
                fail "Build FAILED: $svc_name"
                BUILD_FAILED=true
            fi
        fi
    done

    # go vet
    log "Running go vet..."
    if go vet ./... 2>&1 | grep -v "^#" | grep -c "." >/dev/null 2>&1; then
        VET_ERRORS=$(go vet ./... 2>&1 | grep -v "^#" | grep -c "." || true)
        if [[ "$VET_ERRORS" -gt 0 ]]; then
            fail "go vet: $VET_ERRORS errors"
        else
            pass "go vet: clean"
        fi
    else
        pass "go vet: clean"
    fi
fi

# =============================================================================
# GATE 2 — UI Build Verification
# =============================================================================
section "GATE 2: UI Build Verification"
if [[ "$SKIP_UI" == "true" ]]; then
    warn "UI build gate skipped (--skip-ui)"
else
    UI_DIR="./ui"
    if [[ ! -d "$UI_DIR" ]]; then
        fail "ui/ directory not found"
    else
        log "Installing UI dependencies..."
        if command -v pnpm &>/dev/null; then
            PKG_MGR="pnpm"
        else
            PKG_MGR="npm"
        fi

        if (cd "$UI_DIR" && "$PKG_MGR" install --silent 2>&1 | tail -5); then
            pass "UI deps installed"
        else
            fail "UI dependency install failed"
        fi

        log "Building UI (NODE_ENV=production)..."
        if (cd "$UI_DIR" && NODE_ENV=production "$PKG_MGR" run build 2>&1 | tail -10); then
            if [[ -d "$UI_DIR/dist" ]]; then
                DIST_SIZE=$(du -sh "$UI_DIR/dist" 2>/dev/null | cut -f1)
                pass "UI build complete (dist/ = $DIST_SIZE)"
            else
                fail "UI build produced no dist/ directory"
            fi
        else
            fail "UI build failed"
        fi
    fi
fi

# =============================================================================
# GATE 3 — Zero warning/error patterns in output
# =============================================================================
section "GATE 3: Zero Fatal Log Patterns"
log "Checking for forbidden patterns in source (unsupported protocol, log.Fatal, panic)..."

# Check for unsupported protocol scheme errors (Module 2 fix)
BAD_HTTPCALLS=$(grep -rn '"" +"/' ./services --include="*.go" 2>/dev/null | grep -v "_test.go" | wc -l || true)
if [[ "$BAD_HTTPCALLS" -gt 0 ]]; then
    fail "Found $BAD_HTTPCALLS potential empty-scheme URL concatenations (unsupported protocol risk)"
else
    pass "No empty-scheme URL concatenations found"
fi

# Check for os.Exit / log.Fatal in non-main files
FATAL_CALLS=$(grep -rn "os\.Exit\|log\.Fatal" ./services --include="*.go" 2>/dev/null \
    | grep -v "main\.go" | grep -v "_test\.go" | wc -l || true)
if [[ "$FATAL_CALLS" -gt 0 ]]; then
    warn "Found $FATAL_CALLS os.Exit/log.Fatal calls outside main.go (should use graceful shutdown)"
else
    pass "No os.Exit/log.Fatal calls outside main.go"
fi

# Check for hardcoded casaos: socket event strings in frontend
CASAOS_EVENTS=$(grep -rn '"casaos:' ./ui/src --include="*.js" --include="*.vue" 2>/dev/null | wc -l || true)
if [[ "$CASAOS_EVENTS" -gt 0 ]]; then
    fail "Found $CASAOS_EVENTS hardcoded casaos: socket event strings (must use 6dainas: namespace)"
else
    pass "No hardcoded casaos: socket event strings"
fi

# Check for success===200 patterns (wrong — should be success===0)
SUCCESS_200=$(grep -rn "success.*===.*200\|success.*==.*200" ./ui/src --include="*.js" --include="*.vue" 2>/dev/null | wc -l || true)
if [[ "$SUCCESS_200" -gt 0 ]]; then
    fail "Found $SUCCESS_200 success===200 checks (SUCCESS=0, not 200)"
else
    pass "No success===200 anti-pattern"
fi

# =============================================================================
# GATE 4 — Live Service Probes
# =============================================================================
section "GATE 4: Live Service Health Probes"
if [[ "$SKIP_LIVE" == "true" ]]; then
    warn "Live service probes skipped (--skip-live)"
else
    # Ping gateway
    STATUS=$(http_get "${BASE_URL}/ping")
    if [[ "$STATUS" == "200" ]]; then
        pass "Gateway /ping → $STATUS"
    else
        fail "Gateway /ping → $STATUS (expected 200)"
    fi

    # GET /v1/system/health
    HEALTH_BODY=$(http_body "${BASE_URL}/v1/system/health")
    HEALTH_STATUS=$(http_get "${BASE_URL}/v1/system/health")
    if [[ "$HEALTH_STATUS" == "200" || "$HEALTH_STATUS" == "206" ]]; then
        pass "GET /v1/system/health → $HEALTH_STATUS"
    else
        fail "GET /v1/system/health → $HEALTH_STATUS"
    fi

    # GET /v1/system/runtime
    RUNTIME_STATUS=$(http_get "${BASE_URL}/v1/system/runtime")
    if [[ "$RUNTIME_STATUS" == "200" || "$RUNTIME_STATUS" == "206" ]]; then
        pass "GET /v1/system/runtime → $RUNTIME_STATUS"
    else
        fail "GET /v1/system/runtime → $RUNTIME_STATUS"
    fi

    # GET /v1/system/deep-health
    DEEP_BODY=$(http_body "${BASE_URL}/v1/system/deep-health")
    DEEP_STATUS=$(http_get "${BASE_URL}/v1/system/deep-health")
    if [[ "$DEEP_STATUS" == "200" || "$DEEP_STATUS" == "206" ]]; then
        pass "GET /v1/system/deep-health → $DEEP_STATUS"
    else
        fail "GET /v1/system/deep-health → $DEEP_STATUS"
    fi

    # GET /v1/sys/utilization — check sys_disk is present
    UTIL_BODY=$(http_body "${BASE_URL}/v1/sys/utilization")
    if echo "$UTIL_BODY" | grep -q '"sys_disk"'; then
        pass "GET /v1/sys/utilization → sys_disk present"
    else
        fail "GET /v1/sys/utilization → sys_disk MISSING (storage widget will show 0 Bytes)"
    fi

    # Check unsupported protocol scheme in logs (live check)
    if command -v journalctl &>/dev/null; then
        PROTO_ERRORS=$(journalctl -u '6dainas-*' --since "5 minutes ago" --no-pager 2>/dev/null \
            | grep -c "unsupported protocol scheme" || true)
        if [[ "$PROTO_ERRORS" -gt 0 ]]; then
            fail "Found $PROTO_ERRORS 'unsupported protocol scheme' errors in service logs"
        else
            pass "No 'unsupported protocol scheme' errors in recent logs"
        fi
    else
        warn "journalctl not available — cannot check live service logs"
    fi
fi

# =============================================================================
# GATE 5 — WebSocket Self-Healing
# =============================================================================
section "GATE 5: WebSocket Recovery"
if [[ "$SKIP_LIVE" == "true" ]]; then
    warn "WebSocket gate skipped (--skip-live)"
else
    WS_STATUS=$(http_get "${BASE_URL}/v2/message_bus/socket.io/?EIO=4&transport=polling")
    if [[ "$WS_STATUS" == "200" ]]; then
        pass "WebSocket socket.io handshake endpoint → $WS_STATUS"
    else
        fail "WebSocket socket.io handshake endpoint → $WS_STATUS (expected 200)"
    fi
fi

# =============================================================================
# GATE 6 — Auth Endpoints
# =============================================================================
section "GATE 6: Auth Endpoints"
if [[ "$SKIP_LIVE" == "true" ]]; then
    warn "Auth gate skipped (--skip-live)"
else
    STATUS_STATUS=$(http_get "${BASE_URL}/v1/users/status")
    if [[ "$STATUS_STATUS" == "200" ]]; then
        pass "GET /v1/users/status → $STATUS_STATUS"
    else
        fail "GET /v1/users/status → $STATUS_STATUS (expected 200)"
    fi
fi

# =============================================================================
# GATE 7 — Release Artifacts
# =============================================================================
section "GATE 7: Release Artifact Integrity"
if [[ -f "release/checksums.sha256" ]]; then
    if sha256sum --check release/checksums.sha256 --quiet 2>/dev/null; then
        pass "SHA256 checksums verified"
    else
        fail "SHA256 checksum verification failed"
    fi
else
    warn "release/checksums.sha256 not found — run scripts/release-package.sh first"
fi

if [[ -f "release/RELEASE_MANIFEST.json" ]]; then
    pass "RELEASE_MANIFEST.json present"
else
    warn "release/RELEASE_MANIFEST.json not found"
fi

# =============================================================================
# SUMMARY
# =============================================================================
section "RELEASE GATE SUMMARY"
echo
echo -e "  Gate failures : ${RED}${BOLD}${GATE_FAILURES}${RESET}"
echo -e "  Gate warnings : ${YELLOW}${GATE_WARNINGS}${RESET}"
echo

if [[ "$GATE_FAILURES" -eq 0 ]]; then
    echo -e "${GREEN}${BOLD}✓ RELEASE GATE PASSED — v1.3.0-rc.1 is ready for release${RESET}"
    echo
    exit 0
else
    echo -e "${RED}${BOLD}✗ RELEASE GATE FAILED — ${GATE_FAILURES} gate(s) must be resolved before release${RESET}"
    echo
    exit 1
fi
