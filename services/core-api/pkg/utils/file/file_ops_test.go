package file

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

func write(t *testing.T, path, body string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o640); err != nil {
		t.Fatal(err)
	}
	return path
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestSpliceFilesJoinsThePartsInOrder(t *testing.T) {
	dir := t.TempDir()
	want := ""
	for i := 1; i <= 11; i++ { // 10 must come after 9, not after 1
		part := "part " + strconv.Itoa(i) + "\n"
		write(t, filepath.Join(dir, strconv.Itoa(i)), part)
		want += part
	}
	target := write(t, filepath.Join(t.TempDir(), "movie.mkv"), "an older, much longer file "+want)
	if err := SpliceFiles(dir, target, 11, 1); err != nil {
		t.Fatal(err)
	}
	if got := read(t, target); got != want {
		t.Errorf("got %q", got)
	}
	if err := SpliceFiles(dir, target, 12, 1); err == nil {
		t.Error("a missing part was not reported")
	}
}

// The parts of an upload are deleted once it is put together, so a disk that
// fills up while doing so has to be an error.
func TestAFullDiskIsReported(t *testing.T) {
	if _, err := os.Stat("/dev/full"); err != nil {
		t.Skip("needs /dev/full")
	}
	dir := t.TempDir()
	write(t, filepath.Join(dir, "1"), "data")
	if err := SpliceFiles(dir, "/dev/full", 1, 1); err == nil {
		t.Error("SpliceFiles reported success")
	}
}

func TestCopyFile(t *testing.T) {
	src, dst := write(t, filepath.Join(t.TempDir(), "a.txt"), "new"), t.TempDir()
	target := write(t, filepath.Join(dst, "a.txt"), "old")
	if err := CopyFile(src, dst, "skip"); err != nil || read(t, target) != "old" {
		t.Errorf("skip: %v, %q", err, read(t, target))
	}
	if err := CopyFile(src, dst, "overwrite"); err != nil || read(t, target) != "new" {
		t.Errorf("overwrite: %v, %q", err, read(t, target))
	}
	if fi, _ := os.Stat(target); fi.Mode().Perm() != 0o640 {
		t.Errorf("mode = %v, want that of the source", fi.Mode().Perm())
	}
	if err := CopyDir(filepath.Join(dst, "missing"), dst, ""); err == nil {
		t.Error("copying a missing file succeeded")
	}
}

func TestSizes(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "a"), "123")
	write(t, filepath.Join(dir, "sub", "b"), "4567")
	if size, err := GetFileOrDirSize(dir); err != nil || size != 7 {
		t.Errorf("folder size = %d, %v; want 7", size, err)
	}
	// A folder that disappears meanwhile used to crash the service.
	if size, err := DirSizeB(filepath.Join(dir, "gone")); err != nil || size != 0 {
		t.Errorf("missing folder: %d, %v", size, err)
	}
}

func TestGetNoDuplicateFileName(t *testing.T) {
	dir := t.TempDir()
	path := write(t, filepath.Join(dir, "a.txt"), "")
	if got := GetNoDuplicateFileName(path); got != filepath.Join(dir, "a(1).txt") {
		t.Errorf("got %s", got)
	}
}
