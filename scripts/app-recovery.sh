#!/usr/bin/env bash
# scripts/app-recovery.sh — Recover stuck/partially-installed/missing apps
#
# Modes:
#   --scan         (default) Detect all recoverable conditions, print report
#   --recover      Attempt automatic recovery for all detected conditions
#   --recover-app  <app-id>  Recover a specific app only
#   --list-failed  List all apps in "failed" state in the registry
#   --list-stuck   List all apps stuck in "installing" state
#   --force-failed <app-id>  Force-mark an installing app as failed
#   --force-reinstall <app-id>  Remove app from registry so it can be re-installed
#
# Recovery actions attempted (in order):
#   1.  Clean stale .install-lock files
#   2.  Remove orphaned temp compose files
#   3.  Remove containers stuck in "created" (orphaned by failed install)
#   4.  Reconstruct minimal compose file from Docker labels if missing
#   5.  Re-register app in runtime registry if absent (marks as "recovered")
#   6.  For "failed" apps: attempt docker compose up -d with existing compose file
#   7.  Prune all stopped containers for a failed app before re-up
#
# Exit: 0=clean  1=recovery_attempted  2=unrecoverable_issues_remain

set -euo pipefail

APPS_PATH="${APPS_PATH:-/var/lib/6dainas/apps}"
REGISTRY_FILE="${REGISTRY_FILE:-/var/lib/6dainas/runtime/runtime-registry.json}"
APP_MGMT_API="${APP_MGMT_API:-http://localhost:8080/v2/app_management}"

MODE="scan"
TARGET_APP=""
JSON=false
VERBOSE=false

while [[ $# -gt 0 ]]; do
  case "$1" in
    --scan)           MODE="scan" ;;
    --recover)        MODE="recover" ;;
    --recover-app)    MODE="recover-app"; shift; TARGET_APP="${1:-}" ;;
    --list-failed)    MODE="list-failed" ;;
    --list-stuck)     MODE="list-stuck" ;;
    --force-failed)   MODE="force-failed"; shift; TARGET_APP="${1:-}" ;;
    --force-reinstall)MODE="force-reinstall"; shift; TARGET_APP="${1:-}" ;;
    --json)           JSON=true ;;
    --verbose)        VERBOSE=true ;;
    *) ;;
  esac
  shift
done

log()  { $VERBOSE && echo "[INFO]  $*" || true; }
info() { echo "[INFO]  $*"; }
ok()   { echo "[OK]    $*"; }
err()  { echo "[ERROR] $*" >&2; }
warn() { echo "[WARN]  $*"; }

DOCKER_OK=false
docker info >/dev/null 2>&1 && DOCKER_OK=true

# ── Registry helpers ──────────────────────────────────────────────────────────
registry_get_state() {
  local app_id="$1"
  [[ -f "$REGISTRY_FILE" ]] || echo ""
  python3 -c "
import json, sys
try:
    reg = json.load(open('$REGISTRY_FILE'))
    print(reg.get('apps', {}).get('$app_id', {}).get('state', ''))
except:
    print('')
" 2>/dev/null || echo ""
}

registry_set_state() {
  local app_id="$1" state="$2" error_msg="${3:-}"
  [[ -f "$REGISTRY_FILE" ]] || return 1
  python3 - "$REGISTRY_FILE" "$app_id" "$state" "$error_msg" <<'PYEOF' 2>/dev/null
import json, sys, os, time
reg_file, app_id, state, error_msg = sys.argv[1], sys.argv[2], sys.argv[3], sys.argv[4]
with open(reg_file, 'r') as f:
    reg = json.load(f)
apps = reg.setdefault('apps', {})
if app_id not in apps:
    apps[app_id] = {}
apps[app_id]['state'] = state
apps[app_id]['updated_at'] = time.strftime('%Y-%m-%dT%H:%M:%SZ', time.gmtime())
if error_msg:
    apps[app_id]['error'] = error_msg
elif 'error' in apps[app_id]:
    del apps[app_id]['error']
tmp = reg_file + '.tmp'
with open(tmp, 'w') as f:
    json.dump(reg, f, indent=2)
os.replace(tmp, reg_file)
print('ok')
PYEOF
}

registry_remove_app() {
  local app_id="$1"
  [[ -f "$REGISTRY_FILE" ]] || return 1
  python3 - "$REGISTRY_FILE" "$app_id" <<'PYEOF' 2>/dev/null
import json, sys, os
reg_file, app_id = sys.argv[1], sys.argv[2]
with open(reg_file, 'r') as f:
    reg = json.load(f)
apps = reg.get('apps', {})
if app_id in apps:
    del apps[app_id]
reg['apps'] = apps
tmp = reg_file + '.tmp'
with open(tmp, 'w') as f:
    json.dump(reg, f, indent=2)
os.replace(tmp, reg_file)
print('removed')
PYEOF
}

registry_list_by_state() {
  local state="$1"
  [[ -f "$REGISTRY_FILE" ]] || return 0
  python3 -c "
import json, sys
try:
    reg = json.load(open('$REGISTRY_FILE'))
    for k, v in reg.get('apps', {}).items():
        if v.get('state') == '$state':
            print(k)
except:
    pass
" 2>/dev/null || true
}

# ── Reconstruct compose from Docker labels ─────────────────────────────────────
reconstruct_compose() {
  local app_id="$1"
  local app_dir="$APPS_PATH/$app_id"
  local compose_path="$app_dir/docker-compose.yml"

  if [[ -f "$compose_path" ]]; then
    log "Compose file already exists for $app_id"
    return 0
  fi

  if ! $DOCKER_OK; then
    warn "Cannot reconstruct compose for $app_id — Docker not available"
    return 1
  fi

  # Get containers for this compose project
  CONTAINERS=$(docker ps -aq --filter "label=com.docker.compose.project=$app_id" 2>/dev/null || true)
  if [[ -z "$CONTAINERS" ]]; then
    warn "No containers found for project '$app_id' — cannot reconstruct"
    return 1
  fi

  # Build minimal compose YAML from container inspect data
  mkdir -p "$app_dir"
  python3 - "$app_id" "$compose_path" <<PYEOF 2>/dev/null
import subprocess, json, sys, os

app_id = sys.argv[1]
out_path = sys.argv[2]

# Get container IDs for this project
result = subprocess.run(
    ['docker', 'ps', '-aq', '--filter', f'label=com.docker.compose.project={app_id}'],
    capture_output=True, text=True
)
container_ids = result.stdout.strip().split('\n')
container_ids = [c for c in container_ids if c]

if not container_ids:
    sys.exit(1)

services = {}
for cid in container_ids:
    inspect_result = subprocess.run(
        ['docker', 'inspect', cid], capture_output=True, text=True
    )
    try:
        info = json.loads(inspect_result.stdout)[0]
    except:
        continue

    labels = info.get('Config', {}).get('Labels', {})
    svc_name = labels.get('com.docker.compose.service', cid[:12])
    image = info.get('Config', {}).get('Image', '')

    svc = {'image': image}

    # Ports
    ports = []
    for host_port, bindings in (info.get('HostConfig', {}).get('PortBindings', {}) or {}).items():
        if bindings:
            host_ip_port = bindings[0].get('HostPort', '')
            if host_ip_port:
                ports.append(f'{host_ip_port}:{host_port.split("/")[0]}')
    if ports:
        svc['ports'] = ports

    # Volumes
    vols = []
    for mount in info.get('Mounts', []):
        if mount.get('Type') == 'bind':
            vols.append(f"{mount['Source']}:{mount['Destination']}")
        elif mount.get('Type') == 'volume':
            vols.append(f"{mount.get('Name','unnamed')}:{mount['Destination']}")
    if vols:
        svc['volumes'] = vols

    # Environment
    env_list = info.get('Config', {}).get('Env', [])
    if env_list:
        svc['environment'] = env_list

    # Restart policy
    restart = info.get('HostConfig', {}).get('RestartPolicy', {}).get('Name', '')
    if restart:
        svc['restart'] = restart

    services[svc_name] = svc

compose_content = {
    'name': app_id,
    'services': services,
    'x-casaos': {
        'main': list(services.keys())[0] if services else '',
        'title': {'en_us': app_id},
        'icon': '',
        'description': {'en_us': f'Recovered from Docker containers — original compose file was missing'},
        'category': 'recovered',
        'index': '/',
        'port_map': '',
    }
}

import yaml
with open(out_path, 'w') as f:
    yaml.dump(compose_content, f, default_flow_style=False, allow_unicode=True)

print(f'Reconstructed compose for {app_id} with services: {list(services.keys())}')
PYEOF
}

# ── Per-app recovery ───────────────────────────────────────────────────────────
recover_app() {
  local app_id="$1"
  local app_dir="$APPS_PATH/$app_id"
  local compose_path="$app_dir/docker-compose.yml"
  local recovered=false

  info "Recovering app: $app_id"
  state=$(registry_get_state "$app_id")
  log "  Current state: ${state:-not_in_registry}"

  # Clean stale lock
  lockfile="$app_dir/.install-lock"
  if [[ -f "$lockfile" ]]; then
    rm -f "$lockfile" && ok "  Removed stale .install-lock" && recovered=true
  fi

  # Clean temp compose files
  for suffix in .new .tmp; do
    tmpf="$app_dir/docker-compose.yml${suffix}"
    if [[ -f "$tmpf" ]]; then
      rm -f "$tmpf" && ok "  Removed orphaned temp file: $(basename "$tmpf")" && recovered=true
    fi
  done

  # Reconstruct compose if missing
  if [[ ! -f "$compose_path" ]]; then
    if reconstruct_compose "$app_id"; then
      ok "  Reconstructed compose from Docker labels"
      recovered=true
    else
      warn "  Could not reconstruct compose for $app_id"
    fi
  fi

  # Remove "created" containers for this app
  if $DOCKER_OK; then
    STUCK=$(docker ps -aq --filter "label=com.docker.compose.project=$app_id" --filter "status=created" 2>/dev/null || true)
    if [[ -n "$STUCK" ]]; then
      docker rm $STUCK >/dev/null 2>&1 && ok "  Removed $(echo "$STUCK" | wc -w) created container(s)" && recovered=true
    fi
  fi

  # If failed + compose exists: try docker compose up
  if [[ "$state" == "failed" ]] && [[ -f "$compose_path" ]]; then
    info "  Attempting docker compose up for failed app..."
    if $DOCKER_OK; then
      # Prune stopped containers first
      docker compose -f "$compose_path" -p "$app_id" rm -f 2>/dev/null || true
      if docker compose -f "$compose_path" -p "$app_id" up -d 2>/dev/null; then
        registry_set_state "$app_id" "installed" "" && ok "  App $app_id recovered and running"
        recovered=true
      else
        warn "  docker compose up failed for $app_id — manual intervention needed"
      fi
    fi
  fi

  # Register in registry if absent
  if [[ -f "$compose_path" ]] && [[ -z "$(registry_get_state "$app_id")" ]]; then
    registry_set_state "$app_id" "recovered" "" && ok "  Registered app '$app_id' as recovered" && recovered=true
  fi

  $recovered && return 0 || return 1
}

# ── Mode dispatch ──────────────────────────────────────────────────────────────
case "$MODE" in

  list-failed)
    info "Apps in 'failed' state:"
    FAILED_LIST=$(registry_list_by_state "failed")
    if [[ -z "$FAILED_LIST" ]]; then
      info "  (none)"
    else
      echo "$FAILED_LIST" | while read -r id; do echo "  - $id"; done
    fi
    ;;

  list-stuck)
    info "Apps in 'installing' state:"
    STUCK_LIST=$(registry_list_by_state "installing")
    if [[ -z "$STUCK_LIST" ]]; then
      info "  (none)"
    else
      echo "$STUCK_LIST" | while read -r id; do echo "  - $id"; done
    fi
    ;;

  force-failed)
    [[ -z "$TARGET_APP" ]] && { err "--force-failed requires an app-id"; exit 1; }
    registry_set_state "$TARGET_APP" "failed" "force-marked by app-recovery.sh" && \
      ok "Marked '$TARGET_APP' as failed" || err "Failed to update registry"
    ;;

  force-reinstall)
    [[ -z "$TARGET_APP" ]] && { err "--force-reinstall requires an app-id"; exit 1; }
    registry_remove_app "$TARGET_APP" && ok "Removed '$TARGET_APP' from registry — you can now re-install it" || \
      err "Failed to remove from registry"
    ;;

  recover-app)
    [[ -z "$TARGET_APP" ]] && { err "--recover-app requires an app-id"; exit 1; }
    recover_app "$TARGET_APP" && exit 1 || { err "Recovery of $TARGET_APP failed"; exit 2; }
    ;;

  recover)
    info "Running full automatic recovery scan..."
    RECOVERED_COUNT=0
    FAILED_COUNT=0

    # Clean stuck installs
    while IFS= read -r app_id; do
      [[ -z "$app_id" ]] && continue
      info "Recovering stuck-installing app: $app_id"
      registry_set_state "$app_id" "failed" "cleaned by app-recovery.sh" && \
        { ok "  Marked $app_id as failed"; RECOVERED_COUNT=$((RECOVERED_COUNT+1)); } || \
        FAILED_COUNT=$((FAILED_COUNT+1))
    done < <(registry_list_by_state "installing")

    # Recover failed apps
    while IFS= read -r app_id; do
      [[ -z "$app_id" ]] && continue
      if recover_app "$app_id"; then
        RECOVERED_COUNT=$((RECOVERED_COUNT+1))
      else
        FAILED_COUNT=$((FAILED_COUNT+1))
      fi
    done < <(registry_list_by_state "failed")

    # Detect apps with missing compose files (not in registry)
    while IFS= read -r -d '' app_dir; do
      app_id=$(basename "$app_dir")
      compose="$app_dir/docker-compose.yml"
      [[ -f "$compose" ]] && continue
      state=$(registry_get_state "$app_id")
      [[ "$state" == "installed" ]] && {
        if recover_app "$app_id"; then
          RECOVERED_COUNT=$((RECOVERED_COUNT+1))
        else
          FAILED_COUNT=$((FAILED_COUNT+1))
        fi
      }
    done < <(find "$APPS_PATH" -maxdepth 1 -mindepth 1 -type d -print0 2>/dev/null || true)

    info ""
    info "Recovery complete: $RECOVERED_COUNT recovered, $FAILED_COUNT unrecoverable"
    [[ "$FAILED_COUNT" -gt 0 ]] && exit 2 || exit 1
    ;;

  scan)
    info "Scanning for recoverable conditions..."

    ISSUES=0

    # Stale locks
    LOCKS=$(find "$APPS_PATH" -maxdepth 2 -name ".install-lock" -mmin "+60" 2>/dev/null | wc -l)
    [[ "$LOCKS" -gt 0 ]] && { warn "$LOCKS stale .install-lock file(s) found"; ISSUES=$((ISSUES+LOCKS)); }

    # Temp files
    TMPS=$(find "$APPS_PATH" -maxdepth 2 \( -name "*.new" -o -name "*.tmp" \) 2>/dev/null | wc -l)
    [[ "$TMPS" -gt 0 ]] && { warn "$TMPS orphaned temp compose file(s) found"; ISSUES=$((ISSUES+TMPS)); }

    # Stuck installing
    STUCK=$(registry_list_by_state "installing" | wc -l)
    [[ "$STUCK" -gt 0 ]] && { warn "$STUCK app(s) stuck in 'installing' state"; ISSUES=$((ISSUES+STUCK)); }

    # Failed
    FAILED=$(registry_list_by_state "failed" | wc -l)
    [[ "$FAILED" -gt 0 ]] && { warn "$FAILED app(s) in 'failed' state"; ISSUES=$((ISSUES+FAILED)); }

    # Created containers
    if $DOCKER_OK; then
      CREATED=$(docker ps -aq --filter "status=created" 2>/dev/null | wc -l)
      [[ "$CREATED" -gt 0 ]] && { warn "$CREATED container(s) stuck in 'created' state"; ISSUES=$((ISSUES+CREATED)); }
    fi

    if [[ "$ISSUES" -eq 0 ]]; then
      ok "No recoverable conditions detected"
    else
      info "$ISSUES issue(s) detected — run with --recover to attempt automatic recovery"
    fi

    exit $([[ "$ISSUES" -gt 0 ]] && echo 1 || echo 0)
    ;;
esac

exit 0
