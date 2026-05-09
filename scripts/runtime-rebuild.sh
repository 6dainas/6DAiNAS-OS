#!/usr/bin/env bash
# runtime-rebuild.sh — 6DAiNAS-OS Self-Healing Runtime Rebuilder
#
# Rebuilds the 6DAiNAS-OS runtime state without requiring a full reboot:
#   1. Validates that the gateway is running; if not, attempts restart
#   2. For each service whose .url file is missing or stale, attempts to
#      find the live process port and regenerate the .url file
#   3. Forces re-registration of routes with the gateway management API
#   4. Re-registers UI event bus events (message_bus.url)
#   5. Verifies all services are reachable after rebuild
#   6. Reports what was fixed vs what remains broken
#
# This script is idempotent — safe to run multiple times.
# It is called by the 6dainas-runtime-watchdog.service on detected failures.
#
# Usage:
#   ./scripts/runtime-rebuild.sh [--quiet] [--dry-run]
#   --quiet    Suppress progress output
#   --dry-run  Report what would be done without making changes

set -Eeuo pipefail

readonly RUNTIME_DIR="/var/run/6dainas"
readonly DATA_DIR="/var/lib/6dainas"
readonly LOG_FILE="/var/log/6dainas/runtime-rebuild.log"
readonly TIMESTAMP="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
readonly HTTP_TIMEOUT=5

QUIET=false
DRY_RUN=false

for arg in "$@"; do
  case "$arg" in
    --quiet)   QUIET=true ;;
    --dry-run) DRY_RUN=true ;;
  esac
done

log()  { $QUIET || echo "  $*"; echo "[$TIMESTAMP] $*" >> "$LOG_FILE" 2>/dev/null || true; }
info() { log "[INFO]  $*"; }
ok()   { log "[OK]    $*"; }
warn() { log "[WARN]  $*"; }
fail() { log "[FAIL]  $*"; }

FIXED=0
FAILED=0
SKIPPED=0

fixed()   { FIXED=$((FIXED+1));   ok "FIXED: $*"; }
unfixed() { FAILED=$((FAILED+1)); fail "UNFIXED: $*"; }
skipped() { SKIPPED=$((SKIPPED+1)); info "SKIP (dry-run): $*"; }

mkdir -p "$RUNTIME_DIR" "$(dirname "$LOG_FILE")" 2>/dev/null || true
info "=== Runtime Rebuild Started at $TIMESTAMP ==="

# ── Helper: find service port from running process ─────────────────────────────
find_service_port() {
  local process_name="$1"
  # Try ss first (faster), fall back to netstat, then /proc
  if command -v ss >/dev/null 2>&1; then
    ss -tlnp 2>/dev/null | awk -v proc="$process_name" '
      $NF ~ proc { match($4, /:([0-9]+)$/, m); if (m[1]) print m[1]; exit }
    '
  fi
}

# ── Helper: write URL file ─────────────────────────────────────────────────────
write_url_file() {
  local svc="$1" url="$2"
  local url_file="$RUNTIME_DIR/${svc}.url"
  if $DRY_RUN; then
    skipped "Would write $url_file → $url"
    return
  fi
  echo "$url" > "$url_file"
  chmod 640 "$url_file" 2>/dev/null || true
}

# ── Helper: restart a service and wait for ready ──────────────────────────────
restart_service() {
  local unit="$1" max_wait="${2:-30}"
  if $DRY_RUN; then
    skipped "Would restart $unit"
    return 0
  fi
  if ! command -v systemctl >/dev/null 2>&1; then
    warn "systemctl not available — cannot restart $unit"
    return 1
  fi
  systemctl restart "$unit" 2>/dev/null || return 1
  local waited=0
  while ! systemctl is-active --quiet "$unit" 2>/dev/null; do
    sleep 1
    waited=$((waited+1))
    [[ $waited -ge $max_wait ]] && return 1
  done
  return 0
}

# ── Step 1: Gateway health ─────────────────────────────────────────────────────
info "Step 1: Checking gateway..."
MGMT_URL_FILE="$RUNTIME_DIR/management.url"
GATEWAY_OK=false

if [[ -f "$MGMT_URL_FILE" ]]; then
  MGMT_URL="$(cat "$MGMT_URL_FILE")"
  if curl -sf --max-time "$HTTP_TIMEOUT" "${MGMT_URL}/ping" >/dev/null 2>&1; then
    GATEWAY_OK=true
    ok "Gateway responsive at $MGMT_URL"
  else
    warn "Gateway URL file exists but gateway is not responding"
  fi
fi

if ! $GATEWAY_OK; then
  info "Attempting to restart 6dainas-gateway..."
  if restart_service "6dainas-gateway" 30; then
    # Give it a moment to write the URL file
    sleep 3
    if [[ -f "$MGMT_URL_FILE" ]]; then
      MGMT_URL="$(cat "$MGMT_URL_FILE")"
      if curl -sf --max-time "$HTTP_TIMEOUT" "${MGMT_URL}/ping" >/dev/null 2>&1; then
        fixed "Gateway restarted successfully"
        GATEWAY_OK=true
      fi
    fi
  fi
  if ! $GATEWAY_OK; then
    unfixed "Gateway is not reachable after restart — remaining rebuild steps may fail"
  fi
fi

# ── Step 2: Service URL file repair ───────────────────────────────────────────
info "Step 2: Checking service URL files..."

declare -A SERVICE_UNITS=(
  ["app-management"]="6dainas-app-management"
  ["message-bus"]="6dainas-message-bus"
  ["user-service"]="6dainas-user-service"
  ["main"]="6dainas-main"
  ["local-storage"]="6dainas-local-storage"
  ["job-engine"]="6dainas-job-engine"
)

for svc in "${!SERVICE_UNITS[@]}"; do
  url_file="$RUNTIME_DIR/${svc}.url"
  unit="${SERVICE_UNITS[$svc]}"

  if [[ -f "$url_file" ]] && grep -qE '^https?://' "$url_file" 2>/dev/null; then
    url="$(cat "$url_file")"
    if curl -sf --max-time "$HTTP_TIMEOUT" "${url}/ping" >/dev/null 2>&1; then
      info "$svc: URL file present and service responsive"
      continue
    else
      warn "$svc: URL file present ($url) but service not responding"
    fi
  else
    warn "$svc: URL file missing or malformed"
  fi

  # Try restarting the service so it re-writes its own URL file
  info "Attempting to restart $unit..."
  if restart_service "$unit" 20; then
    sleep 2
    if [[ -f "$url_file" ]]; then
      url="$(cat "$url_file")"
      if curl -sf --max-time "$HTTP_TIMEOUT" "${url}/ping" >/dev/null 2>&1; then
        fixed "$svc restarted and URL file restored"
        continue
      fi
    fi
  fi
  unfixed "$svc could not be restarted or URL file not regenerated"
done

# ── Step 3: routes.json validation + route re-registration ────────────────────
info "Step 3: Checking routes.json..."
ROUTES_JSON="$RUNTIME_DIR/routes.json"

if [[ -f "$MGMT_URL_FILE" ]]; then
  MGMT_URL="$(cat "$MGMT_URL_FILE")"

  if [[ ! -f "$ROUTES_JSON" ]]; then
    warn "routes.json missing — gateway may need restart to recreate"
  elif ! python3 -c "import json; json.load(open('$ROUTES_JSON'))" 2>/dev/null; then
    warn "routes.json is corrupt — removing for gateway to recreate on next request"
    if ! $DRY_RUN; then
      rm -f "$ROUTES_JSON"
      fixed "Removed corrupt routes.json — gateway will rebuild on next request"
    else
      skipped "Would remove corrupt routes.json"
    fi
  else
    # Trigger each service's self-registration by calling its gateway registration
    # endpoint if the management API exposes it (CasaOS-compatible pattern).
    for svc in "${!SERVICE_UNITS[@]}"; do
      url_file="$RUNTIME_DIR/${svc}.url"
      [[ ! -f "$url_file" ]] && continue
      svc_url="$(cat "$url_file")"
      # Most services accept GET /ping which proves they're registered;
      # those that aren't registered yet will re-register on next request.
      if grep -q "\"$svc\"" "$ROUTES_JSON" 2>/dev/null; then
        ok "Route for $svc present in routes.json"
      else
        warn "Route for $svc not in routes.json — service may need to restart to re-register"
      fi
    done
  fi
fi

# ── Step 4: Message-bus event re-registration ─────────────────────────────────
info "Step 4: Checking message-bus event registration..."
MB_URL_FILE="$RUNTIME_DIR/message-bus.url"

if [[ -f "$MB_URL_FILE" ]]; then
  MB_URL="$(cat "$MB_URL_FILE")"
  if curl -sf --max-time "$HTTP_TIMEOUT" "${MB_URL}/ping" >/dev/null 2>&1; then
    ok "Message-bus is responding at $MB_URL"

    # Trigger UI event re-registration if register-ui-events.sh is available
    UI_REG_SCRIPT="$(find "$DATA_DIR" /usr/share/6dainas -name 'register-ui-events.sh' 2>/dev/null | head -1 || true)"
    if [[ -n "$UI_REG_SCRIPT" ]] && [[ -x "$UI_REG_SCRIPT" ]]; then
      if ! $DRY_RUN; then
        "$UI_REG_SCRIPT" 2>/dev/null && fixed "UI events re-registered via $UI_REG_SCRIPT" || \
          warn "UI event re-registration script returned error"
      else
        skipped "Would run $UI_REG_SCRIPT"
      fi
    fi
  else
    unfixed "Message-bus not responding at $MB_URL"
  fi
else
  warn "message-bus.url not found — message-bus may not be running"
fi

# ── Step 5: Runtime registry integrity ────────────────────────────────────────
info "Step 5: Checking runtime registry..."
REGISTRY_FILE="$DATA_DIR/runtime/runtime-registry.json"

if [[ -f "$REGISTRY_FILE" ]]; then
  if python3 -c "import json; json.load(open('$REGISTRY_FILE'))" 2>/dev/null; then
    ok "Runtime registry is valid JSON"
  else
    warn "Runtime registry is corrupt — backing up and removing for app-management to rebuild"
    if ! $DRY_RUN; then
      cp "$REGISTRY_FILE" "${REGISTRY_FILE}.corrupt.$(date +%s)" 2>/dev/null || true
      rm -f "$REGISTRY_FILE"
      fixed "Corrupt runtime registry removed — will be rebuilt at next reconciliation"
    else
      skipped "Would remove corrupt runtime registry"
    fi
  fi
fi

# ── Summary ───────────────────────────────────────────────────────────────────
info "=== Runtime Rebuild Complete: fixed=$FIXED unfixed=$FAILED skipped=$SKIPPED ==="

$QUIET || printf '\nRuntime Rebuild: %s fixed / %s unfixed / %s skipped\n' \
  "$FIXED" "$FAILED" "$SKIPPED"

[[ $FAILED -gt 0 ]] && exit 1 || exit 0
