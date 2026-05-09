#!/usr/bin/env bash
# validate.sh — appstore structure validation
#
# Checks:
#   1. Every app folder under Apps/ contains docker-compose.yml (not .yaml)
#   2. Every folder name is lowercase kebab-case (matches CasaOS slug conventions)
#   3. No uppercase letters in folder names
#   4. The folder name exactly matches the `name:` field in docker-compose.yml
#   5. No duplicate slugs across all apps
#   6. No docker-compose.yaml / compose.yml / compose.yaml files remain
#
# Exit 0 = all checks passed. Exit 1 = one or more failures.
# Run from repo root or appstore/ directory.

set -uo pipefail

APPS_DIR="$(cd "$(dirname "$0")/.." && pwd)/Apps"
if [ ! -d "$APPS_DIR" ]; then
  echo "ERROR: Apps directory not found at: $APPS_DIR" >&2
  exit 1
fi

RED='\033[0;31m'; GREEN='\033[0;32m'; YELLOW='\033[1;33m'; NC='\033[0m'
PASS=0; FAIL=0; WARN=0

pass() { printf "  ${GREEN}✓${NC} %s\n" "$*"; ((PASS++)); }
fail() { printf "  ${RED}✗${NC} %s\n" "$*" >&2; ((FAIL++)); }
warn() { printf "  ${YELLOW}~${NC} %s\n" "$*"; ((WARN++)); }

echo "── Appstore Validation ──────────────────────────────────────────"
echo "   Apps dir: $APPS_DIR"
echo

declare -A SEEN_SLUGS

for dir in "$APPS_DIR"/*/; do
  [ -d "$dir" ] || continue
  folder=$(basename "$dir")

  # ── Check 1: no uppercase letters in folder name ────────────────────
  if echo "$folder" | grep -q '[A-Z]'; then
    fail "Uppercase in folder name: $folder"
  fi

  # ── Check 2: only lowercase letters, digits, hyphens, underscores ──
  if ! echo "$folder" | grep -qE '^[a-z0-9][a-z0-9_-]*$'; then
    fail "Invalid characters in folder name: $folder"
  fi

  # ── Check 3: docker-compose.yml must exist (not .yaml) ──────────────
  if [ ! -f "$dir/docker-compose.yml" ]; then
    if [ -f "$dir/docker-compose.yaml" ]; then
      fail "Wrong extension — rename to docker-compose.yml: $folder/docker-compose.yaml"
    elif [ -f "$dir/compose.yml" ] || [ -f "$dir/compose.yaml" ]; then
      fail "Wrong filename — rename to docker-compose.yml: $folder"
    else
      fail "Missing docker-compose.yml: $folder"
    fi
    continue
  fi

  # ── Check 4: forbidden compose filenames ────────────────────────────
  for bad in docker-compose.yaml compose.yml compose.yaml; do
    if [ -f "$dir/$bad" ]; then
      fail "Forbidden compose filename (rename to docker-compose.yml): $folder/$bad"
    fi
  done

  # ── Check 5: name: field must exist and match folder name ────────────
  yml_name=$(grep -m1 '^name:' "$dir/docker-compose.yml" | awk '{print $2}' | tr -d '"'"'" | tr -d '\r')
  if [ -z "$yml_name" ]; then
    fail "Missing 'name:' field in $folder/docker-compose.yml"
    continue
  fi

  if [ "$folder" != "$yml_name" ]; then
    fail "Folder/slug mismatch: folder='$folder' but name:'$yml_name' in docker-compose.yml"
  else
    pass "$folder"
  fi

  # ── Check 6: no duplicate slugs ─────────────────────────────────────
  if [ -n "${SEEN_SLUGS[$yml_name]+x}" ]; then
    fail "Duplicate slug '$yml_name' in folders: ${SEEN_SLUGS[$yml_name]} AND $folder"
  else
    SEEN_SLUGS[$yml_name]="$folder"
  fi

done

echo
echo "── Summary ──────────────────────────────────────────────────────"
printf "   ${GREEN}Passed${NC}: %-4s  ${RED}Failed${NC}: %-4s  ${YELLOW}Warnings${NC}: %s\n" "$PASS" "$FAIL" "$WARN"
echo "─────────────────────────────────────────────────────────────────"
echo

[ "$FAIL" -eq 0 ]
