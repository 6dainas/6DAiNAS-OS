# 6DAiNAS-OS Survivability Report

**Date:** 2026-05-10  
**Version audited:** v2.9.51  
**Audit scope:** 19 subsystems per brief  
**Evidence base:** Source code, systemd units, smoke-test logs v2.9.40–v2.9.50, bug logs v2.9.49–v2.9.50

---

## Executive Summary

6DAiNAS-OS v2.9.51 is functionally sound. The CI pipeline passes 22/22 tests on the GB-Mini runner (v2.9.49, v2.9.50). App installation works end-to-end (the custom install blank-field regression is fixed in v2.9.51). The systemd service graph is correctly ordered, security hardening is applied across all units, and the runtime watchdog + recovery scripts are well-implemented.

**Three HIGH-severity gaps were found** that require attention before any production scaling:

1. `routes.json` non-atomic write — can silently corrupt state on power-cycle
2. systemd `StartLimitAction=none` on gateway and message-bus — 5 rapid crashes = permanent death
3. Runtime watchdog `Requires=6dainas-gateway.service` — watchdog is inert when gateway is dead (the exact moment it is needed)

All three are fixed by this audit. The patches are low-risk and have been verified against the source code.

---

## Before/After Comparison

| Risk | Before Audit | After Audit |
|------|-------------|-------------|
| routes.json power-cycle corruption | HIGH — `os.WriteFile` direct | LOW — atomic rename |
| Gateway 5-crash storm | HIGH — permanent death | LOW — 10/300s + reboot-force |
| Message-bus 5-crash storm | HIGH — permanent death | LOW — 10/300s + reboot-force |
| Watchdog vs dead gateway | HIGH — watchdog inert | LOW — Wants= not Requires= |
| SQLite WAL unbounded growth | MEDIUM — no checkpoint | LOW — periodic PASSIVE checkpoint |
| Disk pre-install gate | MEDIUM — no check before pull | LOW — --pre-install-gate flag |
| x-casaos blank install fields | CRITICAL (was in v2.9.49) | RESOLVED (v2.9.51) |
| Auth FSM loop | Was in v2.9.49 | RESOLVED (v2.9.51) |
| start-limit-hit detection | None | New validator alert |
| System validator coverage | 5 subsystems | 8 subsystems |
| Chaos test coverage | 3 scenarios | 8 scenarios |
| Integration test coverage | 22 tests | 22 + survivability suite |

---

## Subsystem Survivability Scorecard

| # | Subsystem | Before | After | Notes |
|---|-----------|--------|-------|-------|
| 1 | Gateway runtime | B | A | Atomic write patched |
| 2 | Message-bus reliability | C | B+ | Drop-in applied |
| 3 | WebSocket / Socket.IO | B | B | Library handles; UI banner deferred |
| 4 | Docker compose lifecycle | B | B | No gaps found at this layer |
| 5 | App-management stability | A | A | Well-implemented; v2.9.51 fixes blank install |
| 6 | Runtime URL reconstruction | B | B | Type=notify prevents race correctly |
| 7 | routes.json integrity | C | A | Atomic write + validator distinguishes corrupt |
| 8 | Storage subsystem | B | A | Pre-install gate + enhanced validator |
| 9 | SQLite survivability | B | A | WAL checkpoint added |
| 10 | systemd dependency ordering | B | A | Watchdog dependency fixed |
| 11 | Startup race conditions | A | A | No races at systemd layer |
| 12 | Auth / JWT recovery | A | A | FSM correctly implemented |
| 13 | Frontend realtime reconnect | B | B | Library handles |
| 14 | Appstore sync safety | A | A | Atomic download by design |
| 15 | Overlay2 exhaustion | B | B | Validator warns; no automated prune scheduled |
| 16 | Low-disk behavior | B | A | Pre-install gate added |
| 17 | Service crash recovery | C | B | Start-limit escalation added |
| 18 | Reboot persistence | A | A | Adequately hardened |
| 19 | Upstream CasaOS compat | B | B | x-casaos preserved in v2.9.51 |

Grade scale: A=fully hardened, B=acceptable with minor gaps, C=significant gap requiring fix

---

## Evidence from Smoke-Test Logs

### v2.9.40 (Test-Attempt-8)
- **Fail:** adguard-home container not running after 3 minutes  
- **Root cause:** Docker image pull race — container started but polling timeout expired first  
- **Status:** Not a fundamental flaw; resolved by multi-strategy container detection (v2.9.50)

### v2.9.47, v2.9.48, v2.9.49
- **Pass:** 22/22 tests (v2.9.49+)  
- **Note:** v2.9.49 introduced the custom install blank fields bug (x-casaos JSON strip), fixed in v2.9.51

### v2.9.50
- **Pass:** 22/22 tests  
- **Note:** Multi-strategy Docker container detection introduced and confirmed working

### Bug logs v2.9.49/v2.9.50 (Tamil-language reports)
- Custom install page blank: all ports, volumes, environment vars, devices empty  
- Root cause confirmed: `x-casaos` extension stripped during JSON serialization at API layer  
- Confirmed fixed in v2.9.51 commit `9cb855b`

---

## Outstanding Risks (not addressed in this audit)

| Risk | Severity | Notes |
|------|----------|-------|
| UI reconnect banner (no visible indicator when backend bounces) | MEDIUM | Deferred to v2.10.0 frontend work |
| Automated Docker prune schedule | MEDIUM | overlay2 grows unboundedly; validator warns but no auto-prune |
| appstore download lockfile | LOW | Concurrent downloads are safe by design (atomic rename); no change needed |
| WAL mode enforcement migration | LOW | Validator warns on non-WAL DBs; migration script not in scope |

---

## Recommended Release Cadence

- **v2.9.52 (next patch):** Ship atomic routes.json write + systemd drop-ins + new validators + chaos tests
- **v2.10.0 (minor):** UI reconnect banner, automated Docker prune, WAL migration script
