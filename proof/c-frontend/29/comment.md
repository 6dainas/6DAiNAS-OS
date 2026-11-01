## ✅ Fixed — completion report

| | |
|---|---|
| **Status** | Completed (fix committed and pushed) |
| **Reported at** | 2026-11-01 21:03:20 UTC · 2026-11-02 02:33:20 IST |
| **Commit** | [`91eadcc`](https://github.com/6dainas/6DAiNAS-OS/commit/91eadcc6a81f13c04a22f980a7d8066b77a42f66) (committed 2026-11-01T20:16:33+00:00) |
| **Branch** | [`fix/p1-frontend`](https://github.com/6dainas/6DAiNAS-OS/tree/fix/p1-frontend). Ships to users once merged into `main` and released. |

### What was wrong
`apps/ui/.env.production` set `NODE_ENV=prod`. Vue CLI 5 switches on webpack's production mode and `devtool(false)` only when `NODE_ENV === "production"`, so `pnpm run build` produced a development bundle:
- every module was wrapped in `eval()` with eval source maps;
- file paths served as module ids;
- the Home chunk was 3.5 MB and unminified;
- Vue compiled `devtools: "prod" !== 'production'`, so devtools stayed on and the Vuex store holding session tokens could be inspected.

`vue.config.js` checked for `"prod"`, which hid the mistake. A second problem: `.env` files never override a variable that's already set, so a shell that exports `NODE_ENV` also produced a development build.

### What changed
- `apps/ui/.env.production`: `NODE_ENV=production`, with a comment explaining why the exact value matters.
- `apps/ui/vue.config.js`: `isProd` now checks `"production"`. The dev server (`--mode dev`, `isDev` in `src/main.js`) behaves as before.
- `apps/ui/vue.config.js`: a production build stops with a clear error if the shell exports a different `NODE_ENV`.

### Proof
- Total dist: **40.5 MB → 23.6 MB**. All JavaScript: 31.0 MB → 13.0 MB. Home chunk: 3.50 MB → 0.67 MB.
- Development markers went to zero: eval wrappers (41 files before), path-based module ids (22), the Vue development-mode notice, and the devtools banner. The bundle now contains `devtools:!1`.
- `vue-cli-service inspect` shows `mode: 'production'`, `devtool: false`, Terser and CssMinimizer.
- The guard rejects a mismatched `NODE_ENV`: exit 1, nothing written.
- In headless Chrome the built app routes to `#/login` with no console errors, and `Vue.config.devtools === false`.
- vitest 34/34; lint 0 errors (7 known warnings); build and bundle check pass.

### Still to verify on a device
- Click through Home, the app store, settings, the file browser (editors, media and office viewers) and the terminal/logs cards, looking for production-only errors.
- Look for visual differences now that CSS is extracted into files. The build warns about CSS order for ImportPanel, AppSideBar, TerminalCard, LogsCard and `xterm.css`.
- Confirm the Vue devtools extension no longer detects the app, and compare load time on low-power hardware.

### Raw output
<details><summary>Before (on <code>main</code>)</summary>

```
# Production build of origin/main (91e4e1a): 'pnpm run build' in apps/ui, NODE_ENV unset (as in CI)
> pnpm validate:favicons && node message_bus.build.js && vue-cli-service build --dest ./build/sysroot/var/lib/6dainas-os/www/ --mode production && node scripts/check-bundle-env.mjs ./build/sysroot/var/lib/6dainas-os/www/
-  Building for production...
 DONE  Build complete. The build/sysroot/var/lib/6dainas-os/www directory is ready to be deployed.
check-bundle-env: OK (43 files scanned, 107 environment values checked)
build exit=0 duration=73s

== dist total (du -sh):
40M
== dist total bytes (du -sb):
40516305
== JS bytes (all .js):
30956234
== number of .js files:
42
== number of .gz files:
0
== 5 largest .js files:
3756959 ./vendors-node_modules_pnpm_kangc_v-md-editor_1_7_12_vue-template-compiler_2_7_16_vue_2_7_16_no-3b24ae.7206ab68.js
3501913 ./src_views_Home_vue.b8ba2470.js
3441171 ./vendors-node_modules_pnpm_icewhale_casaos-appmanagement-openapi_0_4_17-alpha1_node_modules_ic-1f29df.de5907b3.js
3424951 ./vendors-node_modules_pnpm_codemirror_5_65_21_node_modules_codemirror_addon_comment_comment_js-000bfb.66f8fd1c.js
2603847 ./vendors-node_modules_pnpm_artplayer_4_6_2_node_modules_artplayer_dist_artplayer_js-node_modul-c8f5d8.5742f03b.js
== Home chunk(s):
3501913 ./src_views_Home_vue.b8ba2470.js
== dev markers:
  files with webpack eval/devtool 'sourceURL=webpack://': 41
  files with path-based module ids './src/': 22
  files with 'You are running Vue in development mode': 1
  files with 'Download the Vue Devtools extension': 1
  files with '/*! ./src/' webpack dev comments: 24
  files with literal "development" NODE_ENV checks left in: 0
  files with 'process.env.NODE_ENV' replaced by "prod": 1
== app.js / index.html head:
-rw-r--r-- 1 root root 1474 Nov  1 20:07 index.html
custom.js

# Vue devtools flag as compiled into the shipped bundle (devtools stays ON because NODE_ENV is "prod"):
devtools: \"prod\" !== 'production'
# First 300 bytes of app.*.js (not minified, file paths used as module ids):
(function(){var __webpack_modules__={"../../node_modules/.pnpm/babel-loader@8.4.1_@babel+core@7.29.0_webpack@5.106.2/node_modules/babel-loader/lib/index.js??clonedRuleSet-40.use[0]!../../node_modules/.pnpm/vue-loader@15.11.1_@vue+compiler-sfc@3.5.34_css-loader@6.11.0_webpack@5.106.2__ejs@3.1.10_lod_
# eval() source-map wrappers (sourceURL=webpack://) in app.*.js:
372
```
</details>

<details><summary>After (this fix)</summary>

```
# Production build after the fix: 'pnpm run build' in apps/ui, NODE_ENV unset (as in CI)
> pnpm validate:favicons && node message_bus.build.js && vue-cli-service build --dest ./build/sysroot/var/lib/6dainas-os/www/ --mode production && node scripts/check-bundle-env.mjs ./build/sysroot/var/lib/6dainas-os/www/
-  Building for production...
 WARNING  Compiled with 8 warnings8:12:51 PM
 DONE  Build complete. The build/sysroot/var/lib/6dainas-os/www directory is ready to be deployed.
check-bundle-env: OK (42 files scanned, 107 environment values checked)
build exit=0 duration=130s

== dist total (du -sh):
24M
== dist total bytes (du -sb):
23569978
== JS bytes (all .js):
12998701
== number of .js files:
41
== number of .gz files:
0
== 5 largest .js files:
2050215 ./895.32aea648.js
1665399 ./76.5e275347.js
1339396 ./274.4f861301.js
1102479 ./462.4ead8438.js
1082436 ./375.15d031a4.js
== Home chunk(s):
== dev markers:
  files with webpack eval/devtool 'sourceURL=webpack://': 0
  files with path-based module ids './src/': 0
  files with 'You are running Vue in development mode': 0
  files with 'Download the Vue Devtools extension': 0
  files with '/*! ./src/' webpack dev comments: 0
  files with literal "development" NODE_ENV checks left in: 0
  files with 'process.env.NODE_ENV' replaced by "prod": 0
== app.js / index.html head:
-rw-r--r-- 1 root root 1378 Nov  1 20:12 index.html
custom.js

# Home view chunk (the chunk that defines name:"HomePage"):
  669720 bytes  ./846.d334026e.js
# Vue config compiled into the bundle (devtools now false):
  productionTip:!1,devtools:!1
# First 160 bytes of app.*.js (minified):
(function(){var e={44933:function(e,a,t){"use strict";const o=t(39687),i={};o.keys().forEach(e=>{i[e.replace(/(\.\/|\.json$)/g,"").toLowerCase()]=o(e)}),a.A=i},

# Webpack config Vue CLI resolves (vue-cli-service inspect, NODE_ENV unset):
inspect --mode production exit=0
5:  mode: 'production',
7:  devtool: false,
1225:      new TerserPlugin(
1262:      new CssMinimizerPlugin(
1285:          NODE_ENV: '"production"',
inspect --mode dev exit=0
5:  mode: 'development',
1257:      new TerserPlugin(
1302:          NODE_ENV: '"dev"',
1359:    new BundleAnalyzerPlugin()

# Guard: a NODE_ENV exported in the shell (here: development) can no longer turn a production build into a dev build
$ NODE_ENV=development vue-cli-service build --mode production
 ERROR  Error: A production build needs NODE_ENV=production, but the environment sets NODE_ENV to another value. Unset NODE_ENV (or set it to production) and build again.
… (81 more lines)
```
</details>

### 📸 Evidence: before → after

**Before — vulnerable (`main` @ `0bce40d`)**

![Issue #29 before the fix](https://github.com/6dainas/6DAiNAS-OS/blob/bd5edec3516fa3abaa4133ad141e044811dd25fa/issue-29/before.png?raw=true)

**After — fixed (`fix/audit-p0`)**

![Issue #29 after the fix](https://github.com/6dainas/6DAiNAS-OS/blob/bd5edec3516fa3abaa4133ad141e044811dd25fa/issue-29/after.png?raw=true)

<details><summary>Animated before → after (GIF)</summary>

![Issue #29 before and after](https://github.com/6dainas/6DAiNAS-OS/blob/bd5edec3516fa3abaa4133ad141e044811dd25fa/issue-29/before-after.gif?raw=true)

</details>

<sub>Images are stored on the [`audit/evidence`](https://github.com/6dainas/6DAiNAS-OS/tree/bd5edec3516fa3abaa4133ad141e044811dd25fa/issue-29) branch (commit `bd5edec`) and show real command output recorded while fixing this issue.</sub>

<sub>Engineering was done by a Claude subagent working on the P1 batch; the coordinating session reviewed the commit and test output before posting this report.</sub>
