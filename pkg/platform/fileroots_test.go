package platform

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// fileTree builds:
//
//	<root>/a.txt
//	<root>/sub/
//	<root>/sub/escape -> <outside>        (symlink out of the root)
//	<root>/shadow     -> <outside>/secret (symlink to a file outside)
//	<root>/inner      -> <root>/sub       (symlink staying inside)
//	<outside>/secret
func fileTree(t *testing.T) (root, outside string) {
	t.Helper()
	root, outside = t.TempDir(), t.TempDir()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.WriteFile(filepath.Join(root, "a.txt"), []byte("a"), 0o600))
	must(os.Mkdir(filepath.Join(root, "sub"), 0o700))
	must(os.WriteFile(filepath.Join(outside, "secret"), []byte("secret"), 0o600))
	must(os.Symlink(outside, filepath.Join(root, "sub", "escape")))
	must(os.Symlink(filepath.Join(outside, "secret"), filepath.Join(root, "shadow")))
	must(os.Symlink(filepath.Join(root, "sub"), filepath.Join(root, "inner")))
	return root, outside
}

func TestResolveWithinConfinesPaths(t *testing.T) {
	root, outside := fileTree(t)
	roots := []string{root}

	allowed := map[string]string{
		root:                                      root,
		filepath.Join(root, "a.txt"):              filepath.Join(root, "a.txt"),
		filepath.Join(root, "new", "deep", "f"):   filepath.Join(root, "new", "deep", "f"), // to be created
		filepath.Join(root, "inner", "x"):         filepath.Join(root, "sub", "x"),         // link inside the root
		filepath.Join(root, "sub", "..", "a.txt"): filepath.Join(root, "a.txt"),
	}
	for in, want := range allowed {
		got, err := ResolveWithin(in, roots)
		if err != nil || got != want {
			t.Errorf("ResolveWithin(%q) = %q, %v; want %q", in, got, err, want)
		}
	}

	refused := []string{
		"/etc/shadow",
		"/root/.ssh/authorized_keys",
		filepath.Join(root, "..", filepath.Base(outside), "secret"), // traversal
		filepath.Join(root, "sub", "escape", "secret"),              // through a symlinked folder
		filepath.Join(root, "sub", "escape"),                        // the link itself, for content
		filepath.Join(root, "shadow"),                               // symlink to a file outside
		filepath.Join(root, "sub", "escape", "new-file"),            // creating through the link
		filepath.Dir(root),
		"/",
	}
	for _, in := range refused {
		if got, err := ResolveWithin(in, roots); !errors.Is(err, ErrOutsideFileRoots) {
			t.Errorf("ResolveWithin(%q) = %q, %v; want ErrOutsideFileRoots", in, got, err)
		}
	}
	for _, in := range []string{"", "a.txt", "../etc/passwd", root + "/\x00x"} {
		if _, err := ResolveWithin(in, roots); !errors.Is(err, ErrInvalidPath) {
			t.Errorf("ResolveWithin(%q): err = %v, want ErrInvalidPath", in, err)
		}
	}
}

// Deleting or renaming acts on the entry, so a symlink inside a root can be
// removed without touching its target, but a root can't be removed.
func TestResolveEntryWithin(t *testing.T) {
	root, _ := fileTree(t)
	roots := []string{root}

	for in, want := range map[string]string{
		filepath.Join(root, "a.txt"):            filepath.Join(root, "a.txt"),
		filepath.Join(root, "sub", "escape"):    filepath.Join(root, "sub", "escape"),
		filepath.Join(root, "inner", "renamed"): filepath.Join(root, "sub", "renamed"),
	} {
		got, err := ResolveEntryWithin(in, roots)
		if err != nil || got != want {
			t.Errorf("ResolveEntryWithin(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{root, "/", "/etc/cron.d/x", filepath.Join(root, "sub", "escape", "secret"), filepath.Dir(root)} {
		if got, err := ResolveEntryWithin(in, roots); err == nil {
			t.Errorf("ResolveEntryWithin(%q) = %q, want an error", in, got)
		}
	}
}

func TestFileRootsIgnoresSystemFoldersFromTheEnvironment(t *testing.T) {
	t.Setenv(EnvFileRoots, "/srv/data: /etc :relative:/:/var/lib/x:/srv/media/")
	want := []string{"/DATA", "/mnt", "/media", "/srv/data", "/srv/media"}
	if got := FileRoots(); !reflect.DeepEqual(got, want) {
		t.Fatalf("FileRoots() = %q, want %q", got, want)
	}
}

func TestIsAncestorOfRoot(t *testing.T) {
	roots := []string{"/DATA", "/srv/data"}
	for dir, want := range map[string]bool{"/": true, "/srv": true, "/DATA": false, "/DATA/x": false, "/etc": false, "": false} {
		if got := IsAncestorOfRoot(dir, roots); got != want {
			t.Errorf("IsAncestorOfRoot(%q) = %v", dir, got)
		}
	}
}
