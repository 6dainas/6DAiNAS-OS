package platform

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func modeOf(t *testing.T, path string) fs.FileMode {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.Mode()
}

func TestEnsureStateDir(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "a", "db")
	if err := EnsureStateDir(dir); err != nil {
		t.Fatal(err)
	}
	if got := modeOf(t, dir).Perm(); got&^StateDirMode != 0 {
		t.Errorf("new directory mode %v", got)
	}
	if got := modeOf(t, filepath.Dir(dir)).Perm(); got&0o022 != 0 {
		t.Errorf("parent mode %v", got)
	}

	// Left behind by an older release.
	if err := os.Chmod(dir, 0o777); err != nil {
		t.Fatal(err)
	}
	if err := EnsureStateDir(dir); err != nil {
		t.Fatal(err)
	}
	if got := modeOf(t, dir).Perm(); got != 0o755 {
		t.Errorf("old directory mode %v, want 0755", got)
	}
}

func TestTightenDirLeavesLinksAndStickyDirsAlone(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "target")
	if err := os.Mkdir(target, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(target, 0o777); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if err := TightenDir(link); err != nil {
		t.Fatal(err)
	}
	if got := modeOf(t, target).Perm(); got != 0o777 {
		t.Errorf("followed a symlink: target mode %v", got)
	}

	if err := os.Chmod(target, 0o777|fs.ModeSticky); err != nil {
		t.Fatal(err)
	}
	if err := TightenDir(target); err != nil {
		t.Fatal(err)
	}
	if got := modeOf(t, target).Perm(); got != 0o777 {
		t.Errorf("sticky directory changed to %v", got)
	}
}

func TestTightenStateSubdirs(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"1", "www"} {
		if err := os.Mkdir(filepath.Join(root, name), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(filepath.Join(root, name), 0o777); err != nil {
			t.Fatal(err)
		}
	}
	if err := TightenStateSubdirs(root, func(name string) bool { return name == "1" }); err != nil {
		t.Fatal(err)
	}
	if got := modeOf(t, filepath.Join(root, "1")).Perm(); got != 0o755 {
		t.Errorf("matching directory mode %v", got)
	}
	if got := modeOf(t, filepath.Join(root, "www")).Perm(); got != 0o777 {
		t.Errorf("other directory changed to %v", got)
	}
	if err := TightenStateSubdirs(filepath.Join(root, "missing"), nil); err != nil {
		t.Errorf("missing parent: %v", err)
	}
}
