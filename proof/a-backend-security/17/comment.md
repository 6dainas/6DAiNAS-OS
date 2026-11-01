## 🟡 Partly fixed — progress report

| | |
|---|---|
| **Status** | **Partial**: the parts that can be verified here are done; see what remains below. The issue stays open. |
| **Reported at** | 2026-11-01 21:45:58 UTC · 2026-11-02 03:15:58 IST |
| **Commit** | [`6bcc36e`](https://github.com/6dainas/6DAiNAS-OS/commit/6bcc36efa0a7f3a9cdb9078d8a4898e76b0fba76) (committed 2026-11-01T21:11:15+00:00) |
| **Branch** | [`fix/p1-backend-security`](https://github.com/6dainas/6DAiNAS-OS/tree/fix/p1-backend-security). Ships to users once merged into `main` and released. |

### What was wrong
`PUT /v1/users/current` read the whole user record from the request body, and `UpdateUser` saved it by the `id` in that body. Any logged-in user could therefore rename another account, change its role, or set an avatar path such as `/etc/shadow` and then download that file through `/v1/users/avatar`. `DELETE /v1/users` deleted every account, which put the device back into first-run setup that anyone on the network can complete. Any user could delete or look up any other user, and no handler checked roles. Per-user file names could leave the user's folder: setting keys (`/current/custom/:key`), image paths for delete and copy (the delete check only looked for the user's folder as a substring), and the stored avatar path.

### What changed
- `services/user-service/route/v1/authz.go` (new): `currentCaller` identifies the caller from the verified token claims, never from headers or the body. `RequireAdmin` lets only admins through, plus 6DAiNAS services that present the service token. Roles are `admin` (the first account, created at setup; registration can't create any other) and `user`.
- `route/v1/user.go`, `PutUserInfo`: the user is taken from the token, and only username, email, nickname and description can change. Id, role, avatar and password from the body are ignored. As a side fix, saving with an unchanged username no longer fails with "user exists".
- `route/v1.go`: `DELETE /v1/users/:id` requires `RequireAdmin`, and the handler refuses to delete the last admin. `DELETE /v1/users` was removed (the UI marks it unused). `GET /v1/users/:username` is limited to admins and the user themselves.
- `route/v1/userfiles.go` (new): setting and image keys must be plain names. Every per-user path is resolved with `platform.ResolveWithin` (from #16, symlinks included) inside `<UserDataPath>/<id>`. The avatar is served only from there, otherwise the default is used. A picture picked in the file manager must come from the data folders. Image deletes stay in the user's folder. The unauthenticated image URL serves only image files under `UserDataPath`.
- `service/user.go`: `GetAdminCount`.
- Tests: `route/authz_test.go`, which drives the real router (JWT middleware included) with an admin and a regular user.
- RBAC engine from 8a52955: I ported its `RequireRole` idea (a role check on a route). The rest of that engine (a generic in-memory policy graph with audit sinks) wasn't wired to anything and isn't needed for one role. Audit logging is tracked separately (#62).

### Proof
`before.txt` runs the new tests on origin/main with a temporary database and folders. Signed in as the regular user "bob", the test rewrote the admin's account (`Username:bob2`, `Avatar:<outside file>`), deleted the admin, deleted every account (0 left), looked up the admin, downloaded a file outside the user folder as its avatar, saved a setting outside the user folder, and deleted a file outside it through the image-delete traversal. `after.txt` shows all five tests passing with `-race`, the whole user-service suite passing, and a clean `go vet`.

### Still to verify on a device
- In the UI: edit the profile (with and without changing the username), change the avatar and wallpaper (upload, and pick from the file manager), and use widgets, app order and link apps (custom settings).
- Partial: the other services (core-api, app-management, storage-service, message-bus) still treat any valid token as fully trusted. Today that is fine, because the API can only create one account, the admin. Before a second, non-admin account can exist, those services need role checks too: either the role goes in the token (which needs our own token format, see #18) or each service looks it up. That is a design decision.
- Existing installs whose database already holds a manipulated `avatar` or `role` from the old bug keep those values. The avatar is no longer served. A changed role is not reset automatically.

### Raw output
<details><summary>Before (on <code>main</code>)</summary>

```
# origin/main 91e4e1a: #17 regression tests run against the unfixed code
# (an admin and a regular user in a temporary database; files only in temporary folders)

$ (cd services/user-service && go test -v -run "TestProfileUpdate|TestOnlyAdmins|TestLookingUp|TestAvatarIsServed|TestUserFilesStay" ./route/)
    authz_test.go:116: another user's account was changed: {Id:1 Username:bob2 Password:x Role:admin Email: Nickname:Bobby Avatar:/tmp/TestProfileUpdateOnlyChangesTheCallersOwnProfileFields1862327110/001/outside/secret.png Description: Crea
    authz_test.go:126: own profile fields not saved: {Id:2 Username:bob Password:x Role:user Email: Nickname: Avatar: Description: CreatedAt:2026-11-01 21:09:32.652267835 +0000 UTC UpdatedAt:0001-01-01 00:00:00 +0000 UTC}
    authz_test.go:131: unchanged username: status 400: {"success":10007,"message":"User already exists","data":null}
--- FAIL: TestProfileUpdateOnlyChangesTheCallersOwnProfileFields (0.01s)
    authz_test.go:139: user deleting the admin: status 200
    authz_test.go:142: DELETE /v1/users still deletes everyone
    authz_test.go:146: 0 accounts left, want 2
--- FAIL: TestOnlyAdminsDeleteUsersAndNeverTheLastAdmin (0.01s)
    authz_test.go:163: user looking up the admin: status 200
--- FAIL: TestLookingUpOtherUsersNeedsAdmin (0.01s)
    authz_test.go:181: avatar served a file outside the user's folder (status 200)
--- FAIL: TestAvatarIsServedOnlyFromTheUsersFolder (0.01s)
    authz_test.go:201: custom setting outside the folder: status 200
    authz_test.go:210: image delete outside the folder: status 200
    authz_test.go:220: folder outside now holds 1 entries, want 2
    authz_test.go:223: file outside was changed or deleted
    authz_test.go:226: files copied into the user's folder: 1
--- FAIL: TestUserFilesStayInTheUsersFolder (0.01s)
FAIL
FAIL	github.com/IceWhaleTech/CasaOS-UserService/route	0.054s
FAIL
```
</details>

<details><summary>After (this fix)</summary>

```
# fix/p1-backend-security: #17 regression tests

$ (cd services/user-service && go test -race -v -run "TestProfileUpdate|TestOnlyAdmins|TestLookingUp|TestAvatarIsServed|TestUserFilesStay" ./route/)
--- PASS: TestProfileUpdateOnlyChangesTheCallersOwnProfileFields (0.03s)
--- PASS: TestOnlyAdminsDeleteUsersAndNeverTheLastAdmin (0.03s)
--- PASS: TestLookingUpOtherUsersNeedsAdmin (0.02s)
--- PASS: TestAvatarIsServedOnlyFromTheUsersFolder (0.04s)
--- PASS: TestUserFilesStayInTheUsersFolder (0.02s)
PASS
ok  	github.com/IceWhaleTech/CasaOS-UserService/route	1.185s

$ (cd services/user-service && go test -race ./...)
ok  	github.com/IceWhaleTech/CasaOS-UserService/pkg/utils/encryption	14.007s
ok  	github.com/IceWhaleTech/CasaOS-UserService/route	1.352s
ok  	github.com/IceWhaleTech/CasaOS-UserService/route/v1	9.770s
ok  	github.com/IceWhaleTech/CasaOS-UserService/service	1.043s

$ go vet ./... (services/user-service)
clean
```
</details>

### 📸 Evidence: before → after

**Before — vulnerable (`main` @ `91e4e1a`)**

![Issue #17 before the fix](https://github.com/6dainas/6DAiNAS-OS/blob/8ba63fa3a94549759cf68174e4fc0ec7bc36cdc8/issue-17/before.png?raw=true)

**After — partly fixed (`fix/p1-backend-security` @ `6bcc36e`)**

![Issue #17 after the fix](https://github.com/6dainas/6DAiNAS-OS/blob/8ba63fa3a94549759cf68174e4fc0ec7bc36cdc8/issue-17/after.png?raw=true)

<details><summary>Animated before → after (GIF)</summary>

![Issue #17 before and after](https://github.com/6dainas/6DAiNAS-OS/blob/8ba63fa3a94549759cf68174e4fc0ec7bc36cdc8/issue-17/before-after.gif?raw=true)

</details>

<sub>Images are stored on the [`audit/evidence`](https://github.com/6dainas/6DAiNAS-OS/tree/8ba63fa3a94549759cf68174e4fc0ec7bc36cdc8/issue-17) branch (commit `8ba63fa`) and show real command output recorded while fixing this issue.</sub>

<sub>Engineering was done by a Claude subagent working on the P1 batch; the coordinating session reviewed the commit and test output before posting this report.</sub>
