#!/usr/bin/env bash
# Backward-compatible entrypoint for clients using the historical upgrade URL.
# Keep all update logic in update.sh so install and update receive the same
# checksum, TLS, and migration safeguards.
set -euo pipefail

# Piped into bash there is no script file, and "next to this script" would
# be whatever directory the caller is in: never run an update.sh from there
# (#37).
self="${BASH_SOURCE[0]:-}"
if [[ -n "${self}" && -f "${self}" ]]; then
    script_dir="$(cd -- "$(dirname -- "${self}")" && pwd)"
    exec bash "${script_dir}/update.sh" "$@"
fi

script="$(curl -fsSL --proto '=https' --tlsv1.2 https://install.6dainas.cloud/update.sh)"
exec bash -c "${script}" update.sh "$@"
