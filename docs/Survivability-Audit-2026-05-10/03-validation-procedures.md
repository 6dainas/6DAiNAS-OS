# Survivability Audit — Validation Procedures

**Date:** 2026-05-10

All commands assume you are on the live system (GB-Mini or EC2). Adapt `HOST=` if testing remotely.

---

## Running the Master Validator

```bash
# Full report (text):
sudo /usr/share/6dainas/scripts/validate/00-master.sh

# JSON output (suitable for CI or monitoring):
sudo /usr/share/6dainas/scripts/validate/00-master.sh --json

# With auto-heal on failure:
sudo /usr/share/6dainas/scripts/validate/00-master.sh --auto-heal
```

Expected output on healthy system:
```
OK   gateway          gateway ok (routes=7 url_files=5 url_failures=0)
OK   message-bus      message-bus ok
OK   auth/jwt         auth ok
OK   docker           docker ok (api=29.1.3 overlay2_layers=47)
OK   sqlite           sqlite ok
OK   systemd          systemd ok (active=6 failed=0)
OK   storage          storage ok (overlay2_layers=47)
OK   appstore         appstore ok (apps=160)

All survivability checks passed  (critical=0 warn=0 ok=8)
```

---

## Running Individual Validators

### Gateway (Subsystem 1 — routes.json, management.url, service URLs)
```bash
sudo /usr/share/6dainas/scripts/validate/01-gateway.sh
sudo /usr/share/6dainas/scripts/validate/01-gateway.sh --json
```
Key checks: management.url present and live, routes.json valid JSON with services, all *.url files reachable.

### Message-Bus (Subsystem 2 — Socket.IO, start-limit-hit)
```bash
sudo /usr/share/6dainas/scripts/validate/02-message-bus.sh
sudo /usr/share/6dainas/scripts/validate/02-message-bus.sh --json
```
Key checks: service active, Socket.IO polling handshake (`?EIO=4&transport=polling` returns `{"sid":...}`), not in start-limit-hit.

### Auth / JWT (Subsystem 3 — user-service, publicKey, user.db)
```bash
sudo /usr/share/6dainas/scripts/validate/03-auth.sh
sudo /usr/share/6dainas/scripts/validate/03-auth.sh --json
```
Key checks: publicKey file at `/var/run/6dainas/publicKey`, user.db SQLite header valid, protected endpoint returns 401.

### Docker (Subsystem 4 — socket, overlay2, compose v2)
```bash
sudo /usr/share/6dainas/scripts/validate/04-docker.sh
sudo /usr/share/6dainas/scripts/validate/04-docker.sh --json
```
Key checks: Docker socket writable, docker info responds, API >= 1.40, overlay2 layers < 500.

### SQLite (Subsystem 5 — integrity, WAL, locks)
```bash
sudo /usr/share/6dainas/scripts/validate/05-sqlite.sh
sudo /usr/share/6dainas/scripts/validate/05-sqlite.sh --json
```
Key checks: all 6 known DB files pass `PRAGMA integrity_check`, WAL checkpoint runs without error.

To manually run PRAGMA checks on a specific DB:
```bash
sqlite3 /var/lib/6dainas/db/user.db "PRAGMA integrity_check;"
sqlite3 /var/lib/6dainas/db/user.db "PRAGMA journal_mode;"
sqlite3 /var/lib/6dainas/db/user.db "PRAGMA wal_checkpoint(PASSIVE);"
```

### systemd (Subsystem 6 — unit states, start-limit, timers)
```bash
sudo /usr/share/6dainas/scripts/validate/06-systemd.sh
sudo /usr/share/6dainas/scripts/validate/06-systemd.sh --json
```
To check start-limit-hit manually:
```bash
systemctl show -p SubState --value 6dainas-gateway.service
# Expected: running
# Bad: start-limit-hit
# Fix: systemctl reset-failed 6dainas-gateway && systemctl start 6dainas-gateway
```

### Storage (Subsystem 7 — disk, inodes, pre-install gate)
```bash
sudo /usr/share/6dainas/scripts/validate/07-storage.sh
sudo /usr/share/6dainas/scripts/validate/07-storage.sh --json

# Pre-install gate (call before docker compose up):
sudo /usr/share/6dainas/scripts/validate/07-storage.sh --pre-install-gate
echo "Exit $? — 0=safe to install, 1=insufficient disk"
```

### Appstore (Subsystem 8 — extraction, x-casaos compat)
```bash
sudo /usr/share/6dainas/scripts/validate/08-appstore.sh
sudo /usr/share/6dainas/scripts/validate/08-appstore.sh --json
```

---

## Running Chaos Tests (EC2 only — destructive)

All chaos tests require root. Run ONLY on the EC2 test environment, never on the live NAS.

### SIGKILL recovery test
```bash
# Kill all services in sequence and verify recovery:
sudo tests/chaos/kill-9-services.sh --all

# Kill a specific service only:
sudo tests/chaos/kill-9-services.sh --service=6dainas-message-bus

# Dry-run (no actual kills):
sudo tests/chaos/kill-9-services.sh --all --dry-run
```

### Network partition test
```bash
# All network chaos scenarios:
sudo tests/chaos/network-partition.sh --all --iface=eth0

# Single test (e.g. full partition for 15s):
sudo tests/chaos/network-partition.sh --test=2

# Dry-run:
sudo tests/chaos/network-partition.sh --all --dry-run
```

### Disk-full test
```bash
# All scenarios (fills /tmp, /DATA/AppData):
sudo tests/chaos/disk-full.sh --all

# Single scenario:
sudo tests/chaos/disk-full.sh --scenario=1

# Dry-run (no actual file creation):
sudo tests/chaos/disk-full.sh --all --dry-run
```

### routes.json / registry corruption recovery
```bash
# All state corruption scenarios (requires live system):
sudo tests/chaos/corrupt-state.sh --all

# Specific scenario:
sudo tests/chaos/corrupt-state.sh --scenario=3  # routes.json corruption
```

---

## Full Integration Suite (EC2 — post-install verification)

```bash
# After fresh install via CI:
sudo tests/integration/survivability-suite.sh --host 127.0.0.1

# Quick mode (skip restart tests):
sudo tests/integration/survivability-suite.sh --quick

# Skip chaos tests (validators + API only):
sudo tests/integration/survivability-suite.sh --skip-chaos
```

Expected result on healthy install:
```
>> Suite 1: Subsystem Validators
  PASS  Validator 01-gateway: gateway ok (routes=7 url_files=5 url_failures=0)
  PASS  Validator 02-message-bus: message-bus ok
  ...
>> Suite 2: Core API Endpoints
  PASS  Gateway root → HTTP 200
  PASS  Protected → 401 → HTTP 401
  ...
All survivability tests passed.
```

---

## Systemd Drop-in Installation

The drop-ins are templates in `systemd/drop-ins/`. The installer must copy them during `install.sh`:

```bash
# Manual installation (for testing):
sudo install -d /etc/systemd/system/6dainas-gateway.service.d/
sudo install -m644 \
  systemd/drop-ins/6dainas-gateway.service.d/restart-policy.conf \
  /etc/systemd/system/6dainas-gateway.service.d/restart-policy.conf

sudo install -d /etc/systemd/system/6dainas-message-bus.service.d/
sudo install -m644 \
  systemd/drop-ins/6dainas-message-bus.service.d/restart-policy.conf \
  /etc/systemd/system/6dainas-message-bus.service.d/restart-policy.conf

sudo install -d /etc/systemd/system/6dainas-runtime-watchdog.service.d/
sudo install -m644 \
  systemd/drop-ins/6dainas-runtime-watchdog.service.d/no-gateway-require.conf \
  /etc/systemd/system/6dainas-runtime-watchdog.service.d/no-gateway-require.conf

sudo systemctl daemon-reload

# Verify:
systemctl cat 6dainas-gateway.service | grep StartLimitBurst
# Expected: StartLimitBurst=10
```

---

## Verifying the Atomic routes.json Write (Gateway Patch)

After applying Patch 1 to `services/gateway/service/management.go` and rebuilding:

```bash
# Monitor routes.json for non-atomic writes:
inotifywait -m /var/run/6dainas/ -e create,modify,close_write 2>/dev/null &

# Restart gateway (triggers a routes.json write):
systemctl restart 6dainas-gateway

# In inotifywait output, you should see:
#   .routes-XXXXXXXX.tmp  CREATE
#   .routes-XXXXXXXX.tmp  CLOSE_WRITE
#   routes.json           MOVED_TO          ← atomic rename, not direct write
# You should NOT see routes.json MODIFY without a preceding .tmp file.
```

To confirm the patch is active in the binary:
```bash
strings /usr/bin/6dainas-gateway | grep "routes-" | head -5
# Should show: .routes-
```
