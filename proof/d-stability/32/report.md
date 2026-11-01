## #32 [REL-12] Write config files and /etc/fstab atomically

### What was wrong
- **Configs truncated in place.** Every service config was rewritten in place:
  - `ini.File.SaveTo`, which is `os.WriteFile` and truncates;
  - viper's `WriteConfig` (`O_TRUNC`) for the gateway port;
  - `os.Create` + `WriteString` for the first-boot default config in all six services;
  - app-management's `SaveGlobal`, which also ignored its `Flush` error.

  Several `SaveTo` errors were ignored. A power cut or a full disk could leave an empty config, and the service then panics in a restart loop at boot.
- **Unsafe `/etc/fstab` rewrite.** `RemoveByMountPoint` opened `<fstab>.casaos.new` without `O_TRUNC` and never synced or closed it before `rename`, and there was no lock:
  - a stale, longer temp file left its tail in the new `/etc/fstab`;
  - concurrent edits overwrote each other's temp file and lost entries;
  - `Add` used `O_APPEND`, so on a file without a final newline the new entry was glued onto the last line.

### What changed
- `pkg/platform/atomicfile.go` (+ `atomicfile_unix.go`, `atomicfile_other.go`) adds the shared helper: `WriteFileAtomic`, `WriteFileAtomicFunc` and `WriteToFileAtomic` (an `io.WriterTo`, for example `*ini.File`).
  - Steps: temp file in the same directory, `fsync`, `rename`, then `fsync` of the directory.
  - It keeps the existing file's mode and owner, and keeps a symlink by replacing its target.
  - It refuses directories, and removes the temp file on any failure, leaving the original untouched.
- `services/storage-service/pkg/fstab/fstab.go`:
  - `FStab` has a mutex.
  - `Add` and `RemoveByMountPoint` render the whole file and replace it atomically, after an atomic `.casaos.bak` backup.
  - `Get()` uses `sync.Once`, and scanner errors are returned.
- First-boot default config and `SaveSetup` now go through the helper in:
  - `services/{user-service,storage-service,app-management,core-api}/pkg/config/init.go`
  - `services/message-bus/config/init.go`
  - `services/gateway/main.go`
- `services/gateway/common/config.go`: `WriteConfigAtomic` renders viper on an in-memory afero filesystem, then writes it atomically. It's used for the gateway port change, and `go.mod` now lists afero as a direct dependency.
- Other sites now use the helper and log errors that were ignored before:
  - `services/core-api/main.go` and `service/system.go`: port saves;
  - `services/storage-service/route/v2/merge.go` and `service/usb.go`;
  - `services/app-management/pkg/config/init.go` `SaveGlobal` (the global env, `0600` when newly created);
  - `services/core-api/service/shares.go`: the `smb.conf` hardening rewrite.
- Tests:
  - `pkg/platform/atomicfile_test.go`: the fault-injection case (the writer fails mid-write, the old file is intact and no temp file is left), mode, owner and symlink preservation, and readers never seeing a partial file;
  - `services/storage-service/pkg/fstab/fstab_atomic_test.go`;
  - `services/message-bus/config/init_atomic_test.go`;
  - `services/gateway/common/config_test.go`.

### Proof
- `before.txt` (origin/main):
  - a stale `.casaos.new` leaks 19 bogus fstab lines (including a corrupted `UID=stale` line);
  - adding to an fstab without a final newline gives `invalid fstab entry`;
  - the rewrite changes the mode from 0640 to 0644;
  - concurrent add and remove fail with `rename ... no such file or directory`, and the **root `/` entry plus 5 new entries are lost**;
  - a reader sees a **0-byte** message-bus config during `SaveSetup`.
- `after.txt`: all new and existing tests pass with `-race -v`, and `go vet` is clean on every touched package. The only pre-existing warning is core-api `service/notify.go` copylocks (#54), and that file was not touched.

### Still to verify on a device
- Cut power (or `echo b > /proc/sysrq-trigger`) while saving a setting such as USB auto-mount or the port, then reboot. The config should hold either the old or the new value, never an empty file.
- Add and remove a disk mount several times, then run `mount -a` and reboot. `/etc/fstab` should parse and keep its mode and owner, and `/etc/fstab.casaos.bak` should hold the previous version.
- Not changed:
  - the gateway's `routes.json` keeps its own atomic writer from #10, which deliberately forces 0600;
  - runtime `.url` and `.pid` files still use `os.WriteFile` (tmpfs, rewritten each boot);
  - compose YAML writes in app-management are not covered here.
