#!/usr/bin/env bash
set -euo pipefail

repo_root=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
test_root=$(mktemp -d /tmp/6dainas-security-backup-test-XXXXXX)
trap 'rm -rf "$test_root"' EXIT

export SIXDAINAS_DATA_DIR="$test_root/data"
export SIXDAINAS_CONFIG_DIR="$test_root/etc"
export SIXDAINAS_RUNTIME_DIR="$test_root/run"
export SIXDAINAS_LOG_DIR="$test_root/log"

mkdir -p "$SIXDAINAS_DATA_DIR/db" "$SIXDAINAS_CONFIG_DIR" "$SIXDAINAS_RUNTIME_DIR" "$SIXDAINAS_LOG_DIR"
printf 'durable-live' > "$SIXDAINAS_DATA_DIR/db/user.db"
printf 'ephemeral-live' > "$SIXDAINAS_DATA_DIR/db/security.db"

output=$("$repo_root/scripts/backup.sh" backup)
archive=$(printf '%s\n' "$output" | tail -n 1)
archive_listing=$(tar -tzf "$archive")
if ! grep -q 'var/lib/6dainas-os/db/user.db' <<<"$archive_listing"; then
  echo "durable database missing from backup" >&2
  exit 1
fi
if grep -q 'var/lib/6dainas-os/db/security.db' <<<"$archive_listing"; then
  echo "ephemeral security.db leaked into backup" >&2
  exit 1
fi

restore_tree="$test_root/restore-source"
mkdir -p "$restore_tree/var/lib/6dainas-os/db"
printf 'durable-restored' > "$restore_tree/var/lib/6dainas-os/db/user.db"
printf 'ephemeral-archived' > "$restore_tree/var/lib/6dainas-os/db/security.db"
restore_archive="$test_root/restore.tar.gz"
tar -czf "$restore_archive" -C "$restore_tree" .
printf 'y\n' | "$repo_root/scripts/backup.sh" restore "$restore_archive" >/dev/null

# The user service keeps its database in its own directory (#24).
if [[ $(<"$SIXDAINAS_DATA_DIR/user-service/user.db") != 'durable-restored' ]]; then
  echo "durable database was not restored" >&2
  exit 1
fi
if [[ $(<"$SIXDAINAS_DATA_DIR/db/security.db") != 'ephemeral-live' ]]; then
  echo "restore overwrote ephemeral security.db" >&2
  exit 1
fi

echo "PASS: security.db is excluded from backup and restore"
