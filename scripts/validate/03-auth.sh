#!/usr/bin/env bash
# scripts/validate/03-auth.sh — Auth / JWT / user-service validator
#
# Checks:
#   1. 6dainas-user-service.service is active
#   2. user-service.url exists and responds
#   3. /v1/users/status endpoint returns HTTP 200
#   4. A request to a protected endpoint returns 401 (gateway JWT validation working)
#   5. SQLite user.db exists and has valid header
#   6. Public key file exists at /run/6dainas/publicKey (required for JWT verification)
#
# Exit: 0=ok  1=critical  2=warning

set -euo pipefail

readonly RUNTIME_DIR="/var/run/6dainas"
readonly DATA_DIR="/var/lib/6dainas"
readonly USER_URL_FILE="$RUNTIME_DIR/user-service.url"
readonly PUBKEY_FILE="$RUNTIME_DIR/publicKey"
readonly USER_DB="$DATA_DIR/db/user.db"
readonly HTTP_TIMEOUT=5

JSON_OUTPUT=false
[[ "${1:-}" == "--json" ]] && JSON_OUTPUT=true

CRITICAL=0
WARN=0
declare -a FAILURES=()
declare -a WARNINGS=()

fail() { CRITICAL=$((CRITICAL+1)); FAILURES+=("$1"); }
warn() { WARN=$((WARN+1)); WARNINGS+=("$1"); }

# ── 1. Service unit ───────────────────────────────────────────────────────────
if command -v systemctl >/dev/null 2>&1; then
  if ! systemctl is-active --quiet 6dainas-user-service 2>/dev/null; then
    fail "6dainas-user-service.service is not active"
  fi
  SUB_STATE="$(systemctl show -p SubState --value 6dainas-user-service 2>/dev/null || echo unknown)"
  if [[ "$SUB_STATE" == "start-limit-hit" ]]; then
    fail "user-service hit systemd StartLimitBurst — permanently stopped"
  fi
fi

# ── 2. user-service.url ───────────────────────────────────────────────────────
if [[ ! -f "$USER_URL_FILE" ]]; then
  fail "user-service.url MISSING at $USER_URL_FILE"
elif [[ ! -s "$USER_URL_FILE" ]]; then
  fail "user-service.url is EMPTY"
else
  USER_URL="$(cat "$USER_URL_FILE")"
  if ! grep -qE '^https?://' <<< "$USER_URL"; then
    fail "user-service.url MALFORMED: $USER_URL"
  else
    # ── 3. /v1/users/status ──────────────────────────────────────────────────
    STATUS_CODE="$(curl -so /dev/null -w '%{http_code}' --max-time "$HTTP_TIMEOUT" \
      "${USER_URL}/v1/users/status" 2>/dev/null || echo '000')"
    if [[ "$STATUS_CODE" != "200" ]]; then
      fail "user-service /v1/users/status returned HTTP $STATUS_CODE (expected 200)"
    fi

    # ── 4. JWT validation via gateway (protected endpoint → 401) ─────────────
    MGMT_URL_FILE="$RUNTIME_DIR/management.url"
    if [[ -f "$MGMT_URL_FILE" ]]; then
      GW_URL="$(cat "$MGMT_URL_FILE" | sed 's|/[0-9]*$||')"
      # Extract host from management URL (management is on internal port, gateway on 80)
      GW_HOST="$(echo "$GW_URL" | sed 's|https\?://||' | cut -d: -f1)"
      PROTECTED_CODE="$(curl -so /dev/null -w '%{http_code}' --max-time "$HTTP_TIMEOUT" \
        "http://${GW_HOST}/v2/app_management/app" 2>/dev/null || echo '000')"
      if [[ "$PROTECTED_CODE" == "401" || "$PROTECTED_CODE" == "403" ]]; then
        : # ok — gateway JWT validation working
      elif [[ "$PROTECTED_CODE" == "000" ]]; then
        warn "Cannot reach gateway to verify JWT validation (timeout)"
      else
        warn "Protected endpoint returned HTTP $PROTECTED_CODE instead of 401/403 — JWT validation may be misconfigured"
      fi
    fi
  fi
fi

# ── 5. Public key file ─────────────────────────────────────────────────────────
if [[ ! -f "$PUBKEY_FILE" ]]; then
  fail "JWT public key MISSING at $PUBKEY_FILE — gateway cannot verify tokens"
elif [[ ! -s "$PUBKEY_FILE" ]]; then
  fail "JWT public key is EMPTY at $PUBKEY_FILE"
fi

# ── 6. user.db integrity ──────────────────────────────────────────────────────
if [[ ! -f "$USER_DB" ]]; then
  fail "user.db NOT FOUND at $USER_DB — user-service has never initialized or DB was deleted"
elif [[ ! -s "$USER_DB" ]]; then
  fail "user.db is EMPTY — possible corruption or truncation"
else
  MAGIC="$(head -c 16 "$USER_DB" 2>/dev/null | tr -dc '[:print:]' | head -c 15)"
  if [[ "$MAGIC" != "SQLite format 3" ]]; then
    fail "user.db has invalid SQLite header — database is corrupt"
  elif command -v sqlite3 >/dev/null 2>&1; then
    INTEGRITY="$(timeout 15 sqlite3 "$USER_DB" "PRAGMA integrity_check;" 2>&1 | head -1 || echo error)"
    if [[ "$INTEGRITY" != "ok" ]]; then
      fail "user.db integrity_check failed: $INTEGRITY"
    fi
  fi
fi

# ── Output ────────────────────────────────────────────────────────────────────
OVERALL="ok"
EXIT_CODE=0
[[ $WARN -gt 0 ]]     && OVERALL="warn"     && EXIT_CODE=2
[[ $CRITICAL -gt 0 ]] && OVERALL="critical" && EXIT_CODE=1

SUMMARY="auth ok"
[[ ${#FAILURES[@]} -gt 0 ]] && SUMMARY="${FAILURES[0]}"
[[ ${#WARNINGS[@]} -gt 0 && ${#FAILURES[@]} -eq 0 ]] && SUMMARY="${WARNINGS[0]}"

if $JSON_OUTPUT; then
  printf '{"check":"auth","status":"%s","critical":%d,"warnings":%d,"summary":"%s"}\n' \
    "$OVERALL" "$CRITICAL" "$WARN" "${SUMMARY//\"/\'}"
else
  if [[ $EXIT_CODE -eq 0 ]]; then
    echo "  auth: all checks passed"
  else
    [[ ${#FAILURES[@]} -gt 0 ]] && printf '  CRITICAL: %s\n' "${FAILURES[@]}"
    [[ ${#WARNINGS[@]} -gt 0 ]] && printf '  WARNING:  %s\n' "${WARNINGS[@]}"
  fi
fi

exit "$EXIT_CODE"
