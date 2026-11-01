package service

import (
	"bytes"
	"errors"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"github.com/IceWhaleTech/CasaOS/pkg/fileaccess"
)

func chunkHeader(t *testing.T, content string) *multipart.FileHeader {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	part, _ := w.CreateFormFile("file", "chunk")
	_, _ = part.Write([]byte(content))
	_ = w.Close()
	req := httptest.NewRequest("POST", "/", &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	if err := req.ParseMultipartForm(1 << 20); err != nil {
		t.Fatal(err)
	}
	return req.MultipartForm.File["file"][0]
}

// The upload the UI uses (/v2/casaos/file/upload) must stay in the data
// folders and must not leave the tail of an older, longer file (#16).
func TestUploadFileIsConfinedAndTruncates(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	old := fileaccess.Roots
	fileaccess.Roots = func() []string { return []string{root} }
	t.Cleanup(func() { fileaccess.Roots = old })
	if err := os.Symlink(outside, filepath.Join(root, "escape")); err != nil {
		t.Fatal(err)
	}
	s := NewFileUploadService()

	for name, c := range map[string]struct{ path, rel string }{
		"traversal":         {root, "../" + filepath.Base(outside) + "/planted"},
		"outside folder":    {outside, "planted"},
		"through a symlink": {filepath.Join(root, "escape"), "planted"},
		"folder upload":     {root, "escape/planted"},
	} {
		err := s.UploadFile(nil, c.path, 1, 4, 4, 1, 4, name, c.rel, "planted", chunkHeader(t, "evil"))
		if !errors.Is(err, platform.ErrOutsideFileRoots) {
			t.Errorf("%s: err = %v, want ErrOutsideFileRoots", name, err)
		}
	}
	if entries, _ := os.ReadDir(outside); len(entries) != 0 {
		t.Fatalf("files written outside the data folder: %v", entries)
	}

	for name, c := range map[string]struct{ chunk, total, size int64 }{
		"chunk 0":           {0, 1, 4},
		"chunk past total":  {3, 2, 4},
		"no chunks":         {1, 0, 4},
		"too many chunks":   {1, 1 << 30, 4},
		"zero chunk size":   {1, 1, 0},
		"negative chunk no": {-1, 1, 4},
	} {
		err := s.UploadFile(nil, root, c.chunk, c.size, 4, c.total, 4, name, "f.txt", "f.txt", chunkHeader(t, "data"))
		if !errors.Is(err, ErrInvalidUpload) {
			t.Errorf("%s: err = %v, want ErrInvalidUpload", name, err)
		}
	}

	// A stale, longer temporary file from an earlier attempt must not
	// leave its tail in the new upload.
	target := filepath.Join(root, "f.txt")
	if err := os.WriteFile(target+".tmp", []byte("stale and much longer content"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := s.UploadFile(nil, root, 1, 3, 3, 1, 3, "id-1", "f.txt", "f.txt", chunkHeader(t, "new")); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(target); string(got) != "new" {
		t.Fatalf("uploaded file = %q, want %q", got, "new")
	}
}
