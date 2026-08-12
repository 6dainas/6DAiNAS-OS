# 6DAiNAS Master Engineer — Memory Index

- [Project Structure](project_structure.md) — Component layout, repo origins, Reference mirror, workspace setup
- [Toolchain State](toolchain_state.md) — Go 1.22.5, Node 22, pnpm 11 (mismatch vs required 9), no Docker
- [core-api Build Process](core_api_build.md) — go generate required before build; embed targets exist; 32 MB binary at bin/casaos
- [core-api v2 Route Panic](core_api_v2_panic.md) — GET /v2/casaos/* panics (v2.go:122 OOB); use GET / as liveness probe
- [User: 6DAiNAS Operator](user_6dainas_operator.md) — Operator on Ubuntu Resolute EC2, swap-pressured, enterprise-reliability focus
- [Live Path Split (legacy casaos vs 6dainas-os)](project_path_split.md) — beta.3 tarballs deploy /etc/casaos; repo templates say /etc/6dainas-os; do not migrate without explicit request
- [rclone Missing](rclone_missing.md) — rclone not installed, service disabled; 5s error loop in core-api; fix: apt install rclone + enable service
- [Appstore Default Missing](appstore_default_missing.md) — /var/lib/casaos/appstore/default never created; fix: manually promote default.new
- [Ubuntu Resolute Codename](ubuntu_resolute_codename.md) — pushd ubuntu/resolute fails harmlessly; fallback to ubuntu/ works; add resolute/ symlink in next release
