#!/usr/bin/env bash
# validate-appstore.sh — 6DAiNAS-OS AppStore Validation Framework
#
# Validates every app in appstore/Apps/ against structural, syntactic, and
# semantic rules. Designed to run as a CI gate (exit 1 = one or more FAILs).
#
# Outputs:
#   reports/validation-report.txt   — per-app results (all severities)
#   reports/broken-apps.txt         — slug list of FAILed apps only
#   reports/warnings.txt            — slug list of WARNING apps only
#   reports/compatibility-matrix.json — machine-readable results
#
# Usage:
#   ./scripts/validate-appstore.sh [--apps-dir PATH] [--strict]
#
# Flags:
#   --apps-dir PATH  Override Apps/ directory
#   --strict         Treat warnings as failures
#
# Dependencies: python3, python3-yaml (pip install pyyaml)

set -Eeuo pipefail

# ── Constants ─────────────────────────────────────────────────────────────────
readonly SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
readonly REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
readonly APPSTORE_DIR="$REPO_ROOT/appstore"
readonly REPORTS_DIR="$REPO_ROOT/reports"
readonly COMPOSE_FILENAME="docker-compose.yml"

# x-casaos root-level required fields
readonly REQUIRED_ROOT_FIELDS=("main" "author" "category" "developer" "icon" "title" "description")

# ── Colours ───────────────────────────────────────────────────────────────────
if [[ -t 1 ]]; then
    RED='\033[0;31m'; GREEN='\033[0;32m'; YELLOW='\033[1;33m'
    CYAN='\033[0;36m'; BOLD='\033[1m'; NC='\033[0m'
else
    RED=''; GREEN=''; YELLOW=''; CYAN=''; BOLD=''; NC=''
fi

log_pass() { printf "${GREEN}  ✓${NC} %s\n" "$*"; }
log_fail() { printf "${RED}  ✗${NC} %s\n" "$*" >&2; }
log_warn() { printf "${YELLOW}  ~${NC} %s\n" "$*"; }
log_sect() { printf "\n${BOLD}── %s ──${NC}\n" "$*"; }

# ── Trap ──────────────────────────────────────────────────────────────────────
TMPDIR_WORK=""
cleanup() { if [[ -n "$TMPDIR_WORK" ]]; then rm -rf "$TMPDIR_WORK"; fi }
trap cleanup EXIT
trap 'printf "\n"; log_fail "Interrupted"; exit 130' INT TERM

# ── CLI ───────────────────────────────────────────────────────────────────────
APPS_DIR=""
STRICT=false

while [[ $# -gt 0 ]]; do
    case "$1" in
        --apps-dir) shift; APPS_DIR="$1" ;;
        --strict)   STRICT=true ;;
        -h|--help)  sed -n '2,/^set -/p' "$0" | grep '^#' | sed 's/^# \?//'; exit 0 ;;
        *)          printf "Unknown option: %s\n" "$1" >&2; exit 2 ;;
    esac
    shift
done

if [[ -z "$APPS_DIR" ]]; then APPS_DIR="$APPSTORE_DIR/Apps"; fi

# ── Preflight ────────────────────────────────────────────────────────────────
if [[ ! -d "$APPS_DIR" ]]; then
    log_fail "Apps directory not found: $APPS_DIR"; exit 1
fi

mkdir -p "$REPORTS_DIR"
TMPDIR_WORK="$(mktemp -d)"

# Check python3 + yaml
if ! python3 -c "import yaml" 2>/dev/null; then
    printf "${YELLOW}[WARN]${NC} python3-yaml not installed — YAML syntax checks disabled\n"
    printf "       Install: pip3 install pyyaml  OR  apt install python3-yaml\n"
    YAML_CHECK=false
else
    YAML_CHECK=true
fi

# ── Validation helpers ────────────────────────────────────────────────────────

# Returns 0 if file is valid YAML, 1 otherwise. Prints error reason to stdout.
check_yaml_syntax() {
    local file="$1"
    python3 - "$file" <<'PYEOF' 2>&1
import sys, yaml
try:
    with open(sys.argv[1]) as f:
        yaml.safe_load(f)
except yaml.YAMLError as e:
    print(str(e)); sys.exit(1)
PYEOF
}

# Returns 0 if file is valid JSON, 1 otherwise. Prints error reason to stdout.
check_json_syntax() {
    local file="$1"
    python3 - "$file" <<'PYEOF' 2>&1
import sys, json
try:
    with open(sys.argv[1]) as f:
        json.load(f)
except json.JSONDecodeError as e:
    print(str(e)); sys.exit(1)
PYEOF
}

# Parse x-casaos root block from a compose YAML. Writes fields to stdout as
# KEY=VALUE pairs (one per line, suitable for eval or grep).
parse_xcasaos() {
    local file="$1"
    python3 - "$file" <<'PYEOF' 2>&1
import sys, yaml, json

try:
    with open(sys.argv[1]) as f:
        doc = yaml.safe_load(f)
except Exception as e:
    print(f"PARSE_ERROR={e}"); sys.exit(0)

# Accept both x-casaos and x-6dainas
xcasaos = doc.get("x-casaos") or doc.get("x-6dainas") or {}
if not xcasaos:
    print("XCASAOS_MISSING=1"); sys.exit(0)

for key, val in xcasaos.items():
    if val is None:
        print(f"FIELD_{key.upper()}=")
    elif isinstance(val, (dict, list)):
        print(f"FIELD_{key.upper()}=PRESENT")
    else:
        safe = str(val).replace('\n', ' ').replace("'", "")
        print(f"FIELD_{key.upper()}={safe}")
PYEOF
}

# Extract all published port numbers from a compose YAML.
parse_ports() {
    local file="$1"
    python3 - "$file" <<'PYEOF' 2>&1
import sys, yaml

try:
    with open(sys.argv[1]) as f:
        doc = yaml.safe_load(f)
except Exception:
    sys.exit(0)

services = doc.get("services") or {}
for svc_name, svc in services.items():
    if not svc: continue
    for p in (svc.get("ports") or []):
        if isinstance(p, dict):
            pub = str(p.get("published", "") or p.get("target", ""))
        else:
            pub = str(p).split(":")[0] if ":" in str(p) else str(p)
        pub = pub.strip().split("-")[0]  # handle ranges: take first port
        if pub.isdigit():
            print(pub)
PYEOF
}

# ── Counters and tracking ─────────────────────────────────────────────────────
TOTAL=0; N_PASS=0; N_FAIL=0; N_WARN=0
declare -A SEEN_SLUGS   # slug → folder
declare -A SEEN_PORTS   # port → "slug:port"
BROKEN_APPS=()
WARNED_APPS=()

# JSON accumulator
JSON_APPS="$TMPDIR_WORK/apps.json"
printf '{}' > "$JSON_APPS"

# ── Per-app validation ────────────────────────────────────────────────────────
validate_app() {
    local folder="$1"
    local dir="$APPS_DIR/$folder"
    local app_pass=0 app_fail=0 app_warn=0
    local -a fail_msgs=() warn_msgs=()

    ((TOTAL++)) || true
    log_sect "$folder"

    # ── 1. Folder name format ────────────────────────────────────────────────
    if echo "$folder" | grep -q '[A-Z]'; then
        fail_msgs+=("uppercase letters in folder name"); ((app_fail++)) || true
    fi
    if ! echo "$folder" | grep -qE '^[a-z0-9][a-z0-9_-]*$'; then
        fail_msgs+=("invalid characters in folder name (allowed: a-z 0-9 - _)"); ((app_fail++)) || true
    fi

    # ── 2. Compose file must be docker-compose.yml ────────────────────────────
    if [[ ! -f "$dir/$COMPOSE_FILENAME" ]]; then
        if [[ -f "$dir/docker-compose.yaml" || -f "$dir/compose.yml" || -f "$dir/compose.yaml" ]]; then
            fail_msgs+=("wrong compose filename (must be docker-compose.yml)"); ((app_fail++)) || true
        else
            fail_msgs+=("missing docker-compose.yml"); ((app_fail++)) || true
        fi
        # Can't do further YAML checks — record and return
        log_fail "[$folder] FAIL — missing/misnamed docker-compose.yml"
        BROKEN_APPS+=("$folder")
        ((N_FAIL++)) || true
        record_json "$folder" "fail" "missing docker-compose.yml" "$app_fail" "$app_warn"
        return
    fi
    ((app_pass++)) || true

    local compose="$dir/$COMPOSE_FILENAME"

    # ── 3. YAML syntax ────────────────────────────────────────────────────────
    if $YAML_CHECK; then
        local yaml_err
        if ! yaml_err=$(check_yaml_syntax "$compose" 2>&1); then
            fail_msgs+=("invalid YAML syntax: $yaml_err")
            ((app_fail++)) || true
            log_fail "[$folder] FAIL — invalid YAML: $yaml_err"
            BROKEN_APPS+=("$folder")
            ((N_FAIL++)) || true
            record_json "$folder" "fail" "invalid YAML" "$app_fail" "$app_warn"
            return
        else
            log_pass "[$folder] YAML syntax OK"
            ((app_pass++)) || true
        fi
    fi

    # ── 4. name: field matches folder ────────────────────────────────────────
    local yml_name
    yml_name=$(grep -m1 '^name:' "$compose" | awk '{print $2}' | tr -d '"'"'" | tr -d '\r')
    if [[ -z "$yml_name" ]]; then
        fail_msgs+=("missing 'name:' field in compose file"); ((app_fail++)) || true
    elif [[ "$yml_name" != "$folder" ]]; then
        fail_msgs+=("slug mismatch: folder='$folder' but name: '$yml_name'"); ((app_fail++)) || true
    else
        log_pass "[$folder] name: '$yml_name' matches folder"
        ((app_pass++)) || true
    fi

    local slug="${yml_name:-$folder}"

    # ── 5. Duplicate slug ─────────────────────────────────────────────────────
    if [[ -n "${SEEN_SLUGS[$slug]+x}" ]]; then
        fail_msgs+=("duplicate slug '$slug' — already used by '${SEEN_SLUGS[$slug]}'")
        ((app_fail++)) || true
    else
        SEEN_SLUGS["$slug"]="$folder"
        log_pass "[$folder] Slug '$slug' unique"
        ((app_pass++)) || true
    fi

    # ── 6. x-casaos metadata ──────────────────────────────────────────────────
    local xcasaos_fields
    xcasaos_fields=$(parse_xcasaos "$compose")

    if echo "$xcasaos_fields" | grep -q "XCASAOS_MISSING=1"; then
        fail_msgs+=("missing x-casaos/x-6dainas extension block"); ((app_fail++)) || true
    elif echo "$xcasaos_fields" | grep -q "PARSE_ERROR="; then
        warn_msgs+=("could not parse x-casaos block (YAML error)"); ((app_warn++)) || true
    else
        for field in "${REQUIRED_ROOT_FIELDS[@]}"; do
            local key="FIELD_${field^^}"
            if ! echo "$xcasaos_fields" | grep -q "^${key}=.\+"; then
                warn_msgs+=("x-casaos missing or empty field: $field"); ((app_warn++)) || true
            else
                ((app_pass++)) || true
            fi
        done
    fi

    # ── 7. Icon check ─────────────────────────────────────────────────────────
    if [[ ! -f "$dir/icon.png" && ! -f "$dir/icon.jpg" && ! -f "$dir/icon.webp" ]]; then
        warn_msgs+=("missing local icon (icon.png / icon.jpg / icon.webp)"); ((app_warn++)) || true
    else
        log_pass "[$folder] Local icon found"
        ((app_pass++)) || true
    fi

    # ── 8. At least one screenshot ────────────────────────────────────────────
    local screenshot_count
    screenshot_count=$(find "$dir" -maxdepth 1 \( -name "screenshot*.png" -o -name "screenshot*.jpg" \) 2>/dev/null | wc -l)
    if [[ "$screenshot_count" -eq 0 ]]; then
        warn_msgs+=("no screenshots found (screenshot-N.png/jpg)"); ((app_warn++)) || true
    else
        log_pass "[$folder] $screenshot_count screenshot(s) found"
        ((app_pass++)) || true
    fi

    # ── 9. Port conflicts ─────────────────────────────────────────────────────
    while IFS= read -r port; do
        if [[ -z "$port" ]]; then continue; fi
        if [[ -n "${SEEN_PORTS[$port]+x}" ]]; then
            # Only flag cross-app conflicts; same app can bind a port on both TCP and UDP.
            if [[ "${SEEN_PORTS[$port]}" != "$slug" ]]; then
                warn_msgs+=("port $port conflicts with app '${SEEN_PORTS[$port]}'"); ((app_warn++)) || true
            fi
        else
            SEEN_PORTS["$port"]="$slug"
        fi
    done < <(parse_ports "$compose")

    # ── 10. Compose: no unsupported 'version:' top-level key ─────────────────
    if grep -qE '^version:' "$compose" 2>/dev/null; then
        warn_msgs+=("top-level 'version:' key is deprecated in Compose Spec; remove it"); ((app_warn++)) || true
    fi

    # ── 11. Volumes reference /DATA/AppData (required by 6DAiNAS) ─────────────
    if ! grep -q '/DATA/AppData' "$compose" 2>/dev/null; then
        warn_msgs+=("no /DATA/AppData volume binding found — data may not persist"); ((app_warn++)) || true
    fi

    # ── 12. restart: policy must be set ──────────────────────────────────────
    if ! grep -q 'restart:' "$compose" 2>/dev/null; then
        warn_msgs+=("no 'restart:' policy found — containers won't auto-restart"); ((app_warn++)) || true
    fi

    # ── 13. No deprecated 'links:' key ───────────────────────────────────────
    if grep -qE '^\s+links:' "$compose" 2>/dev/null; then
        warn_msgs+=("deprecated 'links:' key found — use Docker networks instead"); ((app_warn++)) || true
    fi

    # ── Summary per app ───────────────────────────────────────────────────────
    for msg in "${fail_msgs[@]+"${fail_msgs[@]}"}"; do log_fail "[$folder] $msg"; done
    for msg in "${warn_msgs[@]+"${warn_msgs[@]}"}"; do log_warn "[$folder] $msg"; done

    local status="pass"
    if [[ $app_fail -gt 0 ]]; then
        status="fail"; ((N_FAIL++)) || true; BROKEN_APPS+=("$slug")
    elif [[ $app_warn -gt 0 ]] && $STRICT; then
        status="fail"; ((N_FAIL++)) || true; BROKEN_APPS+=("$slug")
    elif [[ $app_warn -gt 0 ]]; then
        status="warn"; ((N_WARN++)) || true; WARNED_APPS+=("$slug")
    else
        ((N_PASS++)) || true
    fi

    record_json "$slug" "$status" \
        "$(IFS=';'; echo "${fail_msgs[*]+"${fail_msgs[*]}"}" )" \
        "$app_fail" "$app_warn"

    if [[ "$status" == "pass" ]]; then log_pass "[$slug] ALL CHECKS PASSED"; fi
}

# Write one app entry into the JSON accumulator
record_json() {
    local slug="$1" status="$2" fails="$3" nfail="$4" nwarn="$5"
    python3 - "$JSON_APPS" "$slug" "$status" "$fails" "$nfail" "$nwarn" <<'PYEOF'
import sys, json
fname, slug, status, fails, nfail, nwarn = sys.argv[1:]
with open(fname) as f:
    data = json.load(f)
data[slug] = {
    "status": status,
    "failures": nfail,
    "warnings": nwarn,
    "fail_details": [x for x in fails.split(";") if x],
}
with open(fname, "w") as f:
    json.dump(data, f, indent=2)
PYEOF
}

# ── Main loop ─────────────────────────────────────────────────────────────────
printf "\n${BOLD}══ 6DAiNAS-OS AppStore Validator ════════════════════════════════${NC}\n"
printf "   Apps dir : %s\n" "$APPS_DIR"
printf "   YAML     : %s\n" "$($YAML_CHECK && echo 'enabled' || echo 'disabled (install pyyaml)')"
printf "   Strict   : %s\n\n" "$($STRICT && echo 'yes' || echo 'no')"

for dir in "$APPS_DIR"/*/; do
    [[ -d "$dir" ]] || continue
    validate_app "$(basename "$dir")"
done

# ── Generate reports ──────────────────────────────────────────────────────────

# broken-apps.txt
printf '%s\n' "${BROKEN_APPS[@]+"${BROKEN_APPS[@]}"}" \
    > "$REPORTS_DIR/broken-apps.txt"

# warnings.txt
printf '%s\n' "${WARNED_APPS[@]+"${WARNED_APPS[@]}"}" \
    > "$REPORTS_DIR/warnings.txt"

# compatibility-matrix.json
python3 - "$JSON_APPS" "$TOTAL" "$N_PASS" "$N_FAIL" "$N_WARN" \
    > "$REPORTS_DIR/compatibility-matrix.json" <<'PYEOF'
import sys, json
from datetime import datetime, timezone

fname, total, passed, failed, warned = sys.argv[1:]
with open(fname) as f:
    apps = json.load(f)

out = {
    "generated": datetime.now(timezone.utc).isoformat(),
    "summary": {
        "total":   int(total),
        "passed":  int(passed),
        "failed":  int(failed),
        "warned":  int(warned),
    },
    "apps": apps,
}
print(json.dumps(out, indent=2))
PYEOF

# validation-report.txt
{
    printf '6DAiNAS-OS AppStore Validation Report\n'
    printf 'Generated: %s\n\n' "$(date -u)"
    printf 'Summary\n'
    printf '  Total   : %d\n' "$TOTAL"
    printf '  Passed  : %d\n' "$N_PASS"
    printf '  Failed  : %d\n' "$N_FAIL"
    printf '  Warned  : %d\n\n' "$N_WARN"
    if [[ ${#BROKEN_APPS[@]} -gt 0 ]]; then
        printf 'FAILED APPS (%d)\n' "${#BROKEN_APPS[@]}"
        printf '  %s\n' "${BROKEN_APPS[@]}"
        printf '\n'
    fi
    if [[ ${#WARNED_APPS[@]} -gt 0 ]]; then
        printf 'WARNING APPS (%d)\n' "${#WARNED_APPS[@]}"
        printf '  %s\n' "${WARNED_APPS[@]}"
        printf '\n'
    fi
    printf 'See reports/compatibility-matrix.json for full details.\n'
} > "$REPORTS_DIR/validation-report.txt"

# ── Print summary ─────────────────────────────────────────────────────────────
printf "\n${BOLD}── Validation Summary ───────────────────────────────────────────${NC}\n"
printf "   ${GREEN}Passed${NC}  : %d\n" "$N_PASS"
printf "   ${RED}Failed${NC}  : %d\n" "$N_FAIL"
printf "   ${YELLOW}Warned${NC}  : %d\n" "$N_WARN"
printf "   Total   : %d\n" "$TOTAL"
printf "\n   Reports written to: %s/\n\n" "$REPORTS_DIR"

[[ $N_FAIL -eq 0 ]] \
    && { printf "${GREEN}✓ All apps valid.${NC}\n\n"; exit 0; } \
    || { printf "${RED}✗ %d app(s) failed validation.${NC}\n\n" "$N_FAIL"; exit 1; }
