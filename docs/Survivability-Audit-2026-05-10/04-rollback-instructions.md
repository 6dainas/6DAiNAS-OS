# Survivability Audit — Rollback Instructions

**Date:** 2026-05-10

Every change made in this audit is either additive (new files) or a thin overlay (systemd drop-ins). No existing files were deleted. Rollback is safe at any time.

---

## Rollback: Gateway Atomic Write (Patch 1)

This is the only change to Go source code.

```bash
# 1. Revert the source file:
cd services/gateway/service/
git checkout HEAD management.go

# 2. Rebuild the gateway binary:
cd services/gateway
go build -o /tmp/6dainas-gateway-rollback ./
# (or use your normal build pipeline / release-package.sh)

# 3. Install the rollback binary:
sudo systemctl stop 6dainas-gateway
sudo cp /tmp/6dainas-gateway-rollback /usr/bin/6dainas-gateway
sudo systemctl start 6dainas-gateway

# 4. Verify:
systemctl is-active 6dainas-gateway
```

**Impact of rollback:** Reverts to non-atomic routes.json write. Risk of truncated routes.json on power-cycle returns. Otherwise no functional change.

---

## Rollback: systemd Drop-ins

Drop-ins are isolated files. Remove them and reload systemd.

```bash
# Remove all audit drop-ins:
sudo rm -f /etc/systemd/system/6dainas-gateway.service.d/restart-policy.conf
sudo rm -f /etc/systemd/system/6dainas-message-bus.service.d/restart-policy.conf
sudo rm -f /etc/systemd/system/6dainas-runtime-watchdog.service.d/no-gateway-require.conf

# Remove directories if now empty:
sudo rmdir /etc/systemd/system/6dainas-gateway.service.d/ 2>/dev/null || true
sudo rmdir /etc/systemd/system/6dainas-message-bus.service.d/ 2>/dev/null || true
sudo rmdir /etc/systemd/system/6dainas-runtime-watchdog.service.d/ 2>/dev/null || true

# Reload systemd:
sudo systemctl daemon-reload

# Verify original limits are back:
systemctl show -p StartLimitBurst --value 6dainas-gateway.service
# Expected: 5  (original value)
```

**Impact of rollback:** Returns to original restart limits (5 crashes/60s, no escalation). After 5 rapid crashes, gateway becomes permanently dead until manual intervention.

---

## Rollback: New Validator Scripts

The new validators in `scripts/validate/` do not affect runtime — they are diagnostic tools only. To remove them:

```bash
rm -rf /usr/share/6dainas/scripts/validate/
# Or in the repository:
rm -rf scripts/validate/
```

**Impact of rollback:** The master watchdog (`6dainas-runtime-watchdog.service`) calls `runtime-validator.sh --auto-heal`, not the new validators. The new validators are standalone tools. Removing them has no effect on runtime behavior.

---

## Rollback: New Chaos and Integration Tests

```bash
# In the repository:
rm -f tests/chaos/kill-9-services.sh
rm -f tests/chaos/network-partition.sh
rm -f tests/chaos/disk-full.sh
rm -f tests/integration/survivability-suite.sh
```

**Impact:** None on runtime. These are test-only tools.

---

## Rollback: Audit Documentation

```bash
rm -rf docs/Survivability-Audit-2026-05-10/
```

No runtime impact.

---

## Full Clean Rollback (all audit changes)

```bash
# 1. Revert Go source:
git checkout HEAD -- services/gateway/service/management.go

# 2. Remove drop-ins:
sudo rm -rf \
  /etc/systemd/system/6dainas-gateway.service.d/restart-policy.conf \
  /etc/systemd/system/6dainas-message-bus.service.d/restart-policy.conf \
  /etc/systemd/system/6dainas-runtime-watchdog.service.d/no-gateway-require.conf
sudo systemctl daemon-reload

# 3. Remove new scripts:
rm -rf scripts/validate/
rm -f tests/chaos/kill-9-services.sh tests/chaos/network-partition.sh tests/chaos/disk-full.sh
rm -f tests/integration/survivability-suite.sh

# 4. Remove audit docs (optional):
rm -rf docs/Survivability-Audit-2026-05-10/

# 5. Rebuild gateway binary with original code (if it was already rebuilt):
# (use your normal CI/CD pipeline to produce and deploy v2.9.51 artifact)
```

---

## Version Impact

If Patch 1 (atomic routes.json write) is shipped to users, it should be included in **v2.9.52** (next patch release). The systemd drop-ins and new scripts ship as part of the installer package for the same release.

No version bump is needed if only documentation and test scripts are committed (they do not affect the distributed binary or system behavior).

Proposed versioning:
- **v2.9.52** — includes atomic routes.json write + systemd drop-ins + validators in `/usr/share/6dainas/scripts/validate/`
- **v2.10.0** — major release that could include the UI reconnect banner and any other frontend survivability work
