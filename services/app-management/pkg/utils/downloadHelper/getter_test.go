package downloadHelper

import (
	"archive/zip"
	"bytes"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gotest.tools/v3/assert"
)

type entry struct {
	name string
	body string
	mode fs.FileMode
}

func makeZip(t *testing.T, entries ...entry) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, e := range entries {
		h := &zip.FileHeader{Name: e.name, Method: zip.Deflate}
		if e.mode != 0 {
			h.SetMode(e.mode)
		}
		f, err := w.CreateHeader(h)
		assert.NilError(t, err)
		_, err = f.Write([]byte(e.body))
		assert.NilError(t, err)
	}
	assert.NilError(t, w.Close())
	return buf.Bytes()
}

func writeZip(t *testing.T, data []byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "store.zip")
	assert.NilError(t, os.WriteFile(p, data, 0o600))
	return p
}

// serve starts an HTTPS server and points Client at it for the test.
func serve(t *testing.T, h http.HandlerFunc) *httptest.Server {
	t.Helper()
	srv := httptest.NewTLSServer(h)
	old := Client
	Client = srv.Client()
	Client.CheckRedirect = CheckRedirect
	t.Cleanup(func() { Client = old; srv.Close() })
	return srv
}

func TestValidateURL(t *testing.T) {
	for _, ok := range []string{
		"https://github.com/owner/store/archive/refs/heads/main.zip",
		"https://cdn.example.com/store/Main.ZIP",
		" https://example.com/x.zip ",
		"https://example.com/x.zip?download=1",
	} {
		_, err := ValidateURL(ok)
		assert.NilError(t, err, ok)
	}
	for _, bad := range []string{
		"http://example.com/store.zip",
		"git::https://github.com/owner/store.git",
		"git@github.com:owner/store.git",
		"s3::https://s3.amazonaws.com/bucket/store.zip",
		"file:///var/lib/store.zip",
		"/var/lib/store.zip",
		"hg::https://example.com/repo",
		"https://example.com/store.tar.gz",
		"https://example.com/store",
		"https://user:secret@example.com/store.zip",
		"https:///store.zip",
		"default",
		"",
	} {
		_, err := ValidateURL(bad)
		assert.Assert(t, errors.Is(err, ErrInvalidURL), "%q accepted (err=%v)", bad, err)
	}
}

func TestDownloadExtractsStore(t *testing.T) {
	archive := makeZip(t,
		entry{name: "store-main/"},
		entry{name: "store-main/Apps/Demo/docker-compose.yml", body: "name: demo\n"},
		entry{name: "store-main/category-list.json", body: "[]"},
	)
	srv := serve(t, func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(archive) })

	dst := filepath.Join(t.TempDir(), "workdir.tmp")
	assert.NilError(t, Download(srv.URL+"/store.zip", dst))

	got, err := os.ReadFile(filepath.Join(dst, "store-main/Apps/Demo/docker-compose.yml"))
	assert.NilError(t, err)
	assert.Equal(t, string(got), "name: demo\n")
}

func TestDownloadRejectsNonHTTPSURLs(t *testing.T) {
	err := Download("http://127.0.0.1:1/store.zip", t.TempDir())
	assert.Assert(t, errors.Is(err, ErrInvalidURL))
}

func TestDownloadRefusesRedirectToHTTP(t *testing.T) {
	srv := serve(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://example.com/store.zip", http.StatusFound)
	})
	err := Download(srv.URL+"/store.zip", t.TempDir())
	assert.Assert(t, errors.Is(err, ErrInvalidURL), "err=%v", err)
}

func TestDownloadFailsOnHTTPError(t *testing.T) {
	srv := serve(t, func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) })
	err := Download(srv.URL+"/store.zip", t.TempDir())
	assert.ErrorContains(t, err, "404")
}

func TestDownloadEnforcesArchiveSize(t *testing.T) {
	defer func(v int64) { maxArchiveBytes = v }(maxArchiveBytes)
	maxArchiveBytes = 1024
	big := bytes.Repeat([]byte("x"), 4096)

	// Declared too large: refused before reading the body.
	srv := serve(t, func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(big) })
	err := Download(srv.URL+"/store.zip", t.TempDir())
	assert.Assert(t, errors.Is(err, ErrTooLarge), "err=%v", err)

	// No Content-Length (streamed): refused once the limit is passed.
	srv = serve(t, func(w http.ResponseWriter, r *http.Request) {
		w.(http.Flusher).Flush()
		_, _ = w.Write(big)
	})
	err = Download(srv.URL+"/store.zip", t.TempDir())
	assert.Assert(t, errors.Is(err, ErrTooLarge), "err=%v", err)
}

func TestExtractRefusesUnsafeEntries(t *testing.T) {
	for _, tc := range []entry{
		{name: "../escape.yml", body: "x"},
		{name: "store/../../escape.yml", body: "x"},
		{name: "/etc/cron.d/escape", body: "x"},
		{name: `store\..\..\escape`, body: "x"},
		{name: "store/link", body: "/etc/shadow", mode: fs.ModeSymlink | 0o777},
		{name: "store/fifo", mode: fs.ModeNamedPipe | 0o644},
	} {
		dst := filepath.Join(t.TempDir(), "out")
		err := Extract(writeZip(t, makeZip(t, entry{name: "store/ok.txt", body: "ok"}, tc)), dst)
		assert.Assert(t, errors.Is(err, ErrUnsafeArchive), "%q extracted (err=%v)", tc.name, err)
		_, statErr := os.Lstat(filepath.Join(filepath.Dir(dst), "escape.yml"))
		assert.Assert(t, os.IsNotExist(statErr), "%q escaped the destination", tc.name)
	}
}

func TestExtractEnforcesUncompressedSize(t *testing.T) {
	defer func(v int64) { maxExtractedBytes = v }(maxExtractedBytes)
	maxExtractedBytes = 1 << 20

	// 4 MB of zeros compresses to a few KB: a small zip bomb.
	bomb := makeZip(t, entry{name: "bomb.bin", body: strings.Repeat("\x00", 4<<20)})
	err := Extract(writeZip(t, bomb), filepath.Join(t.TempDir(), "out"))
	assert.Assert(t, errors.Is(err, ErrTooLarge), "err=%v", err)

	// The budget is shared by all files.
	many := makeZip(t,
		entry{name: "a.bin", body: strings.Repeat("a", 600<<10)},
		entry{name: "b.bin", body: strings.Repeat("b", 600<<10)},
	)
	err = Extract(writeZip(t, many), filepath.Join(t.TempDir(), "out"))
	assert.Assert(t, errors.Is(err, ErrTooLarge), "err=%v", err)
}

func TestExtractEnforcesEntryCount(t *testing.T) {
	defer func(v int) { maxArchiveEntries = v }(maxArchiveEntries)
	maxArchiveEntries = 3
	entries := []entry{{name: "1"}, {name: "2"}, {name: "3"}, {name: "4"}}
	err := Extract(writeZip(t, makeZip(t, entries...)), filepath.Join(t.TempDir(), "out"))
	assert.Assert(t, errors.Is(err, ErrTooLarge), "err=%v", err)
}
