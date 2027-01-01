package route

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"github.com/IceWhaleTech/CasaOS-Common/utils/jwt"
	"github.com/IceWhaleTech/CasaOS/configbackup"
)

// TestConfigBackupRoutes goes through the real router: only an admin's access
// token opens the backups, which hold password hashes and app secrets (#199).
func TestConfigBackupRoutes(t *testing.T) {
	key := testSigningKey(t)
	data, etc := t.TempDir(), t.TempDir()
	t.Setenv(platform.EnvDataDir, data)
	t.Setenv(platform.EnvConfigDir, etc)
	t.Setenv(platform.EnvShareDir, t.TempDir()) // no script: nothing can start
	if err := platform.SetUserRoles(map[int]string{1: platform.RoleAdmin, 2: platform.RoleUser}); err != nil {
		t.Fatal(err)
	}
	name := "6dainas-os-backup-20270101_033000.tar.gz"
	if err := os.MkdirAll(filepath.Join(data, "backups"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(data, "backups", name), []byte("archive"), 0o600); err != nil {
		t.Fatal(err)
	}
	router := InitV1Router()
	token := func(id int) string {
		signed, err := jwt.GenerateToken("user", key, id, platform.IssuerAccess, time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		return signed
	}
	admin := token(1)
	do := func(method, path, auth, contentType string, body []byte) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, bytes.NewReader(body))
		if auth != "" {
			req.Header.Set("Authorization", auth)
		}
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	for _, route := range [][2]string{
		{"GET", "/v1/backup"}, {"POST", "/v1/backup"}, {"PUT", "/v1/backup/settings"},
		{"GET", "/v1/backup/archive?id=system/" + name}, {"POST", "/v1/backup/upload"}, {"POST", "/v1/backup/restore"},
	} {
		if code := do(route[0], route[1], "", "", nil).Code; code != http.StatusUnauthorized && code != http.StatusBadRequest {
			t.Errorf("%s %s without a token: %d", route[0], route[1], code)
		}
		if code := do(route[0], route[1], token(2), "", nil).Code; code != http.StatusForbidden {
			t.Errorf("%s %s as a user: %d", route[0], route[1], code)
		}
	}

	const jsonType = "application/json"
	if rec := do("PUT", "/v1/backup/settings", admin, jsonType, []byte(`{"enabled":false,"keep":4,"destination":""}`)); rec.Code != http.StatusOK {
		t.Errorf("settings: %d %s", rec.Code, rec.Body)
	}
	for _, body := range []string{`{"keep":0}`, `{"keep":4,"destination":"/etc"}`, `{"keep":"x"}`} {
		if rec := do("PUT", "/v1/backup/settings", admin, jsonType, []byte(body)); rec.Code != http.StatusBadRequest {
			t.Errorf("settings %s: %d", body, rec.Code)
		}
	}
	rec := do("GET", "/v1/backup", admin, "", nil)
	var overview struct{ Data configbackup.Overview }
	if err := json.Unmarshal(rec.Body.Bytes(), &overview); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("overview: %d %v", rec.Code, err)
	}
	if overview.Data.Settings != (configbackup.Settings{Keep: 4}) || len(overview.Data.Backups) != 1 {
		t.Errorf("overview: %+v", overview.Data)
	}

	rec = do("GET", "/v1/backup/archive?id=system/"+name, admin, "", nil)
	if rec.Code != http.StatusOK || rec.Body.String() != "archive" || !strings.Contains(rec.Header().Get("Content-Disposition"), name) {
		t.Errorf("download: %d %q", rec.Code, rec.Header())
	}
	if code := do("GET", "/v1/backup/archive?id=system/../../etc/passwd", admin, "", nil).Code; code != http.StatusNotFound {
		t.Errorf("download outside the folder: %d", code)
	}

	upload := func(content string) int {
		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		part, _ := form.CreateFormFile("file", "backup.tar.gz")
		_, _ = part.Write([]byte(content))
		form.Close()
		return do("POST", "/v1/backup/upload", admin, form.FormDataContentType(), body.Bytes()).Code
	}
	if code := upload("\x1f\x8bdata"); code != http.StatusOK {
		t.Errorf("upload: %d", code)
	}
	if code := upload("text"); code != http.StatusBadRequest {
		t.Errorf("upload of something else: %d", code)
	}
	if code := do("POST", "/v1/backup/upload", admin, "", nil).Code; code != http.StatusBadRequest {
		t.Errorf("upload without a file: %d", code)
	}

	if code := do("POST", "/v1/backup/restore", admin, jsonType, []byte(`{"id":"system/none"}`)).Code; code != http.StatusNotFound {
		t.Errorf("restore of an unknown backup: %d", code)
	}
	// The script is missing here: a server error, and no details in the answer.
	if rec := do("POST", "/v1/backup", admin, "", nil); rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), "backup.sh") {
		t.Errorf("backup without the script: %d %s", rec.Code, rec.Body)
	}
}
