## Summary
P1 backend stability and service-sandboxing fixes from the November 2026 audit. One commit per issue; each issue has a completion or progress report with before/after evidence.

| Issue | Status | Commit | Change |
|---|---|---|---|
| #31 | ✅ done | 048832a | Per-disk lock replaces the unlocked global `diskMap`; all four destructive storage handlers take it |
| #30 | ✅ done | 6f83f0b | Message-bus broker: no deadlock on unsubscribe, no silent drops, no concurrent map writes |
| #32 | ✅ done | a814eca | `platform.WriteFileAtomic` for every config save, smb.conf and `/etc/fstab`; fstab edits serialized |
| #33 | 🟡 partial | e3403b9 | Graceful SIGTERM shutdown (20 s) in all six services |
| #34 | ✅ done | d5685ef | Services keep re-registering routes and event types; no panic when the gateway starts later |
| #24 | 🟡 partial | 37515b6 | Bus socket moved to `/run/6dainas-os` (0660), rclone RC socket root-only, three units sandboxed (exposure 9.4 → 4.1–4.2) |

## ⚠️ Merging will close two issues that are only partly fixed
The commit messages for #33 and #24 say `Fixes #N`, so GitHub will close both issues when this lands on `main`. I'll reopen them with `status:in-review` after the merge. (PR #67 does the same for #25.)

## What's left on the partial issues
- **#33:** background jobs that handlers start with `context.Background()` aren't tracked or waited for on shutdown. These are compose install/update goroutines and core-api file copies.
- **#24:**
  - The services still run as root. The plan in the issue needs installer changes: a dedicated user, a group-readable service token, and file ownership.
  - rclone RC still runs with `--rc-no-auth`, because core-api calls `mount/mount` without credentials.

## Behaviour changes to know about
- **Background route registration:** services become ready before their gateway routes are registered. Registration retries in the background, and routes come back about 6 s after a gateway restart.
- **Bus socket path:** the bus socket is now `/run/6dainas-os/message-bus.sock`. Any external client hard-coded to `/tmp/message-bus.sock` breaks. In-repo, app-management was the only client, and it's updated. The prebuilt binaries tracked under `services/*/bin/` still use the old path; release builds compile fresh ones.
- **Shutdown:** stopping the bus now disconnects its websocket subscribers.
- **New env file permissions:** a newly created app-management global env file is 0600.

## Conflicts with the other P1 branches
- **`fix/p1-supply-chain`:** both branches touch `services/gateway/go.mod`. Once this PR is merged, the release workflow there no longer needs to skip `TestUpdateProgress` because of #30; it passed 100/100 runs with `-race`.
- **`fix/p1-backend-security`:** both branches edit `services/gateway/common/config.go`, in different hunks. Every `main.go` changed here, so later route or CORS wiring there will need a rebase.

## Verified
Verified on a clean checkout of `37515b6`:
- **Go:** every module builds and passes `go vet`. The only `go vet` warning is the existing core-api `notify.go` copylocks one (#54).
- **Tests:** the CI-style test loop passes for all 8 modules. It skips the known network and Docker tests, plus `TestPorts` and `TestCurrentArchitecture`.
- **Static checks:** `gofmt` is clean, `bash -n` passes, and the installer checksum test passes.
- **systemd units:** `systemd-analyze verify` passes for all 8. Offline exposure is 4.2 for the gateway and 4.1 for the bus and user-service; the root units drop from 9.4 to 9.3.

## To check on a device
- After `systemctl daemon-reload` and restarting all services:
  - the UI loads on port 80, and changing the port still saves;
  - login and avatar upload work;
  - live events still reach the UI.
- `/run/6dainas-os/message-bus.sock` is `srw-rw----`, and `/tmp/message-bus.sock` doesn't exist. App install progress still shows.
- Cloud drives: add a remote, mount, browse, unmount.
- Disks, Samba and Docker apps behave as before.
- `/etc/fstab` survives a power cut during a mount change.
- First boot on a fresh install, with the bus starting before the gateway.

🤖 Generated with [Claude Code](https://claude.com/claude-code)

https://claude.ai/code/session_013a8usPZvrZ6MD6Xc6hdxgb
