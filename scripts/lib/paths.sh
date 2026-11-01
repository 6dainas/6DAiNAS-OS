# shellcheck shell=bash
# 6DAiNAS-OS — shared path constants for ops scripts.
#
# Companion to pkg/platform/paths.go for the Go side. As of v0.6.0 the
# defaults point at the renamed /etc/6dainas-os, /var/lib/6dainas-os, etc.
# In-place upgrades from v0.5.x are handled by installer/6dainas-migrate-
# paths.sh which moves the legacy dirs to the new locations and leaves
# compat symlinks behind. See docs/Refactor-Planning.md.
#
# Override at runtime via environment (must match Go-side env-var names):
#   SIXDAINAS_CONFIG_DIR
#   SIXDAINAS_DATA_DIR
#   SIXDAINAS_RUNTIME_DIR
#   SIXDAINAS_LOG_DIR
#   SIXDAINAS_SHARE_DIR
#
# Usage from a script (any directory):
#   # shellcheck disable=SC1091
#   . "$(dirname "${BASH_SOURCE[0]}")/lib/paths.sh"     # if from scripts/
#   . "$(dirname "${BASH_SOURCE[0]}")/../scripts/lib/paths.sh"   # from deploy/
# Then reference variables: ${SIXDAINAS_CONFIG_DIR}, etc.

SIXDAINAS_CONFIG_DIR="${SIXDAINAS_CONFIG_DIR:-/etc/6dainas-os}"
SIXDAINAS_DATA_DIR="${SIXDAINAS_DATA_DIR:-/var/lib/6dainas-os}"
SIXDAINAS_RUNTIME_DIR="${SIXDAINAS_RUNTIME_DIR:-/var/run/6dainas-os}"
SIXDAINAS_LOG_DIR="${SIXDAINAS_LOG_DIR:-/var/log/6dainas-os}"
SIXDAINAS_SHARE_DIR="${SIXDAINAS_SHARE_DIR:-/usr/share/6dainas-os}"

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
