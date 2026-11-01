package route

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"github.com/IceWhaleTech/CasaOS-Common/utils/jwt"
	"github.com/IceWhaleTech/CasaOS-UserService/pkg/utils/encryption"
	"github.com/IceWhaleTech/CasaOS-UserService/service"
	model2 "github.com/IceWhaleTech/CasaOS-UserService/service/model"
)

type loginResult struct {
	access, refresh string
	cookie          *http.Cookie
}

// login signs in through the real endpoint (rate limited to 5 a minute, so
// tests use it sparingly).
func (a *accounts) login(t *testing.T, username, password string) loginResult {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"username": username, "password": password})
	req := httptest.NewRequest(http.MethodPost, "/v1/users/login", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	a.router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("login: %d %s", rec.Code, rec.Body.String())
	}
	var res struct {
		Data struct {
			Token struct {
				AccessToken  string `json:"access_token"`
				RefreshToken string `json:"refresh_token"`
			} `json:"token"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &res)
	out := loginResult{access: res.Data.Token.AccessToken, refresh: res.Data.Token.RefreshToken}
	for _, c := range rec.Result().Cookies() {
		if c.Name == platform.BrowserCookieName {
			out.cookie = c
		}
	}
	return out
}

// session issues tokens for a user without going through the login rate
// limit.
func (a *accounts) session(t *testing.T, user model2.UserDBModel) loginResult {
	t.Helper()
	key, _ := service.MyService.User().GetKeyPair()
	tokens, err := service.IssueSessionTokens(key, user.Username, user.Id, "")
	if err != nil {
		t.Fatal(err)
	}
	return loginResult{access: tokens.Access, refresh: tokens.Refresh,
		cookie: &http.Cookie{Name: platform.BrowserCookieName, Value: tokens.Browser}}
}

func (a *accounts) get(t *testing.T, path, authorization string, cookie *http.Cookie) int {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	a.router.ServeHTTP(rec, req)
	return rec.Code
}

func (a *accounts) refresh(t *testing.T, refreshToken string) int {
	t.Helper()
	return a.do(t, "", http.MethodPost, "/v1/users/refresh", map[string]string{"refresh_token": refreshToken}).Code
}

func setPassword(t *testing.T, a *accounts, id int, password string) {
	t.Helper()
	hash, err := encryption.HashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	a.db.Model(&model2.UserDBModel{}).Where("id = ?", id).Update("password", hash)
}

// A 7-day refresh token used to work as an access token everywhere (#18).
func TestRefreshTokenIsNotAnAccessToken(t *testing.T) {
	a := newAccounts(t)
	key, _ := service.MyService.User().GetKeyPair()
	refresh, _ := jwt.GetRefreshToken(a.user.Username, key, a.user.Id)

	if code := a.get(t, "/v1/users/current", refresh, nil); code != http.StatusUnauthorized {
		t.Fatalf("refresh token on an API route: status %d, want 401", code)
	}
	access, _ := jwt.GetAccessToken(a.user.Username, key, a.user.Id)
	if code := a.get(t, "/v1/users/current", access, nil); code != http.StatusOK {
		t.Fatalf("access token: status %d", code)
	}
}

func TestLoginSetsAnHttpOnlySessionCookieForMediaOnly(t *testing.T) {
	a := newAccounts(t)
	setPassword(t, a, a.user.Id, "correct horse battery")
	s := a.login(t, "bob", "correct horse battery")
	if s.cookie == nil || !s.cookie.HttpOnly || s.cookie.SameSite != http.SameSiteStrictMode || s.cookie.Path != "/" {
		t.Fatalf("session cookie = %+v", s.cookie)
	}
	if code := a.get(t, "/v1/users/current", s.access, nil); code != http.StatusOK {
		t.Fatalf("access token from login: status %d", code)
	}
	// The cookie works where a browser can't send a header (the avatar
	// <img>), and nowhere else; its token isn't an access token either.
	if code := a.get(t, "/v1/users/avatar", "", s.cookie); code == http.StatusUnauthorized {
		t.Fatalf("cookie on the avatar: status %d", code)
	}
	if code := a.get(t, "/v1/users/current", "", s.cookie); code != http.StatusUnauthorized {
		t.Fatalf("cookie on an API route: status %d, want 401", code)
	}
	if code := a.get(t, "/v1/users/current", s.cookie.Value, nil); code != http.StatusUnauthorized {
		t.Fatalf("cookie token as Authorization: status %d, want 401", code)
	}
}

func TestLogoutRevokesTheSessionsTokensAndCookie(t *testing.T) {
	a := newAccounts(t)
	s := a.session(t, a.user)
	other := a.session(t, a.user) // the same user on another device

	rec := a.do(t, s.access, http.MethodPost, "/v1/users/logout", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("logout: %d %s", rec.Code, rec.Body.String())
	}
	cleared := false
	for _, c := range rec.Result().Cookies() {
		cleared = cleared || (c.Name == platform.BrowserCookieName && c.MaxAge < 0)
	}
	if !cleared {
		t.Error("logout didn't clear the session cookie")
	}
	if code := a.get(t, "/v1/users/current", s.access, nil); code != http.StatusUnauthorized {
		t.Errorf("access token after logout: status %d", code)
	}
	if code := a.refresh(t, s.refresh); code != http.StatusUnauthorized {
		t.Errorf("refresh after logout: status %d", code)
	}
	if code := a.get(t, "/v1/users/avatar", "", s.cookie); code != http.StatusUnauthorized {
		t.Errorf("cookie after logout: status %d", code)
	}
	if code := a.get(t, "/v1/users/current", other.access, nil); code != http.StatusOK {
		t.Errorf("other device after logout: status %d", code)
	}
}

func TestPasswordChangeRevokesEveryOldToken(t *testing.T) {
	a := newAccounts(t)
	setPassword(t, a, a.user.Id, "old password 123")
	s := a.session(t, a.user)
	other := a.session(t, a.user)

	rec := a.do(t, s.access, http.MethodPut, "/v1/users/current/password", map[string]string{"old_password": "old password 123", "password": "new password 456"})
	if rec.Code != http.StatusOK {
		t.Fatalf("password change: %d %s", rec.Code, rec.Body.String())
	}
	var res struct {
		Data struct {
			Token struct {
				AccessToken string `json:"access_token"`
			} `json:"token"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &res)

	for name, tok := range map[string]string{"this device": s.access, "other device": other.access} {
		if code := a.get(t, "/v1/users/current", tok, nil); code != http.StatusUnauthorized {
			t.Errorf("%s's old access token: status %d", name, code)
		}
	}
	if code := a.refresh(t, other.refresh); code != http.StatusUnauthorized {
		t.Errorf("old refresh token: status %d", code)
	}
	if code := a.get(t, "/v1/users/current", res.Data.Token.AccessToken, nil); code != http.StatusOK {
		t.Errorf("new access token from the response: status %d", code)
	}
}

func TestDeletedUsersTokensStopWorking(t *testing.T) {
	a := newAccounts(t)
	bob := a.session(t, a.user)
	if rec := a.do(t, a.adminTok, http.MethodDelete, "/v1/users/"+strconv.Itoa(a.user.Id), nil); rec.Code != http.StatusOK {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body.String())
	}
	if code := a.refresh(t, bob.refresh); code != http.StatusUnauthorized {
		t.Errorf("deleted user's refresh token: status %d", code)
	}
	if code := a.get(t, "/v1/users/avatar", "", bob.cookie); code != http.StatusUnauthorized {
		t.Errorf("deleted user's cookie: status %d", code)
	}
}

func TestRefreshKeepsTheSessionAndSetsTheCookie(t *testing.T) {
	a := newAccounts(t)
	s := a.session(t, a.user)
	rec := a.do(t, "", http.MethodPost, "/v1/users/refresh", map[string]string{"refresh_token": s.refresh})
	if rec.Code != http.StatusOK {
		t.Fatalf("refresh: %d %s", rec.Code, rec.Body.String())
	}
	var res struct {
		Data struct {
			AccessToken string `json:"access_token"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &res)
	hasCookie := false
	for _, c := range rec.Result().Cookies() {
		hasCookie = hasCookie || (c.Name == platform.BrowserCookieName && c.Value != "")
	}
	if !hasCookie {
		t.Error("refresh didn't renew the session cookie")
	}
	// Logging out with the refreshed token ends the original session too.
	if rec := a.do(t, res.Data.AccessToken, http.MethodPost, "/v1/users/logout", nil); rec.Code != http.StatusOK {
		t.Fatalf("logout: %d", rec.Code)
	}
	if code := a.refresh(t, s.refresh); code != http.StatusUnauthorized {
		t.Errorf("original refresh token after logout: status %d", code)
	}
}
