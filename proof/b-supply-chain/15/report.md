### What was wrong
- Catalog apps shipped credentials that were identical on every NAS. Checked with the new validator rule, origin/main's catalog has 170 findings in 32 apps; RagFlow (an exception, see below) and CopyParty (image-baked) bring the total to 34 apps. Examples:
  - `casaos` as the password of MariaDB (root and user), PostgreSQL, Pi-hole, PhotoPrism, WebDAV, WireGuard Easy, Transmission, ArchiveBox, FlowiseAI, RomM, plus OpenClaw's gateway token.
  - Shared signing secrets: Linkwarden `NEXTAUTH_SECRET: abc123`, which is also its DB password. Maybe and Sure share one fixed `SECRET_KEY_BASE`. Further fixed secrets in LibreChat (JWT/CREDS), TaskingAI, Docmost, Ztnet and Blinko.
  - Fixed DB, Redis and MinIO passwords, e.g. Dify `difyai123456` and WeKnora `minioadmin`.
- MariaDB and PostgreSQL published 3306 and 5432 on every interface, where Docker-published ports bypass ufw. RagFlow published MySQL, Redis, MinIO, Elasticsearch and OpenSearch with known passwords.
- The only substitution app-management offered was `$DefaultPassword`, hard-coded to `casaos`.

### What changed
- New `services/app-management/service/app_secrets.go`. It derives values for three variables:
  - `${AppSecret_<name>}`: 40 characters of letters and digits plus one `-`, guaranteed to contain upper, lower and digit. Safe in URLs, YAML and shell, and meets OpenSearch's strength rule.
  - `${AppSecretHex32_<name>}` and `${AppSecretHex64_<name>}`: for AES keys and IVs.
  - Each value is HMAC-SHA256(per-install key, app name + variable). The key is created once at `<data dir>/app-secrets.key` (0600).
  - Values are stable per app, so they survive reinstalls next to kept app data, and differ on every NAS. A damaged key file is an error, never a silent re-key.
- `service/compose_app.go`:
  - The variables are resolved at install time (`NewComposeAppFromYAML`), including inside URLs and `x-casaos`. The installed compose file and the app's settings show the real value, and OpenClaw's `?token=` link works.
  - `LoadComposeAppFromConfigFile` resolves any variables still left in a file. It fails rather than start a container with an empty password.
- `data/app-store-catalog` and `services/app-store-api` (byte-identical): 33 apps converted by a reviewed script.
  - The mapping is per literal value, so the DB side and app side, connection URLs, `redis --requirepass`, health checks, Unifi's Mongo init script and RomM's commented line all stay consistent.
  - Root passwords are split from user passwords (MariaDB, RomM). Hex formats are kept (LibreChat `CREDS_*`, TaskingAI, RomM).
  - Tips that printed a default password now show the variable, which is filled in at install.
  - MariaDB and PostgreSQL publish on `127.0.0.1`. RagFlow's 10 published backend ports are bound to `127.0.0.1` too.
- `scripts/validate-catalog.mjs` now fails on:
  - literal values of password, secret, token or key variables;
  - `$DefaultPassword`;
  - malformed `AppSecret` references.

  Reviewed exceptions, each with a reason: DuckDNS's account-token placeholder, LibreChat's `user_provided` keyword, and RagFlow as a whole app (its server image hard-codes the backend passwords).
- `common/constants.go`: `DefaultPassword` is documented as legacy, for third-party stores only.
- Tests (`service/app_secrets_test.go`): derivation properties and formats; key file permissions and restart stability; per-NAS difference; bad input and corrupt key; install-time and load-time resolution; and every catalog app installs with no unresolved `AppSecret` and no `casaos` password.

### Proof
- `before.txt`: the new rule run on origin/main's catalog exits 1 with 170 findings in 32 apps. It also shows the literal values, the ports published on all interfaces, and `DefaultPassword = "casaos"`.
- `after.txt`:
  - The validator passes on the branch (162 apps, both copies identical). A planted `POSTGRES_PASSWORD: casaos` makes it exit 1 naming the field.
  - The 6 app-secret and catalog tests pass.
  - The PostgreSQL example shows `${AppSecret_postgres_password}` with `host_ip: 127.0.0.1`.
  - All 177 `AppSecret` references sit in credential fields (environment, command, healthcheck, configs, x-casaos), and the two catalog copies don't differ.
- I reviewed the diff by hand. Review caught and fixed a script bug where Dify's `dify-sandbox` key had rewritten its image and container name, plus RomM's quoted key.

### Still to verify on a device
- Fresh install of several converted apps: MariaDB (connect locally with the password shown in settings), Linkwarden, Dify, Immich, LibreChat, Unifi (Mongo init user), RomM, OpenClaw (UI link carries the token), Pi-hole (web login). None of them could be started here (no Docker daemon).
- Existing installs are unaffected: installed compose files keep the values they were installed with. A **reinstall** of an app with kept AppData that was initialised under `casaos` will get the new password and may fail to log in to its old database. Release notes should say: reinstalling a database app keeps its data but uses a new password; set the old one in the app's settings if needed.
- LAN clients that used MariaDB or PostgreSQL on 3306/5432 must re-enable LAN binding in the app's port settings.

### Action for the owner
- Status is **done** for the catalog and the mechanism, with known exceptions. CopyParty's `casaos`/`casaos` login is baked into IceWhale's image and needs an image-level change. RagFlow's backend passwords need its server image to read them from the environment. Third-party stores using `$DefaultPassword` still get `casaos`; changing that would break their existing installs.
