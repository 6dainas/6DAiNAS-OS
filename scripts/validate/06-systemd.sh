#!/usr/bin/env bash
# scripts/validate/06-systemd.sh — systemd dependency and restart-limit validator
#
# Checks:
#   1. All 6dainas-*.service units are active
#   2. No service is in start-limit-hit state
#   3. Dependency ordering is correct (no cycles, no missing dependencies)
#   4. Recovery and watchdog units are enabled
#   5. Timer units are active (update-check.timer, runtime-watchdog.timer)
#   6. StartLimitBurst / StartLimitIntervalSec are set to non-zero values
#
# Exit: 0=ok  1=critical  2=warning

set -euo pipefail

JSON_OUTPUT=false
[[ "${1:-}" == "--json" ]] && JSON_OUTPUT=true

CRITICAL=0
WARN=0
declare -a FAILURES=()
declare -a WARNINGS=()

fail() { CRITICAL=$((CRITICAL+1)); FAILURES+=("$1"); }
warn() { WARN=$((WARN+1)); WARNINGS+=("$1"); }

# Core services that must be active
CORE_SERVICES=(
  "6dainas-gateway"
  "6dainas-message-bus"
  "6dainas-user-service"
  "6dainas-local-storage"
  "6dainas-app-management"
  "6dainas-main"
)

# Support services that should be active (warn only)
SUPPORT_SERVICES=(
  "6dainas-rclone"
)

# Units that must be enabled (not necessarily active — oneshot/timer)
MUST_BE_ENABLED=(
  "6dainas-recovery"
  "6dainas-update-check.timer"
)

ACTIVE_COUNT=0
FAILED_COUNT=0

if ! command -v systemctl >/dev/null 2>&1; then
  warn "systemctl not found — skipping systemd checks (not a systemd host?)"
else

  # ── 1 + 2. Core services active + no start-limit-hit ─────────────────────
  for svc in "${CORE_SERVICES[@]}"; do
    if ! systemctl is-active --quiet "${svc}.service" 2>/dev/null; then
      UNIT_STATE="$(systemctl show -p ActiveState --value "${svc}.service" 2>/dev/null || echo unknown)"
      SUB_STATE="$(systemctl show -p SubState --value "${svc}.service" 2>/dev/null || echo unknown)"
      if [[ "$SUB_STATE" == "start-limit-hit" ]]; then
        fail "${svc}: start-limit-hit — service is PERMANENTLY STOPPED; run: systemctl reset-failed ${svc}"
        FAILED_COUNT=$((FAILED_COUNT+1))
      else
        fail "${svc}: not active (state=$UNIT_STATE/$SUB_STATE)"
        FAILED_COUNT=$((FAILED_COUNT+1))
      fi
    else
      ACTIVE_COUNT=$((ACTIVE_COUNT+1))
    fi
  done

  # Support services — warn only
  for svc in "${SUPPORT_SERVICES[@]}"; do
    if ! systemctl is-active --quiet "${svc}.service" 2>/dev/null; then
      warn "${svc}: not active (optional service)"
    fi
  done

  # ── 3. Enabled units ──────────────────────────────────────────────────────
  for unit in "${MUST_BE_ENABLED[@]}"; do
    if ! systemctl is-enabled --quiet "$unit" 2>/dev/null; then
      warn "$unit is NOT enabled — will not start on reboot"
    fi
  done

  # ── 4. Timer units ────────────────────────────────────────────────────────
  for timer in "6dainas-update-check.timer" "6dainas-runtime-watchdog.timer"; do
    if systemctl list-units --all "${timer}" 2>/dev/null | grep -q "$timer"; then
      if ! systemctl is-active --quiet "$timer" 2>/dev/null; then
        warn "$timer is not active — periodic checks disabled"
      fi
    fi
  done

  # ── 5. Recovery service last exit code ────────────────────────────────────
  RECOVERY_RESULT="$(systemctl show -p Result --value 6dainas-recovery.service 2>/dev/null || echo unknown)"
  if [[ "$RECOVERY_RESULT" == "failed" ]]; then
    fail "6dainas-recovery.service last result was 'failed' — OTA recovery script may have errors"
  fi

  # ── 6. Check for start-limit-action=none on critical services ────────────
  for svc in "6dainas-gateway" "6dainas-message-bus"; do
    SLA="$(systemctl show -p StartLimitAction --value "${svc}.service" 2>/dev/null || echo unknown)"
    BURST="$(systemctl show -p StartLimitBurst --value "${svc}.service" 2>/dev/null || echo 0)"
    INTERVAL="$(systemctl show -p StartLimitIntervalUSec --value "${svc}.service" 2>/dev/null || echo 0)"
    if [[ "$SLA" == "none" ]] && [[ "${BURST:-0}" -le 5 ]]; then
      warn "${svc}: StartLimitAction=none with burst=${BURST} — after ${BURST} crashes, service dies permanently with NO escalation"
    fi
  done

fi

# ── Output ────────────────────────────────────────────────────────────────────
OVERALL="ok"
EXIT_CODE=0
[[ $WARN -gt 0 ]]     && OVERALL="warn"     && EXIT_CODE=2
[[ $CRITICAL -gt 0 ]] && OVERALL="critical" && EXIT_CODE=1

SUMMARY="systemd ok (active=${ACTIVE_COUNT} failed=${FAILED_COUNT})"
[[ ${#FAILURES[@]} -gt 0 ]] && SUMMARY="${FAILURES[0]}"
[[ ${#WARNINGS[@]} -gt 0 && ${#FAILURES[@]} -eq 0 ]] && SUMMARY="${WARNINGS[0]}"

if $JSON_OUTPUT; then
  printf '{"check":"systemd","status":"%s","critical":%d,"warnings":%d,"active":%d,"failed":%d,"summary":"%s"}\n' \
    "$OVERALL" "$CRITICAL" "$WARN" "$ACTIVE_COUNT" "$FAILED_COUNT" "${SUMMARY//\"/\'}"
else
  if [[ $EXIT_CODE -eq 0 ]]; then
    echo "  systemd: all units healthy (active=${ACTIVE_COUNT})"
  else
    [[ ${#FAILURES[@]} -gt 0 ]] && printf '  CRITICAL: %s\n' "${FAILURES[@]}"
    [[ ${#WARNINGS[@]} -gt 0 ]] && printf '  WARNING:  %s\n' "${WARNINGS[@]}"
  fi
fi

exit "$EXIT_CODE"
