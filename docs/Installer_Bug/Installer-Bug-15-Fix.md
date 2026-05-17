# Installer-Bug-15 — diagnosis + fix

> **Bug:** v0.6.0-beta.2 install on EC2 completes successfully (all 6
> services running, UI renders, apps install) but admin dashboard at
> `admin.6dainas.cloud` shows **0 online / 11 offline** for ALL devices.
> No cloud telemetry is being received from any v0.6.0+ install.
>
> **Root cause:** UI hardcoded a legacy filesystem path
> `/var/lib/casaos/baseinfo.conf` (the file containing the device's
> unique `i` field = MD5 of MAC). Backend after BUG-009 writes
> `baseinfo.conf` to `/var/lib/6dainas-os/baseinfo.conf` instead. UI
> read returns 404 → `SET_DEVICE_ID` never committed → Vuex `device_id`
> stays at the default `'xxx'` → `events/index.js:51` guard
> `if (!device_id || device_id === 'xxx') return;` skips every cloud
> telemetry POST → admin shows the device offline.
>
> **Fix shipped:** v0.6.0-beta.3 — 5 hardcoded `/var/lib/casaos` +
> `/var/log/casaos` paths under `apps/ui/src/` flipped to their
> `6dainas-os` equivalents. UI rebuilt; install validation harness
> still passes 42/42; new release published.

## Root cause chain

| Step | Where | What happens |
|---|---|---|
| 1 | `services/core-api/route/init.go:74` | Backend writes `baseinfo.conf` to `config.AppInfo.DBPath + "/baseinfo.conf"` → `/var/lib/6dainas-os/baseinfo.conf` (since v0.6.0-beta.1's BUG-009 fix set DBPath via `platform.DataDir()`) |
| 2 | `apps/ui/src/components/BrandBar.vue:57` | UI reads from hardcoded **`/var/lib/casaos/baseinfo.conf`** — file doesn't exist on fresh v0.6.0+ installs |
| 3 | `apps/ui/src/components/BrandBar.vue:57-83` | `getContent(...).then(...).then(SET_DEVICE_ID, params.i)` throws → caught by `try/catch` → `this.rss = []` (cosmetic) — **`SET_DEVICE_ID` never called** |
| 4 | `apps/ui/src/store/state.js:50` | Vuex `device_id` stays at the default `'xxx'` |
| 5 | `apps/ui/src/events/index.js:51` | Cloud-telemetry sender guards `if (!properties.device_id || properties.device_id === 'xxx') return;` → POST to `https://os-blog.6dainas.cloud/api/telemetry/events` **never fires** |
| 6 | admin.6dainas.cloud | Backend receives 0 events from any v0.6.0+ device → all marked offline |

## The 5 hardcoded paths fixed

| File | Was | Now |
|---|---|---|
| `apps/ui/src/components/BrandBar.vue:57` | `/var/lib/casaos/baseinfo.conf` | `/var/lib/6dainas-os/baseinfo.conf` |
| `apps/ui/src/views/Login.vue:6` | `/var/lib/casaos/1/avatar.png` | `/var/lib/6dainas-os/1/avatar.png` |
| `apps/ui/src/components/settings/UpdateCompleteModal.vue:84` | `/var/log/casaos/upgrade.log` | `/var/log/6dainas-os/upgrade.log` |
| `apps/ui/src/components/settings/UpdateModal.vue:77` | `/var/log/casaos/upgrade.log` | `/var/log/6dainas-os/upgrade.log` |
| `apps/ui/src/components/share/ShareModal.vue:88` | `/var/log/casaos/upgrade.log` | `/var/log/6dainas-os/upgrade.log` |

## What's NOT touched (deliberately out of scope)

| Reference | Why kept |
|---|---|
| `casaos-ui` source-ID string in `events/message_bus.js` (used in 50+ event names like `casaos-ui:topbar:dashboardsetting_setting`) | Renaming would break analytic continuity at admin.6dainas.cloud — backend keys events by `casaos-ui:*` prefix to map them to existing device timelines |
| `state.casaos_lang` Vuex field + `properties.casaos_lang` in event payload | Internal field name, not user-visible; renaming would break the contract between Vuex store and the telemetry payload schema |
| 120 other `casaos` substring hits (all in the above two categories) | Same reasoning |

## Source-trace verification of the 3 downstream features

### A) Telemetry device_id flow ✅
1. Backend writes `/var/lib/6dainas-os/baseinfo.conf` containing `mb.Hash = MD5(mac_address)` (`services/core-api/route/init.go:74`)
2. UI reads `/var/lib/6dainas-os/baseinfo.conf` (`BrandBar.vue:57`) — **paths now match**
3. `SET_DEVICE_ID(params.i)` fires (`BrandBar.vue:60`) — populates Vuex
4. `events/index.js:51` guard now passes (device_id no longer `'xxx'`)
5. Cloud telemetry POSTs to `https://os-blog.6dainas.cloud/api/telemetry/events` (line 13) — admin.6dainas.cloud receives events

### B) Login avatar render ✅
1. Backend serves user avatar via `/v1/users/image?path=…` (`services/user-service/route/v1.go:36`)
2. `UserDataPath` in user-service config = `platform.DataDir()` = `/var/lib/6dainas-os` (since BUG-009)
3. Avatar file lands at `/var/lib/6dainas-os/<userId>/avatar.png`
4. `Login.vue:6` (after patch) requests `/v1/users/image?path=/var/lib/6dainas-os/1/avatar.png` — **paths now match**
5. Falls back to bundled `default-avatar.svg` via b-image src-fallback if file absent (pre-existing behavior)

### C) Update log render ✅ (UI side; full chain has a pre-existing separate gap)
1. core-api creates placeholder at `config.AppInfo.LogPath + "/upgrade.log"` = `/var/log/6dainas-os/upgrade.log` (`services/core-api/service/system.go:381`)
2. UI polls `/var/log/6dainas-os/upgrade.log` (UpdateModal, UpdateCompleteModal, ShareModal — all 3 patched) — **paths now match the core-api writer**
3. **Pre-existing gap**: `installer/update.sh` actually writes its log to `/tmp/6dainas-os-upgrade-<timestamp>.log` (line 106) — different from where core-api creates the placeholder and where UI polls. The UI poll will only show content from the legacy `installer/upgrade.sh` writer (which still writes to `/var/log/casaos/upgrade.log`). Out of scope for this UI cleanup; separate bug.

## Install validation harness

42/42 assertions PASS on the rebuilt UI + assembled v0.6.0 release tree. Migration hook correctly skips (no legacy `/etc/casaos` on fresh container); all files land at `/etc/6dainas-os` + `/var/lib/6dainas-os` + `/var/log/6dainas-os` + `/var/run/6dainas-os` + `/usr/share/6dainas-os`; binaries at `/usr/bin/6dainas-*`; UI assets at `/var/lib/6dainas-os/www/` (353 files).

## Telemetry validation

No hermetic test exists for the admin.6dainas.cloud round-trip — the cloud endpoint is external infrastructure. Verification covered by source-trace (above) + real-host re-test on EC2 after this patch ships.

Expected behaviour after v0.6.0-beta.3 install on EC2:
- DevTools network tab: `GET /v1/file?path=/var/lib/6dainas-os/baseinfo.conf` returns 200 JSON
- Vuex devtools: `device_id` populated with the MD5 hash (not `'xxx'`)
- After any UI interaction tracked by `messageBus(...)`, a `POST https://os-blog.6dainas.cloud/api/telemetry/events` should appear in the network tab
- admin.6dainas.cloud dashboard should show the EC2 device transition from "offline" → "online" within ~10 seconds of the first event

## Re-test on EC2

```bash
sudo /usr/bin/6dainas-uninstall
curl -fsSL https://install.6dainas.cloud/ | bash
# install.sh resolves SIXDAINAS_VERSION=v0.6.0-beta.3, pulls new tarballs.
# Open the UI in a browser, interact with anything (toggle a setting, open
# an app); within 10s the device should appear "online" on admin.6dainas.cloud.
```
