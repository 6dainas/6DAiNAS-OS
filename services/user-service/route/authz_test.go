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
	"strings"
	"testing"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"github.com/IceWhaleTech/CasaOS-Common/external"
	"github.com/IceWhaleTech/CasaOS-Common/utils/jwt"
	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"github.com/IceWhaleTech/CasaOS-UserService/codegen/message_bus"
	"github.com/IceWhaleTech/CasaOS-UserService/pkg/config"
	"github.com/IceWhaleTech/CasaOS-UserService/service"
	model2 "github.com/IceWhaleTech/CasaOS-UserService/service/model"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

type testRepo struct{ user service.UserService }

func (r testRepo) Gateway() external.ManagementService          { return nil }
func (r testRepo) User() service.UserService                    { return r.user }
func (r testRepo) MessageBus() *message_bus.ClientWithResponses { return nil }
func (r testRepo) Event() service.EventService                  { return nil }

const outsideSecret = "TOP-SECRET-OUTSIDE"

// accounts is a device with an admin (the owner) and a regular user, whose
// files live in <tmp>/data/<id>; <tmp>/outside holds a file that must stay
// out of reach.
type accounts struct {
	db               *gorm.DB
	router           http.Handler
	admin, user      model2.UserDBModel
	adminTok, usrTok string
	dataDir, outside string
	secret           string
}

func newAccounts(t *testing.T) *accounts {
	t.Helper()
	logger.LogInitConsoleOnly()
	tmp := t.TempDir()
	// Token revocations (#18) are written under the data folder.
	t.Setenv("SIXDAINAS_DATA_DIR", filepath.Join(tmp, "state"))
	db, err := gorm.Open(sqlite.Open(filepath.Join(tmp, "user.db")), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	sqlDB.SetMaxOpenConns(1)
	if err := db.AutoMigrate(&model2.UserDBModel{}, &model2.Invitation{}); err != nil {
		t.Fatal(err)
	}
	a := &accounts{db: db, dataDir: filepath.Join(tmp, "data"), outside: filepath.Join(tmp, "outside")}
	_ = os.MkdirAll(a.dataDir, 0o755)
	_ = os.MkdirAll(a.outside, 0o755)
	// A real PNG header, so image checks pass and only the path decides.
	a.secret = filepath.Join(a.outside, "secret.png")
	_ = os.WriteFile(a.secret, []byte("\x89PNG\r\n\x1a\n"+outsideSecret), 0o600)
	_ = os.WriteFile(filepath.Join(a.outside, "secret.json"), []byte(`{"token":"`+outsideSecret+`"}`), 0o600)

	users := service.NewUserService(db)
	prevService, prevPath := service.MyService, config.AppInfo.UserDataPath
	service.MyService = testRepo{user: users}
	config.AppInfo.UserDataPath = a.dataDir
	t.Cleanup(func() { service.MyService, config.AppInfo.UserDataPath = prevService, prevPath })

	if a.admin, err = users.CreateUser(model2.UserDBModel{Username: "admin", Password: "x", Role: "owner"}); err != nil {
		t.Fatal(err)
	}
	if a.user, err = users.CreateUser(model2.UserDBModel{Username: "bob", Password: "x", Role: "user"}); err != nil {
		t.Fatal(err)
	}
	key, _ := users.GetKeyPair()
	a.adminTok, _ = jwt.GetAccessToken(a.admin.Username, key, a.admin.Id)
	a.usrTok, _ = jwt.GetAccessToken(a.user.Username, key, a.user.Id)
	a.router = InitRouter()
	return a
}

func (a *accounts) do(t *testing.T, token, method, path string, body interface{}) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", token)
	}
	rec := httptest.NewRecorder()
	a.router.ServeHTTP(rec, req)
	return rec
}

func (a *accounts) load(t *testing.T, id int) model2.UserDBModel {
	t.Helper()
	var u model2.UserDBModel
	a.db.Where("id = ?", id).First(&u)
	return u
}

// PUT /v1/users/current took the id, role and avatar from the body (#17).
func TestProfileUpdateOnlyChangesTheCallersOwnProfileFields(t *testing.T) {
	a := newAccounts(t)
	rec := a.do(t, a.usrTok, http.MethodPut, "/v1/users/current", map[string]interface{}{
		"id": a.admin.Id, "username": "bob2", "role": "admin", "avatar": a.secret, "nickname": "Bobby",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if admin := a.load(t, a.admin.Id); admin.Username != "admin" || admin.Nickname != "" || admin.Avatar != "" {
		t.Errorf("another user's account was changed: %+v", admin)
	}
	bob := a.load(t, a.user.Id)
	if bob.Role != "user" {
		t.Errorf("user made themselves %q", bob.Role)
	}
	if bob.Avatar != "" {
		t.Errorf("avatar path set from the request body: %q", bob.Avatar)
	}
	if bob.Username != "bob2" || bob.Nickname != "Bobby" {
		t.Errorf("own profile fields not saved: %+v", bob)
	}

	// Saving the profile with an unchanged username still works.
	if rec := a.do(t, a.usrTok, http.MethodPut, "/v1/users/current", map[string]string{"username": "bob2", "email": "b@x"}); rec.Code != http.StatusOK {
		t.Fatalf("unchanged username: status %d: %s", rec.Code, rec.Body.String())
	}
}

func TestOnlyAdminsDeleteUsersAndNeverTheLastAdmin(t *testing.T) {
	a := newAccounts(t)

	if rec := a.do(t, a.usrTok, http.MethodDelete, "/v1/users/"+strconv.Itoa(a.admin.Id), nil); rec.Code != http.StatusForbidden {
		t.Errorf("user deleting the admin: status %d", rec.Code)
	}
	if rec := a.do(t, a.usrTok, http.MethodDelete, "/v1/users", nil); rec.Code == http.StatusOK {
		t.Errorf("DELETE /v1/users still deletes everyone")
	}
	var count int64
	if a.db.Model(&model2.UserDBModel{}).Count(&count); count != 2 {
		t.Fatalf("%d accounts left, want 2", count)
	}

	if rec := a.do(t, a.adminTok, http.MethodDelete, "/v1/users/"+strconv.Itoa(a.admin.Id), nil); rec.Code == http.StatusOK {
		t.Errorf("the last owner deleted itself")
	}
	if rec := a.do(t, a.adminTok, http.MethodDelete, "/v1/users/"+strconv.Itoa(a.user.Id), nil); rec.Code != http.StatusOK {
		t.Errorf("admin deleting a user: status %d: %s", rec.Code, rec.Body.String())
	}
	if a.load(t, a.user.Id).Id != 0 {
		t.Errorf("user not deleted")
	}
}

func TestLookingUpOtherUsersNeedsAdmin(t *testing.T) {
	a := newAccounts(t)
	if rec := a.do(t, a.usrTok, http.MethodGet, "/v1/users/admin", nil); rec.Code != http.StatusForbidden {
		t.Errorf("user looking up the admin: status %d", rec.Code)
	}
	if rec := a.do(t, a.usrTok, http.MethodGet, "/v1/users/bob", nil); rec.Code != http.StatusOK {
		t.Errorf("user looking up themselves: status %d", rec.Code)
	}
	if rec := a.do(t, a.adminTok, http.MethodGet, "/v1/users/bob", nil); rec.Code != http.StatusOK {
		t.Errorf("admin looking up a user: status %d", rec.Code)
	}
}

// An avatar path saved through the old profile update (e.g. /etc/shadow)
// must not be served (#17).
func TestAvatarIsServedOnlyFromTheUsersFolder(t *testing.T) {
	a := newAccounts(t)
	a.db.Model(&model2.UserDBModel{}).Where("id = ?", a.user.Id).Update("avatar", a.secret)

	rec := a.do(t, a.usrTok, http.MethodGet, "/v1/users/avatar", nil)
	if strings.Contains(rec.Body.String(), outsideSecret) {
		t.Fatalf("avatar served a file outside the user's folder (status %d)", rec.Code)
	}

	own := filepath.Join(a.dataDir, strconv.Itoa(a.user.Id), "avatar.png")
	_ = os.MkdirAll(filepath.Dir(own), 0o755)
	_ = os.WriteFile(own, []byte("PNG"), 0o644)
	a.db.Model(&model2.UserDBModel{}).Where("id = ?", a.user.Id).Update("avatar", own)
	if rec := a.do(t, a.usrTok, http.MethodGet, "/v1/users/avatar", nil); rec.Code != http.StatusOK || rec.Body.String() != "PNG" {
		t.Fatalf("own avatar: status %d body %q", rec.Code, rec.Body.String())
	}
}

// Setting keys and image paths named files outside the user's folder.
func TestUserFilesStayInTheUsersFolder(t *testing.T) {
	a := newAccounts(t)
	userDir := filepath.Join(a.dataDir, strconv.Itoa(a.user.Id))
	_ = os.MkdirAll(userDir, 0o755)
	escape := "../../outside/planted"

	if rec := a.do(t, a.usrTok, http.MethodPost, "/v1/users/current/custom/"+url.PathEscape(escape), map[string]string{"x": "y"}); rec.Code == http.StatusOK {
		t.Errorf("custom setting outside the folder: status %d", rec.Code)
	}
	if rec := a.do(t, a.usrTok, http.MethodGet, "/v1/users/current/custom/"+url.PathEscape("../../outside/secret"), nil); strings.Contains(rec.Body.String(), outsideSecret) {
		t.Errorf("custom setting read outside the folder")
	}
	// Not cleaned on purpose: the old check only looked for the user's
	// folder as a substring.
	traversal := userDir + "/../../outside/secret.png"
	if rec := a.do(t, a.usrTok, http.MethodDelete, "/v1/users/current/image?path="+url.QueryEscape(traversal), nil); rec.Code == http.StatusOK {
		t.Errorf("image delete outside the folder: status %d", rec.Code)
	}
	if rec := a.do(t, a.usrTok, http.MethodPut, "/v1/users/current/image/wallpaper", map[string]string{"path": a.secret}); strings.Contains(rec.Body.String(), `"success":200`) {
		t.Errorf("copied an image from outside the data folders: %s", rec.Body.String())
	}
	if rec := a.do(t, "", http.MethodGet, "/v1/users/image?path="+url.QueryEscape(a.secret), nil); strings.Contains(rec.Body.String(), outsideSecret) {
		t.Errorf("unauthenticated image URL served a file outside the user folder")
	}

	if entries, _ := os.ReadDir(a.outside); len(entries) != 2 {
		t.Errorf("folder outside now holds %d entries, want 2", len(entries))
	}
	if got, _ := os.ReadFile(a.secret); !strings.Contains(string(got), outsideSecret) {
		t.Errorf("file outside was changed or deleted")
	}
	if entries, _ := os.ReadDir(userDir); len(entries) != 0 {
		t.Errorf("files copied into the user's folder: %d", len(entries))
	}

	// The keys the UI uses keep working.
	if rec := a.do(t, a.usrTok, http.MethodPost, "/v1/users/current/custom/app_order", map[string]interface{}{"data": []string{"Files"}}); rec.Code != http.StatusOK {
		t.Fatalf("app_order: status %d: %s", rec.Code, rec.Body.String())
	}
	if rec := a.do(t, a.usrTok, http.MethodGet, "/v1/users/current/custom/app_order", nil); !strings.Contains(rec.Body.String(), "Files") {
		t.Fatalf("app_order read back: %s", rec.Body.String())
	}
}

// The other services read each account's role from the file the user
// service keeps in step with its accounts (#17).
func TestRolesAreSharedWithTheOtherServices(t *testing.T) {
	a := newAccounts(t)
	if got := platform.UserRole(a.admin.Id); got != "owner" {
		t.Fatalf("admin role on file = %q", got)
	}
	if got := platform.UserRole(a.user.Id); got != "user" {
		t.Fatalf("user role on file = %q", got)
	}
	if err := platform.Authorize(a.user.Id, http.MethodGet, "/v1/sys/hardware"); err == nil {
		t.Error("a non-admin account passes the other services' check")
	}

	// Trying to make yourself admin through the profile changes nothing.
	a.do(t, a.usrTok, http.MethodPut, "/v1/users/current", map[string]interface{}{"username": "bob", "role": "admin"})
	if got := platform.UserRole(a.user.Id); got != "user" {
		t.Fatalf("user role on file after profile update = %q", got)
	}

	if rec := a.do(t, a.adminTok, http.MethodDelete, "/v1/users/"+strconv.Itoa(a.user.Id), nil); rec.Code != http.StatusOK {
		t.Fatalf("delete: status %d: %s", rec.Code, rec.Body.String())
	}
	if got := platform.UserRole(a.user.Id); got != "" {
		t.Fatalf("deleted account still has role %q on file", got)
	}
	if got := platform.UserRole(a.admin.Id); got != "owner" {
		t.Fatalf("admin role lost: %q", got)
	}
}
