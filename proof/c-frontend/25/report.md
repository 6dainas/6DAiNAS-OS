### What was wrong
`pnpm audit --prod` reported **2 critical, 93 high, 114 moderate and 26 low** advisories, including:
- swiper 5.4.5;
- dompurify 2.3.5 and 2.5.9;
- axios 0.28.1 and 1.16.0;
- socket.io-parser 3.3.5;
- prosemirror-view, lodash, js-yaml, nanoid, follow-redirects, form-data and fast-uri.

The two `@icewhale/*-openapi` packages were pinned to `latest`. There was no place to set dependency overrides, and CI never ran an audit.

### What changed
- `apps/ui/package.json`:
  - same-major upgrades: axios 0.34, dompurify 3.4.17, js-yaml 4.3.2, lodash 4.18.1, qs 6.16.1;
  - nanoid 5 and markdown-it 14: major upgrades that needed no code changes;
  - the two openapi packages pinned to their current versions.
- `package.json` (new, at the workspace root): `pnpm.overrides`, which hold each transitive package within the major its dependents expect:
  - axios 1.x, socket.io-parser 3.3.6, dompurify 3.4.17;
  - a single copy of prosemirror-view/-model;
  - qs, follow-redirects, form-data, fast-uri, brace-expansion, minimatch, nanoid 3, js-yaml 3, postcss, source-map-js, ws, linkify-it;
  - prosemirror-markdown's markdown-it.

  It also holds `pnpm.auditConfig.ignoreGhsas`, with a reason for each accepted advisory. pnpm 9 ignores overrides placed in `pnpm-workspace.yaml`, so they have to live here.
- `pnpm-lock.yaml`: regenerated with pnpm 9.15.9, the version CI uses.
- `.github/workflows/release.yml`: the release check now runs `pnpm audit --prod --audit-level high`.
- `apps/ui/src/plugins/dompurify-html.spec.js` (new): checks that `v-dompurify-html` still sanitizes under dompurify 3.

### Proof
- **Audit:** 2 / 93 / 114 / 26 → **1 / 16 / 33 / 5**. The audit check passes, and it fails if any accepted advisory is removed from the list.
- **Versions in the bundle:**
  - dompurify: 2.5.9 + 3.4.2 → 3.4.17;
  - axios: 0.28.1 + 1.16.0 → 0.34.0 + 1.21.0;
  - socket.io-parser: 3.3.5 → 3.3.6;
  - lodash: 4.18.1 only;
  - prosemirror-view: 1.42.9.
- **Behaviour checks:**
  - axios 0.28.1 and 0.34.0 send identical requests, including the 401 refresh-and-retry path.
  - The Chrome login flow matches the pre-upgrade build.
- **Full CI run on a clean copy:** frozen install, audit check, 72/72 tests, lint 0 errors, build OK.

### Why this is partial
- **One critical remains:** swiper 5.4.5, GHSA-p3hc-fv2j-rp68.
  - It isn't reachable: only static options reach the vulnerable code.
  - Fixing it means moving to Swiper 6, which the vue-awesome-swiper 4 wrapper can't use, so three components would need reworking.
- **Two reachable advisories are on the audit ignore list as "accepted for now". They need your sign-off.** Both can freeze the browser tab; neither allows code execution.
  - markdown-it 12 (GHSA-r7fv-28h4-cvq7) is embedded in v-md-editor's prebuilt theme. A crafted app-store description can make the browser tab use a lot of CPU.
  - music-metadata 7 (GHSA-v6c2-xwv6-8xf7): opening a crafted audio file in the file browser can hang the tab.
- **The other remaining advisories** are in packages that never reach the bundle: mermaid, d3-color, toml, braces, decode-uri-component, linkify-it, and markdown-it 8.
- **Deferred upgrades:**
  - swiper 6;
  - a v-md-editor replacement (it's on its last Vue 2 release);
  - music-metadata 11;
  - @tiptap 3, socket.io-client 4 (the server needs checking too);
  - Vue 2 itself, which has no fixed version.

### Owner decision needed
- **Ignore list:** accept or reject the two reachable advisories on it. Rejecting means releases fail at the audit step until those libraries are replaced.
- **Audit check at release time:** keep or relax it. It needs internet access, and a newly published high advisory will block releases until someone triages it.

### Still to verify on a device
- Log in, then check token refresh after the session expires (axios).
- Live updates over the message bus (socket.io-parser).
- The app-store screenshot swiper.
- The tiptap markdown editor.
- New IDs in ComposeConfig (nanoid).
- `v-dompurify-html` output in update notes and logs.
