# 6DAiNAS-OS — UI/UX & Frontend Dashboard Analysis Report

> **Scope:** complete analysis of the current Vue 2.7 frontend (`apps/ui/`) — pages, widgets, settings, file browser, app store — followed by prioritised improvement recommendations and a catalog of new widget proposals with implementation notes.
>
> **Audience:** product + engineering. Sections 1–10 are the audit; sections 11–17 are the action plan.
>
> **Repository state at write time:** `v0.6.0-beta.3` on `main`, UI bundle hash `b807693e`, deployed at `/var/lib/6dainas-os/www/`.
>
> **Last updated:** 2026-05-18

---

## 1. Executive Summary

| Dimension | Current State | Target State (12 months) |
|---|---|---|
| Frontend stack | Vue 2.7 + Buefy 0.9 + Bulma 0.9 + Vuex 3 + vue-i18n 8 (Vue CLI 5 + Webpack 5) | Vue 3 + Pinia + Vite + Tailwind v4 (Vue 2 EOL was 2023-12-31; we're on borrowed time) |
| Page count | 4 views (`Home`, `Login`, `Welcome`, `AppLauncherCheck`) | +5 (System Logs, Storage Manager full-page, Updates Center, Activity, Settings full-page) |
| Dashboard widgets | 4 (Clock, CPU, Network, Disks) + a Settings widget | 12+ (add Docker, Power/Thermals, Updates, Network Devices, Backups, Activity, Quick Actions, RAID, Containers, Logs, AI, Calendar) |
| Settings surface | Floating dropdown panel (~9 toggles + 3 modals) on TopBar | Dedicated `/settings` page with sectioned navigation (System, Network, Storage, Apps, Security, Backup, Advanced) |
| i18n | 33 locales ✓ | maintain; add RTL polish for `ar_SA`/`he_IL` |
| Accessibility | Buefy baseline; 73 ARIA hits; no skip-links, modal `role="dialog"` mostly missing | WCAG 2.1 AA: skip-links, focus traps, keyboard nav for app cards + file browser, contrast audit |
| Mobile / responsive | Limited — single `@media (max-width: 480px)` block in BrandBar.vue; dashboard widgets don't reflow well below 768px | Full-width mobile dashboard with stacked widgets, swipeable settings panel |
| Telemetry → admin | ✅ fixed in v0.6.0-beta.3 (BUG-011); device_id now reaches `admin.6dainas.cloud` | Add an opt-out toggle in Settings (currently always-on, no UI control) |
| Console errors on prod install | Multiple red rows visible in DevTools (Installer-Bug-15 screenshots) | Zero by default; structured client-side error log to `window.__6dainas_debug.lastError` already exists ([main.js global handler](../../apps/ui/src/main.js)) but isn't surfaced in any UI |

**Top 3 highest-leverage improvements** (full rationale in §13):

1. **Replace the settings dropdown with a dedicated `/settings` page** — current dropdown is cramped, has no scroll, hides update-progress behind a modal that polls a file path, and lacks any grouping. This alone unlocks 80% of the new-feature surface.
2. **Add a Docker / Containers widget** — every installed app today is a Docker container, but there's no first-class card showing container state. Users currently learn an app is unhealthy only when they click it. (Spec in §14, widget #1.)
3. **Build a Quick Actions widget** — a 6-tile grid for the most-used flows (Restart, Shutdown, Open Terminal, Backup Now, Check Update, Add Storage). Cuts time-to-action from 4 clicks to 1.

---

## 2. Stack & Architecture

### Frameworks

| Layer | Choice | Version | Notes |
|---|---|---|---|
| Reactive core | Vue | 2.7.16 | Last Vue 2 release; security-maintenance only. Migration to Vue 3 is the elephant in the room. |
| UI components | Buefy | 0.9.29 | Bulma-based, Vue-2-only, unmaintained since 2023. No Vue-3 equivalent — likely replace with PrimeVue 4 or DaisyUI on Tailwind. |
| CSS framework | Bulma | 0.9.4 | + TailwindCSS 3.4.15 in parallel (two CSS frameworks live; some component drift). |
| State | Vuex | 3.6.2 | Vue 3 path is Pinia. |
| Routing | Vue Router | 3.6.5 | Hash mode. Will need v4 with Vue 3. |
| i18n | vue-i18n | 8.28.2 | 33 locale JSONs, default `en_us`. |
| HTTP | Axios | 0.28.1 | Centralised in `services/index.js` with response-normalisation interceptor + per-category timeouts. |
| Charts | ApexCharts | 5.11.0 | Used in `Network.vue` for traffic graph + `Cpu.vue` (radial). |
| Animations | GSAP | 3.12.2 | Used sparingly. |
| Code editor | Codemirror 5 | (file-browser viewer) | Vue 3 path: Codemirror 6. |
| Rich text | Tiptap | 2.x | Markdown editor in file browser. |
| Build | Vue CLI 5 | + Webpack 5 | Vue 3 path: Vite. Bundle build takes ~75s. |

### Bundle shape

- Production output: `apps/ui/build/sysroot/var/lib/6dainas-os/www/` (353 files, ~40 MB unminified)
- Code splitting: enabled (`splitChunks: { chunks: 'all' }`)
- Content-hashed filenames (`app.<hash>.js`)
- No source maps in production
- Largest single file is `app.<hash>.js` at ~2 MB (Webpack chunk per route — `Apps/AppPanel.vue` alone is 2200 lines)

### State layout (`src/store/state.js:1-55`)

```text
User           : access_token, refresh_token, user{...}
System         : searchEngine, searchEngineSwitch, recommendSwitch, rssSwitch
UI             : sidebarOpen, isMobile, siteLoading, needInitialization, hardwareInfo{}
Files          : operateObject, currentPath, isViewGird
Wallpaper      : wallpaperObject{path, from: 'Built-in'|'Upload'|'Files'}
Network        : networkStorage[]  (Samba/NFS)
Shortcuts      : shortcutData[]
Public params  : device_id, access_id, casaos_lang, notImportList
```

Mutations file has 9 documented TODOs; `getters.js` is effectively empty (no computed store properties).

---

## 3. Page Inventory

| Page | Route | Purpose | Notes |
|---|---|---|---|
| `Home.vue` (398 lines) | `/` | Main dashboard | Contains widgets + app grid + search bar + clock |
| `Login.vue` | `/login` | Username/password auth | Avatar path was broken (BUG-011); fixed |
| `Welcome.vue` | `/welcome` | Initial setup wizard | First-boot only; gated by `needInitialization` Vuex flag |
| `AppLauncherCheck.vue` | `/launch` | App health-check intermediate page | Reads `route.query.appDetailData` JSON; redirects to app URL when it answers |

**Missing pages users currently can't reach:**
- `/storage` — storage manager is only a modal triggered from the Disks widget; no deep-link
- `/network` — network configuration lives nowhere (Samba mount UI is hidden inside file browser sidebar)
- `/updates` — update flow is a modal; no history view
- `/logs` — only a CLI surface; the existing `components/logsAndTerminal/` is not wired to a route
- `/settings` — see §1 top-3 recommendation
- `/activity` — no audit / event log surface
- `/users` — user management hidden in Welcome flow only

---

## 4. Dashboard Widget Inventory (current = 4)

All widgets live in `apps/ui/src/widgets/`. Each is rendered conditionally based on Vuex `widgetsSettings`.

| # | Widget | File | Displays | Polling | Data Source |
|---|---|---|---|---|---|
| 1 | **Clock** | `widgets/Clock.vue` | Current time + date; toggles 24h / 12h via localStorage | 1s `setInterval` | `Date()` (client) |
| 2 | **CPU** | `widgets/Cpu.vue` | CPU%, RAM% as radial bars; power-state + temperature beneath | 5s | `$api.sys.getCpuInfo()`, `/v1/notify/system_status` |
| 3 | **Network** | `widgets/Network.vue` | Per-NIC up/down speed; ApexCharts area chart | 5s | `/sys/network` |
| 4 | **Disks** | `widgets/Disks.vue` | Total / USB storage usage; health badge; emits `casaUI:openStorageManager` on click | 30s | `$api.sys.getDiskList()` |
| – | **Settings (meta)** | `components/widgets/Settings.vue` | Toggle other widgets on/off | — | Vuex local prop |

**Visible in Installer-Bug-15 screenshot:** Clock (04:02), CPU (0%), RAM (13%), Storage (2.58 GB / 7 GB), Network (ens5 graph, 0 B in / 0 B out).

---

## 5. Settings Inventory

Settings live in a Buefy dropdown anchored to the TopBar gear icon (`components/TopBar.vue`).

| Option | Type | File:line | Backed by |
|---|---|---|---|
| Show search bar | Toggle | `TopBar.vue:106-115` (`barData.search_switch`) | Vuex `searchEngineSwitch` |
| Search engine | Dropdown (DuckDuckGo, Google, Bing, StartPage, Brave) | `TopBar.vue:96-104` | Vuex `searchEngine` |
| Language | Dropdown (33 locales) | `TopBar.vue:85-94` | localStorage + vue-i18n |
| WebUI Port | Modal (number input 80–65535) | `components/settings/PortPanel.vue` | `/v1/gateway/port` PUT |
| Wallpaper | Modal (built-in grid + upload + from-files) | `components/wallpaper/WallpaperModal.vue` | Vuex `wallpaperObject` |
| Show news feed from 6DAiNAS-OS blog | Toggle | `TopBar.vue` | Vuex `rssSwitch` |
| Show recommended apps | Toggle | `TopBar.vue` | Vuex `recommendSwitch` |
| Automount USB drive | Toggle | `TopBar.vue` | `$api.sys.toggleUsbAutoMount()` |
| Update | Modal w/ progress poller | `components/settings/UpdateModal.vue` | `/v1/sys/update` + polls `/var/log/6dainas-os/upgrade.log` |
| Restart | Confirmation modal → `$api.sys.power('restart')` | `TopBar.vue` | `/v1/sys/restart` |
| Shutdown | Confirmation modal → `$api.sys.power('off')` | `TopBar.vue` | `/v1/sys/shutdown` |

**Conspicuously missing settings** (users have to use CLI or skip entirely):
- Timezone / NTP server
- System hostname (set via OS, not UI)
- Network: static IP, DNS, hostname, port-forward rules
- SSH enable/disable
- Firewall (UFW / iptables)
- Cloud telemetry opt-out (currently always-on; no UI control)
- Notification preferences
- Email / SMTP for alerts
- Sleep / wake-on-LAN
- HTTPS / TLS certificate management
- Backup destination + schedule
- App auto-update policy
- User management (add/remove/role; today only first user via Welcome)
- API key / token management
- Two-factor authentication

---

## 6. App Management UX (15 components, ~7000 lines)

| Component | LoC | Purpose |
|---|---|---|
| `AppPanel.vue` | 2200 | Full app detail + install + config + compose editor + terminal. Largest single component. |
| `AppCard.vue` | 1056 | One app icon card with install / start / stop / uninstall / settings |
| `ComposeConfig.vue` | 1009 | Docker compose YAML editor with port / network / volume management |
| `AppSection.vue` | 601 | Installed-apps grid + "Add" button |
| `AppDetailInfo.vue` | 374 | Read-only metadata card |
| `AppStoreSourceManagement.vue` | 282 | Manage app-store source URLs |
| `AppsInstallationLocation.vue` | 96 | Mount-point selector for app data |
| `AppTerminalPanel.vue` | 78 | Terminal output during install |

**Pain points observed:**
- AppPanel is a god-component (2200 lines, single file). Hard to maintain; slow code-split unit. Should be split into AppDetail / AppInstall / AppConfig / AppCompose / AppTerminal.
- App search inside the App Store is keyword-only; no category filter (categories exist in `category-list.json` from the 232-app catalog) and no `app type` filter (media / dev / productivity / network).
- No installed-apps state at a glance: a container can be running, stopped, restarting, or in error — currently you only see "installed" vs "not installed". Container state lives in `/v2/app_management/container/{id}` but isn't surfaced on the card.
- No bulk operations: stop-all, update-all, prune-all.
- App auto-update has no UI (it's a backend concern). Users live with stale versions.
- No "recently used" pinning — the App row is alphabetical only.

---

## 7. File Browser UX (50+ components)

`components/filebrowser/` is the most feature-rich area of the UI. It has:

- Two view modes: grid + list (`components/ListView.vue`, `GirdView.vue`)
- 7 in-browser viewers: code, PDF, markdown, Excel, image, doc, video (HLS+ArtPlayer)
- Drag-drop upload (`uploader/uploader.vue`)
- Right-click context menus (file + folder + share)
- Sharing surface (public drop pages, share-list view)
- Network storage mount (Samba / NFS via `modals/NewNetworkStorage.vue`)
- WebRTC peer-to-peer file drop (`drop/Network.js`)

**Strengths:** more capable than most NAS UIs (Synology DSM does most of this with native apps; here it's all browser-native).

**Gaps:**
- No global search across the file tree
- No tagging / metadata
- No file-version history
- No EXIF/metadata panel for photos
- Trash / undo for delete is absent; delete is immediate
- No background queue UI for long copies (the copy happens, but the only feedback is a Buefy snackbar)
- Audio playback isn't a first-class viewer (audio files open in a generic player)
- File browser doesn't honour the "Mobile" Vuex state — touch-drag-drop and long-press context menu don't exist
- WebRTC drop discovery has been a source of console errors (per Inventory §9)

---

## 8. UX Strengths (what's working well)

1. **Single-page architecture, no full reloads** — feels snappy once loaded
2. **Widget grid is drag-to-sort** — small but delightful detail
3. **Time-based contextual hints** — dashboard greeting (the "Powered by 6DAiNAS-OS" footer, RSS scroller, and date display)
4. **Three-level redundancy in API normalisation** — Axios interceptor (`service.js`), per-component `$safeArray`/`$safeObject` (`runtime.js`), and a Vue global `errorHandler` (`main.js` global error boundary plugin) — robust to backend nulls
5. **Custom widget framework** — easy to add a new one alongside Clock/Cpu/Network/Disks
6. **Drag-drop is everywhere** — files, app card sorting, widget order
7. **Wallpaper system** — built-in gallery + upload + pick-from-files; this is the kind of personalisation that drives stickiness
8. **i18n coverage** — 33 locales is enterprise-grade for a hobbyist-origin NAS OS
9. **Codemirror + Tiptap + Vue Office** — power-user file editing without leaving the browser
10. **App Compose editor** — exposing the YAML config is rare and welcome for advanced users

---

## 9. UX Issues & Gaps (severity-ranked)

### Severity: High

| # | Issue | Where | Impact | Fix sketch |
|---|---|---|---|---|
| H-1 | Settings is a dropdown that doesn't scroll on mobile; modal stack on top of dropdown becomes confusing | TopBar.vue settings menu | Discoverability of features is poor; ~9 toggles + 3 modals all crammed into one panel | Move Settings to a dedicated `/settings` page with sectioned nav |
| H-2 | App cards show no container state (running / stopped / error) | `components/Apps/AppCard.vue` | Users don't know an app crashed until they try to open it | Add a status dot (green / amber / red / grey) bound to `/v2/app_management/container/{id}/status` |
| H-3 | Browser console floods with red errors on production install | DevTools network tab, Installer-Bug-15 | First impression of the product looks broken even when it's not | Triage every error → fix root causes (some are BUG-011-class missed-path issues); silence intentional probes |
| H-4 | No update-history surface | UpdateModal lives once, then disappears | If an update partially succeeded users can't see what happened | New "Updates" page: history table + current version + check-for-updates + changelog |
| H-5 | Telemetry opt-out has no UI control | `events/index.js` always sends if device_id loaded | GDPR / user-trust concern | Settings → Privacy section → toggle |
| H-6 | Vue 2 is past EOL (2023-12-31) | Entire UI | Security patches end with Vue.js LTS; npm advisories already accumulating for Buefy + Bulma | Plan Vue 3 + Pinia migration as a 12-month milestone |

### Severity: Medium

| # | Issue | Fix |
|---|---|---|
| M-1 | No mobile-first responsive design for the dashboard widgets | Add breakpoint stacks for `<768px` |
| M-2 | Modals don't have `role="dialog"` or focus trap | Standardise via a `BaseModal` wrapper that sets ARIA + focus on mount + restores focus on close |
| M-3 | No global file-tree search | Add a `Cmd+P` quick-open palette (file + app + setting search) |
| M-4 | App Store has no category filter UI even though categories exist in data | Add a sidebar with category facets |
| M-5 | The "Drag icons to sort" hint is small and disappears after a few seconds; users miss the rearrangement gesture | Persist a "Customize layout" mode toggle in widget settings |
| M-6 | Network widget defaults to first NIC; no way to set a default | Persist last-selected NIC to localStorage |
| M-7 | No empty-state design for fresh installs (Apps grid, Files grid, Storage list) | Add illustrated empty states with a "Get started" CTA |
| M-8 | Two CSS frameworks (Bulma + Tailwind) coexist; some components are styled twice | Pick one, migrate over a quarter |
| M-9 | AppPanel.vue is 2200 lines | Split into 4–5 sub-components |
| M-10 | No keyboard shortcuts | Add `?` to open shortcut help; arrow-keys nav for app grid |

### Severity: Low

| # | Issue | Fix |
|---|---|---|
| L-1 | "Powered by 6DAiNAS-OS" footer is fixed-position bottom-left, overlaps content on small screens | Hide on `<480px` |
| L-2 | RSS feed in the BrandBar scroller is decorative; nobody reads it | Optional; default off |
| L-3 | Storage widget shows "Used 0 GB / 7 GB" briefly during install — confusing | Add a loading skeleton |
| L-4 | No system audio / volume control (some users want NAS as a media server) | Optional widget |
| L-5 | Browser tab title is static `6DAiNAS-OS` — no contextual updates | Use vue-meta or similar |

---

## 10. Accessibility, Performance, Mobile

### Accessibility

- **73 ARIA hits** across the codebase, mostly from Buefy components (dropdowns get `aria-role="list"`, items get `aria-role="menu-item"`)
- **Missing**: skip-to-content link, `<main>`/`<nav>` landmarks, focus traps in modals, `role="dialog"` on modal mount, `aria-live` regions for toast notifications, keyboard nav for the app grid
- **Color contrast** is uniformly white-on-dark — good for dark-mode users; no light/high-contrast alternative
- **No screen-reader testing** in this codebase's history
- **Recommendation**: WCAG 2.1 AA pass as a one-week dedicated effort

### Performance

- **Initial bundle**: ~2 MB `app.<hash>.js` + per-route chunks (file browser is largest secondary chunk)
- **First Contentful Paint (cold)**: estimated 800ms–2s depending on CPU (NAS hardware ranges from Intel N100 to ARM Cortex)
- **Memory baseline**: Vue 2.7 + Vuex 3 + 33 locale dicts loaded eagerly ≈ 60 MB JS heap; the per-locale lazy-load is a quick win (vue-i18n supports it)
- **Re-render cost**: widgets poll on 5–30s intervals; safe-merge logic exists (`MERGE_HARDWARE_INFO`) but still triggers a re-render across the dashboard subtree
- **Recommendation**: lazy-load locales, defer ApexCharts to widget mount (currently eagerly bundled), code-split AppPanel.vue

### Mobile / Responsive

- Single `@media (max-width: 480px)` block in `BrandBar.vue` is essentially all the responsive design we have
- `state.isMobile` exists in Vuex but is referenced in only 3 places
- Touch gestures absent (long-press, swipe, pinch)
- The dashboard does not stack widgets vertically below ~768px; they get clipped
- **Recommendation**: mobile-first rebuild of the dashboard grid as a dedicated track

---

## 11. Internationalization

- **33 locales** in `apps/ui/src/assets/lang/` — strong coverage
- Default `en_us`; localStorage persists user choice
- **All locale files loaded eagerly** at boot → ~150 KB redundant JSON on first paint when only one locale is used
- **RTL support** (Arabic `ar_SA`, Hebrew if added) — Bulma + Buefy do NOT auto-flip; layout breaks
- **String coverage** — spot-checking `ja_JP.json` vs `en_US.json` shows ~92% key parity; some new features (Tipset toggle, Update modal) are English-only
- **Recommendations**:
  1. Lazy-load locale on language change
  2. Add a translation-coverage CI check (alerts when EN adds a key)
  3. Add RTL pass + `dir="rtl"` switching

---

## 12. Telemetry & Privacy

- Cloud telemetry sender lives at `apps/ui/src/events/index.js` (lines 13–36)
- Endpoint: `https://os-blog.6dainas.cloud/api/telemetry/events`
- Currently **always-on** when device_id is loaded (post-BUG-011 fix). No UI toggle.
- Payload includes: `device_id`, `access_id`, `language`, batched events with `{name, value, timestamp}`
- Local message-bus also receives every event (`/v2/message_bus/event/casaos-ui/{eventName}`)
- **Recommendations**:
  1. Add an opt-out toggle in Settings (Privacy section)
  2. Document what's sent on a public Privacy page (`/privacy` static route)
  3. Stop hardcoding `'xxx'` and `'dsdad'` as defaults in `state.js` — use `null` and let the guard be explicit
  4. Move the cloud TELEMETRY_URL behind an env-substituted build constant so self-hosters can point it at their own collector

---

## 13. Feature Improvement Recommendations (by area)

### 13.1 Dashboard

| # | Improvement | Effort | Impact |
|---|---|---|---|
| D-1 | Replace the floating settings dropdown with a dedicated `/settings` page | M | H |
| D-2 | Add a "Customize layout" toggle (instead of the auto-hiding hint) | S | M |
| D-3 | Add empty states for fresh installs (Apps + Files + Storage) | S | M |
| D-4 | Add a `Cmd+K` global command palette (open app, jump to setting, find file) | M | H |
| D-5 | Replace the search-bar's static engine list with a user-configurable list + DDG/Google as defaults | S | L |
| D-6 | Sticky header on scroll on small displays (today TopBar scrolls away) | XS | M |
| D-7 | Add an Activity indicator for backend work in progress (uploads, app installs, updates) | M | H |

### 13.2 Widgets

| # | Improvement | Effort | Impact |
|---|---|---|---|
| W-1 | Persist user widget order + visibility per user (today: Vuex only, lost on cookie wipe) | S | M |
| W-2 | Add per-widget settings (e.g., Network widget: which NIC; CPU widget: which core; Clock: 12h/24h) | M | M |
| W-3 | Add widget "size" (small / medium / large) so a power-user can make CPU bigger | M | M |
| W-4 | Add a `loading` skeleton state to every widget while first-data is pending | S | M |
| W-5 | Add an `error` state with a "retry" button (instead of widgets just showing 0) | S | M |
| W-6 | Build a widget catalog inside the Customize panel (drag from a sidebar onto the grid) | L | H |

### 13.3 App Store + App Management

| # | Improvement | Effort | Impact |
|---|---|---|---|
| A-1 | Container status dot on every app card (green/amber/red/grey) | S | H |
| A-2 | Category filter sidebar in App Store | S | H |
| A-3 | "Recently used" pinning + reorder | S | M |
| A-4 | Bulk operations bar: stop-all, update-all, restart-all | M | M |
| A-5 | App auto-update policy (per-app or global) in Settings | M | M |
| A-6 | Split AppPanel.vue into 4–5 sub-components | M | M |
| A-7 | App "favourites" pinned to dashboard quick-launch | S | M |
| A-8 | App health-check history (uptime % over 7d/30d) | M | M |
| A-9 | App data backup quick-action (per-app) | M | H |

### 13.4 File Browser

| # | Improvement | Effort | Impact |
|---|---|---|---|
| F-1 | Global file-tree search (`Cmd+/`) | M | H |
| F-2 | Trash / undo for delete | M | H |
| F-3 | Background upload queue UI with progress bar | M | H |
| F-4 | EXIF panel for images, ID3 for audio | M | M |
| F-5 | Tagging + tag-filter | L | M |
| F-6 | Audio viewer with playlist | M | M |
| F-7 | Mobile touch gestures (long-press menu, swipe to delete) | L | H |
| F-8 | Bulk-select via shift-click + Cmd+A | S | H |

### 13.5 Settings

| # | Improvement | Effort | Impact |
|---|---|---|---|
| S-1 | New `/settings` page with sections: System, Network, Storage, Apps, Security, Backup, Privacy, Advanced | M | H |
| S-2 | Timezone + NTP server | S | M |
| S-3 | Hostname (live) | S | M |
| S-4 | Static IP, DNS, gateway | M | M |
| S-5 | SSH enable + key management | M | M |
| S-6 | Firewall on/off + rules | L | M |
| S-7 | Telemetry opt-out | XS | H |
| S-8 | SMTP for notifications | M | M |
| S-9 | HTTPS / TLS cert manager (Let's Encrypt via DNS-01) | L | H |
| S-10 | Backup schedule + destination | M | H |
| S-11 | User management (add/remove, role: admin/user/readonly) | M | H |
| S-12 | API tokens (issue, list, revoke) | M | M |
| S-13 | 2FA (TOTP) | M | H |

### 13.6 Cross-cutting

| # | Improvement | Effort | Impact |
|---|---|---|---|
| X-1 | WCAG 2.1 AA pass | M | H |
| X-2 | Mobile-first dashboard rebuild | L | H |
| X-3 | Vue 3 + Pinia + Vite migration | XL | H |
| X-4 | Replace Buefy with PrimeVue 4 or DaisyUI | L | M |
| X-5 | Standardise on Tailwind (drop Bulma) | M | M |
| X-6 | Lazy-load locale JSONs | S | M |
| X-7 | Surface client-side errors via `window.__6dainas_debug.lastError` to a hidden /diagnostics route for support | S | M |
| X-8 | Dark/light theme switch (currently dark-only) | M | H |

---

## 14. New Widget Catalog (proposed)

Each widget below comes with: rationale, data source, mockup, polling cadence, and estimated effort.

### Widget #1 — Docker / Containers

> **Why:** the platform IS a container host but the dashboard has no container surface.

| Aspect | Detail |
|---|---|
| Displays | Total containers · running · stopped · unhealthy; click → containers list |
| Data | `/v2/app_management/container/list` (already exists), poll 10s |
| Mockup | ```╭─ Containers ───────╮│ 12  running   ●●●●●● ││  3  stopped         │ │  1  unhealthy   ⚠   │╰────────────────────╯``` |
| Effort | S (2–3 days) |
| Dependencies | none — endpoint already exists |

### Widget #2 — Quick Actions

> **Why:** highest-value flows (Restart, Shutdown, Backup Now, Check Update, Open Terminal, Add Storage) are 3–4 clicks deep today.

| Aspect | Detail |
|---|---|
| Displays | 6 tiles in a 3×2 grid; each tile is an icon + label + 1-click action |
| Data | none — pure action dispatchers |
| Mockup | ```╭─ Quick Actions ──────────╮│ ⟳ Restart   ⏻ Shutdown    │ │ ⬇ Backup    ⬆ Check Upd.  │ │ ⌨ Terminal  ⊕ Add Storage │╰──────────────────────────╯``` |
| Effort | S (1 day) |
| Dependencies | wire to existing `$api.sys.power(*)`, `$api.sys.update()`, etc. |

### Widget #3 — Backups

| Aspect | Detail |
|---|---|
| Displays | Last backup time + status + size; next scheduled backup countdown |
| Data | needs new endpoint `/v2/backup/status` + scheduler |
| Mockup | ```╭─ Backups ─────────────╮│ Last: 2026-05-17 03:00 │ │ Size: 42.1 GB     ✓    │ │ Next: in 23h          │╰───────────────────────╯``` |
| Effort | M (1 week — needs backend scheduler) |

### Widget #4 — Updates Available

| Aspect | Detail |
|---|---|
| Displays | Current version + "Update available" badge with new version + changelog link |
| Data | poll once per hour: `GET https://install.6dainas.cloud/api/latest` |
| Mockup | ```╭─ Updates ────────────────╮│ v0.6.0-beta.3 (current)   │ │ v0.7.0 available   [View] │╰──────────────────────────╯``` |
| Effort | S |

### Widget #5 — Power & Thermals

| Aspect | Detail |
|---|---|
| Displays | CPU temperature line chart (60s window); fan RPM if available; PSU watts (if PSU exposes telemetry) |
| Data | `/sys/class/thermal/thermal_zone*/temp`, `/sys/class/hwmon/*/fan*_input` — already polled by core-api |
| Mockup | ```╭─ Thermals ───────────╮│ CPU: 48°C    ███████░│ │ Fan: 1430 RPM        │ │ PSU: 28 W            │╰──────────────────────╯``` |
| Effort | M |

### Widget #6 — Network Devices (LAN scanner)

| Aspect | Detail |
|---|---|
| Displays | Online devices on the LAN: hostname / IP / vendor (MAC OUI) / status |
| Data | needs new backend probe (arp -a + reverse DNS); cache for 5min |
| Mockup | ```╭─ LAN Devices ─────────────╮│ • laptop-pmp     192.1.10  │ │ • iPhone         192.1.11  │ │ • brother-printer 192.1.12 │ │ + 4 more                   │╰───────────────────────────╯``` |
| Effort | M |

### Widget #7 — Activity / Audit Log

| Aspect | Detail |
|---|---|
| Displays | Last N system events (user login, app install, file delete, update applied) |
| Data | reuses message-bus already running — subscribe via WS and keep a ring buffer in Vuex |
| Mockup | ```╭─ Activity ───────────────╮│ 14:32 user pmp logged in   │ │ 14:30 app Immich installed │ │ 14:21 backup completed     │ │ 14:18 storage added /dev/sdb│╰────────────────────────────╯``` |
| Effort | S (event source exists) |

### Widget #8 — RAID / Storage Pool Health

| Aspect | Detail |
|---|---|
| Displays | Per-pool: RAID level, total / free, status (clean / degraded / rebuilding), each disk's health |
| Data | mdadm `/proc/mdstat` + `smartctl -H` (core-api already runs smartd, but mdstat isn't surfaced) |
| Mockup | ```╭─ Pool DATA (RAID5) ──╮│ 14.6 TB / 16 TB free   │ │ Status: Clean       ✓ │ │ Disks: sda✓ sdb✓ sdc✓ │╰───────────────────────╯``` |
| Effort | M |

### Widget #9 — Containers Resource Top

| Aspect | Detail |
|---|---|
| Displays | Top-5 containers by CPU% + top-5 by memory; mini bars |
| Data | `docker stats --no-stream` parser — exists in core-api for CPU widget per-container breakdown |
| Mockup | ```╭─ Top Apps ─────────────╮│ #1 Immich      28% CPU │ │ #2 Plex        14% CPU │ │ #3 AdGuard      3% CPU │ │ #4 Syncthing    1% CPU │╰─────────────────────────╯``` |
| Effort | S |

### Widget #10 — System Logs Tail

| Aspect | Detail |
|---|---|
| Displays | journalctl-style tail of last N lines from selected unit (gateway / core-api / docker) |
| Data | new endpoint `/v2/system/journal/tail?unit=X&n=N` |
| Mockup | ```╭─ Logs · gateway ─────╮│ 14:34 200 GET /v1/sys │ │ 14:34 200 GET /v1/disk│ │ 14:33 200 POST /v1/.. │ │ [open full log]       │╰───────────────────────╯``` |
| Effort | M |

### Widget #11 — AI Assistant (placeholder for future v0.7+)

| Aspect | Detail |
|---|---|
| Displays | Single text input + a few suggested prompts: "show storage status", "what's broken", "how do I install Nextcloud" |
| Data | `/v2/ai/chat` — gated behind opt-in (sends prompts off-device unless local LLM configured) |
| Mockup | ```╭─ Ask 6DAiNAS ─────────╮│ 🪄 Try: "show storage" │ │ ┌──────────────────┐ │ │ │ Type a question…  │ │ │ └──────────────────┘ │╰───────────────────────╯``` |
| Effort | L (depends on AI backend strategy) |

### Widget #12 — Calendar / Tasks

| Aspect | Detail |
|---|---|
| Displays | Pulls from local app (Radicale / Baikal) — show today's events; integrate with scheduled NAS tasks (backup at 3am, etc.) |
| Data | optional integration — only renders if a CalDAV server is installed |
| Mockup | ```╭─ Today ───────────────╮│ 03:00 Backup (auto)    │ │ 09:00 Stand-up (work)  │ │ 13:00 Lunch            │╰────────────────────────╯``` |
| Effort | M |

### Widget proposals — summary table

| # | Widget | Effort | Impact | Backend new endpoint? |
|---|---|---|---|---|
| 1 | Docker / Containers | S | H | No |
| 2 | Quick Actions | S | H | No |
| 3 | Backups | M | H | Yes |
| 4 | Updates Available | S | M | optional CDN |
| 5 | Power & Thermals | M | M | No |
| 6 | Network Devices (LAN scan) | M | M | Yes |
| 7 | Activity / Audit Log | S | H | No (message-bus) |
| 8 | RAID / Pool Health | M | M | partial |
| 9 | Containers Resource Top | S | M | No |
| 10 | System Logs Tail | M | M | Yes |
| 11 | AI Assistant | L | future | Yes |
| 12 | Calendar / Tasks | M | L | Yes |

---

## 15. Quick Wins (≤ 2 days each, ship immediately)

| # | Quick win | Where | Why |
|---|---|---|---|
| Q-1 | Add a "Customize" button on the dashboard → toggles widget edit mode | `Home.vue` + `widgets/Settings.vue` | Discoverability of drag-to-sort |
| Q-2 | Add empty states for Apps + Files + Storage on fresh install | 3 components | First-impression polish |
| Q-3 | Add loading skeletons for the 4 widgets | each widget file | Hides the "0 GB / 0 GB" flash |
| Q-4 | Add `role="dialog"` + `aria-labelledby` on all Buefy modals | `BaseModal.vue` wrapper | A11y baseline win |
| Q-5 | Add a telemetry opt-out toggle in Settings → Privacy | `events/index.js` reads new Vuex flag | Trust |
| Q-6 | Lazy-load i18n locale on language change | `plugins/i18n.js` | -150 KB initial bundle |
| Q-7 | Add a Quick Actions widget | new `widgets/QuickActions.vue` | High-impact widget #2 |
| Q-8 | Add Container status dot on every AppCard | `AppCard.vue` | High-impact issue H-2 |
| Q-9 | Mobile breakpoint stack for the dashboard widgets | `Home.vue` SCSS | Phones become usable |
| Q-10 | Move the floating "Powered by 6DAiNAS-OS" footer above `<480px` | `BrandBar.vue` | Stops overlapping content on mobile |

---

## 16. Implementation Roadmap (P0 → P3, ~6 month plan)

### P0 — Stability & Trust (next 2 weeks)

- Q-1 through Q-10 (quick wins)
- H-3 console-error triage
- H-5 telemetry opt-out
- A-1 container status dot on app cards
- new widget #2 (Quick Actions) + #7 (Activity)

### P1 — Settings + Customisation (weeks 3–6)

- S-1 dedicated `/settings` page with sectioned nav
- S-2/S-3 timezone + hostname
- S-7 telemetry opt-out (formalised)
- W-2 per-widget settings (Network NIC default, CPU core, Clock format)
- W-3 per-widget sizing
- W-4 / W-5 loading + error states
- new widgets: #1 Docker, #4 Updates Available, #9 Containers Top

### P2 — File Browser + App Polish (weeks 7–10)

- F-1 global file-tree search (Cmd+/)
- F-2 trash + undo
- F-3 background upload queue UI
- A-2 app store category filter
- A-3 recently-used pinning
- A-6 split AppPanel.vue
- X-7 /diagnostics support page

### P3 — Mobile + Vue 3 prep (weeks 11–18)

- X-2 mobile-first dashboard rebuild
- F-7 mobile touch gestures
- X-1 WCAG 2.1 AA pass
- X-6 lazy-load locales
- new widgets: #3 Backups, #6 LAN Devices, #5 Thermals, #10 Logs Tail

### P4 — Vue 3 migration (weeks 19–26) — separate planning doc

- X-3 Vue 3 + Pinia + Vite
- X-4 swap Buefy → PrimeVue 4 (or DaisyUI)
- X-5 drop Bulma
- X-8 light theme + automatic theme switch

---

## 17. Risk Register

| Risk | Likelihood | Impact | Mitigation |
|---|---|---|---|
| Vue 2 dependency leaks (Buefy, Codemirror 5) get unfixed CVEs | High | Medium | Track via Dependabot; budget the Vue 3 migration |
| AppPanel.vue rewrite breaks app-install flow | Medium | High | Behind feature flag; keep old AppPanel.vue path under `?legacy=1` for one release |
| Mobile rebuild regresses desktop layout | Medium | Medium | CSS-only changes; visual regression tests via Playwright |
| New `/settings` page changes localStorage schema | Medium | Low | Migration shim that reads old keys, writes new |
| Telemetry opt-out reduces signal volume from existing devices | Low | Low | Acceptable trade for trust; communicate via release notes |
| WCAG 2.1 AA pass uncovers larger gaps than expected | Medium | Medium | Budget 2 weeks instead of 1; some items become P3 |
| `widgets/` codegen breaks during Vue 3 migration | High | Medium | Migrate widgets one-by-one with adapter layer |

---

## 18. Appendix A — File:line reference table

The complete catalogue of components touched / referenced in this report.

### Pages
- `apps/ui/src/views/Home.vue` (398 lines)
- `apps/ui/src/views/Login.vue` (avatar path fixed in BUG-011)
- `apps/ui/src/views/Welcome.vue`
- `apps/ui/src/views/AppLauncherCheck.vue`

### Widgets (current)
- `apps/ui/src/widgets/Clock.vue`
- `apps/ui/src/widgets/Cpu.vue`
- `apps/ui/src/widgets/Network.vue`
- `apps/ui/src/widgets/Disks.vue`
- `apps/ui/src/components/widgets/Settings.vue`
- `apps/ui/src/components/widgets/RadialBar.vue`

### Settings
- `apps/ui/src/components/TopBar.vue` — main settings dropdown
- `apps/ui/src/components/settings/PortPanel.vue` — WebUI Port
- `apps/ui/src/components/settings/UpdateModal.vue` — Update flow (now polls `/var/log/6dainas-os/upgrade.log` after BUG-011)
- `apps/ui/src/components/settings/UpdateCompleteModal.vue`
- `apps/ui/src/components/wallpaper/WallpaperModal.vue`

### Apps
- `apps/ui/src/components/Apps/AppPanel.vue` (2200 lines — split target)
- `apps/ui/src/components/Apps/AppCard.vue` (1056 lines — add status dot)
- `apps/ui/src/components/Apps/AppSection.vue` (601 lines)
- `apps/ui/src/components/Apps/ComposeConfig.vue` (1009 lines)
- `apps/ui/src/components/Apps/AppStoreSourceManagement.vue` (282 lines)

### File Browser (selected)
- `apps/ui/src/components/filebrowser/FilePanel.vue` (30.5 KB)
- `apps/ui/src/components/filebrowser/sidebar/SideBar.vue`
- `apps/ui/src/components/filebrowser/viewers/{CodeEditor,PdfViewer,MarkdownEditor,ExcelViewer,ImageViewer,DocViewer,VideoPlayer}.vue`
- `apps/ui/src/components/filebrowser/uploader/uploader.vue`
- `apps/ui/src/components/filebrowser/drop/{DropPage,Network}.{vue,js}`

### State + plugins
- `apps/ui/src/store/{state,mutations,actions,getters}.js`
- `apps/ui/src/plugins/i18n.js`
- `apps/ui/src/plugins/runtimeGuard.js`
- `apps/ui/src/utils/safeArray.js`
- `apps/ui/src/runtime/apiClient.js`
- `apps/ui/src/service/service.js` — Axios interceptors
- `apps/ui/src/events/index.js` (telemetry sender — BUG-011 region)
- `apps/ui/src/events/message_bus.js` (event-name registry)

### Localization
- `apps/ui/src/assets/lang/` (33 locale JSONs)

---

## 19. Appendix B — Recommended folder reorganisation (Vue 3 migration target)

```
apps/ui/src/
├── pages/                          # was views/
│   ├── Home/
│   │   ├── index.vue
│   │   └── widgets/                # dashboard widgets co-located
│   ├── Settings/
│   │   ├── index.vue
│   │   ├── System.vue
│   │   ├── Network.vue
│   │   ├── Storage.vue
│   │   ├── Apps.vue
│   │   ├── Security.vue
│   │   ├── Backup.vue
│   │   ├── Privacy.vue
│   │   └── Advanced.vue
│   ├── Apps/
│   │   ├── Store.vue
│   │   ├── Installed.vue
│   │   └── Detail.vue
│   ├── Files/
│   ├── Logs/
│   ├── Updates/
│   └── Activity/
├── widgets/                        # widget registry — drag-onto-dashboard catalog
│   ├── Clock/
│   ├── Cpu/
│   ├── Disks/
│   ├── Network/
│   ├── Containers/                 # NEW
│   ├── QuickActions/               # NEW
│   ├── Activity/                   # NEW
│   ├── Updates/                    # NEW
│   ├── Backups/                    # NEW
│   ├── Thermals/                   # NEW
│   ├── LanDevices/                 # NEW
│   └── ContainersTop/              # NEW
├── components/                     # reusable UI atoms
│   ├── base/                       # BaseModal, BaseButton, BaseInput …
│   ├── apps/
│   ├── filebrowser/
│   └── …
├── stores/                         # Pinia
├── composables/                    # was mixins/ — converted to composables
├── plugins/
├── i18n/
└── main.ts
```

---

## 20. Open Questions for Product

1. Is **light theme** a strategic priority or stay dark-only?
2. **Vue 3 migration** — green-field new app (parallel) vs. in-place codemod? Trade-off: parallel is safer but doubles maintenance for 6 months.
3. **Telemetry default**: should it remain opt-out (current) or shift to opt-in?
4. **Mobile**: native apps (Capacitor wrapper of the SPA) or PWA-only?
5. **AI features (widget #11)**: local LLM (privacy-friendly, slower, large download) or hosted (faster, sends prompts off-device)?
6. **App Store**: keep the CasaOS-derived 232-app catalog as the baseline, or curate a 6DAiNAS-OS-first list?
7. **Vue 2 lifetime**: drop-dead date for the v0.6.x line so resources move to Vue 3?

---

## Document maintenance

- **Owner**: UI/UX track lead
- **Review cadence**: monthly
- **Linked tickets**: TBD (file individual P0/P1 quick wins as separate issues)
- **Cross-references**: [Refactor-Planning.md](../Refactor-Planning.md) · [Phase Tracker](../Log-Files/PHASE_TRACKER.md) · [Master Log](../Log-Files/MASTER_LOG.md)
