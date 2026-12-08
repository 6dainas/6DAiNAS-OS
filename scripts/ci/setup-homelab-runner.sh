#!/usr/bin/env bash
# Install a GitHub Actions self-hosted runner for 6dainas/6DAiNAS-OS on a
# home-lab machine, so CI and releases do not use GitHub-hosted minutes.
#
# Run it yourself, in your own terminal (not through a chat or a log):
#
#   sudo bash scripts/ci/setup-homelab-runner.sh
#
# It asks for a registration token without echoing it. Get the token from the
# repository owner's account: Settings > Actions > Runners > New self-hosted
# runner (Linux, x64); it is the value after --token. It expires in an hour.
#
# Then set the repository variable CI_RUNNER to the label below
# (Settings > Secrets and variables > Actions > Variables). Jobs run here
# while it is set; delete it to go back to GitHub-hosted runners.
#
# What it sets up:
#   - a system user, ghrunner, in the docker group (the install test needs
#     Docker; docker group membership is root-equivalent on this machine)
#   - the runner, verified against the SHA-256 in its release notes, under
#     RUNNER_ROOT (default: on /DATA, not the root disk)
#   - a job-started and job-completed hook that removes the fixed /tmp paths
#     the workflows use and the install-test image, since this runner is
#     reused between jobs
#   - a systemd service that starts the runner at boot
#
# Environment overrides: RUNNER_ROOT, RUNNER_NAME, RUNNER_LABEL, RUNNER_USER.

set -euo pipefail

REPO_URL="https://github.com/6dainas/6DAiNAS-OS"
RUNNER_ROOT="${RUNNER_ROOT:-/DATA/Storage/Developer-FastSSD/actions-runner}"
RUNNER_USER="${RUNNER_USER:-ghrunner}"
RUNNER_NAME="${RUNNER_NAME:-$(hostname -s)-homelab}"
RUNNER_LABEL="${RUNNER_LABEL:-6dainas-homelab}"
RUNNER_DIR="${RUNNER_ROOT}/runner"
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

die() { echo "ERROR: $*" >&2; exit 1; }

[ "$(id -u)" -eq 0 ] || die "run with sudo"
[ "$(uname -m)" = "x86_64" ] || die "only x86_64 is supported by this script"
command -v docker >/dev/null || die "docker is not installed"
getent group docker >/dev/null || die "the docker group does not exist"

missing=()
for tool in git curl jq python3 openssl tar shellcheck; do
  command -v "${tool}" >/dev/null || missing+=("${tool}")
done
if [ "${#missing[@]}" -gt 0 ]; then
  echo "Installing missing tools: ${missing[*]}"
  apt-get update -qq
  apt-get install -y -qq "${missing[@]}"
fi

if [ -e "${RUNNER_DIR}/.runner" ]; then
  die "a runner is already configured in ${RUNNER_DIR}; remove it first (sudo ./svc.sh uninstall; sudo -u ${RUNNER_USER} ./config.sh remove)"
fi

# --- user -----------------------------------------------------------------
mkdir -p "${RUNNER_ROOT}"
if ! id "${RUNNER_USER}" >/dev/null 2>&1; then
  useradd --system --create-home --home-dir "${RUNNER_ROOT}/home" \
    --shell /bin/bash "${RUNNER_USER}"
fi
usermod -aG docker "${RUNNER_USER}"
mkdir -p "${RUNNER_DIR}"
chown "${RUNNER_USER}:" "${RUNNER_ROOT}" "${RUNNER_DIR}"
chmod 750 "${RUNNER_ROOT}"

# --- runner download, checked against the release notes' SHA-256 ----------
release_json="$(curl -fsSL https://api.github.com/repos/actions/runner/releases/latest)"
version="$(jq -r '.tag_name' <<<"${release_json}" | sed 's/^v//')"
expected="$(jq -r '.body' <<<"${release_json}" \
  | sed -n 's/.*<!-- BEGIN SHA linux-x64 -->\([0-9a-f]\{64\}\)<!-- END SHA linux-x64 -->.*/\1/p' | head -1)"
[ -n "${version}" ] && [ -n "${expected}" ] || die "could not read the runner version or checksum"
tarball="actions-runner-linux-x64-${version}.tar.gz"
tmp="$(mktemp -d)"
trap 'rm -rf "${tmp}"' EXIT
echo "Downloading runner ${version}"
curl -fsSL -o "${tmp}/${tarball}" \
  "https://github.com/actions/runner/releases/download/v${version}/${tarball}"
actual="$(sha256sum "${tmp}/${tarball}" | cut -d' ' -f1)"
[ "${actual}" = "${expected}" ] || die "checksum mismatch for ${tarball}"
tar -xzf "${tmp}/${tarball}" -C "${RUNNER_DIR}"
chown -R "${RUNNER_USER}:" "${RUNNER_DIR}"
"${RUNNER_DIR}/bin/installdependencies.sh" >/dev/null

# --- cleanup hook -----------------------------------------------------------
install -m 0755 -o root -g root "${SCRIPT_DIR}/homelab-runner-cleanup.sh" \
  "${RUNNER_ROOT}/cleanup.sh"
{
  echo "ACTIONS_RUNNER_HOOK_JOB_STARTED=${RUNNER_ROOT}/cleanup.sh"
  echo "ACTIONS_RUNNER_HOOK_JOB_COMPLETED=${RUNNER_ROOT}/cleanup.sh"
} >>"${RUNNER_DIR}/.env"

# --- register -----------------------------------------------------------------
read -rsp "Registration token (input hidden): " token
echo
[ -n "${token}" ] || die "no token given"
cd "${RUNNER_DIR}"
sudo -u "${RUNNER_USER}" ./config.sh --unattended --url "${REPO_URL}" \
  --token "${token}" --name "${RUNNER_NAME}" --labels "${RUNNER_LABEL}" \
  --work _work --replace
unset token

# --- service --------------------------------------------------------------------
./svc.sh install "${RUNNER_USER}"
./svc.sh start

cat <<EOF

Runner "${RUNNER_NAME}" is registered and running with label "${RUNNER_LABEL}".
Next: set the repository variable CI_RUNNER=${RUNNER_LABEL}
  (Settings > Secrets and variables > Actions > Variables).
Status:  sudo ${RUNNER_DIR}/svc.sh status
Remove:  sudo ${RUNNER_DIR}/svc.sh uninstall && sudo -u ${RUNNER_USER} ${RUNNER_DIR}/config.sh remove --token <removal token>
EOF
