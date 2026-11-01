## Summary
P1 backend API security fixes from the November 2026 audit. There is one commit per issue, plus a follow-up for #16, and each issue has a completion or progress report with before/after evidence.

| Issue | Status | Commit | Change |
|---|---|---|---|
| #19 | ✅ done | 237f5c5 | Cross-origin requests refused (403); CSP, X-Frame-Options, nosniff and Referrer-Policy on every response; wildcard CORS removed from all 10 routers |
| #23 | ✅ done | 07aa561 | `/v1/other/search` removed; `/v1/sys/proxy` only fetches https from os-blog.6dainas.cloud and refuses private, loopback and link-local addresses after DNS |
| #22 | ✅ done | b0a3a14 | SMB host and share names validated and confined; commas in passwords escaped; passwords no longer logged; no `RemoveAll` on remount |
| #21 | 🟡 partial | 5ecc0c6 | OAuth callback bound to a one-time state; output escaped; hard-coded Dropbox credentials removed |
| #16 | ✅ done | e1c320a, 00ec5a7 | Every file API confined to `/DATA`, `/mnt` and `/media` with symlinks resolved; copy and archive don't follow links out; 64 MiB body limit |
| #17 | 🟡 partial | 6bcc36e | User id taken from the token; only profile fields can change; deleting users needs admin and never removes the last admin; `DELETE /v1/users` removed |
| #18 | ✅ done | 405faac | Refresh tokens refused on every API; logout, password change and deletion revoke tokens; no credentials in URLs or logs |

## ⚠️ Merging will close two partly fixed issues
The commits for #21 and #17 say `Fixes #N`, so GitHub will close both. They'll be reopened with `status:in-review`.
- **#21:** codes still pass through IceWhale's OAuth relay and apps.
- **#17:** core-api, app-management, storage-service and the message bus still trust any valid token. That's fine while only the admin account can exist.

## Behaviour changes
- **#18 session cookie:**
  - The UI no longer puts tokens in URLs. Downloads, previews, the avatar and websockets use a new HttpOnly, SameSite=Strict cookie, `nas_session`. It works only on an explicit list of GET and websocket routes.
  - `?token=` is no longer accepted anywhere, so the UI and backend must ship together, as they do in one release.
  - A UI that was already signed in gets its cookie on next load through `POST /v1/users/current/session`.
  - Revoked tokens are recorded in `/var/lib/6dainas-os/auth/token-revocations.json`. The sandboxed units from #24 leave that folder writable.
- **#16 file roots:** the file manager's "root" (`/`) now shows only the way to the data folders. Other folders can be added with `SIXDAINAS_FILE_ROOTS`.
- **#19 framing:** framing is allowed only from the same origin, because the UI downloads through a hidden iframe.
- **#19 CSP:** the policy keeps `'unsafe-eval'` and inline styles, which the UI needs.
- **#19 proxies:** reverse proxies that rewrite the Host header, and dev servers, need the new `gateway.ini` setting `AllowedOrigins`.

## Verified
Verified on a trial merge of this branch into `main` (`bc21a74`):
- **Go:** every module builds; `go vet` and gofmt are clean, apart from the known `notify.go` warning (#54).
- **Go tests:** the release workflow's test loop passes for all 8 modules, **run as a non-root user** the way GitHub runners run it.
  - That run found `TestResolveWithinConfinesPaths` failing on non-root runners.
  - Fixed in 00ec5a7: a path that can't be read and is outside every data folder is now reported as outside. The request was already refused before.
- **UI:**
  - frozen pnpm install;
  - the `pnpm audit --audit-level high` gate passes;
  - lint: 0 errors;
  - vitest: 72/72;
  - production build and `check-bundle-env` OK.

## To check on a device
- Sign in, then:
  - downloads, video and PDF previews, and the avatar;
  - terminal and SSH;
  - live updates over websockets and socket.io;
  - log out on one tab, then confirm the other tab is signed out.
- The file manager works in `/DATA`, `/mnt` and `/media`, and refuses `/etc`.
- Mount a real SMB share.
- Connect Google Drive, OneDrive and Dropbox.
- Access the device behind an HTTPS reverse proxy.

🤖 Generated with [Claude Code](https://claude.com/claude-code)

https://claude.ai/code/session_013a8usPZvrZ6MD6Xc6hdxgb
