#!/bin/bash
set -euo pipefail

BASE="/home/pmpksamy/work/6DAiNAS-OS"
LOGD="/var/log/6DAiNAS-OS"
RUND="/var/run/6DAiNAS-OS"
mkdir -p "$LOGD" "$RUND"

echo "🚀 Starting 6DAiNAS OS Services..."

wait_for_file() {
  local f="$1" label="$2" tries="${3:-30}"
  for i in $(seq "$tries"); do
    if [ -s "$f" ]; then return 0; fi
    echo "waiting $label... ($i/$tries)"
    sleep 1
  done
  return 1
}

wait_port() {
  local hostport="$1" name="$2" secs="${3:-30}"
  local port="${hostport##*:}"
  for i in $(seq "$secs"); do
    if ss -ltn 2>/dev/null | grep -qE "LISTEN.+:${port}\b"; then
      echo "✅ $name up on $hostport"
      return 0
    fi
    sleep 1
  done
  echo "❌ $name not up on $hostport"
  return 1
}

read_url() {
  local f="$1" def="${2:-}" v=""
  if [ -f "$f" ]; then v="$(tr -d '\r\n' < "$f")"; fi
  if [ -n "$v" ]; then echo "$v"; else echo "$def"; fi
}

# ========== 1) Gateway / Management ==========
cd "$BASE/6DAiNAS-OS-Gateway"
nohup ./output/management >"$LOGD/gateway.log" 2>&1 &
sleep 1

if ! wait_for_file "$RUND/management.url" "management.url"; then
  echo "❌ Management failed: no $RUND/management.url"
  tail -n 100 "$LOGD/gateway.log" || true
  exit 1
fi

MGMT_URL="$(read_url "$RUND/management.url")"
echo "🔗 Gateway Management: $MGMT_URL"

if ! curl -fsS --max-time 3 "$MGMT_URL/ping" >/dev/null; then
  echo "❌ Management /ping is not responding at $MGMT_URL"
  tail -n 100 "$LOGD/gateway.log" || true
  exit 1
fi

ss -ltn | grep -qE 'LISTEN.+:80\b' && echo "✅ Gateway :80 listening"

# ========== 2) MessageBus ==========
cd "$BASE/6DAiNAS-OS-MessageBus"
nohup ./output/message-bus >"$LOGD/message-bus.log" 2>&1 &
sleep 1

if ! wait_for_file "$RUND/message-bus.url" "message-bus.url" 30; then
  echo "❌ MessageBus failed: no $RUND/message-bus.url"
  tail -n 100 "$LOGD/message-bus.log" || true
  exit 1
fi
MB_URL="$(read_url "$RUND/message-bus.url")"
wait_port "${MB_URL#http://}" "MessageBus" 30
echo "🔗 MessageBus: $MB_URL"

# ========== 3) UserService ==========
cd "$BASE/6DAiNAS-OS-UserService"
nohup ./output/user-service >"$LOGD/user-service.log" 2>&1 &
sleep 1
if ! wait_for_file "$RUND/user-service.url" "user-service.url"; then
  echo "❌ UserService failed: no $RUND/user-service.url"
  tail -n 100 "$LOGD/user-service.log" || true
  exit 1
fi
US_URL="$(read_url "$RUND/user-service.url")"
wait_port "${US_URL#http://}" "UserService" 30
echo "🔗 UserService: $US_URL"

# ========== 4) AppManagement ==========
cd "$BASE/6DAiNAS-OS-AppManagement"
export DOCKER_HOST=unix:///var/run/docker.sock
nohup ./output/app-management >"$LOGD/app-management.log" 2>&1 &
sleep 1
if ! wait_for_file "$RUND/app-management.url" "app-management.url" 30; then
  echo "❌ AppManagement failed: no $RUND/app-management.url"
  tail -n 120 "$LOGD/app-management.log" || true
  exit 1
fi
AM_URL="$(read_url "$RUND/app-management.url")"
wait_port "${AM_URL#http://}" "AppManagement" 30
echo "🔗 AppManagement: $AM_URL"

# ========== 5) Main 6DAiNAS Core ==========
cd "$BASE/6DAiNAS-OS"
nohup ./output/linux_amd64/6dainas >"$LOGD/6dainas.log" 2>&1 &
sleep 1
CS_URL="$(read_url "$RUND/6dainas.url" "$MGMT_URL")"
echo "➡️  Open: $CS_URL"
echo "✅ All 6DAiNAS core services started successfully!"

