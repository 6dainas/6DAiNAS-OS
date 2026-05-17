#!/usr/bin/env bash
# Populate a fresh container's filesystem with a realistic v0.5.x install
# layout so the migration script has something to chew on. Used by every
# scenario before invoking 6dainas-migrate-paths.
#
# Args:
#   $1  app_count     (default 10)  — number of fake apps under /var/lib/casaos/apps/
#   $2  appdata_kb    (default 100) — total fake-data bytes per app under AppData/

set -euo pipefail

APP_COUNT="${1:-10}"
APPDATA_KB="${2:-100}"

mkdir -p \
    /etc/casaos/start.d \
    /var/run/casaos \
    /var/log/casaos \
    /var/lib/casaos/db \
    /var/lib/casaos/apps \
    /var/lib/casaos/AppData \
    /var/lib/casaos/appstore \
    /var/lib/casaos/www \
    /usr/share/casaos/shell

# ── /etc/casaos — sample-style configs (live files copied from .sample at install)
cat > /etc/casaos/gateway.ini <<'EOF'
[common]
runtimepath=/var/run/casaos
[gateway]
port=80
EOF
cat > /etc/casaos/casaos.conf <<'EOF'
[app]
DBPath = /var/lib/casaos
LogPath = /var/log/casaos
ShellPath = /usr/share/casaos/shell
EOF
echo "DBPath = /var/lib/casaos" > /etc/casaos/user-service.conf
echo "DBPath = /var/lib/casaos" > /etc/casaos/message-bus.conf
echo "DBPath = /var/lib/casaos" > /etc/casaos/local-storage.conf
echo "AppStorePath = /var/lib/casaos/appstore" > /etc/casaos/app-management.conf
echo "FAKE_ENV_VAR=hello" > /etc/casaos/env

# ── /var/run/casaos — service-discovery URL files
echo "http://127.0.0.1:30001" > /var/run/casaos/gateway.url
echo "http://127.0.0.1:30002" > /var/run/casaos/management.url
echo "http://127.0.0.1:30003" > /var/run/casaos/message-bus.url
echo "http://127.0.0.1:30004" > /var/run/casaos/user-service.url
echo "http://127.0.0.1:30005" > /var/run/casaos/casaos.url
echo '{"/":""}' > /var/run/casaos/routes.json

# ── /var/log/casaos — fake per-service logs
for svc in gateway message-bus user-service core-api local-storage app-management; do
    printf "%s — fake log line for %s\n" "$(date)" "${svc}" > "/var/log/casaos/${svc}.log"
done

# ── /var/lib/casaos/db — fake SQLite DBs (just dummy bytes; migration only mv's them)
for db in casaOS.db user.db local-storage.db message-bus.db; do
    head -c 4096 /dev/urandom > "/var/lib/casaos/db/${db}"
done
echo '{"version":"0.5.4"}' > /var/lib/casaos/db/local-storage.json

# ── /var/lib/casaos/apps — N fake apps each with compose + AppData
for i in $(seq 1 "${APP_COUNT}"); do
    app="testapp-${i}"
    mkdir -p "/var/lib/casaos/apps/${app}"
    cat > "/var/lib/casaos/apps/${app}/docker-compose.yml" <<EOF
# generated for migration testing
name: ${app}
services:
  app:
    image: nginx:alpine
    volumes:
      - /var/lib/casaos/AppData/${app}/data:/data
      - /var/lib/casaos/AppData/${app}/config:/config
      - /var/log/casaos/${app}.log:/app.log
    environment:
      DATA_DIR: /var/lib/casaos/AppData/${app}
EOF
    mkdir -p "/var/lib/casaos/AppData/${app}/data" "/var/lib/casaos/AppData/${app}/config"
    head -c "$((APPDATA_KB * 1024))" /dev/urandom > "/var/lib/casaos/AppData/${app}/data/blob.bin"
    echo "fake_config=app${i}" > "/var/lib/casaos/AppData/${app}/config/config.ini"
done

# ── /var/lib/casaos/appstore — fake catalog
echo "fake-appstore-cache" > /var/lib/casaos/appstore/MANIFEST
echo "fake-www-content" > /var/lib/casaos/www/index.html

# ── /usr/share/casaos/shell — fake shell helpers
cat > /usr/share/casaos/shell/usb-mount.sh <<'EOF'
#!/bin/bash
echo "fake usb-mount helper"
EOF
chmod +x /usr/share/casaos/shell/usb-mount.sh

echo "[seed] populated v0.5.x legacy layout:"
echo "  /etc/casaos:             $(find /etc/casaos -type f | wc -l) files"
echo "  /var/run/casaos:         $(find /var/run/casaos -type f | wc -l) files"
echo "  /var/log/casaos:         $(find /var/log/casaos -type f | wc -l) files"
echo "  /var/lib/casaos/db:      $(find /var/lib/casaos/db -type f | wc -l) files"
echo "  /var/lib/casaos/apps:    ${APP_COUNT} apps"
echo "  /var/lib/casaos/AppData: $(du -sh /var/lib/casaos/AppData | cut -f1)"
echo "  /usr/share/casaos:       $(find /usr/share/casaos -type f | wc -l) files"
