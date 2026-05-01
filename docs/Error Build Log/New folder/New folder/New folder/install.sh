#!/usr/bin/env bash
set -euo pipefail


# ===== config =====
BRAND_NAME="6DAiNAS OS"
SERVICE_PREFIX="6dainas"
INSTALL_ROOT="/usr/local/lib/6dainas"
BIN_DIR="$INSTALL_ROOT/bin"
ETC_DIR="/etc/6dainas"

# Keep CasaOS paths because binaries hardcode /var/run/casaos etc.
RUN_DIR="/var/run/6dainas-os"
VAR_LOG="/var/log/6dainas-os"
VAR_LIB="/var/lib/6dainas-os"
WWW_DIR="$VAR_LIB/www"



# --- GitHub auth for private repo downloads ---
GH_HEADER=()
if [ -n "${GH_TOKEN:-}" ]; then
  GH_HEADER=(-H "Authorization: Bearer $GH_TOKEN")
fi
ghget() { curl -fsSL "${GH_HEADER[@]}" -L "$@"; }

RELEASE_BASE="https://github.com/pmpksamy/6DAiNAS-OS/releases/latest/download"
UI_ARCHIVE="ui-static.tar.gz"



say(){ printf "\033[1;32m%s\033[0m\n" "$*"; }
warn(){ printf "\033[1;33m%s\033[0m\n" "$*"; }
die(){ printf "\033[1;31mERROR: %s\033[0m\n" "$*" >&2; exit 1; }

need_root(){ [ "${EUID:-$(id -u)}" -eq 0 ] || die "run with sudo"; }

apt_install() {
  export DEBIAN_FRONTEND=noninteractive
  apt-get update -y
  apt-get install -y curl ca-certificates jq unzip tar lsb-release gnupg
}

install_docker() {
  if ! command -v docker >/dev/null 2>&1; then
    say "Installing Docker..."
    apt-get install -y docker.io
    systemctl enable --now docker
  fi
}

layout() {
  install -d -m 0755 "$BIN_DIR" "$ETC_DIR" "$RUN_DIR" "$VAR_LOG" "$VAR_LIB" "$WWW_DIR"
  cat >/etc/tmpfiles.d/${SERVICE_PREFIX}.conf <<EOF
d $RUN_DIR 0755 root root -
EOF
  systemd-tmpfiles --create
  ln -sfn "$RUN_DIR"  /var/run/casaos  || true
  ln -sfn "$VAR_LIB"  /var/lib/casaos  || true
}





fetch_bins() {
  say "Downloading 6DAiNAS services..."
  # names must match release assets exactly
  for f in management message-bus user-service app-management 6dainas; do
    ghget "$RELEASE_BASE/$f" -o "$BIN_DIR/$f"
    chmod +x "$BIN_DIR/$f"
  done
}


deploy_ui() {
  say "Deploying branded UI..."
  ghget "$RELEASE_BASE/${UI_ARCHIVE}" -o /tmp/${UI_ARCHIVE}
  rm -rf "$WWW_DIR"/* || true
  tar -xzf /tmp/${UI_ARCHIVE} -C "$WWW_DIR"
}



routes_writer() {
  cat >/usr/local/bin/${SERVICE_PREFIX}-routes <<EOF
#!/usr/bin/env bash
set -euo pipefail
RUN_DIR="$RUN_DIR"
ROUTES="\$RUN_DIR/routes.json"
get(){ tr -d '\r\n' < "\$RUN_DIR/\$1"; }
MB_URL=\$(get message-bus.url)
US_URL=\$(get user-service.url)
AM_URL=\$(get app-management.url)
ST_URL=\$( [ -s "\$RUN_DIR/static.url" ] && get static.url || echo "" )
tmp=\$(mktemp)
cat >"\$tmp" <<JSON
{
  "routes": [
    { "path": "/v2/message_bus/",    "upstream": "\${MB_URL}/" },
    { "path": "/v2/user/",           "upstream": "\${US_URL}/" },
    { "path": "/v2/app_management/", "upstream": "\${AM_URL}/" }
    \${ST_URL:+, { "path": "/", "upstream": "\${ST_URL}/" }}
  ]
}
JSON
mv "\$tmp" "\$ROUTES"
chmod 0644 "\$ROUTES"
echo "routes.json -> \$ROUTES"
EOF
  chmod +x /usr/local/bin/${SERVICE_PREFIX}-routes
}

systemd_units() {
  # MessageBus
  cat >/etc/systemd/system/${SERVICE_PREFIX}-message-bus.service <<EOF
[Unit]
Description=${BRAND_NAME} MessageBus
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
ExecStartPre=/usr/bin/install -d -m 0755 $RUN_DIR
ExecStart=$BIN_DIR/message-bus
Restart=on-failure
RestartSec=2

[Install]
WantedBy=multi-user.target
EOF

  # UserService
  cat >/etc/systemd/system/${SERVICE_PREFIX}-user-service.service <<EOF
[Unit]
Description=${BRAND_NAME} UserService
After=${SERVICE_PREFIX}-message-bus.service
Wants=${SERVICE_PREFIX}-message-bus.service

[Service]
Type=simple
ExecStartPre=/usr/bin/install -d -m 0755 $RUN_DIR
ExecStart=$BIN_DIR/user-service
Restart=on-failure
RestartSec=2

[Install]
WantedBy=multi-user.target
EOF

  # AppManagement
  cat >/etc/systemd/system/${SERVICE_PREFIX}-app-management.service <<EOF
[Unit]
Description=${BRAND_NAME} AppManagement
After=docker.service ${SERVICE_PREFIX}-message-bus.service
Wants=docker.service ${SERVICE_PREFIX}-message-bus.service

[Service]
Type=simple
Environment=DOCKER_HOST=unix:///var/run/docker.sock
ExecStartPre=/usr/bin/install -d -m 0755 $RUN_DIR
ExecStart=$BIN_DIR/app-management
Restart=on-failure
RestartSec=2

[Install]
WantedBy=multi-user.target
EOF

  # Gateway/Management (writes static.url itself; serves :80)
  cat >/etc/systemd/system/${SERVICE_PREFIX}-gateway.service <<EOF
[Unit]
Description=${BRAND_NAME} Gateway
After=${SERVICE_PREFIX}-message-bus.service ${SERVICE_PREFIX}-user-service.service ${SERVICE_PREFIX}-app-management.service
Wants=${SERVICE_PREFIX}-message-bus.service ${SERVICE_PREFIX}-user-service.service ${SERVICE_PREFIX}-app-management.service

[Service]
Type=simple
ExecStartPre=/usr/bin/install -d -m 0755 $RUN_DIR
# wait all urls
ExecStartPre=/bin/sh -c 'for f in message-bus.url user-service.url app-management.url; do for i in $(seq 30); do [ -s $RUN_DIR/$f ] && break; sleep 1; done; done'
# publish static site to 127.0.0.1:<port> and write static.url (done by gateway binary)
ExecStart=$BIN_DIR/management
Restart=on-failure
RestartSec=2

[Install]
WantedBy=multi-user.target
EOF

  # Core (optional)
  cat >/etc/systemd/system/${SERVICE_PREFIX}-core.service <<EOF
[Unit]
Description=${BRAND_NAME} Core
After=${SERVICE_PREFIX}-gateway.service
Wants=${SERVICE_PREFIX}-gateway.service

[Service]
Type=simple
ExecStartPre=/usr/bin/install -d -m 0755 $RUN_DIR
ExecStart=$BIN_DIR/6dainas
Restart=on-failure
RestartSec=2

[Install]
WantedBy=multi-user.target
EOF
}

start_all() {
  systemctl daemon-reload
  systemctl enable --now ${SERVICE_PREFIX}-message-bus.service
  systemctl enable --now ${SERVICE_PREFIX}-user-service.service
  systemctl enable --now ${SERVICE_PREFIX}-app-management.service
  systemctl enable --now ${SERVICE_PREFIX}-gateway.service
  systemctl enable --now ${SERVICE_PREFIX}-core.service || true

  # write routes.json after services expose .url
  for i in $(seq 30); do
    [ -s "$RUN_DIR/message-bus.url" ] && [ -s "$RUN_DIR/user-service.url" ] && [ -s "$RUN_DIR/app-management.url" ] && break
    sleep 1
  done
  /usr/local/bin/${SERVICE_PREFIX}-routes || true
}

post_msg() {
  echo
  say "$BRAND_NAME installed."
  echo "URLs:"
  ls -1 $RUN_DIR/*.url || true
  echo
  echo "Open:  http://$(hostname -I | awk '{print $1}')/  (or http://127.0.0.1/)"
}

main() {
  need_root
  say "Installing $BRAND_NAME ..."
  apt_install
  install_docker
  layout
  fetch_bins
  deploy_ui
  routes_writer
  systemd_units
  start_all
  post_msg
}
main "$@"
