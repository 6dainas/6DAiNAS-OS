#!/usr/bin/env bash
# Tests pull_image() in installer/ai/provision-ollama-cpu.sh: the 3.3 GB runtime
# image has its own time limit, and a dropped connection is retried.
# Run: bash tests/installer/ai_image_pull_test.sh
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/../.."
work="$(mktemp -d)"
trap 'rm -rf "${work}"' EXIT
fails=0
sed -n '/^pull_image() {/,/^}/p' installer/ai/provision-ollama-cpu.sh > "${work}/fn.sh"
grep -q '^pull_image() {' "${work}/fn.sh" || { echo "pull_image not found"; exit 1; }

# A docker that logs each call, then behaves as MODE says.
cat > "${work}/docker" <<'EOF'
#!/usr/bin/env bash
echo "$*" >> "${WORK}/calls"
case ${MODE} in
    ok) echo progress ;;
    slow) exec sleep 30 ;;
    drop-once) [[ $(wc -l < "${WORK}/calls") -gt 1 ]] || { echo "connection reset" >&2; exit 1; } ;;
    broken) echo "no such host" >&2; exit 1 ;;
esac
EOF
chmod +x "${work}/docker"

check() { # <label> <mode> <limit> <expected status> <expected calls> <expected output>
    local status=0 calls
    : > "${work}/calls"
    WORK="${work}" MODE="$2" PATH="${work}:${PATH}" bash -c '
        image=example/image@sha256:abc; image_pull_timeout_seconds=$2
        sleep() { :; }
        . "$1/fn.sh"
        pull_image' _ "${work}" "$3" > "${work}/out" 2>&1 || status=$?
    calls=$(grep -c '^image pull example/image@sha256:abc$' "${work}/calls" || true)
    if [[ ${status} == "$4" && ${calls} == "$5" ]] && [[ "$(< "${work}/out")" == *"$6"* ]]; then
        printf 'PASS  %s\n' "$1"
    else
        printf 'FAIL  %s (status %s, %s pulls)\n' "$1" "${status}" "${calls}"
        fails=$((fails + 1))
    fi
}

check "a download succeeds and shows progress" ok 60 0 1 progress
check "a dropped connection is retried" drop-once 60 0 2 "connection reset"
check "a real failure stops after 3 tries and shows Docker's error" broken 60 1 3 "no such host"
check "the time limit is reported as 124 and not retried" slow 1 124 1 ""

[[ ${fails} -eq 0 ]] || exit 1
