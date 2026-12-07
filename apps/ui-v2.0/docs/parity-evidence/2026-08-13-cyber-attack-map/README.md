# UI 2.0 production-gateway parity evidence

- Captured: 2026-08-13T18:21:51.319Z
- Gateway: `http://10.0.0.6/ui-v2/`
- Fixture mode: `representative` (browser-level GET interception; test-only token)
- Viewport: 1672 × 941 CSS px; DPR 1
- Browser: 151.0.7922.108
- Commit at capture: `a42d2118ee0ea6ab6200cdac02a2a2b1f4469f7c`
- Gateway entry asset: `/ui-v2/assets/index-4xBB-5Et.js`

## Automated measurements

| Route | HTTP | Candidate | Overlay | Diff | Header | Nav | Main | Copilot | Status | Min text | <12px | Page overflow | Icon target violations |
| --- | ---: | --- | --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Dashboard | 200 | [PNG](candidates/dashboard.png) | [50%](overlays/dashboard.png) | [difference](diffs/dashboard.png) | 60 | 240 | 1078 | 310 | 41 | 12 | 0 | 0 | 0 |
| Analytics | 200 | [PNG](candidates/analytics.png) | [50%](overlays/analytics.png) | [difference](diffs/analytics.png) | 60 | 240 | 1078 | 310 | 41 | 12 | 0 | 0 | 0 |
| Alerts & Notifications | 200 | [PNG](candidates/alerts.png) | [50%](overlays/alerts.png) | [difference](diffs/alerts.png) | 60 | 240 | 1078 | 310 | 41 | 12 | 0 | 0 | 0 |
| 6D AI Store | 200 | [PNG](candidates/store.png) | [50%](overlays/store.png) | [difference](diffs/store.png) | 60 | 240 | 1078 | 310 | 41 | 12 | 0 | 0 | 0 |
| 6D AI Marketplace | 200 | [PNG](candidates/marketplace.png) | [50%](overlays/marketplace.png) | [difference](diffs/marketplace.png) | 60 | 240 | 1078 | 310 | 41 | 12 | 0 | 0 | 0 |
| 6D AI Connect | 200 | [PNG](candidates/connect.png) | [50%](overlays/connect.png) | [difference](diffs/connect.png) | 60 | 240 | 1078 | 310 | 41 | 12 | 0 | 0 | 0 |
| Apps | 200 | [PNG](candidates/apps.png) | [50%](overlays/apps.png) | [difference](diffs/apps.png) | 60 | 240 | 1078 | 310 | 41 | 12 | 0 | 0 | 0 |
| 6D AI Security | 200 | [PNG](candidates/security.png) | [50%](overlays/security.png) | [difference](diffs/security.png) | 60 | 240 | 1078 | 310 | 41 | 12 | 0 | 0 | 0 |
| 6D AI Network | 200 | [PNG](candidates/network.png) | [50%](overlays/network.png) | [difference](diffs/network.png) | 60 | 240 | 1078 | 310 | 41 | 12 | 0 | 0 | 0 |
| File Manager | 200 | [PNG](candidates/files.png) | [50%](overlays/files.png) | [difference](diffs/files.png) | 60 | 240 | 1078 | 310 | 41 | 12 | 0 | 0 | 0 |

## Fixture and safety boundary

- All `/v1/*` and `/v2/*` GET requests are fulfilled or explicitly rejected by the capture process. Unknown API reads receive 501 and never reach production.
- Non-GET API requests are blocked. The token exists only in the isolated browser context and is never written to an artifact or log.
- The fixture module is under `scripts/` and is not imported by `src/`, the Vite entry graph, or the production bundle.
- `populated`, `long`, `warning`, and combined `representative` profiles are available. `failure` forces 503 responses and writes to a separate evidence subdirectory by default.

## Interpretation limits

- These images prove gateway-served shell/layout behavior with deterministic representative reads; they do not prove live backend correctness or release promotion state.
- The difference images are intentionally unmasked. Text and conceptual content differences from the mockups therefore contribute to every diff.
- The harness inventories visible geometry and icon-only target sizes. It does not open every modal or replace keyboard/focus acceptance testing.
- Automated guardrails do not by themselves establish visual parity; overlays still require route-by-route human review.
