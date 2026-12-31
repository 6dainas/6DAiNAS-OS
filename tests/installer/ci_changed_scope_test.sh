#!/usr/bin/env bash
# scripts/ci/changed-scope.sh decides whether CI may skip the Go, script,
# migration and install jobs. A wrong "ui" would let an untested change
# through, so every case that is not plainly UI source must come out "full".
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
SCRIPT="${ROOT}/scripts/ci/changed-scope.sh"
fails=0

expect() {
  local want="$1" name="$2" input="$3" got
  got="$(printf '%b' "${input}" | bash "${SCRIPT}")"
  if [ "${got}" = "${want}" ]; then
    echo "ok   ${name}"
  else
    echo "FAIL ${name}: wanted ${want}, got ${got}"
    fails=$((fails + 1))
  fi
}

expect ui   'UI 2.0 source only'            'apps/ui-v2.0/src/views/LoginPage.vue\napps/ui-v2.0/src/styles/main.css\n'
expect ui   'old UI source only'            'apps/ui/src/App.vue\n'
expect ui   'both UI source trees'          'apps/ui/src/a.ts\napps/ui-v2.0/src/b.ts\n'
expect ui   'UI 2.0 look and its screenshot' 'apps/ui-v2.0/src/styles/main.css\napps/ui-v2.0/tests/visual/screenshots/menu-390.png\n'
expect ui   'no newline at the end'         'apps/ui-v2.0/src/main.ts'
expect ui   'a name with a space'           'apps/ui-v2.0/src/assets/my file.svg\n'

expect full 'nothing changed'               ''
expect full 'only blank lines'              '\n\n'
expect full 'UI source and a Go file'       'apps/ui-v2.0/src/main.ts\nservices/gateway/main.go\n'
expect full 'the workflow itself'           '.github/workflows/ci.yml\n'
expect full 'this script'                   'scripts/ci/changed-scope.sh\n'
expect full 'a UI build script'             'apps/ui-v2.0/scripts/stage-production.mjs\n'
expect full 'a UI lockfile'                 'apps/ui-v2.0/pnpm-lock.yaml\n'
expect full 'UI config beside src'          'apps/ui-v2.0/vite.config.ts\n'
expect full 'a folder that only looks like src' 'apps/ui-v2.0/src-old/main.ts\n'
expect full 'src of something else'         'apps/cli/src/main.go\n'
expect full 'the installer'                 'installer/install.sh\n'
expect full 'the logo the UI imports'       'docs/6DAINAS-Assets/Logo/logo/6dainas-white.svg\n'
expect full 'a path that starts above src'  '../apps/ui-v2.0/src/main.ts\n'

if [ "${fails}" -ne 0 ]; then
  echo "${fails} case(s) failed"
  exit 1
fi
echo "changed-scope: all cases pass"
