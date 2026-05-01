#!/bin/bash
set -euo pipefail

BASE="/home/pmpksamy/work/6DAiNAS-OS"
LOGD="/var/log/casaos"
RUND="/var/run/casaos"
mkdir -p "$LOGD" "$RUND"

# helper: wait for TCP port
wait_port() {
  local hostport="$1" name="$2" secs="${3:-30}"
  for i in $(seq "$secs"); do
    if ss -ltn "( sport = :${hostport##*:} )" | grep -q LISTEN; then
      echo "✅ $name up on $hostport"
      return 0
    fi
    sleep 1
  done
  echo "❌ $name not up on $hostport"
  exit 1
}

echo "🚀 Starting 6DAiNAS OS Services..."

# 1) MessageBus
cd "$BASE/CasaOS-MessageBus"
nohup sudo -E ./output/message-bus >"$LOGD/message-bus.log" 2>&1 &
sleep 1
MB_URL="$(cat $RUND/message-bus.url 2>/dev/null || echo)"
[ -z "$MB_URL" ] && { echo "waiting message-bus.url..."; sleep 1; MB_URL="$(cat $RUND/message-bus.url)"; }
wait_port "${MB_URL#http://}" "MessageBus"

# 2) UserService
cd "$BASE/CasaOS-UserService"
nohup sudo -E ./output/user-service >"$LOGD/user-service.log" 2>&1 &
sleep 1
US_URL="$(cat $RUND/user-service.url)"
wait_port "${US_URL#http://}" "UserService"

# 3) AppManagement
cd "$BASE/CasaOS-AppManagement"
export DOCKER_HOST=unix:///var/run/docker.sock
nohup sudo -E ./output/app-management >"$LOGD/app-management.log" 2>&1 &
sleep 1
AM_URL="$(cat $RUND/app-management.url 2>/dev/null || echo 'http://127.0.0.1:36023')"
wait_port "${AM_URL#http://}" "AppManagement"

# 4) Gateway (management + static + :80)
cd "$BASE/CasaOS-Gateway"
nohup sudo -E ./output/management >"$LOGD/gateway.log" 2>&1 &
sleep 1
MGMT_URL="$(cat $RUND/management.url)"
wait_port "${MGMT_URL#http://}" "Gateway Management"
wait_port "[::]:80" "Gateway :80" 30

# 5) CasaOS main
cd "$BASE/6DAiNAS-OS"
nohup sudo -E ./output/linux_amd64/casaos >"$LOGD/casaos.log" 2>&1 &
sleep 1
CS_URL="$(cat $RUND/casaos.url 2>/dev/null || echo 'http://127.0.0.1:80')"
echo "➡️  Open: $CS_URL"

echo "✅ All core services started!"
