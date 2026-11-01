#!/usr/bin/env bash
# usage: govet-loop.sh <repo>
set -u
cd "$1"
go version
rc=0
for module in pkg/platform apps/cli services/gateway services/message-bus services/user-service services/core-api services/storage-service services/app-management; do
  echo "=== $module"
  (cd "$module" && go vet ./...) || { echo "VET FAILED: $module"; rc=1; }
done
exit $rc
