#!/usr/bin/env bash
# Usage: complete_issue.sh <issue-number> <report.md>
# Posts the completion report as an issue comment, then closes the issue as completed.
set -euo pipefail
n="$1"; report="$2"; R=repos/6dainas/6DAiNAS-OS
body_json=$(python3 -c 'import json,sys; print(json.dumps({"body": open(sys.argv[1]).read()}))' "$report")
url=$(printf '%s' "$body_json" | gh api -X POST "$R/issues/$n/comments" --input - --jq .html_url)
echo "comment: $url"
gh api -X PATCH "$R/issues/$n" -f state=closed -f state_reason=completed --jq '"issue #\(.number): \(.state) (\(.state_reason)) at \(.closed_at)"'
