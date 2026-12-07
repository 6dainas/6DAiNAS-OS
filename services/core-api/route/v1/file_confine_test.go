package v1

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"
)

const secretContent = "TOP-SECRET-OUTSIDE-THE-DATA-FOLDER"

// confineFixture is a data folder (root) next to a folder outside it.
//
//	<root>/a.txt
//	<root>/dir/b.txt
//	<root>/dir/escape     -> <outside>             (folder link out)
//	<root>/dir/secretlink -> <outside>/secret.txt  (file link out)
//	<root>/shadowlink     -> <outside>/secret.txt
//	<outside>/secret.txt
type confineFixture struct{ root, outside, secret string }

func newConfineFixture(t *testing.T) confineFixture {
	t.Helper()
	f := confineFixture{root: t.TempDir(), outside: t.TempDir()}
	f.secret = filepath.Join(f.outside, "secret.txt")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.WriteFile(f.secret, []byte(secretContent), 0o600))
	must(os.WriteFile(filepath.Join(f.root, "a.txt"), []byte("hello world, a longer original file"), 0o644))
	must(os.Mkdir(filepath.Join(f.root, "dir"), 0o755))
	must(os.WriteFile(filepath.Join(f.root, "dir", "b.txt"), []byte("b"), 0o644))
	must(os.Symlink(f.outside, filepath.Join(f.root, "dir", "escape")))
	must(os.Symlink(f.secret, filepath.Join(f.root, "dir", "secretlink")))
	must(os.Symlink(f.secret, filepath.Join(f.root, "shadowlink")))
	useDataRoot(t, f.root)
	return f
}

// assertOutsideUntouched checks that nothing outside the data folder was
// read into the response, changed, created or deleted.
func (f confineFixture) assertOutsideUntouched(t *testing.T) {
	t.Helper()
	got, err := os.ReadFile(f.secret)
	if err != nil || string(got) != secretContent {
		t.Errorf("file outside the data folder changed or removed: %q, %v", got, err)
	}
	entries, _ := os.ReadDir(f.outside)
	if len(entries) != 1 {
		names := []string{}
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Errorf("folder outside the data folder now holds %q", names)
	}
}

func serveFileAPI(t *testing.T, h echo.HandlerFunc, method, target string, body interface{}) *httptest.ResponseRecorder {
	t.Helper()
	var reader io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		reader = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, target, reader)
	if body != nil {
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	}
	rec := httptest.NewRecorder()
	e := echo.New()
	func() {
		defer func() {
			if r := recover(); r != nil {
				rec.Code = http.StatusInternalServerError
				t.Logf("handler panicked: %v", r)
			}
		}()
		if err := h(e.NewContext(req, rec)); err != nil {
			e.HTTPErrorHandler(err, e.NewContext(req, rec))
		}
	}()
	return rec
}

func q(p string) string { return url.QueryEscape(p) }

type fileAPICase struct {
	name   string
	h      echo.HandlerFunc
	method string
	target string
	body   interface{}
}

func refusalCases(f confineFixture) []fileAPICase {
	viaLink := filepath.Join(f.root, "dir", "escape", "secret.txt")
	traversal := filepath.Join(f.root, "..", filepath.Base(f.outside), "secret.txt")
	return []fileAPICase{
		{"read outside", GetFilerContent, "GET", "/v1/file/content?path=" + q(f.secret), nil},
		{"read by traversal", GetFilerContent, "GET", "/v1/file/content?path=" + q(traversal), nil},
		{"read through folder symlink", GetFilerContent, "GET", "/v1/file/content?path=" + q(viaLink), nil},
		{"read through file symlink", GetFilerContent, "GET", "/v1/file/content?path=" + q(filepath.Join(f.root, "shadowlink")), nil},
		{"download outside", GetDownloadSingleFile, "GET", "/v1/file?path=" + q(f.secret), nil},
		{"download through symlink", GetDownloadSingleFile, "GET", "/v1/file?path=" + q(filepath.Join(f.root, "shadowlink")), nil},
		{"batch download outside", GetDownloadFile, "GET", "/v1/batch?files=" + q(f.secret), nil},
		{"image outside", GetFileImage, "GET", "/v1/image?path=" + q(f.secret), nil},
		{"overwrite outside", PutFileContent, "PUT", "/v1/file", map[string]string{"path": f.secret, "content": "pwned"}},
		{"overwrite through symlink", PutFileContent, "PUT", "/v1/file", map[string]string{"path": filepath.Join(f.root, "shadowlink"), "content": "pwned"}},
		{"create file outside", PostCreateFile, "POST", "/v1/file", map[string]string{"path": filepath.Join(f.outside, "cron-job")}},
		{"create file through symlink", PostCreateFile, "POST", "/v1/file", map[string]string{"path": filepath.Join(f.root, "dir", "escape", "planted")}},
		{"mkdir outside", MkdirAll, "POST", "/v1/folder", map[string]string{"path": filepath.Join(f.outside, ".ssh")}},
		{"rename into outside", RenamePath, "PUT", "/v1/file/name", map[string]string{"old_path": filepath.Join(f.root, "a.txt"), "new_path": filepath.Join(f.outside, "moved")}},
		{"rename outside file in", RenamePath, "PUT", "/v1/file/name", map[string]string{"old_path": f.secret, "new_path": filepath.Join(f.root, "stolen")}},
		{"delete outside", DeleteFile, "DELETE", "/v1/batch", []string{f.secret}},
		{"delete through folder symlink", DeleteFile, "DELETE", "/v1/batch", []string{viaLink}},
		{"delete a data folder itself", DeleteFile, "DELETE", "/v1/batch", []string{f.root}},
		{"copy outside file in", PostOperateFileOrDir, "POST", "/v1/batch/task", map[string]interface{}{"type": "copy", "to": f.root, "item": []map[string]string{{"from": f.secret}}}},
		{"copy into outside", PostOperateFileOrDir, "POST", "/v1/batch/task", map[string]interface{}{"type": "copy", "to": f.outside, "item": []map[string]string{{"from": filepath.Join(f.root, "a.txt")}}}},
		{"list outside", DirPath, "GET", "/v1/folder?path=" + q(f.outside), nil},
		{"list through symlink", DirPath, "GET", "/v1/folder?path=" + q(filepath.Join(f.root, "dir", "escape")), nil},
		{"size outside", GetSize, "GET", "/v1/folder/size?path=" + q(f.outside), nil},
		{"count outside", GetFileCount, "GET", "/v1/folder/count?path=" + q(f.outside), nil},
	}
}

// A token holder could read, write, create, rename, delete, copy and list
// any path as root (#16). Every file API must refuse paths outside the
// data folders, also when reached through a symlink inside them. Each case
// gets its own folders.
func TestFileAPIsRefusePathsOutsideTheDataFolders(t *testing.T) {
	for i, c := range refusalCases(confineFixture{root: "/r", outside: "/o"}) {
		t.Run(c.name, func(t *testing.T) {
			f := newConfineFixture(t)
			c := refusalCases(f)[i]
			rec := serveFileAPI(t, c.h, c.method, c.target, c.body)
			if rec.Code != http.StatusForbidden && rec.Code != http.StatusBadRequest {
				t.Errorf("status = %d, want 403 (body %.120q)", rec.Code, rec.Body.String())
			}
			if strings.Contains(rec.Body.String(), secretContent) {
				t.Errorf("response contains the file outside the data folder")
			}
			f.assertOutsideUntouched(t)
			if _, err := os.Stat(filepath.Join(f.root, "a.txt")); err != nil {
				t.Errorf("a.txt was moved away: %v", err)
			}
		})
	}
}

func TestFileAPIsWorkInsideTheDataFolders(t *testing.T) {
	f := newConfineFixture(t)
	a := filepath.Join(f.root, "a.txt")

	rec := serveFileAPI(t, GetFilerContent, "GET", "/v1/file/content?path="+q(a), nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "hello world") {
		t.Fatalf("read: %d %s", rec.Code, rec.Body.String())
	}
	rec = serveFileAPI(t, GetDownloadSingleFile, "GET", "/v1/file?path="+q(a), nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "hello world") {
		t.Fatalf("download: %d %.80q", rec.Code, rec.Body.String())
	}
	// Saving shorter content must not leave the old tail behind.
	rec = serveFileAPI(t, PutFileContent, "PUT", "/v1/file", map[string]string{"path": a, "content": "short"})
	if got, _ := os.ReadFile(a); rec.Code != http.StatusOK || string(got) != "short" {
		t.Fatalf("write: %d, file now %q", rec.Code, got)
	}
	rec = serveFileAPI(t, GetFileCount, "GET", "/v1/folder/count?path="+q(filepath.Join(f.root, "dir")), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("count: %d %s", rec.Code, rec.Body.String())
	}
	f.assertOutsideUntouched(t)
}

// A folder download used to follow symlinks inside the folder and pack
// whatever they pointed at.
func TestFolderDownloadLeavesSymlinksOut(t *testing.T) {
	f := newConfineFixture(t)
	rec := serveFileAPI(t, GetDownloadFile, "GET", "/v1/batch?format=zip&files="+q(filepath.Join(f.root, "dir")), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	zr, err := zip.NewReader(bytes.NewReader(rec.Body.Bytes()), int64(rec.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, entry := range zr.File {
		names = append(names, entry.Name)
		if entry.FileInfo().IsDir() {
			continue
		}
		r, err := entry.Open()
		if err != nil {
			t.Fatal(err)
		}
		content, _ := io.ReadAll(r)
		r.Close()
		if strings.Contains(string(content), secretContent) {
			t.Errorf("archive entry %q holds the file outside the data folder", entry.Name)
		}
	}
	if !strings.Contains(strings.Join(names, " "), "b.txt") {
		t.Errorf("archive lacks the folder's own file: %q", names)
	}
}

func multipartUpload(t *testing.T, target string, fields map[string]string, content string) *http.Request {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for k, v := range fields {
		_ = w.WriteField(k, v)
	}
	part, _ := w.CreateFormFile("file", fields["filename"])
	_, _ = part.Write([]byte(content))
	_ = w.Close()
	req := httptest.NewRequest(http.MethodPost, target, &buf)
	req.Header.Set(echo.HeaderContentType, w.FormDataContentType())
	return req
}

func TestV1UploadIsConfinedAndTruncates(t *testing.T) {
	f := newConfineFixture(t)
	e := echo.New()
	upload := func(fields map[string]string, content string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := multipartUpload(t, "/v1/file/upload", fields, content)
		if err := PostFileUpload(e.NewContext(req, rec)); err != nil {
			t.Fatal(err)
		}
		return rec
	}

	escape := "../" + filepath.Base(f.outside) + "/planted.txt"
	for _, fields := range []map[string]string{
		{"path": f.root, "relativePath": escape, "filename": "planted.txt", "chunkNumber": "1", "totalChunks": "1"},
		{"path": f.outside, "relativePath": "planted.txt", "filename": "planted.txt", "chunkNumber": "1", "totalChunks": "1"},
		{"path": filepath.Join(f.root, "dir", "escape"), "relativePath": "planted.txt", "filename": "planted.txt", "chunkNumber": "1", "totalChunks": "1"},
		{"path": f.root, "relativePath": "x.txt", "filename": "x.txt", "chunkNumber": "../../" + filepath.Base(f.outside) + "/planted", "totalChunks": "2"},
	} {
		if rec := upload(fields, "evil"); rec.Code != http.StatusForbidden && rec.Code != http.StatusBadRequest {
			t.Errorf("upload %v: status %d", fields, rec.Code)
		}
	}
	f.assertOutsideUntouched(t)

	a := filepath.Join(f.root, "a.txt")
	rec := upload(map[string]string{"path": f.root, "relativePath": "a.txt", "filename": "a.txt", "chunkNumber": "1", "totalChunks": "1"}, "new")
	if got, _ := os.ReadFile(a); rec.Code != http.StatusOK || string(got) != "new" {
		t.Fatalf("overwrite: status %d, file now %q", rec.Code, got)
	}
}
