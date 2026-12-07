#!/usr/bin/env bash
# verify_services_stay_up (installer/update.sh): a service that crashes after
# `systemctl start`, even one Restart=always brings straight back, must fail
# the update so it rolls back (#53).
set -uo pipefail
cd "$(dirname "$0")/../.." || exit 1

failures=0
pass() { echo "PASS  $1"; }
fail() { echo "FAIL  $1"; failures=$((failures + 1)); }

work="$(mktemp -d)"
trap 'rm -rf "${work}"' EXIT
sed -n '/^verify_services_stay_up() {/,/^}/p' installer/update.sh > "${work}/fn.sh"
[[ -s "${work}/fn.sh" ]] || { echo "verify_services_stay_up not found"; exit 1; }

# Fake systemctl: MOCK_STATE_<unit> is the is-active answer, and the restart
# count comes from a counter file bumped on each `show` when
# MOCK_CRASHLOOP_<unit>=1.
cat > "${work}/systemctl" <<'MOCK'
#!/usr/bin/env bash
key() { echo "${1//[^A-Za-z0-9]/_}"; }
case "$1" in
    is-active) unit="$3"; v="MOCK_STATE_$(key "${unit}")"; [[ "${!v:-active}" == active ]] ;;
    show) unit="$5"; f="${MOCK_DIR}/$(key "${unit}")"; n=$(cat "${f}" 2>/dev/null || echo 0)
          c="MOCK_CRASHLOOP_$(key "${unit}")"; [[ "${!c:-0}" == 1 ]] && n=$((n + 1)); echo "${n}" > "${f}"; echo "${n}" ;;
esac
MOCK
chmod +x "${work}/systemctl"

run() { # <label> <expect ok|fail> <env...>
    local label="$1" expect="$2"; shift 2
    rm -f "${work}"/*_service
    if env PATH="${work}:${PATH}" MOCK_DIR="${work}" "$@" \
        bash -c 'sudo_cmd=""; . "$0"; verify_services_stay_up 0 a.service b.service' "${work}/fn.sh" >/dev/null; then
        [[ "${expect}" == ok ]] && pass "${label}" || fail "${label} (accepted)"
    else
        [[ "${expect}" == fail ]] && pass "${label}" || fail "${label} (refused)"
    fi
}

run "all services up and stable" ok
run "a service that is not active is refused" fail MOCK_STATE_b_service=failed
run "a crash-looping service that reads active is refused" fail MOCK_CRASHLOOP_a_service=1

[[ ${failures} -eq 0 ]] && echo "all checks passed" || exit 1
