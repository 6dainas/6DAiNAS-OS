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
