# Installer-Bug-14 — diagnosis + fix

> **Bug:** v0.6.0-beta → v0.6.0-beta.1 upgrade attempt on EC2 failed at
> `03-migrate-casaos.sh` line 156 (Installer-Bug-14 line 70):
> ```
> /tmp/.../build/scripts/migration/script.d/../../../scripts/migration/service.d/6dainas/migration.list:
>   No such file or directory
> [FAILED] Failed to run migration script
> ```
>
> **Root cause:** `03-migrate-casaos.sh` has `APP_NAME="6dainas"` (matches
> the binary name) and looks for
> `${BUILD_PATH}/scripts/migration/service.d/${APP_NAME}/migration.list`
> → `service.d/6dainas/migration.list`. But the dir in the repo was still
> named `service.d/casaos/` — P4.D.1's sysroot rename never reached the
> per-service migration subfolders.
>
> **Fix shipped:** `git mv services/core-api/build/scripts/migration/service.d/casaos services/core-api/build/scripts/migration/service.d/6dainas`. Bumped to v0.6.0-beta.2.

## Per-service migration subdir audit

| Service | APP_NAME / APP_NAME_SHORT in migration script | Expected `service.d/<X>/` | Actual dir name |
|---|---|---|---|
| gateway | `APP_NAME_SHORT="gateway"` | `service.d/gateway/` | `gateway/` ✓ |
| message-bus | `APP_NAME_SHORT="message-bus"` | `service.d/message-bus/` | `message-bus/` ✓ |
| user-service | `APP_NAME_SHORT="user-service"` | `service.d/user-service/` | `user-service/` ✓ |
| storage-service | `APP_NAME_SHORT="local-storage"` | `service.d/local-storage/` | `local-storage/` ✓ |
| app-management | `APP_NAME_SHORT="app-management"` | `service.d/app-management/` | `app-management/` ✓ |
| **core-api** | **`APP_NAME="6dainas"`** | **`service.d/6dainas/`** | **`casaos/` ❌ → renamed to `6dainas/` ✓** |

Only core-api was broken because its 03-migrate-casaos.sh script doesn't define `APP_NAME_SHORT` separately — it derives the lookup dir straight from `APP_NAME`, which was renamed from `casaos` → `6dainas` in v0.5.0. The other 5 services have a separate SHORT name that doesn't have a legacy `casaos` variant to drift from.

## What happens to v0.6.0-beta → v0.6.0-beta.X upgrades now

`migration.list` only contains historical CasaOS migration-tool entries:
```
LEGACY_WITHOUT_VERSION  https://.../linux-${ARCH}-casaos-migration-tool-v0.3.6.tar.gz
v0.3.5                  https://.../linux-${ARCH}-casaos-migration-tool-v0.3.6.tar.gz
v0.3.5.1                https://.../linux-${ARCH}-casaos-migration-tool-v0.3.6.tar.gz
```

No v0.6.0-beta entry → the loop's `CURRENT_VERSION_FOUND` stays false → `MIGRATION_PATH` array stays empty → script logs `No migration path found from v0.6.0-beta to v0.6.0-beta.2` and exits 0 (warning, not error). Install continues normally.

## Naming inconsistency (pre-existing — out of scope for this fix)

The core-api scripts have asymmetric APP_NAME conventions across the script families:

| Script family | APP_NAME convention | Expected `service.d/<X>/` |
|---|---|---|
| `migration/script.d/03-migrate-casaos.sh` | `APP_NAME="6dainas"` | `service.d/6dainas/` |
| `setup/script.d/03-setup-casaos.sh` | `APP_NAME_SHORT=casaos` | `service.d/casaos/` |
| `cleanup/script.d/03-cleanup-casaos.sh` | `APP_NAME_SHORT=casaos` | `service.d/casaos/` |

Migration is the only one I touched today because it's the only blocker. Setup + cleanup still use `service.d/casaos/` and that's where the files live — they work as-is. Harmonising naming across all three is a follow-up clean-up that doesn't block v0.6.0 stable.

## Re-test on EC2 (after v0.6.0-beta.2 tarballs are live at CDN)

```bash
sudo /usr/bin/6dainas-uninstall              # clear partial state
curl -fsSL https://install.6dainas.cloud/ | bash
```

Expected behaviour:
- install.sh pins SIXDAINAS_VERSION=v0.6.0-beta.2
- 03-migrate-casaos.sh finds `service.d/6dainas/migration.list`, exits 0 with "No migration path found"
- Install proceeds to start services
- All 6 services bind, gateway writes `management.url`, others connect
- `Check_Service_status` passes 6/6
