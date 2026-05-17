#!/usr/bin/env bash
# Mock systemctl for migration tests.
#
# State is tracked in /tmp/mock-systemctl-state — list of currently-active
# unit names, one per line. Initial state comes from MOCK_SYSTEMCTL_ACTIVE:
#   - unset/empty  → all units are "inactive"
#   - "ALL"        → all units are "active"
#   - "<unit>"     → that one unit is "active", others inactive
#   - "a,b,c"      → comma-separated list of active units
#
# Once initialized, stop/start/restart actually flip the state — so
# install.sh's `stop` loop transitions units from active → inactive as
# expected, which is critical for the migration-script preflight check
# to pass when invoked by install.sh's upgrade hook.

set -e

STATE_FILE=/tmp/mock-systemctl-state
ALL_UNITS_FILE=/tmp/mock-systemctl-all-units

# Initialize on first call
if [[ ! -f "${STATE_FILE}" ]]; then
    : > "${STATE_FILE}"
    active_env="${MOCK_SYSTEMCTL_ACTIVE:-}"
    if [[ "${active_env}" == "ALL" ]]; then
        # We don't have the universe of unit names; remember "ALL" mode.
        echo "__ALL__" > "${STATE_FILE}"
    elif [[ -n "${active_env}" ]]; then
        IFS=',' read -ra units <<< "${active_env}"
        for u in "${units[@]}"; do echo "$u" >> "${STATE_FILE}"; done
    fi
fi

action="${1:-}"

_is_active() {
    local unit="$1"
    if grep -qFx "__ALL__" "${STATE_FILE}"; then
        # In ALL mode, only consider a unit inactive if it was explicitly stopped
        ! grep -qFx "STOPPED:${unit}" "${STATE_FILE}"
    else
        grep -qFx "${unit}" "${STATE_FILE}"
    fi
}

_set_active() {
    local unit="$1"
    if grep -qFx "__ALL__" "${STATE_FILE}"; then
        sed -i "/^STOPPED:${unit}\$/d" "${STATE_FILE}" 2>/dev/null || true
    else
        grep -qFx "${unit}" "${STATE_FILE}" || echo "$unit" >> "${STATE_FILE}"
    fi
}

_set_inactive() {
    local unit="$1"
    if grep -qFx "__ALL__" "${STATE_FILE}"; then
        echo "STOPPED:${unit}" >> "${STATE_FILE}"
    else
        sed -i "/^${unit}\$/d" "${STATE_FILE}" 2>/dev/null || true
    fi
}

case "${action}" in
    is-active)
        unit="$2"
        if _is_active "${unit}"; then echo "active"; exit 0; fi
        echo "inactive"; exit 3
        ;;
    stop)
        shift
        for u in "$@"; do _set_inactive "$u"; done
        exit 0
        ;;
    start|restart)
        shift
        for u in "$@"; do _set_active "$u"; done
        exit 0
        ;;
    enable|disable|reload|daemon-reload|status)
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
