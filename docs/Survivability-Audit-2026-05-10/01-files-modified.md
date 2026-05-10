# Survivability Audit — Files Modified / Created

**Date:** 2026-05-10  
All files listed are relative to the repository root.

---

## New Files Created

### Validator scripts (`scripts/validate/`)
| File | Purpose |
|------|---------|
| `scripts/validate/00-master.sh` | Orchestrating validator — runs all sub-validators, emits consolidated JSON |
| `scripts/validate/01-gateway.sh` | Gateway + routes.json subsystem (distinguishes missing vs corrupt) |
| `scripts/validate/02-message-bus.sh` | Message-bus reliability + start-limit-hit detection + Socket.IO poll check |
| `scripts/validate/03-auth.sh` | Auth/JWT: user-service, publicKey file, user.db integrity, protected endpoint |
| `scripts/validate/04-docker.sh` | Docker: socket, API version, overlay2 layers, docker group for 6dainas user |
| `scripts/validate/05-sqlite.sh` | SQLite: magic header, integrity_check, WAL checkpoint, lock check |
| `scripts/validate/06-systemd.sh` | systemd units: active state, start-limit-hit, timer status |
| `scripts/validate/07-storage.sh` | Storage: disk%, inodes, pre-install gate flag, /DATA/AppData writability |
| `scripts/validate/08-appstore.sh` | Appstore: ZIP, extraction, app count, x-casaos upstream compat |

### systemd drop-ins (`systemd/drop-ins/`)
| File | Purpose |
|------|---------|
| `systemd/drop-ins/6dainas-gateway.service.d/restart-policy.conf` | Raise StartLimitBurst to 10/300s, add StartLimitAction=reboot-force |
| `systemd/drop-ins/6dainas-message-bus.service.d/restart-policy.conf` | Same escalation policy for message-bus |
| `systemd/drop-ins/6dainas-runtime-watchdog.service.d/no-gateway-require.conf` | Remove hard Requires=gateway from watchdog so it runs when gateway is dead |

### Chaos tests (`tests/chaos/`)
| File | Purpose |
|------|---------|
| `tests/chaos/kill-9-services.sh` | SIGKILL each service in sequence; verify systemd restart + HTTP health |
| `tests/chaos/network-partition.sh` | Packet loss / full partition / latency / DNS failure with auto-revert |
| `tests/chaos/disk-full.sh` | /tmp and /DATA/AppData fill scenarios; verifies storage-validator detects condition |

### Integration tests (`tests/integration/`)
| File | Purpose |
|------|---------|
| `tests/integration/survivability-suite.sh` | Full integration suite running all validators + API checks + restart recovery |

### Audit documentation (`docs/Survivability-Audit-2026-05-10/`)
| File | Purpose |
|------|---------|
| `00-root-cause-analysis.md` | Per-subsystem findings with file:line citations |
| `01-files-modified.md` | This file — change manifest |
| `02-patches.md` | Full diff blocks of every code change |
| `03-validation-procedures.md` | How to run each validator and healthcheck |
| `04-rollback-instructions.md` | How to revert each change |
| `05-survivability-report.md` | Overall posture before/after |
| `06-production-readiness.md` | Go/no-go assessment with risk matrix |

---

## Existing Files Modified

### `services/gateway/service/management.go`
- **Function:** `savePathTargetMapTo()`  
- **Change:** Replaced `os.WriteFile()` with atomic write-temp-then-rename pattern  
- **Rationale:** Prevents truncated `routes.json` on power-cycle during write  
- **Line range:** ~145–152 (original) → ~145–185 (patched)

> **Note:** This is the only Go source file modified. All other changes are new files (validators, drop-ins, tests, docs).

---

## Files NOT Modified (adequately hardened or out of scope)

| File | Reason |
|------|--------|
| `systemd/6dainas-*.service` (upstream units) | Drop-ins layer over these; do not edit upstream units |
| `scripts/runtime-validator.sh` | Extended by new `scripts/validate/00-master.sh` |
| `scripts/runtime-rebuild.sh` | Already correct; no changes needed |
| `scripts/gateway-validator.sh` | Superseded by `scripts/validate/01-gateway.sh` (both can coexist) |
| `scripts/sqlite-validator.sh` | Superseded by `scripts/validate/05-sqlite.sh` with WAL checkpoint |
| `scripts/storage-validator.sh` | Superseded by `scripts/validate/07-storage.sh` with pre-install gate |
| `scripts/docker-validator.sh` | Superseded by `scripts/validate/04-docker.sh` |
| `scripts/websocket-validator.sh` | Adequately implemented; no changes |
| `scripts/chaos/inject.sh` | Adequately implemented; new chaos scripts complement it |
| `tests/chaos/corrupt-state.sh` | Already well-implemented; no changes |
| `tests/integration/gateway-recovery.sh` | Already well-implemented; no changes |
| `installer/install.sh` | Not in scope for this audit |
| `ui/src/` | Frontend reconnect handled by Socket.IO library; UI banner deferred to v2.10.0 |
