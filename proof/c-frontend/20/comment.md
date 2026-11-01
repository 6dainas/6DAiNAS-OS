## ✅ Fixed — completion report

| | |
|---|---|
| **Status** | Completed (fix committed and pushed) |
| **Reported at** | 2026-11-01 21:03:22 UTC · 2026-11-02 02:33:22 IST |
| **Commit** | [`f36f34c`](https://github.com/6dainas/6DAiNAS-OS/commit/f36f34c8e1c408c46a8351f96dc32880a836b50b) (committed 2026-11-01T20:34:22+00:00) |
| **Branch** | [`fix/p1-frontend`](https://github.com/6dainas/6DAiNAS-OS/tree/fix/p1-frontend). Ships to users once merged into `main` and released. |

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

### Raw output
<details><summary>Before (on <code>main</code>)</summary>

```
# XSS probe against the production bundle built from this branch before the #20 fix
# (toast/dialog/i18n code identical to origin/main 91e4e1a). Served statically, loaded in headless
# Chrome, then each Buefy sink is called from the running app with the payload:
#   <img src=x data-k="<sink>" onerror="window.__xss.push(this.dataset.k)">Evil <b><sink></b>
# payloadsExecuted lists every sink whose payload ran JavaScript in the admin session.
{
  "url": "http://127.0.0.1:8737/",
  "results": [
    {
      "step": "location.hash",
      "value": "#/login"
    },
    {
      "step": "xss probe",
      "value": {
        "payloadsExecuted": [
          "toast.open",
          "template literal in toast",
          "i18n param in toast",
          "snackbar.open",
          "notification.open",
          "dialog.alert"
        ],
        "injectedImgElements": 3,
        "toastTexts": [
          "The setting of Evil template literal in toast is complete"
        ],
        "dialogText": [
          "Evil dialog.alert"
        ]
      }
    }
  ],
  "console": [],
  "exceptions": [],
  "dialogs": []
}

# Unit-test view: the new spec run with origin/main behaviour (SafeMessages plugin not installed,
# escapeParameterHtml off). Each Buefy sink turns the payload into a real <img onerror> element:
   × vue-i18n options > parameters are escaped, and stay readable text in a notice 11ms
   × buefy notices with the plugin installed > toast.open renders an attacker-controlled message as text 23ms
   × buefy notices with the plugin installed > toast.open(string) renders an attacker-controlled message as text 5ms
   × buefy notices with the plugin installed > snackbar.open renders an attacker-controlled message as text 7ms
   × buefy notices with the plugin installed > notification.open renders an attacker-controlled message as text 7ms
   × buefy notices with the plugin installed > dialog.alert renders an attacker-controlled message as text 13ms
   × buefy notices with the plugin installed > dialog.alert(string) renders an attacker-controlled message as text 11ms
   × buefy notices with the plugin installed > dialog.confirm renders an attacker-controlled message as text 6ms
   × buefy notices with the plugin installed > dialog.prompt renders an attacker-controlled message as text 6ms
   × buefy notices with the plugin installed > modal.open({content}) renders an attacker-controlled message as text 5ms
   × buefy notices with the plugin installed > modal.open(string) renders an attacker-controlled message as text 3ms
   × buefy notices with the plugin installed > an app title passed through $t renders as text 4ms
   × buefy notices with the plugin installed > wrapping twice is a no-op 3ms
⎯⎯⎯⎯⎯⎯ Failed Tests 13 ⎯⎯⎯⎯⎯⎯⎯
AssertionError: expected '<img src=x onerror="window.__xss=1">E…' not to contain '<img'
AssertionError: expected <img src="x" …(1)></img> to be null
```
</details>

<details><summary>After (this fix)</summary>

```
# 1. Same XSS probe against the production bundle built with the fix (headless Chrome)
{
  "url": "http://127.0.0.1:8491/",
  "results": [
    {
      "step": "location.hash",
      "value": "#/login"
    },
    {
      "step": "xss probe",
      "value": {
        "payloadsExecuted": [],
        "injectedImgElements": 0,
        "toastTexts": [
          "The setting of <img src=x data-k=\"template literal in toast\" onerror=\"window.__xss.push(this.dataset.k)\">Evil <b>template literal in toast</b> is complete"
        ],
        "dialogText": [
          "<img src=x data-k=\"dialog.alert\" onerror=\"window.__xss.push(this.dataset.k)\">Evil <b>dialog.alert</b>"
        ]
      }
    },
    {
      "step": "text fidelity (apostrophe, quotes, &, <...>)",
      "value": [
        "Error: open /DATA/a&b.txt: <nil>",
        "Bob's \"Media\" & <Server> rebulid completed"
      ]
    }
  ],
  "console": [],
  "exceptions": [],
  "dialogs": []
}

# 2. The new unit tests (real Buefy components in jsdom, the app's vue-i18n options)
 ✓ src/plugins/safe-messages.spec.js > escapeHtml > turns markup into text
 ✓ src/plugins/safe-messages.spec.js > escapeHtml > keeps entities, so vue-i18n-escaped parameters are not escaped twice
 ✓ src/plugins/safe-messages.spec.js > escapeHtml > stringifies other values
 ✓ src/plugins/safe-messages.spec.js > sanitizeHtml / trustedHtml > removes script element
 ✓ src/plugins/safe-messages.spec.js > sanitizeHtml / trustedHtml > removes event handler
 ✓ src/plugins/safe-messages.spec.js > sanitizeHtml / trustedHtml > removes img with onerror
 ✓ src/plugins/safe-messages.spec.js > sanitizeHtml / trustedHtml > removes javascript: link
 ✓ src/plugins/safe-messages.spec.js > sanitizeHtml / trustedHtml > removes iframe
 ✓ src/plugins/safe-messages.spec.js > sanitizeHtml / trustedHtml > removes svg
 ✓ src/plugins/safe-messages.spec.js > sanitizeHtml / trustedHtml > removes style attribute
 ✓ src/plugins/safe-messages.spec.js > sanitizeHtml / trustedHtml > removes data attribute
 ✓ src/plugins/safe-messages.spec.js > sanitizeHtml / trustedHtml > removes form controls by default
 ✓ src/plugins/safe-messages.spec.js > sanitizeHtml / trustedHtml > keeps the markup the app uses
 ✓ src/plugins/safe-messages.spec.js > sanitizeHtml / trustedHtml > extra tags and attributes apply to that call only
 ✓ src/plugins/safe-messages.spec.js > sanitizeHtml / trustedHtml > trustedHtml carries sanitised markup
 ✓ src/plugins/safe-messages.spec.js > toSafeMessage > escapes plain strings
 ✓ src/plugins/safe-messages.spec.js > toSafeMessage > uses the sanitised markup of trustedHtml values
 ✓ src/plugins/safe-messages.spec.js > toSafeMessage > passes VNode arrays and empty values through
 ✓ src/plugins/safe-messages.spec.js > toSafeMessage > stringifies and escapes other values
 ✓ src/plugins/safe-messages.spec.js > vue-i18n options > parameters are escaped, and stay readable text in a notice
 ✓ src/plugins/safe-messages.spec.js > buefy notices with the plugin installed > toast.open renders an attacker-controlled message as text
 ✓ src/plugins/safe-messages.spec.js > buefy notices with the plugin installed > toast.open(string) renders an attacker-controlled message as text
 ✓ src/plugins/safe-messages.spec.js > buefy notices with the plugin installed > snackbar.open renders an attacker-controlled message as text
 ✓ src/plugins/safe-messages.spec.js > buefy notices with the plugin installed > notification.open renders an attacker-controlled message as text
 ✓ src/plugins/safe-messages.spec.js > buefy notices with the plugin installed > dialog.alert renders an attacker-controlled message as text
… (67 more lines)
```
</details>

### 📸 Evidence: before → after

**Before — vulnerable (`main` @ `0bce40d`)**

![Issue #20 before the fix](https://github.com/6dainas/6DAiNAS-OS/blob/bd5edec3516fa3abaa4133ad141e044811dd25fa/issue-20/before.png?raw=true)

**After — fixed (`fix/audit-p0`)**

![Issue #20 after the fix](https://github.com/6dainas/6DAiNAS-OS/blob/bd5edec3516fa3abaa4133ad141e044811dd25fa/issue-20/after.png?raw=true)

<details><summary>Animated before → after (GIF)</summary>

![Issue #20 before and after](https://github.com/6dainas/6DAiNAS-OS/blob/bd5edec3516fa3abaa4133ad141e044811dd25fa/issue-20/before-after.gif?raw=true)

</details>

<sub>Images are stored on the [`audit/evidence`](https://github.com/6dainas/6DAiNAS-OS/tree/bd5edec3516fa3abaa4133ad141e044811dd25fa/issue-20) branch (commit `bd5edec`) and show real command output recorded while fixing this issue.</sub>

<sub>Engineering was done by a Claude subagent working on the P1 batch; the coordinating session reviewed the commit and test output before posting this report.</sub>
