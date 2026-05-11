---
name: Project Structure
description: Monorepo layout, subtree remotes, Go workspace, and reference mirror location for 6DAiNAS-OS
type: project
---

6DAiNAS-OS is now a single git repo at /home/sixdainas/6DAiNAS-OS using git subtree to embed all upstream CasaOS components. All 11 subtrees were squash-merged from GitHub upstream on 2026-05-10.

**Why:** Consolidation from 11 independent clones into a role-based monorepo for unified builds, go.work support, and tractable future upstream pulls.

**How to apply:** All source is inside the monorepo. git subtree pull commands are documented in README.md. Never run git operations inside subtree subdirs — they are not git repos.

## Directory layout (depth 2)
```
6DAiNAS-OS/
├── services/
│   ├── core-api/         (subtree: IceWhaleTech/CasaOS, main, Go)
│   ├── gateway/          (subtree: IceWhaleTech/CasaOS-Gateway, main, Go)
│   ├── message-bus/      (subtree: IceWhaleTech/CasaOS-MessageBus, main, Go)
│   ├── user-service/     (subtree: IceWhaleTech/CasaOS-UserService, main, Go)
│   ├── storage-service/  (subtree: IceWhaleTech/CasaOS-LocalStorage, main, Go)
│   ├── app-management/   (subtree: IceWhaleTech/CasaOS-AppManagement, main, Go)
│   └── app-store-api/    (subtree: IceWhaleTech/CasaOS-AppStore, main, NO go.mod — catalog/JSON)
├── apps/
│   ├── ui/               (subtree: IceWhaleTech/CasaOS-UI, main, Node/pnpm)
│   └── cli/              (subtree: IceWhaleTech/CasaOS-CLI, main, Go)
├── data/
│   └── app-store-catalog/ (subtree: IceWhaleTech/_appstore, main, JSON data)
├── installer/            (subtree: IceWhaleTech/get, main, bash scripts)
├── deploy/               (empty scaffold — docker-compose goes here)
├── docs/                 (empty scaffold)
├── scripts/              (empty scaffold)
├── go.work               (7 Go modules: core-api, gateway, message-bus, user-service, storage-service, app-management, cli)
├── pnpm-workspace.yaml   (apps/ui)
├── .gitignore
└── README.md
```

## Git remote names (for subtree pull)
- upstream-core-api         -> https://github.com/IceWhaleTech/CasaOS
- upstream-gateway           -> https://github.com/IceWhaleTech/CasaOS-Gateway.git
- upstream-message-bus       -> https://github.com/IceWhaleTech/CasaOS-MessageBus.git
- upstream-user-service      -> https://github.com/IceWhaleTech/CasaOS-UserService
- upstream-storage-service   -> https://github.com/IceWhaleTech/CasaOS-LocalStorage
- upstream-app-management    -> https://github.com/IceWhaleTech/CasaOS-AppManagement
- upstream-app-store-api     -> https://github.com/IceWhaleTech/CasaOS-AppStore
- upstream-ui                -> https://github.com/IceWhaleTech/CasaOS-UI
- upstream-cli               -> https://github.com/IceWhaleTech/CasaOS-CLI.git
- upstream-app-store-catalog -> https://github.com/IceWhaleTech/_appstore
- upstream-installer         -> https://github.com/IceWhaleTech/get

## Reference mirror
/home/sixdainas/6DAiNAS-OS-reference/ — 9 repos (missing AppManagement, _appstore, get). Read-only reference. Not used in builds.

## go.work modules (all use branch: main)
7 modules verified to have go.mod:
  services/core-api (go 1.21), services/gateway (go 1.20), services/message-bus (go 1.20),
  services/user-service (go 1.20), services/storage-service (go 1.21),
  services/app-management (go 1.21), apps/cli (go 1.20)

services/app-store-api and apps/ui have NO go.mod (excluded from go.work).

## Build status
**services/message-bus — BUILD SUCCESS (2026-05-10)**
- Binary: /home/sixdainas/6DAiNAS-OS/services/message-bus/bin/casaos-message-bus (26 MB)
- Entry point: main.go at module root (no cmd/ subdirectory for main binary; cmd/migration-tool is a separate binary)
- Flags: -c <config path>, -v (version)
- go mod download: clean (no errors)
- go build -v ./...: clean (no errors, no warnings)
- go 1.21 required, toolchain go1.22.5 satisfied

**services/app-management — BUILD SUCCESS (2026-05-10)**
- Binary: /home/sixdainas/6DAiNAS-OS/services/app-management/bin/casaos-app-management (93 MB)
- Entry point: main.go at module root
- Flags: -c <config path>, -v (version), -removeRuntimeIfNoNvidiaGPU
- go generate ./... REQUIRED before build: generates codegen/app_management_api.go and codegen/message_bus/api.go from OpenAPI specs
- CRITICAL: Must build with GOWORK=off — workspace MVS upgrades CasaOS-Common to v0.4.11-alpha4 (required by 6 other modules), but app-management needs v0.4.8-alpha19 where external.GPUInfo and external.GPUInfoList exist (renamed to NvidiaGPUInfo/NvidiaGPUInfoList in v0.4.11)
- Build command: cd services/app-management && GOWORK=off go build -o ./bin/casaos-app-management .

Remaining services: (all done)
