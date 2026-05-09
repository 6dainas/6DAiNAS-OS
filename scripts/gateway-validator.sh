#!/usr/bin/env bash
# gateway-validator.sh — 6DAiNAS-OS Gateway & Routes Health Validator
#
# Checks:
#   1. /var/run/6dainas/management.url exists and is a valid HTTP URL
#   2. /var/run/6dainas/routes.json exists and is valid JSON
#   3. routes.json contains at least the core registered services
#   4. Gateway HTTP /ping responds within timeout
#   5. All .url files in /var/run/6dainas/ have reachable HTTP endpoints
#
# Exit: 0=ok, 1=critical, 2=warning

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
warn() { WARN=$((WARN+1));     WARNINGS+=("$1"); }

# ── 1. management.url ─────────────────────────────────────────────────────────
if [[ ! -f "$MGMT_URL_FILE" ]]; then
  fail "management.url missing at $MGMT_URL_FILE — gateway never started or crashed"
elif ! grep -qE '^https?://' "$MGMT_URL_FILE"; then
  fail "management.url malformed: $(cat "$MGMT_URL_FILE")"
else
  MGMT_URL="$(cat "$MGMT_URL_FILE")"
  # Probe the management server /ping
  if ! curl -sf --max-time "$HTTP_TIMEOUT" "${MGMT_URL}/ping" >/dev/null 2>&1; then
    fail "gateway management server unreachable at ${MGMT_URL}/ping (timeout=${HTTP_TIMEOUT}s)"
  fi
fi

# ── 2. routes.json integrity ──────────────────────────────────────────────────
if [[ ! -f "$ROUTES_JSON" ]]; then
  fail "routes.json missing at $ROUTES_JSON"
elif ! python3 -c "import json,sys; json.load(open('$ROUTES_JSON'))" 2>/dev/null; then
  fail "routes.json is not valid JSON — possible corruption"
else
  # Check required services are registered
  for svc in "${REQUIRED_ROUTES[@]}"; do
    if ! grep -q "\"$svc\"" "$ROUTES_JSON" 2>/dev/null; then
      warn "routes.json: service '$svc' not registered (may not have started yet)"
    fi
  done
fi

# ── 3. All .url files reachable ───────────────────────────────────────────────
while IFS= read -r -d '' url_file; do
  svc_name="$(basename "$url_file" .url)"
  url="$(cat "$url_file" 2>/dev/null || true)"
  if [[ -z "$url" ]]; then
    warn "$svc_name.url is empty"
    continue
  fi
  if ! grep -qE '^https?://' <<< "$url"; then
    warn "$svc_name.url has invalid URL: $url"
    continue
  fi
  if ! curl -sf --max-time "$HTTP_TIMEOUT" "${url}/ping" >/dev/null 2>&1; then
    warn "$svc_name is not responding at ${url}/ping"
  fi
done < <(find "$RUNTIME_DIR" -maxdepth 1 -name '*.url' -print0 2>/dev/null)

# ── Output ────────────────────────────────────────────────────────────────────
OVERALL="ok"
EXIT_CODE=0
[[ $WARN -gt 0 ]]     && OVERALL="warn"     && EXIT_CODE=2
[[ $CRITICAL -gt 0 ]] && OVERALL="critical" && EXIT_CODE=1

SUMMARY="gateway ok"
[[ $EXIT_CODE -ne 0 ]] && SUMMARY="${FAILURES[*]:-}${WARNINGS[*]:-}"

if $JSON_OUTPUT; then
  printf '{"check":"gateway","status":"%s","critical":%d,"warnings":%d,"summary":"%s"}\n' \
    "$OVERALL" "$CRITICAL" "$WARN" "${SUMMARY//\"/\'}"
else
  if [[ $EXIT_CODE -eq 0 ]]; then
    echo "✔ Gateway: all checks passed"
  else
    [[ ${#FAILURES[@]} -gt 0 ]] && printf '✗ CRITICAL: %s\n' "${FAILURES[@]}"
    [[ ${#WARNINGS[@]} -gt 0 ]] && printf '⚠ WARNING:  %s\n' "${WARNINGS[@]}"
  fi
fi

exit "$EXIT_CODE"
