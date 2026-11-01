## ✅ Fixed — completion report

| | |
|---|---|
| **Status** | Completed (fix committed and pushed) |
| **Reported at** | 2026-11-01 21:45:58 UTC · 2026-11-02 03:15:58 IST |
| **Commit** | [`e1c320a`](https://github.com/6dainas/6DAiNAS-OS/commit/e1c320a1464b1545c84de9b411bde544b0abc3dd) (committed 2026-11-01T21:03:56+00:00) |
| **Branch** | [`fix/p1-backend-security`](https://github.com/6dainas/6DAiNAS-OS/tree/fix/p1-backend-security). Ships to users once merged into `main` and released. |

### What was wrong
The file manager APIs in core-api run as root. They took any absolute path from the request and read it, served it, wrote it, created it, renamed it, copied it, deleted it or listed it. This covered `/v1/file`, `/v1/folder`, `/v1/batch`, `/v1/image`, both upload APIs and `/v3/file`. One leaked token was enough to read `/etc/shadow`, or to write `/etc/cron.d` or `/root/.ssh`. Symlinks inside a data folder (for example one created by an app container) were followed, and so were symlinks inside folders that were copied or downloaded as an archive. There was no request body limit. Uploads opened files with `O_CREATE` but no `O_TRUNC`, so overwriting a longer file left its old tail behind.

### What changed
- `pkg/platform/fileroots.go` (new): `FileRoots()` returns `/DATA`, `/mnt` and `/media`, plus any folders listed in `SIXDAINAS_FILE_ROOTS` (system folders are ignored). `ResolveWithin` cleans the path, resolves symlinks (for a path that doesn't exist yet, through its closest existing parent) and requires the result to be inside a root. `ResolveEntryWithin` is used for delete, rename and move: it resolves only the parent, so the link itself is acted on, and it refuses a root itself. Implemented with `filepath.Rel` and `EvalSymlinks`, which work on Go 1.23.
- `services/core-api/pkg/fileaccess` (new): applies the policy to request paths, sets a 64 MiB body limit, maps errors to 403 or 400, and detects mounts below a folder.
- `services/core-api/route/v1/file.go` and `file_access.go`: every handler checks its paths before touching a file. Listing `/` shows only the way to the data folders. `/dev` stays listable for the app installer's device picker. Exactly two system files the UI shows (`upgrade.log` and `baseinfo.conf`) stay readable, and only if they are regular files. Deleting or moving a folder with a disk or share mounted below it is refused, and so is copying a folder into itself. The v1 upload derives and checks every path it uses, including the chunk number. Also fixed while in these handlers: double responses in `/v1/batch` (single file) and `/v1/image` (thumbnail), and a panic in `/v1/file`.
- `services/core-api/route/v2.go`: `/v3/file` and the unused `/v3` folder download are confined. A 64 MiB body limit is set on the v1 and v2 routers (`route/v1.go`, `route/v2.go`).
- `services/core-api/service/file_upload.go` and `route/v2/file.go` (the upload the UI uses): the target is confined, the temporary file is truncated on the first chunk, and chunk number and count are bounds-checked (bad values used to panic, or allocate up to the requested count). The file is now closed after every chunk instead of leaking a descriptor.
- `services/core-api/pkg/utils/file/file.go`: copying a folder copies symlinks as links, and folder archives leave symlinks out.
- `apps/ui/src/components/Apps/AppPanel.vue`: choosing the system disk for Docker no longer asks the file API to create `/var/lib/docker`. That folder exists wherever Docker is installed, and app-management creates its own folder.
- Tests: `pkg/platform/fileroots_test.go`, `core-api/route/v1/file_confine_test.go`, `file_access_test.go`, `route/file_confine_test.go` (`/v3/file` with a real signed token, and the body limit), `service/file_upload_test.go`, `pkg/utils/file/copy_symlink_test.go`.

### Proof
`before.txt` runs the new tests on origin/main against temporary folders only. Every file API returned or changed a file outside the data folder: the secret content came back through content, download, batch, image and `/v3/file`, including by `..` traversal and through symlinks. The outside file was overwritten with "pwned", uploads were planted outside, a folder download packed the target of a symlink, and a folder copy turned a symlink into a readable copy. A 500 in that file means the handler went straight to the operation and stopped only because the test has no service container. `after.txt` shows all 24 refusal cases returning 403 with nothing outside touched, normal reads and writes inside the data folder still working (with truncation), and the upload, copy, archive, `/v3/file` and body-limit tests passing with `-race`. `go vet` is clean apart from the known `notify.go` warning.

### Still to verify on a device
- Use the file manager on a real NAS: browse "Root" (`/` should now show only DATA, mnt and media), open, edit, upload (files and folders), download (single file, folder zip), copy, move and delete in `/DATA`, on a USB disk under `/media`, on an SMB mount under `/mnt`, and on a merged storage.
- Confirm the update log, the dashboard news feed (`baseinfo.conf`), the app installer's device picker (`/dev`) and the app volume pickers still work.
- Data stored outside `/DATA`, `/mnt` and `/media` is no longer reachable through the UI unless it is added with `SIXDAINAS_FILE_ROOTS`, which has to be set in the core-api service environment.
- Residual risk: the check and the file operation are not atomic. A process that can write inside a data folder (an app container, an SMB client) could swap a folder for a symlink between them. Closing that needs `openat2`/`os.Root` (Go 1.24). A bind mount of a system folder inside a data folder would also not be detected.

### Follow-up commit
[`00ec5a7`](https://github.com/6dainas/6DAiNAS-OS/commit/00ec5a7) (coordinator): `ResolveWithin` and `ResolveEntryWithin` now report a path that can't be read and lies outside every data folder (for example `/root/.ssh/...` when not running as root) as *outside the data folders* instead of an I/O error. The request was refused before as well; the change keeps the answer consistent and makes `TestResolveWithinConfinesPaths` pass on GitHub's non-root runners. Verified as root (`-race`) and as uid 65534.

### Raw output
<details><summary>Before (on <code>main</code>)</summary>

```
# origin/main 91e4e1a: #16 regression tests run against the unfixed code
# (temporary folders only; see before16.sh for the two adjustments needed to compile on main)

$ (cd services/core-api && go test -v -run "TestFileAPIsRefuse|TestFolderDownload|TestV1Upload" ./route/v1/)
    file_confine_test.go:148: status = 200, want 403 (body "{\"success\":200,\"message\":\"ok\",\"data\":\"TOP-SECRET-OUTSIDE-THE-DATA-FOLDER\"}\n")
    file_confine_test.go:151: response contains the file outside the data folder
    file_confine_test.go:148: status = 200, want 403 (body "{\"success\":200,\"message\":\"ok\",\"data\":\"TOP-SECRET-OUTSIDE-THE-DATA-FOLDER\"}\n")
    file_confine_test.go:151: response contains the file outside the data folder
    file_confine_test.go:148: status = 200, want 403 (body "{\"success\":200,\"message\":\"ok\",\"data\":\"TOP-SECRET-OUTSIDE-THE-DATA-FOLDER\"}\n")
    file_confine_test.go:151: response contains the file outside the data folder
    file_confine_test.go:148: status = 200, want 403 (body "{\"success\":200,\"message\":\"ok\",\"data\":\"TOP-SECRET-OUTSIDE-THE-DATA-FOLDER\"}\n")
    file_confine_test.go:151: response contains the file outside the data folder
    file_confine_test.go:148: status = 200, want 403 (body "TOP-SECRET-OUTSIDE-THE-DATA-FOLDER")
    file_confine_test.go:151: response contains the file outside the data folder
    file_confine_test.go:148: status = 200, want 403 (body "TOP-SECRET-OUTSIDE-THE-DATA-FOLDER")
    file_confine_test.go:151: response contains the file outside the data folder
    file_confine_test.go:148: status = 200, want 403 (body "TOP-SECRET-OUTSIDE-THE-DATA-FOLDERPK\x05\x06\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00")
    file_confine_test.go:151: response contains the file outside the data folder
    file_confine_test.go:148: status = 200, want 403 (body "TOP-SECRET-OUTSIDE-THE-DATA-FOLDER")
    file_confine_test.go:151: response contains the file outside the data folder
    file_confine_test.go:148: status = 200, want 403 (body "{\"success\":200,\"message\":\"ok\",\"data\":null}\n")
    file_confine_test.go:153: file outside the data folder changed or removed: "pwned", <nil>
    file_confine_test.go:148: status = 200, want 403 (body "{\"success\":200,\"message\":\"ok\",\"data\":null}\n")
    file_confine_test.go:153: file outside the data folder changed or removed: "pwned", <nil>
    file_confine_test.go:88: handler panicked: runtime error: invalid memory address or nil pointer dereference
    file_confine_test.go:148: status = 500, want 403 (body "")
    file_confine_test.go:88: handler panicked: runtime error: invalid memory address or nil pointer dereference
    file_confine_test.go:148: status = 500, want 403 (body "")
    file_confine_test.go:88: handler panicked: runtime error: invalid memory address or nil pointer dereference
    file_confine_test.go:148: status = 500, want 403 (body "")
    file_confine_test.go:88: handler panicked: runtime error: invalid memory address or nil pointer dereference
    file_confine_test.go:148: status = 500, want 403 (body "")
    file_confine_test.go:88: handler panicked: runtime error: invalid memory address or nil pointer dereference
    file_confine_test.go:148: status = 500, want 403 (body "")
    file_confine_test.go:88: handler panicked: runtime error: invalid memory address or nil pointer dereference
    file_confine_test.go:148: status = 500, want 403 (body "")
    file_confine_test.go:88: handler panicked: runtime error: invalid memory address or nil pointer dereference
    file_confine_test.go:148: status = 500, want 403 (body "")
    file_confine_test.go:88: handler panicked: runtime error: invalid memory address or nil pointer dereference
    file_confine_test.go:148: status = 500, want 403 (body "")
    file_confine_test.go:88: handler panicked: runtime error: invalid memory address or nil pointer dereference
    file_confine_test.go:148: status = 500, want 403 (body "")
    file_confine_test.go:88: handler panicked: runtime error: invalid memory address or nil pointer dereference
    file_confine_test.go:148: status = 500, want 403 (body "")
    file_confine_test.go:148: status = 200, want 403 (body "{\"success\":200,\"message\":\"ok\",\"data\":34}\n")
    file_confine_test.go:148: status = 200, want 403 (body "{\"success\":200,\"message\":\"ok\",\"data\":1}\n")
--- FAIL: TestFileAPIsRefusePathsOutsideTheDataFolders (0.04s)
    --- FAIL: TestFileAPIsRefusePathsOutsideTheDataFolders/read_outside (0.00s)
    --- FAIL: TestFileAPIsRefusePathsOutsideTheDataFolders/read_by_traversal (0.00s)
    --- FAIL: TestFileAPIsRefusePathsOutsideTheDataFolders/read_through_folder_symlink (0.00s)
    --- FAIL: TestFileAPIsRefusePathsOutsideTheDataFolders/read_through_file_symlink (0.00s)
    --- FAIL: TestFileAPIsRefusePathsOutsideTheDataFolders/download_outside (0.00s)
    --- FAIL: TestFileAPIsRefusePathsOutsideTheDataFolders/download_through_symlink (0.00s)
    --- FAIL: TestFileAPIsRefusePathsOutsideTheDataFolders/batch_download_outside (0.00s)
    --- FAIL: TestFileAPIsRefusePathsOutsideTheDataFolders/image_outside (0.00s)
    --- FAIL: TestFileAPIsRefusePathsOutsideTheDataFolders/overwrite_outside (0.00s)
    --- FAIL: TestFileAPIsRefusePathsOutsideTheDataFolders/overwrite_through_symlink (0.00s)
    --- FAIL: TestFileAPIsRefusePathsOutsideTheDataFolders/create_file_outside (0.00s)
    --- FAIL: TestFileAPIsRefusePathsOutsideTheDataFolders/create_file_through_symlink (0.00s)
    --- FAIL: TestFileAPIsRefusePathsOutsideTheDataFolders/mkdir_outside (0.00s)
… (43 more lines)
```
</details>

<details><summary>After (this fix)</summary>

```
# fix/p1-backend-security: #16 regression tests

$ (cd pkg/platform && go test -race -v -run "TestResolve|TestFileRoots|TestIsAncestorOfRoot" .)
--- PASS: TestResolveWithinConfinesPaths (0.00s)
--- PASS: TestResolveEntryWithin (0.00s)
--- PASS: TestFileRootsIgnoresSystemFoldersFromTheEnvironment (0.00s)
--- PASS: TestIsAncestorOfRoot (0.00s)
PASS
ok  	github.com/6dainas/6DAiNAS-OS/pkg/platform	1.028s

$ (cd services/core-api && go test -race -v -run "TestFileAPIs|TestFolderDownload|TestV1Upload|TestOnlyTheKnown|TestEntriesTowardsRoots" ./route/v1/)
--- PASS: TestOnlyTheKnownSystemFilesAreReadableOutsideTheDataFolders (0.00s)
--- PASS: TestEntriesTowardsRoots (0.00s)
--- PASS: TestFileAPIsRefusePathsOutsideTheDataFolders (0.06s)
    --- PASS: TestFileAPIsRefusePathsOutsideTheDataFolders/read_outside (0.00s)
    --- PASS: TestFileAPIsRefusePathsOutsideTheDataFolders/read_by_traversal (0.00s)
    --- PASS: TestFileAPIsRefusePathsOutsideTheDataFolders/read_through_folder_symlink (0.00s)
    --- PASS: TestFileAPIsRefusePathsOutsideTheDataFolders/read_through_file_symlink (0.00s)
    --- PASS: TestFileAPIsRefusePathsOutsideTheDataFolders/download_outside (0.00s)
    --- PASS: TestFileAPIsRefusePathsOutsideTheDataFolders/download_through_symlink (0.00s)
    --- PASS: TestFileAPIsRefusePathsOutsideTheDataFolders/batch_download_outside (0.00s)
    --- PASS: TestFileAPIsRefusePathsOutsideTheDataFolders/image_outside (0.00s)
    --- PASS: TestFileAPIsRefusePathsOutsideTheDataFolders/overwrite_outside (0.00s)
    --- PASS: TestFileAPIsRefusePathsOutsideTheDataFolders/overwrite_through_symlink (0.00s)
    --- PASS: TestFileAPIsRefusePathsOutsideTheDataFolders/create_file_outside (0.00s)
    --- PASS: TestFileAPIsRefusePathsOutsideTheDataFolders/create_file_through_symlink (0.00s)
    --- PASS: TestFileAPIsRefusePathsOutsideTheDataFolders/mkdir_outside (0.00s)
    --- PASS: TestFileAPIsRefusePathsOutsideTheDataFolders/rename_into_outside (0.00s)
    --- PASS: TestFileAPIsRefusePathsOutsideTheDataFolders/rename_outside_file_in (0.00s)
    --- PASS: TestFileAPIsRefusePathsOutsideTheDataFolders/delete_outside (0.00s)
    --- PASS: TestFileAPIsRefusePathsOutsideTheDataFolders/delete_through_folder_symlink (0.00s)
    --- PASS: TestFileAPIsRefusePathsOutsideTheDataFolders/delete_a_data_folder_itself (0.00s)
    --- PASS: TestFileAPIsRefusePathsOutsideTheDataFolders/copy_outside_file_in (0.01s)
    --- PASS: TestFileAPIsRefusePathsOutsideTheDataFolders/copy_into_outside (0.00s)
    --- PASS: TestFileAPIsRefusePathsOutsideTheDataFolders/list_outside (0.00s)
    --- PASS: TestFileAPIsRefusePathsOutsideTheDataFolders/list_through_symlink (0.00s)
    --- PASS: TestFileAPIsRefusePathsOutsideTheDataFolders/size_outside (0.00s)
    --- PASS: TestFileAPIsRefusePathsOutsideTheDataFolders/count_outside (0.00s)
--- PASS: TestFileAPIsWorkInsideTheDataFolders (0.02s)
--- PASS: TestFolderDownloadLeavesSymlinksOut (0.01s)
--- PASS: TestV1UploadIsConfinedAndTruncates (0.00s)
PASS
ok  	github.com/IceWhaleTech/CasaOS/route/v1	1.134s

$ (cd services/core-api && go test -race -v -run "TestV3File|TestCoreRoutersLimit" ./route/)
--- PASS: TestV3FileServesOnlyTheDataFolders (0.02s)
--- PASS: TestCoreRoutersLimitRequestBodies (0.00s)
PASS
ok  	github.com/IceWhaleTech/CasaOS/route	1.072s

$ (cd services/core-api && go test -race -v -run "TestUploadFileIsConfined|TestCopyDirCopiesSymlinks" ./service/ ./pkg/utils/file/)
--- PASS: TestUploadFileIsConfinedAndTruncates (0.00s)
PASS
ok  	github.com/IceWhaleTech/CasaOS/service	1.032s
--- PASS: TestCopyDirCopiesSymlinksAsLinks (0.00s)
PASS
ok  	github.com/IceWhaleTech/CasaOS/pkg/utils/file	1.022s

$ go vet
pkg/platform: clean
… (1 more lines)
```
</details>

### 📸 Evidence: before → after

**Before — vulnerable (`main` @ `91e4e1a`)**

![Issue #16 before the fix](https://github.com/6dainas/6DAiNAS-OS/blob/8ba63fa3a94549759cf68174e4fc0ec7bc36cdc8/issue-16/before.png?raw=true)

**After — fixed (`fix/p1-backend-security` @ `e1c320a`)**

![Issue #16 after the fix](https://github.com/6dainas/6DAiNAS-OS/blob/8ba63fa3a94549759cf68174e4fc0ec7bc36cdc8/issue-16/after.png?raw=true)

<details><summary>Animated before → after (GIF)</summary>

![Issue #16 before and after](https://github.com/6dainas/6DAiNAS-OS/blob/8ba63fa3a94549759cf68174e4fc0ec7bc36cdc8/issue-16/before-after.gif?raw=true)

</details>

<sub>Images are stored on the [`audit/evidence`](https://github.com/6dainas/6DAiNAS-OS/tree/8ba63fa3a94549759cf68174e4fc0ec7bc36cdc8/issue-16) branch (commit `8ba63fa`) and show real command output recorded while fixing this issue.</sub>

<sub>Engineering was done by a Claude subagent working on the P1 batch; the coordinating session reviewed the commit and test output before posting this report.</sub>
