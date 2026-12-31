package route

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"github.com/IceWhaleTech/CasaOS-UserService/pkg/utils/encryption"
	model2 "github.com/IceWhaleTech/CasaOS-UserService/service/model"
)

func (a *accounts) tryLogin(client, username, password string) *httptest.ResponseRecorder {
	body, _ := json.Marshal(map[string]string{"username": username, "password": password})
	req := httptest.NewRequest(http.MethodPost, "/v1/users/login", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	// As the gateway passes it on.
	req.RemoteAddr = "127.0.0.1:40000"
	req.Header.Set("X-Forwarded-For", client)
	rec := httptest.NewRecorder()
	a.router.ServeHTTP(rec, req)
	return rec
}

func TestLoginLimitIsPerClientAndHidesUnknownUsers(t *testing.T) {
	a := newAccounts(t)
	hash, err := encryption.HashPassword("correct-password")
	if err != nil {
		t.Fatal(err)
	}
	a.db.Model(&model2.UserDBModel{}).Where("id = ?", a.admin.Id).Update("password", hash)

	unknown, wrong := a.tryLogin("192.0.2.1", "nobody", "wrong"), a.tryLogin("192.0.2.1", "admin", "wrong")
	if unknown.Code != wrong.Code || unknown.Body.String() != wrong.Body.String() {
		t.Errorf("unknown user: %d %s; wrong password: %d %s", unknown.Code, unknown.Body, wrong.Code, wrong.Body)
	}

	var blocked *httptest.ResponseRecorder
	for i := 0; i < 5; i++ {
		blocked = a.tryLogin("192.0.2.1", "admin", "wrong")
	}
	if blocked.Code != http.StatusTooManyRequests {
		t.Fatalf("status %d after repeated failures", blocked.Code)
	}
	if seconds, err := strconv.Atoi(blocked.Header().Get("Retry-After")); err != nil || seconds < 1 {
		t.Errorf("Retry-After = %q", blocked.Header().Get("Retry-After"))
	}
	if rec := a.tryLogin("192.0.2.2", "admin", "correct-password"); rec.Code != http.StatusOK {
		t.Errorf("another client is blocked: %d %s", rec.Code, rec.Body)
	}
}

func TestUsernamesNeedAnAdmin(t *testing.T) {
	a := newAccounts(t)
	for token, want := range map[string]int{"": http.StatusUnauthorized, a.usrTok: http.StatusForbidden, a.adminTok: http.StatusOK} {
		if rec := a.do(t, token, http.MethodGet, "/v1/users/name", nil); rec.Code != want {
			t.Errorf("status %d, want %d", rec.Code, want)
		}
	}
}

func TestImageEndpoint(t *testing.T) {
	a := newAccounts(t)
	dir := filepath.Join(a.dataDir, strconv.Itoa(a.user.Id))
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	image := filepath.Join(dir, "wallpaper.png")
	if err := os.WriteFile(image, []byte("PNG"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(a.secret, filepath.Join(dir, "outside.png")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(image, filepath.Join(dir, "inside.png")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "folder.png"), 0o750); err != nil {
		t.Fatal(err)
	}
	imageURL := func(path string) string { return "/v1/users/image?path=" + url.QueryEscape(path) }

	session := a.session(t, a.user)
	if code := a.get(t, imageURL(image), "", nil); code != http.StatusUnauthorized {
		t.Errorf("without a session: %d", code)
	}
	if code := a.get(t, imageURL(image), "", session.cookie); code != http.StatusOK {
		t.Errorf("own image with the session cookie: %d", code)
	}
	if code := a.get(t, imageURL(image), a.adminTok, nil); code != http.StatusNotFound {
		t.Errorf("another user's image: %d", code)
	}
	// Where the folder was before the user service got its own directory.
	old := filepath.Join(platform.DataDir(), strconv.Itoa(a.user.Id), "wallpaper.png")
	if rec := a.do(t, a.usrTok, http.MethodGet, imageURL(old), nil); rec.Code != http.StatusOK || rec.Body.String() != "PNG" {
		t.Errorf("saved URL with the old folder: %d %q", rec.Code, rec.Body)
	}
	for _, path := range []string{"outside.png", "inside.png", "folder.png", "missing.png", "settings.json", "../../outside/secret.png"} {
		if code := a.get(t, imageURL(dir+"/"+path), a.usrTok, nil); code != http.StatusNotFound {
			t.Errorf("%s: %d, want 404", path, code)
		}
	}
}

func TestSetupStatusSaysOnlyWhetherTheDeviceIsSetUp(t *testing.T) {
	a := newAccounts(t)
	rec := a.do(t, "", http.MethodGet, "/v1/users/status", nil)
	var body struct {
		Data map[string]interface{} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Data) != 2 || body.Data["initialized"] != true || body.Data["key"] != "" {
		t.Errorf("status = %v", body.Data)
	}
}
