package recyclebin

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// newShare returns a shared folder that sambashare.ValidatePath accepts, so it
// can't be in /tmp, and a Bin for it.
func newShare(t *testing.T) (string, *Bin) {
	t.Helper()
	dir, err := os.MkdirTemp(".", ".recyclebin-test-")
	if err != nil {
		t.Fatal(err)
	}
	share, err := filepath.Abs(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(share) })
	if strings.HasPrefix(share, "/tmp/") || strings.HasPrefix(share, "/var/") || strings.HasPrefix(share, "/root/") {
		t.Skip("the checkout is in a folder that can't be shared")
	}
	return share, New(filepath.Join(t.TempDir(), "samba", "bin.json"), func() []string { return []string{share} })
}

func write(t *testing.T, content string, parts ...string) {
	t.Helper()
	p := filepath.Join(parts...)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o640); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, parts ...string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(parts...))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func exists(parts ...string) bool {
	_, err := os.Lstat(filepath.Join(parts...))
	return err == nil
}

func TestListAndRestore(t *testing.T) {
	share, bin := newShare(t)
	write(t, "one", share, DirName, "Trips/2026/plan.txt")
	write(t, "two", share, DirName, "Trips/2026/Copy #1 of plan.txt")

	listing, err := bin.List(1)
	if err != nil {
		t.Fatal(err)
	}
	if listing.Total != 2 || len(listing.Items) != 1 || listing.TotalSize != 6 || listing.RetentionDays != DefaultRetentionDays {
		t.Fatalf("unexpected listing %+v", listing)
	}
	original := filepath.Join(share, "Trips/2026/plan.txt")
	if item := listing.Items[0]; item.Name != "plan.txt" || item.Original != original {
		t.Fatalf("unexpected item %+v", item)
	}

	results, err := bin.Restore([]Ref{{share, "Trips/2026/plan.txt"}, {share, "Trips/2026/Copy #1 of plan.txt"}})
	if err != nil {
		t.Fatal(err)
	}
	second := filepath.Join(share, "Trips/2026/plan (2).txt")
	if results[0].Restored != original || results[1].Restored != second {
		t.Fatalf("unexpected results %+v", results)
	}
	if read(t, original) != "one" || read(t, second) != "two" {
		t.Fatal("restored files have the wrong content")
	}
	if info, _ := os.Stat(original); info.Mode().Perm() != 0o640 {
		t.Fatalf("mode changed to %v", info.Mode())
	}
	if info, _ := os.Stat(filepath.Join(share, "Trips")); info.Mode().Perm() != 0o775 {
		t.Fatalf("new folder has mode %v", info.Mode())
	}
}

func TestRestoreNeverOverwrites(t *testing.T) {
	share, bin := newShare(t)
	write(t, "old", share, DirName, "a.txt")
	write(t, "new", share, "a.txt")
	write(t, "x", share, DirName, "dir/b.txt")
	write(t, "a file now", share, "dir")

	results, err := bin.Restore([]Ref{{share, "a.txt"}, {share, "dir/b.txt"}})
	if err != nil {
		t.Fatal(err)
	}
	if read(t, share, "a.txt") != "new" || read(t, share, "a (2).txt") != "old" {
		t.Fatal("a file was overwritten")
	}
	if results[1].Error != ErrBlocked.Error() || !exists(share, DirName, "dir/b.txt") {
		t.Fatalf("expected the file to stay in the bin: %+v", results[1])
	}
}

func TestRefusesPathsOutsideTheBin(t *testing.T) {
	share, bin := newShare(t)
	outside := t.TempDir()
	write(t, "secret", outside, "secret.txt")
	write(t, "keep", share, "keep.txt")
	write(t, "x", share, DirName, "x.txt")
	if err := os.Symlink(outside, filepath.Join(share, DirName, "link")); err != nil {
		t.Fatal(err)
	}
	// Restoring through a folder replaced by a symlink must not leave the share.
	write(t, "y", share, DirName, "out/y.txt")
	if err := os.Symlink(outside, filepath.Join(share, "out")); err != nil {
		t.Fatal(err)
	}

	refs := []Ref{{share, "../keep.txt"}, {share, "/etc/passwd"}, {share, "."}, {share, ""}, {share, "link/secret.txt"}, {"/etc", "passwd"}, {outside, "secret.txt"}, {share, "out/y.txt"}}
	for name, run := range map[string]func([]Ref) ([]Result, error){"restore": bin.Restore, "delete": bin.Delete} {
		if name == "delete" {
			refs = refs[:len(refs)-1]
		}
		results, err := run(refs)
		if err != nil {
			t.Fatal(err)
		}
		for _, result := range results {
			if result.Error == "" {
				t.Errorf("%s of %+v should be refused", name, result.Ref)
			}
		}
	}
	if !exists(share, "keep.txt") || !exists(outside, "secret.txt") || exists(outside, "y.txt") {
		t.Fatal("a file outside the bin was changed")
	}
	if _, err := bin.Empty(); err != nil {
		t.Fatal(err)
	}
	if !exists(outside, "secret.txt") || exists(share, DirName, "link") {
		t.Fatal("emptying must remove the symlink, not what it points to")
	}
}

func TestBinThatIsASymlinkIsIgnored(t *testing.T) {
	share, bin := newShare(t)
	write(t, "keep", share, "Documents/keep.txt")
	if err := os.Symlink("Documents", filepath.Join(share, DirName)); err != nil {
		t.Fatal(err)
	}
	if _, err := bin.Empty(); err != nil {
		t.Fatal(err)
	}
	if !exists(share, "Documents/keep.txt") {
		t.Fatal("the symlink was followed")
	}
}

func TestPurge(t *testing.T) {
	share, bin := newShare(t)
	write(t, "x", share, DirName, "Trips/old.txt")
	// The original modification time says nothing about when it was deleted.
	long := time.Now().AddDate(-5, 0, 0)
	if err := os.Chtimes(filepath.Join(share, DirName, "Trips/old.txt"), long, long); err != nil {
		t.Fatal(err)
	}
	purge := func(days int) int {
		t.Helper()
		bin.now = func() time.Time { return time.Now().AddDate(0, 0, days) }
		removed, err := bin.Purge()
		if err != nil {
			t.Fatal(err)
		}
		return removed
	}

	if purge(0) != 0 || purge(DefaultRetentionDays-1) != 0 {
		t.Fatal("purged a file too early")
	}
	if err := bin.SetRetention(0); err != nil {
		t.Fatal(err)
	}
	if purge(1000) != 0 {
		t.Fatal("0 days must keep files")
	}
	if err := bin.SetRetention(7); err != nil {
		t.Fatal(err)
	}
	// Still cleared after sharing stopped.
	if err := bin.Remember([]string{share}); err != nil {
		t.Fatal(err)
	}
	bin.Shares = func() []string { return nil }
	if purge(8) != 1 || exists(share, DirName) {
		t.Fatal("the old file and its empty folders should be gone")
	}
}

func TestEmptyKeepsNewFolders(t *testing.T) {
	share, bin := newShare(t)
	write(t, "x", share, DirName, "Trips/a.txt")
	removed, err := bin.Empty()
	if err != nil || removed != 1 {
		t.Fatalf("removed %d, %v", removed, err)
	}
	// Samba may be about to move a file into it.
	if !exists(share, DirName, "Trips") {
		t.Fatal("a folder that was just used was removed")
	}
}

func TestUnreadableSettingsNeverPurge(t *testing.T) {
	share, bin := newShare(t)
	write(t, "x", share, DirName, "a.txt")
	write(t, "{broken", bin.StateFile)
	bin.now = func() time.Time { return time.Now().AddDate(1, 0, 0) }
	if _, err := bin.Purge(); err == nil || !exists(share, DirName, "a.txt") {
		t.Fatal("purge must stop when the retention time is unknown")
	}
	if err := bin.SetRetention(MaxRetentionDays + 1); err != ErrBadRetention {
		t.Fatalf("got %v", err)
	}
}
