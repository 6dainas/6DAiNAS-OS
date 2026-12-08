#!/usr/bin/env bash
# verify_model (installer/ai/provision-ollama-cpu.sh) against the /api/tags
# format real Ollama returns: the digest is bare hex, without "sha256:".
# The install-validation mock used the prefixed form, so CI passed while
# every real update failed with "did not match the release-pinned digest".
set -uo pipefail
cd "$(dirname "$0")/../.." || exit 1

failures=0
pass() { echo "PASS  $1"; }
fail() { echo "FAIL  $1"; failures=$((failures + 1)); }

work="$(mktemp -d)"
trap 'rm -rf "${work}"' EXIT
{
    sed -n '/^readonly SIXDAINAS_OLLAMA_MODEL=/p; /^readonly SIXDAINAS_OLLAMA_MODEL_DIGEST=/p' installer/ai/ollama-pins.env
    sed -n '/^verify_model() {/,/^}/p' installer/ai/provision-ollama-cpu.sh
} > "${work}/fn.sh"
grep -q '^verify_model() {' "${work}/fn.sh" || { echo "verify_model not found"; exit 1; }
hex=$(sed -n 's/^readonly SIXDAINAS_OLLAMA_MODEL_DIGEST="sha256:\(.*\)"$/\1/p' installer/ai/ollama-pins.env)

check() { # <label> <expect ok|fail> <tags json>
    printf '%s' "$3" > "${work}/tags.json"
    if bash -c '
        state_dir="$1"; endpoint=http://127.0.0.1:11435
        bounded_timeout() { shift; "$@"; }
        curl() { local out=""; while [[ $# -gt 0 ]]; do [[ $1 == --output ]] && { out=$2; shift; }; shift; done; cp "$state_dir/tags.json" "$out"; }
        . "$state_dir/fn.sh"
        verify_model' _ "${work}"; then
        [[ $2 == ok ]] && pass "$1" || fail "$1 (accepted)"
    else
        [[ $2 == fail ]] && pass "$1" || fail "$1 (refused)"
    fi
}

check "real Ollama format: bare hex digest" ok \
    "{\"models\":[{\"name\":\"qwen3:0.6b\",\"model\":\"qwen3:0.6b\",\"digest\":\"${hex}\",\"size\":522653767}]}"
check "sha256:-prefixed digest" ok \
    "{\"models\":[{\"name\":\"qwen3:0.6b\",\"digest\":\"sha256:${hex}\"}]}"
check "different digest is refused" fail \
    '{"models":[{"name":"qwen3:0.6b","digest":"0000000000000000000000000000000000000000000000000000000000000000"}]}'
check "pinned digest on another model is refused" fail \
    "{\"models\":[{\"name\":\"other:1b\",\"digest\":\"${hex}\"},{\"name\":\"qwen3:0.6b\",\"digest\":\"ffff\"}]}"
check "no models is refused" fail '{"models":[]}'

[[ ${failures} -eq 0 ]] && echo "all checks passed" || exit 1
