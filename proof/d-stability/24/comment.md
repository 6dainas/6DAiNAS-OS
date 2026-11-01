## 🟡 Partly fixed — progress report

| | |
|---|---|
| **Status** | **Partial**: the parts that can be verified here are done; see what remains below. The issue stays open. |
| **Reported at** | 2026-11-01 21:16:31 UTC · 2026-11-02 02:46:31 IST |
| **Commit** | [`37515b6`](https://github.com/6dainas/6DAiNAS-OS/commit/37515b63b21d0d1b5f665922d0017232d47d112a) (committed 2026-11-01T21:09:07+00:00) |
| **Branch** | [`fix/p1-stability`](https://github.com/6dainas/6DAiNAS-OS/tree/fix/p1-stability). Ships to users once merged into `main` and released. |

## #24 [SEC-21] Run services as non-root with systemd sandboxing; secure rclone and the bus socket

### What was wrong
- All service units ran as unconfined root, with no `NoNewPrivileges`, `ProtectSystem`, `PrivateTmp` or capability limits. `systemd-analyze security` rated every unit 9.4 UNSAFE.
- rclone ran `rcd --rc-no-auth --rc-allow-origin "*"`. Its socket sat in a directory made with a plain `mkdir -p`, and a stale socket was removed with `rm -f`.
- The message bus listened on the fixed path `/tmp/message-bus.sock` (mode 0755 from the umask). The bus trusts connections on that socket without authentication, and any local user can create the path in `/tmp` first. Its one in-repo client, app-management, reached it through CasaOS-Common's `PublishEventInSocket`, which hard-codes the `/tmp` path.

### What changed
- `pkg/platform/unixsocket.go` (new): `MessageBusSocketName` and `ListenUnixSocket(path, mode)`. It removes a stale socket but refuses to delete any other kind of file, listens, and sets the mode.
- `services/message-bus/main.go`: the bus listens on `<RuntimePath>/message-bus.sock`, which is `/run/6dainas-os/message-bus.sock`, with mode 0660.
- `services/app-management/service/event_socket.go` (new) and `service.go`:
  - an in-repo `publishEventInSocket` replaces CasaOS-Common's `/tmp` one and uses the new path;
  - the response body is now closed;
  - the HTTP fallback is unchanged.
- `services/core-api/build/sysroot/usr/lib/systemd/system/rclone.service`:
  - `RuntimeDirectory=rclone` with `RuntimeDirectoryMode=0700`, so only root can reach the RC socket, and systemd removes it and any stale socket on stop;
  - the `mkdir`/`rm` `ExecStartPre` lines are dropped;
  - `--rc-allow-origin "*"` is dropped;
  - `--rc-no-auth` is kept (see below).
- `6dainas-gateway.service`, `6dainas-message-bus.service` and `6dainas-user-service.service`:
  - `NoNewPrivileges`;
  - `CapabilityBoundingSet` with file capabilities only, plus `CAP_NET_BIND_SERVICE` for the gateway;
  - `ProtectSystem=full` with `ReadWritePaths=-/etc/6dainas-os` (they write their config there), and `ProtectHome=read-only`;
  - `PrivateTmp` and `PrivateDevices`;
  - `ProtectKernelTunables`, `ProtectKernelModules`, `ProtectKernelLogs`, `ProtectControlGroups`, `ProtectClock` and `ProtectHostname`;
  - `RestrictNamespaces`, `RestrictRealtime`, `RestrictSUIDSGID`, `LockPersonality`, `MemoryDenyWriteExecute` and `RestrictAddressFamilies`.

  `SystemCallArchitectures=native` is left out on purpose: the 32-bit ARM build also runs on 64-bit kernels (Raspberry Pi OS 32-bit userland), where it would block every syscall.
- `6dainas.service` (core-api), `6dainas-local-storage.service`, `6dainas-local-storage-first.service`, `6dainas-app-management.service` and `rclone.service` get only `LockPersonality` and `RestrictRealtime`. These services mount disks, manage Samba or drive Docker as root. Any directive that creates a private mount namespace (`PrivateTmp`, `ProtectSystem`, `ProtectHome`, `PrivateDevices`, `ReadWritePaths`, ...) would hide their mounts from the host, so none is used. The unit comments say why.
- Tests:
  - `pkg/platform/unixsocket_test.go`: mode 0660, stale-socket replacement, refusing to delete a regular file;
  - `services/app-management/service/event_socket_test.go`: publishing goes to the runtime-dir socket.

### Proof
- `before.txt` (origin/main):
  - every unit scores **9.4 UNSAFE**;
  - the real message-bus binary listens on `/tmp/message-bus.sock` with `srwxr-xr-x`, and the socket is left behind after stop;
  - the rclone unit has `--rc-no-auth --rc-allow-origin "*"`.
- `after.txt`:
  - `systemd-analyze verify` passes for all 8 units (temp root, stub binaries, host targets copied in);
  - `systemd-analyze security --offline`: gateway **4.2 OK**, message-bus **4.1 OK**, user-service **4.1 OK**, and the five root-only units 9.3 (from 9.4);
  - the real binaries: no `/tmp/message-bus.sock`; `run/message-bus.sock` is `srw-rw---- root root`; a publish over it returns HTTP 200; the socket is removed on stop;
  - the new unit tests pass with `-race`, and `go build` and `go vet` are clean.

### Status: partial
Done-when items:
- [ ] **gateway, message-bus and user-service run as non-root.** Not done.
- [ ] **rclone RC requires auth.** Not done. The RC socket is root-only, the alternative named in the issue's Fix, but `--rc-no-auth` stays.
- [x] **The `systemd-analyze security` score improves for each unit.** Done: 9.4 drops to 4.1–4.2 for the three non-mounting services and to 9.3 for the rest.

Plan for running the three as a dedicated user. It touches the installer and the #4 token, which is why it wasn't done here:
1. **Installer / setup scripts:** create the system user and group `6dainas` (`useradd --system --no-create-home --shell /usr/sbin/nologin`). Add it to no other groups. Do the same in each service's `build/scripts/setup` and in `installer/install.sh`, which the installer agent owns.
2. **Runtime directory:** ship `/usr/lib/tmpfiles.d/6dainas-os.conf` with `d /run/6dainas-os 0770 root 6dainas -`, or give each unit `RuntimeDirectory=6dainas-os` and `RuntimeDirectoryPreserve=yes`. The three services write `*.url`, `*.pid`, `routes.json` and the message-bus socket there.
3. **Service token (#4):** `pkg/platform/servicetoken.go` creates the token as root-only 0600. Create it 0640 with group `6dainas` instead, so non-root services can read it. Make sure the CLI (root) and the root services still can.
4. **Ownership:** the gateway writes `gateway.ini` and `routes.json`, the bus `message-bus.db` (runtime and `<DBPath>/db`), and user-service `user.db` and `/var/lib/6dainas-os/<uid>/` (avatars, custom files).
   - Move these to `/var/lib/6dainas-os/{gateway,message-bus,user-service}`, or `chown` the existing files in a migration script.
   - The configs in `/etc/6dainas-os` need group write for gateway and user-service.
   - Log files in `/var/log/6dainas-os` need group write.
5. **Units:**
   - gateway: `User=6dainas`, `AmbientCapabilities=CAP_NET_BIND_SERVICE`, `CapabilityBoundingSet=CAP_NET_BIND_SERVICE`;
   - message-bus and user-service: `User=6dainas`, `CapabilityBoundingSet=` (empty).
   - Make the bus socket `0660 root:6dainas`, so app-management (root) can still connect.
6. **app-management in the `docker` group:** it creates app data with root ownership and manages Samba-visible paths. Moving it needs its own audit of every file path it touches.
7. **rclone credentials:**
   - the installer writes `/etc/6dainas-os/rclone-rc.pass` (0600 root) with a random secret;
   - the unit passes it through `--rc-user` and `--rc-htpasswd`, or the `RCLONE_RC_USER` and `RCLONE_RC_PASS` environment variables (not argv, which other users can read);
   - core-api's `pkg/utils/httper/drive.go` sends it with `SetBasicAuth`;
   - drop `--rc-no-auth`;
   - test against the rclone version that ships, which isn't available here.

### Still to verify on a device
- After installing the new units: `systemctl daemon-reload`, restart all services, then:
  - the UI loads (gateway on port 80 with the bounding set);
  - the port change works (`gateway.ini` is still writable under `ProtectSystem=full`);
  - login and avatar upload work (user-service);
  - events still reach the UI (message bus).
- `ls -l /run/6dainas-os/message-bus.sock` should show `srw-rw---- root root`, and `/tmp/message-bus.sock` should not exist. App install progress should still show, through the socket path from app-management.
- Cloud drives (rclone): add a remote, mount, browse, unmount. `/run/rclone` should be `drwx------ root`.
- Disks, Samba and Docker apps should behave exactly as before, since those units only gained `LockPersonality` and `RestrictRealtime`.
- `systemd-analyze security 6dainas-gateway` on the device should match about 4.2.
- Known leftovers:
  - `services/*/bin/` contains old prebuilt binaries tracked in git, which still reference `/tmp/message-bus.sock`. Release builds compile fresh binaries.
  - The `*.service.buildroot` unit variants (legacy `casaos-*` binary names) were not changed.

### Raw output
<details><summary>Before (on <code>main</code>)</summary>

```
$ bash verify_units.sh services   # unit files from origin/main 91e4e1a, temp root with stub binaries
## systemd-analyze verify (stub binaries in a temp root)
6dainas-app-management.service: ok
6dainas-gateway.service: ok
6dainas-local-storage-first.service: ok
6dainas-local-storage.service: ok
6dainas-message-bus.service: ok
6dainas-user-service.service: ok
6dainas.service: ok
rclone.service: ok

## systemd-analyze security --offline=yes (overall exposure; lower is better)
6dainas-app-management.service           9.4 UNSAFE :-{
6dainas-gateway.service                  9.4 UNSAFE :-{
6dainas-local-storage-first.service      9.4 UNSAFE :-{
6dainas-local-storage.service            9.4 UNSAFE :-{
6dainas-message-bus.service              9.4 UNSAFE :-{
6dainas-user-service.service             9.4 UNSAFE :-{
6dainas.service                          9.4 UNSAFE :-{
rclone.service                           9.4 UNSAFE :-{

$ bash socket_demo.sh   # real gateway + message-bus binaries from origin/main
== before (origin/main 91e4e1a) ==
socket /tmp/message-bus.sock: srwxr-xr-x owner=root group=root
socket <runtime-root>/run/message-bus.sock: absent
publish over the socket: HTTP 200
after stop: /tmp/message-bus.sock left behind (srwxr-xr-x root, checked with ls; the bus dies on SIGTERM)

$ grep -n "rc-no-auth|mkdir -p /var/run/rclone" services/core-api/build/sysroot/usr/lib/systemd/system/rclone.service   # origin/main
5:ExecStartPre=/usr/bin/mkdir -p /var/run/rclone 
7:ExecStart=/usr/bin/rclone rcd --rc-addr unix:///var/run/rclone/rclone.sock --rc-no-auth --rc-allow-origin "*"
```
</details>

<details><summary>After (this fix)</summary>

```
$ bash verify_units.sh services   # fix/p1-stability
## systemd-analyze verify (stub binaries in a temp root)
6dainas-app-management.service: ok
6dainas-gateway.service: ok
6dainas-local-storage-first.service: ok
6dainas-local-storage.service: ok
6dainas-message-bus.service: ok
6dainas-user-service.service: ok
6dainas.service: ok
rclone.service: ok

## systemd-analyze security --offline=yes (overall exposure; lower is better)
6dainas-app-management.service           9.3 UNSAFE :-{
6dainas-gateway.service                  4.2 OK :-)
6dainas-local-storage-first.service      9.3 UNSAFE :-{
6dainas-local-storage.service            9.3 UNSAFE :-{
6dainas-message-bus.service              4.1 OK :-)
6dainas-user-service.service             4.1 OK :-)
6dainas.service                          9.3 UNSAFE :-{
rclone.service                           9.3 UNSAFE :-{

$ bash socket_demo.sh   # binaries from fix/p1-stability
== after (fix/p1-stability) ==
socket /tmp/message-bus.sock: absent
socket <runtime-root>/run/message-bus.sock: srw-rw---- owner=root group=root
publish over the socket: HTTP 200
after stop: runtime socket removed

$ cd pkg/platform && go test -race -count=1 -v -run "UnixSocket|MessageBusSocket" .
=== RUN   TestListenUnixSocketSetsModeAndReplacesStaleSocket
--- PASS: TestListenUnixSocketSetsModeAndReplacesStaleSocket (0.00s)
=== RUN   TestListenUnixSocketRefusesToDeleteOtherFiles
--- PASS: TestListenUnixSocketRefusesToDeleteOtherFiles (0.00s)
=== RUN   TestMessageBusSocketIsInRuntimeDir
--- PASS: TestMessageBusSocketIsInRuntimeDir (0.00s)
ok  	github.com/6dainas/6DAiNAS-OS/pkg/platform	1.023s

$ cd services/app-management && go test -race -count=1 -v -run TestPublishEventInSocket ./service/
=== RUN   TestPublishEventInSocketUsesRuntimeDirSocket
--- PASS: TestPublishEventInSocketUsesRuntimeDirSocket (0.01s)
ok  	github.com/IceWhaleTech/CasaOS-AppManagement/service	1.119s

$ build / vet
message-bus: go build ./... && go vet . ok
app-management: go build ./... && go vet ./service/ ok
pkg/platform: go vet ./... ok; gofmt -l clean
```
</details>

### 📸 Evidence: before → after

**Before — vulnerable (`main` @ `91e4e1a`)**

![Issue #24 before the fix](https://github.com/6dainas/6DAiNAS-OS/blob/c1ba46e3255ed4ac81c9b5cc72142f31b1810fd3/issue-24/before.png?raw=true)

**After — partly fixed (`fix/p1-stability` @ `37515b6`)**

![Issue #24 after the fix](https://github.com/6dainas/6DAiNAS-OS/blob/c1ba46e3255ed4ac81c9b5cc72142f31b1810fd3/issue-24/after.png?raw=true)

<details><summary>Animated before → after (GIF)</summary>

![Issue #24 before and after](https://github.com/6dainas/6DAiNAS-OS/blob/c1ba46e3255ed4ac81c9b5cc72142f31b1810fd3/issue-24/before-after.gif?raw=true)

</details>

<sub>Images are stored on the [`audit/evidence`](https://github.com/6dainas/6DAiNAS-OS/tree/c1ba46e3255ed4ac81c9b5cc72142f31b1810fd3/issue-24) branch (commit `c1ba46e`) and show real command output recorded while fixing this issue.</sub>

<sub>Engineering was done by a Claude subagent working on the P1 batch; the coordinating session reviewed the commit and test output before posting this report.</sub>
