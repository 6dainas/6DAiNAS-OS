#!/usr/bin/env bash
# build-appstore.sh — 6DAiNAS-OS Deterministic AppStore ZIP Builder
#
# Produces a reproducible, validated ZIP ready for release or CDN deployment.
# Compatible with the CasaOS appstore sysroot structure.
#
# Outputs (in OUTPUT_DIR, default dist/appstore/):
#   linux-all-appstore-{VERSION}.zip
#   linux-all-appstore-{VERSION}.zip.sha256
#   manifest.json
#   build-metrics.json
#   release-report.txt
#
# Usage:
#   ./scripts/build-appstore.sh [OPTIONS]
#
# Options:
#   --version TAG       Release tag (default: git describe or 'dev')
#   --no-validate       Skip validation step (CI use only)
#   --output-dir PATH   Override output directory (default: dist/appstore/)
#   --yml-only          Strip images/screenshots, include only .yml + JSON
#   --strict            Fail on validation warnings too
#
# ZIP sysroot layout (6DAiNAS-OS-compatible):
#   sysroot/var/lib/6dainas/appstore/default.new/
#     Apps/{slug}/docker-compose.yml
#     category-list.json
#     featured-apps.json
#     recommend-list.json
#
# SIGTERM / recursive-ZIP prevention:
#   OUTPUT_DIR is resolved to an ABSOLUTE path at startup, before any
#   directory change. A hard assertion then guarantees the ZIP output
#   path can never be inside BUILD_TMPDIR. Nested ZIPs inside the
#   staging tree are also detected and treated as fatal errors.

set -Eeuo pipefail

# ── Constants ──────────────────────────────────────────────────────────────────
readonly SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
readonly REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
readonly APPSTORE_DIR="$REPO_ROOT/appstore"
readonly APPS_DIR="$APPSTORE_DIR/Apps"
readonly REPORTS_DIR="$REPO_ROOT/reports"
readonly SYSROOT_PATH="sysroot/var/lib/6dainas/appstore/default.new"

# Capture the original working directory NOW, before any pushd or subshell.
# We use this to resolve relative --output-dir arguments to absolute paths.
readonly ORIG_DIR="$(pwd)"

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
    if [[ -n "$BUILD_TMPDIR" && -d "$BUILD_TMPDIR" ]]; then
        rm -rf "$BUILD_TMPDIR"
    fi
}
trap cleanup EXIT
trap 'log_err "Build interrupted (signal received)"; exit 130' INT TERM HUP

# ── CLI ───────────────────────────────────────────────────────────────────────
VERSION=""
NO_VALIDATE=false
OUTPUT_DIR=""
YML_ONLY=false
STRICT=""

while [[ $# -gt 0 ]]; do
    case "$1" in
        --version)     shift; VERSION="$1" ;;
        --no-validate) NO_VALIDATE=true ;;
        --output-dir)  shift; OUTPUT_DIR="$1" ;;
        --yml-only)    YML_ONLY=true ;;
        --strict)      STRICT="--strict" ;;
        -h|--help)     sed -n '2,/^set -/p' "$0" | grep '^#' | sed 's/^# \?//'; exit 0 ;;
        *)             log_err "Unknown option: $1"; exit 2 ;;
    esac
    shift
done

# ── Resolve VERSION ───────────────────────────────────────────────────────────
if [[ -z "$VERSION" ]]; then
    VERSION="$(git -C "$REPO_ROOT" describe --tags --always --dirty 2>/dev/null || echo 'dev')"
fi

# ── Resolve OUTPUT_DIR to an ABSOLUTE path ────────────────────────────────────
# CRITICAL: This MUST happen before any pushd changes the working directory.
# If OUTPUT_DIR stays relative and we later do `pushd "$BUILD_TMPDIR"`, then
# zip -@ "$ZIP_OUT" would write the ZIP INSIDE the build tree, causing the
# find pipe to feed the growing ZIP back into zip → recursive self-inclusion
# → exponential disk growth → memory exhaustion → GitHub runner SIGTERM.
if [[ -z "$OUTPUT_DIR" ]]; then
    OUTPUT_DIR="$REPO_ROOT/dist/appstore"
elif [[ "${OUTPUT_DIR:0:1}" != "/" ]]; then
    # Relative path: anchor to the original working directory
    OUTPUT_DIR="${ORIG_DIR}/${OUTPUT_DIR}"
fi

ZIP_NAME="linux-all-appstore-${VERSION}.zip"
ZIP_OUT="${OUTPUT_DIR}/${ZIP_NAME}"
SHA256_OUT="${ZIP_OUT}.sha256"

log_info "Version    : $VERSION"
log_info "Output dir : $OUTPUT_DIR"
log_info "ZIP target : $ZIP_OUT"

# ── Dependency checks ─────────────────────────────────────────────────────────
for cmd in zip unzip sha256sum python3 find stat du df; do
    if ! command -v "$cmd" &>/dev/null; then
        log_err "Required tool not found: $cmd"
        exit 1
    fi
done

# ── Step 1: Validate ──────────────────────────────────────────────────────────
log_step "Step 1/5 — Validation"

if $NO_VALIDATE; then
    log_warn "Validation skipped (--no-validate). Dangerous for production builds."
else
    mkdir -p "$REPORTS_DIR"
    if ! "$SCRIPT_DIR/validate-appstore.sh" ${STRICT:+"$STRICT"} \
            --apps-dir "$APPS_DIR" 2>&1; then
        log_err "Validation failed — aborting build. Fix issues or use --no-validate."
        exit 1
    fi
    log_ok "Validation passed"
fi

# ── Step 2: Prepare staging tree ──────────────────────────────────────────────
log_step "Step 2/5 — Preparing staging tree"

BUILD_TMPDIR="$(mktemp -d -t 6dainas-appstore-build-XXXXXX)"
SYSROOT_ABS="${BUILD_TMPDIR}/${SYSROOT_PATH}"
mkdir -p "${SYSROOT_ABS}/Apps"

# ── SAFETY: Assert ZIP output is outside the staging tree ─────────────────────
# This prevents recursive ZIP self-inclusion under all circumstances.
case "${ZIP_OUT}" in
    "${BUILD_TMPDIR}"*)
        log_err "FATAL: ZIP output (${ZIP_OUT})"
        log_err "       is inside the staging tree (${BUILD_TMPDIR})."
        log_err "       This would cause recursive self-inclusion and SIGTERM."
        log_err "       Ensure --output-dir resolves to a path outside /tmp."
        exit 1
        ;;
esac

log_info "Staging dir: ${BUILD_TMPDIR}"

APP_COUNT=0

for dir in "${APPS_DIR}"/*/; do
    if [[ ! -d "$dir" ]]; then continue; fi
    slug="$(basename "$dir")"

    # Prefer canonical .yml; fall back to .yaml
    if [[ -f "${dir}/docker-compose.yml" ]]; then
        compose="${dir}/docker-compose.yml"
    elif [[ -f "${dir}/docker-compose.yaml" ]]; then
        compose="${dir}/docker-compose.yaml"
    else
        log_warn "  [${slug}] no docker-compose file — skipping"
        continue
    fi

    dest="${SYSROOT_ABS}/Apps/${slug}"
    mkdir -p "$dest"

    if $YML_ONLY; then
        cp "$compose" "${dest}/docker-compose.yml"
    else
        cp -r "${dir}/." "${dest}/"
        # Ensure canonical compose filename
        if [[ -f "${dest}/docker-compose.yaml" && ! -f "${dest}/docker-compose.yml" ]]; then
            mv "${dest}/docker-compose.yaml" "${dest}/docker-compose.yml"
        fi
    fi

    log_info "  Staged: ${slug}"
    ((APP_COUNT++)) || true
done

log_ok "Staged ${APP_COUNT} apps"

# Copy catalog metadata files
for f in category-list.json featured-apps.json recommend-list.json; do
    src="${APPSTORE_DIR}/${f}"
    if [[ -f "$src" ]]; then
        cp "$src" "${SYSROOT_ABS}/${f}"
        log_info "  Copied: ${f}"
    else
        log_warn "  Missing catalog file: ${f}"
    fi
done

# ── Step 3: Set deterministic timestamps ──────────────────────────────────────
log_step "Step 3/5 — Setting reproducible timestamps"

TS_FMT="$(date -u -d "@${SOURCE_DATE_EPOCH}" '+%Y%m%d%H%M.%S' 2>/dev/null \
    || date -u -r "${SOURCE_DATE_EPOCH}" '+%Y%m%d%H%M.%S' 2>/dev/null \
    || echo '202401010000.00')"

# Use -exec {} + (batch) instead of \; (one-per-file) — far faster on 160 apps
find "${BUILD_TMPDIR}" -exec touch -t "${TS_FMT}" {} + 2>/dev/null || true
log_ok "Timestamps set to epoch ${SOURCE_DATE_EPOCH} (${TS_FMT})"

# ── Step 4: Diagnostics + Build deterministic ZIP ─────────────────────────────
log_step "Step 4/5 — Building ZIP"

# ── Pre-build diagnostics ─────────────────────────────────────────────────────
TOTAL_FILES="$(find "${BUILD_TMPDIR}" -type f | wc -l)"
TOTAL_SYMLINKS="$(find "${BUILD_TMPDIR}" -type l | wc -l)"
BUILD_TREE_SIZE="$(du -sh "${BUILD_TMPDIR}" 2>/dev/null | cut -f1 || echo '?')"
DISK_AVAIL="$(df -h "${OUTPUT_DIR}" 2>/dev/null | awk 'NR==2{print $4}' || df -h /tmp 2>/dev/null | awk 'NR==2{print $4}' || echo '?')"

printf "\n%s[DIAG]%s  ══ Pre-ZIP diagnostics ══════════════════════════════\n" "$BOLD" "$NC"
printf "       Staged files      : %d\n"  "$TOTAL_FILES"
printf "       Staged symlinks   : %d\n"  "$TOTAL_SYMLINKS"
printf "       Staging tree size : %s\n"  "$BUILD_TREE_SIZE"
printf "       Disk available    : %s\n"  "$DISK_AVAIL"

# Top 20 largest files in the staging tree
printf "       Top 20 largest staged files:\n"
find "${BUILD_TMPDIR}" -type f -printf "%s\t%P\n" 2>/dev/null \
    | sort -rn \
    | head -20 \
    | while IFS=$'\t' read -r size rel_path; do
          human="$(numfmt --to=iec-i --suffix=B "$size" 2>/dev/null || echo "${size}B")"
          printf "         %8s  %s\n" "$human" "$rel_path"
      done || true

# Detect any ZIP files already inside the staging tree — fatal if found
NESTED_ZIPS="$(find "${BUILD_TMPDIR}" -name "*.zip" 2>/dev/null | wc -l)"
if [[ "$NESTED_ZIPS" -gt 0 ]]; then
    log_err "FATAL: Found ${NESTED_ZIPS} ZIP file(s) inside the staging tree."
    log_err "       These would be recursively included in the output ZIP."
    find "${BUILD_TMPDIR}" -name "*.zip" | while read -r z; do
        log_err "       → ${z}"
    done
    exit 1
fi

# Detect broken or out-of-tree symlinks
if [[ "$TOTAL_SYMLINKS" -gt 0 ]]; then
    log_warn "  ${TOTAL_SYMLINKS} symlink(s) found in staging tree — stored as symlinks in ZIP"
fi

printf "%s[DIAG]%s  ══ End diagnostics ════════════════════════════════════\n\n" "$BOLD" "$NC"

# ── Create output directory ───────────────────────────────────────────────────
mkdir -p "${OUTPUT_DIR}"
if [[ -f "${ZIP_OUT}" ]]; then
    rm -f "${ZIP_OUT}"
fi

# ── Final recursion guard: OUTPUT_DIR must not be inside BUILD_TMPDIR ─────────
# (Re-checked after mkdir in case OUTPUT_DIR resolution had an edge case)
case "${ZIP_OUT}" in
    "${BUILD_TMPDIR}"*)
        log_err "FATAL: ZIP_OUT is inside BUILD_TMPDIR after mkdir — aborting."
        exit 1
        ;;
esac

# ── Deterministic ZIP creation ────────────────────────────────────────────────
# Design:
#   - Subshell cd to BUILD_TMPDIR (not pushd) — cleaner error propagation
#   - ZIP_OUT is ABSOLUTE and outside BUILD_TMPDIR (asserted above)
#   - find uses ! -name "*.zip" as belt-and-suspenders exclusion
#   - LC_ALL=C sort for locale-independent, deterministic ordering
#   - -1: store-level compression (fast, low-memory, good for binary PNGs)
#   - -X: strip uid/gid/timestamps (reproducibility)
#   - -q: quiet (our log_ok provides the summary)
#   - -@: read filenames from stdin (handles unlimited file counts)
#   - TZ=UTC0: force UTC timezone for internal ZIP timestamps

ZIP_START="$(date +%s)"

(
    cd "${BUILD_TMPDIR}"
    find . \( -type f -o -type l \) ! -name "*.zip" \
        | LC_ALL=C sort \
        | TZ=UTC0 zip -1 -X -q -@ "${ZIP_OUT}"
)

ZIP_END="$(date +%s)"
ZIP_DURATION=$(( ZIP_END - ZIP_START ))

# ── Verify ZIP was created ────────────────────────────────────────────────────
if [[ ! -f "${ZIP_OUT}" ]]; then
    log_err "ZIP file was not produced at expected path: ${ZIP_OUT}"
    log_err "Check that OUTPUT_DIR (${OUTPUT_DIR}) is writable and has sufficient disk space."
    exit 1
fi

ZIP_SIZE_BYTES="$(stat -c%s "${ZIP_OUT}" 2>/dev/null || stat -f%z "${ZIP_OUT}" 2>/dev/null || echo 0)"
ZIP_SIZE="$(du -sh "${ZIP_OUT}" | cut -f1)"
log_ok "ZIP produced: ${ZIP_NAME} (${ZIP_SIZE}, ${ZIP_DURATION}s)"

# ── ZIP integrity validation ───────────────────────────────────────────────────
log_info "Validating ZIP integrity (unzip -t)..."
if ! unzip -tqq "${ZIP_OUT}" 2>&1; then
    log_err "ZIP integrity check FAILED — archive is corrupt or truncated."
    exit 1
fi

ZIP_ENTRY_COUNT="$(unzip -l "${ZIP_OUT}" 2>/dev/null | tail -1 | awk '{print $2}' || echo '?')"
log_ok "ZIP integrity OK — ${ZIP_ENTRY_COUNT} entries"

# ── Step 5: Checksums, manifest, metrics, report ──────────────────────────────
log_step "Step 5/5 — Checksums, manifest and report"

# SHA256
sha256sum "${ZIP_OUT}" | awk '{print $1}' > "${SHA256_OUT}"
SHA256="$(cat "${SHA256_OUT}")"
log_ok "SHA256: ${SHA256}"

# ── manifest.json ─────────────────────────────────────────────────────────────
python3 - "${APPS_DIR}" "${OUTPUT_DIR}/manifest.json" \
    "${VERSION}" "${APP_COUNT}" "${SHA256}" "${ZIP_NAME}" \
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
            "id":            slug,
            "category":      xcasaos.get("category", ""),
            "author":        xcasaos.get("author", ""),
            "developer":     xcasaos.get("developer", ""),
            "icon":          xcasaos.get("icon", ""),
            "title":         (xcasaos.get("title") or {}).get("en_us", ""),
            "architectures": xcasaos.get("architectures", []),
        }
    except Exception as e:
        apps[slug] = {"id": slug, "_error": str(e)}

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
print(f"manifest.json written ({len(apps)} apps)")
PYEOF

# ── build-metrics.json ────────────────────────────────────────────────────────
UNCOMPRESSED_BYTES="$(du -sb "${BUILD_TMPDIR}" 2>/dev/null | cut -f1 || echo 0)"
if [[ "$ZIP_SIZE_BYTES" -gt 0 && "$UNCOMPRESSED_BYTES" -gt 0 ]]; then
    COMPRESSION_PCT=$(( 100 - (ZIP_SIZE_BYTES * 100 / UNCOMPRESSED_BYTES) ))
else
    COMPRESSION_PCT=0
fi

python3 - "${OUTPUT_DIR}/build-metrics.json" \
    "${VERSION}" "${APP_COUNT}" "${ZIP_NAME}" \
    "${ZIP_SIZE}" "${ZIP_SIZE_BYTES}" "${UNCOMPRESSED_BYTES}" \
    "${COMPRESSION_PCT}" "${ZIP_DURATION}" "${TOTAL_FILES}" \
    "${ZIP_ENTRY_COUNT}" "${SHA256}" \
    "$(date -u +%Y-%m-%dT%H:%M:%SZ)" <<'PYEOF'
import sys, json

(out_file, version, app_count, zip_name, zip_size, zip_size_bytes,
 uncompressed_bytes, compression_pct, duration_s, total_staged_files,
 zip_entry_count, sha256, generated) = sys.argv[1:]

metrics = {
    "generated":            generated,
    "version":              version,
    "total_apps":           int(app_count),
    "total_staged_files":   int(total_staged_files),
    "zip_entry_count":      zip_entry_count,
    "zip_name":             zip_name,
    "zip_size_human":       zip_size,
    "zip_size_bytes":       int(zip_size_bytes),
    "uncompressed_bytes":   int(uncompressed_bytes),
    "compression_pct":      int(compression_pct),
    "packaging_duration_s": int(duration_s),
    "sha256":               sha256,
}
with open(out_file, "w") as f:
    json.dump(metrics, f, indent=2)
print(f"build-metrics.json written")
PYEOF

# ── release-report.txt ────────────────────────────────────────────────────────
{
    printf '6DAiNAS-OS AppStore Release Report\n'
    printf '%.0s─' {1..55}; printf '\n'
    printf 'Version         : %s\n'   "${VERSION}"
    printf 'Generated       : %s\n'   "$(date -u '+%Y-%m-%d %H:%M:%S UTC')"
    printf 'Apps staged     : %d\n'   "${APP_COUNT}"
    printf 'Files staged    : %d\n'   "${TOTAL_FILES}"
    printf 'Mode            : %s\n'   "$(if $YML_ONLY; then echo 'yml-only'; else echo 'full'; fi)"
    printf 'Validated       : %s\n'   "$(if $NO_VALIDATE; then echo 'NO (--no-validate)'; else echo 'yes'; fi)"
    printf '\nArtifacts\n'
    printf '  ZIP           : %s (%s)\n'  "${ZIP_NAME}" "${ZIP_SIZE}"
    printf '  SHA256        : %s\n'       "${SHA256}"
    printf '  Manifest      : manifest.json (%d app entries)\n' "${APP_COUNT}"
    printf '  Metrics       : build-metrics.json\n'
    printf '\nPackaging Performance\n'
    printf '  Duration      : %ds\n'      "${ZIP_DURATION}"
    printf '  Compression   : %d%%\n'     "${COMPRESSION_PCT}"
    printf '  ZIP entries   : %s\n'       "${ZIP_ENTRY_COUNT}"
    printf '\nIntegrity\n'
    printf '  unzip -t      : PASSED\n'
} > "${OUTPUT_DIR}/release-report.txt"

log_ok "Manifest  : ${OUTPUT_DIR}/manifest.json"
log_ok "Metrics   : ${OUTPUT_DIR}/build-metrics.json"
log_ok "Report    : ${OUTPUT_DIR}/release-report.txt"

# ── Summary ───────────────────────────────────────────────────────────────────
printf "\n${BOLD}── Build Complete ─────────────────────────────────────────────────${NC}\n"
printf "   Version     : %s\n"   "${VERSION}"
printf "   Apps        : %d\n"   "${APP_COUNT}"
printf "   ZIP         : %s\n"   "${ZIP_NAME}"
printf "   Size        : %s\n"   "${ZIP_SIZE}"
printf "   Duration    : %ds\n"  "${ZIP_DURATION}"
printf "   Compression : %d%%\n" "${COMPRESSION_PCT}"
printf "   SHA256      : %s\n"   "${SHA256}"
printf "   Output      : %s\n\n" "${OUTPUT_DIR}"
