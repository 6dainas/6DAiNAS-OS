# 6DAiNAS-OS design

`ecosystem/` is a self-contained, interactive design spec (open `ecosystem/index.html` in a browser, no build step).

| File | What it holds |
|---|---|
| `ecosystem/index.html` | Page structure and section copy |
| `ecosystem/data.js` | Screen catalogue (routes, live vs new APIs, states, links), platforms, feature matrix, roles, flows, roadmap |
| `ecosystem/app.js` | Renderers: device bench (UI 2.0 final design, and the release as screenshots), admin state machine, architecture, flowcharts, navigation map |
| `ecosystem/styles.css` | Page styles and the proposed-design glass kit: five themes (`data-th`), glass level (`data-gl`), curved sidebar |

Sections: ecosystem map · design review and decisions (2026-12-09) · notification pipeline · feature-by-feature check against the release · clickable screen bench (UI 2.0 final design × Web/Windows/Linux/Android/iOS × desktop/tablet/phone, plus the release screenshots) ·
admin, users and invitations (permission matrix, invitation states, identity API, data model) · architecture ·
platform feature pack and packaging · five flowcharts · navigation map · V1→V2 inventory · 16-week roadmap.

Endpoints tagged **Live** were read from `apps/ui-v2.0/src/services` and `services/*/route`; **New** endpoints are proposals.
To add a screen: add an entry to `ECO.screens` in `data.js` and a renderer with the same id in `R` in `app.js`.

The proposed design on the bench is interactive: the file manager keeps an in-memory tree (new, cut, copy, paste, rename, recycle bin), the bell and Alerts share one notification list, Settings › Appearance switches the theme, and Marketplace walks through plans, add-ons and the device limit. Prices and limits there are placeholders.

The design on the bench is final (2026-12-09). The earlier UI 2.0 build is no longer shown here; its code stays in `apps/ui-v2.0`, where this design will be built.
