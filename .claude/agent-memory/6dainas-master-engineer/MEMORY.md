# 6DAiNAS Master Engineer — Memory Index

- [Project Structure](project_structure.md) — Component layout, repo origins, Reference mirror, workspace setup
- [Toolchain State](toolchain_state.md) — Go 1.22.5, Node 22, pnpm 11 (mismatch vs required 9), no Docker
- [core-api Build Process](core_api_build.md) — go generate required before build; embed targets exist; 32 MB binary at bin/casaos
- [core-api v2 Route Panic](core_api_v2_panic.md) — GET /v2/casaos/* panics (v2.go:122 OOB); use GET / as liveness probe
