# 6DAiNAS-OS — shared path constants for ops scripts.
#
# Companion to pkg/platform/paths.go for the Go side. Defaults intentionally
# point at the LEGACY casaos paths so this file can be introduced WITHOUT
# any behavior change. The default flip to /etc/6dainas-os/... ships in a
# future release alongside the on-disk migration — see
# docs/Refactor-Planning.md.
#
# Override at runtime via environment:
#   SIXDAINAS_CONFIG_DIR    → 6DAINAS_CONFIG_DIR
#   SIXDAINAS_DATA_DIR      → 6DAINAS_DATA_DIR
#   SIXDAINAS_RUNTIME_DIR   → 6DAINAS_RUNTIME_DIR
#   SIXDAINAS_LOG_DIR       → 6DAINAS_LOG_DIR
#   SIXDAINAS_SHARE_DIR     → 6DAINAS_SHARE_DIR
#
# Usage from a script (any directory):
#   # shellcheck disable=SC1091
#   . "$(dirname "${BASH_SOURCE[0]}")/lib/paths.sh"     # if from scripts/
#   . "$(dirname "${BASH_SOURCE[0]}")/../scripts/lib/paths.sh"   # from deploy/
# Then reference variables: ${SIXDAINAS_CONFIG_DIR}, etc.

SIXDAINAS_CONFIG_DIR="${SIXDAINAS_CONFIG_DIR:-/etc/casaos}"
SIXDAINAS_DATA_DIR="${SIXDAINAS_DATA_DIR:-/var/lib/casaos}"
SIXDAINAS_RUNTIME_DIR="${SIXDAINAS_RUNTIME_DIR:-/var/run/casaos}"
SIXDAINAS_LOG_DIR="${SIXDAINAS_LOG_DIR:-/var/log/casaos}"
SIXDAINAS_SHARE_DIR="${SIXDAINAS_SHARE_DIR:-/usr/share/casaos}"

# Data sub-roots (track DATA_DIR override)
SIXDAINAS_DB_DIR="${SIXDAINAS_DATA_DIR}/db"
SIXDAINAS_APPS_DIR="${SIXDAINAS_DATA_DIR}/apps"
SIXDAINAS_APPDATA_DIR="${SIXDAINAS_DATA_DIR}/AppData"
SIXDAINAS_APPSTORE_DIR="${SIXDAINAS_DATA_DIR}/appstore"
SIXDAINAS_WWW_DIR="${SIXDAINAS_DATA_DIR}/www"
SIXDAINAS_BACKUP_DIR="${SIXDAINAS_DATA_DIR}/backups"

# Share sub-roots
SIXDAINAS_SHELL_DIR="${SIXDAINAS_SHARE_DIR}/shell"

export SIXDAINAS_CONFIG_DIR SIXDAINAS_DATA_DIR SIXDAINAS_RUNTIME_DIR \
       SIXDAINAS_LOG_DIR SIXDAINAS_SHARE_DIR \
       SIXDAINAS_DB_DIR SIXDAINAS_APPS_DIR SIXDAINAS_APPDATA_DIR \
       SIXDAINAS_APPSTORE_DIR SIXDAINAS_WWW_DIR SIXDAINAS_BACKUP_DIR \
       SIXDAINAS_SHELL_DIR
