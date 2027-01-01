# Leaving Vue 2: from the classic UI to UI 2.0

Issue [#61](https://github.com/6dainas/6DAiNAS-OS/issues/61).

The classic UI (`apps/ui`) runs on Vue 2.7, Vuex 3, Buefy 0.9 and Vue CLI 5. Vue 2 has had no
security fixes since December 2023. UI 2.0 (`apps/ui-v2.0`, Vue 3) is served next to it at `/ui-v2/`.

## Decision

**UI 2.0 replaces the classic UI. The classic UI is not moved to Vue 3.**

Decided by Poornima Thanaraju on 2027-01-01.

- Moving the classic UI would mean replacing Buefy, Vuex and the build, and then having two Vue 3
  interfaces for the same NAS.
- Until the switch, the classic UI gets security fixes and bug fixes only. New features go to UI 2.0.

## Parity checklist

Compared in the source on 2027-01-01: the pages, dialogs and API calls of both interfaces.

### Already in UI 2.0

Sign-in and first setup, dashboard, app store with sources, app install, settings, logs and removal,
custom apps from a Compose file, files (browse, upload, download, create, rename, copy, move, delete),
folder sharing with its password, storage and merging, system logs and terminal, updates, restart and
shutdown, web port, USB auto-mount, profile and password. Alerts, analytics, network, security and
6D AI exist only in UI 2.0.

### Needed before the switch

- [x] **Languages.** The 31 languages of the classic UI, with the main texts translated; the rest shows in English. How to add more: `apps/ui-v2.0/docs/IMPLEMENTATION_PLAN.md`, "Languages". ([#218](https://github.com/6dainas/6DAiNAS-OS/issues/218))
- [x] **Open files in the browser.** View pictures, video, PDF and Office files (docx, xlsx, pptx), and edit text and Markdown. ([#219](https://github.com/6dainas/6DAiNAS-OS/issues/219))
- [x] **Connect to shared folders on other computers**, open them in Files, and remove them, in Connect and Files. ([#220](https://github.com/6dainas/6DAiNAS-OS/issues/220))
- [x] **Eject a USB drive** on the Storage page. ([#221](https://github.com/6dainas/6DAiNAS-OS/issues/221))
- [ ] **Terminal inside an app's container.** UI 2.0 has only the system terminal. ([#222](https://github.com/6dainas/6DAiNAS-OS/issues/222))
- [ ] **Import a `docker run` command** as a custom app. ([#223](https://github.com/6dainas/6DAiNAS-OS/issues/223))
- [ ] **Old single containers.** UI 2.0 shows them but can't manage them; the classic UI can turn them into Compose apps. ([#224](https://github.com/6dainas/6DAiNAS-OS/issues/224))
- [ ] **Links to other web pages** among the apps. ([#225](https://github.com/6dainas/6DAiNAS-OS/issues/225))

### Useful, but not in the way of the switch

- [ ] Choose the disk where new apps are kept
- [ ] Cloud drives (waits for [#21](https://github.com/6dainas/6DAiNAS-OS/issues/21), and is hidden in the classic UI too)
- [ ] Size and number of files in a folder
- [ ] Your own picture as the background
- [ ] Appearance and dashboard choices saved in the account instead of in one browser
- [ ] Notes on an app that the user can edit
- [ ] Sending files between devices on the same network

### Left out on purpose

The blog news feed, the search engine box, the feedback panel, and the Syncthing and smart home cards.

## Steps

Each step starts when the one before it is done. No dates are set.

1. **Close the gaps** listed under "Needed before the switch".
2. **UI 2.0 by default.** The NAS address opens UI 2.0. The classic UI stays at its own address, with a link in Settings, for at least one stable release.
3. **Remove the classic UI** from the release and the repository, in the stable release after that, if no blocking problem is open.
