#!/usr/bin/env bash
# Decide how much of CI a change needs.
#
# Reads the changed file paths on stdin, one per line, and prints one word:
#
#   ui    every changed file is UI source (apps/ui/src or apps/ui-v2.0/src)
#         or a UI 2.0 screenshot test (apps/ui-v2.0/tests/visual).
#         Only the UI job builds or tests those, so only it has to run.
#   full  anything else. CI runs every job, as it always did.
#
# It leans towards "full": no paths at all, an empty line of input only, or a
# single path outside the two source trees is enough. A file that packaging or
# the installer reads (a build script, a lockfile, the workflow itself) is
# outside them on purpose.
set -euo pipefail

scope=ui
seen=0
while IFS= read -r path || [ -n "${path}" ]; do
  [ -n "${path}" ] || continue
  seen=1
  case "${path}" in
    apps/ui/src/*|apps/ui-v2.0/src/*|apps/ui-v2.0/tests/visual/*) ;;
    *) scope=full ;;
  esac
done

if [ "${seen}" -eq 0 ]; then
  scope=full
fi
printf '%s\n' "${scope}"
