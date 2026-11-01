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
