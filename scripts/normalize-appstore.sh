#!/usr/bin/env bash
# normalize-appstore.sh — 6DAiNAS-OS AppStore Normalization Engine
#
# Scans appstore/Apps/, detects structural issues, and optionally fixes them.
# Generates:
#   reports/normalization-report.txt
#   cache/slug-map.json
#
# Usage:
#   ./scripts/normalize-appstore.sh [--fix] [--dry-run] [--apps-dir PATH]
#
# Flags:
#   --fix        Apply all safe automatic fixes (default: report only)
#   --dry-run    Print what would change without modifying anything (overrides --fix)
#   --apps-dir   Override the path to the Apps/ directory
#
# Exit codes:
#   0  No issues found (or --fix resolved all issues)
#   1  Issues remain after processing

set -Eeuo pipefail

# ── Constants ─────────────────────────────────────────────────────────────────
readonly SCRIPT_NAME="$(basename "$0")"
readonly SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
readonly REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
readonly APPSTORE_DIR="$REPO_ROOT/appstore"
readonly REPORTS_DIR="$REPO_ROOT/reports"
readonly CACHE_DIR="$REPO_ROOT/cache"
readonly COMPOSE_FILENAME="docker-compose.yml"

# ── Colours ───────────────────────────────────────────────────────────────────
if [[ -t 1 ]]; then
    RED='\033[0;31m'; GREEN='\033[0;32m'; YELLOW='\033[1;33m'
    CYAN='\033[0;36m'; BOLD='\033[1m'; NC='\033[0m'
else
    RED=''; GREEN=''; YELLOW=''; CYAN=''; BOLD=''; NC=''
fi

# ── Logging ───────────────────────────────────────────────────────────────────
log_info()  { printf "${CYAN}[INFO]${NC}  %s\n" "$*"; }
log_ok()    { printf "${GREEN}[OK]${NC}    %s\n" "$*"; }
log_warn()  { printf "${YELLOW}[WARN]${NC}  %s\n" "$*" >&2; }
log_err()   { printf "${RED}[FAIL]${NC}  %s\n" "$*" >&2; }
log_fix()   { printf "${GREEN}[FIX]${NC}   %s\n" "$*"; }

# ── Trap & cleanup ────────────────────────────────────────────────────────────
TMPFILE=""
cleanup() {
    if [[ -n "$TMPFILE" && -f "$TMPFILE" ]]; then rm -f "$TMPFILE"; fi
}
trap cleanup EXIT
trap 'log_err "Interrupted"; exit 130' INT TERM

# ── CLI parsing ───────────────────────────────────────────────────────────────
FIX=false
DRY_RUN=false
APPS_DIR=""

while [[ $# -gt 0 ]]; do
    case "$1" in
        --fix)      FIX=true ;;
        --dry-run)  DRY_RUN=true; FIX=false ;;
        --apps-dir) shift; APPS_DIR="$1" ;;
        -h|--help)
            sed -n '2,/^set -/p' "$0" | grep '^#' | sed 's/^# \?//'
            exit 0 ;;
        *) log_err "Unknown option: $1"; exit 2 ;;
    esac
    shift
done

if [[ -z "$APPS_DIR" ]]; then APPS_DIR="$APPSTORE_DIR/Apps"; fi

# ── Preflight ────────────────────────────────────────────────────────────────
if [[ ! -d "$APPS_DIR" ]]; then
    log_err "Apps directory not found: $APPS_DIR"
    exit 1
fi

mkdir -p "$REPORTS_DIR" "$CACHE_DIR"
REPORT_FILE="$REPORTS_DIR/normalization-report.txt"
SLUG_MAP_FILE="$CACHE_DIR/slug-map.json"
TMPFILE="$(mktemp)"

# ── Slug generation engine ────────────────────────────────────────────────────
# Generates a CasaOS-compatible slug from an arbitrary app name.
# The authoritative slug is always the compose file's 'name:' field.
# This function is a fallback for apps that lack a 'name:' field.
#
# Algorithm (mirrors CasaOS upstream behavior):
#   1. Lowercase
#   2. Replace spaces and underscores with hyphens
#   3. Remove all characters except [a-z0-9-]
#   4. Collapse consecutive hyphens
#   5. Strip leading/trailing hyphens
slugify() {
    local input="$1"
    echo "$input" \
        | tr '[:upper:]' '[:lower:]' \
        | tr '_ ' '--' \
        | sed 's/[^a-z0-9-]//g' \
        | sed 's/--*/-/g' \
        | sed 's/^-\+//; s/-\+$//'
}

# Read the 'name:' field from a compose file, stripping CRLF.
compose_name() {
    local file="$1"
    grep -m1 '^name:' "$file" 2>/dev/null \
        | awk '{print $2}' \
        | tr -d '"'"'" \
        | tr -d '\r'
}

# ── Counters ──────────────────────────────────────────────────────────────────
TOTAL=0; ISSUES=0; FIXED=0; SKIPPED=0
declare -A SEEN_SLUGS  # slug → first folder that claimed it

# ── Per-app normalization ─────────────────────────────────────────────────────
process_app() {
    local folder="$1"
    local dir="$APPS_DIR/$folder"
    local app_issues=0

    ((TOTAL++)) || true

    # ── A. Find compose file (accept .yml or .yaml, prefer .yml) ──────────────
    local compose=""
    if   [[ -f "$dir/$COMPOSE_FILENAME" ]];           then compose="$dir/$COMPOSE_FILENAME"
    elif [[ -f "$dir/docker-compose.yaml" ]];         then compose="$dir/docker-compose.yaml"
    elif [[ -f "$dir/compose.yml" ]];                 then compose="$dir/compose.yml"
    elif [[ -f "$dir/compose.yaml" ]];                then compose="$dir/compose.yaml"
    else
        log_err "[$folder] No compose file found — skipping"
        ((ISSUES++)) || true; ((SKIPPED++)) || true
        echo "SKIP|$folder|no-compose-file" >> "$TMPFILE"
        return
    fi

    local compose_base; compose_base="$(basename "$compose")"

    # ── B. Fix CRLF in compose file ───────────────────────────────────────────
    if file "$compose" 2>/dev/null | grep -qi "CRLF"; then
        ((app_issues++)) || true
        if $FIX && ! $DRY_RUN; then
            sed -i 's/\r//' "$compose"
            log_fix "[$folder] Fixed CRLF → LF in $compose_base"
            ((FIXED++)) || true
        elif $DRY_RUN; then
            log_warn "[$folder] CRLF line endings in $compose_base (would fix)"
        else
            log_warn "[$folder] CRLF line endings in $compose_base (run --fix to repair)"
        fi
    fi

    # ── C. Rename compose file to canonical name ───────────────────────────────
    if [[ "$compose_base" != "$COMPOSE_FILENAME" ]]; then
        ((app_issues++)) || true
        local new_compose="$dir/$COMPOSE_FILENAME"
        if $FIX && ! $DRY_RUN; then
            git -C "$REPO_ROOT" mv "$compose" "$new_compose" 2>/dev/null \
                || mv "$compose" "$new_compose"
            log_fix "[$folder] Renamed $compose_base → $COMPOSE_FILENAME"
            compose="$new_compose"
            ((FIXED++)) || true
        elif $DRY_RUN; then
            log_warn "[$folder] Wrong compose filename: $compose_base → $COMPOSE_FILENAME (would rename)"
        else
            log_warn "[$folder] Wrong compose filename: $compose_base (run --fix to rename)"
        fi
    fi

    # ── D. Get canonical slug ─────────────────────────────────────────────────
    local slug
    slug="$(compose_name "$compose")"

    if [[ -z "$slug" ]]; then
        slug="$(slugify "$folder")"
        ((app_issues++)) || true
        log_warn "[$folder] Missing 'name:' field — derived slug: $slug"
        echo "WARN|$folder|missing-name-field|derived=$slug" >> "$TMPFILE"
    fi

    # ── E. Check slug uniqueness ──────────────────────────────────────────────
    if [[ -n "${SEEN_SLUGS[$slug]+x}" ]]; then
        log_err "[$folder] Duplicate slug '$slug' — already claimed by '${SEEN_SLUGS[$slug]}'"
        ((ISSUES++)) || true
        echo "FAIL|$folder|duplicate-slug|$slug|${SEEN_SLUGS[$slug]}" >> "$TMPFILE"
        return
    fi
    SEEN_SLUGS["$slug"]="$folder"

    # ── F. Validate folder name ───────────────────────────────────────────────
    local has_uppercase=false has_invalid=false
    if echo "$folder" | grep -q '[A-Z]'; then has_uppercase=true; fi
    if echo "$folder" | grep -qvE '^[a-z0-9][a-z0-9_-]*$'; then has_invalid=true; fi

    if $has_uppercase || $has_invalid; then
        ((app_issues++)) || true
        if [[ "$folder" != "$slug" ]]; then
            if $FIX && ! $DRY_RUN; then
                if [[ ! -e "$APPS_DIR/$slug" ]]; then
                    git -C "$REPO_ROOT" mv "$APPS_DIR/$folder" "$APPS_DIR/$slug" 2>/dev/null \
                        || mv "$APPS_DIR/$folder" "$APPS_DIR/$slug"
                    log_fix "[$folder] Renamed folder → $slug"
                    ((FIXED++)) || true
                else
                    log_err "[$folder] Cannot rename to '$slug' — target already exists"
                    ((ISSUES++)) || true
                    echo "FAIL|$folder|rename-collision|target=$slug" >> "$TMPFILE"
                    return
                fi
            elif $DRY_RUN; then
                log_warn "[$folder] Folder name should be '$slug' (would rename)"
            else
                log_warn "[$folder] Folder name '$folder' should be '$slug'"
                ((ISSUES++)) || true
            fi
        fi
    fi

    # ── G. Folder/slug consistency ────────────────────────────────────────────
    local final_folder="${folder}"
    ($FIX && ! $DRY_RUN) && final_folder="$slug"

    if [[ "$final_folder" != "$slug" ]]; then
        ((app_issues++)) || true
        log_err "[$folder] Folder/slug mismatch: folder='$folder' but name: '$slug'"
        echo "FAIL|$folder|slug-mismatch|folder=$folder|name=$slug" >> "$TMPFILE"
    fi

    # ── H. Record in slug map ─────────────────────────────────────────────────
    echo "SLUG|$slug|$folder|$compose_base" >> "$TMPFILE"

    if [[ $app_issues -eq 0 ]]; then
        log_ok "[$slug]"
        echo "OK|$slug" >> "$TMPFILE"
    else
        ((ISSUES++)) || true
    fi
}

# ── Main loop ─────────────────────────────────────────────────────────────────
printf "\n${BOLD}══ 6DAiNAS-OS AppStore Normalizer ══════════════════════════════${NC}\n"
printf "   Apps dir : %s\n" "$APPS_DIR"
printf "   Mode     : %s\n\n" "$( $DRY_RUN && echo 'dry-run' || ($FIX && echo 'fix' || echo 'report-only') )"

for dir in "$APPS_DIR"/*/; do
    [[ -d "$dir" ]] || continue
    process_app "$(basename "$dir")"
done

# ── Generate slug-map.json ────────────────────────────────────────────────────
{
    printf '{\n  "generated": "%s",\n  "total": %d,\n  "slugs": {\n' \
        "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$TOTAL"
    first=true
    while IFS='|' read -r type slug folder compose_base; do
        [[ "$type" == "SLUG" ]] || continue
        $first || printf ',\n'
        printf '    "%s": { "folder": "%s", "compose": "%s" }' \
            "$slug" "$folder" "$compose_base"
        first=false
    done < "$TMPFILE"
    printf '\n  }\n}\n'
} > "$SLUG_MAP_FILE"

# ── Generate normalization-report.txt ─────────────────────────────────────────
{
    printf '6DAiNAS-OS AppStore Normalization Report\n'
    printf 'Generated: %s\n' "$(date -u)"
    printf 'Apps dir : %s\n' "$APPS_DIR"
    printf 'Mode     : %s\n\n' "$( $DRY_RUN && echo 'dry-run' || ($FIX && echo 'fix' || echo 'report-only') )"
    printf '%-40s  %-8s  %s\n' 'SLUG' 'STATUS' 'DETAIL'
    printf '%.0s─' {1..80}; printf '\n'
    while IFS='|' read -r type rest; do
        case "$type" in
            OK)   printf '%-40s  %-8s\n' "${rest}" 'OK' ;;
            FAIL) IFS='|' read -r slug detail <<< "$rest"
                  printf '%-40s  %-8s  %s\n' "$slug" 'FAIL' "$detail" ;;
            WARN) IFS='|' read -r slug detail <<< "$rest"
                  printf '%-40s  %-8s  %s\n' "$slug" 'WARN' "$detail" ;;
            SKIP) IFS='|' read -r slug detail <<< "$rest"
                  printf '%-40s  %-8s  %s\n' "$slug" 'SKIP' "$detail" ;;
        esac
    done < "$TMPFILE"
    printf '\n'
    printf 'Total  : %d\n' "$TOTAL"
    printf 'Issues : %d\n' "$ISSUES"
    printf 'Fixed  : %d\n' "$FIXED"
    printf 'Skipped: %d\n' "$SKIPPED"
} > "$REPORT_FILE"

# ── Summary ───────────────────────────────────────────────────────────────────
printf "\n${BOLD}── Summary ─────────────────────────────────────────────────────${NC}\n"
printf "   Total   : %d\n" "$TOTAL"
printf "   Issues  : %d\n" "$ISSUES"
printf "   Fixed   : %d\n" "$FIXED"
printf "   Skipped : %d\n" "$SKIPPED"
printf "\n   Report  : %s\n" "$REPORT_FILE"
printf "   Slug map: %s\n\n" "$SLUG_MAP_FILE"

[[ $ISSUES -eq 0 ]] && { log_ok "All apps normalized."; exit 0; } \
    || { log_err "$ISSUES issue(s) found. Run --fix to auto-repair."; exit 1; }
