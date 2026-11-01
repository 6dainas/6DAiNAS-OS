## ✅ Fixed — completion report

| | |
|---|---|
| **Status** | Completed (fix committed and pushed) |
| **Reported at** | 2026-11-01 21:09:25 UTC · 2026-11-02 02:39:25 IST |
| **Commit** | [`a814eca`](https://github.com/6dainas/6DAiNAS-OS/commit/a814eca0776bd653da231e5cf9d734b0d705b1b5) (committed 2026-11-01T20:38:21+00:00) |
| **Branch** | [`fix/p1-stability`](https://github.com/6dainas/6DAiNAS-OS/tree/fix/p1-stability). Ships to users once merged into `main` and released. |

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

### Raw output
<details><summary>Before (on <code>main</code>)</summary>

```
$ cd services/storage-service && go test -race -count=1 -v ./pkg/fstab/   # origin/main 91e4e1a, new regression tests copied in
# Note the concurrent case: the root "/" entry itself was lost from fstab.
=== RUN   TestRemoveByMountPointIgnoresStaleTempFile
    fstab_atomic_test.go:53: fstab after remove =
        # /etc/fstab
        UUID=root	/	ext4	defaults	0	1
        UID=stale	/media/stale	ext4	defaults	0	0
        UUID=stale	/media/stale	ext4	defaults	0	0
        UUID=stale	/media/stale	ext4	defaults	0	0
        UUID=stale	/media/stale	ext4	defaults	0	0
        UUID=stale	/media/stale	ext4	defaults	0	0
        UUID=stale	/media/stale	ext4	defaults	0	0
        UUID=stale	/media/stale	ext4	defaults	0	0
        UUID=stale	/media/stale	ext4	defaults	0	0
        UUID=stale	/media/stale	ext4	defaults	0	0
        UUID=stale	/media/stale	ext4	defaults	0	0
        UUID=stale	/media/stale	ext4	defaults	0	0
        UUID=stale	/media/stale	ext4	defaults	0	0
        UUID=stale	/media/stale	ext4	defaults	0	0
        UUID=stale	/media/stale	ext4	defaults	0	0
        UUID=stale	/media/stale	ext4	defaults	0	0
        UUID=stale	/media/stale	ext4	defaults	0	0
        UUID=stale	/media/stale	ext4	defaults	0	0
        UUID=stale	/media/stale	ext4	defaults	0	0
        UUID=stale	/media/stale	ext4	defaults	0	0
        
        want
        # /etc/fstab
        UUID=root	/	ext4	defaults	0	1
--- FAIL: TestRemoveByMountPointIgnoresStaleTempFile (0.00s)
=== RUN   TestAddToFileWithoutTrailingNewline
    fstab_atomic_test.go:68: invalid fstab entry
--- FAIL: TestAddToFileWithoutTrailingNewline (0.00s)
=== RUN   TestRewriteKeepsFileMode
    fstab_atomic_test.go:86: fstab mode = -rw-r--r-- after rewrite, want 0640
--- FAIL: TestRewriteKeepsFileMode (0.00s)
=== RUN   TestConcurrentAddAndRemoveKeepEveryChange
    fstab_atomic_test.go:105: remove: rename /tmp/TestConcurrentAddAndRemoveKeepEveryChange3014490891/001/fstab.casaos.new /tmp/TestConcurrentAddAndRemoveKeepEveryChange3014490891/001/fstab: no such file or directory
    fstab_atomic_test.go:105: remove: rename /tmp/TestConcurrentAddAndRemoveKeepEveryChange3014490891/001/fstab.casaos.new /tmp/TestConcurrentAddAndRemoveKeepEveryChange3014490891/001/fstab: no such file or directory
    fstab_atomic_test.go:105: remove: rename /tmp/TestConcurrentAddAndRemoveKeepEveryChange3014490891/001/fstab.casaos.new /tmp/TestConcurrentAddAndRemoveKeepEveryChange3014490891/001/fstab: no such file or directory
    fstab_atomic_test.go:105: remove: rename /tmp/TestConcurrentAddAndRemoveKeepEveryChange3014490891/001/fstab.casaos.new /tmp/TestConcurrentAddAndRemoveKeepEveryChange3014490891/001/fstab: no such file or directory
    fstab_atomic_test.go:105: remove: rename /tmp/TestConcurrentAddAndRemoveKeepEveryChange3014490891/001/fstab.casaos.new /tmp/TestConcurrentAddAndRemoveKeepEveryChange3014490891/001/fstab: no such file or directory
    fstab_atomic_test.go:133: mount points after concurrent edits:
         got  [/media/new0 /media/new3 /media/new4 /media/new6 /media/new7]
         want [/ /media/new0 /media/new1 /media/new2 /media/new3 /media/new4 /media/new5 /media/new6 /media/new7 /media/new8 /media/new9]
        file:
        UUID=new6	/media/new6	ext4	defaults	0	0	# Added by the CasaOS
        UUID=new7	/media/new7	ext4	defaults	0	0	# Added by the CasaOS
        UUID=new3	/media/new3	ext4	defaults	0	0	# Added by the CasaOS
        UUID=new0	/media/new0	ext4	defaults	0	0	# Added by the CasaOS
        UUID=new4	/media/new4	ext4	defaults	0	0	# Added by the CasaOS
--- FAIL: TestConcurrentAddAndRemoveKeepEveryChange (0.01s)
=== RUN   TestFSTab
--- PASS: TestFSTab (0.00s)
FAIL
FAIL	github.com/IceWhaleTech/CasaOS-LocalStorage/pkg/fstab	0.035s
FAIL

$ cd services/message-bus && go test -race -count=1 -v ./config/   # origin/main
=== RUN   TestSaveSetupNeverExposesPartialFile
… (6 more lines)
```
</details>

<details><summary>After (this fix)</summary>

```
$ cd pkg/platform && go test -race -count=1 -v .
=== RUN   TestWriteFileAtomicCreatesWithPerm
--- PASS: TestWriteFileAtomicCreatesWithPerm (0.00s)
=== RUN   TestWriteFileAtomicKeepsExistingMode
--- PASS: TestWriteFileAtomicKeepsExistingMode (0.00s)
=== RUN   TestWriteFileAtomicFailureMidWriteKeepsOldFile
--- PASS: TestWriteFileAtomicFailureMidWriteKeepsOldFile (0.01s)
=== RUN   TestWriteFileAtomicMissingDirectory
--- PASS: TestWriteFileAtomicMissingDirectory (0.00s)
=== RUN   TestWriteFileAtomicKeepsSymlink
--- PASS: TestWriteFileAtomicKeepsSymlink (0.01s)
=== RUN   TestWriteFileAtomicRejectsDirectory
--- PASS: TestWriteFileAtomicRejectsDirectory (0.00s)
=== RUN   TestWriteFileAtomicReadersNeverSeePartialContent
--- PASS: TestWriteFileAtomicReadersNeverSeePartialContent (1.00s)
=== RUN   TestWriteToFileAtomic
--- PASS: TestWriteToFileAtomic (0.00s)
=== RUN   TestWriteFileAtomicKeepsOwner
--- PASS: TestWriteFileAtomicKeepsOwner (0.00s)
=== RUN   TestDefaultsAre6DAiNASOSPaths
--- PASS: TestDefaultsAre6DAiNASOSPaths (0.00s)
=== RUN   TestEnvOverridesTakeEffect
--- PASS: TestEnvOverridesTakeEffect (0.00s)
=== RUN   TestDataSubRootsTrackDataDirOverride
--- PASS: TestDataSubRootsTrackDataDirOverride (0.00s)
=== RUN   TestShareSubRootsTrackShareDirOverride
--- PASS: TestShareSubRootsTrackShareDirOverride (0.00s)
=== RUN   TestServiceFileHelpers
--- PASS: TestServiceFileHelpers (0.00s)
=== RUN   TestEmptyEnvFallsBackToDefault
--- PASS: TestEmptyEnvFallsBackToDefault (0.00s)
=== RUN   TestServiceTokenIsCreatedOncePrivatelyAndShared
--- PASS: TestServiceTokenIsCreatedOncePrivatelyAndShared (0.00s)
=== RUN   TestIsTrustedServiceRequest
=== RUN   TestIsTrustedServiceRequest/service_on_loopback_with_token
=== RUN   TestIsTrustedServiceRequest/service_on_IPv6_loopback_with_token
=== RUN   TestIsTrustedServiceRequest/loopback_without_token_(host-network_app,_local_process)
=== RUN   TestIsTrustedServiceRequest/loopback_with_wrong_token
=== RUN   TestIsTrustedServiceRequest/LAN_client_that_somehow_has_the_token
=== RUN   TestIsTrustedServiceRequest/unparseable_address
--- PASS: TestIsTrustedServiceRequest (0.00s)
=== RUN   TestTokenRegeneratedWhileRunning
--- PASS: TestTokenRegeneratedWhileRunning (0.00s)
=== RUN   TestTransportOnlySendsTokenToServicePorts
--- PASS: TestTransportOnlySendsTokenToServicePorts (0.01s)
PASS
ok  	github.com/6dainas/6DAiNAS-OS/pkg/platform	2.070s

$ cd services/storage-service && go test -race -count=1 -v ./pkg/fstab/
=== RUN   TestRemoveByMountPointIgnoresStaleTempFile
--- PASS: TestRemoveByMountPointIgnoresStaleTempFile (0.01s)
=== RUN   TestAddToFileWithoutTrailingNewline
--- PASS: TestAddToFileWithoutTrailingNewline (0.00s)
=== RUN   TestRewriteKeepsFileMode
--- PASS: TestRewriteKeepsFileMode (0.00s)
=== RUN   TestConcurrentAddAndRemoveKeepEveryChange
--- PASS: TestConcurrentAddAndRemoveKeepEveryChange (0.06s)
=== RUN   TestFSTab
--- PASS: TestFSTab (0.00s)
PASS
… (17 more lines)
```
</details>

### 📸 Evidence: before → after

**Before — vulnerable (`main` @ `0bce40d`)**

![Issue #32 before the fix](https://github.com/6dainas/6DAiNAS-OS/blob/ec6c882d5fb481e61fdcb85d61fa8be952c6dae8/issue-32/before.png?raw=true)

**After — fixed (`fix/audit-p0`)**

![Issue #32 after the fix](https://github.com/6dainas/6DAiNAS-OS/blob/ec6c882d5fb481e61fdcb85d61fa8be952c6dae8/issue-32/after.png?raw=true)

<details><summary>Animated before → after (GIF)</summary>

![Issue #32 before and after](https://github.com/6dainas/6DAiNAS-OS/blob/ec6c882d5fb481e61fdcb85d61fa8be952c6dae8/issue-32/before-after.gif?raw=true)

</details>

<sub>Images are stored on the [`audit/evidence`](https://github.com/6dainas/6DAiNAS-OS/tree/ec6c882d5fb481e61fdcb85d61fa8be952c6dae8/issue-32) branch (commit `ec6c882`) and show real command output recorded while fixing this issue.</sub>

<sub>Engineering was done by a Claude subagent working on the P1 batch; the coordinating session reviewed the commit and test output before posting this report.</sub>
