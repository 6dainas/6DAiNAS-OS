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

// Everything a member or guest may call, route by route. A route added to
// nonAdminRoutes must be added here too.
func TestWhatEachRoleMayCall(t *testing.T) {
	isolateRoles(t)
	if err := SetUserRoles(map[int]string{1: RoleOwner, 2: RoleAdmin, 3: RoleMember, 4: RoleGuest, 5: RoleUser, 6: "no such role"}); err != nil {
		t.Fatal(err)
	}
	open := [][2]string{
		{"GET", "/v1/sys/utilization"},
		{"GET", "/v1/sys/version"},
		{"GET", "/v1/sys/version/current"},
		{"GET", "/v1/storage"},
		{"GET", "/v2/app_management/web/appgrid"},
	}
	if len(open) != len(nonAdminRoutes) {
		t.Errorf("%d routes are open to members or guests, this test knows %d", len(nonAdminRoutes), len(open))
	}
	closed := [][2]string{
		{"POST", "/v1/storage"}, {"DELETE", "/v1/storage"}, {"GET", "/v1/storage/"}, {"GET", "/v1/storage/x"},
		{"HEAD", "/v1/storage"}, {"GET", "/V1/storage"}, {"GET", "/v1/sys/hardware"}, {"PUT", "/v1/sys/state/off"},
		{"GET", "/v1/folder"}, {"GET", "/v3/file"}, {"GET", "/v1/samba/shares"}, {"POST", "/v2/app_management/compose"},
		{"GET", "/v2/app_management/compose"}, {"GET", "/v2/message_bus/event_type"}, {"PUT", "/v1/gateway/port"},
	}
	for _, r := range append(append([][2]string{}, open...), closed...) {
		for id := 1; id <= 2; id++ {
			if err := Authorize(id, r[0], r[1]); err != nil {
				t.Errorf("account %d, %v: %v", id, r, err)
			}
		}
		// 7 has no role on file.
		for id := 5; id <= 7; id++ {
			if err := Authorize(id, r[0], r[1]); !errors.Is(err, ErrForbidden) {
				t.Errorf("account %d, %v: err = %v, want ErrForbidden", id, r, err)
			}
		}
	}
	for id := 3; id <= 4; id++ {
		for _, r := range open {
			if err := Authorize(id, r[0], r[1]); err != nil {
				t.Errorf("account %d, %v: %v", id, r, err)
			}
		}
		for _, r := range closed {
			if err := Authorize(id, r[0], r[1]); !errors.Is(err, ErrForbidden) {
				t.Errorf("account %d, %v: err = %v, want ErrForbidden", id, r, err)
			}
		}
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

// Someone who has just accepted an invitation is not refused while the last
// read of the file is still fresh.
func TestANewAccountIsSeenAtOnce(t *testing.T) {
	isolateRoles(t)
	if err := SetUserRoles(map[int]string{1: RoleOwner}); err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(roleState{Users: map[string]string{"1": RoleOwner, "2": RoleMember}})
	if err := os.WriteFile(UserRolesFile(), data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Authorize(2, "GET", "/v1/storage"); err != nil {
		t.Error(err)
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
