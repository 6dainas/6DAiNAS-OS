package v1

import (
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
)

func TestDiskLockSetRejectsSecondHolder(t *testing.T) {
	locks := newDiskLockSet()

	unlock, ok := locks.tryLock("/dev/sdz")
	if !ok {
		t.Fatal("first tryLock failed on a free disk")
	}
	if _, ok := locks.tryLock("/dev/sdz"); ok {
		t.Fatal("second tryLock on the same disk succeeded")
	}
	if _, ok := locks.tryLock("/dev/../dev/sdz"); ok {
		t.Fatal("tryLock with an unclean path to the same disk succeeded")
	}
	other, ok := locks.tryLock("/dev/sdy")
	if !ok {
		t.Fatal("tryLock on a different disk failed")
	}
	other()

	unlock()
	unlock() // a second call must not release someone else's lock
	again, ok := locks.tryLock("/dev/sdz")
	if !ok {
		t.Fatal("tryLock after unlock failed")
	}
	unlock()
	if _, ok := locks.tryLock("/dev/sdz"); ok {
		t.Fatal("stale unlock released a lock it did not own")
	}
	again()
}

func TestDiskLockSetConcurrentHolders(t *testing.T) {
	locks := newDiskLockSet()
	const workers = 64
	var (
		wg      sync.WaitGroup
		holders atomic.Int32
		maxSeen atomic.Int32
	)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				unlock, ok := locks.tryLock("/dev/sdz")
				if !ok {
					continue
				}
				n := holders.Add(1)
				for {
					m := maxSeen.Load()
					if n <= m || maxSeen.CompareAndSwap(m, n) {
						break
					}
				}
				holders.Add(-1)
				unlock()
			}
		}()
	}
	wg.Wait()
	if m := maxSeen.Load(); m != 1 {
		t.Fatalf("saw %d simultaneous holders of one disk lock, want 1", m)
	}
}

// A partition and its parent disk share one lock, through the sysfs layout
// /sys/class/block/<part> -> ../../devices/.../block/<disk>/<part>.
func TestDiskKeyMapsPartitionToDisk(t *testing.T) {
	root := t.TempDir()
	devices := filepath.Join(root, "devices", "pci0000:00", "block", "sdz")
	if err := os.MkdirAll(filepath.Join(devices, "sdz1"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(devices, "sdz1", "partition"), []byte("1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	class := filepath.Join(root, "class", "block")
	if err := os.MkdirAll(class, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(devices, filepath.Join(class, "sdz")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(devices, "sdz1"), filepath.Join(class, "sdz1")); err != nil {
		t.Fatal(err)
	}

	old := sysClassBlock
	sysClassBlock = class
	t.Cleanup(func() { sysClassBlock = old })

	for path, want := range map[string]string{
		"/dev/sdz":     "/dev/sdz",
		"/dev/sdz1":    "/dev/sdz",
		"/dev/nothere": "/dev/nothere",
	} {
		if got := diskKey(path); got != want {
			t.Errorf("diskKey(%q) = %q, want %q", path, got, want)
		}
	}

	locks := newDiskLockSet()
	unlock, ok := locks.tryLock("/dev/sdz")
	if !ok {
		t.Fatal("tryLock on the disk failed")
	}
	defer unlock()
	if _, ok := locks.tryLock("/dev/sdz1"); ok {
		t.Fatal("a partition could be locked while its disk was busy")
	}
}
