## ✅ Fixed — completion report

| | |
|---|---|
| **Status** | Completed (fix committed and pushed) |
| **Reported at** | 2026-11-01 20:33:34 UTC · 2026-11-02 02:03:34 IST |
| **Commit** | [`048832a`](https://github.com/6dainas/6DAiNAS-OS/commit/048832a6ea18260d7af90b40065c5b00e0961c0e) (committed 2026-11-01T20:11:52+00:00) |
| **Branch** | [`fix/p1-stability`](https://github.com/6dainas/6DAiNAS-OS/tree/fix/p1-stability). Ships to users once merged into `main` and released. |

## #31 [REL-11] Storage disk-busy lock is an unlocked map

### What was wrong
storage-service marked a disk "busy" in a plain global `map[string]string` (`route/v1/disk.go:22`). Every handler did an unlocked check-then-set (`if _, ok := diskMap[path]; ok {...}; diskMap[path] = "busying"`), so two concurrent format or partition requests for the same disk could both pass the check and both run their destructive operation. Concurrent requests could also crash the whole service with `fatal error: concurrent map writes`. `DeleteStorage` and `DeleteDisksUmount` only checked the map and never marked the disk busy, so an unmount could run during a format. The map was keyed by the raw path, so `/dev/sdb1` and `/dev/sdb` counted as different disks.

### What changed
- `services/storage-service/route/v1/disklock.go` (new): `diskLockSet` is a mutex-protected set. `tryLock(path)` checks and sets in one locked step and returns an idempotent `unlock`. `diskKey` resolves a partition to its whole disk through `/sys/class/block/<part>` (for example `/dev/sdb1` resolves to `/dev/sdb`). If a path can't be resolved, the cleaned path is used as the key.
- `services/storage-service/route/v1/storage.go`: `PostAddStorage`, `PutFormatStorage` and `DeleteStorage` take the lock for the whole operation with `defer unlock()`. The manual `delete(diskMap, path)` calls are gone.
- `services/storage-service/route/v1/disk.go`: the global `diskMap` is removed. `DeleteDisksUmount` now takes the lock instead of only checking it.
- Tests:
  - `route/v1/storage_concurrency_test.go` drives the real `PutFormatStorage` handler with 16 concurrent requests against a fake `DiskService` whose `FormatDisk` blocks.
  - `route/v1/disklock_test.go` covers the lock semantics, 64 concurrent goroutines contending for one lock, and partition-to-disk resolution on a fake sysfs tree.

### Proof
- `before.txt`: on origin/main the handler regression test fails under `-race` with `WARNING: DATA RACE` (a read at `storage.go:318` racing a write at `storage.go:322`). Without `-race`, `-count=500` crashed with `fatal error: concurrent map writes` at `storage.go:322` on the third attempt.
- `after.txt`:
  - all four tests pass with `-race -v`;
  - the handler test passes `-race -count=200` and `-count=2000` (each run sees exactly one `FormatDisk` call and 15 `DISK_BUSYING` responses);
  - `go vet` and `gofmt` are clean.

### Still to verify on a device
- Two browser tabs formatting the same disk at once: the second should get "disk busy" (code 40003) and only one `mkfs` should run.
- Formatting `/dev/sdX1` while "add storage with format" runs on `/dev/sdX` should be rejected as busy. This relies on the real `/sys/class/block` layout, which the test only fakes.
- Known limitation, not changed here: `PutFormatStorage` waits for the new UUID with an unbounded `for diskInfo.UUID == currentDisk.UUID` loop. If the UUID never changes, the request hangs and the disk stays locked until the service restarts. Before this change the old map entry stayed stuck the same way.

### Raw output
<details><summary>Before (on <code>main</code>)</summary>

```
$ cd services/storage-service && go test -race -count=1 -v -run TestPutFormatStorageRejectsConcurrentFormatOfSameDisk ./route/v1/   # on origin/main 91e4e1a
=== RUN   TestPutFormatStorageRejectsConcurrentFormatOfSameDisk
==================
WARNING: DATA RACE
Read at 0x00c0007d18f0 by goroutine 30:
  runtime.mapaccess2_faststr()
      /usr/local/go1.24.7/src/internal/runtime/maps/runtime_faststr_swiss.go:162 +0x0
  github.com/IceWhaleTech/CasaOS-LocalStorage/route/v1.PutFormatStorage()
      /tmp/claude-0/-home-user-6dainas-os/ee49e82d-2a74-5516-84f6-473234a9d9c4/scratchpad/main-wt/services/storage-service/route/v1/storage.go:318 +0x4f5
  github.com/IceWhaleTech/CasaOS-LocalStorage/route/v1.callPutFormatStorage()
      /tmp/claude-0/-home-user-6dainas-os/ee49e82d-2a74-5516-84f6-473234a9d9c4/scratchpad/main-wt/services/storage-service/route/v1/storage_concurrency_test.go:67 +0x806
  github.com/IceWhaleTech/CasaOS-LocalStorage/route/v1.TestPutFormatStorageRejectsConcurrentFormatOfSameDisk.func2()
      /tmp/claude-0/-home-user-6dainas-os/ee49e82d-2a74-5516-84f6-473234a9d9c4/scratchpad/main-wt/services/storage-service/route/v1/storage_concurrency_test.go:98 +0xdc

Previous write at 0x00c0007d18f0 by goroutine 37:
  runtime.mapassign_faststr()
      /usr/local/go1.24.7/src/internal/runtime/maps/runtime_faststr_swiss.go:263 +0x0
  github.com/IceWhaleTech/CasaOS-LocalStorage/route/v1.PutFormatStorage()
      /tmp/claude-0/-home-user-6dainas-os/ee49e82d-2a74-5516-84f6-473234a9d9c4/scratchpad/main-wt/services/storage-service/route/v1/storage.go:322 +0x6a7
  github.com/IceWhaleTech/CasaOS-LocalStorage/route/v1.callPutFormatStorage()
      /tmp/claude-0/-home-user-6dainas-os/ee49e82d-2a74-5516-84f6-473234a9d9c4/scratchpad/main-wt/services/storage-service/route/v1/storage_concurrency_test.go:67 +0x806
  github.com/IceWhaleTech/CasaOS-LocalStorage/route/v1.TestPutFormatStorageRejectsConcurrentFormatOfSameDisk.func2()
      /tmp/claude-0/-home-user-6dainas-os/ee49e82d-2a74-5516-84f6-473234a9d9c4/scratchpad/main-wt/services/storage-service/route/v1/storage_concurrency_test.go:98 +0xdc

Goroutine 30 (running) created at:
  github.com/IceWhaleTech/CasaOS-LocalStorage/route/v1.TestPutFormatStorageRejectsConcurrentFormatOfSameDisk()
      /tmp/claude-0/-home-user-6dainas-os/ee49e82d-2a74-5516-84f6-473234a9d9c4/scratchpad/main-wt/services/storage-service/route/v1/storage_concurrency_test.go:95 +0x371
  testing.tRunner()
      /usr/local/go1.24.7/src/testing/testing.go:1792 +0x225
  testing.(*T).Run.gowrap1()
      /usr/local/go1.24.7/src/testing/testing.go:1851 +0x44

Goroutine 37 (running) created at:
  github.com/IceWhaleTech/CasaOS-LocalStorage/route/v1.TestPutFormatStorageRejectsConcurrentFormatOfSameDisk()
      /tmp/claude-0/-home-user-6dainas-os/ee49e82d-2a74-5516-84f6-473234a9d9c4/scratchpad/main-wt/services/storage-service/route/v1/storage_concurrency_test.go:95 +0x371
  testing.tRunner()
      /usr/local/go1.24.7/src/testing/testing.go:1792 +0x225
  testing.(*T).Run.gowrap1()
      /usr/local/go1.24.7/src/testing/testing.go:1851 +0x44
==================
==================
WARNING: DATA RACE
Read at 0x00c0006c59f8 by goroutine 28:
  github.com/IceWhaleTech/CasaOS-LocalStorage/route/v1.PutFormatStorage()
      /tmp/claude-0/-home-user-6dainas-os/ee49e82d-2a74-5516-84f6-473234a9d9c4/scratchpad/main-wt/services/storage-service/route/v1/storage.go:318 +0x504
  github.com/IceWhaleTech/CasaOS-LocalStorage/route/v1.callPutFormatStorage()
      /tmp/claude-0/-home-user-6dainas-os/ee49e82d-2a74-5516-84f6-473234a9d9c4/scratchpad/main-wt/services/storage-service/route/v1/storage_concurrency_test.go:67 +0x806
  github.com/IceWhaleTech/CasaOS-LocalStorage/route/v1.TestPutFormatStorageRejectsConcurrentFormatOfSameDisk.func2()
      /tmp/claude-0/-home-user-6dainas-os/ee49e82d-2a74-5516-84f6-473234a9d9c4/scratchpad/main-wt/services/storage-service/route/v1/storage_concurrency_test.go:98 +0xdc

Previous write at 0x00c0006c59f8 by goroutine 37:
  github.com/IceWhaleTech/CasaOS-LocalStorage/route/v1.PutFormatStorage()
      /tmp/claude-0/-home-user-6dainas-os/ee49e82d-2a74-5516-84f6-473234a9d9c4/scratchpad/main-wt/services/storage-service/route/v1/storage.go:322 +0x6b6
  github.com/IceWhaleTech/CasaOS-LocalStorage/route/v1.callPutFormatStorage()
      /tmp/claude-0/-home-user-6dainas-os/ee49e82d-2a74-5516-84f6-473234a9d9c4/scratchpad/main-wt/services/storage-service/route/v1/storage_concurrency_test.go:67 +0x806
  github.com/IceWhaleTech/CasaOS-LocalStorage/route/v1.TestPutFormatStorageRejectsConcurrentFormatOfSameDisk.func2()
      /tmp/claude-0/-home-user-6dainas-os/ee49e82d-2a74-5516-84f6-473234a9d9c4/scratchpad/main-wt/services/storage-service/route/v1/storage_concurrency_test.go:98 +0xdc

Goroutine 28 (running) created at:
  github.com/IceWhaleTech/CasaOS-LocalStorage/route/v1.TestPutFormatStorageRejectsConcurrentFormatOfSameDisk()
… (39 more lines)
```
</details>

<details><summary>After (this fix)</summary>

```
$ cd services/storage-service && go test -race -count=1 -v ./route/v1/
=== RUN   TestDiskLockSetRejectsSecondHolder
--- PASS: TestDiskLockSetRejectsSecondHolder (0.00s)
=== RUN   TestDiskLockSetConcurrentHolders
--- PASS: TestDiskLockSetConcurrentHolders (0.13s)
=== RUN   TestDiskKeyMapsPartitionToDisk
--- PASS: TestDiskKeyMapsPartitionToDisk (0.05s)
=== RUN   TestPutFormatStorageRejectsConcurrentFormatOfSameDisk
--- PASS: TestPutFormatStorageRejectsConcurrentFormatOfSameDisk (0.01s)
PASS
ok  	github.com/IceWhaleTech/CasaOS-LocalStorage/route/v1	1.287s

$ go test -race -count=200 -run TestPutFormatStorageRejectsConcurrentFormatOfSameDisk ./route/v1/
ok  	github.com/IceWhaleTech/CasaOS-LocalStorage/route/v1	2.368s

$ go test -count=2000 -run TestPutFormatStorageRejectsConcurrentFormatOfSameDisk ./route/v1/
ok  	github.com/IceWhaleTech/CasaOS-LocalStorage/route/v1	11.913s

$ go vet ./route/v1/ && gofmt -l route/v1
vet: ok, gofmt: clean
```
</details>

### 📸 Evidence: before → after

**Before — vulnerable (`main` @ `0bce40d`)**

![Issue #31 before the fix](https://github.com/6dainas/6DAiNAS-OS/blob/fd56e9fc1259958e214b392fa0054e9b33c3e469/issue-31/before.png?raw=true)

**After — fixed (`fix/audit-p0`)**

![Issue #31 after the fix](https://github.com/6dainas/6DAiNAS-OS/blob/fd56e9fc1259958e214b392fa0054e9b33c3e469/issue-31/after.png?raw=true)

<details><summary>Animated before → after (GIF)</summary>

![Issue #31 before and after](https://github.com/6dainas/6DAiNAS-OS/blob/fd56e9fc1259958e214b392fa0054e9b33c3e469/issue-31/before-after.gif?raw=true)

</details>

<sub>Images are stored on the [`audit/evidence`](https://github.com/6dainas/6DAiNAS-OS/tree/fd56e9fc1259958e214b392fa0054e9b33c3e469/issue-31) branch (commit `fd56e9f`) and show real command output recorded while fixing this issue.</sub>

<sub>Engineering was done by a Claude subagent working on the P1 batch; the coordinating session reviewed the commit and test output before posting this report.</sub>
