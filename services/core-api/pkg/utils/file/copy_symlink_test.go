package file

import (
	"os"
	"path/filepath"
	"testing"
)

// Copying a folder used to follow symlinks inside it and copy what they
// point at, so a link to /etc/shadow became a readable copy in the data
// folder (#16). Links are now copied as links.
func TestCopyDirCopiesSymlinksAsLinks(t *testing.T) {
	src, dst, outside := t.TempDir(), t.TempDir(), t.TempDir()
	secret := filepath.Join(outside, "secret")
	if err := os.WriteFile(secret, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(src, "dir")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "plain.txt"), []byte("plain"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secret, filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}

	if err := CopyDir(dir, dst, "overwrite"); err != nil {
		t.Fatal(err)
	}

	copied := filepath.Join(dst, "dir", "link")
	info, err := os.Lstat(copied)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("symlink was copied as a %v holding its target's content", info.Mode())
	}
	if target, _ := os.Readlink(copied); target != secret {
		t.Fatalf("copied link points at %q", target)
	}
	if got, _ := os.ReadFile(filepath.Join(dst, "dir", "plain.txt")); string(got) != "plain" {
		t.Fatalf("regular file not copied: %q", got)
	}
}
