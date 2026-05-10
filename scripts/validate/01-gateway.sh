#!/usr/bin/env bash
# scripts/validate/01-gateway.sh — Gateway & routes.json subsystem validator
#
# Checks:
#   1. /var/run/6dainas/management.url exists, is well-formed, and responds
#   2. /var/run/6dainas/routes.json exists and is valid JSON (NOT just missing-vs-corrupt)
#   3. routes.json contains core service routes
#   4. Distinguishes "file missing" from "file corrupt" in output
#   5. All *.url files in /var/run/6dainas/ have live HTTP endpoints
#   6. gateway systemd unit is active
#
# Exit: 0=ok  1=critical  2=warning
#
# Idempotent: safe to run at any time, makes no changes.

set -euo pipefail

readonly RUNTIME_DIR="/var/run/6dainas"
readonly ROUTES_JSON="$RUNTIME_DIR/routes.json"
readonly MGMT_URL_FILE="$RUNTIME_DIR/management.url"
readonly HTTP_TIMEOUT=5
readonly REQUIRED_ROUTES=("app-management" "message-bus" "user-service")

JSON_OUTPUT=false
[[ "${1:-}" == "--json" ]] && JSON_OUTPUT=true

CRITICAL=0
WARN=0
declare -a FAILURES=()
declare -a WARNINGS=()

fail() { CRITICAL=$((CRITICAL+1)); FAILURES+=("$1"); }
warn() { WARN=$((WARN+1)); WARNINGS+=("$1"); }

# ── 1. systemd unit status ────────────────────────────────────────────────────
if command -v systemctl >/dev/null 2>&1; then
  if ! systemctl is-active --quiet 6dainas-gateway 2>/dev/null; then
    fail "6dainas-gateway.service is not active (run: systemctl status 6dainas-gateway)"
  fi
fi

# ── 2. management.url ─────────────────────────────────────────────────────────
if [[ ! -f "$MGMT_URL_FILE" ]]; then
  fail "management.url MISSING at $MGMT_URL_FILE — gateway never started or crashed before writing URL"
elif [[ ! -s "$MGMT_URL_FILE" ]]; then
  fail "management.url EXISTS but is EMPTY — gateway crashed mid-write"
elif ! grep -qE '^https?://' "$MGMT_URL_FILE"; then
  fail "management.url MALFORMED (content: $(cat "$MGMT_URL_FILE" | head -c 80))"
else
  MGMT_URL="$(cat "$MGMT_URL_FILE")"
  if ! curl -sf --max-time "$HTTP_TIMEOUT" "${MGMT_URL}/ping" >/dev/null 2>&1; then
    fail "gateway management server UNREACHABLE at ${MGMT_URL}/ping (timeout=${HTTP_TIMEOUT}s) — stale URL file?"
  fi
fi

# ── 3. routes.json ────────────────────────────────────────────────────────────
if [[ ! -f "$ROUTES_JSON" ]]; then
  # Distinguish: was this ever written? Check if gateway has been running for > 30s
  if [[ -f "$MGMT_URL_FILE" ]]; then
    MGMT_AGE_S=$(( $(date +%s) - $(stat -c%Y "$MGMT_URL_FILE" 2>/dev/null || echo 0) ))
    if [[ "$MGMT_AGE_S" -gt 30 ]]; then
      fail "routes.json MISSING after gateway running ${MGMT_AGE_S}s — no services registered"
    else
      warn "routes.json not yet written (gateway started ${MGMT_AGE_S}s ago — services still registering)"
    fi
  else
    fail "routes.json MISSING and management.url also missing — gateway not started"
  fi
elif [[ ! -s "$ROUTES_JSON" ]]; then
  fail "routes.json EXISTS but is EMPTY (zero bytes) — write was interrupted; atomic-write fix needed"
else
  # JSON validity
  if ! python3 -c "import json,sys; json.load(open('$ROUTES_JSON'))" 2>/dev/null; then
    fail "routes.json is CORRUPT (invalid JSON) — possible power-cycle during non-atomic write"
  else
    # Required service routes
    for svc in "${REQUIRED_ROUTES[@]}"; do
      if ! grep -q "\"$svc\"" "$ROUTES_JSON" 2>/dev/null; then
        warn "routes.json: required service '$svc' not registered (service may still be starting)"
      fi
    done
    # Route count sanity
    ROUTE_COUNT=$(python3 -c "import json; d=json.load(open('$ROUTES_JSON')); print(len(d))" 2>/dev/null || echo 0)
    if [[ "$ROUTE_COUNT" -eq 0 ]]; then
      warn "routes.json is valid JSON but contains 0 routes — no services have registered"
    fi
  fi
fi

# ── 4. All .url files reachable ───────────────────────────────────────────────
URL_COUNT=0
URL_FAILURES=0
while IFS= read -r -d '' url_file; do
  svc_name="$(basename "$url_file" .url)"
  [[ "$svc_name" == "management" ]] && continue  # already checked above
  url="$(cat "$url_file" 2>/dev/null || true)"
  URL_COUNT=$((URL_COUNT+1))
  if [[ -z "$url" ]]; then
    warn "$svc_name.url is empty"
    URL_FAILURES=$((URL_FAILURES+1))
    continue
  fi
  if ! grep -qE '^https?://' <<< "$url"; then
    warn "$svc_name.url has invalid URL format: $url"
    URL_FAILURES=$((URL_FAILURES+1))
    continue
  fi
  if ! curl -sf --max-time "$HTTP_TIMEOUT" "${url}/ping" >/dev/null 2>&1; then
    warn "$svc_name service not responding at ${url}/ping (may be starting)"
    URL_FAILURES=$((URL_FAILURES+1))
  fi
done < <(find "$RUNTIME_DIR" -maxdepth 1 -name '*.url' -print0 2>/dev/null)

# ── Output ────────────────────────────────────────────────────────────────────
OVERALL="ok"
EXIT_CODE=0
[[ $WARN -gt 0 ]]     && OVERALL="warn"     && EXIT_CODE=2
[[ $CRITICAL -gt 0 ]] && OVERALL="critical" && EXIT_CODE=1

SUMMARY="gateway ok (routes=${ROUTE_COUNT:-0} url_files=${URL_COUNT} url_failures=${URL_FAILURES})"
[[ ${#FAILURES[@]} -gt 0 ]] && SUMMARY="${FAILURES[0]}"
[[ ${#WARNINGS[@]} -gt 0 && ${#FAILURES[@]} -eq 0 ]] && SUMMARY="${WARNINGS[0]}"

if $JSON_OUTPUT; then
  printf '{"check":"gateway","status":"%s","critical":%d,"warnings":%d,"routes":%d,"url_files":%d,"url_failures":%d,"summary":"%s"}\n' \
    "$OVERALL" "$CRITICAL" "$WARN" "${ROUTE_COUNT:-0}" "$URL_COUNT" "$URL_FAILURES" "${SUMMARY//\"/\'}"
else
  if [[ $EXIT_CODE -eq 0 ]]; then
    echo "  gateway: all checks passed (routes=${ROUTE_COUNT:-0}, url_files=${URL_COUNT})"
  else
    [[ ${#FAILURES[@]} -gt 0 ]] && printf '  CRITICAL: %s\n' "${FAILURES[@]}"
    [[ ${#WARNINGS[@]} -gt 0 ]] && printf '  WARNING:  %s\n' "${WARNINGS[@]}"
  fi
fi

exit "$EXIT_CODE"
