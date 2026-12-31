# 6DAiNAS-OS UI 2.0

UI 2.0 is the next-generation 6DAiNAS-OS interface. It is developed independently in
`apps/ui-v2.0` while the production interface remains in `apps/ui`.

The first visual reference is the
[UI 2.0 dashboard mockup](<../../docs/6DAINAS-Assets/ui-v2.0 MockUp/ChatGPT Image Aug 12, 2026, 10_19_52 AM.png>).

## Current status

Dashboard milestone now includes the first live integration slice:

- Responsive application shell, header, navigation, AI Copilot, and system status bar
- CPU, RAM, storage, network, and container metric cards
- System health and storage overview panels
- Favorite applications and AI insight panels
- Desktop, tablet, and mobile layouts
- Same-origin login, token refresh, session expiry, and logout
- Live CPU, RAM, network, storage, app, version, user, and notification adapters
- Live application launch links and `Ctrl/Cmd + K` filtering
- Settings route with authenticated password reset
- Local CPU-only Copilot through authenticated core APIs and the isolated, release-managed Ollama runtime
- Explicitly gated SMTP, domain, Cloudflare, and additional AI-provider controls until server APIs exist
- Live Apps route with resource usage, state filters, logs, health, updates and confirmation-gated lifecycle operations
- Live Alerts route combining dismissible stored service events with non-dismissible current-state checks
- Live Analytics route with bounded session performance charts, capacity, network rates and top application usage
- Read-only Network route with adapter counters, session traffic, gateway ingress and declared app services
- Evidence-limited Security posture route with update, disk, anonymous-share and declared-service observations, plus a live Cyber Attack Map backed by the packaged passive Suricata/Fail2Ban/DB-IP producer (truthfully unavailable when host provisioning cannot complete)
- Registered-catalog AI Store with architecture filtering and confirmation-gated dry-run/install workflow
- Full registered Marketplace with real categories, bounded pagination and the same safe install workflow
- Read-only Connect console with an interactive, source-labelled topology of local interfaces, known file peers, sanitized SMB configurations and local shares
- Hardened local File Manager with `/DATA` confinement, safe upload/download, non-overwriting copy/move, rename, folders and confirmation-gated permanent deletion
- Partial-service warnings, retry states, and visibility-aware polling
- Route-level code splitting for every non-dashboard page
- Component interaction tests, type checking, and an independent production build

Production builds use the live `DashboardService`. Fixtures are imported only by tests and are not
part of the production JavaScript graph.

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
pnpm test:visual
pnpm parity:capture
pnpm parity:capture -- --mode failure
pnpm parity:responsive
```

`pnpm test:visual` opens the build in Chromium at the five planned widths, with test data, and
compares it with `tests/visual/screenshots`. It also checks Tab order, contrast and overflow. Run
`pnpm build` first, and once `pnpm exec playwright install chromium`, or set
`PLAYWRIGHT_CHROMIUM_PATH` to a Chromium you have. When a change to the look is intended, run
`pnpm test:visual --update-snapshots` and commit the new pictures.

The parity commands capture the gateway-served production bundle with test-only intercepted reads.
They write dated references, candidates, overlays, diffs, per-route geometry, failure-state evidence,
and responsive/200%-reflow measurements under `docs/parity-evidence/`.

For an unprivileged sandbox preview that keeps gateway JWT enforcement intact:

```bash
pnpm preview:sandbox -- --gateway http://10.0.0.6 --port 4174
```

The sandbox preview command rejects loopback gateway targets because the backend intentionally
skips JWT validation for direct loopback service calls. It is validation tooling, not the production
deployment mechanism.

The development and production base path is `/ui-v2/`.

Copy `.env.example` to `.env.local` only when a development proxy target must be changed. Production
requests use same-origin `/v1` and `/v2` gateway routes.

## Compatibility rule

UI 2.0 must be additive. It must not replace, rename, or modify the production `apps/ui` build
until authentication, dashboard, applications, files, settings, and recovery paths reach agreed
feature parity.

See [IMPLEMENTATION_PLAN.md](docs/IMPLEMENTATION_PLAN.md) for visual acceptance criteria and
[PRODUCTION_INTEGRATION_PLAN.md](docs/PRODUCTION_INTEGRATION_PLAN.md) for service mapping, security
gates, and rollout phases.
