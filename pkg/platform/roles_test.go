package platform

import (
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"
)

// isolateRoles points the role file at a fresh data folder.
func isolateRoles(t *testing.T) {
	t.Helper()
	t.Setenv(EnvDataDir, t.TempDir())
	roleMu.Lock()
	roleCheckedAt = time.Time{}
	roleMu.Unlock()
}

func TestOnlyAdminsPassWhenNoRouteIsOpenToOthers(t *testing.T) {
	isolateRoles(t)
	if err := SetUserRoles(map[int]string{1: RoleAdmin, 2: RoleUser, 3: "guest"}); err != nil {
		t.Fatal(err)
	}
	if err := Authorize(1, "POST", "/v2/app_management/compose"); err != nil {
		t.Fatalf("admin refused: %v", err)
	}
	for _, id := range []int{2, 3, 4} {
		if err := Authorize(id, "GET", "/v1/sys/hardware"); !errors.Is(err, ErrForbidden) {
			t.Fatalf("user %d: err = %v, want ErrForbidden", id, err)
		}
	}
}

func TestNoRoleFileMeansNoAccess(t *testing.T) {
	isolateRoles(t)
	if err := Authorize(1, "GET", "/v1/sys/hardware"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("err = %v, want ErrForbidden", err)
	}
}

func TestNonAdminRoutesAreMatchedByMethodAndPath(t *testing.T) {
	isolateRoles(t)
	saved := nonAdminRoutes
	t.Cleanup(func() { nonAdminRoutes = saved })
	nonAdminRoutes = []struct {
		method string
		path   string
		prefix bool
	}{
		{method: "GET", path: "/v1/sys/version/current"},
		{method: "GET", path: "/v2/message_bus/event/", prefix: true},
	}
	if err := SetUserRoles(map[int]string{2: RoleUser}); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		method, path string
		ok           bool
	}{
		{"GET", "/v1/sys/version/current", true},
		{"POST", "/v1/sys/version/current", false},
		{"GET", "/v1/sys/version/current/x", false},
		{"GET", "/v2/message_bus/event/casaos", true},
		{"DELETE", "/v2/message_bus/event/casaos", false},
	} {
		err := Authorize(2, c.method, c.path)
		if (err == nil) != c.ok {
			t.Errorf("%s %s: err = %v, want allowed=%v", c.method, c.path, err, c.ok)
		}
	}
	// An account with no role gets nothing, even on an open route.
	if err := Authorize(9, "GET", "/v1/sys/version/current"); err == nil {
		t.Error("account with no role allowed")
	}
}

func TestRoleChangesAreSeen(t *testing.T) {
	isolateRoles(t)
	if err := SetUserRoles(map[int]string{1: RoleAdmin}); err != nil {
		t.Fatal(err)
	}
	if UserRole(1) != RoleAdmin {
		t.Fatal("admin role not set")
	}
	// Deleting the account removes its role at once.
	if err := SetUserRoles(map[int]string{}); err != nil {
		t.Fatal(err)
	}
	if UserRole(1) != "" {
		t.Fatal("deleted account still has a role")
	}
}

func TestRolesWrittenByAnotherProcessAreSeen(t *testing.T) {
	isolateRoles(t)
	if UserRole(5) != "" {
		t.Fatal("unexpected role")
	}
	data, _ := json.Marshal(roleState{Users: map[string]string{"5": RoleAdmin}})
	if err := os.MkdirAll(DataDir()+"/auth", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(UserRolesFile(), data, 0o600); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for UserRole(5) != RoleAdmin {
		if time.Now().After(deadline) {
			t.Fatal("role written by another process not seen")
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func TestBadRoleFileKeepsTheLastGoodState(t *testing.T) {
	isolateRoles(t)
	if err := SetUserRoles(map[int]string{1: RoleAdmin}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(roleReloadInterval + 50*time.Millisecond)
	if err := os.WriteFile(UserRolesFile(), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	time.Sleep(roleReloadInterval + 50*time.Millisecond)
	if UserRole(1) != RoleAdmin {
		t.Fatal("a corrupt file dropped the last good roles")
	}
}

func TestRoleFileIsPrivate(t *testing.T) {
	isolateRoles(t)
	if err := SetUserRoles(map[int]string{1: RoleAdmin}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(UserRolesFile())
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o640 {
		t.Fatalf("mode %v, want 0640", info.Mode().Perm())
	}
}
