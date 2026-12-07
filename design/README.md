# 6DAiNAS-OS design

`ecosystem/` is a self-contained, interactive design spec (open `ecosystem/index.html` in a browser, no build step).

| File | What it holds |
|---|---|
| `ecosystem/index.html` | Page structure and section copy |
| `ecosystem/data.js` | Screen catalogue (routes, live vs new APIs, states, links), platforms, feature matrix, roles, flows, roadmap |
| `ecosystem/app.js` | Renderers: device bench (V1 and V2 wireframes), admin state machine, architecture, flowcharts, navigation map |
| `ecosystem/styles.css` | V2 design tokens (from `apps/ui-v2.0`) and the wireframe kit |

Sections: ecosystem map · clickable screen bench (UI V1/V2 × Web/Windows/Linux/Android/iOS × desktop/tablet/phone) ·
admin, users and invitations (permission matrix, invitation states, identity API, data model) · architecture ·
platform feature pack and packaging · five flowcharts · navigation map · V1→V2 inventory · 16-week roadmap.

Endpoints tagged **Live** were read from `apps/ui-v2.0/src/services` and `services/*/route`; **New** endpoints are proposals.
To add a screen: add an entry to `ECO.screens` in `data.js` and a renderer with the same id in `R` in `app.js`.
