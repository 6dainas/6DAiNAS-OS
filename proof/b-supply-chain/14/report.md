### What was wrong
- `downloadHelper.Download` used go-getter v1.7.0 in `ClientModeAny`, which accepted every getter: git, hg, s3, `file://` and plain `http://`. It ran every 10 minutes with no size limits.
  - On origin/main, `Download("file://<dir>")` copied a local directory into the store directory.
  - A 0.5 MB zip served over plain http was inflated to 512 MB.
  - go-getter v1.7.0 also had 4 reachable govulncheck findings.
- The default stores were IceWhale's CDN and the community "big-bear" master branch. `update.sh` deleted all store lines and wrote `https://github.com/IceWhaleTech/_appstore/archive/refs/heads/main.zip` on every update.
- The project's own 162-app catalog (`data/app-store-catalog`) was never packaged into a release.
- `UpdateCatalog` set `http.DefaultClient.Timeout` for the whole process.
- `CategoryMap` dereferenced a nil default store when no store was available.
- `99-setup-appstore.sh` moved the current store aside even when the release shipped none, leaving no default store.
- `SaveSetup` could never remove a store from the file, because ini `ReflectFrom` doesn't delete keys.

### What changed
- `services/app-management/pkg/utils/downloadHelper/getter.go`: rewritten on net/http + archive/zip.
  - `ValidateURL` accepts only https URLs ending in `.zip`, with a host and no userinfo. Redirects are followed only to https, at most 5.
  - Limits: archive ≤ 64 MB, extracted ≤ 256 MB counted while decompressing, ≤ 20000 entries.
  - Entries that aren't local paths (`..`, absolute, backslashes), symlinks and devices fail the extraction.
- `services/app-management/service/appstore.go`: `AppStoreByURL` validates the URL (`ErrInvalidAppStoreURL`). A dedicated HEAD client replaces the global timeout mutation.
- `service/appstore_management.go`: `HasDefaultAppStore`, plus a nil check in `CategoryMap`.
- `route/v2/appstore.go`: invalid store URLs get 400. The last registered store can be removed while the bundled catalog exists.
- `pkg/config/appstore.go` (new), `pkg/config/init.go` and `model/sys_common.go`: the three stores earlier releases configured on their own are removed once per install, recorded as `legacy_appstores_removed`. Stores the user adds later are kept. `SaveSetup` rebuilds the store list.
- `build/sysroot/etc/6dainas-os/app-management.conf.sample`: no remote stores.
- `go.mod`: go-getter dropped. `.github/govulncheck-baseline.txt`: its 4 entries removed.
- `scripts/release/package.sh`: the app-management package now carries `data/app-store-catalog` as `appstore/default.new` plus `99-setup-appstore.sh`.
- `services/app-store-api/build/scripts/setup/script.d/99-setup-appstore.sh`: atomic swap with restore, and it no longer drops the current store when none is shipped.
- `installer/update.sh`: the store-config rewrite is removed.
- Tests:
  - `downloadHelper/getter_test.go` (9 tests, offline TLS server).
  - `pkg/config/appstore_test.go` (3).
  - `service/appstore_url_test.go` and `service/default_catalog_test.go` (all 162 shipped apps load).
  - `service/appstore_test.go`: `TestWorkDir` updated; `TestSkipUpdateCatalog` writes to a temp dir instead of the host's `/var/lib/6dainas-os`.
  - New `tests/install-validation/scenarios/08-appstore.sh`.

### Proof
- `before.txt`: on origin/main, the same demo test shows `file://` accepted with the local file copied, and `http://` accepted with a 512 MB extraction. It also shows the default stores in the sample, the update.sh sed lines, and that release.yml never references the catalog.
- `after.txt`:
  - The identical demo calls are refused: "an app store must be an https:// URL of a .zip archive", 0 MB extracted.
  - All downloader, config, URL and catalog tests pass.
  - The govulncheck gate for app-management passes with 51 findings instead of 55.
  - The release package carries 162 apps plus the setup script.
  - install-validation 08: a fresh install gets all 162 apps as the default store with no remote store configured. update.sh leaves `app-management.conf` sha256-identical, keeps the user's store, writes no upstream store, and refreshes the catalog. A release without a catalog keeps the current one.
  - Scenarios 04–07 still PASS.
- Not shown: the go-getter git/hg getters being invoked. The `file://` and plain-http cases demonstrate `ClientModeAny`.

### Still to verify on a device
- After updating a v0.6.0-beta.5 box: the App Store lists the 162 bundled apps, `app-management.conf` lost only the legacy default store lines, and installing an app from the bundled catalog works end to end.
- Adding a third-party https zip store from the UI works. A plain-http or git URL is refused with a clear message (the UI may need to surface the 400 text).
- The UI's "remove store" button for the last store, now allowed.

### Action for the owner
- "Signed" catalog: the catalog ships inside the release packages, which are covered by `checksums.txt`. They become signed once the release signing key from #12 is configured. Separate catalog signing for third-party stores isn't implemented; only https plus limits apply to them.
- Existing installs lose the IceWhale/big-bear store entries once. Mention it in the release notes; users can re-add a store they trust.
