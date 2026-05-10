#!/usr/bin/env bash
# scripts/compose-validator.sh — Validate a docker-compose.yml for 6DAiNAS-OS
#
# Usage:
#   compose-validator.sh [--json] <docker-compose.yml>
#   compose-validator.sh [--json] --all     # validate all installed apps
#
# Checks:
#   1.  File exists, non-empty, no CRLF line endings
#   2.  Valid YAML (not a scalar, not an array at root)
#   3.  Top-level 'name:' field present and non-empty
#   4.  At least one service defined
#   5.  x-casaos OR x-6dainas extension block present
#   6.  Extension has required fields: main, title, icon
#   7.  Compose 'version:' field is present (warning if absent for older daemons)
#   8.  Port conflict detection (host ports already bound by another process)
#   9.  Volume host-path existence validation (local bind mounts)
#  10.  Network name collisions with existing Docker networks
#  11.  Image reference format validation (no obviously wrong references)
#  12.  YAML schema: services map contains only mappings (no scalar values)
#  13.  environment blocks: no raw secrets patterns (obvious password= lines)
#  14.  Pre-flight: Docker daemon available
#  15.  x-casaos.main service name exists in services map
#
# Exit: 0=ok  1=critical  2=warning

set -euo pipefail

JSON=false
ALL_MODE=false
TARGET_FILE=""

while [[ $# -gt 0 ]]; do
  case "$1" in
    --json) JSON=true ;;
    --all)  ALL_MODE=true ;;
    -*)     ;;
    *)      TARGET_FILE="$1" ;;
  esac
  shift
done

APPS_PATH="${APPS_PATH:-/var/lib/6dainas/apps}"

CRIT=0; WARN=0
declare -a FAILS=() WARNS=()
fail() { CRIT=$((CRIT+1)); FAILS+=("$1"); }
warn() { WARN=$((WARN+1)); WARNS+=("$1"); }

# ── Collect compose files to validate ─────────────────────────────────────────
declare -a COMPOSE_FILES=()

if $ALL_MODE; then
  while IFS= read -r -d '' f; do
    COMPOSE_FILES+=("$f")
  done < <(find "$APPS_PATH" -maxdepth 2 -name "docker-compose.yml" -print0 2>/dev/null)
  if [[ ${#COMPOSE_FILES[@]} -eq 0 ]]; then
    fail "No installed app compose files found under $APPS_PATH"
  fi
elif [[ -n "$TARGET_FILE" ]]; then
  COMPOSE_FILES=("$TARGET_FILE")
else
  echo "Usage: $0 [--json] <docker-compose.yml>" >&2
  echo "       $0 [--json] --all" >&2
  exit 1
fi

# ── Pre-flight: Docker daemon ─────────────────────────────────────────────────
DOCKER_OK=true
if ! docker info >/dev/null 2>&1; then
  warn "Docker daemon not responding — port/network checks will be skipped"
  DOCKER_OK=false
fi

# ── Get bound host ports (once, reused per-file) ──────────────────────────────
declare -A BOUND_PORTS=()
if $DOCKER_OK; then
  while IFS= read -r line; do
    port=$(echo "$line" | grep -oE '0\.0\.0\.0:[0-9]+|:[0-9]+' | head -1 | grep -oE '[0-9]+$' || true)
    [[ -n "$port" ]] && BOUND_PORTS["$port"]=1
  done < <(docker ps --format '{{.Ports}}' 2>/dev/null | tr ',' '\n')
fi

# Also collect ss/netstat-bound TCP ports on the host
if command -v ss >/dev/null 2>&1; then
  while IFS= read -r port; do
    [[ -n "$port" ]] && BOUND_PORTS["$port"]=1
  done < <(ss -tlnp 2>/dev/null | awk 'NR>1 {print $4}' | grep -oE '[0-9]+$' || true)
fi

# ── Get existing Docker network names ─────────────────────────────────────────
declare -A DOCKER_NETS=()
if $DOCKER_OK; then
  while IFS= read -r net; do
    [[ -n "$net" ]] && DOCKER_NETS["$net"]=1
  done < <(docker network ls --format '{{.Name}}' 2>/dev/null || true)
fi

# ── Per-file validation ───────────────────────────────────────────────────────
FILE_CRIT=0
FILE_WARN=0
TOTAL_FILES=${#COMPOSE_FILES[@]}
OK_FILES=0

for compose in "${COMPOSE_FILES[@]}"; do
  file_fails=0

  # 1a. File exists
  if [[ ! -f "$compose" ]]; then
    fail "File not found: $compose"
    file_fails=$((file_fails+1))
    continue
  fi

  # 1b. Non-empty
  if [[ ! -s "$compose" ]]; then
    fail "Empty file: $compose"
    file_fails=$((file_fails+1))
    continue
  fi

  # 1c. CRLF
  if file "$compose" 2>/dev/null | grep -q CRLF; then
    warn "CRLF line endings in $compose — will corrupt YAML parsing on Linux"
    FILE_WARN=$((FILE_WARN+1))
  fi

  # 2–15. Python-based multi-check (single process per file for performance)
  result=$(python3 - "$compose" <<'PYEOF' 2>/dev/null
import sys, yaml, re, os

path = sys.argv[1]
issues = []
info   = {}

try:
    raw = open(path, 'rb').read().replace(b'\r\n', b'\n').replace(b'\r', b'\n')
    doc = yaml.safe_load(raw)
except Exception as e:
    print("PARSE_ERROR:" + str(e))
    sys.exit(0)

# 2. Root must be a dict
if not isinstance(doc, dict):
    print("INVALID_ROOT:" + str(type(doc).__name__))
    sys.exit(0)

# 3. top-level name
name = (doc.get('name') or '').strip()
if not name:
    issues.append('missing_name')

# 4. services
services = doc.get('services') or {}
if not isinstance(services, dict) or not services:
    issues.append('no_services')
else:
    info['service_count'] = len(services)

    # 12. Each service must be a mapping
    for svc_name, svc in services.items():
        if not isinstance(svc, dict):
            issues.append(f'service_not_mapping:{svc_name}')

    # 11. Image reference format
    for svc_name, svc in services.items():
        if not isinstance(svc, dict):
            continue
        img = (svc.get('image') or '').strip()
        if img:
            # Flag obviously malformed: contains spaces, or starts with '/'
            if ' ' in img or img.startswith('/'):
                issues.append(f'bad_image_ref:{svc_name}:{img}')

    # 13. environment secrets pattern
    SECRET_PAT = re.compile(r'(?i)(password|secret|token|api_key)\s*=\s*\S{6,}')
    for svc_name, svc in services.items():
        if not isinstance(svc, dict):
            continue
        env = svc.get('environment') or {}
        if isinstance(env, list):
            env_str = '\n'.join(env)
        elif isinstance(env, dict):
            env_str = '\n'.join(f'{k}={v}' for k, v in env.items())
        else:
            env_str = ''
        if SECRET_PAT.search(env_str):
            issues.append(f'hardcoded_secret:{svc_name}')

    # 8. Port collection for host conflict check
    ports_list = []
    for svc_name, svc in services.items():
        if not isinstance(svc, dict):
            continue
        for p in (svc.get('ports') or []):
            pstr = str(p)
            # Format: "host:container" or "host:container/proto"
            m = re.match(r'^(?:[^:]+:)?(\d+)(?::(\d+))?(?:/.*)?$', pstr)
            if m:
                # If only one group: it's container port exposed on random host port
                host_port = m.group(1) if m.group(2) else None
                if host_port:
                    ports_list.append(host_port)
    info['host_ports'] = ports_list

    # 9. Volume bind-mount host path collection
    vol_paths = []
    for svc_name, svc in services.items():
        if not isinstance(svc, dict):
            continue
        for v in (svc.get('volumes') or []):
            vstr = str(v)
            if ':' in vstr:
                host_part = vstr.split(':')[0]
                if host_part.startswith('/') or host_part.startswith('~'):
                    vol_paths.append(host_part)
    info['vol_paths'] = vol_paths

    # 10. Network names
    net_names = list((doc.get('networks') or {}).keys())
    info['net_names'] = net_names

# 5. Extension block
ext = doc.get('x-casaos') or doc.get('x-6dainas') or {}
if not ext:
    issues.append('missing_extension')
elif isinstance(ext, dict):
    # 6. Required extension fields
    if not ext.get('main'):
        issues.append('ext_missing_main')

    title = ext.get('title') or {}
    if not isinstance(title, dict) or not any(str(v).strip() for v in title.values()):
        issues.append('ext_missing_title')

    if not (ext.get('icon') or '').strip():
        issues.append('ext_missing_icon')

    # 15. main service exists in services
    main_svc = (ext.get('main') or '').strip()
    if main_svc and main_svc not in services:
        issues.append(f'ext_main_not_in_services:{main_svc}')

# 7. version field (warning only — compose v3 spec allows omitting it)
version = (str(doc.get('version') or '')).strip()
if not version:
    issues.append('warn_no_version')

info['name'] = name
info['version'] = version

import json
print(json.dumps({'issues': issues, 'info': info}))
PYEOF
)

  if [[ -z "$result" ]]; then
    fail "Python validation failed (no output) for $compose"
    file_fails=$((file_fails+1))
    continue
  fi

  if echo "$result" | grep -qE '^PARSE_ERROR:|^INVALID_ROOT:'; then
    fail "YAML parse/structure error in $compose: $result"
    file_fails=$((file_fails+1))
    continue
  fi

  # Parse JSON result from Python
  issues=$(python3 -c "import json,sys; d=json.loads(sys.argv[1]); print('\n'.join(d['issues']))" "$result" 2>/dev/null || echo "")
  host_ports=$(python3 -c "import json,sys; d=json.loads(sys.argv[1]); print('\n'.join(d['info'].get('host_ports',[])))" "$result" 2>/dev/null || echo "")
  vol_paths=$(python3 -c "import json,sys; d=json.loads(sys.argv[1]); print('\n'.join(d['info'].get('vol_paths',[])))" "$result" 2>/dev/null || echo "")
  net_names=$(python3 -c "import json,sys; d=json.loads(sys.argv[1]); print('\n'.join(d['info'].get('net_names',[])))" "$result" 2>/dev/null || echo "")

  this_file_had_critical=false

  while IFS= read -r issue; do
    [[ -z "$issue" ]] && continue
    case "$issue" in
      missing_name)
        fail "Missing top-level name: in $compose"; file_fails=$((file_fails+1)); this_file_had_critical=true ;;
      no_services)
        fail "No services defined in $compose"; file_fails=$((file_fails+1)); this_file_had_critical=true ;;
      service_not_mapping:*)
        svc="${issue#service_not_mapping:}"
        fail "Service '$svc' is not a YAML mapping in $compose"; file_fails=$((file_fails+1)); this_file_had_critical=true ;;
      bad_image_ref:*)
        rest="${issue#bad_image_ref:}"
        fail "Malformed image reference in $compose service $rest"; file_fails=$((file_fails+1)); this_file_had_critical=true ;;
      hardcoded_secret:*)
        svc="${issue#hardcoded_secret:}"
        warn "Possible hardcoded secret in $compose service $svc environment block"
        FILE_WARN=$((FILE_WARN+1)) ;;
      missing_extension)
        warn "Missing x-casaos/x-6dainas extension in $compose — app metadata will be absent"
        FILE_WARN=$((FILE_WARN+1)) ;;
      ext_missing_main)
        fail "x-casaos.main is absent in $compose"; file_fails=$((file_fails+1)); this_file_had_critical=true ;;
      ext_missing_title)
        warn "x-casaos.title missing/empty in $compose"; FILE_WARN=$((FILE_WARN+1)) ;;
      ext_missing_icon)
        warn "x-casaos.icon missing in $compose"; FILE_WARN=$((FILE_WARN+1)) ;;
      ext_main_not_in_services:*)
        svc="${issue#ext_main_not_in_services:}"
        fail "x-casaos.main='$svc' not found in services map in $compose"
        file_fails=$((file_fails+1)); this_file_had_critical=true ;;
      warn_no_version)
        warn "No 'version:' field in $compose (optional in Compose v2 spec but required by some older clients)"
        FILE_WARN=$((FILE_WARN+1)) ;;
    esac
  done <<< "$issues"

  # 8. Port conflict check
  while IFS= read -r port; do
    [[ -z "$port" ]] && continue
    if [[ -n "${BOUND_PORTS[$port]+x}" ]]; then
      warn "Port $port in $compose is already bound on the host — container start will fail"
      FILE_WARN=$((FILE_WARN+1))
    fi
  done <<< "$host_ports"

  # 9. Volume host path existence
  while IFS= read -r vpath; do
    [[ -z "$vpath" ]] && continue
    expanded="${vpath/#\~/$HOME}"
    if [[ "$expanded" == /* ]] && [[ ! -e "$expanded" ]]; then
      warn "Volume host path '$vpath' does not exist (will be auto-created by Docker, may not be intended): $compose"
      FILE_WARN=$((FILE_WARN+1))
    fi
  done <<< "$vol_paths"

  # 10. Network name collision check
  while IFS= read -r net; do
    [[ -z "$net" ]] && continue
    if [[ -n "${DOCKER_NETS[$net]+x}" ]]; then
      warn "Network '$net' in $compose already exists in Docker — may cause routing conflicts"
      FILE_WARN=$((FILE_WARN+1))
    fi
  done <<< "$net_names"

  if [[ $file_fails -eq 0 ]]; then
    OK_FILES=$((OK_FILES+1))
  fi
  FILE_CRIT=$((FILE_CRIT+file_fails))
done

# ── Output ────────────────────────────────────────────────────────────────────
STATUS="ok"; EXIT=0
[[ $WARN -gt 0 || $FILE_WARN -gt 0 ]] && STATUS="warn"    && EXIT=2
[[ $CRIT -gt 0 || $FILE_CRIT -gt 0 ]] && STATUS="critical" && EXIT=1

TOTAL_CRIT=$((CRIT+FILE_CRIT))
TOTAL_WARN=$((WARN+FILE_WARN))

SUMMARY="${OK_FILES}/${TOTAL_FILES} compose files valid"
[[ ${#FAILS[@]} -gt 0 ]] && SUMMARY="${FAILS[0]}"

if $JSON; then
  printf '{"check":"compose-validator","status":"%s","critical":%d,"warnings":%d,"files_total":%d,"files_ok":%d,"summary":"%s"}\n' \
    "$STATUS" "$TOTAL_CRIT" "$TOTAL_WARN" "$TOTAL_FILES" "$OK_FILES" \
    "${SUMMARY//\"/\'}"
else
  if [[ $EXIT -eq 0 ]]; then
    echo "compose-validator: OK — $OK_FILES/$TOTAL_FILES compose files valid"
  else
    [[ ${#FAILS[@]} -gt 0 ]] && printf 'CRITICAL: %s\n' "${FAILS[@]}"
    [[ ${#WARNS[@]} -gt 0 ]] && printf 'WARNING:  %s\n' "${WARNS[@]}"
    echo "Result: $OK_FILES/$TOTAL_FILES files ok, $TOTAL_CRIT critical issues, $TOTAL_WARN warnings"
  fi
fi

exit "$EXIT"
