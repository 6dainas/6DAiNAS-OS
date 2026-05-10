#!/usr/bin/env bash
# scripts/appstore-validator.sh — Deep appstore integrity validator
#
# Checks:
#   1. Appstore directory and workdir layout
#   2. Each app has a valid docker-compose.yml
#   3. Every compose file has a top-level name: field
#   4. Every compose file has x-casaos OR x-6dainas extension block
#   5. x-casaos extension has required fields: main, title, icon
#   6. icon URL is reachable (sample check, first 5 apps)
#   7. stale .tmp / .quarantine directories detected
#   8. category-list.json and recommend-list.json are valid JSON
#   9. No duplicate app names across all compose files
#  10. No compose file has a Windows-style CRLF line ending (causes slug corruption)
#
# Exit: 0=ok  1=critical  2=warning

set -euo pipefail

readonly APPSTORE_BASE="${APPSTORE_BASE:-/var/lib/6dainas/appstore}"
readonly MIN_APPS="${MIN_APPS:-50}"
readonly ICON_CHECK_LIMIT=5
readonly TIMEOUT=5

JSON=false
[[ "${1:-}" == "--json" ]] && JSON=true

CRIT=0; WARN=0
declare -a FAILS=() WARNS=()
fail() { CRIT=$((CRIT+1)); FAILS+=("$1"); }
warn() { WARN=$((WARN+1)); WARNS+=("$1"); }

TOTAL_APPS=0
APPS_OK=0
APPS_MISSING_NAME=0
APPS_MISSING_EXT=0
APPS_MISSING_FIELDS=0
CRLF_APPS=0
declare -A SEEN_NAMES=()

# ── Locate store root ─────────────────────────────────────────────────────────
STORE_ROOT=""
if [[ -d "$APPSTORE_BASE/default/Apps" ]]; then
  STORE_ROOT="$APPSTORE_BASE/default"
elif [[ -d "$APPSTORE_BASE/Apps" ]]; then
  STORE_ROOT="$APPSTORE_BASE"
else
  # Search for any Apps/ directory under the base
  CANDIDATE=$(find "$APPSTORE_BASE" -maxdepth 4 -type d -name "Apps" 2>/dev/null | head -1)
  if [[ -n "$CANDIDATE" ]]; then
    STORE_ROOT=$(dirname "$CANDIDATE")
  fi
fi

if [[ -z "$STORE_ROOT" ]]; then
  fail "No appstore found under $APPSTORE_BASE (Apps/ directory absent)"
  # Cannot proceed further
  if $JSON; then
    printf '{"check":"appstore-validator","status":"critical","critical":%d,"warnings":%d,"apps_total":0,"summary":"%s"}\n' \
      "$CRIT" "$WARN" "${FAILS[0]:-unknown}"
  else
    printf 'CRITICAL: %s\n' "${FAILS[@]}"
  fi
  exit 1
fi

APPS_DIR="$STORE_ROOT/Apps"

# ── 7. Stale temp/quarantine directories ─────────────────────────────────────
for pat in "*.tmp" "*.quarantine" "*.backup"; do
  COUNT=$(find "$APPSTORE_BASE" -maxdepth 3 -type d -name "$pat" 2>/dev/null | wc -l)
  if [[ "$COUNT" -gt 0 ]]; then
    warn "$COUNT stale '$pat' director(ies) under $APPSTORE_BASE — leftover from interrupted sync"
  fi
done

# ── 8. JSON metadata files ────────────────────────────────────────────────────
for f in category-list.json recommend-list.json; do
  path="$STORE_ROOT/$f"
  if [[ ! -f "$path" ]]; then
    warn "$f missing from store root $STORE_ROOT"
  elif ! python3 -c "import json,sys; json.load(open('$path'))" 2>/dev/null; then
    fail "$f is not valid JSON: $path"
  fi
done

# ── Per-app validation ────────────────────────────────────────────────────────
ICON_CHECKED=0

while IFS= read -r -d '' compose; do
  app_dir=$(dirname "$compose")
  app_slug=$(basename "$app_dir")
  TOTAL_APPS=$((TOTAL_APPS+1))

  # 2. Compose file exists (implied by find, but check it is non-empty)
  if [[ ! -s "$compose" ]]; then
    fail "Empty docker-compose.yml: $compose"
    continue
  fi

  # 10. CRLF line ending check
  if file "$compose" 2>/dev/null | grep -q CRLF; then
    CRLF_APPS=$((CRLF_APPS+1))
    warn "CRLF line endings in $compose — will corrupt slug on Windows-built appstores"
  fi

  # Python-based YAML validation (faster than spawning yaml.v3 per file)
  result=$(python3 -c "
import sys, yaml
try:
    with open('$compose', 'rb') as f:
        raw = f.read().replace(b'\r\n', b'\n').replace(b'\r', b'\n')
    doc = yaml.safe_load(raw)
    if not isinstance(doc, dict):
        print('INVALID_YAML')
        sys.exit(0)

    name = (doc.get('name') or '').strip()
    ext = doc.get('x-casaos') or doc.get('x-6dainas') or {}

    errors = []
    if not name:
        errors.append('missing_name')
    if not ext:
        errors.append('missing_extension')
    elif isinstance(ext, dict):
        if not ext.get('main'):
            errors.append('missing_main')
        title = ext.get('title') or {}
        if not isinstance(title, dict) or not any(title.values()):
            errors.append('missing_title')
        if not (ext.get('icon') or '').strip():
            errors.append('missing_icon')

    print(','.join(errors) if errors else 'OK')
except Exception as e:
    print('PARSE_ERROR:' + str(e))
" 2>/dev/null || echo "PYTHON_ERROR")

  case "$result" in
    OK)
      APPS_OK=$((APPS_OK+1))
      ;;
    INVALID_YAML)
      fail "Invalid YAML (not a mapping): $compose"
      continue
      ;;
    PYTHON_ERROR|*PARSE_ERROR*)
      fail "YAML parse error in $compose: $result"
      continue
      ;;
    *)
      # Collect specific field errors
      if echo "$result" | grep -q missing_name; then
        APPS_MISSING_NAME=$((APPS_MISSING_NAME+1))
        warn "Missing top-level name: field in $compose"
      fi
      if echo "$result" | grep -q missing_extension; then
        APPS_MISSING_EXT=$((APPS_MISSING_EXT+1))
        warn "Missing x-casaos/x-6dainas extension in $compose"
      fi
      if echo "$result" | grep -qE "missing_main|missing_title|missing_icon"; then
        APPS_MISSING_FIELDS=$((APPS_MISSING_FIELDS+1))
        warn "x-casaos fields missing in $compose: $result"
      fi
      ;;
  esac

  # 9. Duplicate app name detection
  app_name=$(python3 -c "
import yaml
doc=yaml.safe_load(open('$compose'))
print((doc.get('name') or '').strip())
" 2>/dev/null || echo "")
  if [[ -n "$app_name" ]]; then
    if [[ -n "${SEEN_NAMES[$app_name]+x}" ]]; then
      warn "Duplicate app name '$app_name': $compose vs ${SEEN_NAMES[$app_name]}"
    else
      SEEN_NAMES["$app_name"]="$compose"
    fi
  fi

  # 6. Icon URL reachability (sample first N apps)
  if [[ "$ICON_CHECKED" -lt "$ICON_CHECK_LIMIT" ]]; then
    icon_url=$(python3 -c "
import yaml
doc=yaml.safe_load(open('$compose'))
ext=doc.get('x-casaos') or doc.get('x-6dainas') or {}
print((ext.get('icon') or '').strip())
" 2>/dev/null || echo "")
    if [[ -n "$icon_url" ]] && [[ "$icon_url" == http* ]]; then
      code=$(curl -sf -o /dev/null -w '%{http_code}' --max-time "$TIMEOUT" "$icon_url" 2>/dev/null || echo "000")
      if [[ "$code" != "200" ]]; then
        warn "Icon URL unreachable (HTTP $code): $icon_url — $compose"
      fi
    fi
    ICON_CHECKED=$((ICON_CHECKED+1))
  fi

done < <(find "$APPS_DIR" -maxdepth 2 -name "docker-compose.yml" -print0 2>/dev/null)

# ── 1. Minimum app count ──────────────────────────────────────────────────────
if [[ "$TOTAL_APPS" -lt "$MIN_APPS" ]]; then
  fail "Only $TOTAL_APPS apps found (minimum $MIN_APPS) — partial extraction or empty store"
fi

# ── Output ────────────────────────────────────────────────────────────────────
STATUS="ok"; EXIT=0
[[ $WARN  -gt 0 ]] && STATUS="warn"    && EXIT=2
[[ $CRIT  -gt 0 ]] && STATUS="critical" && EXIT=1

SUMMARY="appstore ok: $TOTAL_APPS apps, $APPS_OK valid"
[[ ${#FAILS[@]} -gt 0 ]] && SUMMARY="${FAILS[0]}"

if $JSON; then
  printf '{"check":"appstore-validator","status":"%s","critical":%d,"warnings":%d,"apps_total":%d,"apps_ok":%d,"apps_missing_name":%d,"apps_missing_ext":%d,"apps_missing_fields":%d,"crlf_apps":%d,"summary":"%s"}\n' \
    "$STATUS" "$CRIT" "$WARN" "$TOTAL_APPS" "$APPS_OK" \
    "$APPS_MISSING_NAME" "$APPS_MISSING_EXT" "$APPS_MISSING_FIELDS" "$CRLF_APPS" \
    "${SUMMARY//\"/\'}"
else
  if [[ $EXIT -eq 0 ]]; then
    echo "appstore-validator: OK — $TOTAL_APPS apps, $APPS_OK valid"
  else
    [[ ${#FAILS[@]} -gt 0 ]] && printf 'CRITICAL: %s\n' "${FAILS[@]}"
    [[ ${#WARNS[@]} -gt 0 ]] && printf 'WARNING:  %s\n' "${WARNS[@]}"
  fi
fi

exit "$EXIT"
