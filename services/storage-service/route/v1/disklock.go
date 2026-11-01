package v1

import (
	"os"
	"path/filepath"
	"sync"
)

// diskLockSet records which disks have a destructive operation (format,
// repartition, unmount-and-forget) in progress. Handlers used to share a bare
// map with a check-then-set, so two concurrent requests could both see the
// disk as free and both run, or crash the service with a concurrent map
// write (#31).
type diskLockSet struct {
	mu   sync.Mutex
	busy map[string]struct{}
}

func newDiskLockSet() *diskLockSet {
	return &diskLockSet{busy: make(map[string]struct{})}
}

// diskLocks guards every storage handler that changes a disk.
var diskLocks = newDiskLockSet()

// tryLock marks the disk holding path as busy. It returns false when another
// operation already holds that disk. On success the caller must call the
// returned unlock function when it is done; calling it again is a no-op.
func (s *diskLockSet) tryLock(path string) (unlock func(), ok bool) {
	key := diskKey(path)

	s.mu.Lock()
	defer s.mu.Unlock()
	if _, held := s.busy[key]; held {
		return nil, false
	}
	s.busy[key] = struct{}{}

	var once sync.Once
	return func() {
		once.Do(func() {
			s.mu.Lock()
			delete(s.busy, key)
			s.mu.Unlock()
		})
	}, true
}

// sysClassBlock is where the kernel lists block devices. A variable so tests
// can point it at a fake tree.
var sysClassBlock = "/sys/class/block"

// diskKey maps a device path to the whole disk it lives on, so that a format
// of /dev/sdb1 and a repartition of /dev/sdb are treated as the same disk.
// When the device can't be resolved through sysfs (it doesn't exist yet, or
// this isn't Linux) the cleaned path itself is used.
func diskKey(path string) string {
	p := filepath.Clean(path)
	if resolved, err := filepath.EvalSymlinks(p); err == nil {
		p = resolved // e.g. /dev/disk/by-id/... -> /dev/sdb1
	}

	name := filepath.Base(p)
	entry := filepath.Join(sysClassBlock, name)
	if _, err := os.Stat(filepath.Join(entry, "partition")); err != nil {
		return p
	}
	// /sys/class/block/sdb1 -> ../../devices/.../block/sdb/sdb1
	target, err := filepath.EvalSymlinks(entry)
	if err != nil {
		return p
	}
	return filepath.Join(filepath.Dir(p), filepath.Base(filepath.Dir(target)))
}
