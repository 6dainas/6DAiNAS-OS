#!/usr/bin/env bash
# Tests the release-signature checks in installer/install.sh and update.sh and
# scripts/release/set-signing-key.sh (issue #12).
# Run: bash tests/installer/release_signature_test.sh
set -euo pipefail

repo="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "${work}"' EXIT
fails=0

pass() { printf 'PASS  %s\n' "$1"; }
fail() { printf 'FAIL  %s\n' "$1"; fails=$((fails + 1)); }

extract() { # <script> -> the signature functions
    sed -n '/^verify_release_signature() {/,/^}/p; /^verify_release_checksums() {/,/^}/p' "$1"
}
key_in() { sed -n 's/^RELEASE_SIGNING_PUBKEY="\(.*\)"$/\1/p' "$1"; }

# ── the two installers agree with each other and with release-signing.pub ──
if diff <(extract "${repo}/installer/install.sh") <(extract "${repo}/installer/update.sh") >/dev/null \
    && [[ -n "$(extract "${repo}/installer/install.sh")" ]]; then
    pass "install.sh and update.sh carry the same signature checks"
else
    fail "signature checks differ between install.sh and update.sh"
fi
published="$( (grep -v '^#' "${repo}/installer/release-signing.pub" || true) | tr -d '[:space:]')"
for script in install.sh update.sh; do
    if [[ "$(key_in "${repo}/installer/${script}")" == "${published}" ]]; then
        pass "${script}: RELEASE_SIGNING_PUBKEY matches installer/release-signing.pub"
    else
        fail "${script}: RELEASE_SIGNING_PUBKEY differs from installer/release-signing.pub"
    fi
done

# ── nothing the update runs or ships pipes a download into a shell ────────
# Comments and the updater's own usage hint (a Show line) are not code paths.
piped="$(grep -rnE '(curl|wget)[^|]*[|][[:space:]]*(sudo[[:space:]]+)?(ba)?sh([[:space:]]|$)' \
    "${repo}/installer/update.sh" "${repo}/installer/upgrade.sh" \
    "${repo}"/services/*/build/sysroot | grep -vE '^[^:]+:[0-9]+:[[:space:]]*(#|Show )' || true)"
if [[ -z "${piped}" ]]; then
    pass "no download is piped into a shell in the update path"
else
    fail "a download is piped into a shell:"; printf '%s\n' "${piped}"
fi

# ── signatures made the way the release workflow makes them ───────────────
cd "${work}"
openssl genpkey -algorithm ed25519 -out release.key 2>/dev/null
openssl pkey -in release.key -pubout -out release.pub.pem
openssl genpkey -algorithm ed25519 -out other.key 2>/dev/null
KEY="$(openssl pkey -pubin -in release.pub.pem -outform DER | base64 -w0)"
printf '%s  linux-amd64-6dainas-gateway-v1.tar.gz\n' "$(printf a | sha256sum | cut -d' ' -f1)" > checksums.txt
sign() { # <key> <file> <out>
    openssl pkeyutl -sign -inkey "$1" -rawin -in "$2" -out "$3.bin"
    base64 -w0 "$3.bin" > "$3"; echo >> "$3"
}
sign release.key checksums.txt good.sig
sign other.key checksums.txt other.sig
cp checksums.txt tampered.txt; echo "0000000000000000000000000000000000000000000000000000000000000000  evil.tar.gz" >> tampered.txt
echo "not base64 !!" > garbage.sig

for script in install.sh update.sh; do
    # shellcheck disable=SC1090
    source <(extract "${repo}/installer/${script}")
    RELEASE_SIGNING_PUBKEY="${KEY}"
    if verify_release_signature checksums.txt good.sig; then pass "${script}: accepts a valid signature"; else fail "${script}: valid signature refused"; fi
    if verify_release_signature tampered.txt good.sig; then fail "${script}: accepted a changed checksums.txt"; else pass "${script}: refuses a changed checksums.txt"; fi
    if verify_release_signature checksums.txt other.sig; then fail "${script}: accepted another key's signature"; else pass "${script}: refuses another key's signature"; fi
    if verify_release_signature checksums.txt garbage.sig; then fail "${script}: accepted a garbage signature"; else pass "${script}: refuses a garbage signature"; fi

    # verify_release_checksums: fetches <checksums>.sig with curl, stops via Show 1
    run_checks() { # <key> <sig to serve or "none"> <checksums>
        (
            sudo_cmd=""
            RELEASE_SIGNING_PUBKEY="$1"
            SERVE="$2"
            Show() { printf 'Show %s %s\n' "$1" "$2"; if (($1 == 1)); then exit 1; fi; }
            curl() { # the installer's call: ... -o <out> <url>
                local out="" a
                while [[ $# -gt 0 ]]; do a="$1"; shift; [[ "${a}" == -o ]] && { out="$1"; shift; }; done
                [[ "${SERVE}" == none ]] && return 22
                cp "${SERVE}" "${out}"
            }
            verify_release_checksums "$3" "https://install.6dainas.cloud/releases/v1/checksums.txt.sig"
        ) > out.log 2>&1
    }
    cp checksums.txt c.txt
    if run_checks "${KEY}" good.sig c.txt && grep -q 'Release signature verified' out.log; then pass "${script}: signed release accepted"; else fail "${script}: signed release"; cat out.log; fi
    cp checksums.txt c.txt
    if run_checks "${KEY}" none c.txt; then fail "${script}: unsigned release accepted with a key configured"; else pass "${script}: unsigned release refused once a key is configured"; fi
    cp tampered.txt c.txt
    if run_checks "${KEY}" good.sig c.txt; then fail "${script}: tampered release accepted"; else pass "${script}: tampered release refused"; fi
    cp checksums.txt c.txt
    if run_checks "" none c.txt && grep -q '^Show 3' out.log; then pass "${script}: no key configured: notice, checksums only"; else fail "${script}: no-key path"; cat out.log; fi
done

# ── scripts/release/set-signing-key.sh ────────────────────────────────────
mkdir -p tree/installer tree/scripts/release
cp "${repo}/installer/install.sh" "${repo}/installer/update.sh" "${repo}/installer/release-signing.pub" tree/installer/
cp "${repo}/scripts/release/set-signing-key.sh" tree/scripts/release/
bash tree/scripts/release/set-signing-key.sh release.pub.pem > /dev/null
if [[ "$(grep -v '^#' tree/installer/release-signing.pub)" == "${KEY}" \
    && "$(key_in tree/installer/install.sh)" == "${KEY}" && "$(key_in tree/installer/update.sh)" == "${KEY}" ]]; then
    pass "set-signing-key.sh writes the key to release-signing.pub, install.sh and update.sh"
else
    fail "set-signing-key.sh"
fi
if bash tree/scripts/release/set-signing-key.sh release.key > /dev/null 2>&1; then
    fail "set-signing-key.sh accepted a private key file as the public key"
else
    pass "set-signing-key.sh refuses anything but an Ed25519 public key"
fi

echo
if [[ ${fails} -gt 0 ]]; then echo "${fails} failure(s)"; exit 1; fi
echo "all checks passed"
