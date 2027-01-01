package v1

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func openText(t *testing.T, path string) (int, fileManagerContent) {
	t.Helper()
	rec := serveFileAPI(t, GetFileManagerContent, "GET", "/v1/file-manager/content?path="+q(path), nil)
	var body struct{ Data fileManagerContent }
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	return rec.Code, body.Data
}

func saveText(t *testing.T, path, content, version string) int {
	t.Helper()
	return serveFileAPI(t, PutFileManagerContent, "PUT", "/v1/file-manager/content",
		map[string]string{"path": path, "content": content, "version": version}).Code
}

func TestTextFileIsOpenedAndSaved(t *testing.T) {
	root := t.TempDir()
	t.Setenv("SIXDAINAS_FILE_MANAGER_ROOT", root)
	file := filepath.Join(root, "notes.md")
	if err := os.WriteFile(file, []byte("# Hi\r\n<script>x</script>\r\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	code, opened := openText(t, "/DATA/notes.md")
	if code != http.StatusOK || opened.Content != "# Hi\r\n<script>x</script>\r\n" {
		t.Fatalf("open: %d %q", code, opened.Content)
	}
	if code := saveText(t, "/DATA/notes.md", "நன்றி\n", opened.Version); code != http.StatusOK {
		t.Fatalf("save: %d", code)
	}
	got, _ := os.ReadFile(file)
	info, _ := os.Stat(file)
	if string(got) != "நன்றி\n" || info.Mode().Perm() != 0o640 {
		t.Fatalf("saved %q with mode %v", got, info.Mode().Perm())
	}
	// The version is now old: a second save from it would undo the first.
	if code := saveText(t, "/DATA/notes.md", "stale", opened.Version); code != http.StatusConflict {
		t.Fatalf("stale save: %d, want 409", code)
	}
	if code := saveText(t, "/DATA/notes.md", "no version", ""); code != http.StatusBadRequest {
		t.Fatalf("save without a version: %d, want 400", code)
	}
	if got, _ := os.ReadFile(file); string(got) != "நன்றி\n" {
		t.Fatalf("refused saves changed the file: %q", got)
	}
}

func TestOnlyTextInsideDataIsOpened(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	t.Setenv("SIXDAINAS_FILE_MANAGER_ROOT", root)
	secret := filepath.Join(outside, "secret.txt")
	for path, content := range map[string]string{
		secret: secretContent, filepath.Join(root, ".hidden"): "x", filepath.Join(root, "photo.jpg"): "\xff\xd8\xff",
		filepath.Join(root, "nul.txt"): "a\x00b", filepath.Join(root, "big.log"): strings.Repeat("x", fileManagerTextLimit+1),
	} {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(secret, filepath.Join(root, "link.txt")); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(filepath.Join(root, "pipe"), 0o644); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]int{
		secret: 400, "/DATA/../etc/passwd": 400, "/DATA/.hidden": 400, "/DATA/link.txt": 400, "/DATA": 400, "/DATA/pipe": 400,
		"/DATA/gone.txt": 404, "/DATA/photo.jpg": 415, "/DATA/nul.txt": 415, "/DATA/big.log": 413,
	} {
		if code, _ := openText(t, path); code != want {
			t.Errorf("open %s: %d, want %d", path, code, want)
		}
		if code := saveText(t, path, "pwned", textVersion([]byte(secretContent))); code != want {
			t.Errorf("save %s: %d, want %d", path, code, want)
		}
	}
	if got, _ := os.ReadFile(secret); string(got) != secretContent {
		t.Error("a file outside /DATA was changed")
	}
}

// The session cookie opens /v1/image as a page, whatever the file holds.
func TestImageRouteGivesAFileNoScriptsAndNoSession(t *testing.T) {
	root := t.TempDir()
	useDataRoot(t, root)
	page := filepath.Join(root, "photo.html")
	if err := os.WriteFile(page, []byte("<html><script src=/v3/file?path=x.js></script>"), 0o644); err != nil {
		t.Fatal(err)
	}
	rec := serveFileAPI(t, GetFileImage, "GET", "/v1/image?path="+q(page), nil)
	csp := rec.Header().Get("Content-Security-Policy")
	if rec.Code != http.StatusOK || !strings.Contains(csp, "default-src 'none'") || !strings.HasSuffix(csp, "sandbox") {
		t.Fatalf("status %d, policy %q", rec.Code, csp)
	}
}
