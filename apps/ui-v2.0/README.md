# 6DAiNAS-OS UI 2.0

UI 2.0 is the next-generation 6DAiNAS-OS interface. It is developed independently in
`apps/ui-v2.0` while the production interface remains in `apps/ui`.

The first visual reference is the
[UI 2.0 dashboard mockup](<../../docs/6DAINAS-Assets/ui-v2.0 MockUp/ChatGPT Image Aug 12, 2026, 10_19_52 AM.png>).

## Current status

Planning only. No runtime or build dependencies have been introduced yet.

The first milestone is a static, responsive, accessible application shell that establishes the
design system and dashboard composition before any live API integration.

## Proposed foundation

- Vue 3, TypeScript, and Vite
- Vue Router for page-level navigation
- Pinia for client state and server-session state
- Vitest and Vue Test Utils for component tests
- Playwright for critical browser flows
- A typed API adapter around the existing 6DAiNAS-OS gateway
- CSS design tokens with component-scoped styles; no hard-coded credentials or server addresses

These choices must be confirmed during Milestone 0 before scaffolding the application.

## Compatibility rule

UI 2.0 must be additive. It must not replace, rename, or modify the production `apps/ui` build
until authentication, dashboard, applications, files, settings, and recovery paths reach agreed
feature parity.

See [IMPLEMENTATION_PLAN.md](docs/IMPLEMENTATION_PLAN.md) for the first-step plan and acceptance
criteria.
