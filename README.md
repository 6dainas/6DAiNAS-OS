# 6DAiNAS-OS

A production monorepo consolidating the [CasaOS](https://github.com/IceWhaleTech/CasaOS) ecosystem into a single structured workspace for the 6DAiNAS NAS platform.

## Structure

```
6DAiNAS-OS/
├── services/
│   ├── core-api/         IceWhaleTech/CasaOS          — Core REST API (Go)
│   ├── gateway/          IceWhaleTech/CasaOS-Gateway   — Reverse proxy / routing (Go)
│   ├── message-bus/      IceWhaleTech/CasaOS-MessageBus — Event bus (Go)
│   ├── user-service/     IceWhaleTech/CasaOS-UserService — Auth & users (Go)
│   ├── storage-service/  IceWhaleTech/CasaOS-LocalStorage — Disk management (Go)
│   ├── app-management/   IceWhaleTech/CasaOS-AppManagement — App lifecycle (Go)
│   └── app-store-api/    IceWhaleTech/CasaOS-AppStore  — App store API (catalog)
├── apps/
│   ├── ui/               IceWhaleTech/CasaOS-UI        — Web frontend (pnpm/Vite)
│   └── cli/              IceWhaleTech/CasaOS-CLI        — CLI tool (Go)
├── data/
│   └── app-store-catalog/ IceWhaleTech/_appstore       — App catalog data (JSON)
├── installer/            IceWhaleTech/get              — Install scripts (bash)
├── deploy/               Docker Compose and deployment configs
├── docs/                 Project documentation
├── scripts/              Dev and CI helper scripts
├── go.work               Go workspace (links all Go modules)
└── pnpm-workspace.yaml   pnpm workspace (links apps/ui)
```

## Upstream sync

Each subtree was added with `--squash`. To pull upstream changes for a component:

```bash
git subtree pull --prefix=services/core-api upstream-core-api main --squash
git subtree pull --prefix=services/gateway upstream-gateway main --squash
git subtree pull --prefix=services/message-bus upstream-message-bus main --squash
git subtree pull --prefix=services/user-service upstream-user-service main --squash
git subtree pull --prefix=services/storage-service upstream-storage-service main --squash
git subtree pull --prefix=services/app-management upstream-app-management main --squash
git subtree pull --prefix=services/app-store-api upstream-app-store-api main --squash
git subtree pull --prefix=apps/ui upstream-ui main --squash
git subtree pull --prefix=apps/cli upstream-cli main --squash
git subtree pull --prefix=data/app-store-catalog upstream-app-store-catalog main --squash
git subtree pull --prefix=installer upstream-installer main --squash
```

## Development

### Go services
```bash
go work sync
cd services/message-bus && make build
```

### UI
```bash
cd apps/ui && pnpm install && pnpm dev
```

### All services (Docker Compose)
```bash
docker compose -f deploy/docker-compose.yml up
```

## Reference mirror

Full upstream repo mirrors are at `/home/sixdainas/6DAiNAS-OS-reference/` for offline inspection.
