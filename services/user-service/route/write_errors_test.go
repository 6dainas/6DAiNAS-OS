package route

import (
	"net/http"
	"strconv"
	"testing"

	"github.com/IceWhaleTech/CasaOS-UserService/pkg/utils/encryption"
	"github.com/IceWhaleTech/CasaOS-UserService/service"
	model2 "github.com/IceWhaleTech/CasaOS-UserService/service/model"
)

// failWrites makes every matching write to o_users fail inside SQLite, the
// way a full disk or a locked database would, while reads keep working.
// event is a trigger event such as "UPDATE OF password" or "DELETE".
func failWrites(t *testing.T, a *accounts, name, event string) {
	t.Helper()
	stmt := "CREATE TRIGGER " + name + " BEFORE " + event + " ON o_users BEGIN SELECT RAISE(ABORT, 'simulated write failure'); END"
	if err := a.db.Exec(stmt).Error; err != nil {
		t.Fatal(err)
	}
}

// A password change whose write failed used to answer success, revoke every
// token and hand out new ones, while the old password stayed valid (#53).
func TestFailedPasswordChangeIsNotReportedAsSuccess(t *testing.T) {
	a := newAccounts(t)
	setPassword(t, a, a.user.Id, "old password 123")
	s := a.session(t, a.user)
	failWrites(t, a, "fail_password", "UPDATE OF password")

	rec := a.do(t, s.access, http.MethodPut, "/v1/users/current/password", map[string]string{"old_password": "old password 123", "password": "new password 456"})
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("password change with a failing write: status %d: %s", rec.Code, rec.Body.String())
	}

	stored := a.load(t, a.user.Id).Password
	if ok, _ := encryption.VerifyPassword(stored, "old password 123"); !ok {
		t.Errorf("the old password no longer verifies after a failed change")
	}
	if ok, _ := encryption.VerifyPassword(stored, "new password 456"); ok {
		t.Errorf("the new password was stored although the write failed")
	}
	// The password did not change, so the session it backs stays valid.
	if code := a.get(t, "/v1/users/current", s.access, nil); code != http.StatusOK {
		t.Errorf("session after a failed password change: status %d", code)
	}
}

func TestUpdateUserPasswordFailsForAMissingUser(t *testing.T) {
	a := newAccounts(t)
	hash, err := encryption.HashPassword("new password 456")
	if err != nil {
		t.Fatal(err)
	}
	err = service.MyService.User().UpdateUserPassword(model2.UserDBModel{Id: a.user.Id + 1000, Password: hash})
	if err == nil {
		t.Fatal("updating the password of a user that does not exist reported success")
	}
}

func TestFailedProfileUpdateIsNotReportedAsSuccess(t *testing.T) {
	a := newAccounts(t)
	failWrites(t, a, "fail_profile", "UPDATE OF nickname")

	rec := a.do(t, a.usrTok, http.MethodPut, "/v1/users/current", map[string]string{"nickname": "Bobby"})
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("profile update with a failing write: status %d: %s", rec.Code, rec.Body.String())
	}
	if got := a.load(t, a.user.Id).Nickname; got != "" {
		t.Errorf("nickname %q stored although the write failed", got)
	}
}

func TestFailedUserDeleteIsNotReportedAsSuccess(t *testing.T) {
	a := newAccounts(t)
	failWrites(t, a, "fail_delete", "DELETE")

	rec := a.do(t, a.adminTok, http.MethodDelete, "/v1/users/"+strconv.Itoa(a.user.Id), nil)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("user delete with a failing write: status %d: %s", rec.Code, rec.Body.String())
	}
	if a.load(t, a.user.Id).Id == 0 {
		t.Errorf("user deleted although the write failed")
	}
	// The account still exists, so its tokens must keep working.
	if code := a.get(t, "/v1/users/current", a.usrTok, nil); code != http.StatusOK {
		t.Errorf("user's token after a failed delete: status %d", code)
	}
}
