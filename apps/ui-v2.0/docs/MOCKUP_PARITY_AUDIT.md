# UI 2.0 Mockup Parity Audit

## Purpose

This document is the durable visual-parity contract for the authenticated UI 2.0 routes. It maps
every supplied mockup to a live route, records the common shell geometry and readable-type targets,
and defines a repeatable comparison procedure.

The reference assets live in `docs/6DAINAS-Assets/ui-v2.0 MockUp`. All ten references are
1672 × 941 pixels. They describe composition and visual hierarchy; production data and supported
operations still come from the authenticated OS services.

When requirements conflict, use this order:

1. Security, data accuracy, and supported backend capabilities.
2. Accessibility and readable typography.
3. Shared shell and design-system consistency.
4. Page-level mockup composition and decoration.

Never invent a metric or enable an operation just to make a screen look like the mockup.

## Reference-to-route map

| Reference filename | Route | View source | Reference page |
| --- | --- | --- | --- |
| `ChatGPT Image Aug 12, 2026, 10_19_52 AM.png` | `/ui-v2/#/` | `src/views/DashboardPage.vue` | Dashboard |
| `ChatGPT Image Aug 12, 2026, 12_42_28 PM.png` | `/ui-v2/#/analytics` | `src/views/AnalyticsPage.vue` | Analytics |
| `ChatGPT Image Aug 12, 2026, 12_42_39 PM.png` | `/ui-v2/#/alerts` | `src/views/AlertsPage.vue` | Alerts & Notifications |
| `ChatGPT Image Aug 12, 2026, 12_42_48 PM.png` | `/ui-v2/#/store` | `src/views/StorePage.vue` | 6D AI Store |
| `ChatGPT Image Aug 12, 2026, 12_42_55 PM.png` | `/ui-v2/#/marketplace` | `src/views/MarketplacePage.vue` | 6D AI Marketplace |
| `ChatGPT Image Aug 12, 2026, 12_43_02 PM.png` | `/ui-v2/#/connect` | `src/views/ConnectPage.vue` | 6D AI Connect |
| `ChatGPT Image Aug 12, 2026, 12_43_15 PM.png` | `/ui-v2/#/apps` | `src/views/AppsPage.vue` | Apps |
| `ChatGPT Image Aug 12, 2026, 12_43_32 PM.png` | `/ui-v2/#/security` | `src/views/SecurityPage.vue` | Security |
| `ChatGPT Image Aug 12, 2026, 12_43_43 PM.png` | `/ui-v2/#/network` | `src/views/NetworkPage.vue` | Network |
| `ChatGPT Image Aug 12, 2026, 04_42_58 PM.png` | `/ui-v2/#/files` | `src/views/FilesPage.vue` | File Manager |

There are no supplied mockups for `/ui-v2/#/login` or `/ui-v2/#/settings`. Those pages must use
the shared tokens and accessibility targets, but cannot be declared pixel-matched to this set.

## Shared shell contract

The reference layout is a desktop control-console frame. Measurements below are normalized from
the 1672 × 941 references; small rasterization differences are acceptable.

| Region | Reference target | Acceptance |
| --- | --- | --- |
| Viewport | 1672 × 941 CSS pixels | Capture at exactly 1672 × 941, 100% zoom, DPR 1 |
| Global header | approximately 60 px high | 56–64 px; brand, search, and actions remain vertically centered |
| Bottom status bar | approximately 40 px high | 36–44 px; never overlaps route content |
| Left navigation | approximately 240 px wide | 232–248 px; stable across all ten routes |
| Right Copilot rail | approximately 300 px wide | 288–312 px when open; stable across routes |
| Main canvas | approximately 1080 px wide | consumes remaining width with no page-level horizontal scroll |
| Shell gutters | 12–16 px | consistent between rails, main canvas, and cards |
| Card gap | 12–16 px | consistent within each grid; no accidental double gap |
| Card radius | 8–12 px | one shared radius family; nested controls may be smaller |

The implementation anchors are `AppHeader`, `SideNavigation`, `AiCopilotPanel`, and
`SystemStatusBar` inside `App.vue`. Route views own only the center canvas. A route must not change
rail widths, header/status heights, global padding, or the position of the Copilot rail.

At the reference viewport:

- The page heading and first summary row start on the same vertical grid line on every route.
- Summary widgets use equal heights and aligned internal baselines.
- Cards follow a clear left-to-right, top-to-bottom reading order.
- The center canvas scrolls vertically when live data adds rows; widgets must not be compressed to
  unreadable sizes merely to keep everything above the fold.
- Tables scroll inside their card only when their intrinsic width exceeds the card. The entire page
  must not acquire horizontal overflow.

## Typography and accessibility acceptance targets

The original implementation used multiple 5–11 px declarations. Those sizes are not acceptable
for operational data. The following is the minimum readable scale for UI 2.0:

| Role | Target |
| --- | --- |
| Page title | 24 px, 1.2 line height, 600–700 weight |
| Hero/welcome title | 24–28 px, 1.2 line height |
| Card/section heading | 15–16 px, at least 1.3 line height, 600–700 weight |
| Primary body, navigation, controls | 14 px, at least 1.4 line height |
| Dense table rows and secondary labels | 13 px, at least 1.4 line height |
| Eyebrows, chips, badges, and timestamps | 12 px minimum, at least 1.3 line height |
| Summary metric value | 22–30 px according to card width |

Additional acceptance rules:

- Normal text meets WCAG 2.2 AA contrast of at least 4.5:1; large text and essential icon strokes
  meet at least 3:1.
- Text remains visible at 200% browser zoom without clipping, overlap, or loss of controls.
- Text containers wrap or ellipsize intentionally; no label is cut by a fixed-height card.
- Keyboard focus is always visible and has at least 3:1 contrast against adjacent colors.
- Desktop icon-only controls are at least 36 × 36 px; compact/mobile controls are at least
  44 × 44 px where space permits.
- Color is not the only status signal. State needs text, an icon, or both.
- Motion honors `prefers-reduced-motion` and cannot be required to understand a value.

## Route-by-route parity checklist

Each checklist describes visual regions, not fabricated feature requirements. A route passes when
the listed regions are present in the same hierarchy, aligned to the shared grid, readable at the
type targets above, and backed by real data or an explicit unavailable state.

### Dashboard — `/`

- [ ] Welcome/clock hero spans the top of the center canvas and aligns with five summary metrics.
- [ ] CPU, memory, storage, network, and application/container summary widgets have equal height and
      a single consistent icon/value/label hierarchy.
- [ ] System Health and Storage Overview form the next balanced two-column row.
- [ ] Favorite Apps and AI Insights form the lower two-column row without uneven orphan space.
- [ ] Live-data empty/error states preserve the page grid rather than collapsing the shell.
- [ ] Copilot suggestions and system insights align with the top of the dashboard content.

Current source anchors: `dashboard-hero`, `metric-grid`, `dashboard-grid-top`, and
`dashboard-grid-bottom`.

### Analytics — `/analytics`

- [ ] Heading controls and time/range context share one horizontal baseline.
- [ ] Five live summary widgets form one row.
- [ ] System Performance is the dominant full-width visualization with readable axes, legend, and
      sample context.
- [ ] Storage Capacity, Top Resource Apps, and Session Insights form a balanced three-card row.
- [ ] Dynamic chart points and timestamps may differ from the mockup, but plot padding and hierarchy
      remain comparable.

Current source anchors: `analytics-summary-grid`, `performance-panel`, and
`analytics-detail-grid`.

### Alerts & Notifications — `/alerts`

- [ ] Critical, Warning, Information, and Stored Events summary cards form one aligned row.
- [ ] Search/filter/severity controls are grouped in one toolbar with readable labels and targets.
- [ ] The alert list is the dominant left region; Current Activity and Supported Actions stack in a
      narrower right region.
- [ ] Severity, source, timestamp, message, and dismiss capability are distinguishable without
      relying on color alone.
- [ ] Dismiss confirmation is keyboard reachable and never implies that dismissing history resolves
      a live system condition.

Current source anchors: `alert-summary-grid`, `alerts-main-grid`, `alerts-list-panel`,
`alert-activity-card`, and `alert-actions-card`.

### 6D AI Store — `/store`

- [ ] Store identity, catalog context, and refresh state form a clear page hero.
- [ ] Catalog summary/categories remain visually secondary to application discovery.
- [ ] Search and category filters form one toolbar; filter state is obvious.
- [ ] Application cards use a consistent icon, title, publisher, description, state, and action grid.
- [ ] Catalog Categories, Install Safety, and Unavailable Store Features are organized as a stable
      supporting column/row rather than scattered widgets.
- [ ] Validate-before-install and explicit confirmation remain visible production safeguards.

Current source anchors: `store-heading`, `store-summary-grid`, `store-toolbar`,
`store-main-grid`, and `store-app-grid`. The reference promotional banner/ratings language must not
replace registered-catalog truth when those contracts are absent.

### 6D AI Marketplace — `/marketplace`

- [ ] Marketplace identity and refresh action align as one heading row.
- [ ] Category navigation remains prominent and does not wrap into irregular button heights.
- [ ] Search, compatibility, install state, and sort controls form a coherent toolbar.
- [ ] The application grid uses equal-width cards and a predictable left-to-right reading order.
- [ ] Catalog Trust Boundary and Commercial Features form a stable supporting rail.
- [ ] Pagination/load-more behavior does not cause card-width reflow.

Current source anchors: `marketplace-heading`, `marketplace-summary-grid`,
`marketplace-category-strip`, `marketplace-toolbar`, `marketplace-app-grid`, and
`marketplace-sidebar`. Creator profiles, credits, purchases, ratings, and paid entitlements remain
gated until corresponding services exist.

### 6D AI Connect — `/connect`

- [ ] Connection summary widgets use equal dimensions; a missing fifth reference metric does not
      produce a stretched or unbalanced row.
- [ ] Connection Topology is the dominant region and Capability Boundary is the supporting region.
- [ ] Remote SMB Configurations, Local SMB Shares, and Connection Events share a consistent lower
      grid and heading baseline.
- [ ] Online/offline state, access mode, and observation limits are readable without hover.
- [ ] Future connection operations appear together as clearly disabled/gated controls.

Current source anchors: `connect-summary-grid`, `connect-main-grid`, `connect-topology-card`,
`connect-resource-grid`, and `connect-operations-card`. The topology is a limited observation graph
of local interfaces, registered file peers, configured remote SMB records and configured local
shares. It is not a LAN scan or active-transport map. Invitations, tunnels and remote sessions still
cannot be presented as functional without production contracts.

### Apps — `/apps`

- [ ] Five application summary widgets form one aligned row.
- [ ] Search/filter/view controls occupy one toolbar with stable heights.
- [ ] Installed application cards form a regular grid; long names and statuses do not change card
      dimensions.
- [ ] Each card exposes status and supported actions with readable labels, visible focus, and safe
      confirmation for mutations.
- [ ] Pending Updates, Resource Usage, and App Health form one balanced detail row.
- [ ] Log and confirmation dialogs remain within the viewport and preserve keyboard focus.

Current source anchors: `app-summary-grid`, `installed-apps-panel`, `managed-app-card`, and
`apps-detail-grid`.

### Security — `/security`

- [ ] Five security summary widgets form one row and clearly distinguish observed evidence from
      unavailable telemetry.
- [ ] Security Posture and Observed Controls have a dominant/supporting relationship matching the
      reference visual hierarchy.
- [ ] Controls, event rows, and declared service rows use readable dense-table typography.
- [ ] Security Events and Declared Service Surface remain organized below/alongside the posture
      widgets without card-height distortion.
- [ ] Actionable Configuration is separated from gated Security Operations.
- [x] The Cyber Attack Map consumes only the dedicated authenticated `/v1/security/attack-map`
      contract. It renders approximate producer-supplied coordinates, health and privacy metadata,
      and remains explicitly unavailable with zero markers whenever that producer is unavailable.
- [ ] No attack count, firewall state, exposure claim, inferred location, or generic-event marker is
      fabricated to imitate the reference.

Current source anchors: `security-summary-grid`, `security-top-grid`, `security-controls-card`,
`cyber-attack-map-card`, `security-events-card`, `security-lower-grid`, and
`security-action-grid`.

Source update on 2026-08-13: the previously missing Cyber Attack Map contract is now implemented
with local Suricata/Fail2Ban ingestion, optional local MMDB enrichment, HMAC source labels, and a
bounded dedicated event store. The historical evidence and PARTIAL result below describe the build
captured before that contract existed and are intentionally not overwritten. A populated
reference/candidate/overlay/difference follow-up is recorded in the dated section below.

### Network — `/network`

- [ ] Five network summary widgets form one aligned row.
- [ ] Network Adapters and Live Traffic form the principal two-column region.
- [ ] Adapter and published-service tables keep headers aligned and values legible.
- [ ] Published Services and Connection Health form a clear lower hierarchy.
- [ ] Backend Capabilities groups adapter, firewall, DNS, tunnel, and VPN controls as disabled when
      the backend does not support them.
- [ ] Declared ports are labelled as metadata, not verified LAN/WAN firewall exposure.

Current source anchors: `network-summary-grid`, `network-main-grid`, `network-table-card`,
`network-traffic-card`, `network-lower-grid`, and `network-capability-grid`.

### File Manager — `/files`

- [ ] File Manager identity and global actions align in one heading row.
- [ ] Summary widgets are equal width; a missing reference metric does not stretch the remaining
      cards or create an irregular gap.
- [ ] File operations toolbar and path/breadcrumb bar form two compact, readable rows.
- [ ] The browser uses a stable three-region layout: locations sidebar, dominant file list/grid, and
      details panel.
- [ ] List headers and rows align; filenames truncate safely; selected/focused states are distinct.
- [ ] Supported create, upload, download, rename, and permanent-delete actions use explicit enabled
      states and confirmations.
- [ ] Cloud locations, version history/trash, secure links, and cross-device sync remain grouped as
      explicit capability gates.
- [ ] All navigation and file operations remain inside the hardened `/DATA` boundary.

Current source anchors: `files-summary-grid`, `files-toolbar`, `files-pathbar`,
`files-browser-grid`, `files-sidebar`, `files-list-panel`, `files-details-panel`, and
`files-capability-grid`.

## 2026-08-12 implementation audit result

The first full parity pass compared all ten routes at the exact 1672 × 941 reference viewport.
Before correction, 264 of the stylesheet's 310 explicit pixel font declarations were below 12 px.
Measured populated views included a 7 px median in File Manager, 8 px in Security, and 10 px in
Apps. This was a CSS issue, not browser zoom.

The corrective pass introduced shared 12/13/14/16/26 px type tokens, normalized operational
controls to 36–40 px heights, aligned real-data summary rows to five columns, increased table rows,
and added earlier reflow rules for dense widgets. Post-change headless QA at 1672 × 941 reported:

- a 12 px minimum among all visible text leaves on every tested route;
- zero route-level horizontal overflow on all ten mapped routes;
- stable 240 px navigation, 310 px Copilot rail, and 1,078 px main canvas at the reference viewport;
- the full 48-test component/service suite passing and a successful production build.

The post-change pass also exercised 1440 × 900, 1280 × 800, 1024 × 768, and 390 × 844 for
horizontal overflow and responsive shell behavior. Live authenticated content still needs the
normal human acceptance review because the automated visual pass intentionally did not store or
guess a user's credentials. Empty/error route states and synthetic GET-only fixture states were
used for safe layout measurement.

## 2026-08-13 post-fix production-gateway audit

This is a separate audit of the final gateway-served production bundle, not an amendment to the
2026-08-12 result. The captured entry asset is `/ui-v2/assets/index-AG14KdCi.js`. Every candidate
was loaded from `http://10.0.0.6/ui-v2/` at 1672 × 941 CSS pixels, 100% scale and DPR 1 with the
left navigation and Copilot rail open.

### Reproducibility and safety

- `scripts/parity-capture.mjs` intercepted every API read with deterministic, read-only test
  fixtures from `scripts/parity-fixtures.mjs`. Unknown reads, external requests and all writes are
  blocked. The fixture module is outside `src/` and is not part of the production module graph.
- A representative long/populated/warning run and an all-503 failure run each produced ten
  references, candidates, 50% overlays, difference images and measurement files. No comparison,
  navigation, page-script or request-leak errors occurred.
- Failure states preserve route composition while rendering `—`, `Unavailable`, `No telemetry`,
  or an equivalent explicit source error. No failed source silently became zero, Healthy, Stable,
  Clear, Secure or Online.
- `scripts/responsive-smoke.mjs` exercised all ten routes at 1440 × 900, 1280 × 800, 1024 × 768,
  390 × 844 and the half-viewport reflow equivalent of 200% zoom. All 50 samples passed: zero
  horizontal document/main overflow, 12 px minimum visible text, no icon-only target below 36 px,
  visible keyboard focus and working responsive navigation/Copilot drawers where applicable.
- Dialog interaction tests cover Apps confirmation/log dialogs, Alert dismissal, Store and
  Marketplace details/install dialogs, and File Manager operations. Focus enters the dialog,
  Tab/Shift+Tab stay inside, Escape closes applicable dialogs and focus returns to the invoker.

### Shared measured result

| Measurement | All ten routes | Acceptance |
| --- | ---: | --- |
| Header | 60 px | pass (56–64 px) |
| Left navigation | 240 px | pass (232–248 px) |
| Main canvas | 1,078 px | pass (1,070–1,086 px) |
| Copilot rail | 310 px | pass (288–312 px) |
| Bottom status bar | 41 px | pass (36–44 px) |
| Minimum rendered text | 12 px | pass; zero 5–11 px visible text |
| Desktop icon-only target violations | 0 | pass; all at least 36 × 36 px |
| Document/main horizontal overflow | 0 px | pass |

The final typography pass specifically corrected the populated Security service-state badges from
7 px to 12 px. The 200%-reflow pass also prevented status-bar icon controls from flexing below
36 px. Shared footer truth now says “Gateway connected” and “Telemetry incomplete” when health
sources are incomplete rather than claiming “System Online” or “Stable”.

### Route result

No route is labelled PASS. The measurable shell/readability/accessibility guardrails pass, but the
unmasked overlays show content and feature-region differences from the conceptual images. Those
differences are either live-data dependent or intentionally blocked by data truth, security or a
missing backend contract.

| Route | Result | Final measured composition | Exact remaining deviation |
| --- | --- | --- | --- |
| Dashboard | PARTIAL | Hero y68/h243; summaries y154/h140; primary row y325/h283; secondary row y622/h262. Major reference anchors differ by roughly 1–3 px. | Live machine values, application names and alert-derived health replace conceptual values. AI actions remain disabled without a configured provider; no fictional recommendation output is shown. |
| Analytics | PARTIAL | Heading y68/h60; summaries y140/h128; performance y280/h203; detail row y495/h218. | Only browser-session samples are plotted. Persistent history, forecasts, comparison periods and anomaly baselines shown conceptually are omitted or explicitly gated because no time-series contract exists. |
| Alerts | PARTIAL | Heading y68/h73; summaries y153/h103; main y268/h617; 698 px list + 344 px support rail; 67 px populated rows scroll internally. | Stored/current evidence replaces the mockup's fabricated 24-hour history. Acknowledge, assign, silence and resolution workflows remain gated without contracts. |
| 6D AI Store | PARTIAL | Heading y68/h98; boundary y178/h50; summaries y240/h104; toolbar y356/h57; 788/280 main columns y425/h510, each with intentional internal scroll. | No promotional campaign, recommendations, ratings, purchases or publisher-verification claims. Registered catalog discovery and explicit gated support occupy the safe equivalent region. |
| 6D AI Marketplace | PARTIAL | Heading y68/h98; summaries y240/h120; categories y372/h57; toolbar y441/h54; 808/260 body columns y507/h580. | Featured creators, credits, purchases, ratings, paid entitlements and commercial state have no production contracts and remain gated. |
| 6D AI Connect | PARTIAL | Heading y68/h98; summaries y240/h104; interactive topology/capability columns 763/305 at y356/h350; resources y718/h248; operations y978/h120. | The topology is limited to reported interfaces, registered file peers and configuration-only SMB/share relationships. It does not claim LAN discovery, active mounts, geography, tunnels or remote sessions. |
| Apps | PARTIAL | Heading y68/h104; summaries y182/h94; toolbar y299/h36; installed panel y286/h352 with internal app grid; details y648/h208. | Real compose/legacy-app state and supported actions replace fictional recommendation/update content. Unsupported legacy writes remain disabled. |
| 6D AI Security | PARTIAL | Heading y68/h98; summaries y240/h88; Cyber Attack Map y340/h483; posture/control/event region y834/h360; lower region y1206/h300. | The map frame is enabled but correctly reports geo-security telemetry unavailable and plots zero markers because no dedicated authenticated attack/IDS/geolocation contract exists. No attack count, firewall exposure, Fail2Ban or IDS status is fabricated. |
| 6D AI Network | PARTIAL | Heading y68/h98; summaries y240/h88; primary y340/h300; lower y652/h318. Published-service launch links are 36 × 36 px. | Adapter/firewall/DNS/tunnel/VPN mutations remain gated. Declared application ports are metadata and are not labelled verified exposure. |
| File Manager | PARTIAL | Heading y68/h93; boundary y169/h34; summaries y211/h87; toolbar/path rows h46; browser y414/h446 with 185/624/245 location/list/details columns; gates y868/h128. | Hardened `/DATA` browsing and supported mutations are real. Trash, history, secure links, cloud drives and cross-device sync remain gated; the extra truth boundary and capability row intentionally differ from the conceptual image. |

### Evidence index

- Representative summary and manifest: `docs/parity-evidence/2026-08-13/README.md` and
  `docs/parity-evidence/2026-08-13/manifest.json`.
- Candidate/reference/overlay/diff images: `docs/parity-evidence/2026-08-13/{candidates,references,overlays,diffs}/{route}.png`.
- Per-route geometry: `docs/parity-evidence/2026-08-13/measurements/{route}.json`.
- Forced-failure evidence: `docs/parity-evidence/2026-08-13/failure/`.
- Responsive and 200%-reflow evidence: `docs/parity-evidence/2026-08-13/responsive-smoke.json`.

### Regression and deployment checks

- Frozen dependency install completed without lockfile changes.
- Vitest: 22 files, 67 tests passed. `vue-tsc -b`, the Vite production build and `git diff
  --check` passed.
- The staged package tree contains the final UI under
  `build/sysroot/var/lib/6dainas-os/www/ui-v2`.
- The existing UI 1.x production build also completed successfully, including favicon validation.
- Core API File Manager route tests and gateway route/service tests passed.
- Normal gateway `/ui-v2/`, its hashed JavaScript/CSS assets and the preview URL returned 200.
  The UI 1.x `/` response hash remained unchanged during additive deployment.
- This is a sandbox deployment and gateway integration result, not a tagged-release installation
  or default-route promotion. UI 1.x remains the production default.

## 2026-08-13 Cyber Attack Map producer follow-up

This focused follow-up records the gateway-served security implementation after the dedicated
Suricata/Fail2Ban/GeoIP producer contract was added. It does not replace the broader dated audit
above and does not promote the route from PARTIAL to PASS.

- Gateway entry: `/ui-v2/assets/index-4xBB-5Et.js` (HTTP 200 from
  `http://10.0.0.6/ui-v2/#/security`).
- Capture: 1672 × 941 CSS px, DPR 1, navigation/Copilot open, deterministic GET-only
  representative producer fixture outside the production graph.
- Measured shell: header 60 px, navigation 240 px, main canvas 1,078 px, Copilot 310 px and status
  bar 41 px. There were zero visible text leaves below 12 px, zero icon-only targets below 36 px,
  zero route/page horizontal overflow, and no console, page-script, navigation or request failures.
- The populated map renders three sensor health states, HMAC source groups, approximate marker
  aggregation, event evidence, server-side filters, freshness, privacy/retention context and an
  accessible list. The unavailable state does not make a no-events claim when both observation
  sensors are absent.
- Result: **PARTIAL**. The supplied conceptual image depicts a different analytics-first
  composition, fabricated global volumes, firewall rules, bans and remediation actions. The
  implementation preserves the shared shell and operational hierarchy but uses only producer
  evidence, keeps security mutations gated, and scrolls the larger read-only map region inside the
  main canvas.
- Evidence: `docs/parity-evidence/2026-08-13-cyber-attack-map/` contains all ten reference,
  candidate, 50% overlay, difference and measurement artifacts. The focused Security files are
  `candidates/security.png`, `overlays/security.png`, `diffs/security.png`, and
  `measurements/security.json`.

The sandbox host does not currently have Suricata, Fail2Ban or an MMDB database. The new frontend
is deployed, but activating the new root-owned core binary and sensors requires administrator
authority; live production telemetry therefore remains an explicit deployment gap.

## Scope caveats

- Login and Settings have no matching images in the supplied set.
- Live values, timestamps, charts, usernames, machine names, storage devices, applications, events,
  peers, and file rows are expected to differ from the conceptual mockups.
- Some references depict capabilities that have no supported OS API. These remain visibly gated or
  absent. Disabled controls must explain the capability boundary and must not submit requests.
- AI provider setup, SMTP, domain control, Cloudflare setup, network mutation, firewall/IDS actions,
  commercial marketplace operations, remote connection writes, file version history/trash, secure
  share links, and cross-device sync remain gated until their production contracts exist.
- File Manager is intentionally restricted to `/DATA`; visual parity never widens that boundary.
- Visual parity means matching hierarchy, proportions, density, spacing, and styling. It does not
  mean copying fictional content or weakening confirmations, authorization, or auditability.

## Visual QA procedure

### 1. Prepare a reproducible build

1. Run unit tests and a production build from `apps/ui-v2.0`.
2. Serve the generated production assets at `/ui-v2/` through the normal gateway origin.
3. Authenticate with a QA account. Do not place tokens or credentials in screenshot scripts,
   fixtures, committed files, logs, or image metadata.
4. Use either a documented deterministic QA dataset or record the live machine state with the run.
   Never replace unavailable production values with mock data in the shipped bundle.

### 2. Fix the capture environment

1. Use Chromium at 100% browser zoom with a 1672 × 941 CSS-pixel viewport and device scale factor 1.
2. Hide browser chrome from the captured viewport.
3. Use the same font files and rendering platform for baseline and candidate captures.
4. Emulate `prefers-reduced-motion: reduce`, disable caret blinking, and wait for fonts to settle.
5. Wait for the route's initial API requests and layout to stabilize. Capture before the next
   polling interval changes live values.
6. Keep the left navigation and right Copilot panel open for the reference comparison.

### 3. Capture all mapped routes

Visit the ten routes in the mapping table and save one full-viewport image per route. Record the
commit, build identifier, browser version, capture timestamp, and sanitized dataset/machine label.
Dynamic regions that may be masked for pixel-diff purposes are limited to:

- clocks, dates, uptime, and timestamps;
- CPU, memory, network, storage, and application values;
- chart paths and point labels;
- user/machine names and data-dependent row contents.

Do not mask shell geometry, headings, typography, card bounds, grid gaps, controls, overflow,
empty/error states, or enabled/disabled states.

### 4. Compare in two passes

**Structural overlay**

- Scale neither image. Overlay candidate and reference at 50% opacity.
- Header/status height drift should be no more than 4 px.
- Left-rail drift should be no more than 8 px and right-rail drift no more than 12 px.
- Main widget edges and repeated grid lines should normally be within 8 px.
- Record every region whose order, span, alignment, or density differs from the reference.

**Readable-content review**

- Inspect at 100% zoom, not a scaled document preview.
- Verify the typography table, contrast, wrapping, truncation, focus, disabled states, and table
  alignment.
- Exercise short, typical, and long live values. A card that passes only with short fixture text
  does not pass.
- Verify vertical scrolling and confirm there is no page-level horizontal scrollbar.

### 5. Functional and responsive guardrails

After the 1672 × 941 comparison, verify keyboard navigation and run the existing component/service
tests. Then smoke-test at 1440 × 900, 1280 × 800, 1024 × 768, and 390 × 844. These sizes are not
pixel-matched to the supplied desktop references, but they must remain usable and preserve the same
reading order.

### 6. Record the result

For each route, attach the reference, candidate, optional overlay/diff, tested commit, and a short
list of accepted dynamic differences and unresolved structural differences. A route is complete
only when every checklist item is either verified or explicitly documented as a safe capability
deviation.
