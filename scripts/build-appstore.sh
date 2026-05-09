#!/usr/bin/env bash
# build-appstore.sh — 6DAiNAS-OS Deterministic AppStore ZIP Builder
#
# Produces a reproducible, validated ZIP ready for release or CDN deployment.
# Compatible with the CasaOS appstore sysroot structure.
#
# Outputs (in dist/appstore/):
#   dist/appstore/linux-all-appstore-{VERSION}.zip
#   dist/appstore/linux-all-appstore-{VERSION}.zip.sha256
#   dist/appstore/manifest.json
#   dist/appstore/release-report.txt
#
# Usage:
#   ./scripts/build-appstore.sh [OPTIONS]
#
# Options:
#   --version TAG       Release tag (default: git describe or 'dev')
#   --no-validate       Skip validation step (dangerous, CI use only)
#   --output-dir PATH   Override dist/appstore/ output directory
#   --yml-only          Strip images/screenshots, include only .yml + JSON
#   --strict            Fail on validation warnings too
#
# The ZIP preserves the CasaOS sysroot layout:
#   sysroot/var/lib/casaos/appstore/default.new/
#     Apps/
#       {slug}/docker-compose.yml
#     category-list.json
#     featured-apps.json
#     recommend-list.json

set -Eeuo pipefail

# ── Constants ─────────────────────────────────────────────────────────────────
readonly SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
readonly REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
readonly APPSTORE_DIR="$REPO_ROOT/appstore"
readonly APPS_DIR="$APPSTORE_DIR/Apps"
readonly REPORTS_DIR="$REPO_ROOT/reports"
readonly SYSROOT_PATH="sysroot/var/lib/casaos/appstore/default.new"

# Reproducible epoch: use git commit time if available, else 2024-01-01 00:00 UTC
SOURCE_DATE_EPOCH="${SOURCE_DATE_EPOCH:-$(git -C "$REPO_ROOT" log -1 --format='%ct' 2>/dev/null || echo 1704067200)}"

# ── Colours ───────────────────────────────────────────────────────────────────
if [[ -t 1 ]]; then
    RED='\033[0;31m'; GREEN='\033[0;32m'; YELLOW='\033[1;33m'
    CYAN='\033[0;36m'; BOLD='\033[1m'; NC='\033[0m'
else
    RED=''; GREEN=''; YELLOW=''; CYAN=''; BOLD=''; NC=''
fi

log_info() { printf "${CYAN}[INFO]${NC}  %s\n" "$*"; }
log_ok()   { printf "${GREEN}[ OK ]${NC}  %s\n" "$*"; }
log_warn() { printf "${YELLOW}[WARN]${NC}  %s\n" "$*" >&2; }
log_err()  { printf "${RED}[FAIL]${NC}  %s\n" "$*" >&2; }
log_step() { printf "\n${BOLD}── %s${NC}\n" "$*"; }

# ── Trap & cleanup ────────────────────────────────────────────────────────────
BUILD_TMPDIR=""
cleanup() {
    if [[ -n "$BUILD_TMPDIR" && -d "$BUILD_TMPDIR" ]]; then rm -rf "$BUILD_TMPDIR"; fi
}
trap cleanup EXIT
trap 'log_err "Build interrupted"; exit 130' INT TERM

# ── CLI ───────────────────────────────────────────────────────────────────────
VERSION=""
NO_VALIDATE=false
OUTPUT_DIR=""
YML_ONLY=false
STRICT=""

while [[ $# -gt 0 ]]; do
    case "$1" in
        --version)    shift; VERSION="$1" ;;
        --no-validate) NO_VALIDATE=true ;;
        --output-dir)  shift; OUTPUT_DIR="$1" ;;
        --yml-only)    YML_ONLY=true ;;
        --strict)      STRICT="--strict" ;;
        -h|--help)     sed -n '2,/^set -/p' "$0" | grep '^#' | sed 's/^# \?//'; exit 0 ;;
        *)             log_err "Unknown option: $1"; exit 2 ;;
    esac
    shift
done

# Resolve version
if [[ -z "$VERSION" ]]; then
    VERSION="$(git -C "$REPO_ROOT" describe --tags --always --dirty 2>/dev/null || echo 'dev')"
fi

# Resolve output dir
if [[ -z "$OUTPUT_DIR" ]]; then
    OUTPUT_DIR="$REPO_ROOT/dist/appstore"
fi

ZIP_NAME="linux-all-appstore-${VERSION}.zip"
ZIP_OUT="$OUTPUT_DIR/$ZIP_NAME"

# ── Dependency checks ─────────────────────────────────────────────────────────
for cmd in zip sha256sum python3; do
    if ! command -v "$cmd" &>/dev/null; then
        log_err "Required tool not found: $cmd"
        exit 1
    fi
done

# ── Step 1: Validate ──────────────────────────────────────────────────────────
log_step "Step 1/5 — Validation"

if $NO_VALIDATE; then
    log_warn "Validation skipped (--no-validate). This is dangerous for production builds."
else
    mkdir -p "$REPORTS_DIR"
    if ! "$SCRIPT_DIR/validate-appstore.sh" ${STRICT:+"$STRICT"} \
            --apps-dir "$APPS_DIR" 2>&1; then
        log_err "Validation failed — aborting build. Fix issues or use --no-validate."
        exit 1
    fi
    log_ok "Validation passed"
fi

# ── Step 2: Prepare build tree ────────────────────────────────────────────────
log_step "Step 2/5 — Preparing build tree"

BUILD_TMPDIR="$(mktemp -d)"
SYSROOT_ABS="$BUILD_TMPDIR/$SYSROOT_PATH"
mkdir -p "$SYSROOT_ABS/Apps"

APP_COUNT=0

for dir in "$APPS_DIR"/*/; do
    [[ -d "$dir" ]] || continue
    slug="$(basename "$dir")"
    compose="$dir/$( [[ -f "$dir/docker-compose.yml" ]] && echo 'docker-compose.yml' || echo 'docker-compose.yaml' )"
    [[ -f "$compose" ]] || continue

    dest="$SYSROOT_ABS/Apps/$slug"
    mkdir -p "$dest"

    if $YML_ONLY; then
        # Compose only — icons/screenshots served from CDN
        cp "$compose" "$dest/docker-compose.yml"
    else
        # Full copy (all files in app dir)
        cp -r "$dir/." "$dest/"
        # Ensure canonical compose name
        if [[ -f "$dest/docker-compose.yaml" && ! -f "$dest/docker-compose.yml" ]]; then
            mv "$dest/docker-compose.yaml" "$dest/docker-compose.yml"
        fi
    fi

    log_info "  Staged: $slug"
    ((APP_COUNT++)) || true
done

log_ok "Staged $APP_COUNT apps"

# Copy catalog metadata files
for f in category-list.json featured-apps.json recommend-list.json; do
    src="$APPSTORE_DIR/$f"
    if [[ -f "$src" ]]; then cp "$src" "$SYSROOT_ABS/$f"; else log_warn "Missing: $f"; fi
done

# ── Step 3: Set deterministic timestamps ─────────────────────────────────────
log_step "Step 3/5 — Setting reproducible timestamps"

# Convert SOURCE_DATE_EPOCH to touch-compatible format: YYYYMMDDHHmm.SS
TS_FMT="$(date -u -d "@${SOURCE_DATE_EPOCH}" '+%Y%m%d%H%M.%S' 2>/dev/null \
    || date -u -r "${SOURCE_DATE_EPOCH}" '+%Y%m%d%H%M.%S' 2>/dev/null \
    || echo '202401010000.00')"

find "$BUILD_TMPDIR" -exec touch -t "$TS_FMT" {} \; 2>/dev/null || true
log_ok "Timestamps set to epoch $SOURCE_DATE_EPOCH ($TS_FMT)"

# ── Step 4: Build deterministic ZIP ───────────────────────────────────────────
log_step "Step 4/5 — Building ZIP"

mkdir -p "$OUTPUT_DIR"

# Remove old ZIP if present
if [[ -f "$ZIP_OUT" ]]; then rm -f "$ZIP_OUT"; fi

# Deterministic ZIP: sort file list, strip extra attributes (-X)
pushd "$BUILD_TMPDIR" > /dev/null
find . -type f -o -type l | sort | \
    TZ=UTC0 zip -X -@ "$ZIP_OUT" > /dev/null
popd > /dev/null

ZIP_SIZE="$(du -sh "$ZIP_OUT" | cut -f1)"
log_ok "ZIP: $ZIP_OUT ($ZIP_SIZE)"

# ── Step 5: Checksums, manifest, report ───────────────────────────────────────
log_step "Step 5/5 — Checksums and manifest"

# SHA256
sha256sum "$ZIP_OUT" | awk '{print $1}' > "${ZIP_OUT}.sha256"
SHA256="$(cat "${ZIP_OUT}.sha256")"
log_ok "SHA256: $SHA256"

# manifest.json
python3 - "$APPS_DIR" "$OUTPUT_DIR/manifest.json" \
    "$VERSION" "$APP_COUNT" "$SHA256" "$ZIP_NAME" \
    "$(date -u +%Y-%m-%dT%H:%M:%SZ)" <<'PYEOF'
import sys, json, os, yaml

apps_dir, out_file, version, app_count, sha256, zip_name, generated = sys.argv[1:]
apps = {}

for slug in sorted(os.listdir(apps_dir)):
    compose = os.path.join(apps_dir, slug, "docker-compose.yml")
    if not os.path.isfile(compose):
        continue
    try:
        with open(compose) as f:
            doc = yaml.safe_load(f)
        xcasaos = doc.get("x-casaos") or doc.get("x-6dainas") or {}
        apps[slug] = {
            "id":          slug,
            "category":    xcasaos.get("category", ""),
            "author":      xcasaos.get("author", ""),
            "developer":   xcasaos.get("developer", ""),
            "icon":        xcasaos.get("icon", ""),
            "title":       (xcasaos.get("title") or {}).get("en_us", ""),
            "architectures": xcasaos.get("architectures", []),
        }
    except Exception:
        apps[slug] = {"id": slug}

manifest = {
    "generated":  generated,
    "version":    version,
    "zip":        zip_name,
    "sha256":     sha256,
    "total_apps": int(app_count),
    "apps":       apps,
}
with open(out_file, "w") as f:
    json.dump(manifest, f, indent=2)
print(f"Manifest written: {out_file}")
PYEOF

# release-report.txt
{
    printf '6DAiNAS-OS AppStore Release Report\n'
    printf '%.0s─' {1..50}; printf '\n'
    printf 'Version    : %s\n' "$VERSION"
    printf 'Generated  : %s\n' "$(date -u)"
    printf 'Apps       : %d\n' "$APP_COUNT"
    printf 'Mode       : %s\n' "$($YML_ONLY && echo 'yml-only' || echo 'full')"
    printf 'Validated  : %s\n' "$($NO_VALIDATE && echo 'NO (--no-validate)' || echo 'yes')"
    printf '\nArtifacts\n'
    printf '  ZIP      : %s\n' "$(basename "$ZIP_OUT") ($ZIP_SIZE)"
    printf '  SHA256   : %s\n' "$SHA256"
    printf '  Manifest : manifest.json\n'
} > "$OUTPUT_DIR/release-report.txt"

log_ok "Manifest  : $OUTPUT_DIR/manifest.json"
log_ok "Report    : $OUTPUT_DIR/release-report.txt"

# ── Summary ───────────────────────────────────────────────────────────────────
printf "\n${BOLD}── Build Complete ───────────────────────────────────────────────${NC}\n"
printf "   Version  : %s\n" "$VERSION"
printf "   Apps     : %d\n" "$APP_COUNT"
printf "   ZIP      : %s\n" "$ZIP_NAME"
printf "   Size     : %s\n" "$ZIP_SIZE"
printf "   SHA256   : %s\n" "$SHA256"
printf "   Output   : %s\n\n" "$OUTPUT_DIR"
