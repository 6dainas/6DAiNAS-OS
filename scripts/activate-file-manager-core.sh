#!/bin/sh
set -eu

staged_binary="${1:-/home/sixdainas/6dainas-file-manager-activation/6dainas}"
expected_sha256="${2:-}"
target_binary="/usr/bin/6dainas"
service_name="6dainas.service"
timestamp="$(date -u +%Y%m%dT%H%M%SZ)"
backup_binary="${target_binary}.pre-file-manager-${timestamp}"

if [ "$(id -u)" -ne 0 ]; then
  echo "Run this activation script with sudo." >&2
  exit 1
fi

if [ ! -f "$staged_binary" ] || [ ! -x "$staged_binary" ]; then
  echo "Staged core binary is missing or not executable: $staged_binary" >&2
  exit 1
fi

actual_sha256="$(sha256sum "$staged_binary" | awk '{print $1}')"
if [ -n "$expected_sha256" ] && [ "$actual_sha256" != "$expected_sha256" ]; then
  echo "Checksum mismatch for staged core binary." >&2
  exit 1
fi

if [ ! -x "$target_binary" ]; then
  echo "Existing core binary is missing: $target_binary" >&2
  exit 1
fi

install -m 0755 "$target_binary" "$backup_binary"
install -m 0755 "$staged_binary" "$target_binary"

rollback() {
  echo "Health verification failed; restoring $backup_binary" >&2
  install -m 0755 "$backup_binary" "$target_binary"
  systemctl restart "$service_name"
}

if ! systemctl restart "$service_name"; then
  rollback
  exit 1
fi

attempt=0
while [ "$attempt" -lt 20 ]; do
  if curl --fail --silent --show-error --max-time 3 \
    "http://127.0.0.1/v1/file-manager?path=%2FDATA" >/dev/null; then
    echo "Hardened File Manager core activated successfully."
    echo "Rollback binary: $backup_binary"
    exit 0
  fi
  attempt=$((attempt + 1))
  sleep 1
done

rollback
exit 1
