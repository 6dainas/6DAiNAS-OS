package route

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/IceWhaleTech/CasaOS-Common/utils/jwt"
	"github.com/IceWhaleTech/CasaOS/pkg/fileaccess"
)

// /v3/file served any path to a token holder (#16).
func TestV3FileServesOnlyTheDataFolders(t *testing.T) {
	key := testSigningKey(t)
	isolateTokenState(t)
	token, err := jwt.GetAccessToken("admin", key, 1)
	if err != nil {
		t.Fatal(err)
	}
	root, outside := t.TempDir(), t.TempDir()
	old := fileaccess.Roots
	fileaccess.Roots = func() []string { return []string{root} }
	t.Cleanup(func() { fileaccess.Roots = old })
	secret := filepath.Join(outside, "secret.txt")
	_ = os.WriteFile(secret, []byte("TOP-SECRET"), 0o600)
	_ = os.WriteFile(filepath.Join(root, "movie.txt"), []byte("ok"), 0o644)
	_ = os.Symlink(secret, filepath.Join(root, "link"))

	handler := InitFile()
	get := func(p string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/v3/file?path="+url.QueryEscape(p), nil)
		req.Header.Set("Authorization", token)
		handler.ServeHTTP(rec, req)
		return rec
	}
	for _, p := range []string{secret, filepath.Join(root, "link"), filepath.Join(root, "..", filepath.Base(outside), "secret.txt")} {
		rec := get(p)
		if rec.Code != http.StatusForbidden || strings.Contains(rec.Body.String(), "TOP-SECRET") {
			t.Errorf("%s: status %d body %q", p, rec.Code, rec.Body.String())
		}
	}
	if rec := get(filepath.Join(root, "movie.txt")); rec.Code != http.StatusOK || rec.Body.String() != "ok" {
		t.Fatalf("file in the data folder: status %d body %q", rec.Code, rec.Body.String())
	}
}

// Request bodies are limited, so a token holder can't stream an endless
// body into the server.
func TestCoreRoutersLimitRequestBodies(t *testing.T) {
	for name, router := range map[string]http.Handler{"v1": InitV1Router(), "v2": InitV2Router()} {
		for _, path := range []string{"/v1/file", "/v1/file/upload", V2APIPath + "/file/upload"} {
			req := httptest.NewRequest(http.MethodPost, path, io.NopCloser(strings.NewReader("{}")))
			req.ContentLength = 65 << 20
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != http.StatusRequestEntityTooLarge {
				t.Errorf("%s POST %s with a 65 MiB body: status %d, want 413", name, path, rec.Code)
			}
		}
	}
}
