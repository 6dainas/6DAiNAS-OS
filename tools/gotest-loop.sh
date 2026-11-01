#!/usr/bin/env bash
# Mirrors the release.yml Go test loop. Usage: gotest-loop.sh <repo> [extra go test args]
set -u
repo="$1"; shift
SKIP_TESTS='^(TestAppStoreList|TestGetApp|TestGetComposeApp|TestDownload|TestSearch|TestGetExternalIPV4|TestLongAndShortNoticeInsert)$'
cd "$repo"
go version
[ -n "${SKIP_WORK_SYNC:-}" ] || go work sync
rc=0
for module in pkg/platform apps/cli services/gateway services/message-bus services/user-service services/core-api services/storage-service services/app-management; do
  echo "=== $module"
  out=$(cd "$module" && go test -timeout 120s -skip "$SKIP_TESTS" "$@" ./... 2>&1); mrc=$?
  printf '%s\n' "$out" | grep -v -e '^ok ' -e 'no test files'
  if [ $mrc -ne 0 ]; then echo "MODULE FAILED: $module"; rc=1; fi
done
exit $rc
