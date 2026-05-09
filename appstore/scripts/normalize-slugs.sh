#!/usr/bin/env bash
# normalize-slugs.sh — rename app folders to match their docker-compose.yml name: field
#
# Usage:
#   ./scripts/normalize-slugs.sh [--dry-run] [--git]
#
# Options:
#   --dry-run   Print what would happen without making changes (default: off)
#   --git       Use `git mv` instead of `mv` to preserve history (default: off)
#
# Run from appstore/ directory or the repo root.

set -uo pipefail

APPS_DIR="$(cd "$(dirname "$0")/.." && pwd)/Apps"
DRY_RUN=false
USE_GIT=false

for arg in "$@"; do
  case "$arg" in
    --dry-run) DRY_RUN=true ;;
    --git)     USE_GIT=true ;;
  esac
done

if [ ! -d "$APPS_DIR" ]; then
  echo "ERROR: Apps directory not found at: $APPS_DIR" >&2
  exit 1
fi

RED='\033[0;31m'; GREEN='\033[0;32m'; YELLOW='\033[1;33m'; NC='\033[0m'
RENAMED=0; SKIPPED=0; ERRORS=0

echo "── Slug Normalizer ──────────────────────────────────────────────"
echo "   Apps dir : $APPS_DIR"
echo "   Dry run  : $DRY_RUN"
echo "   Use git  : $USE_GIT"
echo

for dir in "$APPS_DIR"/*/; do
  [ -d "$dir" ] || continue
  folder=$(basename "$dir")

  # find compose file
  compose="$dir/docker-compose.yml"
  if [ ! -f "$compose" ]; then
    compose="$dir/docker-compose.yaml"
    if [ ! -f "$compose" ]; then
      printf "  ${YELLOW}SKIP${NC} %s — no compose file found\n" "$folder"
      ((SKIPPED++))
      continue
    fi
  fi

  slug=$(grep -m1 '^name:' "$compose" | awk '{print $2}' | tr -d '"'"'" | tr -d '\r')
  if [ -z "$slug" ]; then
    printf "  ${YELLOW}SKIP${NC} %s — no name: field in compose file\n" "$folder"
    ((SKIPPED++))
    continue
  fi

  if [ "$folder" = "$slug" ]; then
    printf "  ${GREEN}OK${NC}   %s\n" "$folder"
    continue
  fi

  target="$APPS_DIR/$slug"
  if [ -e "$target" ]; then
    printf "  ${RED}ERR${NC}  %s — target '%s' already exists\n" "$folder" "$slug" >&2
    ((ERRORS++))
    continue
  fi

  printf "  ${YELLOW}MV${NC}   %s  →  %s\n" "$folder" "$slug"
  if ! $DRY_RUN; then
    if $USE_GIT; then
      git -C "$APPS_DIR" mv "$folder" "$slug" 2>&1 || { ((ERRORS++)); continue; }
    else
      mv "$APPS_DIR/$folder" "$target" || { ((ERRORS++)); continue; }
    fi
    ((RENAMED++))
  fi
done

echo
echo "── Summary ──────────────────────────────────────────────────────"
printf "   Renamed : %s\n" "$RENAMED"
printf "   Skipped : %s\n" "$SKIPPED"
printf "   Errors  : %s\n" "$ERRORS"
echo "─────────────────────────────────────────────────────────────────"

[ "$ERRORS" -eq 0 ]
