# UI 2.0 — First-Step Implementation Plan

## 1. Product direction

The mockup defines a desktop-first NAS control center with an AI-assisted operating model. The
interface should feel calm, operational, and information-dense without hiding system health.

The first implementation step is the visual and architectural foundation—not backend feature
development. This isolates layout and design decisions from API behavior and prevents the new UI
from inheriting legacy component coupling.

## 2. Mockup anatomy

```text
AppShell
├── GlobalHeader
│   ├── Brand
│   ├── UniversalSearch
│   └── Notifications / theme / activity / account
├── SideNavigation
│   ├── Dashboard / Analytics / Alerts
│   ├── 6D AI products
│   └── Storage and system summaries
├── DashboardPage
│   ├── Welcome and clock
│   ├── CPU / RAM / storage / network / container metrics
│   ├── SystemHealthCard
│   ├── StorageOverviewCard
│   ├── FavoriteAppsCard
│   └── AIInsightsCard
├── AICopilotPanel
│   ├── Conversation entry
│   ├── Suggested system actions
│   └── System insights
└── SystemStatusBar
    ├── Online and release status
    └── Uptime / LAN / quick actions / settings
```

## 3. Milestone 0 — foundation selected

Implemented foundation decisions:

1. Vue 3 + TypeScript + Vite is the UI 2.0 foundation.
2. The independent route and build base is `/ui-v2/`.
3. Inventory existing gateway APIs for authentication, metrics, storage, applications, alerts, and
   settings.
4. Define browser support and target display sizes.
5. Decide whether the AI Copilot is locally hosted, cloud hosted, or provider-pluggable.
6. Define the security boundary: provider credentials remain server-side and never enter browser
   persistence, logs, or build-time environment files.

The core API inventory and authenticated dashboard integration are complete. AI hosting/security,
browser support policy, and unsupported write contracts remain explicit rollout gates.

## 4. Milestone 1 — static application shell implemented

The first dashboard implementation now exists in `apps/ui-v2.0` as responsive components fed by
typed live service adapters. Fixtures remain test-only and are excluded from the production graph.

### Foundation

- Establish color, typography, spacing, radius, elevation, blur, focus, and motion tokens.
- Use the official 6DAiNAS logo assets from `docs/6DAINAS-Assets/Logo`.
- Build light-independent dark tokens first; keep semantic names so a light theme can follow.
- Provide reduced-motion behavior and visible keyboard focus from the beginning.

### Layout

- Desktop: fixed left navigation, flexible center canvas, right Copilot rail, and bottom status bar.
- Tablet: collapse the Copilot rail into a drawer and reduce metric-card columns.
- Mobile: use an off-canvas navigation drawer, single-column cards, and a compact status bar.
- Avoid fixed content heights; dashboard regions must scroll without trapping keyboard focus.

### Component boundaries

- Keep cards presentational and pass data through typed props.
- Put all mock data in fixtures, never inline inside visual components.
- Introduce one API interface with a mock implementation; do not call endpoints directly from cards.
- Use semantic HTML and accessible labels for icon-only actions.

### Milestone 1 acceptance criteria

- Matches the supplied 1672 × 941 mockup at its reference viewport.
- Remains usable at 1440 px, 1024 px, 768 px, and 390 px widths.
- Supports keyboard-only navigation with a logical focus order.
- Meets WCAG AA contrast for text, controls, alerts, and focus indicators.
- Has no horizontal page overflow at supported widths.
- Includes visual tests for the shell and unit tests for navigation/collapsible regions.
- Builds independently without changing the `apps/ui` production output.
- Contains no real NAS data, API keys, tokens, passwords, or hard-coded device addresses.

### Implementation versus visual acceptance — 2026-08-13

Implementation status and mockup acceptance are deliberately tracked separately:

| Milestone / route | Implementation | Mockup acceptance |
| --- | --- | --- |
| Shared authenticated shell | Implemented | Passed numeric shell guardrails; visual sign-off remains part of each route |
| Dashboard | Implemented | Partial |
| Analytics | Implemented | Partial |
| Alerts & Notifications | Implemented | Partial |
| 6D AI Store | Implemented with unsupported commercial features gated | Partial |
| 6D AI Marketplace | Implemented with unsupported commercial features gated | Partial |
| 6D AI Connect | Interactive read-only observation topology implemented; write capabilities gated | Partial |
| Apps | Implemented | Partial |
| 6D AI Security | Authenticated read-only Cyber Attack Map producer and interactive UI implemented; host sensors are separately provisioned | Partial; populated gateway-served evidence captured, but the conceptual mockup still differs and live sensor activation needs administrator provisioning |
| 6D AI Network | Implemented read-only with mutation capabilities gated | Partial |
| File Manager | Implemented with hardened `/DATA` operations | Partial |

The dated evidence is under `docs/parity-evidence/2026-08-13`; the post-producer Cyber Attack Map
capture is under `docs/parity-evidence/2026-08-13-cyber-attack-map`. All ten routes pass the measurable
shell, readability, icon-target, overflow, degraded-state and responsive guardrails, but none is
called a visual PASS because the supplied conceptual references contain content and backend
capabilities that cannot be reproduced truthfully or safely.

## 5. Follow-on milestones

1. **Core integration:** authentication, session refresh, system metrics, storage, and applications.
2. **Operational pages:** analytics, alerts, the hardened File Manager, and settings are
   implemented; updates and recovery flows remain follow-on work.
3. **AI platform:** Copilot, AI Store, AI Marketplace, and AI Connect through server-side APIs.
4. **Hardening:** error boundaries, offline behavior, audit events, localization, accessibility, and
   performance budgets.
5. **Controlled rollout:** opt-in preview, migration testing, parity sign-off, then production switch.

## 6. Initial performance budgets

- Application shell JavaScript: target less than 250 KB compressed.
- Initial CSS: target less than 60 KB compressed.
- Largest Contentful Paint: less than 2.5 seconds on the supported minimum device.
- Interaction to Next Paint: less than 200 ms for local navigation and card actions.
- Route-level code splitting for every non-dashboard page.

## 7. Guardrails

- Do not copy legacy Vue 2 components directly; extract behavior through documented interfaces.
- Do not store secrets in Pinia, local storage, session storage, URLs, analytics, or console output.
- Do not let AI actions execute system changes without server authorization and explicit user
  confirmation.
- Do not couple UI versioning to backend binary versions; negotiate capabilities through APIs.
- Keep UI 1.x build and release workflows operational throughout development.
