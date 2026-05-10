#!/usr/bin/env bash
# scripts/stuck-install-cleaner.sh — Clean stuck/zombie app installs
#
# Detects and recovers:
#   1.  Runtime registry entries stuck in "installing" state > threshold (default 2h)
#   2.  .install-lock files older than threshold (crash mid-install)
#   3.  Containers stuck in "created" state (failed compose up)
#   4.  Orphaned temp compose files (.new, .tmp) in app directories
#   5.  Apps with compose file missing but registry entry present (ghost entries)
#   6.  Running containers belonging to an app marked "failed" in registry
#   7.  Dangling app directories (no compose file, no registry entry, no containers)
#   8.  Stale appstore .tmp/.quarantine directories
#
# Actions (with --dry-run, only reports; without, fixes in place):
#   - Mark stale "installing" registry entries as "failed"
#   - Remove stale .install-lock files
#   - docker rm "created" containers
#   - Remove orphaned temp compose files
#   - Remove ghost registry entries (app dir + compose file absent)
#   - Optionally stop+remove containers for "failed" apps (--remove-failed-containers)
#
# Exit: 0=clean (no issues found)  1=issues found and fixed  2=issues found but dry-run

set -euo pipefail

DRY_RUN=false
REMOVE_FAILED_CONTAINERS=false
REGISTRY_THRESHOLD_HOURS=2
LOCK_THRESHOLD_HOURS=1
JSON=false
VERBOSE=false

while [[ $# -gt 0 ]]; do
  case "$1" in
    --dry-run)                    DRY_RUN=true ;;
    --remove-failed-containers)   REMOVE_FAILED_CONTAINERS=true ;;
    --threshold-hours)            shift; REGISTRY_THRESHOLD_HOURS="${1:-2}" ;;
    --json)                       JSON=true ;;
    --verbose)                    VERBOSE=true ;;
    *) ;;
  esac
  shift
done

APPS_PATH="${APPS_PATH:-/var/lib/6dainas/apps}"
REGISTRY_FILE="${REGISTRY_FILE:-/var/lib/6dainas/runtime/runtime-registry.json}"
APPSTORE_BASE="${APPSTORE_BASE:-/var/lib/6dainas/appstore}"

log()  { $VERBOSE && echo "[INFO]  $*" || true; }
fixed(){ echo "[FIXED] $*"; }
dry()  { echo "[DRY]   Would: $*"; }
warn_msg() { echo "[WARN]  $*"; }

ISSUES_FOUND=0
ISSUES_FIXED=0

action() {
  local description="$1"
  shift
  ISSUES_FOUND=$((ISSUES_FOUND+1))
  if $DRY_RUN; then
    dry "$description"
  else
    if "$@" 2>/dev/null; then
      fixed "$description"
      ISSUES_FIXED=$((ISSUES_FIXED+1))
    else
      warn_msg "Failed to: $description"
    fi
  fi
}

# ── 1. Stale registry "installing" entries ────────────────────────────────────
STALE_INSTALLING=0
if [[ -f "$REGISTRY_FILE" ]]; then
  # Read registry entries with state=installing and check age
  now_epoch=$(date +%s)
  threshold_seconds=$((REGISTRY_THRESHOLD_HOURS * 3600))

  # Extract app IDs with state=installing and their updated_at timestamps
  # Registry format: {"apps": {"<id>": {"state": "installing", "updated_at": "<RFC3339>", ...}}}
  while IFS=$'\t' read -r app_id updated_at; do
    [[ -z "$app_id" ]] && continue

    # Parse timestamp to epoch (handles RFC3339/ISO8601)
    entry_epoch=0
    if [[ -n "$updated_at" ]]; then
      entry_epoch=$(date -d "$updated_at" +%s 2>/dev/null || \
                    python3 -c "from datetime import datetime; import sys; \
                      s=sys.argv[1]; \
                      from dateutil.parser import parse; \
                      print(int(parse(s).timestamp()))" "$updated_at" 2>/dev/null || echo 0)
    fi

    age_seconds=$((now_epoch - entry_epoch))
    if [[ "$age_seconds" -gt "$threshold_seconds" ]]; then
      STALE_INSTALLING=$((STALE_INSTALLING+1))
      ISSUES_FOUND=$((ISSUES_FOUND+1))
      if $DRY_RUN; then
        dry "Mark registry entry '$app_id' (stuck installing ${age_seconds}s) as failed"
      else
        # Use python to atomically update the registry JSON
        python3 - "$REGISTRY_FILE" "$app_id" <<'PYEOF' 2>/dev/null && \
          { fixed "Marked registry entry '$app_id' as failed (was stuck installing)"; ISSUES_FIXED=$((ISSUES_FIXED+1)); } || \
          warn_msg "Failed to update registry entry '$app_id'"
import json, sys, os, time

reg_file = sys.argv[1]
app_id   = sys.argv[2]

with open(reg_file, 'r') as f:
    reg = json.load(f)

apps = reg.get('apps', {})
if app_id in apps and apps[app_id].get('state') == 'installing':
    apps[app_id]['state'] = 'failed'
    apps[app_id]['error'] = 'cleaned by stuck-install-cleaner (threshold exceeded)'
    apps[app_id]['updated_at'] = time.strftime('%Y-%m-%dT%H:%M:%SZ', time.gmtime())
    reg['apps'] = apps
    tmp = reg_file + '.tmp'
    with open(tmp, 'w') as f:
        json.dump(reg, f, indent=2)
    os.replace(tmp, reg_file)
    print('updated')
PYEOF
      fi
    fi
  done < <(python3 - "$REGISTRY_FILE" <<'PYEOF' 2>/dev/null
import json, sys
try:
    reg = json.load(open(sys.argv[1]))
    for k, v in reg.get('apps', {}).items():
        if v.get('state') == 'installing':
            print(k + '\t' + str(v.get('updated_at', '')))
except:
    pass
PYEOF
)
fi

# ── 2. Stale .install-lock files ──────────────────────────────────────────────
LOCK_THRESHOLD_MIN=$((LOCK_THRESHOLD_HOURS * 60))
while IFS= read -r lockfile; do
  [[ -z "$lockfile" ]] && continue
  app_name=$(basename "$(dirname "$lockfile")")
  action "Remove stale .install-lock for app '$app_name'" rm -f "$lockfile"
done < <(find "$APPS_PATH" -maxdepth 2 -name ".install-lock" \
         -mmin "+${LOCK_THRESHOLD_MIN}" 2>/dev/null || true)

# ── 3. Containers stuck in "created" state ────────────────────────────────────
if docker info >/dev/null 2>&1; then
  CREATED_IDS=$(docker ps -aq --filter "status=created" 2>/dev/null || true)
  if [[ -n "$CREATED_IDS" ]]; then
    while IFS= read -r cid; do
      [[ -z "$cid" ]] && continue
      cname=$(docker inspect "$cid" --format '{{.Name}}' 2>/dev/null | sed 's|^/||' || echo "$cid")
      action "Remove container '$cname' stuck in 'created' state" docker rm "$cid"
    done <<< "$CREATED_IDS"
  fi
fi

# ── 4. Orphaned temp compose files ───────────────────────────────────────────
while IFS= read -r tmpfile; do
  [[ -z "$tmpfile" ]] && continue
  app_name=$(basename "$(dirname "$tmpfile")")
  action "Remove orphaned temp compose file '$tmpfile' in app '$app_name'" rm -f "$tmpfile"
done < <(find "$APPS_PATH" -maxdepth 2 \( -name "docker-compose.yml.new" -o -name "docker-compose.yml.tmp" \) 2>/dev/null || true)

# ── 5. Ghost registry entries (registry says app exists, dir+compose absent) ──
if [[ -f "$REGISTRY_FILE" ]]; then
  while IFS= read -r app_id; do
    [[ -z "$app_id" ]] && continue
    compose_path="$APPS_PATH/$app_id/docker-compose.yml"
    if [[ ! -f "$compose_path" ]]; then
      log "Ghost registry entry '$app_id' — compose file absent: $compose_path"
      ISSUES_FOUND=$((ISSUES_FOUND+1))
      if $DRY_RUN; then
        dry "Remove ghost registry entry '$app_id' (compose file missing)"
      else
        python3 - "$REGISTRY_FILE" "$app_id" <<'PYEOF' 2>/dev/null && \
          { fixed "Removed ghost registry entry '$app_id'"; ISSUES_FIXED=$((ISSUES_FIXED+1)); } || \
          warn_msg "Failed to remove ghost entry '$app_id'"
import json, sys, os, time
reg_file = sys.argv[1]
app_id   = sys.argv[2]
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
      fi
    fi
  done < <(python3 - "$REGISTRY_FILE" <<'PYEOF' 2>/dev/null
import json, sys
try:
    reg = json.load(open(sys.argv[1]))
    for k in reg.get('apps', {}):
        print(k)
except:
    pass
PYEOF
)
fi

# ── 6. Containers running for "failed" apps ───────────────────────────────────
if $REMOVE_FAILED_CONTAINERS && [[ -f "$REGISTRY_FILE" ]] && docker info >/dev/null 2>&1; then
  while IFS= read -r app_id; do
    [[ -z "$app_id" ]] && continue
    # Find containers with compose project label matching this app
    CONTAINERS=$(docker ps -aq --filter "label=com.docker.compose.project=$app_id" 2>/dev/null || true)
    if [[ -n "$CONTAINERS" ]]; then
      while IFS= read -r cid; do
        [[ -z "$cid" ]] && continue
        action "Stop+remove container for failed app '$app_id'" bash -c "docker stop '$cid' 2>/dev/null; docker rm '$cid'"
      done <<< "$CONTAINERS"
    fi
  done < <(python3 - "$REGISTRY_FILE" <<'PYEOF' 2>/dev/null
import json, sys
try:
    reg = json.load(open(sys.argv[1]))
    for k, v in reg.get('apps', {}).items():
        if v.get('state') == 'failed':
            print(k)
except:
    pass
PYEOF
)
fi

# ── 7. Dangling app directories ───────────────────────────────────────────────
if [[ -f "$REGISTRY_FILE" ]]; then
  REGISTERED_IDS=$(python3 - "$REGISTRY_FILE" <<'PYEOF' 2>/dev/null
import json, sys
try:
    reg = json.load(open(sys.argv[1]))
    for k in reg.get('apps', {}):
        print(k)
except:
    pass
PYEOF
)

  while IFS= read -r -d '' app_dir; do
    app_slug=$(basename "$app_dir")
    compose="$app_dir/docker-compose.yml"

    # Skip if compose file exists (legitimate app directory)
    [[ -f "$compose" ]] && continue

    # Skip if in registry
    if echo "$REGISTERED_IDS" | grep -q "^${app_slug}$"; then
      continue
    fi

    # Skip if containers exist for this project
    if docker info >/dev/null 2>&1; then
      has_containers=$(docker ps -aq --filter "label=com.docker.compose.project=$app_slug" 2>/dev/null | wc -l)
      [[ "$has_containers" -gt 0 ]] && continue
    fi

    # Dangling directory
    log "Dangling app directory (no compose, not in registry, no containers): $app_dir"
    ISSUES_FOUND=$((ISSUES_FOUND+1))
    if $DRY_RUN; then
      dry "Remove dangling app directory: $app_dir"
    else
      # Safety check: only remove if dir contains expected install artifacts or is empty
      file_count=$(find "$app_dir" -maxdepth 1 -type f 2>/dev/null | wc -l)
      if [[ "$file_count" -le 3 ]]; then
        rm -rf "$app_dir" && \
          { fixed "Removed dangling app directory: $app_dir"; ISSUES_FIXED=$((ISSUES_FIXED+1)); } || \
          warn_msg "Could not remove $app_dir"
      else
        warn_msg "Dangling dir $app_dir has $file_count files — skipping auto-remove (manual review needed)"
      fi
    fi
  done < <(find "$APPS_PATH" -maxdepth 1 -mindepth 1 -type d -print0 2>/dev/null || true)
fi

# ── 8. Stale appstore temp directories ───────────────────────────────────────
for pat in "*.tmp" "*.quarantine"; do
  while IFS= read -r stale_dir; do
    [[ -z "$stale_dir" ]] && continue
    # Only clean if older than 24 hours
    is_old=$(find "$stale_dir" -maxdepth 0 -mmin "+1440" 2>/dev/null | wc -l)
    if [[ "$is_old" -gt 0 ]]; then
      action "Remove stale appstore temp dir: $stale_dir" rm -rf "$stale_dir"
    else
      log "Skipping recent temp dir (< 24h old): $stale_dir"
    fi
  done < <(find "$APPSTORE_BASE" -maxdepth 3 -type d -name "$pat" 2>/dev/null || true)
done

# ── Summary ───────────────────────────────────────────────────────────────────
EXIT=0
if [[ "$ISSUES_FOUND" -gt 0 ]]; then
  if $DRY_RUN; then
    EXIT=2
  else
    EXIT=1
  fi
fi

if $JSON; then
  MODE="fix"
  $DRY_RUN && MODE="dry-run"
  printf '{"check":"stuck-install-cleaner","mode":"%s","issues_found":%d,"issues_fixed":%d,"stale_installing":%d,"exit":%d}\n' \
    "$MODE" "$ISSUES_FOUND" "$ISSUES_FIXED" "$STALE_INSTALLING" "$EXIT"
else
  echo ""
  echo "stuck-install-cleaner summary:"
  echo "  Issues found:  $ISSUES_FOUND"
  if $DRY_RUN; then
    echo "  Mode:          DRY RUN (no changes made)"
    echo "  Re-run without --dry-run to apply fixes"
  else
    echo "  Issues fixed:  $ISSUES_FIXED"
    if [[ $((ISSUES_FOUND - ISSUES_FIXED)) -gt 0 ]]; then
      echo "  Issues failed: $((ISSUES_FOUND - ISSUES_FIXED)) (check warnings above)"
    fi
  fi
fi

exit "$EXIT"
