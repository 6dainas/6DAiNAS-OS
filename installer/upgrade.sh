#!/usr/bin/env bash
# Backward-compatible entrypoint for clients using the historical upgrade URL.
# Keep all update logic in update.sh so install and update receive the same
# checksum, TLS, and migration safeguards.
set -euo pipefail

script_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
exec "${script_dir}/update.sh" "$@"
