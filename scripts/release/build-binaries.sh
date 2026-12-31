#!/usr/bin/env bash
# Build every 6DAiNAS-OS Go binary for one target.
#
#   scripts/release/build-binaries.sh <version> <goarch> <goarm|""> <outdir>
#
# Used by the release workflow and by CI's install test, so CI installs
# exactly what a release ships. Runs from the repository root in go.work mode.
set -euo pipefail

# shellcheck source=scripts/release/reproducible.sh
. "$(dirname "${BASH_SOURCE[0]}")/reproducible.sh"

version="${1:?version, e.g. v0.6.0}"
goarch="${2:?goarch}"
goarm="${3-}"
outdir="${4:?output directory}"

release_version="${version#v}"
# The release signing public key (#12), built into core-api for the in-app
# update. Empty until the project's key is configured.
signing_key="$( (grep -v '^#' installer/release-signing.pub || true) | tr -d '[:space:]')"
# The project's own cloud drive OAuth apps and relay (#21), from the
# environment. A provider whose values are missing is left out of the UI.
cloud_oauth_ldflags=""
cloud_oauth_var() { # <Go variable> <value>
    case "$2" in
        *[!A-Za-z0-9._~:/@-]*) echo "error: unexpected character in the value for $1" >&2; exit 1 ;;
    esac
    cloud_oauth_ldflags+=" -X github.com/IceWhaleTech/CasaOS/drivers/$1=$2"
}
cloud_oauth_var base.OAuthRelayURL "${CLOUD_OAUTH_RELAY_URL-}"
cloud_oauth_var google_drive.ClientID "${GOOGLE_DRIVE_CLIENT_ID-}"
cloud_oauth_var google_drive.ClientSecret "${GOOGLE_DRIVE_CLIENT_SECRET-}"
cloud_oauth_var dropbox.ClientID "${DROPBOX_CLIENT_ID-}"
cloud_oauth_var dropbox.ClientSecret "${DROPBOX_CLIENT_SECRET-}"
cloud_oauth_var onedrive.ClientID "${ONEDRIVE_CLIENT_ID-}"
cloud_oauth_var onedrive.ClientSecret "${ONEDRIVE_CLIENT_SECRET-}"
commit="$(git rev-parse --short HEAD 2>/dev/null || echo unknown)"
ldflags="-s -w -X main.commit=${commit} -X main.date=$(date -u -d "@${SOURCE_DATE_EPOCH}" +%Y-%m-%dT%H:%M:%SZ) \
  -X github.com/IceWhaleTech/CasaOS-Gateway/common.Version=${release_version} \
  -X github.com/IceWhaleTech/CasaOS-MessageBus/common.MessageBusVersion=${release_version} \
  -X github.com/IceWhaleTech/CasaOS-UserService/common.Version=${release_version} \
  -X github.com/IceWhaleTech/CasaOS/common.VERSION=${release_version} \
  -X github.com/IceWhaleTech/CasaOS-LocalStorage/common.Version=${release_version} \
  -X github.com/IceWhaleTech/CasaOS-AppManagement/common.AppManagementVersion=${release_version} \
  -X github.com/IceWhaleTech/CasaOS/common.ReleaseSigningPublicKey=${signing_key} \
  -X main.version=${release_version}${cloud_oauth_ldflags}"

export GOOS=linux GOARCH="${goarch}" GOARM="${goarm}" CGO_ENABLED=0
mkdir -p "${outdir}"
echo "=== Building all services (GOOS=${GOOS} GOARCH=${GOARCH} GOARM=${GOARM}) ==="
while read -r binary package; do
    go build -trimpath -ldflags "${ldflags}" -o "${outdir}/${binary}" "./${package}"
done <<'EOF'
6dainas-gateway         services/gateway
6dainas-message-bus     services/message-bus
6dainas-user-service    services/user-service
6dainas                 services/core-api
6dainas-local-storage   services/storage-service
6dainas-app-management  services/app-management
6dainas-cli             apps/cli
EOF
