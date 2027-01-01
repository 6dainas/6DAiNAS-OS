package platform

// Roles shared by every service (#17).
//
// Tokens carry only the user id, so the services other than the user
// service used to let any valid token do anything. The user service now
// writes each account's role to a small file, the same way it shares token
// revocations, and every service checks it after the token itself is
// verified (see Authorize).
//
// The rule is deny by default: the owner and admins may call every route,
// other roles only the routes listed in nonAdminRoutes, and an account with
// no role on file (deleted, suspended, or the file not written yet) may call
// none (#122).

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"time"
)

// Roles. The first account is the owner. Owner and admin may use everything;
// only the owner may change the accounts of owners (the user service checks
// that).
const (
	RoleOwner  = "owner"
	RoleAdmin  = "admin"
	RoleMember = "member"
	RoleGuest  = "guest"
	// RoleUser was never given to an account. It opens nothing.
	RoleUser = "user"
)

// IsAdminRole reports whether role may manage the NAS.
func IsAdminRole(role string) bool { return role == RoleOwner || role == RoleAdmin }

// ErrForbidden means the caller's role does not allow the request.
var ErrForbidden = errors.New("forbidden for this account's role")

type nonAdminRoute struct {
	method string
	path   string
	roles  []string
}

// nonAdminRoutes are the only requests a signed-in member or guest may make
// outside the user service, which checks its own routes. Each is an exact
// path that only reads. The file API must not be added before it checks
// which folders an account may open.
var nonAdminRoutes = []nonAdminRoute{
	// The dashboard, and opening installed apps from it.
	{"GET", "/v1/sys/utilization", []string{RoleMember, RoleGuest}},
	{"GET", "/v1/sys/version", []string{RoleMember, RoleGuest}},
	{"GET", "/v1/sys/version/current", []string{RoleMember, RoleGuest}},
	{"GET", "/v1/storage", []string{RoleMember, RoleGuest}},
	{"GET", "/v2/app_management/web/appgrid", []string{RoleMember, RoleGuest}},
}

// Authorize reports whether userID, whose token is already verified and not
// revoked, may make this request.
func Authorize(userID int, method, path string) error {
	role := UserRole(userID)
	if role == "" {
		// An account made in the last second: look again before refusing it.
		roleMu.Lock()
		roleCheckedAt = time.Time{}
		roleMu.Unlock()
		role = UserRole(userID)
	}
	if IsAdminRole(role) {
		return nil
	}
	for _, r := range nonAdminRoutes {
		if r.method == method && r.path == path && slices.Contains(r.roles, role) {
			return nil
		}
	}
	return ErrForbidden
}

// ── Role state ───────────────────────────────────────────────────────────────

type roleState struct {
	// Users maps a user id to its role.
	Users map[string]string `json:"users"`
	// Names maps a user id to its account name, for the audit log (#200).
	Names map[string]string `json:"names,omitempty"`
}

// UserRolesFile holds every account's role. It is written only by the user
// service.
func UserRolesFile() string { return filepath.Join(DataDir(), "auth", "user-roles.json") }

const roleReloadInterval = time.Second

var (
	roleMu        sync.Mutex
	roleCache     = roleState{Users: map[string]string{}}
	roleFile      string
	roleCheckedAt time.Time
	roleInfo      os.FileInfo
)

// UserRole returns userID's role, or "" if it has none on file.
func UserRole(userID int) string {
	return loadRoles().Users[strconv.Itoa(userID)]
}

// userIDByName returns the id of the account called name, or 0.
func userIDByName(name string) int {
	for id, known := range loadRoles().Names {
		if name != "" && known == name {
			n, _ := strconv.Atoi(id)
			return n
		}
	}
	return 0
}

// loadRoles returns the current state, re-reading the file when it has
// changed (checked at most once a second). A missing file means no roles.
// If the file can't be read or parsed the last good state is kept.
func loadRoles() roleState {
	roleMu.Lock()
	defer roleMu.Unlock()
	file := UserRolesFile()
	if file == roleFile && time.Since(roleCheckedAt) < roleReloadInterval {
		return roleCache
	}
	roleCheckedAt = time.Now()
	info, err := os.Stat(file)
	switch {
	case errors.Is(err, os.ErrNotExist):
		roleCache = roleState{Users: map[string]string{}}
		roleFile, roleInfo = file, nil
		return roleCache
	case err != nil:
		return roleCache
	}
	// The file is replaced by rename, so a new inode means new content.
	if file == roleFile && roleInfo != nil && os.SameFile(info, roleInfo) &&
		info.ModTime().Equal(roleInfo.ModTime()) && info.Size() == roleInfo.Size() {
		return roleCache
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return roleCache
	}
	var st roleState
	if err := json.Unmarshal(data, &st); err != nil {
		return roleCache
	}
	if st.Users == nil {
		st.Users = map[string]string{}
	}
	roleCache, roleFile, roleInfo = st, file, info
	return roleCache
}

var roleWriteMu sync.Mutex

// SetUserRoles replaces the role file with roles (user id to role). The
// user service calls it at start and after every change to its accounts.
func SetUserRoles(roles map[int]string) error { return SetAccounts(roles, nil) }

// SetAccounts is SetUserRoles with the accounts' names.
func SetAccounts(roles, names map[int]string) error {
	st := roleState{Users: make(map[string]string, len(roles)), Names: make(map[string]string, len(names))}
	for id, name := range names {
		st.Names[strconv.Itoa(id)] = name
	}
	for id, role := range roles {
		if id > 0 && role != "" {
			st.Users[strconv.Itoa(id)] = role
		}
	}
	data, err := json.Marshal(st)
	if err != nil {
		return err
	}

	roleWriteMu.Lock()
	defer roleWriteMu.Unlock()
	file := UserRolesFile()
	if err := os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(file), ".user-roles-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	// 0640: the gateway, which runs as its own user in the 6dainas group,
	// checks roles and revoked tokens too (#24). The user service writes
	// it with that group.
	if err := tmp.Chmod(0o640); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), file); err != nil {
		return err
	}

	roleMu.Lock()
	roleCache, roleFile, roleCheckedAt = st, file, time.Now()
	if info, err := os.Stat(file); err == nil {
		roleInfo = info
	}
	roleMu.Unlock()
	return nil
}
