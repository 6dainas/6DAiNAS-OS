#!/usr/bin/env bash
# Job-started and job-completed hook for the home-lab self-hosted runner
# (scripts/ci/setup-homelab-runner.sh). GitHub-hosted runners start every job
# on a fresh machine; this runner is reused, so remove what the workflows
# leave behind. It runs as the runner user, so it can only delete that user's
# own files in /tmp (sticky bit), never anyone else's.

set -u

for path in /tmp/artifacts /tmp/bin /tmp/bin-arm /tmp/bin-arm-* /tmp/build \
  /tmp/checksums* /tmp/consolidate-* /tmp/packages /tmp/release \
  /tmp/release-notes* /tmp/release-signing*; do
  [ -e "${path}" ] || continue
  [ -O "${path}" ] || continue
  rm -rf -- "${path}"
done

# The install test builds this image on every run.
docker image rm -f 6dainas-install-test:latest >/dev/null 2>&1 || true

exit 0
