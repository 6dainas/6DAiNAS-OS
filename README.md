# 6DAiNAS-OS

India's 1st Open-Source NAS Operating System for all hardware and old devices.

Built on the [CasaOS](https://github.com/IceWhaleTech/CasaOS) ecosystem, rebranded and enhanced as a standalone platform by [6DAiNAS](https://6dainas.cloud).

## Links

- **Website**: https://6dainas.cloud
- **OS Portal**: https://os.6dainas.cloud
- **Blog & Telemetry**: https://os-blog.6dainas.cloud
- **Admin Dashboard**: https://admin.6dainas.cloud

## Structure

```
6DAiNAS-OS/
├── services/
│   ├── core-api/         — Core REST API (Go)
│   ├── gateway/          — Reverse proxy / routing (Go)
│   ├── message-bus/      — Event bus (Go)
│   ├── user-service/     — Auth & users (Go)
│   ├── storage-service/  — Disk management (Go)
│   ├── app-management/   — App lifecycle (Go)
│   └── app-store-api/    — App store API (catalog)
├── apps/
│   ├── ui/               — Web frontend (Vue.js / pnpm)
│   ├── ui-v2.0/          — Opt-in Vue 3 dashboard at /ui-v2/
│   └── cli/              — CLI tool (Go)
├── data/
│   └── app-store-catalog/ — App catalog data (JSON)
├── installer/            — Install scripts (bash)
├── deploy/               — Docker Compose and deployment configs
├── docs/                 — Project documentation
├── scripts/              — Dev and CI helper scripts
├── go.work               — Go workspace (links all Go modules)
└── pnpm-workspace.yaml   — pnpm workspace (links apps/ui)
```

## Development

### Go services
```bash
go work sync
cd services/core-api && go build -o bin/casaos .
```

### UI
```bash
cd apps/ui && pnpm install && pnpm dev
```

### UI 2.0 preview
```bash
cd apps/ui-v2.0 && pnpm install && pnpm dev
```

### All services (Docker Compose)
```bash
docker compose -f deploy/docker-compose.dev.yml up
```

## Current development records

Start with [`docs/New-LogFile-System/logfiles/ai-context.md`](docs/New-LogFile-System/logfiles/ai-context.md)
for the compact current project state. Detailed pre-UI-v2 history remains preserved under
[`docs/Log-Files/`](docs/Log-Files/).

## Upstream

Based on CasaOS by IceWhale Technology. Each service subtree can pull upstream changes:
```bash
git subtree pull --prefix=services/core-api upstream-core-api main --squash
```
