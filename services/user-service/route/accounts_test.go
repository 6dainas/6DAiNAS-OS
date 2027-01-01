package route

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"github.com/IceWhaleTech/CasaOS-UserService/service"
	model2 "github.com/IceWhaleTech/CasaOS-UserService/service/model"
)

// console is a NAS with an owner, an admin and a member, and the whole API of
// this service.
type console struct {
	*accounts
	boss, member model2.UserDBModel // an admin and a member
	tok          map[string]string  // access token by name
}

func newConsole(t *testing.T) *console {
	t.Helper()
	a := newAccounts(t)
	prevSessions, prevLinks := service.Sessions, newLinks
	service.Sessions, newLinks = service.NewSessionList(time.Now), newRateLimit(20, time.Hour)
	t.Cleanup(func() { service.Sessions, newLinks = prevSessions, prevLinks })
	c := &console{accounts: a, tok: map[string]string{"owner": a.adminTok}}
	for name, into := range map[string]*model2.UserDBModel{"admin": &c.boss, "member": &c.member} {
		u, err := service.MyService.User().CreateUser(model2.UserDBModel{Username: name + "1", Password: "x", Role: name})
		if err != nil {
			t.Fatal(err)
		}
		*into = u
		c.tok[name] = a.session(t, u).access
	}
	v1Router, v2Router := InitRouter(), WithAdminAPI(InitV2Router())
	a.router = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/v1/") {
			v1Router.ServeHTTP(w, r)
			return
		}
		v2Router.ServeHTTP(w, r)
	})
	return c
}

func (c *console) call(t *testing.T, as, method, path string, body any, want int) *httptest.ResponseRecorder {
	t.Helper()
	rec := c.do(t, c.tok[as], method, path, body)
	if rec.Code != want {
		t.Fatalf("%s: %s %s: status %d, want %d: %s", as, method, path, rec.Code, want, rec.Body)
	}
	return rec
}

func path(parts ...any) string {
	var s strings.Builder
	for _, p := range parts {
		switch v := p.(type) {
		case string:
			s.WriteString(v)
		case int:
			s.WriteString(strconv.Itoa(v))
		}
	}
	return s.String()
}

func (c *console) invite(t *testing.T, as, role string) (id int, token string) {
	t.Helper()
	rec := c.call(t, as, http.MethodPost, "/v2/invitations", map[string]any{"role": role, "note": "Ravi", "hours": 24}, http.StatusCreated)
	var out struct {
		Data  model2.Invitation `json:"data"`
		Token string            `json:"token"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || len(out.Token) < 43 {
		t.Fatalf("invitation: %v: %s", err, rec.Body)
	}
	return out.Data.ID, out.Token
}

func accept(token, name string) map[string]string {
	return map[string]string{"token": token, "username": name, "password": "a long password"}
}

// Every route of the admin pages refuses members and people who are not
// signed in.
func TestAdminRoutesNeedAnAdmin(t *testing.T) {
	c := newConsole(t)
	for _, r := range [][2]string{
		{"GET", "/v2/users"}, {"PATCH", "/v2/users/1"}, {"POST", "/v2/users/1/reset-password"}, {"DELETE", "/v2/users/1/sessions"},
		{"GET", "/v2/sessions"}, {"DELETE", "/v2/sessions/x"}, {"GET", "/v2/roles"}, {"GET", "/v2/audit"},
		{"GET", "/v2/invitations"}, {"POST", "/v2/invitations"}, {"POST", "/v2/invitations/1/renew"}, {"DELETE", "/v2/invitations/1"},
		{"GET", "/v2/invitations/accept"}, {"GET", "/v2/users/events"}, {"DELETE", "/v2/users/event/x"}, {"DELETE", "/v1/users/1"},
	} {
		c.call(t, "member", r[0], r[1], nil, http.StatusForbidden)
		c.call(t, "nobody", r[0], r[1], nil, http.StatusUnauthorized)
	}
	c.call(t, "admin", http.MethodGet, "/v2/roles", nil, http.StatusOK)
}

func TestWhoMayChangeWhom(t *testing.T) {
	c := newConsole(t)
	owner := path("/v2/users/", c.admin.Id)
	boss := path("/v2/users/", c.boss.Id)
	member := path("/v2/users/", c.member.Id)
	role := func(r string) map[string]string { return map[string]string{"role": r} }

	// An admin can't touch an owner or make one.
	c.call(t, "admin", http.MethodPatch, owner, role("member"), http.StatusForbidden)
	c.call(t, "admin", http.MethodPost, owner+"/reset-password", nil, http.StatusForbidden)
	c.call(t, "admin", http.MethodDelete, owner+"/sessions", nil, http.StatusForbidden)
	c.call(t, "admin", http.MethodDelete, path("/v1/users/", c.admin.Id), nil, http.StatusForbidden)
	c.call(t, "admin", http.MethodPatch, member, role("owner"), http.StatusForbidden)
	// Nobody changes themselves.
	c.call(t, "admin", http.MethodPatch, boss, role("owner"), http.StatusConflict)
	c.call(t, "owner", http.MethodPatch, owner, role("member"), http.StatusConflict)
	c.call(t, "owner", http.MethodDelete, path("/v1/users/", c.admin.Id), nil, http.StatusConflict)
	// Nonsense.
	c.call(t, "owner", http.MethodPatch, member, role("root"), http.StatusBadRequest)
	c.call(t, "owner", http.MethodPatch, member, map[string]string{"status": "x"}, http.StatusBadRequest)
	c.call(t, "owner", http.MethodPatch, "/v2/users/999", role("guest"), http.StatusNotFound)
	if u := c.load(t, c.admin.Id); u.Role != platform.RoleOwner {
		t.Fatalf("owner is now %q", u.Role)
	}

	c.call(t, "admin", http.MethodPatch, member, role("guest"), http.StatusNoContent)
	if got := platform.UserRole(c.member.Id); got != platform.RoleGuest {
		t.Errorf("role on file = %q, want guest", got)
	}
	// A second owner can take the first one's role away.
	c.call(t, "owner", http.MethodPatch, boss, role("owner"), http.StatusNoContent)
	c.call(t, "admin", http.MethodPatch, owner, role("member"), http.StatusNoContent)
	c.call(t, "owner", http.MethodGet, "/v2/users", nil, http.StatusForbidden)
	// A profile saved by someone who read it before the change keeps the new role.
	if err := service.MyService.User().UpdateUser(c.admin); err != nil {
		t.Fatal(err)
	}
	if u := c.load(t, c.admin.Id); u.Role != platform.RoleMember {
		t.Errorf("saving a profile brought the role back: %q", u.Role)
	}
}

func TestASuspendedAccountIsOut(t *testing.T) {
	c := newConsole(t)
	setPassword(t, c.accounts, c.member.Id, "a long password")
	s := c.login(t, "member1", "a long password")
	member := path("/v2/users/", c.member.Id)
	c.call(t, "admin", http.MethodPatch, member, map[string]string{"status": "suspended"}, http.StatusNoContent)

	if code := c.get(t, "/v1/users/current", s.access, nil); code != http.StatusUnauthorized {
		t.Errorf("access token: status %d", code)
	}
	if code := c.refresh(t, s.refresh); code != http.StatusUnauthorized {
		t.Errorf("refresh token: status %d", code)
	}
	if got := platform.UserRole(c.member.Id); got != "" {
		t.Errorf("role on file = %q, want none", got)
	}
	in := map[string]string{"username": "member1", "password": "a long password"}
	if rec := c.call(t, "", http.MethodPost, "/v1/users/login", in, http.StatusBadRequest); !strings.Contains(rec.Body.String(), "suspended") {
		t.Errorf("sign-in: %s", rec.Body)
	}
	// Someone without the password does not learn that it is suspended.
	in["password"] = "wrong"
	if rec := c.call(t, "", http.MethodPost, "/v1/users/login", in, http.StatusBadRequest); strings.Contains(rec.Body.String(), "suspended") {
		t.Errorf("sign-in with a wrong password: %s", rec.Body)
	}

	c.call(t, "admin", http.MethodPatch, member, map[string]string{"status": "active"}, http.StatusNoContent)
	if s := c.login(t, "member1", "a long password"); c.get(t, "/v1/users/current", s.access, nil) != http.StatusOK {
		t.Error("can't sign in after the suspension ended")
	}
}

func TestResetPassword(t *testing.T) {
	c := newConsole(t)
	rec := c.call(t, "admin", http.MethodPost, path("/v2/users/", c.member.Id, "/reset-password"), nil, http.StatusOK)
	var out struct {
		Data struct{ Username, Password string } `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || len(out.Data.Password) != resetPasswordSize {
		t.Fatalf("%v: %s", err, rec.Body)
	}
	c.call(t, "member", http.MethodGet, "/v1/users/current", nil, http.StatusUnauthorized)
	if s := c.login(t, "member1", out.Data.Password); s.access == "" {
		t.Error("the new password does not work")
	}
	log, _, err := platform.ReadAudit(platform.AuditQuery{Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	if text, _ := json.Marshal(log); strings.Contains(string(text), out.Data.Password) {
		t.Error("the new password is in the audit log")
	}
}

func TestInvitationWorksOnce(t *testing.T) {
	c := newConsole(t)
	_, token := c.invite(t, "admin", "member")

	// The token is not stored, listed or logged.
	var stored model2.Invitation
	c.db.First(&stored)
	list := c.call(t, "admin", http.MethodGet, "/v2/invitations", nil, http.StatusOK).Body.String()
	log, _, _ := platform.ReadAudit(platform.AuditQuery{Limit: 50})
	logged, _ := json.Marshal(log)
	if stored.TokenHash == "" || strings.Contains(stored.TokenHash+list+string(logged), token) || strings.Contains(list, stored.TokenHash) {
		t.Error("the token or its hash leaks")
	}

	if rec := c.call(t, "", http.MethodPost, "/v2/invitations/preview", map[string]string{"token": token}, http.StatusOK); !strings.Contains(rec.Body.String(), `"invited_by":"admin1"`) {
		t.Errorf("preview: %s", rec.Body)
	}
	// A bad name or password does not use it up.
	for _, name := range []string{"", " x", "a\nb", strings.Repeat("x", 65)} {
		c.call(t, "", http.MethodPost, "/v2/invitations/accept", accept(token, name), http.StatusBadRequest)
	}
	c.call(t, "", http.MethodPost, "/v2/invitations/accept", map[string]string{"token": token, "username": "ravi", "password": "short"}, http.StatusBadRequest)
	c.call(t, "", http.MethodPost, "/v2/invitations/accept", accept(token, "member1"), http.StatusConflict)

	// The body can't choose a role.
	body := accept(token, "ravi")
	body["role"] = "owner"
	c.call(t, "", http.MethodPost, "/v2/invitations/accept", body, http.StatusCreated)
	u := service.MyService.User().GetUserInfoByUserName("ravi")
	if u.Role != platform.RoleMember || platform.UserRole(u.Id) != platform.RoleMember {
		t.Errorf("account %+v, role on file %q", u, platform.UserRole(u.Id))
	}
	if s := c.login(t, "ravi", "a long password"); s.access == "" {
		t.Error("the new account can't sign in")
	}
	c.call(t, "", http.MethodPost, "/v2/invitations/accept", accept(token, "ravi2"), http.StatusNotFound)
	c.call(t, "", http.MethodPost, "/v2/invitations/preview", map[string]string{"token": token}, http.StatusNotFound)
}

func TestInvitationsThatNoLongerWork(t *testing.T) {
	c := newConsole(t)
	over := func(what, token string) {
		t.Helper()
		if rec := c.do(t, "", http.MethodPost, "/v2/invitations/accept", accept(token, "ravi")); rec.Code != http.StatusNotFound {
			t.Errorf("%s: status %d: %s", what, rec.Code, rec.Body)
		}
	}
	over("no token", "")
	over("made-up token", "abc")

	id, token := c.invite(t, "admin", "guest")
	c.call(t, "owner", http.MethodDelete, path("/v2/invitations/", id), nil, http.StatusNoContent)
	over("revoked", token)
	c.call(t, "owner", http.MethodPost, path("/v2/invitations/", id, "/renew"), nil, http.StatusNotFound)

	id, token = c.invite(t, "admin", "guest")
	c.db.Model(&model2.Invitation{ID: id}).Update("expires_at", time.Now().Add(-time.Minute))
	over("expired", token)
	if list := c.call(t, "admin", http.MethodGet, "/v2/invitations", nil, http.StatusOK).Body.String(); !strings.Contains(list, `"status":"expired"`) {
		t.Errorf("list: %s", list)
	}
	rec := c.call(t, "admin", http.MethodPost, path("/v2/invitations/", id, "/renew"), nil, http.StatusOK)
	over("replaced by a new link", token)
	var renewed struct{ Token string }
	_ = json.Unmarshal(rec.Body.Bytes(), &renewed)
	c.call(t, "", http.MethodPost, "/v2/invitations/preview", map[string]string{"token": renewed.Token}, http.StatusOK)

	// Once its maker is no longer an admin.
	c.call(t, "owner", http.MethodPatch, path("/v2/users/", c.boss.Id), map[string]string{"role": "member"}, http.StatusNoContent)
	over("from a former admin", renewed.Token)
	if u := service.MyService.User().GetUserInfoByUserName("ravi"); u.Id != 0 {
		t.Errorf("an account was made: %+v", u)
	}

	for _, body := range []map[string]any{
		{"role": "owner", "hours": 24}, {"role": "", "hours": 24}, {"role": "member", "hours": 1}, {"role": "member", "hours": 24, "note": strings.Repeat("x", 81)},
	} {
		c.call(t, "owner", http.MethodPost, "/v2/invitations", body, http.StatusBadRequest)
	}
}

func TestInvitationLimits(t *testing.T) {
	c := newConsole(t)
	for range 20 {
		c.invite(t, "owner", "guest")
	}
	c.call(t, "owner", http.MethodPost, "/v2/invitations", map[string]any{"role": "guest", "hours": 24}, http.StatusTooManyRequests)
	c.invite(t, "admin", "guest")

	for range 30 {
		c.call(t, "", http.MethodPost, "/v2/invitations/preview", map[string]string{"token": "x"}, http.StatusNotFound)
	}
	c.call(t, "", http.MethodPost, "/v2/invitations/preview", map[string]string{"token": "x"}, http.StatusTooManyRequests)
}

func TestSessions(t *testing.T) {
	c := newConsole(t)
	setPassword(t, c.accounts, c.member.Id, "a long password")
	setPassword(t, c.accounts, c.admin.Id, "a long password")
	setPassword(t, c.accounts, c.boss.Id, "a long password")
	phone, laptop := c.login(t, "member1", "a long password"), c.login(t, "member1", "a long password")
	c.tok["owner"] = c.login(t, "admin", "a long password").access
	c.tok["admin"] = c.login(t, "admin1", "a long password").access

	list := func(as string) (out []sessionView) {
		t.Helper()
		var page struct{ Data []sessionView }
		if err := json.Unmarshal(c.call(t, as, http.MethodGet, "/v2/sessions", nil, http.StatusOK).Body.Bytes(), &page); err != nil {
			t.Fatal(err)
		}
		return page.Data
	}
	all := list("admin")
	if len(all) != 4 {
		t.Fatalf("%d sessions, want 4: %+v", len(all), all)
	}
	var ownerSession, memberSession string
	for _, s := range all {
		switch s.Username {
		case "admin":
			ownerSession = s.ID
			if s.CanRevoke || s.Current {
				t.Errorf("owner's session as the admin sees it: %+v", s)
			}
		case "admin1":
			if !s.Current || s.CanRevoke {
				t.Errorf("own session: %+v", s)
			}
		case "member1":
			memberSession = s.ID
		}
	}
	c.call(t, "admin", http.MethodDelete, "/v2/sessions/"+ownerSession, nil, http.StatusForbidden)
	c.call(t, "admin", http.MethodDelete, "/v2/sessions/"+memberSession, nil, http.StatusNoContent)
	c.call(t, "admin", http.MethodDelete, "/v2/sessions/"+memberSession, nil, http.StatusNotFound)
	codes := []int{c.get(t, "/v1/users/current", phone.access, nil), c.get(t, "/v1/users/current", laptop.access, nil)}
	if codes[0]+codes[1] != http.StatusOK+http.StatusUnauthorized {
		t.Errorf("after one session was revoked: %v", codes)
	}
	c.call(t, "admin", http.MethodDelete, path("/v2/users/", c.member.Id, "/sessions"), nil, http.StatusNoContent)
	for _, tok := range []string{phone.access, laptop.access} {
		if code := c.get(t, "/v1/users/current", tok, nil); code != http.StatusUnauthorized {
			t.Errorf("after signing out everywhere: %d", code)
		}
	}
	if left := list("owner"); len(left) != 2 {
		t.Errorf("sessions left: %+v", left)
	}
}

// The id of a deleted account, and so its folder, never goes to another one.
func TestAccountIDsAreNotReused(t *testing.T) {
	c := newConsole(t)
	last := max(c.member.Id, c.boss.Id)
	c.call(t, "owner", http.MethodDelete, path("/v1/users/", last), nil, http.StatusOK)
	u, err := service.MyService.User().CreateUser(model2.UserDBModel{Username: "new", Role: "member"})
	if err != nil || u.Id <= last {
		t.Errorf("new account has id %d, the deleted one had %d (%v)", u.Id, last, err)
	}
}

func TestAdminActionsAreAudited(t *testing.T) {
	c := newConsole(t)
	id, _ := c.invite(t, "owner", "member")
	c.call(t, "owner", http.MethodPost, path("/v2/invitations/", id, "/renew"), nil, http.StatusOK)
	c.call(t, "owner", http.MethodDelete, path("/v2/invitations/", id), nil, http.StatusNoContent)
	_, token := c.invite(t, "owner", "member")
	c.call(t, "", http.MethodPost, "/v2/invitations/accept", accept(token, "ravi"), http.StatusCreated)
	c.call(t, "owner", http.MethodPatch, path("/v2/users/", c.member.Id), map[string]string{"role": "guest", "status": "suspended"}, http.StatusNoContent)
	c.call(t, "admin", http.MethodPatch, path("/v2/users/", c.admin.Id), map[string]string{"role": "guest"}, http.StatusForbidden)

	log, _, err := platform.ReadAudit(platform.AuditQuery{Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for i := len(log) - 1; i >= 0; i-- {
		got = append(got, strings.Join([]string{log[i].User, log[i].Action, log[i].Target, log[i].Result}, "|"))
	}
	want := []string{
		"admin|invite.create|Ravi as member|ok",
		"admin|invite.renew|Ravi as member|ok",
		"admin|invite.revoke|Ravi as member|ok",
		"admin|invite.create|Ravi as member|ok",
		"ravi|invite.accept|ravi|ok",
		"admin|user.access|member1 (member → guest, suspended)|ok",
		"admin1|user.access|admin|refused",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("log:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
