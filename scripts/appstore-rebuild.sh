#!/usr/bin/env bash
# scripts/appstore-rebuild.sh — Force-rebuild the 6DAiNAS-OS appstore catalog from scratch
#
# Steps:
#   1.  Validate all required tools are present (curl, unzip, python3, jq)
#   2.  Read configured appstore URL(s) from the app-management config
#   3.  Quarantine any existing corrupt/partial store
#   4.  Download ZIP with timeout and size limit
#   5.  Verify ZIP integrity (unzip -t)
#   6.  Extract to a staging directory atomically
#   7.  Validate minimum app count and metadata
#   8.  Atomic swap: staging → live store directory
#   9.  Notify app-management service to reload (SIGHUP or REST API)
#  10.  Report success/failure with statistics
#
# Environment variables:
#   APPSTORE_URL        Override store URL (default: read from config)
#   APPSTORE_BASE       Base directory for appstore data (default: /var/lib/6dainas/appstore)
#   APP_MGMT_API        App-management REST API base (default: http://localhost:8080/v2/app_management)
#   MIN_APPS            Minimum apps after extraction to consider valid (default: 50)
#   DOWNLOAD_TIMEOUT    curl timeout in seconds (default: 300)
#   MAX_ZIP_BYTES       Maximum ZIP size in bytes (default: 268435456 = 256 MiB)
#
# Exit: 0=success  1=failure

set -euo pipefail

APPSTORE_URL="${APPSTORE_URL:-}"
APPSTORE_BASE="${APPSTORE_BASE:-/var/lib/6dainas/appstore}"
APP_MGMT_API="${APP_MGMT_API:-http://localhost:8080/v2/app_management}"
MIN_APPS="${MIN_APPS:-50}"
DOWNLOAD_TIMEOUT="${DOWNLOAD_TIMEOUT:-300}"
MAX_ZIP_BYTES="${MAX_ZIP_BYTES:-268435456}"
DRY_RUN=false
VERBOSE=false
FORCE=false

while [[ $# -gt 0 ]]; do
  case "$1" in
    --url)           shift; APPSTORE_URL="$1" ;;
    --dry-run)       DRY_RUN=true ;;
    --verbose)       VERBOSE=true ;;
    --force)         FORCE=true ;;
    --min-apps)      shift; MIN_APPS="$1" ;;
    *) ;;
  esac
  shift
done

log()  { echo "[$(date '+%H:%M:%S')] $*"; }
log_v(){ $VERBOSE && log "$*" || true; }
die()  { echo "[ERROR] $*" >&2; exit 1; }

# ── 1. Tool checks ─────────────────────────────────────────────────────────────
for tool in curl unzip python3; do
  command -v "$tool" >/dev/null 2>&1 || die "Required tool '$tool' not found"
done

# ── 2. Resolve appstore URL ────────────────────────────────────────────────────
if [[ -z "$APPSTORE_URL" ]]; then
  # Try to read from app-management API
  API_URL=$(curl -sf --max-time 5 "$APP_MGMT_API/appstore" 2>/dev/null | \
    python3 -c "import json,sys; stores=json.load(sys.stdin); \
    print(stores[0].get('url','') if stores else '')" 2>/dev/null || echo "")

  if [[ -z "$API_URL" ]]; then
    # Fall back to the default upstream appstore URL
    APPSTORE_URL="https://casaos.oss-cn-shanghai.aliyuncs.com/store/appstore-amd64.zip"
    log "No appstore URL found in config — using default: $APPSTORE_URL"
  else
    APPSTORE_URL="$API_URL"
    log_v "Resolved appstore URL from API: $APPSTORE_URL"
  fi
fi

log "Appstore URL: $APPSTORE_URL"
log "Appstore base: $APPSTORE_BASE"
log "Minimum apps: $MIN_APPS"

if $DRY_RUN; then
  log "DRY RUN — no changes will be made"
  log "Would download: $APPSTORE_URL"
  log "Would extract to: $APPSTORE_BASE/default"
  exit 0
fi

# ── Setup directories ──────────────────────────────────────────────────────────
mkdir -p "$APPSTORE_BASE"
STAGE_DIR="$APPSTORE_BASE/.rebuild-staging-$$"
ZIP_FILE="$APPSTORE_BASE/.rebuild-download-$$.zip"

cleanup() {
  rm -f "$ZIP_FILE" 2>/dev/null || true
  rm -rf "$STAGE_DIR" 2>/dev/null || true
}
trap cleanup EXIT

# ── 3. Quarantine existing corrupt store (if present and --force) ──────────────
LIVE_STORE="$APPSTORE_BASE/default"
if [[ -d "$LIVE_STORE" ]] && $FORCE; then
  QUARANTINE="$APPSTORE_BASE/default.quarantine-$(date +%Y%m%d%H%M%S)"
  log "Quarantining existing store: $QUARANTINE"
  mv "$LIVE_STORE" "$QUARANTINE"
fi

# If live store exists and not forcing, we'll do atomic swap (non-destructive)
HAS_EXISTING=$([[ -d "$LIVE_STORE" ]] && echo true || echo false)

# ── 4. Download ZIP ────────────────────────────────────────────────────────────
log "Downloading appstore ZIP (timeout: ${DOWNLOAD_TIMEOUT}s, max: $((MAX_ZIP_BYTES/1024/1024)) MiB)..."

CURL_ARGS=(
  --silent
  --show-error
  --fail
  --location
  --max-time "$DOWNLOAD_TIMEOUT"
  --max-filesize "$MAX_ZIP_BYTES"
  --output "$ZIP_FILE"
  --write-out "%{http_code} %{size_download} %{speed_download}"
)

HTTP_INFO=$(curl "${CURL_ARGS[@]}" "$APPSTORE_URL" 2>&1) || {
  rc=$?
  log "Download failed (curl exit $rc): $HTTP_INFO"
  if [[ $rc -eq 63 ]]; then
    die "ZIP exceeded size limit of $((MAX_ZIP_BYTES/1024/1024)) MiB — possible corrupt/unexpected file"
  fi
  die "Download failed: $HTTP_INFO"
}

HTTP_CODE=$(echo "$HTTP_INFO" | awk '{print $1}')
SIZE_BYTES=$(echo "$HTTP_INFO" | awk '{print $2}')
SPEED=$(echo "$HTTP_INFO" | awk '{print $3}')

if [[ "$HTTP_CODE" != "200" ]]; then
  die "HTTP $HTTP_CODE downloading appstore ZIP"
fi

log "Downloaded $((SIZE_BYTES/1024)) KiB at $((${SPEED%.*}/1024)) KiB/s"

# Verify file size
if [[ "$SIZE_BYTES" -lt 10240 ]]; then
  die "ZIP file is only ${SIZE_BYTES} bytes — likely empty or error response"
fi

# ── 5. ZIP integrity check ─────────────────────────────────────────────────────
log "Verifying ZIP integrity..."
if ! unzip -t "$ZIP_FILE" >/dev/null 2>&1; then
  die "ZIP integrity check failed — file is corrupt"
fi
log_v "ZIP integrity OK"

# Check ZIP has an Apps/ directory
ZIP_HAS_APPS=$(unzip -l "$ZIP_FILE" 2>/dev/null | grep -c 'Apps/' || echo 0)
if [[ "$ZIP_HAS_APPS" -eq 0 ]]; then
  die "ZIP does not contain an Apps/ directory — wrong file downloaded"
fi

# ── 6. Extract to staging directory ───────────────────────────────────────────
log "Extracting to staging directory..."
mkdir -p "$STAGE_DIR"

unzip -q "$ZIP_FILE" -d "$STAGE_DIR" 2>&1 || die "ZIP extraction failed"

# Determine extraction root (some ZIPs have a top-level subdirectory)
EXTRACT_ROOT="$STAGE_DIR"
TOP_DIRS=$(find "$STAGE_DIR" -maxdepth 1 -mindepth 1 -type d 2>/dev/null | wc -l)
if [[ "$TOP_DIRS" -eq 1 ]]; then
  EXTRACT_ROOT=$(find "$STAGE_DIR" -maxdepth 1 -mindepth 1 -type d | head -1)
  log_v "Single top-level directory found: $EXTRACT_ROOT"
fi

# Verify Apps/ directory exists in extracted content
if [[ ! -d "$EXTRACT_ROOT/Apps" ]]; then
  die "Extracted ZIP has no Apps/ directory under $EXTRACT_ROOT"
fi

APP_COUNT=$(find "$EXTRACT_ROOT/Apps" -maxdepth 2 -name "docker-compose.yml" 2>/dev/null | wc -l)
log "Found $APP_COUNT app compose files in extracted store"

# ── 7. Validate minimum app count ─────────────────────────────────────────────
if [[ "$APP_COUNT" -lt "$MIN_APPS" ]]; then
  die "Only $APP_COUNT apps found (minimum $MIN_APPS) — possible partial/wrong ZIP, aborting"
fi

# Quick metadata validation (check first 10 apps have valid YAML)
VALID_COUNT=0
INVALID_COUNT=0
while IFS= read -r compose; do
  result=$(python3 -c "
import yaml, sys
try:
    doc = yaml.safe_load(open(sys.argv[1]))
    if not isinstance(doc, dict):
        print('INVALID')
    elif not doc.get('name') and not doc.get('x-casaos') and not doc.get('x-6dainas'):
        print('MISSING_META')
    else:
        print('OK')
except Exception as e:
    print('ERROR')
" "$compose" 2>/dev/null || echo "ERROR")
  if [[ "$result" == "OK" ]]; then
    VALID_COUNT=$((VALID_COUNT+1))
  else
    INVALID_COUNT=$((INVALID_COUNT+1))
  fi
done < <(find "$EXTRACT_ROOT/Apps" -maxdepth 2 -name "docker-compose.yml" 2>/dev/null | head -10)

if [[ "$INVALID_COUNT" -gt 5 ]]; then
  die "$INVALID_COUNT / 10 sampled compose files are invalid — ZIP may be corrupt or wrong format"
fi
log_v "Metadata sample: $VALID_COUNT/10 valid, $INVALID_COUNT invalid"

# ── 8. Atomic swap: staging → live ────────────────────────────────────────────
log "Swapping staging store to live..."

BACKUP_DIR=""
if $HAS_EXISTING && [[ -d "$LIVE_STORE" ]]; then
  BACKUP_DIR="$APPSTORE_BASE/default.backup-$(date +%Y%m%d%H%M%S)"
  mv "$LIVE_STORE" "$BACKUP_DIR"
  log_v "Backed up existing store to: $BACKUP_DIR"
fi

# Move staging to live
mv "$EXTRACT_ROOT" "$LIVE_STORE"

# Cleanup ZIP now that we're done (trap will also clean staging dir)
rm -f "$ZIP_FILE"

log "Appstore rebuilt successfully: $APP_COUNT apps in $LIVE_STORE"

# Remove old backup if swap succeeded (keep only if requested)
if [[ -n "$BACKUP_DIR" ]] && ! $VERBOSE; then
  rm -rf "$BACKUP_DIR" 2>/dev/null || true
fi

# ── 9. Notify app-management to reload ────────────────────────────────────────
log "Notifying app-management service to reload appstore..."

# Try REST API first
RELOAD_OK=false
if curl -sf --max-time 10 -X PUT "$APP_MGMT_API/appstore" >/dev/null 2>&1; then
  log "app-management notified via REST API"
  RELOAD_OK=true
fi

# Fall back: SIGHUP to app-management process
if ! $RELOAD_OK; then
  AM_PID=$(pgrep -x app-management 2>/dev/null | head -1 || true)
  if [[ -n "$AM_PID" ]]; then
    kill -HUP "$AM_PID" 2>/dev/null && log "Sent SIGHUP to app-management (pid $AM_PID)" || true
    RELOAD_OK=true
  fi
fi

if ! $RELOAD_OK; then
  log "Warning: Could not notify app-management (service may not be running)"
fi

# ── 10. Final report ───────────────────────────────────────────────────────────
log ""
log "=== Appstore rebuild complete ==="
log "  Apps:     $APP_COUNT"
log "  Location: $LIVE_STORE"
log "  Size:     $((SIZE_BYTES/1024)) KiB downloaded"
log "  Status:   SUCCESS"

exit 0
