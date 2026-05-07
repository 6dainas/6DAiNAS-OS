#!/usr/bin/env bash
# tests/runtime-lab/test_sqlite_contention.sh — SQLite WAL + concurrent write stress (Sprint.32)
#
# Validates:
#   1. WAL mode is active on the primary SQLite databases
#   2. Concurrent writes do not produce SQLITE_BUSY or SQLITE_LOCKED errors in logs
#   3. /v1/system/runtime/degraded continues to respond during write load
#   4. journal_mode=WAL confirmed via PRAGMA
#   5. No SQLITE_CORRUPT after sustained concurrent writes
#
# Requires: sqlite3, curl, systemd journal access
# Usage: bash tests/runtime-lab/test_sqlite_contention.sh
set -euo pipefail

BASE_URL="${BASE_URL:-http://localhost:8080}"
PASS=0
FAIL=0
SKIP=0

# Database paths — adjust if your install differs
DB_PATHS=(
  "/var/lib/6dainas/6dainas.db"
  "/var/lib/6dainas/events.db"
  "/var/lib/6dainas/users.db"
)

log()  { printf '[%s] %s\n' "$(date -u +%H:%M:%S)" "$*"; }
pass() { PASS=$((PASS+1)); log "PASS: $*"; }
fail() { FAIL=$((FAIL+1)); log "FAIL: $*"; }
skip() { SKIP=$((SKIP+1)); log "SKIP: $*"; }

# Require sqlite3
if ! command -v sqlite3 >/dev/null 2>&1; then
  skip "sqlite3 not installed — install with: apt install sqlite3"
  exit 0
fi

log "=== SQLite Contention Test (Sprint.32) ==="

# ── 1. Verify WAL mode is active on each database ────────────────────────────
WAL_OK=0
WAL_CHECKED=0
for db in "${DB_PATHS[@]}"; do
  if [[ ! -f "${db}" ]]; then
    skip "Database not found: ${db}"
    continue
  fi

  WAL_CHECKED=$((WAL_CHECKED+1))
  JOURNAL_MODE=$(sqlite3 "${db}" "PRAGMA journal_mode;" 2>/dev/null || echo "error")
  if [[ "${JOURNAL_MODE}" == "wal" ]]; then
    pass "WAL mode: ${db} journal_mode=wal"
    WAL_OK=$((WAL_OK+1))
  else
    fail "WAL mode: ${db} journal_mode=${JOURNAL_MODE} (expected 'wal')"
  fi
done

if [[ "${WAL_CHECKED}" -eq 0 ]]; then
  skip "No databases found at expected paths — cannot run WAL checks"
  # Still continue to test API resilience
fi

# ── 2. Verify busy_timeout is set (prevents SQLITE_BUSY on first access) ─────
for db in "${DB_PATHS[@]}"; do
  if [[ ! -f "${db}" ]]; then continue; fi
  BUSY_TIMEOUT=$(sqlite3 "${db}" "PRAGMA busy_timeout;" 2>/dev/null || echo -1)
  if [[ "${BUSY_TIMEOUT}" -ge 1000 ]]; then
    pass "Busy timeout: ${db} busy_timeout=${BUSY_TIMEOUT}ms (>=1000ms)"
  elif [[ "${BUSY_TIMEOUT}" -eq 0 ]]; then
    fail "Busy timeout: ${db} busy_timeout=0 (will SQLITE_BUSY immediately on contention)"
  else
    log "INFO: ${db} busy_timeout=${BUSY_TIMEOUT}ms (low — may cause SQLITE_BUSY under load)"
  fi
done

# ── 3. Concurrent write stress — fire 20 parallel writers ────────────────────
# Use a temp database to stress-test WAL concurrency without touching prod data
STRESS_DB=$(mktemp /tmp/6dainas_stress_XXXXXX.db)
trap 'rm -f "${STRESS_DB}" "${STRESS_DB}-wal" "${STRESS_DB}-shm"' EXIT

sqlite3 "${STRESS_DB}" "PRAGMA journal_mode=WAL; PRAGMA busy_timeout=5000; CREATE TABLE IF NOT EXISTS stress (id INTEGER PRIMARY KEY, ts TEXT, val INTEGER);"

log "Running 20 concurrent SQLite writers (WAL stress test)..."
STRESS_FAIL=0
PIDS=()
for i in $(seq 1 20); do
  (
    for j in $(seq 1 50); do
      sqlite3 "${STRESS_DB}" \
        "PRAGMA busy_timeout=5000; INSERT INTO stress (ts, val) VALUES (datetime('now'), ${j});" \
        2>/dev/null || exit 1
    done
    exit 0
  ) &
  PIDS+=($!)
done

for pid in "${PIDS[@]}"; do
  if ! wait "${pid}"; then
    STRESS_FAIL=$((STRESS_FAIL+1))
  fi
done

TOTAL_ROWS=$(sqlite3 "${STRESS_DB}" "SELECT COUNT(*) FROM stress;" 2>/dev/null || echo 0)
if [[ "${STRESS_FAIL}" -eq 0 ]]; then
  pass "Concurrent writes: 20 parallel writers × 50 writes = ${TOTAL_ROWS} rows, 0 failures"
else
  fail "Concurrent writes: ${STRESS_FAIL}/20 writers failed (SQLITE_BUSY or SQLITE_LOCKED)"
fi

# ── 4. Verify SQLITE_CORRUPT not in recent journal logs ──────────────────────
if command -v journalctl >/dev/null 2>&1; then
  CORRUPT_LINES=$(journalctl -u "6dainas-*" --since "5 minutes ago" --no-pager 2>/dev/null \
    | grep -ic "SQLITE_CORRUPT\|database disk image is malformed" || echo 0)
  if [[ "${CORRUPT_LINES}" -eq 0 ]]; then
    pass "Integrity: no SQLITE_CORRUPT in last 5 minutes of service logs"
  else
    fail "Integrity: ${CORRUPT_LINES} SQLITE_CORRUPT occurrences in recent logs"
  fi
else
  skip "journalctl not available — skipping log-based integrity check"
fi

# ── 5. Verify SQLITE_BUSY not spiking in recent service logs ─────────────────
if command -v journalctl >/dev/null 2>&1; then
  BUSY_LINES=$(journalctl -u "6dainas-*" --since "5 minutes ago" --no-pager 2>/dev/null \
    | grep -ic "SQLITE_BUSY\|database is locked" || echo 0)
  if [[ "${BUSY_LINES}" -eq 0 ]]; then
    pass "Contention: no SQLITE_BUSY in last 5 minutes of service logs"
  elif [[ "${BUSY_LINES}" -le 3 ]]; then
    log "WARN: ${BUSY_LINES} SQLITE_BUSY occurrences (low — within tolerance)"
    pass "Contention: SQLITE_BUSY count=${BUSY_LINES} (within tolerance of <=3)"
  else
    fail "Contention: ${BUSY_LINES} SQLITE_BUSY occurrences in last 5m (threshold: >3)"
  fi
else
  skip "journalctl not available — skipping busy-log check"
fi

# ── 6. API resilience: /runtime/degraded still responds during write load ─────
# Fire background write load and check API concurrently
log "Verifying API resilience during SQLite write load..."
(
  for _ in $(seq 1 100); do
    sqlite3 "${STRESS_DB}" \
      "PRAGMA busy_timeout=5000; INSERT INTO stress (ts, val) VALUES (datetime('now'), 999);" \
      2>/dev/null || true
  done
) &
LOAD_PID=$!

API_CODE=$(curl -s -o /dev/null -w "%{http_code}" --connect-timeout 4 \
  "${BASE_URL}/v1/system/runtime/degraded" 2>/dev/null || echo 000)
wait "${LOAD_PID}" 2>/dev/null || true

if [[ "${API_CODE}" != "000" ]]; then
  pass "API resilience: /runtime/degraded responded (HTTP ${API_CODE}) during write load"
else
  fail "API resilience: /runtime/degraded timed out during SQLite write load"
fi

# ── 7. Integrity check on temp stress db ─────────────────────────────────────
INTEGRITY=$(sqlite3 "${STRESS_DB}" "PRAGMA integrity_check;" 2>/dev/null || echo "error")
if [[ "${INTEGRITY}" == "ok" ]]; then
  pass "Integrity: WAL stress database passed integrity_check"
else
  fail "Integrity: WAL stress database integrity_check failed: ${INTEGRITY}"
fi

log ""
log "Results: ${PASS} passed, ${FAIL} failed, ${SKIP} skipped"
[[ "${FAIL}" -gt 0 ]] && exit 1
log "=== SQLite contention test PASSED ==="
