#!/usr/bin/env bash
# Mock systemctl for migration tests.
#
# Honours the MOCK_SYSTEMCTL_ACTIVE env var:
#   - unset/empty  → all units are "inactive"
#   - "ALL"        → all units are "active"
#   - "<unit>"     → that one unit is "active", others inactive
#   - "a,b,c"      → comma-separated list of active units

set -e

action="${1:-}"

case "${action}" in
    is-active)
        unit="$2"
        active="${MOCK_SYSTEMCTL_ACTIVE:-}"
        if [[ "${active}" == "ALL" ]]; then
            echo "active"; exit 0
        fi
        if [[ -z "${active}" ]]; then
            echo "inactive"; exit 3
        fi
        IFS=',' read -ra units <<< "${active}"
        for u in "${units[@]}"; do
            if [[ "${u}" == "${unit}" ]]; then
                echo "active"; exit 0
            fi
        done
        echo "inactive"; exit 3
        ;;
    stop|start|restart|enable|disable|reload|daemon-reload|status)
        # No-op for tests — pretend it worked
        exit 0
        ;;
    show)
        # systemctl show -p Foo --value <unit>
        # Return a benign default so callers don't choke
        echo ""
        exit 0
        ;;
    *)
        # Other commands: be a no-op rather than fail
        exit 0
        ;;
esac
