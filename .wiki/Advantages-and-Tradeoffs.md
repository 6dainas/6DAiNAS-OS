# Advantages and Tradeoffs

> An honest engineering assessment of 6DAiNAS-OS v2.0.0

---

## The Big Picture

6DAiNAS-OS makes a deliberate bet: **treat a NAS as a distributed system from day one**, even on single-node hardware. This produces real advantages for reliability, debuggability, and future scalability — but comes with real costs in complexity and resource overhead.

---

## Advantages

### ✅ 1. Zero-Loss Event Durability

**Problem solved:** In every other NAS platform, a WebSocket disconnect means your UI silently drifts out of sync. A service restart means all in-flight events are lost.

**6DAiNAS-OS solution:** Every event is durably persisted to a 6-table SQLite WAL store before fan-out. On reconnect, the subscriber replays from its last ACKed cursor. Nothing is lost.

**Real-world impact:** Your disk usage graph doesn't freeze after a network blip. Your app installation progress survives a browser refresh. Your alerts aren't swallowed silently.

---

### ✅ 2. Self-Healing Runtime

**Problem solved:** Traditional NAS software crashes → systemd restarts → up to 30s downtime, no root cause.

**6DAiNAS-OS solution:**
- RuntimeKernel tracks health state continuously
- Quarantine mode isolates misbehaving services with 2-min auto-recovery
- Rclone self-healing circuit breaker: 3-strike → exponential backoff restart (5s → 5min)
- AI Telemetry detects anomalies before they become crashes

**Real-world impact:** A buggy app container doesn't cascade to your filesystem core. Rclone mounts that timeout don't flood logs — they back off and self-recover.

---

### ✅ 3. Atomic Upgrades with Guaranteed Rollback

**Problem solved:** `apt upgrade` bricks your NAS. Half-extracted tarballs leave your system in an unknown state.

**6DAiNAS-OS solution:** 7-phase atomic OTA where:
- The "commit" step is a single `ln -sfn` rename (atomic at the kernel level)
- A 60-second health gate verifies the upgrade actually works
- Automatic rollback reverts the symlink and restarts services if the gate fails

**Real-world impact:** You can upgrade on Friday afternoon without fear. If something goes wrong, the system reverts itself before you notice.

---

### ✅ 4. Statically Compiled Binaries (CGO_ENABLED=0)

**Problem solved:** glibc version mismatches crash services silently. Go binary upgrades on Ubuntu 22.04 don't work on Debian 11.

**6DAiNAS-OS solution:** All 7 services are pure-Go static ELF binaries with zero shared library dependencies.

**Real-world impact:**
- Works on Ubuntu 22.04, 24.04, 26.04, Debian 12, and Raspberry Pi OS identically
- No "works on my machine" issues
- Deploy by copying a binary — no package manager needed

---

### ✅ 5. On-Device AI with No Cloud Dependency

**Problem solved:** "AI-powered" NAS features require cloud accounts, send your data externally, and break when the vendor's servers go down.

**6DAiNAS-OS solution:** EMA + Welford's algorithm runs in a Go goroutine on the NAS itself. No Python, no model files, no network calls.

**Real-world impact:**
- Works completely air-gapped
- Privacy-preserving: disk usage patterns never leave your hardware
- Minimal CPU overhead: a 30-second polling loop with O(1) memory

---

### ✅ 6. Cluster-Ready Identity Without the Cost

**Problem solved:** Adding multi-node support later requires rearchitecting event IDs, state management, and peer discovery from scratch.

**6DAiNAS-OS solution:** Every node already has a stable SHA-256 machine-ID, every event already embeds the node prefix in its ID, and PeerRegistry / Federation stubs are already wired.

**Real-world impact:** Multi-node v3.0 is a protocol implementation, not a refactor.

---

### ✅ 7. Honest Observability

**Problem solved:** Most NAS software shows you "it's running" or "it's not running" — nothing in between.

**6DAiNAS-OS solution:** `GET /v1/system/runtime-observability` returns 8 diagnostic sections covering tracing, replay, WebSocket, hydration, mutations, anomalies, kernel generation, and timestamp — all from atomic counters with no lock contention.

**Real-world impact:** When something is slow, you know *which* layer is slow. When events are being dropped, you know *why*.

---

### ✅ 8. Hardened Security by Default

**Problem solved:** NAS software ships with open APIs and no auth.

**6DAiNAS-OS solution:**
- bcrypt password hashing (lazy migration from MD5 for existing users)
- JWT + httpOnly cookie auth (XSS-proof token storage)
- Per-IP rate limiting
- RBAC with wildcard policies and audit logging
- Full systemd sandboxing on all 7 service units
- CSP headers preventing script injection

---

## Tradeoffs and Limitations

### ⚠️ 1. Higher Minimum Resource Usage

The distributed runtime stack requires more RAM than a minimal NAS OS:

| Component | Memory overhead |
|-----------|----------------|
| 7 Go services | ~80MB baseline |
| SQLite WAL stores | ~30MB (configurable) |
| Event dedup cache | ~10MB (100k entries) |
| Vue SPA assets | ~15MB browser-side |
| **Total baseline** | **~135MB** |

**Compared to:** TrueNAS CORE requires 8GB RAM minimum (ZFS ARC). OpenMediaVault: ~512MB. CasaOS: ~200MB on a clean install.

**Verdict:** On Raspberry Pi 4 with 2GB RAM, 6DAiNAS-OS uses < 7% of available memory. On the minimum-spec Pi 4B (4GB), this is comfortable. On a Pi 3B with 1GB RAM, it's tight.

---

### ⚠️ 2. SQLite is Single-Writer

The WriteQueue pattern eliminates `SQLITE_BUSY` but serialises all writes. Under sustained high-frequency write loads (> 10k events/second), the write queue can back up.

**Mitigation:** The `QueueDepth()` metric is exposed in the observability endpoint. If depth grows consistently, the retention period can be shortened and snapshot intervals adjusted.

**In practice:** Typical NAS workloads produce < 100 events/second. The 10k/sec limit is a safety ceiling, not a realistic concern.

---

### ⚠️ 3. Vue 2 Core (Composables Are Vue 3-Ready)

The main UI is Vue 2.7 (Options API). The new composables (`useRuntime`, `useWebSocket`, `useEventStream`) are Vue 3 Composition API, but the majority of existing components have not been migrated.

**Current state:**
- New features: Vue 3 composables
- Existing dashboard: Vue 2 Options API
- Compatibility: `@vue/composition-api` shim

**Timeline:** Full Vue 3 migration is planned for v2.1 (Sprint.28-30).

---

### ⚠️ 4. No ZFS or Btrfs Native Integration

6DAiNAS-OS manages storage at the block device and mergerfs/rclone level. It does not have deep integration with ZFS or Btrfs (no native RAID-Z pools, no native snapshots via those filesystems).

**Current capability:** RAID monitoring via `/proc/mdstat` (software RAID), mergerfs pooling, rclone cloud offload.

**Use case fit:** Personal NAS, home lab, SMB NAS. Not a replacement for FreeNAS/TrueNAS in enterprise ZFS environments.

---

### ⚠️ 5. Cluster Mode is Stub-Only in v2.0

The cluster foundation (`PeerRegistry`, `Federation`, `ConsensusAuthority`) is wired but not networked. In v2.0, `HasQuorum()` always returns `true` (standalone), and `PropagateEvent()` is a no-op log line.

**Multi-node capability in v2.0:** None. Same NAS, same machine.

**When v3.0:** Gossip peer discovery, raft consensus, federated event propagation.

---

### ⚠️ 6. No Mobile App

6DAiNAS-OS is a web-first platform. There is no native iOS or Android app in v2.0.

**Current remote access:** Caddy HTTPS + Cloudflare Tunnel (configured via installer). The web UI is mobile-responsive.

---

## Honest Comparison

| Dimension | 6DAiNAS-OS | TrueNAS | OpenMediaVault | CasaOS |
|-----------|------------|---------|----------------|--------|
| **Reliability** | ★★★★★ Self-healing | ★★★★☆ ZFS | ★★★☆☆ Plugin-based | ★★★☆☆ Basic |
| **Observability** | ★★★★★ 8-section | ★★★☆☆ Dashboard | ★★☆☆☆ Logs | ★★☆☆☆ Basic |
| **Security** | ★★★★☆ RBAC+hardened | ★★★★☆ LDAP+ACLs | ★★★☆☆ Groups | ★★☆☆☆ No RBAC |
| **Event durability** | ★★★★★ WAL replay | ★★★☆☆ Audit log | ★★☆☆☆ Syslog | ★☆☆☆☆ None |
| **Upgrade safety** | ★★★★★ 7-phase+rollback | ★★★★☆ Boot environments | ★★★☆☆ apt | ★★☆☆☆ Script |
| **Multi-node** | ★★☆☆☆ Stubs (v3.0) | ★★★★☆ HA pairs | ★☆☆☆☆ None | ★☆☆☆☆ None |
| **ZFS support** | ★☆☆☆☆ None | ★★★★★ Native | ★★★☆☆ Plugin | ★☆☆☆☆ None |
| **ARM support** | ★★★★★ armv7/arm64 | ★★★☆☆ arm64 only | ★★★★☆ Good | ★★★★☆ Good |
| **App ecosystem** | ★★★☆☆ Growing | ★★★★☆ TrueCharts | ★★★★☆ OMV-extras | ★★★★☆ CasaOS store |
| **Resource usage** | ★★★★☆ ~135MB | ★★☆☆☆ 8GB min | ★★★★☆ ~256MB | ★★★★★ ~200MB |

---

## Who Should Use 6DAiNAS-OS?

### Great fit:
- Home lab enthusiasts who want **engineering-grade reliability** without enterprise complexity
- Developers who want to **extend the platform** (all APIs are open, well-documented)
- Privacy-conscious users who need **air-gapped, cloud-free** operation
- Raspberry Pi / ARM single-board computer users (armv7 + arm64 fully supported)
- Anyone who has been burned by NAS software that silently loses events or requires manual recovery

### Not the right fit (yet):
- Enterprise ZFS environments needing RAID-Z pools and snapshots → use TrueNAS
- Organizations requiring Active Directory / LDAP integration out-of-the-box → use TrueNAS or OMV
- Multi-node clustered NAS today → v3.0 is required (planned)
- Organisations that need a mobile app as a first-class feature
