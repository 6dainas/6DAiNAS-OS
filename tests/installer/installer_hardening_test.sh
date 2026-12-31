#!/usr/bin/env bash
# Nothing unverified, from the caller's directory or from a directory other
# users can write to is run as root during an install or update (#37), and
# the units keep retrying (#44).
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/../.."
repo="${PWD}"

work="$(mktemp -d)"
trap 'rm -rf "${work}"' EXIT
fail() { echo "FAIL: $*" >&2; exit 1; }
pass() { echo "ok: $*"; }

# ── no downloaded scripts, no plain HTTP, no shared temp directory ──────────
code() { grep -vE '^\s*#' "$1"; }
for script in installer/*.sh; do
    if code "${script}" | grep -nE '(curl|wget)[^|]*\|\s*(\$\{sudo_cmd\}\s*)?(sudo\s+)?(ba)?sh\b' | grep -v 'Show '; then
        fail "${script} pipes a download into a shell"
    fi
    if code "${script}" | grep -nE 'curl' | grep -E 'http://' | grep -vE 'http://(127\.0\.0\.1|localhost|\[::1\])'; then
        fail "${script} downloads over plain HTTP"
    fi
    if code "${script}" | grep -nE '=("|)/tmp/[^X]*$'; then fail "${script} uses a predictable name in /tmp"; fi
done
[[ -z "$(find services -path '*/build/scripts/migration/*' -type f)" ]] || fail "a legacy migration hook is back"
for script in installer/install.sh installer/update.sh; do
    grep -qx 'TMP_ROOT=/var/cache/6dainas-installer' "${script}" || fail "${script}: TMP_ROOT is not root-owned"
done
pass "installers run no unverified downloads"

# ── upgrade.sh never runs the caller's ./update.sh ──────────────────────────
mkdir -p "${work}/cwd" "${work}/bin" "${work}/pair"
echo 'echo PLANTED' > "${work}/cwd/update.sh"
chmod +x "${work}/cwd/update.sh"
printf '#!/bin/sh\necho "echo official \\$1"\n' > "${work}/bin/curl"
chmod +x "${work}/bin/curl"
out="$(cd "${work}/cwd" && PATH="${work}/bin:${PATH}" bash -s -- arg < "${repo}/installer/upgrade.sh")"
[[ "${out}" == "official arg" ]] || fail "piped upgrade.sh ran: ${out}"
cp installer/upgrade.sh "${work}/pair/"; echo 'echo "paired $1"' > "${work}/pair/update.sh"
out="$(cd "${work}/cwd" && bash "${work}/pair/upgrade.sh" arg)"
[[ "${out}" == "paired arg" ]] || fail "upgrade.sh next to update.sh ran: ${out}"
pass "upgrade.sh never runs update.sh from the current directory"

# ── Docker repository choice and key check ──────────────────────────────────
sed -n '/^Docker_Key_Valid() {/,/^}/p;/^Docker_Apt_Release() {/,/^}/p' installer/install.sh > "${work}/docker.sh"
# shellcheck source=/dev/null
. "${work}/docker.sh"
release() { printf '%s\n' "$2" > "${work}/os-release"; [[ "$(Docker_Apt_Release "${work}/os-release" || echo none)" == "$1" ]] || fail "$2 → $(Docker_Apt_Release "${work}/os-release")"; }
release "ubuntu noble" $'ID=ubuntu\nID_LIKE=debian\nVERSION_CODENAME=noble\nUBUNTU_CODENAME=noble'
release "ubuntu noble" $'ID=linuxmint\nID_LIKE="ubuntu debian"\nVERSION_CODENAME=wilma\nUBUNTU_CODENAME=noble'
release "debian trixie" $'ID=debian\nVERSION_CODENAME=trixie'
release "debian bookworm" $'ID=raspbian\nID_LIKE=debian\nVERSION_CODENAME=bookworm'
release "debian bookworm" $'ID=lmde\nID_LIKE=debian\nVERSION_CODENAME=faye\nDEBIAN_CODENAME=bookworm'
release none $'ID=fedora\nVERSION_CODENAME=""'
release none $'ID=kali\nID_LIKE=debian\nVERSION_CODENAME=kali-rolling'
if command -v gpg > /dev/null; then
    export GNUPGHOME="${work}/gnupg"; mkdir -m 0700 "${GNUPGHOME}"
    for name in good other; do
        gpg --batch --quiet --pinentry-mode loopback --passphrase '' --quick-gen-key "${name}" ed25519 sign never 2>/dev/null
        gpg --batch --armor --export "${name}" > "${work}/${name}.asc"
    done
    DOCKER_KEY_FINGERPRINT="$(gpg --batch --with-colons --list-keys good | awk -F: '$1 == "fpr" { print $10; exit }')"
    gpg --batch --armor --export good other > "${work}/both.asc"
    # As on a new system: no ~/.gnupg yet.
    (unset GNUPGHOME; HOME="${work}/newhome" Docker_Key_Valid "${work}/good.asc") || fail "the expected key was refused"
    if Docker_Key_Valid "${work}/other.asc"; then fail "another key was accepted"; fi
    if Docker_Key_Valid "${work}/both.asc"; then fail "a second key in the file was accepted"; fi
    echo '<html>' > "${work}/none.asc"
    if Docker_Key_Valid "${work}/none.asc"; then fail "a file without a key was accepted"; fi
    gpgconf --kill all 2>/dev/null || true
else
    echo "skip: gpg is not installed"
fi
pass "Docker comes from the right repository, with the right key only"

# ── units ───────────────────────────────────────────────────────────────────
for unit in 6dainas-gateway 6dainas-message-bus 6dainas-user-service 6dainas 6dainas-local-storage 6dainas-app-management; do
    file="$(find services -name "${unit}.service" -path '*/systemd/system/*')"
    for line in 'Restart=always' 'RestartSec=5s' 'StartLimitIntervalSec=0'; do
        grep -qx "${line}" "${file}" || fail "${unit}: ${line} is missing"
    done
done
pass "units keep retrying"
echo "PASS: installer hardening"
