### What was wrong
Buefy 0.9 renders the `message` of toasts, snackbars, notifications and dialogs, and a modal's string `content`, with `v-html`. More than 100 call sites pass server error text, app names and app-store titles into those messages, often through template literals or `$t` parameters, and vue-i18n didn't escape parameters. In the production bundle, an `<img onerror>` payload ran through all 6 sinks tested: toast, snackbar, notification, dialog, an i18n parameter, and a template literal.

### What changed
- `apps/ui/src/plugins/safe-messages.js` (new) wraps, once and in place:
  - `$buefy` toast, snackbar and notification `.open`;
  - dialog `alert`, `confirm` and `prompt`;
  - `modal.open`.

  These are the same objects Buefy exports, so direct imports are covered too.
  - Every string message is now escaped.
  - Markup the app writes itself opts in with `trustedHtml()`, which DOMPurify sanitizes against a small allowlist (b, br, p, div, span, ul, li, h4–h6…; only the `class` attribute).
  - VNode messages pass through unchanged.
- `apps/ui/src/main.js`: `Vue.use(SafeMessages)` after Buefy.
- `apps/ui/src/plugins/i18n-options.js` (new) and `i18n.js`: `escapeParameterHtml: true`. The options are shared with the tests.
- The three places that use markup on purpose now use `trustedHtml()`:
  - `FilePanel.vue`: delete confirm;
  - `AppPanel.vue`: AutoFill alert;
  - `AppCard.vue`: uninstall confirm. Its checkbox markup moved out of the translated parameters.
- `apps/ui/src/plugins/safe-messages.spec.js` (new): 35 tests using real Buefy components in jsdom.

### Proof
- **In the production bundle in Chrome:** before, 6 of 6 payloads ran and 3 `<img>` elements were injected. After, none ran, nothing was injected, and the payload shows as plain text.
- **Ordinary text** (apostrophes, quotes, `&`, `<nil>`) still displays correctly in toasts and dialogs.
- **Against the old behaviour,** 13 of the new tests fail.
- **Full results:** 69 of 69 UI tests pass, lint shows 0 errors, and the build passes.

### Known side effect
`escapeParameterHtml` escapes `$t` parameters everywhere, including in places rendered as plain text. A parameter containing `' " < >` (for example an app titled `Bob's App` in "Installing {title}", or a disk name) can show as an entity such as `&apos;` there. None of the 162 bundled catalog titles contain these characters, but user-chosen names can.

### Still to verify on a device
- **App titles:** install an app whose title contains `<img src=x onerror=alert(1)>`. The install and update toasts and the progress notice should show it as text.
- **Uninstall dialog:** line breaks show, and the "delete userdata" checkbox is present and honoured.
- **Dialogs:** the file delete confirm shows "delete" in bold, and the AutoFill alert renders its heading and list.
- **Plain-text spots:** check how names containing `'` or `"` display there.
