# 6DAiNAS-OS Wiki

> **Current Version:** v2.0.0 (Sprint.27) | **Status:** Production | **Build:** All 7 services clean

Welcome to the official 6DAiNAS-OS documentation wiki. This wiki covers everything from first-time setup to deep architectural internals.

---

## Quick Navigation

| Section | Description |
|---------|-------------|
| [Installation Guide](Installation-Guide) | One-line install, manual install, system requirements |
| [Architecture Overview](Architecture-Overview) | Service map, runtime kernel, data flow diagrams |
| [Feature Deep Dives](Feature-Deep-Dives) | In-depth coverage of each major feature |
| [API Reference](API-Reference) | All REST endpoints with request/response examples |
| [Sprint History](Sprint-History) | All 27 sprints: what changed and why |
| [Advantages & Tradeoffs](Advantages-and-Tradeoffs) | Honest comparison vs. alternatives |
| [Configuration Guide](Configuration-Guide) | Systemd, Caddy TLS, environment variables |
| [Troubleshooting](Troubleshooting) | Common issues and diagnostic commands |
| [Roadmap](Roadmap) | v2.1 and v3.0 cluster mode plans |
| [Contributing](Contributing) | How to build, test, and submit changes |

---

## What Makes 6DAiNAS-OS Different?

Most NAS software is built as a **dashboard on top of Linux**. You get a web UI, some cron jobs, and a hope that nothing crashes. 6DAiNAS-OS is built as a **distributed runtime operating system** that happens to run on NAS hardware.

### The Core Difference

```
Traditional NAS:          6DAiNAS-OS:
─────────────────         ──────────────────────────────
Web UI                    Vue 3 Composables (reactive)
   │                         │
REST API (stateless)      Priority Dispatcher (3-tier)
   │                         │
Linux services (poll)     Event Engine V3 (durable replay)
   │                         │
   └─ hope nothing dies   Runtime Kernel (6-state lifecycle)
                              │
                          Storage Graph (udev real-time)
                              │
                          Consensus Authority (no split-brain)
                              │
                          AI Telemetry (on-device anomaly detection)
```

### At a Glance

- **27 engineering sprints** in a single month
- **7 microservices** — all statically compiled (`CGO_ENABLED=0`)
- **3 supported architectures** — amd64, arm64, armv7
- **25 v2.0 deliverables** — runtime kernel, event engine, consensus, RBAC, AI telemetry, chaos testing, and more
- **Zero cloud dependencies** — every feature works air-gapped

---

## Version History at a Glance

| Version | Release | Theme |
|---------|---------|-------|
| **v2.0.0** | 2026-05-07 | Runtime Evolution Foundation (Sprint.27) |
| v1.6.0 | 2026-05-07 | Enterprise Distributed Consistency (Sprint.26) |
| v1.5.0 | 2026-05-07 | Distributed Consistency Engine (Sprint.25) |
| v1.4.0 | 2026-05-07 | Distributed Runtime Evolution (Sprint.24) |
| v1.3.0-rc.1 | 2026-05-07 | Release Candidate Stabilization (Sprint.23) |
| v1.2.x | 2026-05-07 | Enterprise Platform + Runtime Stabilization |
| v1.1.x | 2026-05-07 | Production Hardening (WebSocket, Auth, Systemd) |
| v1.0.x | 2026-05-07 | Foundation: Build, Security, Installer |

---

*Wiki maintained by IAMPMPKSAMY and Claude Code (claude-sonnet-4-6)*
