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
# Unit-file state is tracked separately in
# /tmp/mock-systemctl-unit-file-state. Existing tests remain compatible by
# defaulting every unit to enabled. Tests can seed exceptions with:
#   MOCK_SYSTEMCTL_ENABLED="NONE" or "a.service,b.service"
#   MOCK_SYSTEMCTL_DISABLED="a.service,b.service"
#   MOCK_SYSTEMCTL_MASKED="a.service,b.service"
# `enable`, `disable`, `mask`, `unmask`, and `is-enabled` update/read this
# state. The --now flag also updates active state where systemctl would.
#
# Failure injection is intentionally one-shot so a failed update can exercise
# its recovery path with the same environment still in scope:
#   MOCK_SYSTEMCTL_FAIL_STOP_ONCE="a.service,b.service"
#   MOCK_SYSTEMCTL_FAIL_START_ONCE="a.service,b.service"
#
# FAIL_START applies to both `start` and `restart`. Consumed failures are kept
# in /tmp/mock-systemctl-failure-state. Every state-changing request is also
# appended to /tmp/mock-systemctl-log for diagnostics.
#
# Once initialized, stop/start/restart actually flip the state — so
# install.sh's `stop` loop transitions units from active → inactive as
# expected, which is critical for the migration-script preflight check
# to pass when invoked by install.sh's upgrade hook.

set -e

STATE_FILE=/tmp/mock-systemctl-state
UNIT_FILE_STATE_FILE=/tmp/mock-systemctl-unit-file-state
ALL_UNITS_FILE=/tmp/mock-systemctl-all-units
FAILURE_STATE_FILE=/tmp/mock-systemctl-failure-state
LOG_FILE=/tmp/mock-systemctl-log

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

# Unit-file state uses an append-only ledger: the last record for a unit wins.
# This avoids regex-sensitive rewrites for arbitrary systemd unit names.
if [[ ! -f "${UNIT_FILE_STATE_FILE}" ]]; then
    : > "${UNIT_FILE_STATE_FILE}"
    enabled_env="${MOCK_SYSTEMCTL_ENABLED-ALL}"
    if [[ -z "${enabled_env}" || "${enabled_env}" == "NONE" ]]; then
        printf 'DEFAULT\tdisabled\n' >> "${UNIT_FILE_STATE_FILE}"
    elif [[ "${enabled_env}" == "ALL" ]]; then
        printf 'DEFAULT\tenabled\n' >> "${UNIT_FILE_STATE_FILE}"
    else
        printf 'DEFAULT\tdisabled\n' >> "${UNIT_FILE_STATE_FILE}"
        IFS=',' read -ra units <<< "${enabled_env}"
        for u in "${units[@]}"; do printf 'enabled\t%s\n' "$u" >> "${UNIT_FILE_STATE_FILE}"; done
    fi
    for seeded_state in disabled masked; do
        case "${seeded_state}" in
            disabled) seeded_units="${MOCK_SYSTEMCTL_DISABLED:-}" ;;
            masked) seeded_units="${MOCK_SYSTEMCTL_MASKED:-}" ;;
        esac
        [[ -n "${seeded_units}" ]] || continue
        IFS=',' read -ra units <<< "${seeded_units}"
        for u in "${units[@]}"; do printf '%s\t%s\n' "${seeded_state}" "$u" >> "${UNIT_FILE_STATE_FILE}"; done
    done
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

_unit_file_state() {
    local unit="$1"
    awk -F '\t' -v unit="${unit}" '
        $1 == "DEFAULT" { default_state = $2 }
        $2 == unit { state = $1 }
        END { print state != "" ? state : default_state }
    ' "${UNIT_FILE_STATE_FILE}"
}

_set_unit_file_state() {
    local unit="$1"
    local state="$2"
    printf '%s\t%s\n' "${state}" "${unit}" >> "${UNIT_FILE_STATE_FILE}"
}

_command_units() {
    COMMAND_UNITS=()
    COMMAND_NOW=0
    COMMAND_QUIET=0
    local argument
    for argument in "$@"; do
        case "${argument}" in
            --now) COMMAND_NOW=1 ;;
            --quiet|-q) COMMAND_QUIET=1 ;;
            --*) ;;
            *) COMMAND_UNITS+=("${argument}") ;;
        esac
    done
}

_is_listed() {
    local unit="$1"
    local list="$2"
    local candidate

    [[ -n "${list}" ]] || return 1
    [[ "${list}" != "ALL" ]] || return 0
    IFS=',' read -ra candidates <<< "${list}"
    for candidate in "${candidates[@]}"; do
        [[ "${candidate}" == "${unit}" ]] && return 0
    done
    return 1
}

_fail_once() {
    local failure_kind="$1"
    local unit="$2"
    local configured_units marker

    case "${failure_kind}" in
        stop) configured_units="${MOCK_SYSTEMCTL_FAIL_STOP_ONCE:-}" ;;
        start) configured_units="${MOCK_SYSTEMCTL_FAIL_START_ONCE:-}" ;;
        *) return 1 ;;
    esac

    _is_listed "${unit}" "${configured_units}" || return 1
    marker="${failure_kind}:${unit}"
    touch "${FAILURE_STATE_FILE}"
    if grep -qFx "${marker}" "${FAILURE_STATE_FILE}"; then
        return 1
    fi
    echo "${marker}" >> "${FAILURE_STATE_FILE}"
    return 0
}

_record() {
    printf '%s %s %s\n' "$1" "$2" "$3" >> "${LOG_FILE}"
}

case "${action}" in
    is-active)
        shift
        _command_units "$@"
        active_result=0
        for unit in "${COMMAND_UNITS[@]}"; do
            if _is_active "${unit}"; then
                [[ ${COMMAND_QUIET} -eq 1 ]] || echo "active"
            else
                [[ ${COMMAND_QUIET} -eq 1 ]] || echo "inactive"
                active_result=3
            fi
        done
        exit "${active_result}"
        ;;
    is-enabled)
        shift
        _command_units "$@"
        enabled_result=0
        for unit in "${COMMAND_UNITS[@]}"; do
            unit_state=$(_unit_file_state "${unit}")
            [[ ${COMMAND_QUIET} -eq 1 ]] || echo "${unit_state}"
            [[ "${unit_state}" == "enabled" ]] || enabled_result=1
        done
        exit "${enabled_result}"
        ;;
    stop)
        shift
        for u in "$@"; do
            if _fail_once stop "$u"; then
                _record stop "$u" failed
                exit 1
            fi
            _set_inactive "$u"
            if [[ "${SIXDAINAS_AI_RUNTIME_TEST:-0}" == 1 && \
                  "$u" == 6dainas-ollama.service ]]; then
                rm -f /tmp/mock-ai-docker-container
            fi
            _record stop "$u" ok
        done
        exit 0
        ;;
    start|restart)
        requested_action="${action}"
        shift
        for u in "$@"; do
            if [[ $(_unit_file_state "$u") == "masked" ]]; then
                _record "${requested_action}" "$u" masked
                exit 1
            fi
            if _fail_once start "$u"; then
                _record "${requested_action}" "$u" failed
                exit 1
            fi
            _set_active "$u"
            if [[ "${SIXDAINAS_AI_RUNTIME_TEST:-0}" == 1 && \
                  "$u" == 6dainas-ollama.service ]]; then
                : > /tmp/mock-ai-docker-container
            fi
            _record "${requested_action}" "$u" ok
        done
        exit 0
        ;;
    enable|disable|mask|unmask)
        requested_action="${action}"
        shift
        _command_units "$@"
        for u in "${COMMAND_UNITS[@]}"; do
            case "${requested_action}" in
                enable)
                    _set_unit_file_state "$u" enabled
                    [[ ${COMMAND_NOW} -eq 0 ]] || _set_active "$u"
                    ;;
                disable)
                    _set_unit_file_state "$u" disabled
                    [[ ${COMMAND_NOW} -eq 0 ]] || _set_inactive "$u"
                    ;;
                mask)
                    _set_unit_file_state "$u" masked
                    [[ ${COMMAND_NOW} -eq 0 ]] || _set_inactive "$u"
                    ;;
                unmask)
                    _set_unit_file_state "$u" disabled
                    ;;
            esac
            _record "${requested_action}" "$u" "$(_unit_file_state "$u")"
        done
        exit 0
        ;;
    reload|daemon-reload|status)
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
