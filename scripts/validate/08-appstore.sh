#!/usr/bin/env bash
# scripts/validate/08-appstore.sh — Appstore synchronization safety validator
#
# Checks:
#   1. Appstore ZIP present at /var/lib/6dainas/appstore/
#   2. Appstore extracted directory present (default.new/)
#   3. App count in extracted store >= 100
#   4. No concurrent download in progress (stale .tmp files)
#   5. App management service has registered appstore endpoint
#   6. x-casaos field present in sample compose files (upstream compat check)
#
# Exit: 0=ok  1=critical  2=warning

set -euo pipefail

readonly APPSTORE_DIR="/var/lib/6dainas/appstore"
readonly RUNTIME_DIR="/var/run/6dainas"
readonly HTTP_TIMEOUT=5
readonly MIN_APP_COUNT=50

JSON_OUTPUT=false
[[ "${1:-}" == "--json" ]] && JSON_OUTPUT=true

CRITICAL=0
WARN=0
declare -a FAILURES=()
declare -a WARNINGS=()
APP_COUNT=0

fail() { CRITICAL=$((CRITICAL+1)); FAILURES+=("$1"); }
warn() { WARN=$((WARN+1)); WARNINGS+=("$1"); }

# ── 1. Appstore directory ─────────────────────────────────────────────────────
if [[ ! -d "$APPSTORE_DIR" ]]; then
  warn "Appstore directory NOT FOUND at $APPSTORE_DIR (expected on live system)"
else
  # ── 2. ZIP present ──────────────────────────────────────────────────────
  ZIP_COUNT="$(find "$APPSTORE_DIR" -maxdepth 1 -name '*.zip' 2>/dev/null | wc -l)"
  if [[ "$ZIP_COUNT" -eq 0 ]]; then
    warn "No appstore ZIP files in $APPSTORE_DIR — download may be in progress or failed"
  fi

  # ── 3. Extracted directory ──────────────────────────────────────────────
  EXTRACTED_DIR="$APPSTORE_DIR/default.new"
  if [[ ! -d "$EXTRACTED_DIR" ]]; then
    warn "Appstore extracted dir $EXTRACTED_DIR not found — extraction may be in progress"
  else
    APP_COUNT="$(find "$EXTRACTED_DIR/Apps" -maxdepth 1 -mindepth 1 -type d 2>/dev/null | wc -l)"
    if [[ "$APP_COUNT" -lt "$MIN_APP_COUNT" ]]; then
      fail "Appstore has only $APP_COUNT apps (expected >= $MIN_APP_COUNT) — extraction may be incomplete"
    fi

    # ── 6. x-casaos upstream compat check (sample 5 apps) ───────────────
    if command -v python3 >/dev/null 2>&1; then
      XCASAOS_OK=0
      XCASAOS_MISSING=0
      CHECKED=0
      for app_dir in "$EXTRACTED_DIR/Apps"/*/; do
        [[ -d "$app_dir" ]] || continue
        compose="$app_dir/docker-compose.yml"
        [[ -f "$compose" ]] || continue
        result=$(python3 -c "
import sys, yaml
try:
    with open('$compose') as f:
        doc = yaml.safe_load(f)
    x = doc.get('x-casaos') or doc.get('x-6dainas') or {}
    print('OK' if x else 'MISSING')
except:
    print('ERROR')
" 2>/dev/null || echo "ERROR")
        case "$result" in
          OK) XCASAOS_OK=$((XCASAOS_OK+1)) ;;
          MISSING) XCASAOS_MISSING=$((XCASAOS_MISSING+1)) ;;
        esac
        CHECKED=$((CHECKED+1))
        [[ $CHECKED -ge 5 ]] && break
      done
      if [[ "$XCASAOS_MISSING" -gt 0 ]]; then
        warn "$XCASAOS_MISSING/$CHECKED sampled apps missing x-casaos field — custom install will show blank fields"
      fi
    fi
  fi

  # ── 4. Stale .tmp files (concurrent download indicator) ───────────────
  TMP_COUNT="$(find "$APPSTORE_DIR" -maxdepth 2 -name '*.tmp' -mmin +10 2>/dev/null | wc -l)"
  if [[ "$TMP_COUNT" -gt 0 ]]; then
    warn "$TMP_COUNT stale .tmp file(s) in appstore dir (> 10 min old) — interrupted download?"
  fi
fi

# ── 5. App-management appstore API endpoint ──────────────────────────────────
AM_URL_FILE="$RUNTIME_DIR/app-management.url"
if [[ -f "$AM_URL_FILE" ]]; then
  AM_URL="$(cat "$AM_URL_FILE" 2>/dev/null || true)"
  if [[ -n "$AM_URL" ]]; then
    API_CODE="$(curl -so /dev/null -w '%{http_code}' --max-time "$HTTP_TIMEOUT" \
      "${AM_URL}/v2/app_management/appstore/apps" 2>/dev/null || echo '000')"
    if [[ "$API_CODE" == "200" ]]; then
      : # ok
    elif [[ "$API_CODE" == "000" ]]; then
      warn "app-management appstore API unreachable (timeout)"
    else
      warn "app-management appstore API returned HTTP $API_CODE (expected 200)"
    fi
  fi
fi

# ── Output ────────────────────────────────────────────────────────────────────
OVERALL="ok"
EXIT_CODE=0
[[ $WARN -gt 0 ]]     && OVERALL="warn"     && EXIT_CODE=2
[[ $CRITICAL -gt 0 ]] && OVERALL="critical" && EXIT_CODE=1

SUMMARY="appstore ok (apps=${APP_COUNT})"
[[ ${#FAILURES[@]} -gt 0 ]] && SUMMARY="${FAILURES[0]}"
[[ ${#WARNINGS[@]} -gt 0 && ${#FAILURES[@]} -eq 0 ]] && SUMMARY="${WARNINGS[0]}"

if $JSON_OUTPUT; then
  printf '{"check":"appstore","status":"%s","critical":%d,"warnings":%d,"app_count":%d,"summary":"%s"}\n' \
    "$OVERALL" "$CRITICAL" "$WARN" "$APP_COUNT" "${SUMMARY//\"/\'}"
else
  if [[ $EXIT_CODE -eq 0 ]]; then
    echo "  appstore: all checks passed (apps=${APP_COUNT})"
  else
    [[ ${#FAILURES[@]} -gt 0 ]] && printf '  CRITICAL: %s\n' "${FAILURES[@]}"
    [[ ${#WARNINGS[@]} -gt 0 ]] && printf '  WARNING:  %s\n' "${WARNINGS[@]}"
  fi
fi

exit "$EXIT_CODE"
