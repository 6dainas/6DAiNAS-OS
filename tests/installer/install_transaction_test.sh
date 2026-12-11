#!/usr/bin/env bash
# The install transaction steps in installer/install.sh (#27), run the way a
# non-root `curl ... | bash` install runs them: through sudo, which gets the
# functions and their settings in a fresh shell. The full install, rollback and
# kill -9 recovery are covered by tests/install-validation scenario 11.
set -uo pipefail
cd "$(dirname "$0")/../.." || exit 1

work="$(mktemp -d)"
trap 'rm -rf "${work}"' EXIT
chmod 0755 "${work}"
sed -n '/^itx_valid_path() {/,/^# One install or update at a time/p' installer/install.sh \
    | sed '$d' > "${work}/fn.sh"
grep -q '^itx() {' "${work}/fn.sh" || { echo "install transaction functions not found"; exit 1; }
grep '^readonly INSTALL_TXN_UNIT_STATES=' installer/install.sh > "${work}/states.sh"

mkdir -p "${work}/bin"
# Stands in for sudo: a new process that only knows what it is handed.
cat > "${work}/bin/fakesudo" <<'MOCK'
#!/usr/bin/env bash
exec env -i PATH="${PATH}" MOCK_DIR="${MOCK_DIR}" MOCK_STATE="${MOCK_STATE:-}" "$@"
MOCK
# gateway runs and is enabled; 6dainas.service is stopped and disabled.
cat > "${work}/bin/systemctl" <<'MOCK'
#!/usr/bin/env bash
case "$1" in
    is-active) [[ "$2" == 6dainas-gateway.service ]] ;;
    is-enabled)
        if [[ -n "${MOCK_STATE:-}" ]]; then echo "${MOCK_STATE}"
        elif [[ "$2" == 6dainas-gateway.service ]]; then echo enabled
        else echo disabled; fi ;;
    *) echo "$*" >> "${MOCK_DIR}/calls" ;;
esac
MOCK
chmod 0755 "${work}/bin/"*

cat > "${work}/case.sh" <<'CASE'
work="$1"
failures=0
pass() { echo "PASS  $1"; }
fail() { echo "FAIL  $1"; failures=$((failures + 1)); }
export PATH="${work}/bin:${PATH}" MOCK_DIR="${work}"
sudo_cmd="${work}/bin/fakesudo"
SIXDAINAS_SERVICES=(6dainas-gateway.service 6dainas.service)
INSTALL_TXN_ROOT="${work}/txn"
INSTALL_TXN_LIVE_DIRS=(etc/6dainas-os)
. "${work}/states.sh"
. "${work}/fn.sh"

((EUID)) || { echo "must run as a non-root user"; exit 1; }

dir=$(itx itx_begin)
if [[ "${dir}" == "${INSTALL_TXN_ROOT}"/txn-* && -d "${dir}" ]]; then
    pass "itx_begin through sudo creates a transaction"
else
    fail "itx_begin through sudo creates a transaction (got '${dir}')"
fi
[[ "$(cat "${dir}/phase" 2>/dev/null)" == INITIALIZED ]] \
    && pass "the new transaction is INITIALIZED" || fail "the new transaction is INITIALIZED"
expected=$'6dainas-gateway.service\t1\tenabled\n6dainas.service\t0\tdisabled'
[[ "$(cat "${dir}/service-state.tsv" 2>/dev/null)" == "${expected}" ]] \
    && pass "it records which services run and how they are enabled" \
    || fail "it records which services run and how they are enabled"
[[ "$(stat -c %a "${dir}")" == 700 ]] \
    && pass "the transaction directory is private" || fail "the transaction directory is private"

: > "${work}/calls"
if itx itx_undo "${dir}"; then pass "itx_undo through sudo succeeds"; else fail "itx_undo through sudo succeeds"; fi
grep -qx 'start 6dainas-gateway.service' "${work}/calls" \
    && pass "undo starts the service that ran" || fail "undo starts the service that ran"
grep -qx 'start 6dainas.service' "${work}/calls" \
    && fail "undo starts a service that was stopped" || pass "undo leaves a stopped service stopped"
grep -qx 'enable 6dainas-gateway.service' "${work}/calls" && grep -qx 'disable 6dainas.service' "${work}/calls" \
    && pass "undo puts back each unit's enabled state" || fail "undo puts back each unit's enabled state"
[[ ! -e "${dir}" ]] && pass "undo removes the transaction" || fail "undo removes the transaction"

if MOCK_STATE=bad-state itx itx_begin >/dev/null 2>&1; then
    fail "an unknown unit-file state is refused"
else
    pass "an unknown unit-file state is refused"
fi
left=$(find "${INSTALL_TXN_ROOT}" -mindepth 1 -maxdepth 1 -name 'txn-*' | wc -l)
[[ "${left}" == 0 ]] && pass "a refused begin leaves nothing behind" || fail "a refused begin leaves nothing behind"

# Stale transactions: a committed one is cleaned up; one without its service
# state cannot be undone and must stop the install.
mkdir -p "${INSTALL_TXN_ROOT}/txn-committed"
echo COMMITTED > "${INSTALL_TXN_ROOT}/txn-committed/phase"
if itx itx_recover_stale 2>/dev/null && [[ ! -e "${INSTALL_TXN_ROOT}/txn-committed" ]]; then
    pass "a committed transaction is removed"
else
    fail "a committed transaction is removed"
fi
mkdir -p "${INSTALL_TXN_ROOT}/txn-broken"
echo MUTATING > "${INSTALL_TXN_ROOT}/txn-broken/phase"
if itx itx_recover_stale 2>/dev/null; then
    fail "a transaction that cannot be undone stops the install"
else
    pass "a transaction that cannot be undone stops the install"
fi
[[ -d "${INSTALL_TXN_ROOT}/txn-broken" ]] \
    && pass "it is kept for a later retry" || fail "it is kept for a later retry"

for path in usr/bin/6dainas etc/6dainas-os/x.conf; do
    itx_valid_path "${path}" && pass "accepts ${path}" || fail "accepts ${path}"
done
for path in /etc/passwd ../etc/passwd usr/../etc/x usr//bin/x root/.ssh/x ""; do
    itx_valid_path "${path}" && fail "refuses '${path}'" || pass "refuses '${path}'"
done
exit "${failures}"
CASE

if ((EUID == 0)); then
    # Run as nobody, so the sudo path is the one under test.
    chown -R 65534:65534 "${work}"
    setpriv --reuid=65534 --regid=65534 --clear-groups bash "${work}/case.sh" "${work}"
else
    bash "${work}/case.sh" "${work}"
fi
status=$?
[[ ${status} -eq 0 ]] && echo "all checks passed" || exit 1
