package v1

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveFileManagerPathRejectsTraversalHiddenAndSymlink(t *testing.T) {
	root := t.TempDir()
	t.Setenv("SIXDAINAS_FILE_MANAGER_ROOT", root)
	if err := os.Mkdir(filepath.Join(root, "Documents"), 0o755); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "escape")); err != nil {
		t.Fatal(err)
	}

	resolved, err := resolveFileManagerPath("/DATA/Documents", true)
	if err != nil || resolved != filepath.Join(root, "Documents") {
		t.Fatalf("unexpected resolution: %q %v", resolved, err)
	}
	for _, path := range []string{"/etc", "/DATA/../etc", "/DATA/.temp", "/DATA/escape"} {
		if _, err := resolveFileManagerPath(path, true); err == nil {
			t.Fatalf("expected %q to be rejected", path)
		}
	}
}

func TestValidateFileManagerName(t *testing.T) {
	for _, valid := range []string{"Documents", "invoice-2026.pdf", "Photo 01.jpg"} {
		if _, err := validateFileManagerName(valid); err != nil {
			t.Fatalf("expected %q to be valid: %v", valid, err)
		}
	}
	for _, invalid := range []string{"", ".hidden", "../escape", "nested/name", "bad\\name"} {
		if _, err := validateFileManagerName(invalid); err == nil {
			t.Fatalf("expected %q to be rejected", invalid)
		}
	}
}

func TestCopyFileManagerTreeRejectsNestedSymlink(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "source")
	if err := os.Mkdir(source, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "safe.txt"), []byte("safe"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(source, "escape")); err != nil {
		t.Fatal(err)
	}
	if err := ensureNoSymlinks(source); err == nil {
		t.Fatal("expected nested symlink to be rejected")
	}
}
