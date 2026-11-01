## 🟡 Partly fixed — progress report

| | |
|---|---|
| **Status** | **Partial**: the parts that can be verified here are done; see what remains below. The issue stays open. |
| **Reported at** | 2026-11-01 21:03:25 UTC · 2026-11-02 02:33:25 IST |
| **Commit** | [`df58094`](https://github.com/6dainas/6DAiNAS-OS/commit/df580942b9886d5eb99bf7aa0772355b52b8497a) (committed 2026-11-01T20:56:58+00:00) |
| **Branch** | [`fix/p1-frontend`](https://github.com/6dainas/6DAiNAS-OS/tree/fix/p1-frontend). Ships to users once merged into `main` and released. |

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

### Raw output
<details><summary>Before (on <code>main</code>)</summary>

```
# npx pnpm@9 audit --prod  on origin/main 91e4e1a (pnpm 9.15.9, registry audit endpoint reachable)
# counts:
{"info":0,"low":26,"moderate":114,"high":93,"critical":2}

# critical and high advisories per package (installed versions, patched ranges, main paths):

dompurify  {"high":3,"critical":1}  installed: 2.3.5, 3.4.2, 2.5.9  patched: >=2.5.4 | >=2.4.2 | >=2.5.0 | >=3.4.17
  via: apps/ui > @kangc/v-md-editor@1.7.12 > mermaid@8.14.0   ;  apps/ui > dompurify@3.4.2  ;  apps/ui > vue-dompurify-html@2.6.0 > dompurify@2.5.9

swiper  {"critical":1}  installed: 5.4.5  patched: >=6.5.1
  via: apps/ui > vue-awesome-swiper@4.1.1 > swiper@5.4.5

axios  {"high":18}  installed: 0.28.1, 1.16.0  patched: >=0.30.0 | >=0.30.2 | >=0.31.1 | >=0.30.3 | >=0.32.0 | >=1.18.0 | >=1.20.0 | >=0.34.0
  via: apps/ui > axios@0.28.1  ;  apps/ui > @icewhale/casaos-appmanagement-openapi@0.4.17-alpha1 > axios@1.16.0  ;  apps/ui > @icewhale/casaos-openapi@0.4.17-alpha1-a6ff39e > axios@1.16.0  ;  apps/ui > rss-to-json@2.1.1 > axios@1.16.0

brace-expansion  {"high":15}  installed: 2.1.0, 1.1.14, 5.0.6  patched: >=2.1.2 | >=1.1.16 | >=5.0.7 | >=1.1.17 | >=2.1.3 | >=5.0.8 | >=5.0.9 | >=2.1.4 | >=1.1.18 | >=1.1.20 | >=2.1.6 | >=5.0.11 | >=1.1.19 | >=2.1.5 | >=5.0.10
  via: apps/ui > ejs@3.1.10 > jake@10.9.4   ;  apps/ui > @kangc/v-md-editor@1.7.12 > @vuepress/markdown@1.9.10   ;  apps/ui > @kangc/v-md-editor@1.7.12 > @vuepress/shared-utils@1.9.10   ;  apps/ui > jshint@2.13.6 > cli@1.0.1 

fast-uri  {"high":7}  installed: 3.1.2  patched: >=3.1.4 | >=3.1.5 | >=3.1.6 | >=3.1.3 | >=3.1.7
  via: apps/ui > composerize@1.7.5 > composeverter@1.7.5 

js-yaml  {"high":6}  installed: 4.1.1, 3.14.2  patched: >=4.3.0 | >=3.15.0 | >=3.15.1 | >=4.3.1 | >=3.15.2 | >=4.3.2
  via: apps/ui > js-yaml@4.1.1  ;  apps/ui > @kangc/v-md-editor@1.7.12 > @vuepress/markdown@1.9.10   ;  apps/ui > @kangc/v-md-editor@1.7.12 > @vuepress/shared-utils@1.9.10 

nanoid  {"high":5}  installed: 4.0.2, 3.3.12  patched: >=5.1.16 | >=3.3.16 | >=3.3.18 | >=5.1.6 | >=5.1.11
  via: apps/ui > nanoid@4.0.2  ;  apps/ui > @kangc/v-md-editor@1.7.12 > vue@2.7.16   ;  apps/ui > @tiptap/vue-2@2.27.2 > vue@2.7.16   ;  apps/ui > @tiptap/vue-2@2.27.2 > vue-ts-types@1.6.2 

toml  {"high":5}  installed: 3.0.0  patched: >=4.2.0 | >=4.1.2 | >=5.0.1
  via: apps/ui > @kangc/v-md-editor@1.7.12 > @vuepress/markdown@1.9.10   ;  apps/ui > @kangc/v-md-editor@1.7.12 > @vuepress/shared-utils@1.9.10 

minimatch  {"high":3}  installed: 3.0.8  patched: >=3.1.3 | >=3.1.4
  via: apps/ui > jshint@2.13.6 > minimatch@3.0.8

follow-redirects  {"high":3}  installed: 1.16.0  patched: >=1.16.1 | >=1.16.2
  via: apps/ui > @icewhale/casaos-appmanagement-openapi@0.4.17-alpha1 > axios@1.16.0   ;  apps/ui > @icewhale/casaos-openapi@0.4.17-alpha1-a6ff39e > axios@1.16.0   ;  apps/ui > axios@0.28.1 > follow-redirects@1.16.0

linkify-it  {"high":2}  installed: 2.2.0, 3.0.3, 5.0.0, 4.0.1  patched: >=5.0.1 | >=5.0.2
  via: apps/ui > @kangc/v-md-editor@1.7.12 > @vuepress/markdown@1.9.10 

ws  {"high":2}  installed: 8.20.0, 7.5.10  patched: >=8.21.0 | >=7.5.11
  via: apps/ui > vue-dompurify-html@2.6.0 > jest-environment-jsdom@28.1.3   ;  apps/ui > socket.io-client@2.5.0 > engine.io-client@3.5.6 

markdown-it  {"high":2}  installed: 8.4.2, 12.3.2, 14.1.1, 13.0.2  patched: >=14.3.2 | >=14.3.3
  via: apps/ui > @kangc/v-md-editor@1.7.12 > @vuepress/markdown@1.9.10   ;  apps/ui > @tiptap/core@2.27.2 > @tiptap/pm@2.27.2   ;  apps/ui > @tiptap/extension-highlight@2.27.2 > @tiptap/core@2.27.2   ;  apps/ui > @tiptap/extension-typography@2.27.2 > @tiptap/core@2.27.2 

braces  {"high":1}  installed: 2.3.2  patched: >=3.0.3
  via: apps/ui > @kangc/v-md-editor@1.7.12 > @vuepress/markdown@1.9.10   ;  apps/ui > @kangc/v-md-editor@1.7.12 > @vuepress/shared-utils@1.9.10 

mermaid  {"high":1}  installed: 8.14.0  patched: >=10.9.3
  via: apps/ui > @kangc/v-md-editor@1.7.12 > mermaid@8.14.0

music-metadata  {"high":1}  installed: 7.14.0  patched: >=11.12.3
  via: apps/ui > music-metadata-browser@2.5.11 > music-metadata@7.14.0

lodash  {"high":1}  installed: 4.17.23  patched: >=4.18.0
  via: apps/ui > jshint@2.13.6 > lodash@4.17.23

form-data  {"high":1}  installed: 4.0.5  patched: >=4.0.6
  via: apps/ui > @icewhale/casaos-appmanagement-openapi@0.4.17-alpha1 > axios@1.16.0   ;  apps/ui > @icewhale/casaos-openapi@0.4.17-alpha1-a6ff39e > axios@1.16.0   ;  apps/ui > axios@0.28.1 > form-data@4.0.5

… (37 more lines)
```
</details>

<details><summary>After (this fix)</summary>

```
# 1. Raw audit after the fix (ignore list removed for this count), npx pnpm@9 audit --prod --json
{"info":0,"low":5,"moderate":33,"high":16,"critical":1}
# before: {"info":0,"low":26,"moderate":114,"high":93,"critical":2}

# remaining critical/high advisories (each listed with its reason in package.json "//"):

swiper  {"critical":1}  installed: 5.4.5  patched: >=6.5.1
  via: apps/ui > vue-awesome-swiper@4.1.1 > swiper@5.4.5

toml  {"high":5}  installed: 3.0.0  patched: >=4.2.0 | >=4.1.2 | >=5.0.1
  via: apps/ui > @kangc/v-md-editor@1.7.12 > @vuepress/markdown@1.9.10   ;  apps/ui > @kangc/v-md-editor@1.7.12 > @vuepress/shared-utils@1.9.10 

linkify-it  {"high":2}  installed: 2.2.0, 3.0.3  patched: >=5.0.1 | >=5.0.2
  via: apps/ui > @kangc/v-md-editor@1.7.12 > @vuepress/markdown@1.9.10 

braces  {"high":1}  installed: 2.3.2  patched: >=3.0.3
  via: apps/ui > @kangc/v-md-editor@1.7.12 > @vuepress/markdown@1.9.10   ;  apps/ui > @kangc/v-md-editor@1.7.12 > @vuepress/shared-utils@1.9.10 

mermaid  {"high":1}  installed: 8.14.0  patched: >=10.9.3
  via: apps/ui > @kangc/v-md-editor@1.7.12 > mermaid@8.14.0

music-metadata  {"high":1}  installed: 7.14.0  patched: >=11.12.3
  via: apps/ui > music-metadata-browser@2.5.11 > music-metadata@7.14.0

d3-color  {"high":1}  installed: 1.4.1  patched: >=3.1.0
  via: apps/ui > @kangc/v-md-editor@1.7.12 > mermaid@8.14.0 

markdown-it  {"high":1}  installed: 8.4.2, 12.3.2  patched: >=14.3.2
  via: apps/ui > @kangc/v-md-editor@1.7.12 > @vuepress/markdown@1.9.10 

decode-uri-component  {"high":1}  installed: 0.2.2  patched: >=0.5.1
  via: apps/ui > @kangc/v-md-editor@1.7.12 > @vuepress/markdown@1.9.10 

# 2. Release gate as CI runs it (documented ignore list in place)
$ pnpm audit --prod --audit-level high
55 vulnerabilities found
Severity: 5 low | 33 moderate | 16 high (13 ignored) | 1 critical (1 ignored)
exit=0

# 3. Negative test: the gate fails when a known advisory is not listed
$ pnpm audit --prod --audit-level high   (GHSA-p3hc-fv2j-rp68 removed from the ignore list)
exit=1
│ critical            │ Prototype Pollution in swiper                          │
│ Package             │ swiper                                                 │
│ Paths               │ apps/ui > vue-awesome-swiper@4.1.1 > swiper@5.4.5      │
Severity: 5 low | 33 moderate | 16 high (13 ignored) | 1 critical
root package.json restored: yes

# 4. Vulnerable packages in the shipped bundle (webpack module report), before -> after
swiper: swiper@5.4.5    ->    swiper: swiper@5.4.5
dompurify: dompurify@2.5.9, dompurify@3.4.2    ->    dompurify: dompurify@3.4.17
axios: axios@0.28.1, axios@1.16.0    ->    axios: axios@0.34.0, axios@1.21.0
socket.io-parser: socket.io-parser@3.3.5    ->    socket.io-parser: socket.io-parser@3.3.6
engine.io-client: engine.io-client@3.5.6    ->    engine.io-client: engine.io-client@3.5.6
js-yaml: js-yaml@4.1.1    ->    js-yaml: js-yaml@4.3.2
nanoid: nanoid@4.0.2    ->    nanoid: nanoid@5.1.16
lodash: lodash@4.17.23, lodash@4.18.1    ->    lodash: lodash@4.18.1
prosemirror-view: prosemirror-view@1.41.8    ->    prosemirror-view: prosemirror-view@1.42.9
prosemirror-model: prosemirror-model@1.25.4    ->    prosemirror-model: prosemirror-model@1.25.12
music-metadata: music-metadata@7.14.0    ->    music-metadata: music-metadata@7.14.0
… (96 more lines)
```
</details>

### 📸 Evidence: before → after

**Before — vulnerable (`main` @ `0bce40d`)**

![Issue #25 before the fix](https://github.com/6dainas/6DAiNAS-OS/blob/bd5edec3516fa3abaa4133ad141e044811dd25fa/issue-25/before.png?raw=true)

**After — fixed (`fix/audit-p0`)**

![Issue #25 after the fix](https://github.com/6dainas/6DAiNAS-OS/blob/bd5edec3516fa3abaa4133ad141e044811dd25fa/issue-25/after.png?raw=true)

<details><summary>Animated before → after (GIF)</summary>

![Issue #25 before and after](https://github.com/6dainas/6DAiNAS-OS/blob/bd5edec3516fa3abaa4133ad141e044811dd25fa/issue-25/before-after.gif?raw=true)

</details>

<sub>Images are stored on the [`audit/evidence`](https://github.com/6dainas/6DAiNAS-OS/tree/bd5edec3516fa3abaa4133ad141e044811dd25fa/issue-25) branch (commit `bd5edec`) and show real command output recorded while fixing this issue.</sub>

<sub>Engineering was done by a Claude subagent working on the P1 batch; the coordinating session reviewed the commit and test output before posting this report.</sub>
