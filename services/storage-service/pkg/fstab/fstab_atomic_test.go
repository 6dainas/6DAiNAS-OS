package fstab

// Regression tests for #32. They use only the exported FStab methods and the
// path field, so they also run against the old implementation.

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
)

const baseFstab = "# /etc/fstab\nUUID=root\t/\text4\tdefaults\t0\t1\n"

func newTestFstab(t *testing.T, content string, mode os.FileMode) *FStab {
	t.Helper()
	path := filepath.Join(t.TempDir(), "fstab")
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
	return &FStab{path: path}
}

func readFstab(t *testing.T, f *FStab) string {
	t.Helper()
	b, err := os.ReadFile(f.path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// The old code opened <fstab>.casaos.new without O_TRUNC, so a stale, longer
// file from an earlier interrupted run left its tail in the new /etc/fstab.
func TestRemoveByMountPointIgnoresStaleTempFile(t *testing.T) {
	f := newTestFstab(t, baseFstab+"UUID=data\t/media/data\text4\tdefaults\t0\t0\n", 0o644)
	stale := strings.Repeat("UUID=stale\t/media/stale\text4\tdefaults\t0\t0\n", 20)
	if err := os.WriteFile(f.path+".casaos.new", []byte(stale), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := f.RemoveByMountPoint("/media/data", false); err != nil {
		t.Fatal(err)
	}

	if got := readFstab(t, f); got != baseFstab {
		t.Fatalf("fstab after remove =\n%s\nwant\n%s", got, baseFstab)
	}
}

// An fstab without a final newline must not get the new entry glued onto its
// last line.
func TestAddToFileWithoutTrailingNewline(t *testing.T) {
	f := newTestFstab(t, strings.TrimSuffix(baseFstab, "\n"), 0o644)

	if err := f.Add(Entry{Source: "UUID=data", MountPoint: "/media/data", FSType: "ext4", Options: "defaults"}, false); err != nil {
		t.Fatal(err)
	}

	entries, err := f.GetEntries()
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 || entries[0].MountPoint != "/" || entries[1].MountPoint != "/media/data" {
		t.Fatalf("entries after add = %+v\nfile:\n%s", entries, readFstab(t, f))
	}
}

func TestRewriteKeepsFileMode(t *testing.T) {
	f := newTestFstab(t, baseFstab+"UUID=data\t/media/data\text4\tdefaults\t0\t0\n", 0o640)

	if err := f.RemoveByMountPoint("/media/data", false); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(f.path)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o640 {
		t.Fatalf("fstab mode = %v after rewrite, want 0640", fi.Mode().Perm())
	}
}

// Concurrent adds and removes must neither lose entries nor corrupt the file.
func TestConcurrentAddAndRemoveKeepEveryChange(t *testing.T) {
	var initial strings.Builder
	initial.WriteString(baseFstab)
	for i := 0; i < 10; i++ {
		fmt.Fprintf(&initial, "UUID=old%d\t/media/old%d\text4\tdefaults\t0\t0\n", i, i)
	}
	f := newTestFstab(t, initial.String(), 0o644)

	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(2)
		go func(i int) {
			defer wg.Done()
			if err := f.RemoveByMountPoint(fmt.Sprintf("/media/old%d", i), false); err != nil {
				t.Errorf("remove: %v", err)
			}
		}(i)
		go func(i int) {
			defer wg.Done()
			e := Entry{Source: fmt.Sprintf("UUID=new%d", i), MountPoint: fmt.Sprintf("/media/new%d", i), FSType: "ext4", Options: "defaults"}
			if err := f.Add(e, false); err != nil {
				t.Errorf("add: %v", err)
			}
		}(i)
	}
	wg.Wait()

	entries, err := f.GetEntries()
	if err != nil {
		t.Fatalf("fstab no longer parses: %v\n%s", err, readFstab(t, f))
	}
	var got []string
	for _, e := range entries {
		got = append(got, e.MountPoint)
	}
	sort.Strings(got)
	want := []string{"/"}
	for i := 0; i < 10; i++ {
		want = append(want, fmt.Sprintf("/media/new%d", i))
	}
	sort.Strings(want)
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("mount points after concurrent edits:\n got  %v\n want %v\nfile:\n%s", got, want, readFstab(t, f))
	}
}
