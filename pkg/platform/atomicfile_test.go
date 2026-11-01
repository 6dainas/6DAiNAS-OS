package platform

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func assertNoTempFiles(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.Contains(e.Name(), ".tmp-") {
			t.Errorf("temporary file left behind: %s", e.Name())
		}
	}
}

func TestWriteFileAtomicCreatesWithPerm(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "new.conf")

	if err := WriteFileAtomic(path, []byte("a=1\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, path); got != "a=1\n" {
		t.Fatalf("content = %q", got)
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o640 {
		t.Fatalf("mode = %v, want 0640", fi.Mode().Perm())
	}
	assertNoTempFiles(t, dir)
}

func TestWriteFileAtomicKeepsExistingMode(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "fstab")
	if err := os.WriteFile(path, []byte("old\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o604); err != nil { // not a umask default
		t.Fatal(err)
	}

	if err := WriteFileAtomic(path, []byte("new\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o604 {
		t.Fatalf("mode = %v, want the existing 0604", fi.Mode().Perm())
	}
	if got := readFile(t, path); got != "new\n" {
		t.Fatalf("content = %q", got)
	}
}

// Fault injection: the writer fails part-way, as a full disk or a crash
// would. The original file must be untouched and no temp file left.
func TestWriteFileAtomicFailureMidWriteKeepsOldFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "service.conf")
	const old = "[common]\nRuntimePath=/var/run/6dainas-os\n"
	if err := os.WriteFile(path, []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}

	errDiskFull := errors.New("no space left on device")
	err := WriteFileAtomicFunc(path, 0o644, func(w io.Writer) error {
		if _, err := w.Write([]byte("[common]\nRuntime")); err != nil {
			return err
		}
		return errDiskFull
	})
	if !errors.Is(err, errDiskFull) {
		t.Fatalf("err = %v, want the writer's error", err)
	}
	if got := readFile(t, path); got != old {
		t.Fatalf("file changed after a failed write: %q", got)
	}
	assertNoTempFiles(t, dir)
}

// A missing directory or similar setup failure must not create or damage
// anything.
func TestWriteFileAtomicMissingDirectory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing", "x.conf")
	if err := WriteFileAtomic(path, []byte("x"), 0o644); err == nil {
		t.Fatal("expected an error for a missing directory")
	}
}

func TestWriteFileAtomicKeepsSymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target.conf")
	link := filepath.Join(dir, "link.conf")
	if err := os.WriteFile(target, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}

	if err := WriteFileAtomic(link, []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Lstat(link)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode()&os.ModeSymlink == 0 {
		t.Fatal("symlink was replaced by a regular file")
	}
	if got := readFile(t, target); got != "new" {
		t.Fatalf("target content = %q", got)
	}
}

func TestWriteFileAtomicRejectsDirectory(t *testing.T) {
	dir := t.TempDir()
	if err := WriteFileAtomic(dir, []byte("x"), 0o644); err == nil {
		t.Fatal("expected an error when the path is a directory")
	}
}

// Readers running alongside repeated rewrites only ever see a complete
// version of the file. In-place rewrites (os.Create + write) expose an empty
// or partial file to them, which is also what a crash would leave behind.
func TestWriteFileAtomicReadersNeverSeePartialContent(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "gateway.ini")
	versions := [][]byte{
		bytes.Repeat([]byte("a"), 64<<10),
		bytes.Repeat([]byte("b"), 32<<10),
	}
	if err := WriteFileAtomic(path, versions[0], 0o644); err != nil {
		t.Fatal(err)
	}

	stop := make(chan struct{})
	var wg sync.WaitGroup
	var bad sync.Once
	for r := 0; r < 4; r++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				got, err := os.ReadFile(path)
				if err != nil {
					bad.Do(func() { t.Errorf("read: %v", err) })
					return
				}
				if !bytes.Equal(got, versions[0]) && !bytes.Equal(got, versions[1]) {
					bad.Do(func() { t.Errorf("reader saw a partial file of %d bytes", len(got)) })
					return
				}
			}
		}()
	}

	for i := 0; i < 150; i++ {
		if err := WriteFileAtomic(path, versions[i%2], 0o644); err != nil {
			t.Fatal(err)
		}
	}
	close(stop)
	wg.Wait()
	assertNoTempFiles(t, dir)
}

func TestWriteToFileAtomic(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.ini")
	if err := WriteToFileAtomic(path, 0o644, bytes.NewBufferString("[app]\nk=v\n")); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, path); got != "[app]\nk=v\n" {
		t.Fatalf("content = %q", got)
	}
}

func TestWriteFileAtomicKeepsOwner(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("needs root to create a file owned by someone else")
	}
	path := filepath.Join(t.TempDir(), "owned.conf")
	if err := os.WriteFile(path, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chown(path, 4321, 4322); err != nil {
		t.Fatal(err)
	}
	if err := WriteFileAtomic(path, []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if o := ownerOf(fi); !o.known || o.uid != 4321 || o.gid != 4322 {
		t.Fatalf("owner = %+v, want 4321:4322", o)
	}
}
