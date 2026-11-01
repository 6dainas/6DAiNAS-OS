## ✅ Fixed — completion report

| | |
|---|---|
| **Status** | Completed (fix committed and pushed) |
| **Reported at** | 2026-11-01 21:09:10 UTC · 2026-11-02 02:39:10 IST |
| **Commit** | [`b0a3a14`](https://github.com/6dainas/6DAiNAS-OS/commit/b0a3a14cfb873fa9e553234b9309bdbd96d55d9e) (committed 2026-11-01T20:43:54+00:00) |
| **Branch** | [`fix/p1-backend-security`](https://github.com/6dainas/6DAiNAS-OS/tree/fix/p1-backend-security). Ships to users once merged into `main` and released. |

### What was wrong
When the NAS connected to a remote SMB server, it mounted each share at `"/mnt/" + host + "/" + share`. The share names came from the remote server. The mounts ran as root and were repeated at every boot (`route/v1/samba.go`, `route/init.go`). A hostile server could name a share `../../etc/cron.d` and get its files mounted over `/etc/cron.d`, which means code execution at every boot. The mount data was built as `username=%s,password=%s` (`service/connections.go`), so a comma in the password added mount options of the user's choosing. When the boot-time remount failed, it logged the whole connection struct, password included, and `/v1/sys/logs` serves those logs. The boot remount also ran `os.RemoveAll(/mnt/<host>)` right after an unmount whose result it ignored. If that unmount had failed, the files on the remote server would have been deleted.

### What changed
- `services/core-api/pkg/samba/mount.go` (new): `ValidateHost` (IP or DNS name), `ValidatePort`, `ValidateShareName` (one directory name: no `/` or `\`, not `.` or `..`, no control characters, no `$` admin shares), and `HostDir` and `ShareMountPoint`, which confirm with `filepath.Rel` that the result is a direct child of `/mnt` or `/mnt/<host>`. `MountOptions` rejects `,` and `=` in the username and doubles commas in the password, which the kernel cifs parser reads as a literal comma.
- `services/core-api/service/connections.go`: `MountSmaba` refuses any mount point except the one derived from a valid host and share. The new `MountShares` skips unsafe share names, quotes them in the log, and logs mount failures. The new `ConnectionLogFields` logs id, host, port and username, never the password.
- `services/core-api/route/v1/samba.go`: creating a connection validates host, port and credentials first and mounts through `MountShares`. The response no longer echoes the password. Deleting a connection only unmounts validated mount points and removes only empty directories.
- `services/core-api/route/init.go`: the boot remount skips connections with invalid hosts, logs without the password, and replaces `os.RemoveAll` with unmount plus a non-recursive `os.Remove`.
- Tests: `pkg/samba/mount_test.go`, including a parser that follows the kernel's `,,` rule and checks that no password adds an option. Also `service/connections_test.go`.
- About `credentials=`: that option belongs to the `mount.cifs` helper. This code calls `mount(2)` directly, which doesn't support it but also never puts the options on a command line. The comma escaping covers the injection that a credentials file would otherwise prevent.

### Proof
A full reproduction needs a hostile SMB server and a root `mount(2)`, which this sandbox can't provide. Instead, `before.txt` runs a probe on origin/main that evaluates main's own expressions from the cited lines: the remote share name `../../etc/cron.d` resolves to `/etc/cron.d`, the password `x,uid=0,file_mode=0777` adds `uid=0` and `file_mode=0777`, and main's real log call writes `"password":"hunter2-SMB-secret"`. `after.txt` shows the new tests passing: unsafe hosts and share names are rejected, the mount data parses back to exactly username and password, unsafe mount targets are refused before `mount(2)` runs, and the log fields contain no password.

### Still to verify on a device
- Connect to a real SMB server (Windows and Samba) with a password that contains commas. Confirm the shares mount at `/mnt/<host>/<share>`, survive a reboot, and unmount and disappear when the connection is deleted.
- A share whose name starts or ends with spaces, or contains unusual Unicode, is still accepted. Check that it mounts.
- The mount still doesn't pass `port=` to the kernel (existing behaviour; a non-445 port is only used to list shares).
- SMB passwords are still stored in plain text in the SQLite database. They are needed to remount at boot. Not changed here.

### Raw output
<details><summary>Before (on <code>main</code>)</summary>

```
# origin/main 91e4e1a: #22 cannot be reproduced end to end here (it needs a hostile SMB
# server and a root mount(2)). This probe runs on main and evaluates main's own expressions, copied from the
# lines named in each comment, plus main's real log call (route/init.go:87) through a zap JSON encoder.

$ (cd services/core-api && go test -v -run TestBefore22 ./pkg/samba/)
    zz_before22_probe_test.go:24: share "../../etc/cron.d" -> mount point "/mnt/192.168.1.5/../../etc/cron.d" (= "/etc/cron.d")
    zz_before22_probe_test.go:26: remote share name mounts over /etc/cron.d
--- FAIL: TestBefore22MountPointFromRemoteShareName (0.00s)
    zz_before22_probe_test.go:33: mount data: "username=bob,password=x,uid=0,file_mode=0777"
    zz_before22_probe_test.go:35: password added mount options: ["uid=0" "file_mode=0777"]
--- FAIL: TestBefore22PasswordCommaInjectsMountOptions (0.00s)
    zz_before22_probe_test.go:49: log line: {"level":"error","ts":1793565775.378488,"msg":"mount samba err","err":"dial tcp 192.168.1.5:445: i/o timeout","info":{"id":7,"Updated":0,"Created":0,"username":"bob","password":"hunter2-SMB-secret","host":"192.168.1.5","port":"445","status":"","directories":"","mount_point":""}}
    zz_before22_probe_test.go:51: the SMB password is written to the log
--- FAIL: TestBefore22MountErrorLogsThePassword (0.00s)
FAIL
FAIL	github.com/IceWhaleTech/CasaOS/pkg/samba	0.004s
FAIL
```
</details>

<details><summary>After (this fix)</summary>

```
# fix/p1-backend-security: #22 regression tests

$ (cd services/core-api && go test -v ./pkg/samba/)
--- PASS: TestShareMountPointRejectsUnsafeShareNames (0.00s)
--- PASS: TestHostDirRejectsUnsafeHosts (0.00s)
--- PASS: TestValidatePort (0.00s)
--- PASS: TestMountOptionsCannotInjectOptions (0.00s)
PASS
ok  	github.com/IceWhaleTech/CasaOS/pkg/samba	0.005s

$ (cd services/core-api && go test -v -run "TestConnectionLogFields|TestMountSmaba" ./service/)
--- PASS: TestConnectionLogFieldsOmitThePassword (0.00s)
--- PASS: TestMountSmabaRefusesUnsafeTargets (0.00s)
PASS
ok  	github.com/IceWhaleTech/CasaOS/service	0.009s

$ go vet ./route/... ./service/... ./pkg/samba/
service/notify.go:244:9: GetList passes lock by value: github.com/IceWhaleTech/CasaOS/service.notifyServer contains golang.org/x/sync/syncmap.Map contains sync.noCopy
service/notify.go:346:9: return copies lock value: golang.org/x/sync/syncmap.Map contains sync.noCopy
(only the known pre-existing notify.go copylocks warnings)
```
</details>

### 📸 Evidence: before → after

**Before — vulnerable (`main` @ `0bce40d`)**

![Issue #22 before the fix](https://github.com/6dainas/6DAiNAS-OS/blob/ec6c882d5fb481e61fdcb85d61fa8be952c6dae8/issue-22/before.png?raw=true)

**After — fixed (`fix/audit-p0`)**

![Issue #22 after the fix](https://github.com/6dainas/6DAiNAS-OS/blob/ec6c882d5fb481e61fdcb85d61fa8be952c6dae8/issue-22/after.png?raw=true)

<details><summary>Animated before → after (GIF)</summary>

![Issue #22 before and after](https://github.com/6dainas/6DAiNAS-OS/blob/ec6c882d5fb481e61fdcb85d61fa8be952c6dae8/issue-22/before-after.gif?raw=true)

</details>

<sub>Images are stored on the [`audit/evidence`](https://github.com/6dainas/6DAiNAS-OS/tree/ec6c882d5fb481e61fdcb85d61fa8be952c6dae8/issue-22) branch (commit `ec6c882`) and show real command output recorded while fixing this issue.</sub>

<sub>Engineering was done by a Claude subagent working on the P1 batch; the coordinating session reviewed the commit and test output before posting this report.</sub>
