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

## 3. Milestone 0 — closed 2026-12-31

- [x] **Foundation.** Vue 3 + TypeScript + Vite.
- [x] **Route and build base.** `/ui-v2/`, with a hash router (`/ui-v2/#/apps`). The gateway sends
  an address typed without the hash (`/ui-v2/apps`) to the right page.
- [x] **API inventory.** The table in
  [PRODUCTION_INTEGRATION_PLAN.md](PRODUCTION_INTEGRATION_PLAN.md#confirmed-service-map) lists
  every endpoint UI 2.0 calls. A new call adds a row there in the same change.
- [x] **Browser support.** See below.
- [x] **Where 6D AI runs.** On the NAS. A cloud plan can be added later, see below.
- [x] **Security boundary.** Provider keys stay on a server, see below.
- [x] **Languages.** Reuse the classic UI's translations, see below.

### Browser support and screen sizes

Chrome and Edge 111, Firefox 114, Safari and iOS Safari 16.4, and anything newer. These are the
versions Vite's default build already aimed at, now written down. The list lives in `browserslist` in
`package.json`, and `vite.config.ts` compiles for exactly that list. The classic UI keeps its own list.

Screen widths checked on every change: 1672, 1440, 1024, 768 and 390 px.

### 6D AI: hosting and security

- **Now:** a local model on the NAS, described in
  [LOCAL_AI_COPILOT.md](../../../docs/LOCAL_AI_COPILOT.md). The browser talks only to the signed-in
  core API. It cannot pick a model or an address, and nothing leaves the NAS.
- **Later, opt-in:** the 6D AI NAS plan. The owner's choice of 2026-12-09
  (`design/ecosystem/index.html`) is a saved setting, Local AI or the plan, with an optional fall
  back to local. Its GPU threshold, plans and billing are still open there. They do not block API
  integration, because the browser keeps calling the same core API.
- **Rule for both:** a provider key never reaches the browser or the NAS image, a log, a URL or a
  build-time environment file. AI answers never run a system change by themselves.

### Languages

Done ([#218](https://github.com/6dainas/6DAiNAS-OS/issues/218)). UI 2.0 has the 31 languages of the classic UI.
The choice is in Settings > General. It is saved in the account's `system` settings, where the classic
UI keeps it too, so one choice covers both.

- **Write a text:** `t('Delete {name}?', { name })` from `@/i18n`. The English text is the key. Use two
  texts for one and many: `count === 1 ? t('1 file') : t('{count} files', { count })`. Never test what a
  text says in code, because it is another text in another language.
- **After adding or removing a text:** `node scripts/i18n.mjs --write` updates `src/i18n/messages/en_us.json`,
  the list of every text. The unit tests fail when a text is not in the list, when a template has text
  without `t()`, and when a translation has other placeholders than the English text.
- **Translate:** copy lines from `en_us.json` to the file of the language and change the right side. A text
  without a translation shows in English. Each language file now has about 190 of the 2,000 texts: the
  navigation, sign-in, the main buttons and states. They still need a check by native speakers.
- **Dates and numbers:** pass `dateLocale()` instead of `undefined` as the locale.
- **Right to left:** Arabic mirrors the page. Use logical CSS properties (`margin-inline-start`, `inset-inline-end`).
- **Not translated:** texts that come from the NAS services, such as alert titles, role descriptions and error messages.

Two things differ from the first plan. There is a small module instead of `vue-i18n`, because its message
format gives `|`, `@` and `{` in the English texts a meaning. And UI 2.0 has its own language files, because
only about 70 texts are the same in both UIs, and the classic UI goes away.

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

### Milestone 1 acceptance criteria — met 2026-12-31

- [x] **Matches the design at 1672 × 941.** The August mockup was replaced by the UI 2.0 final design
  of 2026-12-09 (`design/ecosystem/`), so that is the reference now. The approved look of the built
  shell is `tests/visual/screenshots/dashboard-1672.png`.
- [x] **Usable at 1440, 1024, 768 and 390 px.** One screenshot per width. On a phone the search icon
  opens the search box.
- [x] **Keyboard only, in a logical order.** Tab never lands on a control outside the window. The
  phone menu and the 6D AI drawer take focus when they open, close with Esc and give focus back.
- [x] **WCAG AA contrast.** axe checks the dashboard at all five widths in the default theme. It
  cannot judge text over a gradient or a blurred background, so check that by eye when it changes.
- [x] **No horizontal overflow** at the five widths.
- [x] **Visual tests for the shell** (`pnpm test:visual`) and unit tests for the menu and the drawers.
- [x] **Builds on its own**, without changing the `apps/ui` output.
- [x] **No real NAS data, keys or device addresses in the build.** The address in `.env.example` and
  `vite.config.ts` is a development proxy target and is not shipped.

### Implementation versus visual acceptance — 2026-08-13

This is the August record against the first mockups. The final design of 2026-12-09 replaced them.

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
