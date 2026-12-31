package v1

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"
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

func TestFileManagerRefusesToDeleteRenameOrMoveSystemFolders(t *testing.T) {
	root := t.TempDir()
	t.Setenv("SIXDAINAS_FILE_MANAGER_ROOT", root)
	for _, name := range []string{"AppData", "Documents", "Media"} {
		if err := os.Mkdir(filepath.Join(root, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "AppData", "settings.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}

	call := func(method, target, body string, handler echo.HandlerFunc) int {
		request := httptest.NewRequest(method, target, strings.NewReader(body))
		request.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		recorder := httptest.NewRecorder()
		_ = handler(echo.New().NewContext(request, recorder))
		return recorder.Code
	}

	if code := call(http.MethodPost, "/", `{"paths":["/DATA/Documents","/DATA/AppData"],"confirmation":"DELETE PERMANENTLY"}`, PostFileManagerPermanentDelete); code != http.StatusForbidden {
		t.Fatalf("delete of system folders returned %d, want 403", code)
	}
	if code := call(http.MethodPut, "/", `{"path":"/DATA/AppData","name":"Old"}`, PutFileManagerName); code != http.StatusForbidden {
		t.Fatalf("rename of AppData returned %d, want 403", code)
	}
	if code := call(http.MethodPost, "/", `{"type":"move","paths":["/DATA/Media"],"destination":"/DATA/Documents"}`, PostFileManagerOperate); code != http.StatusForbidden {
		t.Fatalf("move of Media returned %d, want 403", code)
	}
	if _, err := os.Stat(filepath.Join(root, "AppData", "settings.json")); err != nil {
		t.Fatalf("AppData was touched: %v", err)
	}

	// A folder with the same name deeper down is an ordinary folder.
	nested := filepath.Join(root, "Documents", "Media")
	if err := os.Mkdir(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	if isFileManagerSystemFolder(nested, root) {
		t.Fatal("a nested folder named Media must not count as a system folder")
	}
}
