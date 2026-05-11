---
name: Toolchain State
description: Available and missing tools on the 6DAiNAS-OS build host as of 2026-05-10
type: project
---

## Available
- Go: 1.22.5 linux/amd64 (satisfies all components — they require go 1.20 or 1.21)
- Node: v22.22.1 (LTS)
- pnpm: 9.0.6 (RESOLVED — Corepack enabled 2026-05-10; shims to correct version inside ui/)
- make: GNU Make 4.4.1
- systemd: 259 (systemctl available)
- git: available
- docker: 29.4.3 (installed 2026-05-10 from official Docker apt repo; daemon running)
- docker compose: v5.1.3 (plugin)
- docker buildx: v0.33.0 (plugin)

## Environment context
- Running on bare metal or VM (not in a Docker container — /proc/1/cgroup shows init.scope)
- Kernel: 7.0.0-15-generic
- Platform: linux/amd64

## Pre-Phase-1 Status: COMPLETE
All blockers resolved as of 2026-05-10. Ready for Phase 1 builds.

**How to apply:** Toolchain is fully provisioned. No pre-build fixes needed.
