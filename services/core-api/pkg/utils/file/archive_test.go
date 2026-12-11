package file

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/dsnet/compress/bzip2"
	"github.com/golang/snappy"
	"github.com/pierrec/lz4/v4"
	"github.com/ulikunitz/xz"
)

// A folder download: two files, a subfolder, and a symlink that must be
// left out (#16).
func archiveFixture(t *testing.T) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "photos")
	if err := os.MkdirAll(filepath.Join(root, "2026"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("alpha"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "2026", "b.txt"), []byte("bravo"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/etc/passwd", filepath.Join(root, "escape")); err != nil {
		t.Fatal(err)
	}
	return root
}

func buildArchive(t *testing.T, format, root string) (string, []byte) {
	t.Helper()
	ext, ar, err := GetCompressionAlgorithm(format)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := ar.Create(&buf); err != nil {
		t.Fatal(err)
	}
	if err := AddFile(ar, root, filepath.Dir(root)); err != nil {
		t.Fatal(err)
	}
	if err := ar.Close(); err != nil {
		t.Fatal(err)
	}
	return ext, buf.Bytes()
}

var wantEntries = []string{"photos/", "photos/2026/", "photos/2026/b.txt=bravo", "photos/a.txt=alpha"}

func readTar(t *testing.T, r io.Reader) []string {
	t.Helper()
	var got []string
	tr := tar.NewReader(r)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if h.Typeflag == tar.TypeDir {
			got = append(got, h.Name)
			continue
		}
		body, _ := io.ReadAll(tr)
		got = append(got, h.Name+"="+string(body))
	}
	sort.Strings(got)
	return got
}

func assertEntries(t *testing.T, format string, got []string) {
	t.Helper()
	if len(got) != len(wantEntries) {
		t.Fatalf("%s: entries %q, want %q", format, got, wantEntries)
	}
	for i := range got {
		if got[i] != wantEntries[i] {
			t.Fatalf("%s: entries %q, want %q", format, got, wantEntries)
		}
	}
}

func TestArchiveZip(t *testing.T) {
	ext, data := buildArchive(t, "zip", archiveFixture(t))
	if ext != ".zip" {
		t.Fatalf("extension %q", ext)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			got = append(got, f.Name)
			continue
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(rc)
		rc.Close()
		got = append(got, f.Name+"="+string(body))
	}
	sort.Strings(got)
	assertEntries(t, "zip", got)
}

func TestArchiveTarFormats(t *testing.T) {
	root := archiveFixture(t)
	cases := map[string]struct {
		ext    string
		reader func([]byte) (io.Reader, error)
	}{
		"tar":   {".tar", func(b []byte) (io.Reader, error) { return bytes.NewReader(b), nil }},
		"targz": {".tar.gz", func(b []byte) (io.Reader, error) { return gzip.NewReader(bytes.NewReader(b)) }},
		"tarbz2": {".tar.bz2", func(b []byte) (io.Reader, error) {
			return bzip2.NewReader(bytes.NewReader(b), nil)
		}},
		"tarxz":  {".tar.xz", func(b []byte) (io.Reader, error) { return xz.NewReader(bytes.NewReader(b)) }},
		"tarlz4": {".tar.lz4", func(b []byte) (io.Reader, error) { return lz4.NewReader(bytes.NewReader(b)), nil }},
		"tarsz":  {".tar.sz", func(b []byte) (io.Reader, error) { return snappy.NewReader(bytes.NewReader(b)), nil }},
	}
	for format, c := range cases {
		t.Run(format, func(t *testing.T) {
			ext, data := buildArchive(t, format, root)
			if ext != c.ext {
				t.Fatalf("extension %q, want %q", ext, c.ext)
			}
			r, err := c.reader(data)
			if err != nil {
				t.Fatal(err)
			}
			assertEntries(t, format, readTar(t, r))
		})
	}
}

func TestArchiveUnknownFormat(t *testing.T) {
	if _, _, err := GetCompressionAlgorithm("rar"); err == nil {
		t.Fatal("an unknown format must be refused")
	}
}

func TestArchiveEntryNames(t *testing.T) {
	for _, bad := range []string{"", ".", "..", "../x", "/.."} {
		if _, err := entryName(bad, false); err == nil {
			t.Errorf("entry name %q must be refused", bad)
		}
	}
	if got, _ := entryName("/a/../b/c", false); got != "b/c" {
		t.Errorf("got %q, want b/c", got)
	}
}
