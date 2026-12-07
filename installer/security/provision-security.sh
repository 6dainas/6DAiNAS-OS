#!/usr/bin/env bash
# Stable release entrypoint. Keep implementation in the descriptively named
# sibling so packaging and installer integration can call this fixed path.
set -euo pipefail

script_dir=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
exec "$script_dir/provision-security-sensors.sh" "$@"
