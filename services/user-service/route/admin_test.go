package route

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"github.com/IceWhaleTech/CasaOS-UserService/pkg/utils/encryption"
)

type auditPage struct {
	Data []platform.AuditEntry `json:"data"`
	More bool                  `json:"more"`
}

func TestAuditLogAPI(t *testing.T) {
	a := newAccounts(t)
	hash, err := encryption.HashPassword("correct horse")
	if err != nil {
		t.Fatal(err)
	}
	a.admin.Password = hash
	if err := a.db.Save(&a.admin).Error; err != nil {
		t.Fatal(err)
	}

	// A sign-in, a failed one, and a refused action, through the v1 API.
	a.do(t, "", http.MethodPost, "/v1/users/login", map[string]string{"username": "admin", "password": "correct horse"})
	a.do(t, "", http.MethodPost, "/v1/users/login", map[string]string{"username": "admin", "password": "wrong"})
	a.do(t, a.usrTok, http.MethodDelete, "/v1/users/1", nil)
	a.do(t, "", http.MethodDelete, "/v1/users/1", nil)

	a.router = WithAdminAPI(InitV2Router())
	rec := a.do(t, a.adminTok, http.MethodGet, "/v2/audit", nil)
	var page auditPage
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("status %d: %v: %s", rec.Code, err, rec.Body)
	}
	want := []struct{ user, action, target, result string }{
		{"", "user.delete", "admin", platform.AuditRefused},
		{"bob", "user.delete", "admin", platform.AuditRefused},
		{"", "user.login", "admin", platform.AuditFailed},
		{"admin", "user.login", "admin", platform.AuditOK},
	}
	if len(page.Data) != len(want) {
		t.Fatalf("%d entries, want %d: %s", len(page.Data), len(want), rec.Body)
	}
	for i, w := range want {
		if e := page.Data[i]; e.User != w.user || e.Action != w.action || e.Target != w.target || e.Result != w.result {
			t.Errorf("entry %d: %+v, want %+v", i, e, w)
		}
	}

	rec = a.do(t, a.adminTok, http.MethodGet, "/v2/audit?limit=1&result=refused", nil)
	page = auditPage{}
	_ = json.Unmarshal(rec.Body.Bytes(), &page)
	if len(page.Data) != 1 || !page.More {
		t.Errorf("limited page: %s", rec.Body)
	}

	// Nobody else reads it, and nobody changes it.
	for _, tc := range []struct {
		token, method, path string
		want                int
	}{
		{a.usrTok, http.MethodGet, "/v2/audit", http.StatusForbidden},
		{"", http.MethodGet, "/v2/audit", http.StatusUnauthorized},
		{a.adminTok, http.MethodGet, "/v2/audit?limit=0", http.StatusBadRequest},
		{a.adminTok, http.MethodDelete, "/v2/audit", http.StatusMethodNotAllowed},
		{a.adminTok, http.MethodDelete, "/v2/audit/" + page.Data[0].ID, http.StatusNotFound},
		{a.adminTok, http.MethodPut, "/v2/audit", http.StatusMethodNotAllowed},
	} {
		if rec := a.do(t, tc.token, tc.method, tc.path, nil); rec.Code != tc.want {
			t.Errorf("%s %s: status %d, want %d", tc.method, tc.path, rec.Code, tc.want)
		}
	}
}
