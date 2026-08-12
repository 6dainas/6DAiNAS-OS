# 6DAiNAS-OS UI 2.0

UI 2.0 is the next-generation 6DAiNAS-OS interface. It is developed independently in
`apps/ui-v2.0` while the production interface remains in `apps/ui`.

The first visual reference is the
[UI 2.0 dashboard mockup](<../../docs/6DAINAS-Assets/ui-v2.0 MockUp/ChatGPT Image Aug 12, 2026, 10_19_52 AM.png>).

## Current status

Dashboard milestone implemented with typed mock data:

- Responsive application shell, header, navigation, AI Copilot, and system status bar
- CPU, RAM, storage, network, and container metric cards
- System health and storage overview panels
- Favorite applications and AI insight panels
- Desktop, tablet, and mobile layouts
- Component interaction tests, type checking, and an independent production build

The dashboard service currently returns fixtures. It is deliberately isolated behind
`DashboardService` so live 6DAiNAS APIs can replace the mock implementation without changing the
visual components.

## Proposed foundation

- Vue 3, TypeScript, and Vite
- Vue Router for page-level navigation
- Pinia for client state and server-session state
- Vitest and Vue Test Utils for component tests
- Playwright for critical browser flows
- A typed API adapter around the existing 6DAiNAS-OS gateway
- CSS design tokens with component-scoped styles; no hard-coded credentials or server addresses

The dashboard milestone uses this foundation. Pinia will be introduced only when shared mutable
state is required by live API integration.

## Development

UI 2.0 has its own lockfile and dependency workspace so Vue 3 dependencies cannot alter the
production Vue 2 dependency graph. Run its commands from this directory:

```bash
cd apps/ui-v2.0
pnpm install
pnpm dev
pnpm typecheck
pnpm test
pnpm build
```

The development and production base path is `/ui-v2/`.

## Compatibility rule

UI 2.0 must be additive. It must not replace, rename, or modify the production `apps/ui` build
until authentication, dashboard, applications, files, settings, and recovery paths reach agreed
feature parity.

See [IMPLEMENTATION_PLAN.md](docs/IMPLEMENTATION_PLAN.md) for the first-step plan and acceptance
criteria.
